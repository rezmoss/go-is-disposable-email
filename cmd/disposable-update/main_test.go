package main

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/rezmoss/go-is-disposable-email/internal/trie"
)

func TestNormalizeDomain(t *testing.T) {
	tests := []struct {
		input    string
		expected string
	}{
		{"EXAMPLE.COM", "example.com"},
		{"  example.com  ", "example.com"},
		{"Example.Com", "example.com"},
		{"", ""},
	}

	for _, tt := range tests {
		result := normalizeDomain(tt.input)
		if result != tt.expected {
			t.Errorf("normalizeDomain(%q) = %q, want %q", tt.input, result, tt.expected)
		}
	}
}

func TestIsValidDomain(t *testing.T) {
	tests := []struct {
		domain   string
		expected bool
	}{
		{"example.com", true},
		{"sub.example.com", true},
		{"test-domain.com", true},
		{"test_domain.com", true},
		{"123.com", true},
		{"a.b.c.d.com", true},
		{"example", false},      // No TLD
		{"", false},             // Empty
		{".com", false},         // Starts with dot
		{"example.", false},     // Ends with dot
		{"exam ple.com", false}, // Contains space
		{"example..com", false}, // Double dot
	}

	for _, tt := range tests {
		t.Run(tt.domain, func(t *testing.T) {
			result := isValidDomain(tt.domain)
			if result != tt.expected {
				t.Errorf("isValidDomain(%q) = %v, want %v", tt.domain, result, tt.expected)
			}
		})
	}
}

func TestIsValidDomainChar(t *testing.T) {
	validChars := "abcdefghijklmnopqrstuvwxyz0123456789-_"
	for _, c := range validChars {
		if !isValidDomainChar(c) {
			t.Errorf("isValidDomainChar(%q) = false, want true", c)
		}
	}

	invalidChars := "ABCDEFGHIJKLMNOPQRSTUVWXYZ!@#$%^&*()+=[]{}|\\:;\"'<>,?/"
	for _, c := range invalidChars {
		if isValidDomainChar(c) {
			t.Errorf("isValidDomainChar(%q) = true, want false", c)
		}
	}
}

func TestParseLines(t *testing.T) {
	input := `# Comment line
domain1.com
domain2.com
  domain3.com
# Another comment

domain4.com
`
	reader := strings.NewReader(input)
	lines, err := parseLines(reader)
	if err != nil {
		t.Fatalf("parseLines error: %v", err)
	}

	expected := []string{"domain1.com", "domain2.com", "domain3.com", "domain4.com"}
	if len(lines) != len(expected) {
		t.Fatalf("Expected %d lines, got %d", len(expected), len(lines))
	}

	for i, line := range lines {
		if line != expected[i] {
			t.Errorf("Line %d: got %q, want %q", i, line, expected[i])
		}
	}
}

func TestLoadSourcesFromFile(t *testing.T) {
	tmpDir, err := os.MkdirTemp("", "sources-test-*")
	if err != nil {
		t.Fatalf("Failed to create temp dir: %v", err)
	}
	defer os.RemoveAll(tmpDir)

	// Create a valid sources file
	sourcesPath := filepath.Join(tmpDir, "sources.txt")
	sourcesContent := `# Test sources
blocklist|Test Blocklist|https://example.com/blocklist.txt
allowlist|Test Allowlist|https://example.com/allowlist.txt
`
	if err := os.WriteFile(sourcesPath, []byte(sourcesContent), 0644); err != nil {
		t.Fatalf("Failed to write sources.txt: %v", err)
	}

	sources, err := LoadSourcesFromFile(sourcesPath)
	if err != nil {
		t.Fatalf("LoadSourcesFromFile error: %v", err)
	}

	if len(sources) != 2 {
		t.Fatalf("Expected 2 sources, got %d", len(sources))
	}

	if sources[0].Name != "Test Blocklist" {
		t.Errorf("Expected name 'Test Blocklist', got %q", sources[0].Name)
	}
	if sources[0].Type != SourceTypeBlocklist {
		t.Errorf("Expected type blocklist, got %v", sources[0].Type)
	}

	if sources[1].Name != "Test Allowlist" {
		t.Errorf("Expected name 'Test Allowlist', got %q", sources[1].Name)
	}
	if sources[1].Type != SourceTypeAllowlist {
		t.Errorf("Expected type allowlist, got %v", sources[1].Type)
	}
}

