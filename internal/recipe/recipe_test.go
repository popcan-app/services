package recipe

import (
	"strings"
	"testing"
)

func TestResolveRelease(t *testing.T) {
	refs := []byte(`[
		{"ref": "refs/tags/v0.3.16.244735", "object": {"sha": "1111111111111111111111111111111111111111"}},
		{"ref": "refs/tags/v0.3.18.252432", "object": {"sha": "f686900c68aa84d1605b52304f6615f3593c6f50"}},
		{"ref": "refs/tags/v0.3.18.252432-beta", "object": {"sha": "2222222222222222222222222222222222222222"}}
	]`)

	cases := []struct {
		name    string
		refs    []byte
		target  string
		arches  []string
		wantTag string
		wantErr bool
	}{
		{
			name:    "latest picks highest stable",
			refs:    refs,
			target:  "latest",
			arches:  []string{"x86_64", "arm64"},
			wantTag: "v0.3.18.252432",
		},
		{
			name:    "explicit without v",
			refs:    refs,
			target:  "0.3.16.244735",
			arches:  []string{"arm64"},
			wantTag: "v0.3.16.244735",
		},
		{
			name:    "rejects bad arch",
			refs:    refs,
			target:  "latest",
			arches:  []string{"riscv64"},
			wantErr: true,
		},
		{
			name:    "rejects traversal tag",
			refs:    refs,
			target:  "../evil",
			arches:  []string{"x86_64"},
			wantErr: true,
		},
		{
			name:    "rejects empty refs",
			refs:    nil,
			target:  "latest",
			wantErr: true,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, err := ResolveRelease(tc.refs, tc.target, tc.arches)
			if tc.wantErr {
				if err == nil {
					t.Fatalf("expected error, got %+v", got)
				}
				return
			}
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if got[0].Tag != tc.wantTag {
				t.Fatalf("tag = %q, want %q", got[0].Tag, tc.wantTag)
			}
		})
	}
}

func TestValidateScriptsAndPatchesErrors(t *testing.T) {
	if err := ValidateBuildScript([]byte("echo nope")); err == nil {
		t.Fatal("expected ValidateBuildScript error")
	}
	if err := ValidatePackageScript([]byte("echo nope")); err == nil {
		t.Fatal("expected ValidatePackageScript error")
	}

	badPatch := PatchFile{
		Name:    "01-headless-defaults.patch",
		Content: []byte("diff --git a/../etc/passwd b/../etc/passwd\n"),
	}
	_, err := ValidatePatchSet([]PatchFile{
		badPatch,
		{Name: "02-popcan-push-policy-and-jitter.patch", Content: []byte("x")},
		{Name: "03-mcs-standby-handoff.patch", Content: []byte("x")},
		{Name: "04-build-diet-and-abi.patch", Content: []byte("x")},
	})
	if err == nil || !strings.Contains(err.Error(), "unsafe diff path") {
		t.Fatalf("expected unsafe diff path error, got %v", err)
	}
}

func FuzzResolveRelease(f *testing.F) {
	f.Add([]byte(`[{"ref":"refs/tags/v0.3.18.252432","object":{"sha":"f686900c68aa84d1605b52304f6615f3593c6f50"}}]`), "latest", "x86_64")
	f.Add([]byte(`[]`), "../bad", "arm64")
	f.Fuzz(func(t *testing.T, refsJSON []byte, target string, arch string) {
		entries, err := ResolveRelease(refsJSON, target, []string{arch})
		if err != nil {
			return
		}
		if len(entries) != 1 || entries[0].Tag == "" || len(entries[0].Commit) != 40 {
			t.Fatalf("invalid entry returned: %+v", entries)
		}
	})
}

func FuzzValidatePatchSet(f *testing.F) {
	f.Add([]byte("diff --git a/foo.txt b/foo.txt\n@@ -1 +1 @@\n-a\n+b\n"))
	f.Add([]byte("diff --git a/../escape b/../escape\n"))
	f.Fuzz(func(t *testing.T, raw []byte) {
		_, _ = parseDiffPaths(raw)
	})
}
