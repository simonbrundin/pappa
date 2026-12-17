package mcp

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"mailagent/ai"
	"mailagent/config"
	"mailagent/oauth"
)

// newStateTestServer creates a server backed by a state file in a temporary
// directory, so the persisted state can be reloaded from a second server.
func newStateTestServer(t *testing.T) (*Server, string) {
	t.Helper()

	cfg := &config.Config{
		Mail: []config.MailAccount{
			{Name: "Konto", Folder: "INBOX"},
		},
	}
	server := NewServer(cfg, nil, nil, "", "")

	path := filepath.Join(t.TempDir(), "state.json")
	if err := server.OpenState(path); err != nil {
		t.Fatalf("OpenState: %v", err)
	}
	return server, path
}

// reloadTestServer opens the same state file in a fresh server, mimicking a
// pod restart or deploy.
func reloadTestServer(t *testing.T, path string) *Server {
	t.Helper()

	cfg := &config.Config{
		Mail: []config.MailAccount{
			{Name: "Konto", Folder: "INBOX"},
		},
	}
	server := NewServer(cfg, nil, nil, "", "")
	if err := server.OpenState(path); err != nil {
		t.Fatalf("OpenState (reload): %v", err)
	}
	return server
}

func TestStateSurvivesRestart(t *testing.T) {
	server, path := newStateTestServer(t)

	if err := server.storeQueue("Konto", "INBOX", []uint32{7, 8, 9}); err != nil {
		t.Fatalf("storeQueue: %v", err)
	}
	if err := server.storeAnalysis("Konto", "INBOX", analysisItem{
		UID:        7,
		Subject:    "Viktigt",
		Rule:       "Viktigt",
		Motivation: "Regeln säger svara",
		Actions:    []suggestedAction{{Type: "reply", Description: "Svara: Hej"}},
		execArgs:   map[string]interface{}{"reply": "Hej"},
	}); err != nil {
		t.Fatalf("storeAnalysis: %v", err)
	}
	if err := server.storeDecision("Konto", "INBOX", 8, decisionRecord{State: "denied"}); err != nil {
		t.Fatalf("storeDecision: %v", err)
	}
	if err := server.storeProgress("Konto", "INBOX", 1, []uint32{9}); err != nil {
		t.Fatalf("storeProgress: %v", err)
	}
	if err := server.state.appendFeedback(feedbackKey("Konto", "INBOX", 7),
		ai.ChatMessage{Role: "user", Content: "svara inte"},
		ai.ChatMessage{Role: "assistant", Content: "jag ändrar regeln"},
	); err != nil {
		t.Fatalf("appendFeedback: %v", err)
	}

	reloaded := reloadTestServer(t, path)

	queue := reloaded.queueFor("Konto", "INBOX")
	if len(queue) != 3 || queue[0] != 7 || queue[2] != 9 {
		t.Fatalf("kön försvann vid omstart: %#v", queue)
	}

	item, ok := reloaded.analysisFor("Konto", "INBOX", 7)
	if !ok {
		t.Fatal("analysen försvann vid omstart")
	}
	if item.Rule != "Viktigt" || item.Motivation != "Regeln säger svara" {
		t.Errorf("analysen kom tillbaka fel: %#v", item)
	}
	if item.execArgs["reply"] != "Hej" {
		t.Errorf("åtgärdsargumenten försvann: %#v", item.execArgs)
	}

	decision, ok := reloaded.state.decisionFor(analysisKey("Konto", "INBOX"), 8)
	if !ok || decision.State != "denied" {
		t.Errorf("beslutet försvann: %#v (ok=%v)", decision, ok)
	}

	index, skipped := reloaded.state.progressFor(analysisKey("Konto", "INBOX"))
	if index != 1 || len(skipped) != 1 || skipped[0] != 9 {
		t.Errorf("progressen försvann: index=%d skipped=%#v", index, skipped)
	}

	history := reloaded.state.feedbackHistory(feedbackKey("Konto", "INBOX", 7))
	if len(history) != 2 || history[0].Content != "svara inte" || history[1].Role != "assistant" {
		t.Errorf("feedback-konversationen försvann: %#v", history)
	}

	state := reloaded.state.reviewState(analysisKey("Konto", "INBOX"), "INBOX")
	if len(state.Queue) != 3 || len(state.Analyses) != 1 || len(state.Decisions) != 1 {
		t.Errorf("reviewState är ofullständig: %#v", state)
	}
	if state.ActiveIndex != 1 || len(state.Skipped) != 1 || state.Skipped[0] != 9 {
		t.Errorf("reviewState saknar progress: %#v", state)
	}
}

