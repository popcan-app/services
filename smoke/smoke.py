"""Runs on the Docker host: boots the throwaway image and watches microG. smoke.py <name> [keep]."""
import json
import os
import re
import subprocess
import sys
import time

NAME, KEEP = sys.argv[1], len(sys.argv) > 2
WORK = os.path.dirname(os.path.abspath(__file__))
GMS, VENDING = "com.google.android.gms", "com.android.vending"
SETTINGS = "content://com.google.android.gms.microg.settings/"
CHECKIN = SETTINGS + "check-in"
NFT = """
add table inet smoke
flush table inet smoke
add set inet smoke uids { type uid; flags dynamic; counter; size 4096; }
add chain inet smoke out { type filter hook output priority 300; }
add rule inet smoke out oifname != "lo" update @uids { meta skuid counter }
"""

passed, failed, environment, uids = [], [], [], {}


def sh(*command, stdin=None):
    done = subprocess.run(command, input=stdin, capture_output=True, text=True, errors="replace")
    return (done.stdout + done.stderr).strip()


def android(*command):
    flags = [part for pair in environment for part in ("-e", pair)]
    return sh("docker", "exec", "-u", "0", *flags, NAME, *command)


def script(text):
    return android("/system/bin/sh", "-c", text)


def network(*command, stdin=None):
    pid = sh("docker", "inspect", "-f", "{{.State.Pid}}", NAME)
    return sh("sudo", "nsenter", "-t", pid, "-n", *command, stdin=stdin)


def packets(package):
    rows = json.loads(network("nft", "-j", "list", "set", "inet", "smoke", "uids"))["nftables"]
    elements = next(row["set"] for row in rows if "set" in row).get("elem", [])
    return next((e["elem"]["counter"]["packets"] for e in elements if e["elem"]["val"] == uids[package]), 0)


def connected(state="established"):
    return bool(re.search(r":5228\b", network("ss", "-Htn", "state", state)))


def probe(*arguments):
    flags = [part for pair in environment for part in ("-e", pair)]
    return subprocess.Popen(
        ["docker", "exec", "-u", "0", *flags, NAME, "/system/bin/am", "instrument", "-w", *arguments, "app.example.probe/.Probe"],
        stdout=subprocess.PIPE, stderr=subprocess.STDOUT, text=True, errors="replace")


def replies(process):
    output = process.communicate(timeout=90)[0]
    found = re.search(r"INSTRUMENTATION_RESULT: replies=(.*)", output)
    return found[1].strip() if found else output.strip()[-300:]


def log():
    return android("/system/bin/logcat", "-d", "-b", "all").splitlines()


def check(name, good, detail=""):
    (passed if good else failed).append(name)
    print(f"{'ok  ' if good else 'FAIL'} {name}" + (f": {detail}" if detail != "" else ""), flush=True)


def until(condition, seconds, step=0.5):
    start = time.monotonic()
    while not condition():
        if time.monotonic() - start > seconds:
            return None
        time.sleep(step)
    return time.monotonic() - start


def within(name, condition, seconds):
    took = until(condition, seconds)
    check(name, took is not None, f"not within {seconds} s" if took is None else f"{took:.1f} s")


def booted():
    network("nft", "-f", "-", stdin=NFT)
    if until(lambda: sh("docker", "exec", NAME, "/system/bin/getprop", "sys.boot_completed") == "1", 240, 1) is None:
        sys.exit("smoke: Android did not boot")
    variables = script("cat /proc/$(pidof system_server)/environ").split("\0")
    environment[:] = [v for v in variables if re.match(r"(PATH|ANDROID_(ROOT|DATA|ART_ROOT|I18N_ROOT|TZDATA_ROOT)|\w*CLASSPATH)=", v)]
    listed = re.findall(r"package:(\S+) uid:(\d+)", android("/system/bin/pm", "list", "packages", "-U"))
    uids.update({name: int(uid) for name, uid in listed})


def restart():
    sh("docker", "restart", NAME)
    booted()


def mode(value):
    android("/system/bin/settings", "put", "global", "popcan_gcm_mode", value)


def identity():
    row = android("/system/bin/content", "query", "--uri", CHECKIN)
    return {key: value for key, value in re.findall(r"(androidId|securityToken|lastCheckin)=(-?\d+)", row) if value != "0"}