func TestLoadSourcesFromFileInvalid(t *testing.T) {
	tmpDir, err := os.MkdirTemp("", "sources-test-*")
	if err != nil {
		t.Fatalf("Failed to create temp dir: %v", err)
	}
	defer os.RemoveAll(tmpDir)

	tests := []struct {
		name    string
		content string
	}{
		{"invalid format", "invalid line without pipes"},
		{"invalid type", "invalid|Test|https://example.com"},
		{"empty name", "blocklist||https://example.com"},
		{"empty url", "blocklist|Test|"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			sourcesPath := filepath.Join(tmpDir, "sources.txt")
			if err := os.WriteFile(sourcesPath, []byte(tt.content), 0644); err != nil {
				t.Fatalf("Failed to write sources.txt: %v", err)
			}

			_, err := LoadSourcesFromFile(sourcesPath)
			if err == nil {
				t.Error("Expected error for invalid sources file")
			}
		})
	}
}

func TestUpdateStatsSummary(t *testing.T) {
	tests := []struct {
		name     string
		stats    UpdateStats
		expected string
	}{
		{
			name: "domains added",
			stats: UpdateStats{
				OldBlocklistCount: 100,
				NewBlocklistCount: 110,
			},
			expected: "10 domains added to blocklist",
		},
		{
			name: "domains removed",
			stats: UpdateStats{
				OldBlocklistCount: 100,
				NewBlocklistCount: 95,
			},
			expected: "5 domains removed from blocklist",
		},
		{
			name: "no changes",
			stats: UpdateStats{
				OldBlocklistCount: 100,
				NewBlocklistCount: 100,
			},
			expected: "no changes",
		},
		{
			name: "mixed changes",
			stats: UpdateStats{
				OldBlocklistCount: 100,
				NewBlocklistCount: 110,
				OldAllowlistCount: 50,
				NewAllowlistCount: 48,
			},
			expected: "10 domains added to blocklist, 2 domains removed from allowlist",
		},
		{
			name: "blocklist swap with equal count",
			stats: UpdateStats{
				OldBlocklistCount: 100,
				NewBlocklistCount: 100,
				AddedBlocklist:    []string{"new.com"},
				RemovedBlocklist:  []string{"old.com"},
			},
			expected: "1 added, 1 removed from blocklist",
		},
		{
			name: "allowlist swap with equal count",
			stats: UpdateStats{
				OldBlocklistCount: 100,
				NewBlocklistCount: 100,
				OldAllowlistCount: 5,
				NewAllowlistCount: 5,
				AllowlistChanged:  true,
			},
			expected: "allowlist entries changed",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := tt.stats.Summary()
			if result != tt.expected {
				t.Errorf("Summary() = %q, want %q", result, tt.expected)
			}
		})
	}
}

func TestDiffSorted(t *testing.T) {
	a := map[string]struct{}{"b.com": {}, "a.com": {}, "c.com": {}}
	b := map[string]struct{}{"b.com": {}}

	got := diffSorted(a, b)
	want := []string{"a.com", "c.com"}
	if strings.Join(got, ",") != strings.Join(want, ",") {
		t.Errorf("diffSorted = %v, want %v", got, want)
	}

	if len(diffSorted(b, a)) != 0 {
		t.Errorf("expected no domains removed, got %v", diffSorted(b, a))
	}
}