func TestOpenStateStartsEmptyWhenFileIsMissing(t *testing.T) {
	path := filepath.Join(t.TempDir(), "missing", "state.json")
	server := NewServer(&config.Config{}, nil, nil, "", "")

	if err := server.OpenState(path); err != nil {
		t.Fatalf("en saknad tillståndsfil ska inte vara ett fel: %v", err)
	}
	if len(server.queueFor("Konto", "INBOX")) != 0 {
		t.Error("nya state-filen ska vara tom")
	}
}

func TestOpenStateRejectsCorruptFile(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "state.json")
	if err := os.WriteFile(path, []byte("{inte json"), 0o600); err != nil {
		t.Fatalf("WriteFile: %v", err)
	}

	server := NewServer(&config.Config{}, nil, nil, "", "")
	err := server.OpenState(path)
	if err == nil {
		t.Fatal("en trasig tillståndsfil ska ge ett fel, inte tyst nollställas")
	}
	if !strings.Contains(err.Error(), "state") && !strings.Contains(err.Error(), "tillstånd") {
		t.Errorf("felet bör nämna tillståndsfilen: %v", err)
	}
}

func TestStateFileIsWrittenWithPrivatePermissions(t *testing.T) {
	server, path := newStateTestServer(t)

	if err := server.storeQueue("Konto", "INBOX", []uint32{1}); err != nil {
		t.Fatalf("storeQueue: %v", err)
	}

	info, err := os.Stat(path)
	if err != nil {
		t.Fatalf("Stat: %v", err)
	}
	if info.Mode().Perm() != 0o600 {
		t.Errorf("tillståndsfilen har rättigheter %o, vill ha 600 (den innehåller mejlinnehåll och inloggningskoder)", info.Mode().Perm())
	}
}

func TestStateFileCanBeReadAsJSON(t *testing.T) {
	server, path := newStateTestServer(t)

	if err := server.storeQueue("Konto", "INBOX", []uint32{1, 2}); err != nil {
		t.Fatalf("storeQueue: %v", err)
	}

	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("ReadFile: %v", err)
	}
	var decoded struct {
		Version int                 `json:"version"`
		Queues  map[string][]uint32 `json:"queues"`
	}
	if err := json.Unmarshal(data, &decoded); err != nil {
		t.Fatalf("tillståndsfilen är inte giltig JSON: %v\n%s", err, data)
	}
	if decoded.Version != stateVersion {
		t.Errorf("version = %d, vill ha %d", decoded.Version, stateVersion)
	}
	if len(decoded.Queues["Konto|INBOX"]) != 2 {
		t.Errorf("kön saknas i JSON-filen: %#v", decoded.Queues)
	}
}

func TestPendingLoginSurvivesRestart(t *testing.T) {
	server, path := newStateTestServer(t)

	started := time.Now().Add(-time.Minute)
	// Håll koden giltig även efter att testet har körts klart.
	flow := &oauth.DeviceFlow{
		DeviceCode:      "device-code",
		UserCode:        "ABCD-EFGH",
		VerificationURI: "https://microsoft.com/devicelogin",
		Message:         "Enter code",
		Interval:        5,
		ExpiresIn:       900,
	}
	if err := server.state.setLogin("Soulmate", &pendingLogin{flow: flow, startedAt: started, lastPoll: started}); err != nil {
		t.Fatalf("setLogin: %v", err)
	}

	reloaded := reloadTestServer(t, path)
	login, ok := reloaded.state.loginFor("Soulmate")
	if !ok {
		t.Fatal("den pågående inloggningen försvann vid omstart")
	}
	if login.flow == nil || login.flow.UserCode != "ABCD-EFGH" || login.flow.DeviceCode != "device-code" {
		t.Errorf("inloggningen kom tillbaka fel: %#v", login.flow)
	}
	if !login.startedAt.Equal(started.Truncate(time.Second)) && !login.startedAt.Equal(started) {
		t.Errorf("startedAt = %v, vill ha %v", login.startedAt, started)
	}

	if err := reloaded.state.deleteLogin("Soulmate"); err != nil {
		t.Fatalf("deleteLogin: %v", err)
	}
	after := reloadTestServer(t, path)
	if _, ok := after.state.loginFor("Soulmate"); ok {
		t.Error("den avslutade inloggningen ska inte finnas kvar")
	}
}

