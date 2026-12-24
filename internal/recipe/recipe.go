package recipe

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"
)

const MaxInputBytes = 4 << 20

var SupportedArches = []string{"x86_64", "arm64"}

type ReleaseEntry struct {
	Version  string `json:"version"`
	Revision int    `json:"revision"`
	Tag      string `json:"tag"`
	Commit   string `json:"commit"`
	Arch     string `json:"arch"`
}

const MaxRevision = 9

func (e ReleaseEntry) Revised(revisions map[string]int) ReleaseEntry {
	e.Revision = max(revisions[e.Version], 1)
	if e.Revision > 1 {
		e.Version += "-r" + strconv.Itoa(e.Revision)
	}
	return e
}

func ParseRevisions(src []byte) (map[string]int, error) {
	if len(src) > MaxInputBytes {
		return nil, fmt.Errorf("revisions size %d out of range", len(src))
	}
	lines := strings.Split(strings.TrimSuffix(string(src), "\n"), "\n")
	if lines[0] != "[revisions]" {
		return nil, errors.New("revisions.toml must start with [revisions]")
	}
	revisions := make(map[string]int)
	for i, line := range lines[1:] {
		key, value, _ := strings.Cut(line, " = ")
		version, opened := strings.CutPrefix(key, `"`)
		version, closed := strings.CutSuffix(version, `"`)
		revision, err := strconv.Atoi(value)
		_, known := parseReleaseParts("v" + version)
		if !opened || !closed || !known || err != nil || strconv.Itoa(revision) != value || revision < 2 || revision > MaxRevision {
			return nil, fmt.Errorf(`revisions.toml line %d: expected "<upstream version>" = <2 to %d>`, i+2, MaxRevision)
		}
		if _, dup := revisions[version]; dup {
			return nil, fmt.Errorf("revisions.toml line %d: %s appears twice", i+2, version)
		}
		revisions[version] = revision
	}
	return revisions, nil
}

type PatchFile struct {
	Name    string
	Content []byte
}

type gitRef struct {
	Ref    string `json:"ref"`
	Object struct {
		SHA string `json:"sha"`
	} `json:"object"`
}

func ResolveRelease(refsJSON []byte, target string, arches []string) ([]ReleaseEntry, error) {
	if len(refsJSON) == 0 || len(refsJSON) > MaxInputBytes {
		return nil, fmt.Errorf("refs payload length %d out of range", len(refsJSON))
	}
	if len(arches) == 0 {
		arches = SupportedArches
	}
	for _, a := range arches {
		if !slices.Contains(SupportedArches, a) {
			return nil, fmt.Errorf("unsupported arch %q", a)
		}
	}

	var refs []gitRef
	if err := json.Unmarshal(refsJSON, &refs); err != nil {
		return nil, fmt.Errorf("decode refs json: %w", err)
	}

	wantTag := strings.TrimSpace(target)
	if wantTag != "" && wantTag != "latest" && !strings.HasPrefix(wantTag, "v") {
		wantTag = "v" + wantTag
	}
	if wantTag != "" && wantTag != "latest" && !isSafeToken(wantTag) {
		return nil, fmt.Errorf("unsafe release tag %q", target)
	}

	type candidate struct {
		tag   string
		ver   string
		sha   string
		parts []int
	}
	var best *candidate
	for _, ref := range refs {
		if !strings.HasPrefix(ref.Ref, "refs/tags/") {
			continue
		}
		tag := strings.TrimPrefix(ref.Ref, "refs/tags/")
		if !isSafeToken(tag) || !isHexSHA(ref.Object.SHA) {
			continue
		}
		ver := strings.TrimPrefix(tag, "v")
		if wantTag != "" && wantTag != "latest" {
			if tag == wantTag {
				best = &candidate{tag: tag, ver: ver, sha: ref.Object.SHA}
				break
			}
			continue
		}
		parts, ok := parseReleaseParts(tag)
		if !ok {
			continue
		}
		if best == nil || compareParts(parts, best.parts) > 0 {
			best = &candidate{tag: tag, ver: ver, sha: ref.Object.SHA, parts: parts}
		}
	}
	if best == nil {
		return nil, errors.New("no matching upstream release tag found")
	}

	entries := make([]ReleaseEntry, 0, len(arches))
	for _, a := range arches {
		entries = append(entries, ReleaseEntry{
			Version:  best.ver,
			Revision: 1,
			Tag:      best.tag,
			Commit:   best.sha,
			Arch:     a,
		})
	}
	return entries, nil
}

