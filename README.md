# go-is-disposable-email

[![Go Reference](https://pkg.go.dev/badge/github.com/rezmoss/go-is-disposable-email.svg)](https://pkg.go.dev/github.com/rezmoss/go-is-disposable-email)
[![CI](https://github.com/rezmoss/go-is-disposable-email/actions/workflows/ci.yml/badge.svg)](https://github.com/rezmoss/go-is-disposable-email/actions/workflows/ci.yml)
[![Go Report Card](https://goreportcard.com/badge/github.com/rezmoss/go-is-disposable-email)](https://goreportcard.com/report/github.com/rezmoss/go-is-disposable-email)
[![License: MIT](https://img.shields.io/badge/License-MIT-yellow.svg)](https://opensource.org/licenses/MIT)

A high-performance Go package for detecting disposable/temporary email addresses. Uses a trie data structure for efficient lookups and supports hierarchical domain matching.

## Features

- **High Performance**: Trie-based data structure for O(m) lookups where m = domain length
- **Auto-Download**: Downloads data on first use, caches locally (~450KB compressed)
- **110,000+ Domains**: Merged from multiple trusted sources, updated weekly
- **Hierarchical Matching**: Detects subdomains of known disposable domains (e.g., `mail.tempmail.com`)
- **Runtime Extensible**: Add custom domains to blocklist/allowlist at runtime
- **Zero Dependencies**: Uses only Go standard library
- **Thread-Safe**: Safe for concurrent use with race-tested code
- **Error Handling**: Typed errors for programmatic error handling (`DownloadError`, `CacheError`, etc.)

## Installation

```bash
go get github.com/rezmoss/go-is-disposable-email
```

## Quick Start

```go
package main

import (
    "fmt"
    disposable "github.com/rezmoss/go-is-disposable-email"
)

func main() {
    // Check if an email is from a disposable domain
    if disposable.IsDisposable("user@tempmail.com") {
        fmt.Println("This is a disposable email!")
    }

    // Works with just domains too
    if disposable.IsDisposable("guerrillamail.com") {
        fmt.Println("This domain is disposable!")
    }

    // Legitimate emails return false
    if !disposable.IsDisposable("user@gmail.com") {
        fmt.Println("This is a legitimate email domain")
    }

    results := disposable.CheckBatch([]string{
        "user@tempmail.com",
        "user@gmail.com",
    })
    fmt.Println(results) // [true false]
}
```

## API

### Package-Level Functions

```go
// Check if email/domain is disposable
disposable.IsDisposable("user@tempmail.com") // true
disposable.IsDisposable("user@gmail.com")    // false

// Check multiple emails or domains in one call. Results keep input order.
disposable.CheckBatch([]string{
    "user@tempmail.com",
    "user@gmail.com",
}) // []bool{true, false}

// Add custom domains at runtime
disposable.AddDomains("custom-disposable.com")
disposable.AddAllowlist("legitimate-domain.com")

// Get statistics
stats := disposable.Stats()
fmt.Printf("Blocklist: %d domains\n", stats.BlocklistCount)

// Get all domains (useful for debugging)
blocklist := disposable.GetBlocklist()
allowlist := disposable.GetAllowlist()
```

### Custom Checker with Options

```go
import (
    "time"
    disposable "github.com/rezmoss/go-is-disposable-email"
)

// Create a checker with custom configuration
checker, err := disposable.New(
    disposable.WithAutoRefresh(24 * time.Hour),    // Enable auto-refresh
    disposable.WithCustomBlocklist("blocked.com"), // Add custom blocked domains
    disposable.WithCustomAllowlist("allowed.com"), // Add custom allowed domains
)
if err != nil {
    log.Fatal(err)
}
defer checker.Close()

// Use the checker
if checker.IsDisposable("user@tempmail.com") {
    // Handle disposable email
}

results := checker.CheckBatch([]string{
    "user@tempmail.com",
    "user@gmail.com",
}) // []bool{true, false}
```

Both `disposable.CheckBatch` and `checker.CheckBatch` call `IsDisposable` for each
input in order. A refresh or a list update can take effect between lookups.
Nil input returns nil, and an empty non-nil slice returns an empty non-nil slice.

### Available Options

| Option | Description |
|--------|-------------|
| `WithAutoRefresh(interval)` | Enable automatic background data updates (requires `Close()`) |
| `WithCacheDir(dir)` | Set cache directory for downloaded data |
| `WithHTTPTimeout(timeout)` | Set HTTP timeout for downloads |
| `WithCustomBlocklist(domains...)` | Add domains to block |
| `WithCustomAllowlist(domains...)` | Add domains to allow |
| `WithDataURL(url)` | Set custom URL for data.bin downloads |
| `WithLogger(logger)` | Set custom logger |

### Error Handling

For production systems, use the error-returning variants to distinguish between "not disposable" and "initialization failed":

```go
// Check with error handling
isDisposable, err := disposable.CheckEmail("user@tempmail.com")
if err != nil {
    // Handle error (network failure, cache issue, etc.)
    log.Printf("Check failed: %v", err)
}

// Check initialization status
if !disposable.IsReady() {
    err := disposable.InitError()
    log.Printf("Initialization failed: %v", err)
}

// Programmatic error type checking
if disposable.IsDownloadError(err) {
    // Handle download-specific error
}
if disposable.IsCacheError(err) {
    // Handle cache-specific error
}
```

## Data Sources

We gather and compile disposable email domains from various trusted sources. The database is automatically updated every Sunday at 2 AM UTC via GitHub Actions.

**Total unique domains: 110,000+**

To add domains to the blocklist, edit `data/manual.txt`. To stop a legitimate domain from being reported as disposable, add it to `data/manual-allowlist.txt` (one domain per line in both files).

## How It Works

1. **Trie Data Structure**: Domains are stored in a trie (prefix tree) with domains reversed for efficient suffix matching
2. **Hierarchical Matching**: When checking `mail.tempmail.com`, the package also checks `tempmail.com`
3. **Allowlist Priority**: Allowlisted domains (and their subdomains) take precedence over the blocklist
4. **Compressed Storage**: Data is serialized with gob and compressed with gzip (~370KB)

## Contributing

### Adding New Disposable Domains

1. Open an issue with the domain(s) you want to add
2. Or submit a PR adding domains to `data/manual.txt` (one domain per line)

### Reporting a False Positive

If a legitimate domain is reported as disposable, open an issue or submit a PR adding it to `data/manual-allowlist.txt`.

### Development

```bash
# Clone the repository
git clone https://github.com/rezmoss/go-is-disposable-email.git
cd go-is-disposable-email

# Run tests
go test -v ./...

# Run benchmarks
go test -bench=. ./...

# Update data.bin from sources
go run ./cmd/disposable-update -o ./data -v
```

### Local CLI

The `disposable` command provides local queries, blocklist diffs, and snapshot validation. It reads `data/data.bin` by default and never downloads data.

```bash
# Query arguments or read one address/domain per line from stdin
go run ./cmd/disposable query user@tempmail.com gmail.com
printf "user@tempmail.com\ngmail.com\n" | go run ./cmd/disposable query

# Emit one JSON object per query result
go run ./cmd/disposable query -format json -data ./data/data.bin -input addresses.txt

# Compare blocklists from two data.bin snapshots or text lists
go run ./cmd/disposable diff -old old-data.bin -new data/data.bin
go run ./cmd/disposable diff -format json -old old-blocklist.txt -new blocklist.txt

# Validate a binary snapshot or a text blocklist
go run ./cmd/disposable validate -data data/data.bin
go run ./cmd/disposable validate -data blocklist.txt -allowlist allowlist.txt
```

Text lists contain one domain per line. Empty lines and lines beginning with `#` are ignored. Query input uses the same rules. Query and diff return exit code `10` when a disposable match or blocklist change is found. Validation returns exit code `10` for invalid data. Exit code `2` indicates invalid command usage.

## Benchmarks

```
goos: darwin
goarch: arm64
BenchmarkIsDisposable-10              2948937    408.8 ns/op    0 B/op    0 allocs/op
BenchmarkIsDisposable_Parallel-10     5441361    219.8 ns/op    0 B/op    0 allocs/op
```

The single-item benchmarks above use lowercase inputs. `CheckBatch` also
allocates a result slice for each non-empty batch. To measure allocations for
the six-input batch, run `go test -run '^$' -bench '^BenchmarkCheckBatch$' -benchmem`.

## License

MIT License - see [LICENSE](LICENSE) file for details.

## Acknowledgments

- [FGRibreau/mailchecker](https://github.com/FGRibreau/mailchecker)
- [disposable-email-domains](https://github.com/disposable-email-domains/disposable-email-domains)
- [disposable/disposable-email-domains](https://github.com/disposable/disposable-email-domains)
- [7c/fakefilter](https://github.com/7c/fakefilter)
