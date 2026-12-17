package mcp

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	"mailagent/ai"
	"mailagent/oauth"
)

// stateVersion är formatversionen för den sparade tillståndsfilen. Höj när
// formatet ändras på ett sätt som kräver migrering.
const stateVersion = 1

// decisionRecord är ett användarbeslut för ett mejl i en granskning.
type decisionRecord struct {
	State   string `json:"state"` // approved, denied eller error
	Message string `json:"message,omitempty"`
}

// persistedAnalysis är analysItem i den form den sparas på disk. execArgs
// måste sparas så att ett godkännande fungerar även efter en omstart, men får
// aldrig skickas ut i HTTP-svaren - därför har analysisItem fältet dolt med
// json:"-".
type persistedAnalysis struct {
	UID         uint32                 `json:"uid"`
	Subject     string                 `json:"subject"`
	From        string                 `json:"from"`
	Folder      string                 `json:"folder"`
	Matched     bool                   `json:"matched"`
	Rule        string                 `json:"rule"`
	Condition   string                 `json:"condition"`
	Description string                 `json:"description"`
	Motivation  string                 `json:"motivation"`
	Confidence  string                 `json:"confidence"`
	Actions     []suggestedAction      `json:"actions"`
	Error       string                 `json:"error,omitempty"`
	Links       []linkContent          `json:"links,omitempty"`
	ExecArgs    map[string]interface{} `json:"exec_args,omitempty"`
}

// persistedDeviceFlow är oauth.DeviceFlow med stabila JSON-fältnamn.
type persistedDeviceFlow struct {
	DeviceCode      string `json:"device_code"`
	UserCode        string `json:"user_code"`
	VerificationURI string `json:"verification_uri"`
	Message         string `json:"message"`
	Interval        int    `json:"interval"`
	ExpiresIn       int    `json:"expires_in"`
}

// persistedLogin är en pågående Microsoft-inloggning i den form den sparas
// på disk.
type persistedLogin struct {
	Flow      persistedDeviceFlow `json:"flow"`
	StartedAt time.Time           `json:"started_at"`
	LastPoll  time.Time           `json:"last_poll,omitempty"`
}

// stateFile är hela den sparade tillståndsfilen.
type stateFile struct {
	Version   int                                     `json:"version"`
	Queues    map[string][]uint32                     `json:"queues,omitempty"`
	Analyses  map[string]map[uint32]persistedAnalysis `json:"analyses,omitempty"`
	Feedbacks map[string][]ai.ChatMessage             `json:"feedbacks,omitempty"`
	Decisions map[string]map[uint32]decisionRecord    `json:"decisions,omitempty"`
	Skipped   map[string]map[uint32]bool              `json:"skipped,omitempty"`
	Progress  map[string]int                          `json:"progress,omitempty"`
	Logins    map[string]*persistedLogin              `json:"logins,omitempty"`
}

// stateStore håller allt durabelt tillstånd och skriver det atomiskt till
// disk efter varje ändring. Är path tomt ligger tillståndet bara i minnet
// (används av tester och lokal utveckling utan volym).
type stateStore struct {
	mu   sync.Mutex
	path string

	queues    map[string][]uint32
	analyses  map[string]map[uint32]analysisItem
	feedbacks map[string][]ai.ChatMessage
	decisions map[string]map[uint32]decisionRecord
	skipped   map[string]map[uint32]bool
	progress  map[string]int
	logins    map[string]*pendingLogin
}

// newStateStore skapar ett tomt tillstånd i minnet.
func newStateStore() *stateStore {
	return &stateStore{
		queues:    make(map[string][]uint32),
		analyses:  make(map[string]map[uint32]analysisItem),
		feedbacks: make(map[string][]ai.ChatMessage),
		decisions: make(map[string]map[uint32]decisionRecord),
		skipped:   make(map[string]map[uint32]bool),
		progress:  make(map[string]int),
		logins:    make(map[string]*pendingLogin),
	}
}