def quiet(secrets):
    forms = set()
    for value in secrets:
        number = int(value)
        forms |= {value, str(number % 2**64), f"{number % 2**64:x}"}
    lines = log()
    found = [line for line in lines if any(form in line for form in forms)]
    return len(lines) > 1000 and not found, f"{len(found)} of {len(lines)} lines"


def versions():
    return {p: int(re.search(r"versionCode=(\d+)", script(f"dumpsys package {p}"))[1]) for p in (GMS, VENDING)}


def installed():
    for package in (GMS, VENDING):
        dump = script(f"dumpsys package {package}")
        check(f"{package} is a privileged system app", "codePath=/system/priv-app/" in dump and "PRIVILEGED" in dump)
    complaints = [line for line in log() if "privileged permission allowlist" in line and (GMS in line or VENDING in line)]
    check("the allowlist covers every privileged permission", not complaints, complaints[:3])


secrets = set()


def remember():
    found = identity()
    secrets.update(found[key] for key in ("androidId", "securityToken") if key in found)
    return found


def real():
    within("real checks in on the first boot", lambda: "lastCheckin" in identity(), 120)
    within("real connects to port 5228", connected, 60)
    time.sleep(10)
    remember()
    check("the number and the token of the device are known to the test", len(secrets) == 2)
    good, detail = quiet(secrets)
    check("neither of them is in the log", good, detail)
    lines = [line for line in log() if re.search(r" microG *: ", line)]
    check("microG still says where something failed", bool(lines), lines[:1])


def off_while_running():
    mode("off")
    within("off closes the connection without a restart", lambda: not connected(), 60)
    at = packets(GMS)
    time.sleep(60)
    check("off sends nothing for a minute", packets(GMS) - at < 5 and not connected(), packets(GMS) - at)


def off_after_restart():
    before = identity()
    restart()
    time.sleep(90)
    check("off after a restart sends nothing", packets(GMS) == 0 and packets(VENDING) == 0 and not connected(), f"{packets(GMS)} gms, {packets(VENDING)} vending")
    check("off after a restart leaves the check-in alone", identity() == before)


def off_from_nothing():
    android("/system/bin/pm", "clear", GMS)
    restart()
    time.sleep(60)
    for action in ("android.intent.action.BOOT_COMPLETED", "org.microg.gms.gcm.FORCE_TRY_RECONNECT"):
        android("/system/bin/am", "broadcast", "-a", action, "-n", f"{GMS}/org.microg.gms.gcm.TriggerReceiver")
    android("/system/bin/am", "broadcast", "-a", "android.provider.Telephony.SECRET_CODE", "-n", f"{GMS}/org.microg.gms.checkin.TriggerReceiver")
    for service in ("checkin.CheckinService --ez force true", "gcm.McsService -a org.microg.gms.gcm.mcs.CONNECT"):
        script(f"am start-foreground-service -n {GMS}/org.microg.gms.{service}")
    time.sleep(30)
    check("off without a check-in never makes one", identity() == {} and packets(GMS) == 0 and not connected(), packets(GMS))


def real_again():
    mode("real")
    within("real checks in again without a restart", lambda: "lastCheckin" in identity(), 120)
    within("real connects again without a restart", connected, 60)
    remember()
    restart()
    within("real connects after a restart", connected, 120)
    time.sleep(10)


def synthetic():
    mode("synthetic")
    restart()
    within("synthetic keeps the push connection, as the README says", connected, 120)


def off_while_connecting():
    mode("off")
    until(lambda: not connected(), 60)
    time.sleep(5)
    network("nft", "-f", "-", stdin=f"add table inet hold\nadd chain inet hold out {{ type filter hook output priority 0; }}\nadd rule inet hold out meta skuid {uids[GMS]} tcp dport {{ 5228, 443 }} drop\n")
    mode("real")
    within("real tries to connect while the network holds it back", lambda: connected("syn-sent"), 60)
    mode("off")
    time.sleep(3)
    network("nft", "delete", "table", "inet", "hold")
    time.sleep(40)
    at = packets(GMS)
    time.sleep(20)
    check("off stops a connection that was being made", not connected() and packets(GMS) == at, f"connected: {connected()}, {packets(GMS) - at} packets")


