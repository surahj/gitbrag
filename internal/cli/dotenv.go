package cli

import (
	"bufio"
	"fmt"
	"io"
	"os"
	"strings"
)

// loadDotEnvFile reads the file at path (typically "./.env") and sets each
// KEY=VALUE pair as an environment variable when the key is not already set.
// Pre-existing env vars always win — the file is a fallback so the user can
// override a single var via `OPENAI_API_KEY=... ./bin/gitbrag` without
// editing .env.
//
// Returns the number of variables loaded. A missing file is not an error
// (returns 0, nil) — .env is optional. Parse errors return a wrapped error
// citing the offending line number.
//
// Format: one entry per line. Comments start with `#`. Blank lines ignored.
// Optional leading `export ` is stripped (matches shell .env convention).
// Values may be wrapped in matching single or double quotes; the quotes are
// stripped. No escape processing inside quotes — gitbrag only needs to
// carry tokens, not arbitrary shell payloads.
func loadDotEnvFile(path string) (int, error) {
	f, err := os.Open(path)
	if err != nil {
		if os.IsNotExist(err) {
			return 0, nil
		}
		return 0, fmt.Errorf("open %s: %w", path, err)
	}
	defer f.Close()
	return parseDotEnv(f)
}

func parseDotEnv(r io.Reader) (int, error) {
	scanner := bufio.NewScanner(r)
	loaded := 0
	for lineNum := 1; scanner.Scan(); lineNum++ {
		line := strings.TrimSpace(scanner.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		line = strings.TrimPrefix(line, "export ")
		line = strings.TrimSpace(line)

		eq := strings.IndexByte(line, '=')
		if eq <= 0 {
			return loaded, fmt.Errorf(".env line %d: expected KEY=VALUE, got %q", lineNum, line)
		}
		key := strings.TrimSpace(line[:eq])
		val := strings.TrimSpace(line[eq+1:])
		val = stripMatchingQuotes(val)

		if _, already := os.LookupEnv(key); already {
			continue
		}
		if err := os.Setenv(key, val); err != nil {
			return loaded, fmt.Errorf(".env line %d: setenv %s: %w", lineNum, key, err)
		}
		loaded++
	}
	if err := scanner.Err(); err != nil {
		return loaded, fmt.Errorf("scan .env: %w", err)
	}
	return loaded, nil
}

func stripMatchingQuotes(s string) string {
	if len(s) >= 2 {
		first, last := s[0], s[len(s)-1]
		if (first == '"' && last == '"') || (first == '\'' && last == '\'') {
			return s[1 : len(s)-1]
		}
	}
	return s
}
