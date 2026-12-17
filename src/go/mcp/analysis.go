package mcp

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"

	"mailagent/links"
	"mailagent/rules"
)

// suggestedAction is one action the AI proposes for an email.
type suggestedAction struct {
	Type        string `json:"type"`
	Description string `json:"description"`
}

// analysisItem is the AI's proposal for one email. Nothing is executed until
// the user approves it in the UI.
type analysisItem struct {
	UID         uint32            `json:"uid"`
	Subject     string            `json:"subject"`
	From        string            `json:"from"`
	Folder      string            `json:"folder"`
	Matched     bool              `json:"matched"`
	Rule        string            `json:"rule"`
	Condition   string            `json:"condition"`
	Description string            `json:"description"`
	Motivation  string            `json:"motivation"`
	Confidence  string            `json:"confidence"`
	Actions     []suggestedAction `json:"actions"`
	Error       string            `json:"error,omitempty"`
	Links       []linkContent     `json:"links,omitempty"`

	// execArgs holds the arguments needed to run the actions (reply text,
	// forward recipient, destination folder). Kept server side so the client
	// cannot change what an approved action does.
	execArgs map[string]interface{} `json:"-"`
}

// linkContent är innehållet agenten hämtade bakom en länk i mejlet.
type linkContent struct {
	URL  string `json:"url"`
	Site string `json:"site"`
	Text string `json:"text"`
}

// maxLinkContent begränsar hur mycket text som tas med från en länk -
// annars kan en lång sida äta upp hela kontextfönstret.
const maxLinkContent = 8000

// fetchLinkContents hämtar innehållet bakom länkarna i ett mejl.
//
// Bara länkar till de webbplatser som är konfigurerade hämtas, och bara så
// många som konfigurationen tillåter. Ett fel i hämtningen får inte stoppa
// analysen - mejlet analyseras ändå, bara utan länkinnehållet.
func (s *Server) fetchLinkContents(ctx context.Context, email *rules.EmailContext) []linkContent {
	if s.linkFetcher == nil || !s.linkFetcher.Enabled() {
		return nil
	}

	found := links.ExtractLinks(email.Body)
	found = links.FilterLinks(found, s.linkFetcher.Hosts())
	if len(found) == 0 {
		return nil
	}

	limit := s.linkFetcher.MaxLinks()
	if limit > 0 && len(found) > limit {
		found = found[:limit]
	}

	contents := make([]linkContent, 0, len(found))
	for _, link := range found {
		content, err := s.linkFetcher.Fetch(ctx, link)
		if err != nil {
			fmt.Printf("[mcp] kunde inte hämta länken %s: %v\n", link, err)
			continue
		}

		text := content.Text
		if len(text) > maxLinkContent {
			text = text[:maxLinkContent] + "\n\n[innehållet är avkortat]"
		}

		contents = append(contents, linkContent{
			URL:  content.URL,
			Site: content.Site,
			Text: text,
		})
	}

	return contents
}

// formatLinkContents gör om hämtat innehåll till textblock för prompten.
func formatLinkContents(contents []linkContent) []string {
	blocks := make([]string, 0, len(contents))
	for _, content := range contents {
		blocks = append(blocks, fmt.Sprintf("Länk: %s\n%s", content.URL, content.Text))
	}
	return blocks
}

