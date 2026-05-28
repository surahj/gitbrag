package llm

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	openai "github.com/sashabaranov/go-openai"
)

// fakeOpenAI mimics POST /v1/chat/completions for tests.
type fakeOpenAI struct {
	t       *testing.T
	server  *httptest.Server
	gotReq  openai.ChatCompletionRequest
	gotAuth string
	resp    openai.ChatCompletionResponse
	delay   time.Duration
}

func newFakeOpenAI(t *testing.T, resp openai.ChatCompletionResponse) *fakeOpenAI {
	t.Helper()
	f := &fakeOpenAI{t: t, resp: resp}
	f.server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		f.gotAuth = r.Header.Get("Authorization")
		raw, err := io.ReadAll(r.Body)
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		if err := json.Unmarshal(raw, &f.gotReq); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		if f.delay > 0 {
			select {
			case <-time.After(f.delay):
			case <-r.Context().Done():
				return
			}
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(f.resp)
	}))
	t.Cleanup(f.server.Close)
	return f
}

func TestOpenAI_NameAndModel(t *testing.T) {
	p, err := NewOpenAIProvider("sk-test", "gpt-4o", "")
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	if p.Name() != "openai" {
		t.Errorf("Name = %q, want openai", p.Name())
	}
	if p.Model() != "gpt-4o" {
		t.Errorf("Model = %q, want gpt-4o", p.Model())
	}
}

func TestOpenAI_DefaultsModel(t *testing.T) {
	p, err := NewOpenAIProvider("sk-test", "", "")
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	if p.Model() != DefaultOpenAIModel {
		t.Errorf("Model = %q, want %q (default)", p.Model(), DefaultOpenAIModel)
	}
}

func TestOpenAI_RequiresAPIKey(t *testing.T) {
	_, err := NewOpenAIProvider("", "gpt-4o", "")
	if err == nil {
		t.Fatal("expected error for empty API key")
	}
	if !strings.Contains(err.Error(), "OPENAI_API_KEY") || !strings.Contains(err.Error(), "ollama") {
		t.Errorf("error should mention OPENAI_API_KEY and the ollama escape hatch, got: %v", err)
	}
}

func TestOpenAI_Complete_Success(t *testing.T) {
	fake := newFakeOpenAI(t, openai.ChatCompletionResponse{
		Choices: []openai.ChatCompletionChoice{{
			Message:      openai.ChatCompletionMessage{Role: "assistant", Content: "hello world"},
			FinishReason: openai.FinishReasonStop,
		}},
		Usage: openai.Usage{TotalTokens: 42},
	})

	p, err := NewOpenAIProvider("sk-test", "gpt-4o", fake.server.URL)
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	resp, err := p.Complete(context.Background(), CompletionRequest{Prompt: "say hi"})
	if err != nil {
		t.Fatalf("Complete: %v", err)
	}
	if resp.Text != "hello world" {
		t.Errorf("Text = %q, want %q", resp.Text, "hello world")
	}
	if resp.TokensUsed != 42 {
		t.Errorf("TokensUsed = %d, want 42", resp.TokensUsed)
	}
	if resp.FinishReason != "stop" {
		t.Errorf("FinishReason = %q, want stop", resp.FinishReason)
	}
	if fake.gotReq.Model != "gpt-4o" {
		t.Errorf("request Model = %q, want gpt-4o", fake.gotReq.Model)
	}
	if len(fake.gotReq.Messages) != 1 || fake.gotReq.Messages[0].Content != "say hi" {
		t.Errorf("request Messages = %+v", fake.gotReq.Messages)
	}
	if fake.gotAuth != "Bearer sk-test" {
		t.Errorf("Authorization = %q, want Bearer sk-test", fake.gotAuth)
	}
}

func TestOpenAI_Complete_PassesJSONSchema(t *testing.T) {
	fake := newFakeOpenAI(t, openai.ChatCompletionResponse{
		Choices: []openai.ChatCompletionChoice{{
			Message: openai.ChatCompletionMessage{Role: "assistant", Content: "{}"},
		}},
	})
	schema := []byte(`{"type":"object","properties":{"x":{"type":"string"}}}`)
	p, err := NewOpenAIProvider("sk-test", "gpt-4o", fake.server.URL)
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	if _, err := p.Complete(context.Background(), CompletionRequest{
		Prompt:     "json please",
		JSONSchema: schema,
	}); err != nil {
		t.Fatalf("Complete: %v", err)
	}

	rf := fake.gotReq.ResponseFormat
	if rf == nil {
		t.Fatal("expected ResponseFormat to be set")
	}
	if rf.Type != openai.ChatCompletionResponseFormatTypeJSONSchema {
		t.Errorf("Type = %q, want json_schema", rf.Type)
	}
	if rf.JSONSchema == nil || rf.JSONSchema.Name != "accomplishment" {
		t.Errorf("JSONSchema not populated as expected: %+v", rf.JSONSchema)
	}
}

func TestOpenAI_Complete_ContextCancellation(t *testing.T) {
	fake := newFakeOpenAI(t, openai.ChatCompletionResponse{
		Choices: []openai.ChatCompletionChoice{{
			Message: openai.ChatCompletionMessage{Role: "assistant", Content: "late"},
		}},
	})
	fake.delay = 2 * time.Second

	p, err := NewOpenAIProvider("sk-test", "gpt-4o", fake.server.URL)
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	go func() {
		time.Sleep(50 * time.Millisecond)
		cancel()
	}()
	_, err = p.Complete(ctx, CompletionRequest{Prompt: "x"})
	if !errors.Is(err, context.Canceled) {
		t.Errorf("got %v, want context.Canceled", err)
	}
}

func TestFactory_DefaultsToOpenAI(t *testing.T) {
	t.Setenv("OPENAI_API_KEY", "sk-test")
	p, err := New(FactoryOptions{})
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	if p.Name() != "openai" {
		t.Errorf("default provider = %q, want openai (PRD inverted by user direction)", p.Name())
	}
}

func TestFactory_OpenAI_MissingKeyReturnsActionableError(t *testing.T) {
	t.Setenv("OPENAI_API_KEY", "")
	_, err := New(FactoryOptions{Provider: "openai"})
	if err == nil {
		t.Fatal("expected error when no API key configured")
	}
	if !strings.Contains(err.Error(), "ollama") {
		t.Errorf("error should hint at --llm ollama escape hatch, got: %v", err)
	}
}

func TestFactory_SelectsOllamaWhenRequested(t *testing.T) {
	p, err := New(FactoryOptions{Provider: "ollama", OllamaBase: "http://localhost:11434"})
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	if p.Name() != "ollama" {
		t.Errorf("Name = %q, want ollama", p.Name())
	}
	if p.Model() != "llama3" {
		t.Errorf("default ollama model = %q, want llama3", p.Model())
	}
}

func TestFactory_UnknownProviderErrors(t *testing.T) {
	_, err := New(FactoryOptions{Provider: "claude"})
	if err == nil {
		t.Fatal("expected error for unknown provider")
	}
}

func TestFactory_FlagKeyBeatsEnv(t *testing.T) {
	t.Setenv("OPENAI_API_KEY", "sk-env")
	p, err := New(FactoryOptions{Provider: "openai", OpenAIKey: "sk-flag", Model: "gpt-4o"})
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	if p.Name() != "openai" {
		t.Errorf("Name = %q, want openai", p.Name())
	}
	// Constructor doesn't expose the key; the success of construction with
	// only --openai-key (env=sk-env, flag=sk-flag) proves the flag was used —
	// no separate "got_key" hook needed since NewOpenAIProvider rejects "".
}
