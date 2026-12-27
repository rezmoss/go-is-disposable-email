// Command disposable provides local query, diff, and validation operations for
// disposable-email data snapshots and blocklist text files.
package main

import (
	"bufio"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"sort"
	"strings"

	disposable "github.com/rezmoss/go-is-disposable-email"
	"github.com/rezmoss/go-is-disposable-email/internal/trie"
)

const (
	defaultDataPath = "data/data.bin"

	exitOK    = 0
	exitError = 1
	exitUsage = 2
	exitMatch = 10
)

type snapshot struct {
	blocklist *trie.Trie
	allowlist *trie.Trie
	dataFile  *trie.DataFile
}

type queryResult struct {
	Input      string `json:"input"`
	Domain     string `json:"domain"`
	Disposable bool   `json:"disposable"`
	Status     string `json:"status"`
}

type diffResult struct {
	Added    []string `json:"added"`
	Removed  []string `json:"removed"`
	OldCount int      `json:"old_count"`
	NewCount int      `json:"new_count"`
}

func main() {
	os.Exit(run(os.Args[1:], os.Stdin, os.Stdout, os.Stderr))
}

func run(args []string, stdin io.Reader, stdout, stderr io.Writer) int {
	if len(args) == 0 {
		writeUsage(stderr)
		return exitUsage
	}

	switch args[0] {
	case "query":
		return runQuery(args[1:], stdin, stdout, stderr)
	case "diff":
		return runDiff(args[1:], stdout, stderr)
	case "validate":
		return runValidate(args[1:], stdout, stderr)
	case "help", "-h", "--help":
		writeUsage(stdout)
		return exitOK
	default:
		fmt.Fprintf(stderr, "unknown subcommand %q\n", args[0])
		writeUsage(stderr)
		return exitUsage
	}
}

func runQuery(args []string, stdin io.Reader, stdout, stderr io.Writer) int {
	flags := flag.NewFlagSet("query", flag.ContinueOnError)
	flags.SetOutput(stderr)
	dataPath := flags.String("data", defaultDataPath, "data.bin snapshot or blocklist text file")
	inputPath := flags.String("input", "-", "input file, or - for stdin")
	format := flags.String("format", "text", "output format: text or json")
	if err := flags.Parse(args); err != nil {
		return exitUsage
	}
	if *format != "text" && *format != "json" {
		fmt.Fprintf(stderr, "query: unsupported format %q\n", *format)
		return exitUsage
	}
	if flags.NArg() > 0 && *inputPath != "-" {
		fmt.Fprintln(stderr, "query: positional inputs cannot be combined with -input")
		return exitUsage
	}

	data, err := loadSnapshot(*dataPath)
	if err != nil {
		fmt.Fprintf(stderr, "query: %v\n", err)
		return exitError
	}

	input := stdin
	var file *os.File
	if flags.NArg() == 0 && *inputPath != "-" {
		file, err = os.Open(*inputPath)
		if err != nil {
			fmt.Fprintf(stderr, "query: open input %q: %v\n", *inputPath, err)
			return exitError
		}
		defer file.Close()
		input = file
	}

	var inputs []string
	if flags.NArg() > 0 {
		inputs = append(inputs, flags.Args()...)
	} else {
		inputs, err = readInputLines(input)
		if err != nil {
			fmt.Fprintf(stderr, "query: read input: %v\n", err)
			return exitError
		}
	}

	found := false
	for index, raw := range inputs {
		value := strings.TrimSpace(raw)
		if value == "" || strings.HasPrefix(value, "#") {
			continue
		}
		domain, err := queryDomain(value)
		if err != nil {
			fmt.Fprintf(stderr, "query: line %d: %v\n", index+1, err)
			return exitUsage
		}

		isDisposable := data.isDisposable(domain)
		if isDisposable {
			found = true
		}
		result := queryResult{
			Input:      value,
			Domain:     domain,
			Disposable: isDisposable,
			Status:     "allowed",
		}
		if isDisposable {
			result.Status = "disposable"
		}

		if *format == "json" {
			if err := json.NewEncoder(stdout).Encode(result); err != nil {
				fmt.Fprintf(stderr, "query: write output: %v\n", err)
				return exitError
			}
		} else {
			fmt.Fprintf(stdout, "%s\t%s\t%s\n", result.Input, result.Domain, result.Status)
		}
	}

	if found {
		return exitMatch
	}
	return exitOK
}

