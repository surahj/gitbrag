package llm

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	openai "github.com/sashabaranov/go-openai"
)

// DefaultOpenAIModel is the model used when --model is not specified. We
// pick the small, cheap, fast variant by default; users can override with
// --model gpt-4o (or any other) when they want more quality.
const DefaultOpenAIModel = "gpt-4o-mini"

// OpenAIProvider talks to the OpenAI Chat Completions API via the
// community-standard go-openai client. It is the v0.1 default — see
// feedback-llm-default-provider memory and CLAUDE.md for the rationale that
// inverts PRD §5.5.2.
type OpenAIProvider struct {
	client *openai.Client
	model  string
}

// NewOpenAIProvider builds a provider against apiKey and optional baseURL.
// baseURL is mainly for tests (httptest server URL) and for OpenAI-compatible
// gateways; pass "" to hit api.openai.com.
func NewOpenAIProvider(apiKey, model, baseURL string) (*OpenAIProvider, error) {
	if apiKey == "" {
		return nil, errors.New("openai: API key is required — set OPENAI_API_KEY, pass --openai-key, or use --llm ollama")
	}
	if model == "" {
		model = DefaultOpenAIModel
	}
	cfg := openai.DefaultConfig(apiKey)
	if baseURL != "" {
		cfg.BaseURL = strings.TrimRight(baseURL, "/") + "/v1"
	}
	return &OpenAIProvider{
		client: openai.NewClientWithConfig(cfg),
		model:  model,
	}, nil
}

// Name implements Provider.
func (p *OpenAIProvider) Name() string { return "openai" }

// Model implements Provider.
func (p *OpenAIProvider) Model() string { return p.model }

// Complete sends a single Chat Completion request. When req.JSONSchema is
// set we use response_format=json_schema so the model returns structured
// JSON directly; otherwise plain text.
func (p *OpenAIProvider) Complete(ctx context.Context, req CompletionRequest) (CompletionResponse, error) {
	chatReq := openai.ChatCompletionRequest{
		Model: p.model,
		Messages: []openai.ChatCompletionMessage{
			{Role: openai.ChatMessageRoleUser, Content: req.Prompt},
		},
	}
	if len(req.JSONSchema) > 0 {
		chatReq.ResponseFormat = &openai.ChatCompletionResponseFormat{
			Type: openai.ChatCompletionResponseFormatTypeJSONSchema,
			JSONSchema: &openai.ChatCompletionResponseFormatJSONSchema{
				Name:   "accomplishment",
				Schema: json.RawMessage(req.JSONSchema),
				Strict: true,
			},
		}
	}

	resp, err := p.client.CreateChatCompletion(ctx, chatReq)
	if err != nil {
		if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
			return CompletionResponse{}, err
		}
		return CompletionResponse{}, fmt.Errorf("openai: %w", err)
	}
	if len(resp.Choices) == 0 {
		return CompletionResponse{}, errors.New("openai: empty choices in response")
	}
	choice := resp.Choices[0]
	return CompletionResponse{
		Text:         choice.Message.Content,
		TokensUsed:   resp.Usage.TotalTokens,
		FinishReason: string(choice.FinishReason),
	}, nil
}
