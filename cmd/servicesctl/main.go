package main

import (
	"archive/zip"
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/popcan-app/services/internal/dexlog"
	"github.com/popcan-app/services/internal/recipe"
)

const refsEndpoint = "https://api.github.com/repos/microg/GmsCore/git/matching-refs/tags/v0.3."

func main() {
	if err := run(context.Background(), os.Args[1:], os.Stdout); err != nil {
		fmt.Fprintf(os.Stderr, "servicesctl: %v\n", err)
		os.Exit(1)
	}
}

func run(ctx context.Context, args []string, out io.Writer) error {
	if len(args) == 0 {
		return errors.New("usage: servicesctl <check-recipe|check-apk|verify-upstream|resolve> [args]")
	}
	switch args[0] {
	case "check-recipe":
		dir := "."
		if len(args) > 1 {
			dir = args[1]
		}
		return checkRecipe(dir, out)
	case "check-apk":
		if len(args) < 2 {
			return errors.New("usage: servicesctl check-apk <apk> [apk]")
		}
		for _, apk := range args[1:] {
			if err := checkAPK(apk, out); err != nil {
				return fmt.Errorf("%s: %w", filepath.Base(apk), err)
			}
		}
		return nil
	case "verify-upstream":
		fs := flag.NewFlagSet("verify-upstream", flag.ContinueOnError)
		tag := fs.String("tag", "latest", "upstream tag")
		if err := fs.Parse(args[1:]); err != nil {
			return err
		}
		dir := "."
		if fs.NArg() > 0 {
			dir = fs.Arg(0)
		}
		return verifyUpstream(ctx, dir, *tag, out)
	case "resolve":
		target := "latest"
		arches := "x86_64,arm64"
		if len(args) > 1 {
			target = args[1]
		}
		if len(args) > 2 {
			arches = args[2]
		}
		return resolveCLI(ctx, ".", target, arches, out)
	default:
		return fmt.Errorf("unknown subcommand %q", args[0])
	}
}

func checkRecipe(dir string, out io.Writer) error {
	for _, script := range []string{"resolve.sh", "fetch.sh", "apply-patches.sh", "build.sh", "collect.sh", "package.sh", "publish.sh", "notes.sh", "check-revision.sh"} {
		info, err := os.Stat(filepath.Join(dir, "scripts", script))
		if err != nil {
			return fmt.Errorf("script %s: %w", script, err)
		}
		if info.Size() == 0 {
			return fmt.Errorf("script %s is empty", script)
		}
	}

	buildSrc, err := os.ReadFile(filepath.Join(dir, "scripts", "build.sh"))
	if err != nil {
		return err
	}
	if err := recipe.ValidateBuildScript(buildSrc); err != nil {
		return err
	}

	pkgSrc, err := os.ReadFile(filepath.Join(dir, "scripts", "package.sh"))
	if err != nil {
		return err
	}
	if err := recipe.ValidatePackageScript(pkgSrc); err != nil {
		return err
	}

	revisionsSrc, err := os.ReadFile(filepath.Join(dir, "revisions.toml"))
	if err != nil {
		return err
	}
	if _, err := recipe.ParseRevisions(revisionsSrc); err != nil {
		return err
	}

	patches, err := loadPatches(dir)
	if err != nil {
		return err
	}
	touched, err := recipe.ValidatePatchSet(patches)
	if err != nil {
		return err
	}
	_, err = fmt.Fprintf(out, "ok: %d patches valid (%d upstream files)\n", len(patches), len(touched))
	return err
}

func checkAPK(path string, out io.Writer) error {
	apk, err := zip.OpenReader(path)
	if err != nil {
		return err
	}
	defer func() { _ = apk.Close() }()
	files, funnel := 0, false
	var findings []string
	for _, entry := range apk.File {
		raw, err := readDex(entry)
		if err != nil {
			return fmt.Errorf("%s: %w", entry.Name, err)
		}
		if raw == nil {
			continue
		}
		files++
		report, err := dexlog.Scan(raw)
		if err != nil {
			return fmt.Errorf("%s: %w", entry.Name, err)
		}
		funnel = funnel || report.Funnel
		findings = append(findings, report.Findings...)
	}
	if files == 0 {
		return errors.New("no dex files")
	}
	if len(findings) > 0 {
		return fmt.Errorf("%d calls can write content to the log:\n  %s", len(findings), strings.Join(findings, "\n  "))
	}
	if !funnel {
		return errors.New("the log funnel QuietLog is missing")
	}
	_, err = fmt.Fprintf(out, "ok: %s writes no content to the log (%d dex files)\n", filepath.Base(path), files)
	return err
}

func readDex(entry *zip.File) ([]byte, error) {
	r, err := entry.Open()
	if err != nil {
		return nil, err
	}
	defer func() { _ = r.Close() }()
	const magic = "dex\n"
	head, err := io.ReadAll(io.LimitReader(r, int64(len(magic))))
	if err != nil {
		return nil, err
	}
	if string(head) != magic && !strings.HasSuffix(entry.Name, ".dex") {
		return nil, nil
	}
	if entry.UncompressedSize64 > dexlog.MaxDexBytes {
		return nil, errors.New("too large")
	}
	rest, err := io.ReadAll(io.LimitReader(r, dexlog.MaxDexBytes))
	return append(head, rest...), err
}

