package main

import (
	"archive/zip"
	"bytes"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

const releaseCert = "f0e672af4dda73004c2493a2e5b45642935fad005731cf491049abf542e62910"

var jobHeader = regexp.MustCompile(`(?m)^  ([a-z0-9-]+):$`)

func workflowJobs(t *testing.T, path string) map[string]string {
	t.Helper()
	src, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	_, body, ok := strings.Cut(string(src), "\njobs:\n")
	if !ok {
		t.Fatalf("%s has no jobs", path)
	}
	jobs := make(map[string]string)
	at := jobHeader.FindAllStringSubmatchIndex(body, -1)
	for i, m := range at {
		end := len(body)
		if i+1 < len(at) {
			end = at[i+1][0]
		}
		jobs[body[m[2]:m[3]]] = body[m[1]:end]
	}
	return jobs
}

func TestTheUpstreamBuildSeesNoSecrets(t *testing.T) {
	t.Parallel()
	built, signed := 0, 0
	for name, job := range workflowJobs(t, "../../.github/workflows/build.yml") {
		if strings.Contains(job, "scripts/fetch.sh") || strings.Contains(job, "scripts/build.sh") {
			built++
			for _, banned := range []string{"secrets.", "secrets:", "github.token", ": write", "environment:", "actions/cache"} {
				if strings.Contains(job, banned) {
					t.Errorf("job %s runs upstream code and has %q", name, banned)
				}
			}
		}
		if strings.Contains(job, "scripts/package.sh") {
			signed++
			if !strings.Contains(job, "environment: release") {
				t.Errorf("job %s signs outside the release environment", name)
			}
		}
	}
	if built != 1 || signed != 1 {
		t.Errorf("%d jobs build and %d sign, want one each", built, signed)
	}
}

func TestAPushBuildsOnlyChangedPackages(t *testing.T) {
	t.Parallel()
	src, err := os.ReadFile("../../.github/workflows/build.yml")
	if err != nil {
		t.Fatal(err)
	}
	const want = "    paths:\n      - patches/**\n      - scripts/build.sh\n      - revisions.toml\n\n"
	if !strings.Contains(string(src), want) {
		t.Error("the push trigger lists other paths")
	}
}

type signing struct {
	dir string
	env []string
}

func newSigning(t *testing.T, cert string) signing {
	t.Helper()
	dir := t.TempDir()
	tools := filepath.Join(dir, "sdk/build-tools/36.0.0")
	guard := "#!/bin/sh\n[ -z \"${POPCAN_SIGNING_KEY_PK8_B64:-}\" ] || { echo leaked >&2; exit 9; }\n"
	write(t, filepath.Join(tools, "zipalign"), guard+"cp \"$4\" \"$5\"\n", 0o755)
	write(t, filepath.Join(tools, "apksigner"), guard+"echo \"$1\" >>\""+dir+"/calls\"\n[ \"$1\" != verify ] || echo 'Signer #1 certificate SHA-256 digest: "+cert+"'\n", 0o755)
	write(t, filepath.Join(tools, "aapt2"), guard+`case "$3" in
*gms-*) echo "package: name='com.google.android.gms' versionCode='252432542' versionName='0.3.18.252432-r2'" ;;
*) echo "package: name='com.android.vending' versionCode='84023142' versionName='40'" ;;
esac
`, 0o755)
	for _, name := range []string{"gms", "vending"} {
		writeZip(t, filepath.Join(dir, "unsigned", name+"-0.3.18.252432-r2-arm64.apk"), "classes.dex", name)
	}
	s := signing{dir: dir, env: []string{
		"ANDROID_HOME=" + filepath.Join(dir, "sdk"),
		"POPCAN_SIGNING_KEY_PK8_B64=" + base64.StdEncoding.EncodeToString([]byte("key")),
		"POPCAN_SIGNING_CERT_PEM_B64=" + base64.StdEncoding.EncodeToString([]byte("cert")),
	}}
	s.sums(t, "gms", "vending")
	return s
}

func (s signing) sums(t *testing.T, names ...string) {
	t.Helper()
	var sums strings.Builder
	for _, name := range names {
		file := name + "-0.3.18.252432-r2-arm64.apk"
		data, err := os.ReadFile(filepath.Join(s.dir, "unsigned", file))
		if err != nil {
			t.Fatal(err)
		}
		fmt.Fprintf(&sums, "%x  %s\n", sha256.Sum256(data), file)
	}
	write(t, filepath.Join(s.dir, "unsigned/UNSIGNED-arm64.txt"), sums.String(), 0o600)
}

func (s signing) run(t *testing.T) (string, error) {
	t.Helper()
	pkg, err := filepath.Abs("../../scripts/package.sh")
	if err != nil {
		t.Fatal(err)
	}
	cmd := exec.CommandContext(t.Context(), "bash", pkg, "0.3.18.252432-r2", "arm64", "unsigned", "dist")
	cmd.Dir = s.dir
	cmd.Env = append(os.Environ(), s.env...)
	out, err := cmd.CombinedOutput()
	return string(out), err
}

func writeZip(t *testing.T, path, entry, content string) {
	t.Helper()
	var raw bytes.Buffer
	archive := zip.NewWriter(&raw)
	w, err := archive.Create(entry)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := w.Write([]byte(content)); err != nil {
		t.Fatal(err)
	}
	if err := archive.Close(); err != nil {
		t.Fatal(err)
	}
	write(t, path, raw.String(), 0o600)
}

func (s signing) signed() bool {
	calls, _ := os.ReadFile(filepath.Join(s.dir, "calls"))
	return strings.Contains(string(calls), "sign\n")
}

func TestPackageSignsWhatWasHandedOver(t *testing.T) {
	t.Parallel()
	s := newSigning(t, releaseCert)
	if out, err := s.run(t); err != nil {
		t.Fatal(out, err)
	}
	raw, err := os.ReadFile(filepath.Join(s.dir, "dist/metadata-arm64.json"))
	if err != nil {
		t.Fatal(err)
	}
	var meta struct {
		Packages []struct {
			Package     string
			VersionCode int
		}
	}
	if err := json.Unmarshal(raw, &meta); err != nil {
		t.Fatal(err)
	}
	if len(meta.Packages) != 2 || meta.Packages[0].Package != "com.google.android.gms" || meta.Packages[1].VersionCode != 84023142 {
		t.Errorf("%+v", meta)
	}
	sums, err := os.ReadFile(filepath.Join(s.dir, "dist/SHA256SUMS-arm64.txt"))
	if err != nil || strings.Count(string(sums), "\n") != 3 {
		t.Errorf("%q, %v", sums, err)
	}
}

func TestPackageRefusesBeforeSigning(t *testing.T) {
	t.Parallel()
	for name, spoil := range map[string]func(*testing.T, *signing){
		"a changed file": func(t *testing.T, s *signing) {
			writeZip(t, filepath.Join(s.dir, "unsigned/gms-0.3.18.252432-r2-arm64.apk"), "classes.dex", "other")
		},
		"a file without a checksum": func(t *testing.T, s *signing) { s.sums(t, "gms") },
		"a foreign library": func(t *testing.T, s *signing) {
			writeZip(t, filepath.Join(s.dir, "unsigned/gms-0.3.18.252432-r2-arm64.apk"), "lib/x86/liba.so", "a")
			s.sums(t, "gms", "vending")
		},
		"no key": func(_ *testing.T, s *signing) { s.env = s.env[:1] },
	} {
		s := newSigning(t, releaseCert)
		spoil(t, &s)
		if out, err := s.run(t); err == nil || s.signed() {
			t.Errorf("%s: %s, %v", name, out, err)
		}
	}
}

func TestPackageRefusesAnotherSigner(t *testing.T) {
	t.Parallel()
	s := newSigning(t, strings.Repeat("0", 64))
	if out, err := s.run(t); err == nil || !strings.Contains(out, "not the Popcan Services certificate") {
		t.Errorf("%s, %v", out, err)
	}
	if files, _ := filepath.Glob(filepath.Join(s.dir, "dist/*")); len(files) != 0 {
		t.Errorf("left %v", files)
	}
}

func TestCollectHandsOverBothPackages(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	collect, err := filepath.Abs("../../scripts/collect.sh")
	if err != nil {
		t.Fatal(err)
	}
	write(t, filepath.Join(dir, "gmscore/play-services-core/build/outputs/apk/vtmDefault/release/core.apk"), "gms", 0o600)
	if out, err := script(t, dir, collect, nil, "1", "arm64", "unsigned"); err == nil {
		t.Errorf("a missing package was accepted: %s", out)
	}
	write(t, filepath.Join(dir, "gmscore/vending-app/build/outputs/apk/default/release/vending.apk"), "vending", 0o600)
	if out, err := script(t, dir, collect, nil, "1", "arm64", "unsigned"); err != nil {
		t.Fatal(out, err)
	}
	got, err := os.ReadFile(filepath.Join(dir, "unsigned/UNSIGNED-arm64.txt"))
	want := fmt.Sprintf("%x  gms-1-arm64.apk\n%x  vending-1-arm64.apk\n", sha256.Sum256([]byte("gms")), sha256.Sum256([]byte("vending")))
	if err != nil || string(got) != want {
		t.Errorf("%q, %v", got, err)
	}
}

func TestPublishReplacesAnUnfinishedDraft(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	publish, err := filepath.Abs("../../scripts/publish.sh")
	if err != nil {
		t.Fatal(err)
	}
	write(t, filepath.Join(dir, "releases.json"), `[
		{"id": 1, "tag_name": "0.3.18.252432-r2", "draft": true},
		{"id": 2, "tag_name": "0.3.17.252432", "draft": false},
		{"id": 3, "tag_name": "0.3.18.252432", "draft": true}
	]`, 0o600)
	write(t, filepath.Join(dir, "dist/a.apk"), "a", 0o600)
	write(t, filepath.Join(dir, "bin/gh"), "#!/bin/sh\ncase \"$*\" in\n*--paginate*) cat \""+dir+"/releases.json\" ;;\n*) echo \"$1 $2 $3\" >>\""+dir+"/calls\" ;;\nesac\n", 0o755)
	env := []string{"GH_REPO=popcan-app/services", "GITHUB_SHA=new", "PATH=" + filepath.Join(dir, "bin") + ":" + os.Getenv("PATH")}
	if out, err := script(t, dir, publish, env, "0.3.18.252432-r2", "dist", "notes.md"); err != nil {
		t.Fatal(out, err)
	}
	if out, err := script(t, dir, publish, env, "0.3.17.252432", "dist", "notes.md"); err == nil {
		t.Errorf("a published version was published again: %s", out)
	}
	got, err := os.ReadFile(filepath.Join(dir, "calls"))
	want := "api -X DELETE\nrelease create 0.3.18.252432-r2\nrelease edit 0.3.18.252432-r2\n"
	if err != nil || string(got) != want {
		t.Errorf("%q, %v", got, err)
	}
}
