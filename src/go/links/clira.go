package links

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"time"
)

// cliraAPIURL bygger API-anropet som ger meddelandena i en konversation.
//
// Länken i mejlet pekar på en upphandling ("/upphandling/{id}/meddelanden").
// API:t ger samma meddelanden i ren form - renare än att tolka sidans HTML.
//
// Det är konversationens id i chat-parametern som API:t vill ha (samma
// anrop som Cliras webbsida gör). Sökvägens upphandlings-id svarar 404 och
// används bara som reserv för äldre länkar utan chat-parameter.
func cliraAPIURL(rawURL string) (string, bool) {
	u, err := url.Parse(rawURL)
	if err != nil {
		return "", false
	}

	if !strings.Contains(strings.ToLower(u.Hostname()), "clira.io") {
		return "", false
	}

	if chat := u.Query().Get("chat"); chat != "" {
		return "https://api.clira.io/api/chats/" + url.PathEscape(chat) + "/messages?per_page=30", true
	}

	segments := strings.Split(strings.Trim(u.Path, "/"), "/")
	for i, segment := range segments {
		if segment != "upphandling" || i+1 >= len(segments) {
			continue
		}

		id := segments[i+1]
		if id == "" {
			break
		}

		return "https://api.clira.io/api/chats/" + url.PathEscape(id) + "/messages?per_page=30", true
	}

	return "", false
}

// cliraMessages är API:s svar på meddelandena i en konversation.
type cliraMessages struct {
	Data []struct {
		Message   string `json:"message"`
		CreatedAt string `json:"created_at"`
		User      struct {
			Name         string `json:"name"`
			Organization struct {
				Name string `json:"name"`
			} `json:"organization"`
		} `json:"user"`
	} `json:"data"`
}

// cliraMessages hämtar och formaterar meddelandena i en konversation.
func (f *Fetcher) cliraMessages(ctx context.Context, session *session, apiURL string) (string, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, apiURL, nil)
	if err != nil {
		return "", err
	}

	req.Header.Set("Accept", "application/json")
	req.Header.Set("Referer", "https://esource.clira.io/")
	req.Header.Set("Origin", "https://esource.clira.io")
	if session != nil {
		req.Header.Set("Cookie", cookieHeader(session.cookies))
		if session.xsrf != "" {
			req.Header.Set("X-XSRF-TOKEN", session.xsrf)
		}
	}

	client := &http.Client{Timeout: 30 * time.Second}

	resp, err := client.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return "", err
	}

	if resp.StatusCode == http.StatusUnauthorized {
		return "", fmt.Errorf("sessionen har gått ut")
	}
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("API:t svarade %d", resp.StatusCode)
	}

	return formatCliraMessages(body)
}

// formatCliraMessages gör om API-svaret till läsbar text.
func formatCliraMessages(body []byte) (string, error) {
	var messages cliraMessages
	if err := json.Unmarshal(body, &messages); err != nil {
		return "", fmt.Errorf("kunde inte tolka API-svaret: %w", err)
	}

	if len(messages.Data) == 0 {
		return "", fmt.Errorf("konversationen innehåller inga meddelanden")
	}

	var sb strings.Builder
	for _, message := range messages.Data {
		text := htmlToText(message.Message)
		if text == "" {
			continue
		}

		author := message.User.Name
		if org := message.User.Organization.Name; org != "" {
			author = fmt.Sprintf("%s (%s)", author, org)
		}
		if author == "" {
			author = "Okänd avsändare"
		}

		if sb.Len() > 0 {
			sb.WriteString("\n\n")
		}
		sb.WriteString(author)
		sb.WriteString(":\n")
		sb.WriteString(text)
	}

	if sb.Len() == 0 {
		return "", fmt.Errorf("konversationen innehåller inga meddelanden")
	}

	return sb.String(), nil
}

// cookieHeader bygger en Cookie-header av cookie-värdena.
func cookieHeader(cookies map[string]string) string {
	parts := make([]string, 0, len(cookies))
	for name, value := range cookies {
		parts = append(parts, name+"="+value)
	}
	return strings.Join(parts, "; ")
}

// htmlTagPattern matchar HTML-taggar.
var htmlTagPattern = regexp.MustCompile(`<[^>]+>`)

// htmlToText gör om HTML till ren text.
//
// Rubriker, stycken och listor blir nya rader - annars flyter ihop sig
// meddelandena till en lång sträng.
func htmlToText(html string) string {
	if html == "" {
		return ""
	}

	replacer := strings.NewReplacer(
		"<br/>", "\n",
		"<br />", "\n",
		"<br>", "\n",
		"</p>", "\n\n",
		"</li>", "\n",
		"</h1>", "\n\n",
		"</h2>", "\n\n",
		"</h3>", "\n\n",
		"</h4>", "\n\n",
		"</div>", "\n",
	)

	text := replacer.Replace(html)
	text = htmlTagPattern.ReplaceAllString(text, " ")
	text = decodeEntities(text)

	// Radbrytningar och blankstånd normaliseras - men tomma rader behålls
	// så stycken skiljs åt.
	lines := strings.Split(text, "\n")
	cleaned := make([]string, 0, len(lines))
	for _, line := range lines {
		cleaned = append(cleaned, strings.TrimSpace(line))
	}

	out := strings.Join(cleaned, "\n")
	for strings.Contains(out, "\n\n\n") {
		out = strings.ReplaceAll(out, "\n\n\n", "\n\n")
	}

	return strings.TrimSpace(out)
}

// entityPattern matchar HTML-entiteter som &amp; och &#39;.
var entityPattern = regexp.MustCompile(`&(#?[a-zA-Z0-9]+);`)

// decodeEntities gör om HTML-entiteter till vanliga tecken.
func decodeEntities(text string) string {
	return entityPattern.ReplaceAllStringFunc(text, func(match string) string {
		body := strings.Trim(match, "&;")
		if strings.HasPrefix(body, "#") {
			number := 0
			if len(body) > 1 && (body[1] == 'x' || body[1] == 'X') {
				if _, err := fmt.Sscanf(body[2:], "%x", &number); err != nil {
					return match
				}
			} else {
				if _, err := fmt.Sscanf(body[1:], "%d", &number); err != nil {
					return match
				}
			}
			if number > 0 && number < 0x110000 {
				return string(rune(number))
			}
			return match
		}

		switch strings.ToLower(body) {
		case "amp":
			return "&"
		case "lt":
			return "<"
		case "gt":
			return ">"
		case "quot":
			return "\""
		case "apos", "nbsp":
			return " "
		}
		return match
	})
}
