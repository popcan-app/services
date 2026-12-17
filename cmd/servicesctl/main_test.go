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

func TestCheckAPKRefusesWhatItCannotVouchFor(t *testing.T) {
	for name, entry := range map[string]string{"no dex files": "resources.arsc", "malformed dex file": "classes2.dex"} {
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
		{"[revisions]\n\"0.3.17.250932\" = 2\n\"0.3.18.252432\" = 11\n", "latest", "0.3.18.252432-r11"},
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

	write(t, filepath.Join(dir, "revisions.toml"), "[revisions]\n\"0.3.18.252432\" = 20\n", 0o600)
	if out, err := script(t, dir, "scripts/resolve.sh", env, "latest", "arm64"); err == nil {
		t.Errorf("revision 20 was accepted: %s", out)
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
