package mcp

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"regexp"
	"strings"
	"sync"

	"mailagent/ai"
	"mailagent/rules"
)

// feedbackSystemPrompt instruerar AI:t att svara med både en förklaring och
// de uppdaterade reglerna.
const feedbackSystemPrompt = `Du är regelredigerare för en AI-mejlhanterare. Användaren granskar ett mejl, ser analysen och de rekommenderade åtgärderna, och berättar vad som inte fungerade. Din uppgift är att lyssna och föreslå uppdaterade regler.

Svara på svenska och gör så här:

1. Börja med en kort förklaring (2-4 meningar) av vad du ändrade och varför.
2. Lägg sedan med de FULLständiga uppdaterade reglerna i ett markdown-block:

` + "```markdown" + `
# AI-mejlhanterare - Regler
...
` + "```" + `

Reglerna i blocket ska vara kompletta - samma struktur som de nuvarande reglerna, inte bara en diff. Behåll de regler som fortfarande gäller och ändra eller lägg till utifrån användarens feedback. Ta inte bort någon regel om användaren inte ber om det.

Om du inte behöver ändra någon regel - skriv varför, och skicka INTE något markdown-block.`

// codeBlockPattern matchar det markdown-block som AI:t skickar med de
// uppdaterade reglerna.
var codeBlockPattern = regexp.MustCompile("(?s)```[ \t]*(?:markdown|md)?[ \t]*\r?\n(.*?)```")

// feedbackStore håller konversationerna per mejl - användaren kan skicka
// flera frågor om samma mejl, och då ska AI:t se hela dialogen.
type feedbackStore struct {
	mu            sync.Mutex
	conversations map[string][]ai.ChatMessage
}

func newFeedbackStore() *feedbackStore {
	return &feedbackStore{conversations: make(map[string][]ai.ChatMessage)}
}

// feedbackKey identifierar konversationen för ett mejl.
func feedbackKey(account, folder string, uid uint32) string {
	return fmt.Sprintf("%s|%s|%d", account, folder, uid)
}

// history returns the conversation so far.
func (f *feedbackStore) history(key string) []ai.ChatMessage {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]ai.ChatMessage(nil), f.conversations[key]...)
}

// append adds messages to the conversation.
func (f *feedbackStore) append(key string, messages ...ai.ChatMessage) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.conversations[key] = append(f.conversations[key], messages...)
}

// clear forgets the conversations for one account and folder.
//
// När en ny körning börjar ska de gamla konversationerna bort - de pratar
// om en analys som inte längre gäller.
func (f *feedbackStore) clear(account, folder string) {
	prefix := account + "|" + folder + "|"

	f.mu.Lock()
	defer f.mu.Unlock()
	for key := range f.conversations {
		if strings.HasPrefix(key, prefix) {
			delete(f.conversations, key)
		}
	}
}

