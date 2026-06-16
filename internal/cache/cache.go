// Package cache provides a SQLite-backed prompt-response cache for gitbrag's
// LLM calls. Responses are stored keyed by a SHA-256 hash of the provider,
// model, prompt text, and JSON schema so that any change to those inputs
// automatically produces a cache miss.
package cache

import (
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"fmt"
	"os"
	"path/filepath"
	"time"

	_ "modernc.org/sqlite" // pure-Go SQLite driver, no CGo
)

const schema = `
CREATE TABLE IF NOT EXISTS prompt_cache (
    key        TEXT    PRIMARY KEY,
    response   TEXT    NOT NULL,
    created_at INTEGER NOT NULL
);`

// Cache is the minimal interface the LLM layer needs from the cache store.
type Cache interface {
	Get(key string) (response string, hit bool, err error)
	Set(key, response string) error
	Clear() error
	Close() error
}

// SQLiteCache is a persistent, file-backed prompt-response cache.
type SQLiteCache struct {
	db *sql.DB
}

// DefaultPath returns the default cache file location: ~/.gitbrag/cache.db.
func DefaultPath() string {
	home, err := os.UserHomeDir()
	if err != nil {
		return filepath.Join(".", ".gitbrag", "cache.db")
	}
	return filepath.Join(home, ".gitbrag", "cache.db")
}

// Open opens (or creates) the SQLite cache at path. The parent directory is
// created if it does not exist.
func Open(path string) (*SQLiteCache, error) {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return nil, fmt.Errorf("cache: create dir: %w", err)
	}
	db, err := sql.Open("sqlite", path)
	if err != nil {
		return nil, fmt.Errorf("cache: open db: %w", err)
	}
	if _, err := db.Exec(schema); err != nil {
		db.Close()
		return nil, fmt.Errorf("cache: create table: %w", err)
	}
	return &SQLiteCache{db: db}, nil
}

// Get returns the cached response for key. hit is false on a cache miss.
func (c *SQLiteCache) Get(key string) (string, bool, error) {
	var resp string
	err := c.db.QueryRow(`SELECT response FROM prompt_cache WHERE key = ?`, key).Scan(&resp)
	if err == sql.ErrNoRows {
		return "", false, nil
	}
	if err != nil {
		return "", false, fmt.Errorf("cache: get: %w", err)
	}
	return resp, true, nil
}

// Set stores a response under key. Existing entries are replaced.
func (c *SQLiteCache) Set(key, response string) error {
	_, err := c.db.Exec(
		`INSERT OR REPLACE INTO prompt_cache (key, response, created_at) VALUES (?, ?, ?)`,
		key, response, time.Now().Unix(),
	)
	if err != nil {
		return fmt.Errorf("cache: set: %w", err)
	}
	return nil
}

// Clear removes all entries from the cache.
func (c *SQLiteCache) Clear() error {
	if _, err := c.db.Exec(`DELETE FROM prompt_cache`); err != nil {
		return fmt.Errorf("cache: clear: %w", err)
	}
	return nil
}

// Close closes the underlying database connection.
func (c *SQLiteCache) Close() error {
	return c.db.Close()
}

// CacheKey returns the SHA-256 hex digest of (provider, model, prompt, schema).
// Any change to any of these inputs produces a different key — ensuring that
// changing the model, provider, prompt template, or output schema never
// returns a stale cached response.
func CacheKey(provider, model, prompt string, schema []byte) string {
	h := sha256.New()
	h.Write([]byte(provider))
	h.Write([]byte{0})
	h.Write([]byte(model))
	h.Write([]byte{0})
	h.Write([]byte(prompt))
	h.Write([]byte{0})
	h.Write(schema)
	return hex.EncodeToString(h.Sum(nil))
}