func TestExpiredPendingLoginIsDroppedOnLoad(t *testing.T) {
	server, path := newStateTestServer(t)

	flow := &oauth.DeviceFlow{DeviceCode: "old", UserCode: "OLD", Interval: 5, ExpiresIn: 60}
	if err := server.state.setLogin("Soulmate", &pendingLogin{
		flow:      flow,
		startedAt: time.Now().Add(-2 * time.Minute),
	}); err != nil {
		t.Fatalf("setLogin: %v", err)
	}

	reloaded := reloadTestServer(t, path)
	if _, ok := reloaded.state.loginFor("Soulmate"); ok {
		t.Error("en utgången inloggning ska inte laddas efter omstart")
	}
}

func TestGetStateEndpointReturnsPersistedReview(t *testing.T) {
	server, _ := newStateTestServer(t)

	if err := server.storeQueue("Konto", "INBOX", []uint32{7, 8}); err != nil {
		t.Fatalf("storeQueue: %v", err)
	}
	if err := server.storeAnalysis("Konto", "INBOX", analysisItem{
		UID:     7,
		Subject: "Viktigt",
		Rule:    "Viktigt",
	}); err != nil {
		t.Fatalf("storeAnalysis: %v", err)
	}
	if err := server.storeDecision("Konto", "INBOX", 7, decisionRecord{State: "approved"}); err != nil {
		t.Fatalf("storeDecision: %v", err)
	}
	if err := server.storeProgress("Konto", "INBOX", 1, []uint32{8}); err != nil {
		t.Fatalf("storeProgress: %v", err)
	}

	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/api/v1/accounts/Konto/state?folder=INBOX", nil)
	server.HTTPHandler().ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("ville ha 200, fick %d: %s", rec.Code, rec.Body.String())
	}

	var body reviewState
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("kunde inte tolka svaret: %v\n%s", err, rec.Body.String())
	}
	if len(body.Queue) != 2 || body.Queue[0] != 7 {
		t.Errorf("kön saknas i svaret: %#v", body.Queue)
	}
	if len(body.Analyses) != 1 || body.Analyses[0].Subject != "Viktigt" {
		t.Errorf("analyserna saknas i svaret: %#v", body.Analyses)
	}
	if body.Decisions[7].State != "approved" {
		t.Errorf("beslutet saknas i svaret: %#v", body.Decisions)
	}
	if body.ActiveIndex != 1 || len(body.Skipped) != 1 || body.Skipped[0] != 8 {
		t.Errorf("progressen saknas i svaret: %#v", body)
	}
}

func TestProgressEndpointPersistsPositionAndSkipped(t *testing.T) {
	server, path := newStateTestServer(t)

	if err := server.storeQueue("Konto", "INBOX", []uint32{1, 2, 3}); err != nil {
		t.Fatalf("storeQueue: %v", err)
	}

	body := `{"folder":"INBOX","activeIndex":2,"skipped":[1,2]}`
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/api/v1/accounts/Konto/progress", strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	server.HTTPHandler().ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("ville ha 200, fick %d: %s", rec.Code, rec.Body.String())
	}

	reloaded := reloadTestServer(t, path)
	index, skipped := reloaded.state.progressFor(analysisKey("Konto", "INBOX"))
	if index != 2 {
		t.Errorf("activeIndex = %d, vill ha 2", index)
	}
	if len(skipped) != 2 || skipped[0] != 1 || skipped[1] != 2 {
		t.Errorf("skipped = %#v, vill ha [1 2]", skipped)
	}
}

