// Package links hämtar innehållet bakom länkar i mejl.
//
// Vissa mejl innehåller bara en länk till ett uppdragsrum eller en portal
// där allt intressant ligger - "se meddelandet i Clira". För att AI:t ska
// kunna agera på innehållet behöver agenten kunna öppna länken, och för de
// portalerna kräver det en inloggning.
//
// Paketet kör en headless-browser (Chromium via chromedp) för att logga in
// och hämta sidan. Inloggningen görs med formulär - användarnamn och
// lösenord kommer från miljövariabler, aldrig från konfigurationsfilen.
package links

import (
	"context"
	"fmt"
	"net/url"
	"os"
	"regexp"
	"strings"
	"sync"
	"time"
)

// Config styrar länk-hämtningen.
type Config struct {
	// Enabled slår på hämtning av länkarnas innehåll.
	Enabled bool `yaml:"enabled"`

	// ChromePath är sökvägen till Chromium. Tomt = autodetektering.
	ChromePath string `yaml:"chrome_path"`

	// UserAgent används för att webbplatser inte ska missta agenten för en
	// robot. Headless-Chromium annonserar sig annars som "HeadlessChrome".
	UserAgent string `yaml:"user_agent"`

	// Timeout är hur länge en hämtning får ta.
	Timeout time.Duration `yaml:"timeout"`

	// MaxLinks är hur många länkar som hämtas per mejl.
	MaxLinks int `yaml:"max_links"`

	// Sites är de webbplatser agenten får logga in på.
	Sites []Site `yaml:"sites"`
}

// Site beskriver hur man loggar in på en webbplats och läser dess sidor.
type Site struct {
	// Name är namnet på platsen - det styr vilken läsare som används.
	Name string `yaml:"name"`

	// Hosts är värdarna som hör till platsen. Bara länkar till dessa värdar
	// hämtas - så slipper agenten springa iväg till godtyckliga adresser.
	Hosts []string `yaml:"hosts"`

	// LoginURL är sidan där inloggningen börjar.
	LoginURL string `yaml:"login_url"`

	// UsernameEnv och PasswordEnv är miljövariablerna med inloggningen.
	UsernameEnv string `yaml:"username_env"`
	PasswordEnv string `yaml:"password_env"`

	// UsernameSelector, PasswordSelector och SubmitSelector pekar ut
	// formulärfälten på inloggningssidan (CSS-selektorer).
	UsernameSelector string `yaml:"username_selector"`
	PasswordSelector string `yaml:"password_selector"`
	SubmitSelector   string `yaml:"submit_selector"`

	// SuccessURLContains är text som ska finnas i URL:en när inloggningen
	// är klar. Tomt = vänta bara på att formuläret ska svara.
	SuccessURLContains string `yaml:"success_url_contains"`

	// SkipButtonText är etiketten på en frivillig "hoppa över"-knapp som
	// kan visas efter lösenordet (t.ex. Zitadels tvåfaktorinställningar).
	// Klickas automatiskt medan väntan på SuccessURLContains pågår.
	// Tomt = ingen sådan knapp letas efter.
	SkipButtonText string `yaml:"skip_button_text"`
}

// username reads the login name from the environment.
func (s Site) username() (string, error) {
	return envValue(s.UsernameEnv)
}

// password reads the password from the environment.
func (s Site) password() (string, error) {
	return envValue(s.PasswordEnv)
}

func envValue(name string) (string, error) {
	if name == "" {
		return "", fmt.Errorf("ingen miljövariabel angiven för inloggningen")
	}
	value, ok := os.LookupEnv(name)
	if !ok || value == "" {
		return "", fmt.Errorf("miljövariabeln %s saknas", name)
	}
	return value, nil
}

// matches reports whether the site handles the given URL.
func (s Site) matches(rawURL string) bool {
	u, err := url.Parse(rawURL)
	if err != nil {
		return false
	}
	host := strings.ToLower(u.Hostname())
	for _, candidate := range s.Hosts {
		candidate = strings.ToLower(candidate)
		if host == candidate || strings.HasSuffix(host, "."+candidate) {
			return true
		}
	}
	return false
}

// Content is the result of fetching a link.
type Content struct {
	// URL is the link that was fetched.
	URL string
	// Text is the readable content behind the link.
	Text string
	// Site is the name of the site the content came from.
	Site string
}

// Fetcher hämtar innehållet bakom länkar.
//
// Browsern startas vid första användningen och hålls igång mellan
// anropen - en inloggning tar tiotals sekunder, så det är värt att
// återanvända sessionen.
type Fetcher struct {
	cfg Config

	mu sync.Mutex
	// browser är null tills den första hämtningen görs.
	browser *Browser
	// sessions håller cookies per värd, så en inloggning räcker för flera
	// anrop.
	sessions map[string]*session
}

// session is the login state for one site.
type session struct {
	cookies  map[string]string
	xsrf     string
	loggedIn bool
}

// New creates a fetcher. The browser is not started until the first fetch.
func New(cfg Config) *Fetcher {
	if cfg.Timeout <= 0 {
		cfg.Timeout = 90 * time.Second
	}
	if cfg.MaxLinks <= 0 {
		cfg.MaxLinks = 3
	}
	if cfg.UserAgent == "" {
		cfg.UserAgent = "Mozilla/5.0 (X11; Linux x86_64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/131.0.0.0 Safari/537.36"
	}
	return &Fetcher{
		cfg:      cfg,
		sessions: make(map[string]*session),
	}
}

// Enabled reports whether link fetching is on.
func (f *Fetcher) Enabled() bool {
	return f != nil && f.cfg.Enabled && len(f.cfg.Sites) > 0
}

