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

	"github.com/ollama/ollama/api"
)

// fakeOllama spins up an httptest.Server that mimics the /api/generate
// endpoint. The handler captures the decoded request for assertions and
// returns the canned response body.
type fakeOllama struct {
	t          *testing.T
	server     *httptest.Server
	gotReq     api.GenerateRequest
	respBody   []byte
	delay      time.Duration
	statusCode int
}

func newFakeOllama(t *testing.T, resp api.GenerateResponse) *fakeOllama {
	t.Helper()
	body, err := json.Marshal(resp)
	if err != nil {
		t.Fatalf("marshal resp: %v", err)
	}
	f := &fakeOllama{t: t, respBody: body, statusCode: http.StatusOK}
	f.server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/generate" {
			http.NotFound(w, r)
			return
		}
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
		w.WriteHeader(f.statusCode)
		_, _ = w.Write(f.respBody)
	}))
	t.Cleanup(f.server.Close)
	return f
}

func TestOllama_NameAndModel(t *testing.T) {
	p, err := NewOllamaProvider("", "llama3")
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	if p.Name() != "ollama" {
		t.Errorf("Name = %q, want ollama", p.Name())
	}
	if p.Model() != "llama3" {
		t.Errorf("Model = %q, want llama3", p.Model())
	}
}

func TestOllama_RequiresModel(t *testing.T) {
	if _, err := NewOllamaProvider("", ""); err == nil {
		t.Fatal("expected error for empty model")
	}
}

func TestOllama_RejectsInvalidBaseURL(t *testing.T) {
	if _, err := NewOllamaProvider("://not-a-url", "llama3"); err == nil {
		t.Fatal("expected error for invalid base URL")
	}
}

func TestOllama_Complete_Success(t *testing.T) {
	fake := newFakeOllama(t, api.GenerateResponse{
		Model:      "llama3",
		Response:   "hello world",
		Done:       true,
		DoneReason: "stop",
	})
	fake.respBody = mustMarshalWithMetrics(t, "llama3", "hello world", "stop", 5, 7)

	p, err := NewOllamaProvider(fake.server.URL, "llama3")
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
	if resp.FinishReason != "stop" {
		t.Errorf("FinishReason = %q, want stop", resp.FinishReason)
	}
	if resp.TokensUsed != 12 { // prompt_eval_count(5) + eval_count(7)
		t.Errorf("TokensUsed = %d, want 12", resp.TokensUsed)
	}
	if fake.gotReq.Model != "llama3" {
		t.Errorf("request Model = %q, want llama3", fake.gotReq.Model)
	}
	if fake.gotReq.Prompt != "say hi" {
		t.Errorf("request Prompt = %q, want %q", fake.gotReq.Prompt, "say hi")
	}
	if fake.gotReq.Stream == nil || *fake.gotReq.Stream {
		t.Errorf("request Stream = %v, want false (non-nil pointer)", fake.gotReq.Stream)
	}
}

func TestOllama_Complete_PassesJSONSchema(t *testing.T) {
	fake := newFakeOllama(t, api.GenerateResponse{
		Model: "llama3", Response: "{}", Done: true, DoneReason: "stop",
	})
	schema := []byte(`{"type":"object","properties":{"x":{"type":"string"}}}`)
	p, err := NewOllamaProvider(fake.server.URL, "llama3")
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	if _, err := p.Complete(context.Background(), CompletionRequest{
		Prompt:     "json please",
		JSONSchema: schema,
	}); err != nil {
		t.Fatalf("Complete: %v", err)
	}

	// The Ollama client serializes Format as raw JSON inline; round-trip the
	// captured bytes through json.Marshal to compare normalized forms.
	gotJSON, err := json.Marshal(fake.gotReq.Format)
	if err != nil {
		t.Fatalf("marshal got Format: %v", err)
	}
	wantJSON, _ := json.Marshal(json.RawMessage(schema))
	if string(gotJSON) != string(wantJSON) {
		t.Errorf("Format mismatch\n got: %s\nwant: %s", gotJSON, wantJSON)
	}
}

func TestOllama_Complete_ConnectionRefusedFriendlyError(t *testing.T) {
	// Spin up a server then close it so the address refuses connections.
	srv := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {}))
	closedURL := srv.URL
	srv.Close()

	p, err := NewOllamaProvider(closedURL, "llama3")
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	_, err = p.Complete(context.Background(), CompletionRequest{Prompt: "x"})
	if err == nil {
		t.Fatal("expected error against closed server")
	}
	if !strings.Contains(err.Error(), "ollama serve") {
		t.Errorf("error should hint at `ollama serve`, got: %v", err)
	}
}

func TestOllama_Complete_ContextCancellation(t *testing.T) {
	fake := newFakeOllama(t, api.GenerateResponse{Done: true})
	fake.delay = 2 * time.Second

	p, err := NewOllamaProvider(fake.server.URL, "llama3")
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

// mustMarshalWithMetrics returns a GenerateResponse JSON with embedded
// Metrics fields populated. (Constructing Metrics inline in the struct
// literal is awkward because the field is unnamed.)
func mustMarshalWithMetrics(t *testing.T, model, body, reason string, promptEval, eval int) []byte {
	t.Helper()
	r := api.GenerateResponse{
		Model: model, Response: body, Done: true, DoneReason: reason,
	}
	r.PromptEvalCount = promptEval
	r.EvalCount = eval
	b, err := json.Marshal(r)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	return b
}