func TestReleaseNotesCapsPreview(t *testing.T) {
	stats := &UpdateStats{NewBlocklistCount: 200}
	for i := 0; i < changelogPreviewLimit+10; i++ {
		stats.AddedBlocklist = append(stats.AddedBlocklist, fmt.Sprintf("domain%03d.com", i))
	}

	notes := stats.ReleaseNotes()

	if !strings.Contains(notes, "Added domains (60)") {
		t.Errorf("expected added count in notes, got:\n%s", notes)
	}
	if !strings.Contains(notes, "and 10 more (see added.txt)") {
		t.Errorf("expected overflow line in notes, got:\n%s", notes)
	}
	// Domains beyond the preview limit must not be listed inline.
	if strings.Contains(notes, "domain059.com") {
		t.Error("domain beyond preview limit should not appear inline")
	}
}

func TestWriteChangelog(t *testing.T) {
	tmpDir, err := os.MkdirTemp("", "changelog-test-*")
	if err != nil {
		t.Fatalf("Failed to create temp dir: %v", err)
	}
	defer os.RemoveAll(tmpDir)

	stats := &UpdateStats{
		NewBlocklistCount: 3,
		AddedBlocklist:    []string{"new1.com", "new2.com"},
		RemovedBlocklist:  []string{"gone.com"},
	}

	if err := stats.writeChangelog(tmpDir); err != nil {
		t.Fatalf("writeChangelog error: %v", err)
	}

	for _, name := range []string{"added.txt", "removed.txt", "notes.md"} {
		if _, err := os.Stat(filepath.Join(tmpDir, name)); err != nil {
			t.Errorf("expected %s to exist: %v", name, err)
		}
	}

	added, _ := os.ReadFile(filepath.Join(tmpDir, "added.txt"))
	if string(added) != "new1.com\nnew2.com\n" {
		t.Errorf("added.txt = %q", string(added))
	}
}

func TestRunWithSourcesFile(t *testing.T) {
	// Create a temporary directory for test
	tmpDir, err := os.MkdirTemp("", "disposable-update-test-*")
	if err != nil {
		t.Fatalf("Failed to create temp dir: %v", err)
	}
	defer os.RemoveAll(tmpDir)

	// Create sources.txt pointing to real sources
	sourcesPath := filepath.Join(tmpDir, "sources.txt")
	sourcesContent := `# Test sources - using real URLs
blocklist|FGRibreau/mailchecker|https://raw.githubusercontent.com/FGRibreau/mailchecker/master/list.txt
blocklist|disposable-email-domains|https://raw.githubusercontent.com/disposable-email-domains/disposable-email-domains/main/disposable_email_blocklist.conf
`
	if err := os.WriteFile(sourcesPath, []byte(sourcesContent), 0644); err != nil {
		t.Fatalf("Failed to write sources.txt: %v", err)
	}

	// output dir w/ local allowlist
	outputDir := filepath.Join(tmpDir, "output")
	if err := os.MkdirAll(outputDir, 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(outputDir, "manual-allowlist.txt"), []byte("163.com\n"), 0644); err != nil {
		t.Fatal(err)
	}

	// Run the update
	err = run(outputDir, sourcesPath, "", true, 60*time.Second, "", "")
	if err != nil {
		t.Fatalf("run() error: %v", err)
	}

	// Verify output file exists
	dataPath := filepath.Join(outputDir, "data.bin")
	if _, err := os.Stat(dataPath); os.IsNotExist(err) {
		t.Error("Expected data.bin to be created")
	}
}

