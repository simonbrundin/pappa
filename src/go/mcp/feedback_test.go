package mcp

import (
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	"mailagent/ai"
	"mailagent/rules"
)

func TestParseFeedbackReplyExtractsRules(t *testing.T) {
	reply := "Jag skärper villkoret och lägger till en ny regel.\n\n" +
		"```markdown\n# AI-mejlhanterare - Regler\n\n### Regeln: Viktigt\nVillkor: Ämnet innehåller \"viktigt\"\n```\n"

	explanation, proposed := parseFeedbackReply(reply)

	if !strings.Contains(explanation, "skärper villkoret") {
		t.Errorf("förklaringen saknar AI:ts text: %q", explanation)
	}
	if strings.Contains(explanation, "Regeln: Viktigt") {
		t.Errorf("förklaringen ska inte innehålla regeltexten: %q", explanation)
	}
	if !strings.Contains(proposed, "Regeln: Viktigt") {
		t.Errorf("reglerna saknas i förslaget: %q", proposed)
	}
}

func TestParseFeedbackReplyWithoutRules(t *testing.T) {
	explanation, proposed := parseFeedbackReply("Reglerna är redan tillräckliga här.")

	if explanation != "Reglerna är redan tillräckliga här." {
		t.Errorf("fel förklaring: %q", explanation)
	}
	if proposed != "" {
		t.Errorf("inga regler ska ha föreslagits, fick: %q", proposed)
	}
}

func TestParseFeedbackReplyWithEmptyExplanation(t *testing.T) {
	_, proposed := parseFeedbackReply("```markdown\n### Regeln: X\nVillkor: Y\n```")

	if proposed == "" {
		t.Error("reglerna ska ha extraherats")
	}
}

func TestBuildFeedbackContextContainsEverything(t *testing.T) {
	item := analysisItem{
		Subject:    "Viktigt mejl",
		From:       "noreply@example.com",
		Rule:       "Viktigt",
		Condition:  "Ämnet innehåller viktigt",
		Motivation: "Regeln säger svara.",
		Confidence: "80%",
		Actions:    []suggestedAction{{Type: "reply", Description: "Svara: Hej"}},
	}

	email := &rules.EmailContext{
		Subject: "Viktigt mejl",
		From:    "noreply@example.com",
		Body:    "Brödtexten",
	}

	got := buildFeedbackContext("# Regler\n\n### Regeln: Viktigt", item, email, "Svara inte sådana här")

	for _, want := range []string{
		"### Regeln: Viktigt",
		"Matchad regel: Viktigt",
		"Svara: Hej",
		"Brödtexten",
		"Svara inte sådana här",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("kontexten saknar %q:\n%s", want, got)
		}
	}
}

func TestApplyFeedbackRulesSavesAndCountsRules(t *testing.T) {
	server, path := newRulesServer(t, sampleRules)

	count, err := server.applyFeedbackRules("# Regler\n\n### Regeln: Ny\nVillkor: Ämnet innehåller nytt\n")
	if err != nil {
		t.Fatalf("kunde inte spara reglerna: %v", err)
	}
	if count != 1 {
		t.Errorf("väntade 1 regel, fick %d", count)
	}

	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("kunde inte läsa regelfilen: %v", err)
	}
	if !strings.Contains(string(data), "Regeln: Ny") {
		t.Errorf("regelfilen innehåller inte den nya regeln: %s", data)
	}

	ruleSet := server.currentRuleSet()
	if ruleSet == nil || len(ruleSet.Rules) != 1 || ruleSet.Rules[0].Name != "Ny" {
		t.Errorf("den laddade regelmängden är inte uppdaterad: %#v", ruleSet)
	}
}

func TestApplyFeedbackRulesRejectsBrokenRules(t *testing.T) {
	server, path := newRulesServer(t, sampleRules)

	if _, err := server.applyFeedbackRules("bara text utan regler"); err == nil {
		t.Fatal("väntade ett fel för regler utan regler")
	}

	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("kunde inte läsa regelfilen: %v", err)
	}
	if !strings.Contains(string(data), "Regeln: Viktigt") {
		t.Errorf("regelfilen ska vara oförändrad: %s", data)
	}
}