// openStateStore skapar ett tillstånd som läses från path och sparas tillbaka
// dit efter varje ändring. Saknas filen börjar man tomt; är den trasig
// returneras ett fel i stället för att den gamla tillståndet tyst raderas.
func openStateStore(path string) (*stateStore, error) {
	store := newStateStore()
	store.path = path
	if path == "" {
		return store, nil
	}

	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return store, nil
	}
	if err != nil {
		return nil, fmt.Errorf("kunde inte läsa tillståndsfilen %s: %w", path, err)
	}
	if strings.TrimSpace(string(data)) == "" {
		return store, nil
	}

	var file stateFile
	if err := json.Unmarshal(data, &file); err != nil {
		return nil, fmt.Errorf("kunde inte tolka tillståndsfilen %s: %w", path, err)
	}
	if file.Version > stateVersion {
		return nil, fmt.Errorf("tillståndsfilen %s har version %d, men den här versionen av mailagenten förstår bara %d", path, file.Version, stateVersion)
	}

	now := time.Now()
	for key, queue := range file.Queues {
		store.queues[key] = append([]uint32(nil), queue...)
	}
	for key, items := range file.Analyses {
		converted := make(map[uint32]analysisItem, len(items))
		for uid, item := range items {
			converted[uid] = analysisItemFromPersisted(item)
		}
		store.analyses[key] = converted
	}
	for key, messages := range file.Feedbacks {
		store.feedbacks[key] = append([]ai.ChatMessage(nil), messages...)
	}
	for key, decisions := range file.Decisions {
		converted := make(map[uint32]decisionRecord, len(decisions))
		for uid, decision := range decisions {
			converted[uid] = decision
		}
		store.decisions[key] = converted
	}
	for key, skipped := range file.Skipped {
		converted := make(map[uint32]bool, len(skipped))
		for uid, value := range skipped {
			if value {
				converted[uid] = true
			}
		}
		if len(converted) > 0 {
			store.skipped[key] = converted
		}
	}
	for key, index := range file.Progress {
		store.progress[key] = index
	}
	for account, login := range file.Logins {
		pending := pendingLoginFromPersisted(login)
		if pending == nil || loginExpired(pending, now) {
			continue
		}
		store.logins[account] = pending
	}

	return store, nil
}

// persistLocked skriver hela tillståndet atomiskt till disk. Anroparen ska
// hålla store.mu.
func (s *stateStore) persistLocked() error {
	if s.path == "" {
		return nil
	}

	file := stateFile{
		Version:   stateVersion,
		Queues:    s.queues,
		Analyses:  make(map[string]map[uint32]persistedAnalysis, len(s.analyses)),
		Feedbacks: s.feedbacks,
		Decisions: s.decisions,
		Skipped:   s.skipped,
		Progress:  s.progress,
		Logins:    make(map[string]*persistedLogin, len(s.logins)),
	}
	for key, items := range s.analyses {
		converted := make(map[uint32]persistedAnalysis, len(items))
		for uid, item := range items {
			converted[uid] = analysisItemToPersisted(item)
		}
		file.Analyses[key] = converted
	}
	for account, pending := range s.logins {
		file.Logins[account] = pendingLoginToPersisted(pending)
	}

	data, err := json.MarshalIndent(file, "", "  ")
	if err != nil {
		return fmt.Errorf("kunde inte serialisera tillståndet: %w", err)
	}
	data = append(data, '\n')

	dir := filepath.Dir(s.path)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return fmt.Errorf("kunde inte skapa katalogen %s: %w", dir, err)
	}
	if err := writeFileAtomicMode(s.path, data, 0o600); err != nil {
		return fmt.Errorf("kunde inte spara tillståndsfilen %s: %w", s.path, err)
	}
	return nil
}

// --- Queue ---

func (s *stateStore) queueFor(key string) []uint32 {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]uint32(nil), s.queues[key]...)
}

func (s *stateStore) storeQueue(key string, queue []uint32) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if len(queue) == 0 {
		delete(s.queues, key)
	} else {
		s.queues[key] = append([]uint32(nil), queue...)
	}
	return s.persistLocked()
}

// --- Analyses ---

func (s *stateStore) analysisFor(key string, uid uint32) (analysisItem, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	items, ok := s.analyses[key]
	if !ok {
		return analysisItem{}, false
	}
	item, ok := items[uid]
	if !ok {
		return analysisItem{}, false
	}
	return cloneAnalysisItem(item), true
}

func (s *stateStore) storeAnalysis(key string, item analysisItem) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	items := s.analyses[key]
	if items == nil {
		items = make(map[uint32]analysisItem)
	}
	items[item.UID] = cloneAnalysisItem(item)
	s.analyses[key] = items
	return s.persistLocked()
}