func runDiff(args []string, stdout, stderr io.Writer) int {
	flags := flag.NewFlagSet("diff", flag.ContinueOnError)
	flags.SetOutput(stderr)
	oldPath := flags.String("old", "", "older data.bin snapshot or blocklist text file")
	newPath := flags.String("new", "", "newer data.bin snapshot or blocklist text file")
	format := flags.String("format", "text", "output format: text or json")
	if err := flags.Parse(args); err != nil {
		return exitUsage
	}
	if *oldPath == "" || *newPath == "" {
		fmt.Fprintln(stderr, "diff: -old and -new are required")
		return exitUsage
	}
	if *format != "text" && *format != "json" {
		fmt.Fprintf(stderr, "diff: unsupported format %q\n", *format)
		return exitUsage
	}

	oldSnapshot, err := loadSnapshot(*oldPath)
	if err != nil {
		fmt.Fprintf(stderr, "diff: load old snapshot: %v\n", err)
		return exitError
	}
	newSnapshot, err := loadSnapshot(*newPath)
	if err != nil {
		fmt.Fprintf(stderr, "diff: load new snapshot: %v\n", err)
		return exitError
	}

	oldSet := domainSet(oldSnapshot.blocklist.GetAll())
	newSet := domainSet(newSnapshot.blocklist.GetAll())
	result := diffResult{
		Added:    sortedDifference(newSet, oldSet),
		Removed:  sortedDifference(oldSet, newSet),
		OldCount: len(oldSet),
		NewCount: len(newSet),
	}

	if *format == "json" {
		if err := json.NewEncoder(stdout).Encode(result); err != nil {
			fmt.Fprintf(stderr, "diff: write output: %v\n", err)
			return exitError
		}
	} else {
		fmt.Fprintf(stdout, "Added: %d\n", len(result.Added))
		for _, domain := range result.Added {
			fmt.Fprintf(stdout, "+ %s\n", domain)
		}
		fmt.Fprintf(stdout, "Removed: %d\n", len(result.Removed))
		for _, domain := range result.Removed {
			fmt.Fprintf(stdout, "- %s\n", domain)
		}
	}

	if len(result.Added) > 0 || len(result.Removed) > 0 {
		return exitMatch
	}
	return exitOK
}

func runValidate(args []string, stdout, stderr io.Writer) int {
	flags := flag.NewFlagSet("validate", flag.ContinueOnError)
	flags.SetOutput(stderr)
	dataPath := flags.String("data", defaultDataPath, "data.bin snapshot or blocklist text file")
	allowlistPath := flags.String("allowlist", "", "optional allowlist text file when -data is a text file")
	if err := flags.Parse(args); err != nil {
		return exitUsage
	}

	data, err := loadSnapshot(*dataPath)
	if err != nil {
		fmt.Fprintf(stderr, "invalid: %v\n", err)
		return exitMatch
	}
	if *allowlistPath != "" {
		if data.dataFile != nil {
			fmt.Fprintln(stderr, "invalid: -allowlist cannot be used with a data.bin snapshot")
			return exitMatch
		}
		allowlist, err := loadTextList(*allowlistPath, "allowlist")
		if err != nil {
			fmt.Fprintf(stderr, "invalid: %v\n", err)
			return exitMatch
		}
		data.allowlist = allowlist
	}
	if err := validateSnapshot(data); err != nil {
		fmt.Fprintf(stderr, "invalid: %v\n", err)
		return exitMatch
	}

	fmt.Fprintf(stdout, "valid: blocklist=%d allowlist=%d\n", data.blocklist.Size(), data.allowlist.Size())
	return exitOK
}

func loadSnapshot(path string) (*snapshot, error) {
	contents, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("read %q: %w", path, err)
	}

	if isGzip(contents) {
		blocklist, allowlist, dataFile, err := trie.Deserialize(contents)
		if err != nil {
			return nil, fmt.Errorf("deserialize %q: %w", path, err)
		}
		result := &snapshot{blocklist: blocklist, allowlist: allowlist, dataFile: dataFile}
		if err := validateSnapshot(result); err != nil {
			return nil, fmt.Errorf("invalid snapshot %q: %w", path, err)
		}
		return result, nil
	}

	blocklist, err := loadTextList(path, "blocklist")
	if err != nil {
		return nil, err
	}
	result := &snapshot{blocklist: blocklist, allowlist: trie.New()}
	if err := validateSnapshot(result); err != nil {
		return nil, fmt.Errorf("invalid snapshot %q: %w", path, err)
	}
	return result, nil
}

