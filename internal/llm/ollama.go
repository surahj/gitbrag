package llm

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strings"

	"github.com/ollama/ollama/api"
)

// DefaultOllamaBaseURL is where a vanilla `ollama serve` listens.
const DefaultOllamaBaseURL = "http://localhost:11434"

// OllamaProvider talks to a local (or remote) Ollama daemon via its official
// Go client. v0.1 default — runs entirely on the user's machine so no
// metadata leaves it (PRD §6.2).
type OllamaProvider struct {
	client *api.Client
	model  string
	base   string // retained for friendly error messages
}

// NewOllamaProvider builds a provider against base (defaults to
// DefaultOllamaBaseURL when empty). model is the Ollama model tag, e.g.
// "llama3" or "qwen2.5-coder".
func NewOllamaProvider(base, model string) (*OllamaProvider, error) {
	if model == "" {
		return nil, errors.New("ollama: model name is required")
	}
	if base == "" {
		base = DefaultOllamaBaseURL
	}
	u, err := url.Parse(base)
	if err != nil {
		return nil, fmt.Errorf("ollama: invalid base URL %q: %w", base, err)
	}
	return &OllamaProvider{
		client: api.NewClient(u, http.DefaultClient),
		model:  model,
		base:   base,
	}, nil
}

// Name implements Provider.
func (p *OllamaProvider) Name() string { return "ollama" }

// Model implements Provider.
func (p *OllamaProvider) Model() string { return p.model }

// Complete sends a single non-streamed Generate call and accumulates the
// final response. When req.JSONSchema is set it is passed verbatim as the
// Ollama Format field (structured-output mode in recent Ollama versions).
func (p *OllamaProvider) Complete(ctx context.Context, req CompletionRequest) (CompletionResponse, error) {
	stream := false
	gr := &api.GenerateRequest{
		Model:  p.model,
		Prompt: req.Prompt,
		Stream: &stream,
	}
	if len(req.JSONSchema) > 0 {
		gr.Format = json.RawMessage(req.JSONSchema)
	}

	var resp CompletionResponse
	err := p.client.Generate(ctx, gr, func(g api.GenerateResponse) error {
		resp.Text += g.Response
		if g.Done {
			resp.TokensUsed = g.PromptEvalCount + g.EvalCount
			resp.FinishReason = g.DoneReason
		}
		return nil
	})
	if err != nil {
		return CompletionResponse{}, p.friendlyError(err)
	}
	return resp, nil
}

// friendlyError converts opaque transport errors into a clear setup hint
// per PRD §6.3: "Clear error and setup instructions when Ollama isn't running."
func (p *OllamaProvider) friendlyError(err error) error {
	if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
		return err
	}
	if isConnRefused(err) {
		return fmt.Errorf("ollama: cannot reach %s — is `ollama serve` running? install via https://ollama.com (underlying: %w)", p.base, err)
	}
	return fmt.Errorf("ollama: %w", err)
}

func isConnRefused(err error) bool {
	return strings.Contains(strings.ToLower(err.Error()), "connection refused")
}
