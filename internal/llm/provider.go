// Package llm defines the LLM abstraction used to turn extracted git
// metadata into STAR-format accomplishment bullets. The Provider interface
// (PRD §7.4) keeps Ollama (v0.1 default) and OpenAI (feat-014) swappable;
// future backends (Claude, Gemini, llama.cpp via HTTP) only need to satisfy
// the same three methods.
package llm

import "context"

// Provider is the LLM backend contract. Implementations MUST honor ctx
// cancellation so Ctrl+C and per-call timeouts abort cleanly (PRD §7.4).
type Provider interface {
	Complete(ctx context.Context, req CompletionRequest) (CompletionResponse, error)
	Name() string
	Model() string
}

// CompletionRequest is a single inference request. JSONSchema, when
// non-empty, is passed through verbatim to the provider's structured-output
// mechanism (Ollama: GenerateRequest.Format; OpenAI: response_format).
// Pass `[]byte("\"json\"")` for Ollama's legacy JSON-mode shorthand.
type CompletionRequest struct {
	Prompt     string
	JSONSchema []byte
}

// CompletionResponse is the raw text returned plus best-effort accounting.
// TokensUsed is provider-defined (input+output for Ollama; total for OpenAI)
// and exists for logging/cost-tracking, not as a hard contract.
type CompletionResponse struct {
	Text         string
	TokensUsed   int
	FinishReason string
}