// clearReview glömmer allt gransknings- och feedbacktillstånd för en konto-
// och mappkombination. Används när en ny "Processa mejl"-körning börjar.
func (s *stateStore) clearReview(key string) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	delete(s.queues, key)
	delete(s.analyses, key)
	delete(s.decisions, key)
	delete(s.skipped, key)
	delete(s.progress, key)

	prefix := key + "|"
	for feedbackKey := range s.feedbacks {
		if strings.HasPrefix(feedbackKey, prefix) {
			delete(s.feedbacks, feedbackKey)
		}
	}
	return s.persistLocked()
}

// --- Decisions ---

func (s *stateStore) storeDecision(key string, uid uint32, decision decisionRecord) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	decisions := s.decisions[key]
	if decisions == nil {
		decisions = make(map[uint32]decisionRecord)
	}
	decisions[uid] = decision
	s.decisions[key] = decisions
	return s.persistLocked()
}

func (s *stateStore) decisionFor(key string, uid uint32) (decisionRecord, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	decisions, ok := s.decisions[key]
	if !ok {
		return decisionRecord{}, false
	}
	decision, ok := decisions[uid]
	return decision, ok
}

// --- Progress: positionen i kön och manuellt hoppade mejl ---

func (s *stateStore) storeProgress(key string, activeIndex int, skipped []uint32) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if len(skipped) == 0 {
		delete(s.skipped, key)
	} else {
		skippedMap := make(map[uint32]bool, len(skipped))
		for _, uid := range skipped {
			skippedMap[uid] = true
		}
		s.skipped[key] = skippedMap
	}
	s.progress[key] = activeIndex
	return s.persistLocked()
}

func (s *stateStore) progressFor(key string) (int, []uint32) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.progressForLocked(key)
}

// --- Feedback-konversationer ---

func (s *stateStore) feedbackHistory(key string) []ai.ChatMessage {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]ai.ChatMessage(nil), s.feedbacks[key]...)
}

func (s *stateStore) appendFeedback(key string, messages ...ai.ChatMessage) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.feedbacks[key] = append(s.feedbacks[key], messages...)
	return s.persistLocked()
}

// --- Review state för HTTP-API:t ---

// reviewState är det tillstånd webbläsaren får tillbaka för att återuppta en
// granskning efter omstart eller omladdning.
type reviewState struct {
	Folder      string                    `json:"folder,omitempty"`
	Queue       []uint32                  `json:"queue"`
	Analyses    []analysisItem            `json:"analyses"`
	Decisions   map[uint32]decisionRecord `json:"decisions"`
	Skipped     []uint32                  `json:"skipped"`
	ActiveIndex int                       `json:"activeIndex"`
}

func (s *stateStore) reviewState(key, folder string) reviewState {
	s.mu.Lock()
	defer s.mu.Unlock()

	queue := append([]uint32(nil), s.queues[key]...)
	if queue == nil {
		queue = []uint32{}
	}

	analyses := make([]analysisItem, 0)
	seen := make(map[uint32]bool)
	for _, uid := range queue {
		if item, ok := s.analyses[key][uid]; ok {
			analyses = append(analyses, cloneAnalysisItem(item))
			seen[uid] = true
		}
	}
	// Analyser som inte längre står i kön ska inte försvinna ur svaret, men
	// de sorteras efter kön så att ordningen blir stabil.
	remaining := make([]uint32, 0)
	for uid := range s.analyses[key] {
		if !seen[uid] {
			remaining = append(remaining, uid)
		}
	}
	sort.Slice(remaining, func(i, j int) bool { return remaining[i] < remaining[j] })
	for _, uid := range remaining {
		analyses = append(analyses, cloneAnalysisItem(s.analyses[key][uid]))
	}

	decisions := make(map[uint32]decisionRecord, len(s.decisions[key]))
	for uid, decision := range s.decisions[key] {
		decisions[uid] = decision
	}

	index, skipped := s.progressForLocked(key)

	return reviewState{
		Folder:      folder,
		Queue:       queue,
		Analyses:    analyses,
		Decisions:   decisions,
		Skipped:     skipped,
		ActiveIndex: index,
	}
}

func (s *stateStore) progressForLocked(key string) (int, []uint32) {
	index := s.progress[key]
	skippedMap := s.skipped[key]
	skipped := make([]uint32, 0, len(skippedMap))
	for uid := range skippedMap {
		skipped = append(skipped, uid)
	}
	sort.Slice(skipped, func(i, j int) bool { return skipped[i] < skipped[j] })
	return index, skipped
}

// --- Pågående OAuth-inloggningar ---

