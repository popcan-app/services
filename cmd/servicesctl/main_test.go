package main

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/popcan-app/services/internal/recipe"
)

func TestCheckRecipeOnRepo(t *testing.T) {
	var out bytes.Buffer
	if err := run(context.Background(), []string{"check-recipe", "../.."}, &out); err != nil {
		t.Fatalf("check-recipe failed: %v", err)
	}
	if !strings.Contains(out.String(), "patches valid") {
		t.Fatalf("unexpected output: %q", out.String())
	}
}

func TestUnknownSubcommand(t *testing.T) {
	var out bytes.Buffer
	if err := run(context.Background(), []string{"bogus"}, &out); err == nil {
		t.Fatal("expected error for unknown subcommand")
	}
}

func TestAuthorizeOnlyGitHubAPI(t *testing.T) {
	for url, want := range map[string]string{
		refsEndpoint: "Bearer t",
		"https://raw.githubusercontent.com/microg/GmsCore/x": "",
		"http://api.github.com/repos":                        "",
		"https://api.github.com.example.com/repos":           "",
	} {
		req, err := http.NewRequestWithContext(t.Context(), http.MethodGet, url, nil)
		if err != nil {
			t.Fatal(err)
		}
		authorize(req, "t")
		if got := req.Header.Get("Authorization"); got != want {
			t.Errorf("%s: %q, want %q", url, got, want)
		}
	}
}

func TestCheckAPKWithoutCode(t *testing.T) {
	path := filepath.Join(t.TempDir(), "app.apk")
	var raw bytes.Buffer
	if err := zip.NewWriter(&raw).Close(); err != nil {
		t.Fatal(err)
	}
	write(t, path, raw.String(), 0o600)
	if err := run(t.Context(), []string{"check-apk", path}, &bytes.Buffer{}); err == nil || !strings.Contains(err.Error(), "no dex files") {
		t.Fatal(err)
	}
}

func TestCheckAPKRefusesWhatItCannotVouchFor(t *testing.T) {
	for name, entry := range map[string]string{"malformed dex file": "classes2.dex", "assets/plugin.bin: malformed dex file": "assets/plugin.bin"} {
		path := filepath.Join(t.TempDir(), "app.apk")
		var raw bytes.Buffer
		archive := zip.NewWriter(&raw)
		w, err := archive.Create(entry)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := w.Write([]byte("dex\n035")); err != nil {
			t.Fatal(err)
		}
		if err := archive.Close(); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, raw.Bytes(), 0o600); err != nil {
			t.Fatal(err)
		}
		err = run(t.Context(), []string{"check-apk", path}, &bytes.Buffer{})
		if err == nil || !strings.Contains(err.Error(), name) {
			t.Errorf("%s: %v", entry, err)
		}
	}
}

const refs = `[
	{"ref": "refs/tags/v0.3.18.252432", "object": {"sha": "f686900c68aa84d1605b52304f6615f3593c6f50"}},
	{"ref": "refs/tags/v0.3.16.1.252432", "object": {"sha": "2222222222222222222222222222222222222222"}},
	{"ref": "refs/tags/v0.3.17.250932", "object": {"sha": "1111111111111111111111111111111111111111"}}
]`

func script(t *testing.T, dir, name string, env []string, args ...string) (string, error) {
	t.Helper()
	cmd := exec.CommandContext(t.Context(), "bash", append([]string{name}, args...)...)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), env...)
	out, err := cmd.Output()
	return string(out), err
}

func write(t *testing.T, path, content string, mode os.FileMode) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), mode); err != nil {
		t.Fatal(err)
	}
}