def registrations():
    sh("docker", "cp", f"{WORK}/new/probe.apk", f"{NAME}:/data/local/tmp/probe.apk")
    answer = android("/system/bin/pm", "install", "-r", "/data/local/tmp/probe.apk")
    check("the app that asks for push is installed", "Success" in answer, answer[-160:])
    mode("off")
    time.sleep(3)
    answer = replies(probe())
    check("off refuses an app", answer == "{SERVICE_NOT_AVAILABLE=1}", answer)
    mode("synthetic")
    time.sleep(3)
    answer = replies(probe())
    check("synthetic gives an app a token made on the phone", answer == "{local=1}", answer)
    android("/system/bin/content", "update", "--uri", SETTINGS + "gcm", "--bind", "gcm_confirm_new_apps:b:true")
    answer = replies(probe())
    check("synthetic does so too when new apps have to be confirmed", answer == "{local=1}", answer)
    android("/system/bin/content", "update", "--uri", SETTINGS + "gcm", "--bind", "gcm_confirm_new_apps:b:false")
    answer = replies(probe("-e", "delete", "1"))
    check("synthetic deletes that token", answer == "{unregistered=1}", answer)


def off_while_registering():
    mode("real")
    within("real connects before the registrations", connected, 120)
    asked = probe("-e", "count", "20")
    time.sleep(3)
    mode("off")
    time.sleep(3)
    at = packets(GMS)
    answer = replies(asked)
    time.sleep(12)
    sent = packets(GMS) - at
    check("off stops registrations that wait for their turn", sent == 0, f"{sent} packets")
    count = sum(int(n) for n in re.findall(r"=(\d+)", answer))
    check("every one of them gets an answer", count == 20 and "SERVICE_NOT_AVAILABLE" in answer, answer)


def upgrade():
    before = versions()
    for package, name in ((GMS, "gms"), (VENDING, "vending")):
        sh("docker", "cp", f"{WORK}/old/{name}.apk", f"{NAME}:/data/local/tmp/{name}.apk")
        answer = android("/system/bin/pm", "install", "-r", f"/data/local/tmp/{name}.apk")
        check(f"Android refuses the first release of {name} as a downgrade", "INSTALL_FAILED_VERSION_DOWNGRADE" in answer, answer[-160:])
    check("the versions are unchanged", versions() == before, before)


def upgrade_from_first():
    before = versions()
    for name in ("gms", "vending"):
        sh("docker", "cp", f"{WORK}/new/{name}.apk", f"{NAME}:/data/local/tmp/{name}.apk")
        answer = android("/system/bin/pm", "install", "-r", f"/data/local/tmp/{name}.apk")
        check(f"Android installs this build of {name} over the first release", "Success" in answer, answer[-160:])
    after = versions()
    check("both version codes went up", all(after[p] > before[p] for p in before), f"{before} to {after}")


def silent():
    good, detail = quiet(secrets)
    check("no device number or token is in the log", good, detail)
    crashes = android("/system/bin/logcat", "-d", "-b", "crash")
    check("nothing crashed", GMS not in crashes and VENDING not in crashes, crashes[:500])


def phone(image, *steps):
    sh("docker", "rm", "-f", NAME)
    sh("docker", "volume", "rm", f"{NAME}-data")
    boot = subprocess.run(["bash", f"{WORK}/boot.sh"], env={**os.environ, "IMAGE": image, "NAME": NAME, "ADB_KEY": "", "ADB_PORT": ""}, capture_output=True, text=True)
    if boot.returncode != 0:
        sys.exit(f"smoke: {boot.stderr.strip()}")
    booted()
    for step in steps:
        print(f"-- {step.__name__}", flush=True)
        try:
            step()
        except Exception as error:
            check(f"{step.__name__} ran to its end", False, repr(error))


try:
    phone(f"{NAME}:old", upgrade_from_first)
    phone(f"{NAME}:new", installed, real, off_while_running, off_after_restart, off_from_nothing, real_again, off_while_connecting, registrations, off_while_registering, synthetic, silent, upgrade)
finally:
    if not KEEP:
        sh("docker", "rm", "-f", NAME)
        sh("docker", "volume", "rm", f"{NAME}-data")
print(f"smoke: {len(passed)} passed, {len(failed)} failed")
sys.exit(1 if failed else 0)
