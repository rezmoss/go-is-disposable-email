package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/rezmoss/go-is-disposable-email/internal/trie"
)

func writeSnapshot(t *testing.T, path string, blocklist, allowlist []string) {
	t.Helper()

	blockTrie := trie.New()
	for _, domain := range blocklist {
		blockTrie.Insert(domain)
	}
	allowTrie := trie.New()
	for _, domain := range allowlist {
		allowTrie.Insert(domain)
	}

	data, err := trie.Serialize(blockTrie, allowTrie)
	if err != nil {
		t.Fatalf("serialize snapshot: %v", err)
	}
	if err := os.WriteFile(path, data, 0644); err != nil {
		t.Fatalf("write snapshot: %v", err)
	}
}

func TestRunQueryReadsStdinAndReportsMatches(t *testing.T) {
	dataPath := filepath.Join(t.TempDir(), "data.bin")
	writeSnapshot(t, dataPath, []string{"tempmail.com"}, []string{"trusted.example"})

	var stdout, stderr bytes.Buffer
	code := run([]string{"query", "-data", dataPath}, strings.NewReader("user@TempMail.com\nexample.com\n"), &stdout, &stderr)

	if code != exitMatch {
		t.Fatalf("run() code = %d, want %d, stderr=%q", code, exitMatch, stderr.String())
	}
	if got := stdout.String(); !strings.Contains(got, "user@TempMail.com\ttempmail.com\tdisposable") ||
		!strings.Contains(got, "example.com\texample.com\tallowed") {
		t.Fatalf("query output = %q", got)
	}
}

func TestRunQueryRejectsMalformedInput(t *testing.T) {
	dataPath := filepath.Join(t.TempDir(), "data.bin")
	writeSnapshot(t, dataPath, []string{"tempmail.com"}, nil)

	var stdout, stderr bytes.Buffer
	code := run([]string{"query", "-data", dataPath}, strings.NewReader("missing-at-or-domain\n"), &stdout, &stderr)

	if code != exitUsage {
		t.Fatalf("run() code = %d, want %d", code, exitUsage)
	}
	if !strings.Contains(stderr.String(), "line 1") {
		t.Fatalf("stderr = %q, want line number", stderr.String())
	}
}

func TestRunDiffReportsAddedAndRemovedDomainsAsJSON(t *testing.T) {
	dir := t.TempDir()
	oldPath := filepath.Join(dir, "old.bin")
	newPath := filepath.Join(dir, "new.bin")
	writeSnapshot(t, oldPath, []string{"old.example", "same.example"}, nil)
	writeSnapshot(t, newPath, []string{"new.example", "same.example"}, nil)

	var stdout, stderr bytes.Buffer
	code := run([]string{"diff", "-old", oldPath, "-new", newPath, "-format", "json"}, nil, &stdout, &stderr)

	if code != exitMatch {
		t.Fatalf("run() code = %d, want %d, stderr=%q", code, exitMatch, stderr.String())
	}
	var got struct {
		Added   []string `json:"added"`
		Removed []string `json:"removed"`
	}
	if err := json.Unmarshal(stdout.Bytes(), &got); err != nil {
		t.Fatalf("decode diff output %q: %v", stdout.String(), err)
	}
	if strings.Join(got.Added, ",") != "new.example" || strings.Join(got.Removed, ",") != "old.example" {
		t.Fatalf("diff output = %#v", got)
	}
}

func TestRunValidateAcceptsValidSnapshot(t *testing.T) {
	dataPath := filepath.Join(t.TempDir(), "data.bin")
	writeSnapshot(t, dataPath, []string{"tempmail.com"}, []string{"trusted.example"})

	var stdout, stderr bytes.Buffer
	code := run([]string{"validate", "-data", dataPath}, nil, &stdout, &stderr)

	if code != exitOK {
		t.Fatalf("run() code = %d, want %d, stderr=%q", code, exitOK, stderr.String())
	}
	if !strings.Contains(stdout.String(), "valid") {
		t.Fatalf("stdout = %q", stdout.String())
	}
}

func TestRunValidateRejectsDuplicateTextDomains(t *testing.T) {
	path := filepath.Join(t.TempDir(), "blocklist.txt")
	if err := os.WriteFile(path, []byte("example.com\nEXAMPLE.com\n"), 0644); err != nil {
		t.Fatal(err)
	}

	var stdout, stderr bytes.Buffer
	code := run([]string{"validate", "-data", path}, nil, &stdout, &stderr)

	if code != exitMatch {
		t.Fatalf("run() code = %d, want %d", code, exitMatch)
	}
	if !strings.Contains(stderr.String(), "duplicate") {
		t.Fatalf("stderr = %q, want duplicate error", stderr.String())
	}
}

func TestRunValidateRejectsBlocklistAllowlistOverlap(t *testing.T) {
	dataPath := filepath.Join(t.TempDir(), "data.bin")
	writeSnapshot(t, dataPath, []string{"shared.example"}, []string{"shared.example"})

	var stdout, stderr bytes.Buffer
	code := run([]string{"validate", "-data", dataPath}, nil, &stdout, &stderr)

	if code != exitMatch {
		t.Fatalf("run() code = %d, want %d", code, exitMatch)
	}
	if !strings.Contains(stderr.String(), "both blocklist and allowlist") {
		t.Fatalf("stderr = %q", stderr.String())
	}
}