func TestGeneratedDataBinIsReadable(t *testing.T) {
	// This test verifies that data/data.bin (if it exists) is readable
	dataPath := filepath.Join("..", "..", "data", "data.bin")
	if _, err := os.Stat(dataPath); os.IsNotExist(err) {
		t.Skip("data/data.bin not found")
	}

	data, err := os.ReadFile(dataPath)
	if err != nil {
		t.Fatalf("Failed to read data.bin: %v", err)
	}

	blocklist, allowlist, dataFile, err := trie.Deserialize(data)
	if err != nil {
		t.Fatalf("Failed to deserialize data.bin: %v", err)
	}

	// Verify data is valid
	if blocklist.Size() == 0 {
		t.Error("Blocklist should not be empty")
	}

	if dataFile.Version == "" {
		t.Error("Version should not be empty")
	}

	t.Logf("data.bin stats: blocklist=%d, allowlist=%d, version=%s",
		blocklist.Size(), allowlist.Size(), dataFile.Version)

	// release ships data.bin as is; need allowlist
	if allowlist.Size() == 0 {
		t.Error("allowlist empty")
	}
	for _, domain := range []string{"163.com", "hush.com", "mozmail.com", "nus.edu.sg"} {
		if !allowlist.Contains(domain) {
			t.Errorf("%s missing from allowlist", domain)
		}
		if blocklist.Contains(domain) {
			t.Errorf("allowlisted %s still in blocklist", domain)
		}
	}

	// Verify known disposable domains are present
	knownDisposable := []string{
		"10minutemail.com",
		"guerrillamail.com",
		"mailinator.com",
	}

	for _, domain := range knownDisposable {
		if !blocklist.Contains(domain) {
			t.Errorf("Expected %s to be in blocklist", domain)
		}
	}

	// Verify legitimate domains are NOT present
	legitimate := []string{
		"gmail.com",
		"outlook.com",
		"yahoo.com",
	}

	for _, domain := range legitimate {
		if blocklist.Contains(domain) {
			t.Errorf("Expected %s to NOT be in blocklist", domain)
		}
	}
}

func TestWriteTextList(t *testing.T) {
	tmpDir, err := os.MkdirTemp("", "disposable-textlist-test-*")
	if err != nil {
		t.Fatalf("Failed to create temp dir: %v", err)
	}
	defer os.RemoveAll(tmpDir)

	domains := map[string]struct{}{
		"alpha.com": {},
		"beta.com":  {},
		"gamma.com": {},
	}

	outPath := filepath.Join(tmpDir, "test.txt")
	if err := writeTextList(outPath, domains); err != nil {
		t.Fatalf("writeTextList error: %v", err)
	}

	// Read and verify
	content, err := os.ReadFile(outPath)
	if err != nil {
		t.Fatalf("Failed to read output: %v", err)
	}

	contentStr := string(content)

	// Should have header comments
	if !strings.Contains(contentStr, "# Generated by disposable-update") {
		t.Error("Expected header comment")
	}

	// Should have all domains
	for domain := range domains {
		if !strings.Contains(contentStr, domain) {
			t.Errorf("Expected %s in output", domain)
		}
	}
}

func TestSourcesFileLocation(t *testing.T) {
	// Verify that data/sources.txt exists
	sourcesPath := filepath.Join("..", "..", "data", "sources.txt")
	if _, err := os.Stat(sourcesPath); os.IsNotExist(err) {
		t.Error("Expected data/sources.txt to exist")
	}

	// Verify it can be parsed
	sources, err := LoadSourcesFromFile(sourcesPath)
	if err != nil {
		t.Fatalf("Failed to load sources.txt: %v", err)
	}

	if len(sources) == 0 {
		t.Error("Expected at least one source in sources.txt")
	}

	t.Logf("Loaded %d sources from sources.txt", len(sources))
	for _, src := range sources {
		t.Logf("  - %s (%v)", src.Name, src.Type)
	}
}

// serves fixed blocklist, returns sources.txt path
func newBlocklistServer(t *testing.T, dir, body string) string {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		fmt.Fprint(w, body)
	}))
	t.Cleanup(srv.Close)

	sourcesPath := filepath.Join(dir, "sources.txt")
	if err := os.WriteFile(sourcesPath, []byte("blocklist|test|"+srv.URL+"\n"), 0644); err != nil {
		t.Fatal(err)
	}
	return sourcesPath
}

