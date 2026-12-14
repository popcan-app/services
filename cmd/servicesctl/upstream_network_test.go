//go:build network

package main

import (
	"bytes"
	"context"
	"testing"
)

func TestVerifyUpstreamLatest(t *testing.T) {
	var out bytes.Buffer
	if err := verifyUpstream(context.Background(), "../..", "latest", &out); err != nil {
		t.Fatalf("verifyUpstream failed: %v\noutput: %s", err, out.String())
	}
}
