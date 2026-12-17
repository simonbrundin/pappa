package links

import (
	"context"
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/chromedp/cdproto/network"
	"github.com/chromedp/chromedp"
)

// Browser är en headless Chromium som används för att logga in och läsa
// sidor.
//
// Chromium används i stället för en ren HTTP-klient eftersom flera av
// portalerna ligger bakom en bot-skydd (AWS WAF) som bara släpper igenom
// en riktig browser.
type Browser struct {
	cfg    Config
	ctx    context.Context
	cancel context.CancelFunc
}

// actionTimeout är tidsgränsen för en enskild action i browsern.
const actionTimeout = 45 * time.Second

// chromePaths är de sökvägar där Chromium brukar ligga.
var chromePaths = []string{
	"/usr/bin/chromium",
	"/usr/bin/chromium-browser",
	"/usr/bin/google-chrome",
	"/usr/bin/google-chrome-stable",
	"/snap/bin/chromium",
}

// newBrowser startar Chromium och returnerar en klar browser.
func newBrowser(cfg Config) (*Browser, error) {
	execPath := cfg.ChromePath
	if execPath == "" {
		execPath = findChrome()
	}

	opts := append([]chromedp.ExecAllocatorOption{},
		chromedp.Flag("headless", true),
		chromedp.Flag("disable-gpu", true),
		chromedp.Flag("no-sandbox", true),
		chromedp.Flag("disable-dev-shm-usage", true),
		chromedp.Flag("disable-blink-features", "AutomationControlled"),
		chromedp.Flag("mute-audio", true),
		chromedp.UserAgent(cfg.UserAgent),
	)
	if execPath != "" {
		opts = append(opts, chromedp.ExecPath(execPath))
	}

	allocCtx, allocCancel := chromedp.NewExecAllocator(context.Background(), opts...)
	browserCtx, browserCancel := chromedp.NewContext(allocCtx)

	// Dölj att browsern är automatiserad - annars blockerar vissa sajter.
	if err := chromedp.Run(browserCtx,
		chromedp.Evaluate(`Object.defineProperty(navigator, 'webdriver', {get: () => undefined})`, nil),
	); err != nil {
		browserCancel()
		allocCancel()
		return nil, fmt.Errorf("kunde inte starta browsern: %w", err)
	}

	return &Browser{
		cfg:    cfg,
		ctx:    browserCtx,
		cancel: func() { browserCancel(); allocCancel() },
	}, nil
}

// findChrome letar efter en Chromium-binär på de vanliga ställena.
func findChrome() string {
	for _, path := range chromePaths {
		if info, err := os.Stat(path); err == nil && !info.IsDir() {
			return path
		}
	}
	return ""
}

// Close stänger browsern.
func (b *Browser) Close() {
	if b == nil || b.cancel == nil {
		return
	}
	b.cancel()
}

// run kör actions i browsern med en tidsgräns.
//
// Utan tidsgräns kan en action hänga sig - t.ex. om sidan navigerar
// mitt i en sökning efter ett element.
func (b *Browser) run(ctx context.Context, timeout time.Duration, actions ...chromedp.Action) error {
	if b == nil {
		return fmt.Errorf("browsern är inte startad")
	}

	if err := ctx.Err(); err != nil {
		return err
	}

	runCtx, cancel := context.WithTimeout(b.ctx, timeout)
	defer cancel()

	// b.ctx är browserns egen livstid och avbryts inte när anroparens
	// context gör det (t.ex. när HTTP-klienten kopplar ner). Koppla in
	// anroparens context så att en action avbryts direkt i stället för att
	// hänga tills tidsgränsen gått ut.
	stop := context.AfterFunc(ctx, cancel)
	defer stop()

	return chromedp.Run(runCtx, actions...)
}

// Login loggar in på en webbplats med formuläret på inloggningssidan.
//
// Formuläret kan ha två steg (först användarnamn, sedan lösenord) - det
// är vanligt när inloggningen går via en extern identitetsleverantör.
func (b *Browser) Login(ctx context.Context, site Site) error {
	if b == nil {
		return fmt.Errorf("browsern är inte startad")
	}

	username, err := site.username()
	if err != nil {
		return err
	}
	password, err := site.password()
	if err != nil {
		return err
	}

	if err := b.run(ctx, actionTimeout,
		chromedp.Navigate(site.LoginURL),
		chromedp.WaitReady("body", chromedp.ByQuery),
	); err != nil {
		return fmt.Errorf("kunde inte öppna inloggningssidan: %w", err)
	}

	// Är vi redan inloggade? Då leder inloggningsadressen direkt vidare
	// till startsidan, och formuläret finns inte.
	if site.SuccessURLContains != "" {
		var current string
		if err := b.run(ctx, actionTimeout, chromedp.Location(&current)); err == nil {
			if strings.Contains(current, site.SuccessURLContains) {
				return nil
			}
		}
	}

	if site.UsernameSelector != "" {
		if err := b.run(ctx, actionTimeout,
			chromedp.WaitVisible(site.UsernameSelector, chromedp.ByQuery),
			chromedp.SendKeys(site.UsernameSelector, username, chromedp.ByQuery),
		); err != nil {
			return fmt.Errorf("kunde inte fylla i användarnamnet: %w", err)
		}

		if site.SubmitSelector != "" {
			if err := b.run(ctx, actionTimeout,
				chromedp.Click(site.SubmitSelector, chromedp.ByQuery),
			); err != nil {
				return fmt.Errorf("kunde inte skicka användarnamnet: %w", err)
			}
		}
	}

	if site.PasswordSelector != "" {
		if err := b.run(ctx, actionTimeout,
			chromedp.WaitVisible(site.PasswordSelector, chromedp.ByQuery),
			chromedp.SendKeys(site.PasswordSelector, password, chromedp.ByQuery),
		); err != nil {
			return fmt.Errorf("kunde inte fylla i lösenordet: %w", err)
		}

		if site.SubmitSelector != "" {
			if err := b.run(ctx, actionTimeout,
				chromedp.Click(site.SubmitSelector, chromedp.ByQuery),
			); err != nil {
				return fmt.Errorf("kunde inte skicka lösenordet: %w", err)
			}
		}
	}

	if site.SuccessURLContains != "" {
		if err := b.waitForURL(ctx, site); err != nil {
			return fmt.Errorf("inloggningen slutfördes inte: %w", err)
		}
	}

	// Låt sidan sätta sig - sessioncookien sätts när inloggningen går igenom.
	if err := b.run(ctx, actionTimeout, chromedp.Sleep(2*time.Second)); err != nil {
		return err
	}

	return nil
}

