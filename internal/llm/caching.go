package llm

import (
	"context"

	"github.com/odebodeopeyemi/gitbrag/internal/cache"
)

// CachingProvider wraps a Provider and transparently serves responses from a
// Cache when available, storing new responses after each live LLM call.
// Cache errors are non-fatal: a Get failure falls through to the real
// provider; a Set failure is silently ignored so a write error never kills
// an otherwise successful run.
type CachingProvider struct {
	inner Provider
	c     cache.Cache
}

// NewCachingProvider returns a Provider that caches responses in c.
func NewCachingProvider(p Provider, c cache.Cache) Provider {
	return &CachingProvider{inner: p, c: c}
}

func (cp *CachingProvider) Name() string  { return cp.inner.Name() }
func (cp *CachingProvider) Model() string { return cp.inner.Model() }

func (cp *CachingProvider) Complete(ctx context.Context, req CompletionRequest) (CompletionResponse, error) {
	key := cache.CacheKey(cp.inner.Name(), cp.inner.Model(), req.Prompt, req.JSONSchema)
	if text, hit, err := cp.c.Get(key); err == nil && hit {
		return CompletionResponse{Text: text}, nil
	}
	resp, err := cp.inner.Complete(ctx, req)
	if err != nil {
		return resp, err
	}
	_ = cp.c.Set(key, resp.Text)
	return resp, nil
}
