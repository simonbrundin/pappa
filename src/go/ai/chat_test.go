package ai

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestChatUsesChatCompletions(t *testing.T) {
	var gotPath string
	var gotBody string

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPath = r.URL.Path
		buf := make([]byte, r.ContentLength)
		_, _ = r.Body.Read(buf)
		gotBody = string(buf)

		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"choices":[{"message":{"content":"hej hej"}}]}`))
	}))
	defer server.Close()

	provider := &OpenAIProvider{
		Endpoint:   server.URL,
		Model:      "testmodell",
		HTTPClient: server.Client(),
	}

	reply, err := provider.Chat(context.Background(), []ChatMessage{
		{Role: "system", Content: "du är en assistent"},
		{Role: "user", Content: "hej"},
	})
	if err != nil {
		t.Fatalf("Chat misslyckades: %v", err)
	}
	if reply != "hej hej" {
		t.Errorf("fel svar: %q", reply)
	}
	if gotPath != "/chat/completions" {
		t.Errorf("anropade %q istället för /chat/completions", gotPath)
	}
	if gotBody == "" {
		t.Error("ingen fråga skickades till AI:t")
	}
}

func TestChatUsesResponsesAPIWithReasoningEffort(t *testing.T) {
	var gotPath string

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPath = r.URL.Path

		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"output":[{"type":"message","content":[{"type":"output_text","text":"svar"}]}]}`))
	}))
	defer server.Close()

	provider := &OpenAIProvider{
		Endpoint:        server.URL,
		Model:           "testmodell",
		ReasoningEffort: "medium",
		HTTPClient:      server.Client(),
	}

	reply, err := provider.Chat(context.Background(), []ChatMessage{
		{Role: "user", Content: "hej"},
	})
	if err != nil {
		t.Fatalf("Chat misslyckades: %v", err)
	}
	if reply != "svar" {
		t.Errorf("fel svar: %q", reply)
	}
	if gotPath != "/responses" {
		t.Errorf("anropade %q istället för /responses", gotPath)
	}
}

func TestChatRejectsEmptyConversation(t *testing.T) {
	provider := &OpenAIProvider{Endpoint: "http://exempel.se"}

	if _, err := provider.Chat(context.Background(), nil); err == nil {
		t.Error("väntade ett fel för en tom konversation")
	}
}