func TestDecisionDenyIsPersisted(t *testing.T) {
	server, path := newStateTestServer(t)

	body := `{"folder":"INBOX","uid":8,"decision":"deny"}`
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/api/v1/accounts/Konto/decision", strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	server.HTTPHandler().ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("ville ha 200, fick %d: %s", rec.Code, rec.Body.String())
	}

	reloaded := reloadTestServer(t, path)
	decision, ok := reloaded.state.decisionFor(analysisKey("Konto", "INBOX"), 8)
	if !ok || decision.State != "denied" {
		t.Errorf("det nekade beslutet sparades inte: %#v (ok=%v)", decision, ok)
	}
}

func TestNewAnalyzeRunClearsPersistedReviewAndFeedback(t *testing.T) {
	server, path := newStateTestServer(t)

	if err := server.storeQueue("Konto", "INBOX", []uint32{7}); err != nil {
		t.Fatalf("storeQueue: %v", err)
	}
	if err := server.storeAnalysis("Konto", "INBOX", analysisItem{UID: 7}); err != nil {
		t.Fatalf("storeAnalysis: %v", err)
	}
	if err := server.state.appendFeedback(feedbackKey("Konto", "INBOX", 7), ai.ChatMessage{Role: "user", Content: "hej"}); err != nil {
		t.Fatalf("appendFeedback: %v", err)
	}
	if err := server.storeDecision("Konto", "INBOX", 7, decisionRecord{State: "denied"}); err != nil {
		t.Fatalf("storeDecision: %v", err)
	}
	if err := server.storeProgress("Konto", "INBOX", 1, []uint32{7}); err != nil {
		t.Fatalf("storeProgress: %v", err)
	}

	if err := server.clearReview("Konto", "INBOX"); err != nil {
		t.Fatalf("clearReview: %v", err)
	}

	reloaded := reloadTestServer(t, path)
	if len(reloaded.queueFor("Konto", "INBOX")) != 0 {
		t.Error("kön ska ha rensats")
	}
	if _, ok := reloaded.analysisFor("Konto", "INBOX", 7); ok {
		t.Error("analysen ska ha rensats")
	}
	if len(reloaded.state.feedbackHistory(feedbackKey("Konto", "INBOX", 7))) != 0 {
		t.Error("feedback-konversationen ska ha rensats")
	}
	if _, ok := reloaded.state.decisionFor(analysisKey("Konto", "INBOX"), 7); ok {
		t.Error("beslutet ska ha rensats")
	}
	if index, skipped := reloaded.state.progressFor(analysisKey("Konto", "INBOX")); index != 0 || len(skipped) != 0 {
		t.Errorf("progressen ska ha rensats: %d %#v", index, skipped)
	}
}

func TestClearReviewOnlyTouchesOneFolder(t *testing.T) {
	server, _ := newStateTestServer(t)

	if err := server.storeQueue("Konto", "INBOX", []uint32{7}); err != nil {
		t.Fatalf("storeQueue inbox: %v", err)
	}
	if err := server.storeQueue("Konto", "Arkiv", []uint32{9}); err != nil {
		t.Fatalf("storeQueue arkiv: %v", err)
	}
	if err := server.state.appendFeedback(feedbackKey("Konto", "INBOX", 7), ai.ChatMessage{Role: "user", Content: "a"}); err != nil {
		t.Fatalf("appendFeedback inbox: %v", err)
	}
	if err := server.state.appendFeedback(feedbackKey("Konto", "Arkiv", 9), ai.ChatMessage{Role: "user", Content: "b"}); err != nil {
		t.Fatalf("appendFeedback arkiv: %v", err)
	}

	if err := server.clearReview("Konto", "INBOX"); err != nil {
		t.Fatalf("clearReview: %v", err)
	}

	if len(server.queueFor("Konto", "INBOX")) != 0 {
		t.Error("INBOX-kön ska ha rensats")
	}
	if len(server.queueFor("Konto", "Arkiv")) == 0 {
		t.Error("Arkiv-kön ska finnas kvar")
	}
	if len(server.state.feedbackHistory(feedbackKey("Konto", "Arkiv", 9))) == 0 {
		t.Error("Arkiv-konversationen ska finnas kvar")
	}
}