func TestResolveScriptAgreesWithServicesctl(t *testing.T) {
	src, err := os.ReadFile("../../scripts/resolve.sh")
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	write(t, filepath.Join(dir, "scripts/resolve.sh"), string(src), 0o755)
	write(t, filepath.Join(dir, "refs.json"), refs, 0o600)
	write(t, filepath.Join(dir, "bin/curl"), "#!/bin/sh\ncat "+filepath.Join(dir, "refs.json")+"\n", 0o755)
	env := []string{"PATH=" + filepath.Join(dir, "bin") + ":" + os.Getenv("PATH")}

	for _, tc := range []struct{ revisions, target, version string }{
		{"[revisions]\n", "latest", "0.3.18.252432"},
		{"[revisions]\n\"0.3.18.252432\" = 2\n", "latest", "0.3.18.252432-r2"},
		{"[revisions]\n\"0.3.18.252432\" = 2\n", "0.3.17.250932", "0.3.17.250932"},
		{"[revisions]\n\"0.3.17.250932\" = 2\n\"0.3.18.252432\" = 9\n", "latest", "0.3.18.252432-r9"},
		{"[revisions]\n\"0.3.16.1.252432\" = 3\n", "v0.3.16.1.252432", "0.3.16.1.252432-r3"},
	} {
		write(t, filepath.Join(dir, "revisions.toml"), tc.revisions, 0o600)
		out, err := script(t, dir, "scripts/resolve.sh", env, tc.target, "arm64")
		if err != nil {
			t.Fatal(err)
		}
		var got []recipe.ReleaseEntry
		if err := json.Unmarshal([]byte(out), &got); err != nil {
			t.Fatal(err)
		}
		revisions, err := recipe.ParseRevisions([]byte(tc.revisions))
		if err != nil {
			t.Fatal(err)
		}
		want, err := recipe.ResolveRelease([]byte(refs), tc.target, []string{"arm64"})
		if err != nil {
			t.Fatal(err)
		}
		if len(got) != 1 || got[0] != want[0].Revised(revisions) || got[0].Version != tc.version {
			t.Errorf("%q %s: %+v, want %s", tc.revisions, tc.target, got, tc.version)
		}
	}

	write(t, filepath.Join(dir, "revisions.toml"), "[revisions]\n\"0.3.18.252432\" = 10\n", 0o600)
	if out, err := script(t, dir, "scripts/resolve.sh", env, "latest", "arm64"); err == nil {
		t.Errorf("revision 10 was accepted: %s", out)
	}
}

func TestResolveScriptPrefersThePointRelease(t *testing.T) {
	src, err := os.ReadFile("../../scripts/resolve.sh")
	if err != nil {
		t.Fatal(err)
	}
	const point = `[
		{"ref": "refs/tags/v0.3.18.1.252432", "object": {"sha": "2222222222222222222222222222222222222222"}},
		{"ref": "refs/tags/v0.3.18.252432", "object": {"sha": "f686900c68aa84d1605b52304f6615f3593c6f50"}}
	]`
	dir := t.TempDir()
	write(t, filepath.Join(dir, "scripts/resolve.sh"), string(src), 0o755)
	write(t, filepath.Join(dir, "revisions.toml"), "[revisions]\n", 0o600)
	write(t, filepath.Join(dir, "refs.json"), point, 0o600)
	write(t, filepath.Join(dir, "bin/curl"), "#!/bin/sh\ncat "+filepath.Join(dir, "refs.json")+"\n", 0o755)
	out, err := script(t, dir, "scripts/resolve.sh", []string{"PATH=" + filepath.Join(dir, "bin") + ":" + os.Getenv("PATH")}, "latest", "arm64")
	if err != nil || !strings.Contains(out, `"version":"0.3.18.1.252432"`) {
		t.Errorf("%s, %v", out, err)
	}
	entries, err := recipe.ResolveRelease([]byte(point), "latest", []string{"arm64"})
	if err != nil || entries[0].Version != "0.3.18.1.252432" {
		t.Errorf("%+v, %v", entries, err)
	}
}