func parseReleaseParts(tag string) ([]int, bool) {
	if !strings.HasPrefix(tag, "v0.3.") {
		return nil, false
	}
	raw := strings.Split(strings.TrimPrefix(tag, "v"), ".")
	if len(raw) != 4 && len(raw) != 5 {
		return nil, false
	}
	if len(raw[len(raw)-1]) != 6 {
		return nil, false
	}
	parts := make([]int, len(raw))
	for i, p := range raw {
		if p == "" {
			return nil, false
		}
		v, err := strconv.Atoi(p)
		if err != nil || v < 0 {
			return nil, false
		}
		parts[i] = v
	}
	if len(parts) == 4 {
		parts = slices.Insert(parts, 3, 0)
	}
	return parts, true
}

func compareParts(a, b []int) int {
	return slices.Compare(a, b)
}

func isSafeToken(s string) bool {
	if s == "" || len(s) > 64 {
		return false
	}
	for i := range len(s) {
		c := s[i]
		ok := (c >= '0' && c <= '9') ||
			(c >= 'a' && c <= 'z') ||
			(c >= 'A' && c <= 'Z') ||
			c == '.' || c == '_' || c == '-'
		if !ok {
			return false
		}
	}
	return true
}

func isHexSHA(s string) bool {
	if len(s) != 40 {
		return false
	}
	for i := range len(s) {
		c := s[i]
		isHex := (c >= '0' && c <= '9') || (c >= 'a' && c <= 'f') || (c >= 'A' && c <= 'F')
		if !isHex {
			return false
		}
	}
	return true
}

func ValidateBuildScript(src []byte) error {
	if len(src) == 0 || len(src) > MaxInputBytes {
		return fmt.Errorf("build script size %d out of range", len(src))
	}
	text := string(src)
	required := []string{
		"x86_64) abi=x86_64",
		"arm64) abi=arm64-v8a",
		"./gradlew",
		`-PpopcanAbi="$abi"`,
		`-PpopcanRevision="$revision"`,
		":play-services-core:assembleVtmDefaultRelease",
		":vending-app:assembleDefaultRelease",
	}
	for _, needle := range required {
		if !strings.Contains(text, needle) {
			return fmt.Errorf("build.sh missing %q", needle)
		}
	}
	return nil
}

func ValidatePackageScript(src []byte) error {
	if len(src) == 0 || len(src) > MaxInputBytes {
		return fmt.Errorf("package script size %d out of range", len(src))
	}
	text := string(src)
	required := []string{
		"gms-$version-$arch.apk",
		"vending-$version-$arch.apk",
		"metadata-$arch.json",
		"SHA256SUMS-$arch.txt",
		"zipalign",
		"apksigner",
		"certificate SHA-256 digest: ",
		`[[ $found == "$cert_sha256" ]]`,
		"zipfile.ZIP_STORED",
	}
	for _, needle := range required {
		if !strings.Contains(text, needle) {
			return fmt.Errorf("package.sh missing %q", needle)
		}
	}
	return nil
}

