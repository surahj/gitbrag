package llm

import (
	"fmt"
	"os"
	"strings"
)

// FactoryOptions selects and configures a Provider. The CLI populates this
// from --llm / --model / --openai-key flags plus environment variables.
//
// NOTE: defaults differ from PRD §5.5.2 by user direction — gitbrag uses
// OpenAI as the default, with Ollama as the privacy-conscious opt-in. See
// the feedback-llm-default-provider memory.
type FactoryOptions struct {
	Provider     string // "openai" (default) or "ollama"
	Model        string // empty = each provider's default
	OpenAIKey    string // overrides OPENAI_API_KEY env
	OllamaBase   string // empty = http://localhost:11434
}

// New builds the requested Provider, returning a clear actionable error
// when configuration is incomplete (e.g. OpenAI selected with no API key).
func New(opts FactoryOptions) (Provider, error) {
	switch strings.ToLower(strings.TrimSpace(opts.Provider)) {
	case "", "openai":
		key := opts.OpenAIKey
		if key == "" {
			key = os.Getenv("OPENAI_API_KEY")
		}
		return NewOpenAIProvider(key, opts.Model, "")
	case "ollama":
		model := opts.Model
		if model == "" {
			model = "llama3"
		}
		return NewOllamaProvider(opts.OllamaBase, model)
	default:
		return nil, fmt.Errorf("llm: unknown provider %q (supported: openai, ollama)", opts.Provider)
	}
}