func TestRunAppliesLocalAllowlist(t *testing.T) {
	dir := t.TempDir()
	sourcesPath := newBlocklistServer(t, dir, "tempmail.com\nhush.com\nduck.com\n")
	allow := "# comment\nhush.com\nDUCK.com\n"
	if err := os.WriteFile(filepath.Join(dir, "manual-allowlist.txt"), []byte(allow), 0644); err != nil {
		t.Fatal(err)
	}

	if err := run(dir, sourcesPath, "", false, 5*time.Second, "", ""); err != nil {
		t.Fatalf("run() error: %v", err)
	}

	raw, err := os.ReadFile(filepath.Join(dir, "data.bin"))
	if err != nil {
		t.Fatal(err)
	}
	blocklist, allowlist, _, err := trie.Deserialize(raw)
	if err != nil {
		t.Fatal(err)
	}

	if got := allowlist.Size(); got != 2 {
		t.Errorf("allowlist size = %d, want 2", got)
	}
	if !blocklist.Contains("tempmail.com") {
		t.Error("tempmail.com dropped from blocklist")
	}
	for _, d := range []string{"hush.com", "duck.com"} {
		if blocklist.Contains(d) {
			t.Errorf("allowlisted %s still in blocklist", d)
		}
		if !allowlist.Contains(d) {
			t.Errorf("%s missing from allowlist", d)
		}
	}
}

func TestRunRefusesEmptyAllowlist(t *testing.T) {
	dir := t.TempDir()
	sourcesPath := newBlocklistServer(t, dir, "tempmail.com\n")
	dataPath := filepath.Join(dir, "data.bin")
	if err := os.WriteFile(dataPath, []byte("existing"), 0644); err != nil {
		t.Fatal(err)
	}

	err := run(dir, sourcesPath, "", false, 5*time.Second, "", "")
	if err == nil || !strings.Contains(err.Error(), "allowlist empty") {
		t.Fatalf("run() err = %v, want empty allowlist", err)
	}

	got, _ := os.ReadFile(dataPath)
	if string(got) != "existing" {
		t.Error("data.bin overwritten despite empty allowlist")
	}
}

func TestRepoAllowlistFile(t *testing.T) {
	domains, err := loadManualFile(filepath.Join("..", "..", "data", "manual-allowlist.txt"))
	if err != nil {
		t.Fatalf("data/manual-allowlist.txt: %v", err)
	}
	if len(domains) == 0 {
		t.Fatal("data/manual-allowlist.txt is empty")
	}
	for _, d := range domains {
		if n := normalizeDomain(d); n != d || !isValidDomain(n) {
			t.Errorf("bad allowlist entry %q", d)
		}
	}
}

func TestRunDetectsEqualCountChanges(t *testing.T) {
	dir := t.TempDir()
	allowPath := filepath.Join(dir, "manual-allowlist.txt")
	summaryPath := filepath.Join(dir, "summary.txt")

	runOnce := func(blocklist, allow string) string {
		t.Helper()
		sourcesPath := newBlocklistServer(t, dir, blocklist)
		if err := os.WriteFile(allowPath, []byte(allow), 0644); err != nil {
			t.Fatal(err)
		}
		if err := run(dir, sourcesPath, "", false, 5*time.Second, summaryPath, ""); err != nil {
			t.Fatalf("run() error: %v", err)
		}
		got, err := os.ReadFile(summaryPath)
		if err != nil {
			t.Fatal(err)
		}
		return string(got)
	}

	runOnce("a.example\nb.example\n", "ok1.example\n")
	if got := runOnce("a.example\nb.example\n", "ok1.example\n"); got != "no changes" {
		t.Errorf("unchanged run summary = %q, want %q", got, "no changes")
	}
	if got := runOnce("a.example\nc.example\n", "ok1.example\n"); got == "no changes" {
		t.Error("equal-count blocklist swap: no changes")
	}
	if got := runOnce("a.example\nc.example\n", "ok2.example\n"); got == "no changes" {
		t.Error("equal-count allowlist swap: no changes")
	}
}