func loadPatches(dir string) ([]recipe.PatchFile, error) {
	matches, err := filepath.Glob(filepath.Join(dir, "patches", "*.patch"))
	if err != nil {
		return nil, err
	}
	sort.Strings(matches)
	patches := make([]recipe.PatchFile, 0, len(matches))
	for _, p := range matches {
		b, err := os.ReadFile(p)
		if err != nil {
			return nil, err
		}
		patches = append(patches, recipe.PatchFile{
			Name:    filepath.Base(p),
			Content: b,
		})
	}
	return patches, nil
}

func resolveCLI(ctx context.Context, dir, target, archesRaw string, out io.Writer) error {
	raw, err := fetchBounded(ctx, refsEndpoint)
	if err != nil {
		return err
	}
	arches := splitNonEmpty(archesRaw)
	entries, err := recipe.ResolveRelease(raw, target, arches)
	if err != nil {
		return err
	}
	revisionsSrc, err := os.ReadFile(filepath.Join(dir, "revisions.toml"))
	if err != nil {
		return err
	}
	revisions, err := recipe.ParseRevisions(revisionsSrc)
	if err != nil {
		return err
	}
	for i := range entries {
		entries[i] = entries[i].Revised(revisions)
	}
	return json.NewEncoder(out).Encode(entries)
}

func verifyUpstream(ctx context.Context, dir, target string, out io.Writer) error {
	patches, err := loadPatches(dir)
	if err != nil {
		return err
	}
	touched, err := recipe.ValidatePatchSet(patches)
	if err != nil {
		return err
	}

	tag := target
	if tag == "" || tag == "latest" {
		raw, err := fetchBounded(ctx, refsEndpoint)
		if err != nil {
			return err
		}
		entries, err := recipe.ResolveRelease(raw, target, recipe.SupportedArches)
		if err != nil {
			return err
		}
		tag = entries[0].Tag
	} else if !strings.HasPrefix(tag, "v") {
		tag = "v" + tag
	}

	tmp, err := os.MkdirTemp("", "servicesctl-upstream-*")
	if err != nil {
		return err
	}
	defer func() { _ = os.RemoveAll(tmp) }()

	for _, relPath := range touched {
		u := fmt.Sprintf("https://raw.githubusercontent.com/microg/GmsCore/%s/%s", tag, relPath)
		body, err := fetchBounded(ctx, u)
		if err != nil {
			return fmt.Errorf("fetch %s: %w", relPath, err)
		}
		dst := filepath.Join(tmp, filepath.FromSlash(relPath))
		if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
			return err
		}
		if err := os.WriteFile(dst, body, 0o644); err != nil {
			return err
		}
	}

	if err := runGit(ctx, tmp, "init", "-q"); err != nil {
		return err
	}
	if err := runGit(ctx, tmp, "-c", "user.name=Popcan", "-c", "user.email=noreply@popcan.app", "add", "-A"); err != nil {
		return err
	}
	if err := runGit(ctx, tmp, "-c", "user.name=Popcan", "-c", "user.email=noreply@popcan.app", "commit", "-qm", "upstream"); err != nil {
		return err
	}
	for _, pf := range patches {
		patchPath := filepath.Join(dir, "patches", pf.Name)
		absPatch, err := filepath.Abs(patchPath)
		if err != nil {
			return err
		}
		if err := runGit(ctx, tmp, "apply", "--check", absPatch); err != nil {
			return fmt.Errorf("%s failed git apply --check on %s: %w", pf.Name, tag, err)
		}
		if err := runGit(ctx, tmp, "apply", absPatch); err != nil {
			return fmt.Errorf("%s failed git apply on %s: %w", pf.Name, tag, err)
		}
	}
	_, err = fmt.Fprintf(out, "ok: %d patches apply cleanly to microg/GmsCore %s\n", len(patches), tag)
	return err
}

func authorize(req *http.Request, token string) {
	if token != "" && req.URL.Scheme == "https" && req.URL.Host == "api.github.com" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
}

func fetchBounded(ctx context.Context, url string) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	authorize(req, os.Getenv("GH_TOKEN"))
	client := &http.Client{Timeout: 30 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("GET %s: status %d", url, resp.StatusCode)
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, recipe.MaxInputBytes+1))
	if err != nil {
		return nil, err
	}
	if len(body) > recipe.MaxInputBytes {
		return nil, fmt.Errorf("GET %s exceeded %d bytes", url, recipe.MaxInputBytes)
	}
	return body, nil
}

func runGit(ctx context.Context, dir string, args ...string) error {
	cmd := exec.CommandContext(ctx, "git", append([]string{"-C", dir}, args...)...)
	out, err := cmd.CombinedOutput()
	if err != nil {
		return fmt.Errorf("git %s: %w (%s)", strings.Join(args, " "), err, strings.TrimSpace(string(out)))
	}
	return nil
}

func splitNonEmpty(raw string) []string {
	var out []string
	for part := range strings.SplitSeq(raw, ",") {
		part = strings.TrimSpace(part)
		if part != "" {
			out = append(out, part)
		}
	}
	return out
}
