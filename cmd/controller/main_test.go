package main

import (
	"encoding/json"
	"os"
	"testing"

	"go.uber.org/zap"
	"go.uber.org/zap/zaptest/observer"
)

// fileVersion reads pkg/version/version.json as the release workflow does.
func fileVersion(t *testing.T) string {
	t.Helper()
	raw, err := os.ReadFile("../../pkg/version/version.json")
	if err != nil {
		t.Fatal(err)
	}
	var v struct {
		Version string `json:"version"`
	}
	if err := json.Unmarshal(raw, &v); err != nil || v.Version == "" {
		t.Fatalf("version.json: %v %q", err, v.Version)
	}
	return v.Version
}

func TestStartLineVersionIsVersionJSON(t *testing.T) {
	want := fileVersion(t)
	core, logs := observer.New(zap.InfoLevel)
	logStart(zap.New(core))
	entries := logs.All()
	if len(entries) != 1 {
		t.Fatalf("want one start entry, got %d", len(entries))
	}
	if got := entries[0].ContextMap()["version"]; got != want {
		t.Errorf("start line version %v, version.json %q", got, want)
	}
	if got := versionLine(); got != "gateway version "+want {
		t.Errorf("-version prints %q", got)
	}
}