// httpAnalyzeEmails lets the AI analyse the emails in a folder without
// executing anything. The result is stored so a later approval can be
// executed with exactly the proposed arguments.
//
// Only one email is analysed per call - the user decides on it before the
// next one is processed. The queue of emails to work through is returned
// along with the result so the client knows what comes next.
//
// A request with a "uid" analyses that specific email instead of the first
// one in the queue.
func (s *Server) httpAnalyzeEmails(w http.ResponseWriter, r *http.Request, path string) {
	account := accountFromPath(path)

	var req struct {
		Folder string `json:"folder"`
		Limit  int    `json:"limit"`
		UID    uint32 `json:"uid"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil && err != io.EOF {
		writeError(w, 400, err.Error())
		return
	}

	session, err := s.ensureConnectionFor(account)
	if err != nil {
		writeAccountError(w, err)
		return
	}

	ruleSet := s.currentRuleSet()
	if s.aiProvider == nil || ruleSet == nil {
		writeError(w, 500, "AI provider or rules not configured")
		return
	}

	folder := req.Folder
	if folder == "" {
		folder = s.defaultFolder(session.account)
	}
	limit := req.Limit
	if limit <= 0 {
		limit = 10
	}
	if limit > 50 {
		limit = 50
	}

	// Ett specifikt mejl analyserat - kön hämtas inte om, den finns kvar.
	if req.UID > 0 {
		// Endast mejl i kön får analyseras - annars kan godkännande köra
		// åtgärder på ett mejl som aldrig granskats.
		if queue := s.queueFor(account, folder); len(queue) > 0 && !containsUID(queue, req.UID) {
			writeError(w, 400, "det mejlet finns inte i kön")
			return
		}

		item := s.analyzeEmail(r, session, folder, &rules.EmailContext{
			UID:    req.UID,
			Folder: folder,
		})
		if err := s.storeAnalysis(account, folder, item); err != nil {
			writeError(w, 500, err.Error())
			return
		}

		writeJSON(w, 200, map[string]interface{}{
			"folder":  folder,
			"results": []analysisItem{item},
			"queue":   s.queueFor(account, folder),
		})
		return
	}

	listing, err := s.listEmailsWithExpansion(session, folder, uint32(limit))
	if err != nil {
		writeAccountError(w, err)
		return
	}

	// En ny körning börjar om - gamla analyser, beslut, progress och
	// feedback-konversationer ska inte kunna gälla längre.
	if err := s.clearReview(account, folder); err != nil {
		writeError(w, 500, err.Error())
		return
	}

	// Endast mejl som finns i brevlådan kan analyseras - expanderade .eml
	// har ingen UID att läsa eller agera på.
	emails := mailboxEmails(listing.Emails)

	// Kön är ordningen på vilka mejl som ska granskas.
	queue := make([]uint32, 0, len(emails))
	for _, e := range emails {
		queue = append(queue, e.UID)
	}
	if err := s.storeQueue(account, folder, queue); err != nil {
		writeError(w, 500, err.Error())
		return
	}

	// Bara det första mejlet analyseras nu - nästa analyseras när
	// användaren har bestämt sig för det här.
	items := make([]analysisItem, 0, 1)
	if len(emails) > 0 {
		item := s.analyzeEmail(r, session, folder, emails[0])
		items = append(items, item)
		if err := s.storeAnalysis(account, folder, item); err != nil {
			writeError(w, 500, err.Error())
			return
		}
	}

	writeJSON(w, 200, map[string]interface{}{
		"folder":  folder,
		"results": items,
		"queue":   queue,
	})
}

// containsUID reports whether a UID is part of a queue.
func containsUID(queue []uint32, uid uint32) bool {
	for _, q := range queue {
		if q == uid {
			return true
		}
	}
	return false
}

// analyzeEmail runs the AI on one email and builds the proposal shown in the UI.
func (s *Server) analyzeEmail(r *http.Request, session *accountSession, folder string, e *rules.EmailContext) analysisItem {
	item := analysisItem{
		UID:     e.UID,
		Subject: e.Subject,
		From:    e.From,
		Folder:  folder,
		Actions: []suggestedAction{},
	}

	ruleSet := s.currentRuleSet()
	if ruleSet == nil {
		item.Error = "Reglerna är inte konfigurerade."
		item.Description = "Reglerna kunde inte läsas, så mailet kunde inte analyseras."
		return item
	}

	full, err := session.imapClient.ReadEmail(folder, e.UID)
	if err != nil {
		item.Error = fmt.Sprintf("kunde inte läsa mailet: %v", err)
		item.Description = "Mailet kunde inte läsas och kunde därför inte analyseras."
		return item
	}
	item.Subject = full.Subject
	item.From = full.From

	// Länkarna i mejlet hämtas innan AI:t analyserar - annars ser AI:t
	// bara "se länken" och vet inte vad som står där.
	if contents := s.fetchLinkContents(r.Context(), full); len(contents) > 0 {
		item.Links = contents
		full.LinkContents = formatLinkContents(contents)
	}

	aiResp, err := s.aiProvider.Process(r.Context(), ruleSet.BuildPromptForAI(full))
	if err != nil {
		item.Error = fmt.Sprintf("AI-fel: %v", err)
		item.Description = "Analysen misslyckades - AI:t svarade inte."
		return item
	}

	item.Motivation = aiResp.Motivation
	item.Confidence = fmt.Sprintf("%.0f%%", aiResp.Confidence*100)
	item.execArgs = execArgs(aiResp.ActionArgs)

	// Which rule did the AI match?
	ruleName := strings.TrimSpace(aiResp.Rule)
	if strings.EqualFold(ruleName, "ingen") || strings.EqualFold(ruleName, "none") {
		ruleName = ""
	}
	if ruleName != "" {
		item.Rule = ruleName
		if rule := ruleSet.FindRule(ruleName); rule != nil {
			item.Rule = rule.Name
			item.Condition = rule.Condition.Raw
		}
	} else if rule := ruleSet.FindRuleInText(aiResp.Motivation); rule != nil {
		// The AI mentioned a rule in the motivation instead of the REGEL field.
		item.Rule = rule.Name
		item.Condition = rule.Condition.Raw
	}

	// Which actions does the AI propose?
	for _, action := range session.executor.ProposedActions(&rules.Response{
		Action:     aiResp.Action,
		Motivation: aiResp.Motivation,
		ActionArgs: aiResp.ActionArgs,
	}) {
		if action == "" || action == "uncertain" || action == "skip" {
			continue
		}
		item.Actions = append(item.Actions, suggestedAction{
			Type:        action,
			Description: describeAction(action, aiResp.ActionArgs),
		})
	}

	item.Matched = item.Rule != "" || len(item.Actions) > 0
	item.Description = describeMatch(item)

	return item
}

// describeMatch builds the human readable text that explains if the email
// matched a rule and why.
func describeMatch(item analysisItem) string {
	if item.Rule != "" {
		if item.Condition != "" {
			return fmt.Sprintf("Mailet matchar regeln %q. Villkor: %s", item.Rule, item.Condition)
		}
		return fmt.Sprintf("Mailet matchar regeln %q.", item.Rule)
	}
	if len(item.Actions) == 0 {
		return "Ingen regel matchade det här mailet - ingen åtgärd rekommenderas."
	}
	return "Ingen regel matchade tydligt, men AI:t föreslår en åtgärd baserat på mailets innehåll."
}

// describeAction describes a single proposed action for the UI.
func describeAction(action string, args map[string]interface{}) string {
	switch action {
	case "reply":
		if text := stringArg(args, "reply"); text != "" {
			return fmt.Sprintf("Svara: %s", text)
		}
		return "Svara på mailet"
	case "forward":
		if to := stringArg(args, "to"); to != "" {
			return fmt.Sprintf("Vidarebefordra till %s", to)
		}
		return "Vidarebefordra mailet (mottagare saknas)"
	case "move":
		if folder := stringArg(args, "folder"); folder != "" {
			return fmt.Sprintf("Flytta till %s", folder)
		}
		return "Flytta mailet till en annan mapp"
	case "archive":
		return "Arkivera mailet"
	case "read":
		return "Markera mailet som läst"
	default:
		return action
	}
}

// execArgs picks the arguments needed to execute the proposed actions.
func execArgs(args map[string]interface{}) map[string]interface{} {
	out := make(map[string]interface{})
	for _, key := range []string{"reply", "to", "folder"} {
		if val := stringArg(args, key); val != "" {
			out[key] = val
		}
	}
	return out
}

func stringArg(args map[string]interface{}, key string) string {
	if args == nil {
		return ""
	}
	if val, ok := args[key].(string); ok {
		return strings.TrimSpace(val)
	}
	return ""
}

// httpDecideEmail applies the user's decision for an analysed email.
// decision is either "approve" (run the proposed actions) or "deny".
func (s *Server) httpDecideEmail(w http.ResponseWriter, r *http.Request, path string) {
	account := accountFromPath(path)

	var req struct {
		Folder   string `json:"folder"`
		UID      uint32 `json:"uid"`
		Decision string `json:"decision"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, 400, err.Error())
		return
	}

	folder := req.Folder
	if folder == "" {
		// The account config is enough to know the default folder, so a
		// denial does not need a working connection.
		accountCfg, err := s.accountByName(account)
		if err != nil {
			writeError(w, 400, err.Error())
			return
		}
		folder = s.defaultFolder(accountCfg)
	}

	switch strings.ToLower(req.Decision) {
	case "deny", "neka":
		if err := s.storeDecision(account, folder, req.UID, decisionRecord{State: "denied"}); err != nil {
			writeError(w, 500, fmt.Sprintf("kunde inte spara beslutet: %v", err))
			return
		}
		writeJSON(w, 200, map[string]interface{}{
			"success": true,
			"message": "Åtgärden avböjdes - inget gjordes med mailet.",
		})
		return
	case "approve", "ok":
	default:
		writeError(w, 400, "decision must be 'approve' or 'deny'")
		return
	}

	session, err := s.ensureConnectionFor(account)
	if err != nil {
		writeAccountError(w, err)
		return
	}

	item, ok := s.analysisFor(account, folder, req.UID)
	if !ok {
		writeError(w, 404, "analysen finns inte längre - kör 'Processa mejl' igen")
		return
	}
	if len(item.Actions) == 0 {
		// AI:t föreslog ingen åtgärd - då är "godkänt" samma sak som att
		// ingenting behöver göras. Beslutet sparas så att kön kan gå vidare.
		if err := s.storeDecision(account, folder, req.UID, decisionRecord{State: "approved"}); err != nil {
			writeError(w, 500, fmt.Sprintf("kunde inte spara beslutet: %v", err))
			return
		}
		writeJSON(w, 200, map[string]interface{}{
			"success": true,
			"message": "Inga åtgärder behövdes - mejlet lämnades som det var.",
		})
		return
	}

	full, err := session.imapClient.ReadEmail(folder, req.UID)
	if err != nil {
		writeAccountError(w, err)
		return
	}

	actions := make([]string, 0, len(item.Actions))
	for _, a := range item.Actions {
		actions = append(actions, a.Type)
	}

	resp := &rules.Response{
		Action:     actions[0],
		Motivation: item.Motivation,
		ActionArgs: item.execArgs,
	}

	if err := session.executor.ExecuteActions(full, resp, actions); err != nil {
		message := fmt.Sprintf("Kunde inte utföra åtgärden: %v", err)
		if storeErr := s.storeDecision(account, folder, req.UID, decisionRecord{State: "error", Message: message}); storeErr != nil {
			message = fmt.Sprintf("%s (kunde inte spara tillståndet: %v)", message, storeErr)
		}
		writeJSON(w, 200, map[string]interface{}{
			"success": false,
			"message": message,
		})
		return
	}

	message := fmt.Sprintf("Åtgärden utfördes: %s", strings.Join(actions, ", "))
	if err := s.storeDecision(account, folder, req.UID, decisionRecord{State: "approved", Message: message}); err != nil {
		// Åtgärden är redan utförd - rapportera inte failure, annars kan
		// användaren råka köra den igen. Säg i stället att tillståndet inte
		// kunde sparas.
		message = fmt.Sprintf("%s (kunde inte spara tillståndet: %v)", message, err)
	}
	writeJSON(w, 200, map[string]interface{}{
		"success": true,
		"message": message,
	})
}

// accountFromPath extracts the account name from /api/v1/accounts/{name}/...
func accountFromPath(path string) string {
	parts := strings.Split(path, "/")
	for i, p := range parts {
		if p == "accounts" && i+1 < len(parts) {
			return parts[i+1]
		}
	}
	return ""
}
