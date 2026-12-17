package links

import (
	"context"
	"errors"
	"os"
	"strings"
	"testing"
	"time"
)

func TestExtractLinks(t *testing.T) {
	body := "Se meddelandet här: https://esource.clira.io/upphandling/abc/meddelanden?chat=chat-123\n" +
		"Och här https://www.example.com/a.(b) plus en dubblett https://www.example.com/a.(b)\n" +
		"Maila gärna hello@example.com om något."

	links := ExtractLinks(body)

	// Dubbletten tas bort - samma länk ska inte hämtas två gånger.
	if len(links) != 2 {
		t.Fatalf("fick %d länkar, ville ha 2: %v", len(links), links)
	}

	if links[0] != "https://esource.clira.io/upphandling/abc/meddelanden?chat=chat-123" {
		t.Errorf("forsta länken fel: %s", links[0])
	}

	if links[1] != "https://www.example.com/a.(b)" {
		t.Errorf("andra länken fel: %s", links[1])
	}
}

func TestExtractLinksStripsTrailingPunctuation(t *testing.T) {
	links := ExtractLinks("Klicka här: https://esource.clira.io/x?chat=1.")

	if len(links) != 1 {
		t.Fatalf("fick %d länkar: %v", len(links), links)
	}

	if links[0] != "https://esource.clira.io/x?chat=1" {
		t.Errorf("länken fel: %s", links[0])
	}
}

func TestFilterLinks(t *testing.T) {
	found := []string{
		"https://esource.clira.io/upphandling/abc?chat=1",
		"https://evil.example.net/phishing",
		"https://api.clira.io/health",
		"https://esource.clira.io.evil.net/phishing",
	}

	filtered := FilterLinks(found, []string{"esource.clira.io"})

	if len(filtered) != 1 {
		t.Fatalf("fick %d länkar, ville ha 1: %v", len(filtered), filtered)
	}

	if filtered[0] != "https://esource.clira.io/upphandling/abc?chat=1" {
		t.Errorf("fel länk behölls: %s", filtered[0])
	}
}

func TestSiteMatches(t *testing.T) {
	site := Site{Hosts: []string{"esource.clira.io"}}

	if !site.matches("https://esource.clira.io/upphandling/abc") {
		t.Error("esource.clira.io skulle matcha")
	}

	if !site.matches("https://ESOURCE.CLIRA.IO/upphandling/abc") {
		t.Error("matchningen ska vara okänslig för versaler")
	}

	if site.matches("https://esource.clira.io.evil.net/phishing") {
		t.Error("en domän som bara slutar på värdet får inte matcha")
	}

	if site.matches("https://example.com") {
		t.Error("example.com ska inte matcha")
	}
}

func TestCliraAPIURL(t *testing.T) {
	// API:t vill ha konversationens id (chat-parametern), inte
	// upphandlingens id i sökvägen - det ger 404.
	apiURL, ok := cliraAPIURL("https://esource.clira.io/upphandling/abc-123/meddelanden?chat=chat-999")

	if !ok {
		t.Fatal("länken skulle ge ett API-anrop")
	}

	if apiURL != "https://api.clira.io/api/chats/chat-999/messages?per_page=30" {
		t.Errorf("API-URL fel: %s", apiURL)
	}

	// Utan upphandlings-id i sökvägen används chat-parametern.
	apiURL, ok = cliraAPIURL("https://esource.clira.io/meddelanden?chat=chat-999")

	if !ok {
		t.Fatal("chat-länken skulle ge ett API-anrop")
	}

	if apiURL != "https://api.clira.io/api/chats/chat-999/messages?per_page=30" {
		t.Errorf("API-URL fel: %s", apiURL)
	}

	// Äldre länkar utan chat-parameter faller tillbaka på id:t i sökvägen.
	apiURL, ok = cliraAPIURL("https://esource.clira.io/upphandling/abc-123/meddelanden")

	if !ok {
		t.Fatal("upphandlingslänken skulle ge ett API-anrop")
	}

	if apiURL != "https://api.clira.io/api/chats/abc-123/messages?per_page=30" {
		t.Errorf("API-URL fel: %s", apiURL)
	}

	if _, ok := cliraAPIURL("https://esource.clira.io/upphandlingar"); ok {
		t.Error("en länk utan id ska inte ge ett API-anrop")
	}

	if _, ok := cliraAPIURL("https://example.com/?chat=abc"); ok {
		t.Error("andra värdar ska inte ge ett API-anrop")
	}
}