// Hosts returns the hosts that may be fetched.
//
// Bara dessa värdar hämtas - mejlet ska inte kunna få agenten att öppna
// godtyckliga adresser.
func (f *Fetcher) Hosts() []string {
	if f == nil {
		return nil
	}
	hosts := make([]string, 0, len(f.cfg.Sites))
	for _, site := range f.cfg.Sites {
		hosts = append(hosts, site.Hosts...)
	}
	return hosts
}

// MaxLinks returns how many links that may be fetched per email.
func (f *Fetcher) MaxLinks() int {
	if f == nil {
		return 0
	}
	return f.cfg.MaxLinks
}

// Close shuts the browser down.
func (f *Fetcher) Close() {
	if f == nil {
		return
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.browser != nil {
		f.browser.Close()
		f.browser = nil
	}
}

// siteFor returns the site that handles the URL.
func (f *Fetcher) siteFor(rawURL string) (Site, bool) {
	for _, site := range f.cfg.Sites {
		if site.matches(rawURL) {
			return site, true
		}
	}
	return Site{}, false
}

// Fetch returns the content behind a link.
//
// Endast länkar till konfigurerade webbplatser hämtas - och bara de.
func (f *Fetcher) Fetch(ctx context.Context, rawURL string) (Content, error) {
	if !f.Enabled() {
		return Content{}, fmt.Errorf("länk-hämtning är avstängd")
	}

	site, ok := f.siteFor(rawURL)
	if !ok {
		return Content{}, fmt.Errorf("ingen konfigurerad webbplats hanterar länken")
	}

	f.mu.Lock()
	defer f.mu.Unlock()

	if f.browser == nil {
		browser, err := newBrowser(f.cfg)
		if err != nil {
			return Content{}, err
		}
		f.browser = browser
	}

	timeout := f.cfg.Timeout
	fetchCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	if err := f.ensureLogin(fetchCtx, site); err != nil {
		return Content{}, err
	}

	text, err := f.read(fetchCtx, site, rawURL)
	if err != nil {
		return Content{}, err
	}

	return Content{URL: rawURL, Text: text, Site: site.Name}, nil
}

// ensureLogin logs in to the site if the session is not already valid.
func (f *Fetcher) ensureLogin(ctx context.Context, site Site) error {
	current, ok := f.sessions[site.Name]
	if !ok {
		current = &session{cookies: make(map[string]string)}
		f.sessions[site.Name] = current
	}

	if current.loggedIn {
		return nil
	}

	if _, err := site.username(); err != nil {
		return err
	}
	if _, err := site.password(); err != nil {
		return err
	}

	if err := f.browser.Login(ctx, site); err != nil {
		return fmt.Errorf("inloggningen till %s misslyckades: %w", site.Name, err)
	}

	cookies, xsrf, err := f.browser.Cookies(ctx)
	if err != nil {
		return fmt.Errorf("kunde inte läsa cookies från %s: %w", site.Name, err)
	}

	current.cookies = cookies
	current.xsrf = xsrf
	current.loggedIn = true

	return nil
}

// read returns the readable content behind the link.
//
// Clira har ett API som ger meddelandena i ren form - det används när
// sidan är av Clira. Övriga platser läses ur den renderade sidan.
func (f *Fetcher) read(ctx context.Context, site Site, rawURL string) (string, error) {
	session := f.sessions[site.Name]

	if site.Name == "clira" {
		apiURL, ok := cliraAPIURL(rawURL)
		if ok {
			text, err := f.cliraMessages(ctx, session, apiURL)
			if err == nil {
				return text, nil
			}
			// API:t svarade inte - sessionen kan ha gått ut. Logga in
			// igen och försök en gång till.
			session.loggedIn = false
			if err := f.ensureLogin(ctx, site); err != nil {
				return "", err
			}
			text, err = f.cliraMessages(ctx, f.sessions[site.Name], apiURL)
			if err != nil {
				return "", err
			}
			return text, nil
		}
	}

	return f.browser.PageText(ctx, rawURL)
}

// urlPattern hittar http(s)-länkar i en text.
var urlPattern = regexp.MustCompile(`https?://[^\s<>"'\x60]+`)

// ExtractLinks finds the links in a text.
//
// Trailing punctuation ("." eller ",") tas bort - de hör till meningen,
// inte till länken.
func ExtractLinks(text string) []string {
	matches := urlPattern.FindAllString(text, -1)
	seen := make(map[string]bool, len(matches))
	links := make([]string, 0, len(matches))

	for _, match := range matches {
		link := trimTrailing(match)
		if link == "" || seen[link] {
			continue
		}
		seen[link] = true
		links = append(links, link)
	}

	return links
}

// trimTrailing tar bort avslutande skiljetecken från en länk.
//
// Parenteser tas bara bort om de inte hör ihop - annars förloras
// "a.(b)" i länken.
func trimTrailing(link string) string {
	trimmed := strings.TrimRight(link, ".,;:!?'\"")

	for strings.HasSuffix(trimmed, ")") && strings.Count(trimmed, ")") > strings.Count(trimmed, "(") {
		trimmed = strings.TrimSuffix(trimmed, ")")
	}

	return trimmed
}

// FilterLinks returns the links that belong to one of the given hosts.
//
// Endast dessa hämtas - agenten ska inte öppna godtyckliga adresser från
// ett mejl.
func FilterLinks(links []string, hosts []string) []string {
	out := make([]string, 0, len(links))

	for _, link := range links {
		u, err := url.Parse(link)
		if err != nil {
			continue
		}
		host := strings.ToLower(u.Hostname())
		for _, candidate := range hosts {
			candidate = strings.ToLower(candidate)
			if host == candidate || strings.HasSuffix(host, "."+candidate) {
				out = append(out, link)
				break
			}
		}
	}

	return out
}