// httpFeedbackEmail lets the user talk to the AI about the analysis of one
// email.
//
// The AI answers, and may propose new rules. When the rules change they are
// saved and the email is analysed again with the updated rules - so the user
// immediately sees the new recommendation.
func (s *Server) httpFeedbackEmail(w http.ResponseWriter, r *http.Request, path string) {
	account := accountFromPath(path)

	var req struct {
		Folder  string `json:"folder"`
		UID     uint32 `json:"uid"`
		Message string `json:"message"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil && err != io.EOF {
		writeError(w, 400, err.Error())
		return
	}

	message := strings.TrimSpace(req.Message)
	if message == "" {
		writeError(w, 400, "skriv vad som inte fungerade med analysen")
		return
	}

	if s.aiProvider == nil {
		writeError(w, 500, "AI provider is not configured")
		return
	}

	folder := req.Folder
	if folder == "" {
		accountCfg, err := s.accountByName(account)
		if err != nil {
			writeError(w, 400, err.Error())
			return
		}
		folder = s.defaultFolder(accountCfg)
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

	full, err := session.imapClient.ReadEmail(folder, req.UID)
	if err != nil {
		writeAccountError(w, err)
		return
	}

	rulesContent, err := s.currentRulesContent()
	if err != nil {
		writeError(w, 500, err.Error())
		return
	}

	key := feedbackKey(account, folder, req.UID)

	messages := []ai.ChatMessage{{Role: "system", Content: feedbackSystemPrompt}}
	messages = append(messages, s.feedbacks.history(key)...)
	messages = append(messages, ai.ChatMessage{
		Role:    "user",
		Content: buildFeedbackContext(rulesContent, item, full, message),
	})

	reply, err := s.aiProvider.Chat(r.Context(), messages)
	if err != nil {
		writeError(w, 500, fmt.Sprintf("AI-fel: %v", err))
		return
	}

	s.feedbacks.append(key,
		ai.ChatMessage{Role: "user", Content: message},
		ai.ChatMessage{Role: "assistant", Content: reply},
	)

	explanation, proposed := parseFeedbackReply(reply)

	response := map[string]interface{}{
		"reply":        explanation,
		"rulesUpdated": false,
		"analysis":     item,
	}

	if proposed != "" {
		count, err := s.applyFeedbackRules(proposed)
		if err != nil {
			// Reglerna kunde inte användas - de gamla ligger kvar och
			// användaren får veta varför.
			response["reply"] = explanation + "\n\n" + err.Error()
			response["error"] = err.Error()
		} else {
			// Analysera om mejlet med de nya reglerna.
			newItem := s.analyzeEmail(r, session, folder, &rules.EmailContext{
				UID:    req.UID,
				Folder: folder,
			})
			s.storeAnalysis(account, folder, newItem)

			response["rulesUpdated"] = true
			response["rulesCount"] = count
			response["analysis"] = newItem
		}
	}

	writeJSON(w, 200, response)
}

// applyFeedbackRules validates the rules the AI proposed and saves them.
//
// En regeluppsättning som inte kan tolkas tas inte över - då skulle en
// trasig AI-texter kunna förstöra de fungerande reglerna.
func (s *Server) applyFeedbackRules(content string) (int, error) {
	// AI:t kan skicka regler utan avslutande nollställe - normalisera så att
	// filen ser ut som de andra regelfilerna.
	content = strings.TrimSpace(content) + "\n"

	ruleSet, err := rules.ParseMarkdown(content)
	if err != nil {
		return 0, fmt.Errorf("AI:ts förslag till regler kunde inte tolkas, så inga regler ändrades: %v", err)
	}
	if len(ruleSet.Rules) == 0 {
		return 0, fmt.Errorf("AI:ts förslag till regler innehöll inga regler, så inga regler ändrades")
	}

	// Skickar AI:t regler utan inledningstexten behålls den gamla - annars
	// förlorar mejlanalysen sina instruktioner.
	if strings.TrimSpace(ruleSet.SystemPrompt) == "" {
		if current := s.currentRuleSet(); current != nil {
			ruleSet.SystemPrompt = current.SystemPrompt
		}
	}

	if err := s.saveRules(content, ruleSet); err != nil {
		return 0, err
	}
	return len(ruleSet.Rules), nil
}

// buildFeedbackContext describes the current state for the AI: the rules, the
// analysis the user is complaining about, the email itself and the question.
func buildFeedbackContext(rulesContent string, item analysisItem, email *rules.EmailContext, message string) string {
	var sb strings.Builder

	sb.WriteString("## NUVARANDE REGLER\n\n")
	sb.WriteString(strings.TrimSpace(rulesContent))
	sb.WriteString("\n\n")

	sb.WriteString("## ANALYSEN AV MEJLET\n\n")
	sb.WriteString(fmt.Sprintf("Ämne: %s\n", item.Subject))
	sb.WriteString(fmt.Sprintf("Från: %s\n", item.From))
	sb.WriteString(fmt.Sprintf("Matchad regel: %s\n", orNone(item.Rule)))
	sb.WriteString(fmt.Sprintf("Villkor: %s\n", orNone(item.Condition)))
	sb.WriteString(fmt.Sprintf("Motivering: %s\n", orNone(item.Motivation)))
	sb.WriteString(fmt.Sprintf("Konfidens: %s\n", orNone(item.Confidence)))
	sb.WriteString("Föreslagna åtgärder:\n")
	if len(item.Actions) == 0 {
		sb.WriteString("- Inga åtgärder föreslogs\n")
	}
	for _, action := range item.Actions {
		sb.WriteString(fmt.Sprintf("- %s: %s\n", action.Type, action.Description))
	}
	sb.WriteString("\n")

	sb.WriteString("## MEJLET\n\n")
	sb.WriteString(fmt.Sprintf("Ämne: %s\n", email.Subject))
	sb.WriteString(fmt.Sprintf("Från: %s\n", email.From))
	sb.WriteString(fmt.Sprintf("Datum: %s\n", email.Date.Format("2006-01-02 15:04")))
	sb.WriteString("\nInnehåll:\n")
	sb.WriteString(email.Body)
	sb.WriteString("\n\n")

	sb.WriteString("## FRÅGAN FRÅN ANVÄNDAREN\n\n")
	sb.WriteString(message)
	sb.WriteString("\n")

	return sb.String()
}

// orNone returns the text, or a placeholder when it is empty.
func orNone(text string) string {
	if strings.TrimSpace(text) == "" {
		return "(inget)"
	}
	return text
}

// parseFeedbackReply splits the AI's answer into an explanation and the
// proposed rules.
//
// Reglerna ligger i ett markdown-block - utan ett block ändras inga regler,
// bara förklaringen visas.
func parseFeedbackReply(reply string) (explanation string, proposedRules string) {
	match := codeBlockPattern.FindStringSubmatchIndex(reply)
	if match == nil {
		return strings.TrimSpace(reply), ""
	}

	rules := strings.TrimSpace(reply[match[2]:match[3]])

	explanation = strings.TrimSpace(reply[:match[0]] + " " + reply[match[1]:])
	if explanation == "" {
		explanation = "Jag har uppdaterat reglerna."
	}

	return explanation, rules
}
