package main

import (
	"bytes"
	"context"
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