func loadTextList(path, kind string) (*trie.Trie, error) {
	file, err := os.Open(path)
	if err != nil {
		return nil, fmt.Errorf("open %s %q: %w", kind, path, err)
	}
	defer file.Close()

	result := trie.New()
	seen := make(map[string]int)
	scanner := bufio.NewScanner(file)
	scanner.Buffer(make([]byte, 4096), 1024*1024)
	lineNumber := 0
	for scanner.Scan() {
		lineNumber++
		value := strings.TrimSpace(scanner.Text())
		if value == "" || strings.HasPrefix(value, "#") {
			continue
		}
		domain := disposable.NormalizeDomain(value)
		if !disposable.IsValidDomain(domain) {
			return nil, fmt.Errorf("%s %q line %d: invalid domain %q", kind, path, lineNumber, value)
		}
		if previousLine, ok := seen[domain]; ok {
			return nil, fmt.Errorf("%s %q line %d: duplicate domain %q, first seen on line %d", kind, path, lineNumber, value, previousLine)
		}
		seen[domain] = lineNumber
		result.Insert(domain)
	}
	if err := scanner.Err(); err != nil {
		return nil, fmt.Errorf("read %s %q: %w", kind, path, err)
	}
	if result.Size() == 0 {
		return nil, fmt.Errorf("%s %q contains no domains", kind, path)
	}
	return result, nil
}

func validateSnapshot(data *snapshot) error {
	if data == nil || data.blocklist == nil || data.allowlist == nil {
		return errors.New("missing blocklist or allowlist")
	}
	if data.blocklist.Size() == 0 {
		return errors.New("blocklist is empty")
	}

	if data.dataFile != nil {
		if data.dataFile.DomainCount != len(data.dataFile.Blocklist) {
			return fmt.Errorf("blocklist count metadata is %d, contains %d entries", data.dataFile.DomainCount, len(data.dataFile.Blocklist))
		}
		if data.blocklist.Size() != len(data.dataFile.Blocklist) {
			return fmt.Errorf("blocklist contains duplicate entries")
		}
		if data.allowlist.Size() != len(data.dataFile.Allowlist) {
			return fmt.Errorf("allowlist contains duplicate entries")
		}
		if err := validateDomainEntries("blocklist", data.dataFile.Blocklist); err != nil {
			return err
		}
		if err := validateDomainEntries("allowlist", data.dataFile.Allowlist); err != nil {
			return err
		}
	}

	blocklist := domainSet(data.blocklist.GetAll())
	for _, domain := range data.allowlist.GetAll() {
		if _, ok := blocklist[domain]; ok {
			return fmt.Errorf("domain %q appears in both blocklist and allowlist", domain)
		}
	}
	return nil
}

func validateDomainEntries(kind string, domains []string) error {
	seen := make(map[string]struct{}, len(domains))
	for _, value := range domains {
		domain := disposable.NormalizeDomain(value)
		if domain != value || !disposable.IsValidDomain(domain) {
			return fmt.Errorf("%s contains invalid domain %q", kind, value)
		}
		if _, ok := seen[domain]; ok {
			return fmt.Errorf("%s contains duplicate domain %q", kind, value)
		}
		seen[domain] = struct{}{}
	}
	return nil
}

func readInputLines(input io.Reader) ([]string, error) {
	scanner := bufio.NewScanner(input)
	scanner.Buffer(make([]byte, 4096), 1024*1024)
	var lines []string
	for scanner.Scan() {
		lines = append(lines, scanner.Text())
	}
	return lines, scanner.Err()
}

func queryDomain(value string) (string, error) {
	if strings.Contains(value, "@") {
		if strings.Count(value, "@") != 1 {
			return "", fmt.Errorf("invalid email address %q", value)
		}
		parts := strings.SplitN(value, "@", 2)
		if strings.TrimSpace(parts[0]) == "" {
			return "", fmt.Errorf("invalid email address %q", value)
		}
	}

	domain := disposable.NormalizeDomain(disposable.ExtractDomain(value))
	if !disposable.IsValidDomain(domain) {
		return "", fmt.Errorf("invalid email address or domain %q", value)
	}
	return domain, nil
}

func (data *snapshot) isDisposable(domain string) bool {
	if data.allowlist.ContainsHierarchical(domain) {
		return false
	}
	return data.blocklist.ContainsHierarchical(domain)
}

func domainSet(domains []string) map[string]struct{} {
	result := make(map[string]struct{}, len(domains))
	for _, domain := range domains {
		result[domain] = struct{}{}
	}
	return result
}

func sortedDifference(left, right map[string]struct{}) []string {
	result := make([]string, 0)
	for domain := range left {
		if _, ok := right[domain]; !ok {
			result = append(result, domain)
		}
	}
	sort.Strings(result)
	return result
}

func isGzip(contents []byte) bool {
	return len(contents) >= 2 && contents[0] == 0x1f && contents[1] == 0x8b
}

func writeUsage(w io.Writer) {
	fmt.Fprintln(w, "Usage: disposable <query|diff|validate> [flags]")
	fmt.Fprintln(w, "")
	fmt.Fprintln(w, "query reads addresses or domains from arguments, -input, or stdin.")
	fmt.Fprintln(w, "diff compares blocklists from two data.bin snapshots or text files.")
	fmt.Fprintln(w, "validate checks a data.bin snapshot or blocklist text file for integrity.")
}
