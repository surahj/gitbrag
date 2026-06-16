package cache

import (
	"path/filepath"
	"testing"
)

func openTemp(t *testing.T) *SQLiteCache {
	t.Helper()
	c, err := Open(filepath.Join(t.TempDir(), "cache.db"))
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	t.Cleanup(func() { c.Close() })
	return c
}

func TestGetMiss(t *testing.T) {
	c := openTemp(t)
	_, hit, err := c.Get("nonexistent")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if hit {
		t.Fatal("expected cache miss, got hit")
	}
}

func TestSetAndGet(t *testing.T) {
	c := openTemp(t)
	if err := c.Set("k1", "response text"); err != nil {
		t.Fatalf("Set: %v", err)
	}
	resp, hit, err := c.Get("k1")
	if err != nil {
		t.Fatalf("Get: %v", err)
	}
	if !hit {
		t.Fatal("expected cache hit")
	}
	if resp != "response text" {
		t.Fatalf("expected %q, got %q", "response text", resp)
	}
}

func TestSetOverwrites(t *testing.T) {
	c := openTemp(t)
	_ = c.Set("k", "v1")
	_ = c.Set("k", "v2")
	resp, _, _ := c.Get("k")
	if resp != "v2" {
		t.Fatalf("expected v2, got %q", resp)
	}
}

func TestClear(t *testing.T) {
	c := openTemp(t)
	_ = c.Set("k1", "v1")
	_ = c.Set("k2", "v2")
	if err := c.Clear(); err != nil {
		t.Fatalf("Clear: %v", err)
	}
	_, hit, _ := c.Get("k1")
	if hit {
		t.Fatal("expected miss after clear")
	}
}

func TestCacheKey_DifferentInputsDifferentKeys(t *testing.T) {
	k1 := CacheKey("openai", "gpt-4o-mini", "prompt A", []byte(`{"schema":1}`))
	k2 := CacheKey("openai", "gpt-4o-mini", "prompt B", []byte(`{"schema":1}`))
	k3 := CacheKey("openai", "gpt-4o",      "prompt A", []byte(`{"schema":1}`))
	k4 := CacheKey("openai", "gpt-4o-mini", "prompt A", []byte(`{"schema":2}`))

	keys := []string{k1, k2, k3, k4}
	seen := map[string]bool{}
	for _, k := range keys {
		if seen[k] {
			t.Fatalf("duplicate cache key: %s", k)
		}
		seen[k] = true
	}
}

func TestCacheKey_SameInputsSameKey(t *testing.T) {
	k1 := CacheKey("openai", "gpt-4o-mini", "prompt", []byte(`schema`))
	k2 := CacheKey("openai", "gpt-4o-mini", "prompt", []byte(`schema`))
	if k1 != k2 {
		t.Fatalf("expected identical keys, got %q vs %q", k1, k2)
	}
}

func TestPersistence(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "cache.db")

	c1, _ := Open(path)
	_ = c1.Set("persistent", "value")
	c1.Close()

	c2, _ := Open(path)
	defer c2.Close()
	resp, hit, _ := c2.Get("persistent")
	if !hit || resp != "value" {
		t.Fatalf("expected persistent hit, got hit=%v resp=%q", hit, resp)
	}
}
