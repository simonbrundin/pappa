package ai

import (
	"context"
	"fmt"
	"strings"
)

// ChatMessage is one message in a conversation with the AI.
type ChatMessage struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

// Chat sends a conversation to the AI and returns the answer as plain text.
//
// Mejlanalysen använder ett strikt svarformat, men en konversation om
// reglerna behöver fri text - därför returnerar den här metoden vad modellen
// faktiskt skrev.
func (p *OpenAIProvider) Chat(ctx context.Context, messages []ChatMessage) (string, error) {
	if len(messages) == 0 {
		return "", fmt.Errorf("tomt meddelande till AI:t")
	}

	if p.ReasoningEffort != "" {
		return p.chatResponses(ctx, messages)
	}
	return p.chatCompletions(ctx, messages)
}

// chatCompletions uses the OpenAI-compatible chat completions API.
func (p *OpenAIProvider) chatCompletions(ctx context.Context, messages []ChatMessage) (string, error) {
	payload := make([]map[string]interface{}, 0, len(messages))
	for _, m := range messages {
		payload = append(payload, map[string]interface{}{
			"role":    m.Role,
			"content": m.Content,
		})
	}

	var chatResp chatResponse
	if err := p.doJSONRequest(ctx, p.Endpoint+"/chat/completions", chatRequest{
		Model:    p.Model,
		Messages: payload,
		Stream:   false,
	}, nil, &chatResp); err != nil {
		return "", err
	}

	if chatResp.Error != nil {
		return "", fmt.Errorf("AI API error: %s", chatResp.Error.Message)
	}
	if len(chatResp.Choices) == 0 {
		return "", fmt.Errorf("no choices in response")
	}

	text := strings.TrimSpace(chatResp.Choices[0].Message.Content)
	if text == "" {
		return "", fmt.Errorf("AI:t svarade med tom text")
	}
	return text, nil
}

// chatResponses uses the responses API - den används när modellen är
// konfigurerad med reasoning_effort.
func (p *OpenAIProvider) chatResponses(ctx context.Context, messages []ChatMessage) (string, error) {
	items := make([]map[string]interface{}, 0, len(messages))
	for _, m := range messages {
		items = append(items, map[string]interface{}{
			"role":    m.Role,
			"content": m.Content,
		})
	}

	reqBody := responsesRequest{
		Model: p.Model,
		Input: items,
		Reasoning: &struct {
			Effort string `json:"effort,omitempty"`
		}{Effort: p.ReasoningEffort},
	}

	var apiResp responsesResponse
	if err := p.doJSONRequest(ctx, p.Endpoint+"/responses", reqBody, map[string]string{
		"OpenAI-Beta": "responses=2025-02-01",
	}, &apiResp); err != nil {
		return "", err
	}

	if apiResp.Error != nil {
		return "", fmt.Errorf("AI API error: %s", apiResp.Error.Message)
	}

	var content string
	for _, output := range apiResp.Output {
		if output.Type != "message" {
			continue
		}
		for _, item := range output.Content {
			if item.Type == "output_text" {
				content = item.Text
				break
			}
		}
	}

	text := strings.TrimSpace(content)
	if text == "" {
		return "", fmt.Errorf("AI:t svarade med tom text")
	}
	return text, nil
}