func (s *stateStore) loginFor(account string) (pendingLogin, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	pending, ok := s.logins[account]
	if !ok {
		return pendingLogin{}, false
	}
	return *clonePendingLogin(pending), true
}

func (s *stateStore) setLogin(account string, login *pendingLogin) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.logins[account] = clonePendingLogin(login)
	return s.persistLocked()
}

func (s *stateStore) deleteLogin(account string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.logins, account)
	return s.persistLocked()
}

func (s *stateStore) updateLoginPoll(account string, at time.Time) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if pending, ok := s.logins[account]; ok {
		pending.lastPoll = at
		return s.persistLocked()
	}
	return nil
}

// --- Konverteringar ---

func cloneAnalysisItem(item analysisItem) analysisItem {
	clone := item
	if item.Actions != nil {
		clone.Actions = append([]suggestedAction(nil), item.Actions...)
	}
	if item.Links != nil {
		clone.Links = append([]linkContent(nil), item.Links...)
	}
	if item.execArgs != nil {
		clone.execArgs = make(map[string]interface{}, len(item.execArgs))
		for key, value := range item.execArgs {
			clone.execArgs[key] = value
		}
	}
	return clone
}

func analysisItemToPersisted(item analysisItem) persistedAnalysis {
	return persistedAnalysis{
		UID:         item.UID,
		Subject:     item.Subject,
		From:        item.From,
		Folder:      item.Folder,
		Matched:     item.Matched,
		Rule:        item.Rule,
		Condition:   item.Condition,
		Description: item.Description,
		Motivation:  item.Motivation,
		Confidence:  item.Confidence,
		Actions:     append([]suggestedAction(nil), item.Actions...),
		Error:       item.Error,
		Links:       append([]linkContent(nil), item.Links...),
		ExecArgs:    item.execArgs,
	}
}

func analysisItemFromPersisted(item persistedAnalysis) analysisItem {
	return analysisItem{
		UID:         item.UID,
		Subject:     item.Subject,
		From:        item.From,
		Folder:      item.Folder,
		Matched:     item.Matched,
		Rule:        item.Rule,
		Condition:   item.Condition,
		Description: item.Description,
		Motivation:  item.Motivation,
		Confidence:  item.Confidence,
		Actions:     append([]suggestedAction(nil), item.Actions...),
		Error:       item.Error,
		Links:       append([]linkContent(nil), item.Links...),
		execArgs:    item.ExecArgs,
	}
}

func clonePendingLogin(pending *pendingLogin) *pendingLogin {
	if pending == nil {
		return nil
	}
	clone := &pendingLogin{
		startedAt: pending.startedAt,
		lastPoll:  pending.lastPoll,
	}
	if pending.flow != nil {
		flow := *pending.flow
		clone.flow = &flow
	}
	return clone
}

func pendingLoginToPersisted(pending *pendingLogin) *persistedLogin {
	if pending == nil {
		return nil
	}
	login := &persistedLogin{
		StartedAt: pending.startedAt,
		LastPoll:  pending.lastPoll,
	}
	if pending.flow != nil {
		login.Flow = persistedDeviceFlow{
			DeviceCode:      pending.flow.DeviceCode,
			UserCode:        pending.flow.UserCode,
			VerificationURI: pending.flow.VerificationURI,
			Message:         pending.flow.Message,
			Interval:        pending.flow.Interval,
			ExpiresIn:       pending.flow.ExpiresIn,
		}
	}
	return login
}

func pendingLoginFromPersisted(login *persistedLogin) *pendingLogin {
	if login == nil {
		return nil
	}
	return &pendingLogin{
		flow: &oauth.DeviceFlow{
			DeviceCode:      login.Flow.DeviceCode,
			UserCode:        login.Flow.UserCode,
			VerificationURI: login.Flow.VerificationURI,
			Message:         login.Flow.Message,
			Interval:        login.Flow.Interval,
			ExpiresIn:       login.Flow.ExpiresIn,
		},
		startedAt: login.StartedAt,
		lastPoll:  login.LastPoll,
	}
}

// loginExpired reports whether the device code is no longer valid.
func loginExpired(pending *pendingLogin, now time.Time) bool {
	if pending == nil || pending.flow == nil {
		return true
	}
	expires := time.Duration(pending.flow.ExpiresIn) * time.Second
	if expires <= 0 {
		expires = 15 * time.Minute
	}
	return now.After(pending.startedAt.Add(expires))
}
