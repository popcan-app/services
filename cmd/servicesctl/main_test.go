package main

import (
	"bytes"
	"context"
	"net/http"
	"strings"
	"testing"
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