// waitForURL väntar tills browsern är på en URL som innehåller något.
//
// Efter en inloggning byter sidan URL - det avbryter alla pågående
// JavaScript-körningar, så URL:en läses om i en loop i stället för att
// vänta på ett uttryck i sidan.
//
// Om sajten konfigurerat en "hoppa över"-knapp klickas den medan vi
// väntar. Annars stannar inloggningen på en frivillig mellansida (t.ex.
// Zitadels tvåfaktorinställningar) tills tidsgränsen går ut.
func (b *Browser) waitForURL(ctx context.Context, site Site) error {
	needle := site.SuccessURLContains
	deadline := time.Now().Add(b.cfg.Timeout)

	for time.Now().Before(deadline) {
		if err := ctx.Err(); err != nil {
			return err
		}

		var current string
		if err := b.run(ctx, actionTimeout, chromedp.Location(&current)); err == nil {
			if strings.Contains(current, needle) {
				return nil
			}
		}

		if site.SkipButtonText != "" {
			clicked, err := b.clickButtonByText(ctx, site.SkipButtonText)
			if err == nil && clicked {
				// Låt sidan navigera vidare innan URL:en läses igen.
				time.Sleep(500 * time.Millisecond)
				continue
			}
		}

		time.Sleep(500 * time.Millisecond)
	}

	return fmt.Errorf("URL:en innehåller inte %q", needle)
}

// clickButtonByText klickar på en knapp eller länk vars synliga etikett
// matchar texten (versaler spelar ingen roll).
func (b *Browser) clickButtonByText(ctx context.Context, text string) (bool, error) {
	var clicked bool
	script := fmt.Sprintf(`(() => {
		const wanted = %s.trim().toLowerCase();
		const candidates = document.querySelectorAll('button, a, input[type="button"], input[type="submit"]');
		for (const el of candidates) {
			const label = (el.innerText || el.value || '').trim().toLowerCase();
			if (label === wanted) {
				el.click();
				return true;
			}
		}
		return false;
	})()`, jsString(text))

	if err := b.run(ctx, actionTimeout, chromedp.Evaluate(script, &clicked)); err != nil {
		return false, err
	}

	return clicked, nil
}

// Cookies returnerar browserns cookies och CSRF-tokenet.
//
// Nyckeln i kartan är cookie-värden per namn, så att HTTP-anropen kan
// återanvända samma session som browsern.
func (b *Browser) Cookies(ctx context.Context) (map[string]string, string, error) {
	var cookies []*network.Cookie

	if err := b.run(ctx, actionTimeout, chromedp.ActionFunc(func(actionCtx context.Context) error {
		var err error
		cookies, err = network.GetCookies().Do(actionCtx)
		return err
	})); err != nil {
		return nil, "", err
	}

	values := make(map[string]string)
	xsrf := ""

	for _, cookie := range cookies {
		if cookie.Value == "" {
			continue
		}
		values[cookie.Name] = cookie.Value
		if cookie.Name == "XSRF-TOKEN" {
			xsrf = cookie.Value
		}
	}

	return values, xsrf, nil
}

// PageText öppnar en URL och returnerar sidans synliga text.
//
// Det är fallbacken för sajter utan ett rent API - texten är grusigare,
// men innehållet finns.
func (b *Browser) PageText(ctx context.Context, rawURL string) (string, error) {
	if err := b.run(ctx, actionTimeout,
		chromedp.Navigate(rawURL),
		chromedp.WaitReady("body", chromedp.ByQuery),
		chromedp.Sleep(3*time.Second),
	); err != nil {
		return "", fmt.Errorf("kunde inte öppna sidan: %w", err)
	}

	var text string
	if err := b.run(ctx, actionTimeout, chromedp.Evaluate(`document.body ? document.body.innerText : ""`, &text)); err != nil {
		return "", fmt.Errorf("kunde inte läsa sidans text: %w", err)
	}

	return strings.TrimSpace(text), nil
}

// jsString sätter in en sträng i JavaScript-kod.
func jsString(value string) string {
	replacer := strings.NewReplacer("\\", "\\\\", "\"", "\\\"", "'", "\\'", "\n", "\\n")
	return "\"" + replacer.Replace(value) + "\""
}