func TestFeedbackRouteRejectsEmptyMessage(t *testing.T) {
	server, _ := newRulesServer(t, sampleRules)

	rec := httptest.NewRecorder()
	req := httptest.NewRequest("POST", "/api/v1/accounts/Michael/feedback", strings.NewReader(`{"uid":1,"message":"   "}`))
	req.Header.Set("Content-Type", "application/json")

	server.HTTPHandler().ServeHTTP(rec, req)

	if rec.Code != 400 {
		t.Fatalf("ville ha 400, fick %d: %s", rec.Code, rec.Body.String())
	}
	if !strings.Contains(rec.Body.String(), "skriv vad som inte fungerade") {
		t.Errorf("svaret ska förklara vad som saknas: %s", rec.Body.String())
	}
}

func TestFeedbackStoreKeepsConversation(t *testing.T) {
	store := newStateStore()
	key := feedbackKey("konto", "INBOX", 7)

	if len(store.feedbackHistory(key)) != 0 {
		t.Error("en ny konversation ska vara tom")
	}

	if err := store.appendFeedback(key, ai.ChatMessage{Role: "user", Content: "hej"}, ai.ChatMessage{Role: "assistant", Content: "tja"}); err != nil {
		t.Fatalf("appendFeedback: %v", err)
	}

	history := store.feedbackHistory(key)
	if len(history) != 2 {
		t.Fatalf("väntade 2 meddelanden, fick %d", len(history))
	}
	if history[0].Content != "hej" || history[1].Role != "assistant" {
		t.Errorf("konversationen ser fel ut: %#v", history)
	}

	if err := store.clearReview(analysisKey("konto", "INBOX")); err != nil {
		t.Fatalf("clearReview: %v", err)
	}
	if len(store.feedbackHistory(key)) != 0 {
		t.Error("konversationen ska ha rensats")
	}
}

func TestFeedbackStoreClearOnlyTouchesOneFolder(t *testing.T) {
	store := newStateStore()
	inbox := feedbackKey("konto", "INBOX", 7)
	other := feedbackKey("konto", "Arkiv", 7)

	if err := store.appendFeedback(inbox, ai.ChatMessage{Role: "user", Content: "hej"}); err != nil {
		t.Fatalf("appendFeedback: %v", err)
	}
	if err := store.appendFeedback(other, ai.ChatMessage{Role: "user", Content: "hej"}); err != nil {
		t.Fatalf("appendFeedback: %v", err)
	}

	if err := store.clearReview(analysisKey("konto", "INBOX")); err != nil {
		t.Fatalf("clearReview: %v", err)
	}

	if len(store.feedbackHistory(inbox)) != 0 {
		t.Error("INBOX-konversationen ska ha rensats")
	}
	if len(store.feedbackHistory(other)) != 1 {
		t.Error("Arkiv-konversationen ska finnas kvar")
	}
}

func TestApplyFeedbackRulesKeepsSystemPromptWhenMissing(t *testing.T) {
	server, _ := newRulesServer(t, "# AI-mejlhanterare - Regler\n\nDu är en intelligent mejlhanterare.\n\n## Regler\n\n### Regeln: Viktigt\nVillkor: Ämnet innehåller \"viktigt\"\n")

	if _, err := server.applyFeedbackRules("## Regler\n\n### Regeln: Ny\nVillkor: Ämnet innehåller nytt\n"); err != nil {
		t.Fatalf("kunde inte spara reglerna: %v", err)
	}

	ruleSet := server.currentRuleSet()
	if ruleSet == nil {
		t.Fatal("reglerna laddades inte")
	}
	if !strings.Contains(ruleSet.SystemPrompt, "intelligent mejlhanterare") {
		t.Errorf("systeminstruktionen försvann: %q", ruleSet.SystemPrompt)
	}
}