func TestFormatCliraMessages(t *testing.T) {
	body := []byte(`{
		"data": [
			{
				"message": "<p>Hej,</p><p>Vi har godk&#228;nt er ans&#246;kan.</p>",
				"created_at": "2026-11-18T08:00:00Z",
				"user": {"name": "Helena K", "organization": {"name": "ÖBO"}}
			},
			{
				"message": "<p>Tack!</p>",
				"created_at": "2026-11-18T09:00:00Z",
				"user": {"name": "Michael B", "organization": {"name": "Soulmate"}}
			}
		]
	}`)

	text, err := formatCliraMessages(body)
	if err != nil {
		t.Fatalf("fel: %v", err)
	}

	if !strings.Contains(text, "Helena K (ÖBO)") {
		t.Errorf("avsändaren saknas i texten:\n%s", text)
	}

	if !strings.Contains(text, "godkänt") {
		t.Errorf("HTML-entiteter avkodades inte:\n%s", text)
	}

	if !strings.Contains(text, "Michael B (Soulmate)") {
		t.Errorf("andra meddelandet saknas:\n%s", text)
	}
}

func TestFormatCliraMessagesEmpty(t *testing.T) {
	if _, err := formatCliraMessages([]byte(`{"data": []}`)); err == nil {
		t.Error("en tom konversation ska ge ett fel")
	}
}

func TestHTMLToText(t *testing.T) {
	html := `<p>Rubrik</p><ul><li>Ett</li><li>Två</li></ul><p>Slut &amp; &#39;klar&#39;</p>`

	text := htmlToText(html)

	if strings.Contains(text, "<") {
		t.Errorf("HTML-taggar finns kvar: %s", text)
	}

	if !strings.Contains(text, "Slut & 'klar'") {
		t.Errorf("entiteter avkodades inte: %s", text)
	}

	if !strings.Contains(text, "Ett") || !strings.Contains(text, "Två") {
		t.Errorf("listpunkter saknas: %s", text)
	}
}

func TestFetcherDisabled(t *testing.T) {
	fetcher := New(Config{})

	if fetcher.Enabled() {
		t.Error("en fetcher utan sajter ska vara avstängd")
	}

	if _, err := fetcher.Fetch(nil, "https://esource.clira.io/x"); err == nil {
		t.Error("hämtning ska misslyckas när den är avstängd")
	}
}

func TestSiteCredentialsFromEnv(t *testing.T) {
	t.Setenv("TEST_ES_USER", "user@example.com")
	t.Setenv("TEST_ES_PASS", "secret")

	site := Site{
		Name:             "clira",
		Hosts:            []string{"esource.clira.io"},
		LoginURL:         "https://api.clira.io/login",
		UsernameEnv:      "TEST_ES_USER",
		PasswordEnv:      "TEST_ES_PASS",
		UsernameSelector: `input[name="loginName"]`,
	}

	username, err := site.username()
	if err != nil {
		t.Fatalf("fel: %v", err)
	}

	password, err := site.password()
	if err != nil {
		t.Fatalf("fel: %v", err)
	}

	if username != "user@example.com" || password != "secret" {
		t.Errorf("uppgifterna kom inte fran miljon: %s / %s", username, password)
	}

	fetcher := New(Config{Enabled: true, Sites: []Site{site}})

	if !fetcher.Enabled() {
		t.Error("fetcher ska vara aktiv")
	}

	hosts := fetcher.Hosts()
	if len(hosts) != 1 || hosts[0] != "esource.clira.io" {
		t.Errorf("vardena fel: %v", hosts)
	}
}

func TestBrowserRunHonorsCanceledContext(t *testing.T) {
	b := &Browser{}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	if err := b.run(ctx, time.Second); !errors.Is(err, context.Canceled) {
		t.Errorf("väntade context.Canceled, fick %v", err)
	}
}

func TestSiteCredentialsMissing(t *testing.T) {
	os.Unsetenv("TEST_ES_MISSING")

	site := Site{Name: "clira", UsernameEnv: "TEST_ES_MISSING", PasswordEnv: "TEST_ES_MISSING"}

	if _, err := site.username(); err == nil {
		t.Error("saknad anvandarnamn ska ge ett fel")
	} else if !strings.Contains(err.Error(), "TEST_ES_MISSING") {
		t.Errorf("felet ska namna variabeln: %v", err)
	}

	if _, err := site.password(); err == nil {
		t.Error("saknat losenord ska ge ett fel")
	}
}