func TestFetchPatchesAnExistingCheckoutAgain(t *testing.T) {
	dir := t.TempDir()
	upstream, checkout := filepath.Join(dir, "upstream"), filepath.Join(dir, "gmscore")
	git := func(args ...string) {
		t.Helper()
		if err := runGit(t.Context(), upstream, append([]string{"-c", "user.name=Popcan", "-c", "user.email=noreply@popcan.app"}, args...)...); err != nil {
			t.Fatal(err)
		}
	}
	write(t, filepath.Join(upstream, "file.txt"), "upstream\n", 0o600)
	git("init", "-q")
	git("add", "-A")
	git("commit", "-qm", "upstream")
	git("tag", "v0.3.18.252432")
	if err := runGit(t.Context(), dir, "clone", "-q", upstream, checkout); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"fetch.sh", "apply-patches.sh"} {
		src, err := os.ReadFile(filepath.Join("../../scripts", name))
		if err != nil {
			t.Fatal(err)
		}
		write(t, filepath.Join(dir, "recipe/scripts", name), string(src), 0o755)
	}
	for _, want := range []string{"first", "second"} {
		write(t, filepath.Join(dir, "recipe/patches/01.patch"), "diff --git a/file.txt b/file.txt\n--- a/file.txt\n+++ b/file.txt\n@@ -1 +1 @@\n-upstream\n+"+want+"\n", 0o600)
		if _, err := script(t, dir, filepath.Join(dir, "recipe/scripts/fetch.sh"), []string{"GMSCORE_ROOT=" + checkout}, "v0.3.18.252432"); err != nil {
			t.Fatal(err)
		}
		got, err := os.ReadFile(filepath.Join(checkout, "file.txt"))
		if err != nil || string(got) != want+"\n" {
			t.Errorf("%q, %v, want %q", got, err, want)
		}
	}
}

func TestDraftsOfAnotherCommitAreDropped(t *testing.T) {
	dir := t.TempDir()
	drop, err := filepath.Abs("../../scripts/drop-stale-drafts.sh")
	if err != nil {
		t.Fatal(err)
	}
	write(t, filepath.Join(dir, "releases.json"), `[
		{"id": 1, "tag_name": "0.3.18.252432-r2", "draft": true, "target_commitish": "old"},
		{"id": 2, "tag_name": "0.3.18.252432-r2", "draft": true, "target_commitish": "new"},
		{"id": 3, "tag_name": "0.3.18.252432-r2", "draft": false, "target_commitish": "old"},
		{"id": 4, "tag_name": "0.3.18.252432", "draft": true, "target_commitish": "old"}
	]`, 0o600)
	write(t, filepath.Join(dir, "bin/gh"), "#!/bin/sh\ncase \"$*\" in\n*DELETE*) echo \"$*\" >>\""+dir+"/deleted\" ;;\n*) cat \""+dir+"/releases.json\" ;;\nesac\n", 0o755)
	env := []string{"GH_REPO=popcan-app/services", "PATH=" + filepath.Join(dir, "bin") + ":" + os.Getenv("PATH")}
	if out, err := script(t, dir, drop, env, "0.3.18.252432-r2", "new"); err != nil {
		t.Fatal(out, err)
	}
	got, err := os.ReadFile(filepath.Join(dir, "deleted"))
	if err != nil || string(got) != "api -X DELETE repos/popcan-app/services/releases/1\n" {
		t.Errorf("%q, %v", got, err)
	}
}

func TestChangedPatchesNeedANewRevision(t *testing.T) {
	dir := t.TempDir()
	git := func(args ...string) {
		t.Helper()
		if err := runGit(t.Context(), dir, append([]string{"-c", "user.name=Popcan", "-c", "user.email=noreply@popcan.app"}, args...)...); err != nil {
			t.Fatal(err)
		}
	}
	check, err := filepath.Abs("../../scripts/check-revision.sh")
	if err != nil {
		t.Fatal(err)
	}
	released := func(version string) error {
		_, err := script(t, dir, check, nil, version, dir)
		return err
	}
	commit := func(path string) {
		t.Helper()
		write(t, filepath.Join(dir, path), path+" changed", 0o600)
		git("add", "-A")
		git("commit", "-qm", "change")
	}

	git("init", "-q")
	write(t, filepath.Join(dir, "scripts/build.sh"), "build", 0o600)
	commit("patches/01.patch")
	if err := released("0.3.18.252432"); err != nil {
		t.Errorf("a version without a release: %v", err)
	}
	git("tag", "0.3.18.252432")
	commit("README.md")
	if err := released("0.3.18.252432"); err != nil {
		t.Errorf("unchanged patches: %v", err)
	}
	commit("patches/02.patch")
	if err := released("0.3.18.252432"); err == nil {
		t.Error("changed patches were accepted under a released version")
	}
	if err := released("0.3.18.252432-r2"); err != nil {
		t.Errorf("a new revision: %v", err)
	}
}
