package mcp

import (
	"strings"
	"testing"

	"mailagent/config"
)

func TestDescribeMatchReportsRuleAndCondition(t *testing.T) {
	item := analysisItem{
		Rule:      "Ämne innehåller viktigt",
		Condition: "Ämne eller titel innehåller ordet \"viktigt\"",
	}

	got := describeMatch(item)
	want := "Mailet matchar regeln \"Ämne innehåller viktigt\". Villkor: Ämne eller titel innehåller ordet \"viktigt\""
	if got != want {
		t.Errorf("Expected %q, got %q", want, got)
	}
}

func TestDescribeMatchWithoutRule(t *testing.T) {
	item := analysisItem{}

	got := describeMatch(item)
	want := "Ingen regel matchade det här mailet - ingen åtgärd rekommenderas."
	if got != want {
		t.Errorf("Expected %q, got %q", want, got)
	}
}

func TestDescribeMatchWithActionsButNoRule(t *testing.T) {
	item := analysisItem{Actions: []suggestedAction{{Type: "archive"}}}

	got := describeMatch(item)
	want := "Ingen regel matchade tydligt, men AI:t föreslår en åtgärd baserat på mailets innehåll."
	if got != want {
		t.Errorf("Expected %q, got %q", want, got)
	}
}

func TestDescribeAction(t *testing.T) {
	args := map[string]interface{}{
		"reply":  "Tack för ditt mejl!",
		"to":     "simon@example.com",
		"folder": "INBOX.Archive",
	}

	tests := []struct {
		action string
		want   string
	}{
		{"reply", "Svara: Tack för ditt mejl!"},
		{"forward", "Vidarebefordra till simon@example.com"},
		{"move", "Flytta till INBOX.Archive"},
		{"archive", "Arkivera mailet"},
		{"read", "Markera mailet som läst"},
	}

	for _, tt := range tests {
		if got := describeAction(tt.action, args); got != tt.want {
			t.Errorf("action %q: expected %q, got %q", tt.action, tt.want, got)
		}
	}
}

func TestExecArgsKeepsOnlyUsableArguments(t *testing.T) {
	args := map[string]interface{}{
		"reply":   "Hej",
		"to":      "a@b.se",
		"actions": []string{"reply"},
		"number":  42,
	}

	got := execArgs(args)
	if len(got) != 2 {
		t.Fatalf("Expected 2 arguments, got %d (%#v)", len(got), got)
	}
	if got["reply"] != "Hej" || got["to"] != "a@b.se" {
		t.Errorf("Unexpected arguments: %#v", got)
	}
}

func TestAccountFromPath(t *testing.T) {
	got := accountFromPath("/api/v1/accounts/Michael%20Brundins/analyze")
	if got != "Michael%20Brundins" {
		t.Errorf("Expected account name, got %q", got)
	}
}

func TestContainsUID(t *testing.T) {
	queue := []uint32{10, 20, 30}

	if !containsUID(queue, 20) {
		t.Error("Expected 20 to be part of the queue")
	}
	if containsUID(queue, 40) {
		t.Error("Expected 40 not to be part of the queue")
	}
	if containsUID(nil, 10) {
		t.Error("Expected an empty queue to contain nothing")
	}
}

func newMemoryStateServer() *Server {
	return NewServer(&config.Config{}, nil, nil, "", "")
}

func TestStoreAnalysisKeepsEarlierAnalyses(t *testing.T) {
	s := newMemoryStateServer()

	if err := s.storeAnalysis("Konto", "INBOX", analysisItem{UID: 1, Rule: "A"}); err != nil {
		t.Fatalf("storeAnalysis: %v", err)
	}
	if err := s.storeAnalysis("Konto", "INBOX", analysisItem{UID: 2, Rule: "B"}); err != nil {
		t.Fatalf("storeAnalysis: %v", err)
	}

	first, ok := s.analysisFor("Konto", "INBOX", 1)
	if !ok || first.Rule != "A" {
		t.Errorf("Expected the first analysis to be kept, got %#v (found=%v)", first, ok)
	}
	second, ok := s.analysisFor("Konto", "INBOX", 2)
	if !ok || second.Rule != "B" {
		t.Errorf("Expected the second analysis to be stored, got %#v (found=%v)", second, ok)
	}
}

func TestClearAnalysesForgetsEverything(t *testing.T) {
	s := newMemoryStateServer()

	if err := s.storeAnalysis("Konto", "INBOX", analysisItem{UID: 1}); err != nil {
		t.Fatalf("storeAnalysis: %v", err)
	}
	if err := s.clearReview("Konto", "INBOX"); err != nil {
		t.Fatalf("clearReview: %v", err)
	}

	if _, ok := s.analysisFor("Konto", "INBOX", 1); ok {
		t.Error("Expected the analyses to be cleared")
	}
}

func TestQueueFor(t *testing.T) {
	s := newMemoryStateServer()

	if err := s.storeQueue("Konto", "INBOX", []uint32{3, 5, 7}); err != nil {
		t.Fatalf("storeQueue: %v", err)
	}

	got := s.queueFor("Konto", "INBOX")
	if len(got) != 3 || got[0] != 3 || got[2] != 7 {
		t.Errorf("Unexpected queue: %#v", got)
	}
	if len(s.queueFor("Konto", "Annan")) != 0 {
		t.Error("Expected an empty queue for another folder")
	}
}

func TestFormatLinkContents(t *testing.T) {
	blocks := formatLinkContents([]linkContent{
		{URL: "https://esource.clira.io/upphandling/abc", Site: "clira", Text: "Hej!"},
	})

	if len(blocks) != 1 {
		t.Fatalf("fick %d block, ville ha 1", len(blocks))
	}

	if !strings.Contains(blocks[0], "https://esource.clira.io/upphandling/abc") {
		t.Errorf("blocket ska innehålla länken: %s", blocks[0])
	}

	if !strings.Contains(blocks[0], "Hej!") {
		t.Errorf("blocket ska innehålla texten: %s", blocks[0])
	}
}