func ValidatePatchSet(patches []PatchFile) ([]string, error) {
	var allTouched []string
	seenFiles := make(map[string]struct{})
	seenNames := make(map[string]struct{})

	for _, pf := range patches {
		if pf.Name == "" || strings.Contains(pf.Name, "/") || strings.Contains(pf.Name, `\`) {
			return nil, fmt.Errorf("invalid patch name %q", pf.Name)
		}
		if _, dup := seenNames[pf.Name]; dup {
			return nil, fmt.Errorf("duplicate patch %q", pf.Name)
		}
		seenNames[pf.Name] = struct{}{}
		if len(pf.Content) == 0 || len(pf.Content) > MaxInputBytes {
			return nil, fmt.Errorf("patch %q size %d out of range", pf.Name, len(pf.Content))
		}
		if bytes.IndexByte(pf.Content, 0) >= 0 {
			return nil, fmt.Errorf("patch %q contains NUL byte", pf.Name)
		}
		touched, created, err := parseDiffPaths(pf.Content)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", pf.Name, err)
		}
		for _, p := range created {
			seenFiles[p] = struct{}{}
		}
		for _, p := range touched {
			if _, ok := seenFiles[p]; !ok {
				seenFiles[p] = struct{}{}
				allTouched = append(allTouched, p)
			}
		}
	}

	requiredPatches := map[string][]string{
		"01-headless-defaults.patch": {
			"+            CheckIn.ENABLED -> getSettingsBoolean(key, true)",
			"+            Gcm.ENABLE_GCM -> getSettingsBoolean(key, true)",
			"+            Gcm.FULL_LOG -> getSettingsBoolean(key, false)",
			"+            SafetyNet.ENABLED -> getSettingsBoolean(key, true)",
			"+            DroidGuard.ENABLED -> getSettingsBoolean(key, true)",
			"+            Location.CELL_LEARNING -> getSettingsBoolean(key, false)",
		},
		"02-popcan-push-policy-and-jitter.patch": {
			"popcan_gcm_mode",
			"popcan:APA91b",
			"nextRegisterDelayMs",
			`if ("off".equals(gcmMode))`,
			`if ("synthetic".equals(gcmMode)`,
		},
		"03-mcs-standby-handoff.patch": {
			"popcan_mcs.json",
			".popcan_mcs.json.tmp",
			"syncMcsState",
			"handleLoginResponse",
			"handleCloudMessage",
		},
		"04-build-diet-and-abi.patch": {
			`hasModule("nearby", false)`,
			`project.findProperty("popcanAbi")`,
			"useLegacyPackaging false",
			`android:enabled="false"`,
		},
		"05-gcm-mode-off.patch": {
			"+            if (PopcanGcmMode.isOff(context)) return;",
			"+        if (PopcanGcmMode.isOff(context)) return false",
			"+        if (PopcanGcmMode.isOff(this)) return;",
			"gcmEnabled && !popcanOff",
			"PopcanGcmModeJob",
			"+        PopcanGcmMode.checkRegistration(context, delete);",
			"+            PopcanGcmMode.checkRegistration(context, delete);",
		},
		"06-quiet-log.patch": {
			"InstrumentationScope.ALL",
			"rootProject.ext.quietLog(project)",
			"[w: 5, e: 6, wtf: 7]",
			"['v', 'd', 'i', 'println']",
			"-keep class org.microg.gms.common.QuietLog",
		},
		"07-revision.patch": {
			"popcanVersion[2] * 30 + popcanPoint * 10 + popcanRevision",
			"gmsVersionCode * 1000 + popcanBuild",
			"vendingVersionCode * 100 + popcanBuild",
		},
	}

	byName := make(map[string]string, len(patches))
	for _, pf := range patches {
		byName[pf.Name] = string(pf.Content)
	}
	for name, invariants := range requiredPatches {
		body, ok := byName[name]
		if !ok {
			return nil, fmt.Errorf("missing required patch %s", name)
		}
		for _, needle := range invariants {
			if !strings.Contains(body, needle) {
				return nil, fmt.Errorf("%s missing invariant %q", name, needle)
			}
		}
	}

	slices.Sort(allTouched)
	return allTouched, nil
}

func parseDiffPaths(diff []byte) (touched, created []string, err error) {
	lines := strings.Split(string(diff), "\n")
	for i, line := range lines {
		if !strings.HasPrefix(line, "diff --git ") {
			continue
		}
		rest := strings.TrimPrefix(line, "diff --git ")
		parts := strings.SplitN(rest, " ", 2)
		if len(parts) != 2 {
			return nil, nil, fmt.Errorf("malformed diff header %q", line)
		}
		aPath, okA := strings.CutPrefix(parts[0], "a/")
		bPath, okB := strings.CutPrefix(parts[1], "b/")
		if !okA || !okB || aPath != bPath || !isSafeRelPath(aPath) {
			return nil, nil, fmt.Errorf("unsafe diff path in %q", line)
		}
		if i+1 < len(lines) && strings.HasPrefix(lines[i+1], "new file mode ") {
			created = append(created, aPath)
		} else {
			touched = append(touched, aPath)
		}
	}
	if len(touched)+len(created) == 0 {
		return nil, nil, errors.New("patch contains no diff headers")
	}
	return touched, created, nil
}

func isSafeRelPath(p string) bool {
	if p == "" || strings.HasPrefix(p, "/") || strings.Contains(p, `\`) {
		return false
	}
	for seg := range strings.SplitSeq(p, "/") {
		if seg == "" || seg == "." || seg == ".." {
			return false
		}
	}
	return true
}
