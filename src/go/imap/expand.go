package imap

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"mime"
	"mime/multipart"
	"net/mail"
	"path"
	"strings"

	"github.com/emersion/go-imap"

	"mailagent/rules"
)

// maxExpansionDepth begränsar hur djupt .eml-filer i .eml-filer expanderas.
// Tre nivåer räcker för att fånga vidarebefordrade mejl i mejl i mejl, utan
// att en cyklisk bilaga kan sprida sig obegränsat.
const maxExpansionDepth = 3

// expandedMarkerHeader markerar ett mejl som är en kopia av en bifogad .eml.
// Värdet är UID:et på moderposten - så vet vi vilken bilaga kopian kommer
// ifrån och inte expanderar samma bilaga två gånger.
const expandedMarkerHeader = "X-Pappa-Expanded-From"

// attachedMessage är ett mejl som hittats som bilaga i ett annat mejl.
type attachedMessage struct {
	// name är bilagans filnamn, t.ex. "forward.eml".
	name string
	// raw är bilagans råa RFC 822-innehåll.
	raw []byte
}

// ExpandedMessage är ett mejl som expanderats ur en bifogad .eml-fil.
type ExpandedMessage struct {
	// Name är filnamnet på bilagan.
	Name string

	// Raw är bilagans råa innehåll - ett komplett mejl. Det behövs när
	// bilagan ska läggas in i brevlådan som ett eget mejl.
	Raw []byte

	// Email är det parsade mejlet.
	Email *rules.EmailContext
}

// ExpandAttachedMessages hittar de .eml-filer som är bifogade till ett mejl
// och returnerar dem som egna mejl.
//
// Ett mejl kan bära ett helt annat mejl som bilaga - ett vidarebefordrat
// mejl som sparats som "forward.eml", till exempel. Sådana bilagor är mejl i
// sig själva och expanderas här till egna poster, så att de syns i listan
// precis som de mejl de kommer från.
//
// Returnerade mejl har ingen egen UID (de finns inte i brevlådan), men
// bär ParentUID, Depth och AttachmentName så att anroparen kan visa var de
// kom ifrån.
func ExpandAttachedMessages(raw []byte) []*rules.EmailContext {
	messages := ExpandAttached(raw)
	emails := make([]*rules.EmailContext, 0, len(messages))
	for _, message := range messages {
		emails = append(emails, message.Email)
	}
	return emails
}

// ExpandAttached hittar de bifogade .eml-filerna och returnerar dem både
// som parsade mejl och med sitt råa innehåll.
func ExpandAttached(raw []byte) []ExpandedMessage {
	return expandAttached(raw, 1)
}

// expandAttached expanderar bilagor på djupet depth. Ett mejl på djupet 0
// är ett riktigt mejl, djupet 1 är en bilaga till ett riktigt mejl.
func expandAttached(raw []byte, depth int) []ExpandedMessage {
	if depth > maxExpansionDepth {
		return nil
	}

	attached := collectAttachedMessages(raw)
	expanded := make([]ExpandedMessage, 0, len(attached))

	for _, att := range attached {
		email, err := parseAttachedMessage(att.raw)
		if err != nil {
			continue
		}
		email.AttachmentName = att.name
		email.Depth = depth
		email.FromAttachment = true
		email.Attached = expandAttachedMessages(att.raw, depth+1)
		expanded = append(expanded, ExpandedMessage{
			Name:  att.name,
			Raw:   att.raw,
			Email: email,
		})
	}

	return expanded
}

// expandAttachedMessages expanderar bilagor och returnerar bara de parsade
// mejlen.
func expandAttachedMessages(raw []byte, depth int) []*rules.EmailContext {
	expanded := expandAttached(raw, depth)
	emails := make([]*rules.EmailContext, 0, len(expanded))
	for _, message := range expanded {
		emails = append(emails, message.Email)
	}
	return emails
}

// addHeader sätter en extra rubrik i ett rått mejl. Rubriken läggs sist i
// rubrikblocket, så att till exempel en mbox-"From "-rad behåller sin plats.
func addHeader(raw []byte, name, value string) []byte {
	header := fmt.Sprintf("%s: %s\r\n", name, value)

	if idx := bytes.Index(raw, []byte("\r\n\r\n")); idx >= 0 {
		out := make([]byte, 0, len(raw)+len(header))
		out = append(out, raw[:idx+2]...)
		out = append(out, header...)
		out = append(out, raw[idx+2:]...)
		return out
	}

	out := make([]byte, 0, len(raw)+len(header))
	out = append(out, header...)
	out = append(out, raw...)
	return out
}

// collectAttachedMessages går igenom ett rått mejl och samlar de delar som
// är ett komplett mejl i sig självt: message/rfc822-delar och bilagor med
// filnamnet .eml.
func collectAttachedMessages(raw []byte) []attachedMessage {
	msg, err := mail.ReadMessage(bytes.NewReader(raw))
	if err != nil {
		return nil
	}

	body, err := io.ReadAll(msg.Body)
	if err != nil {
		return nil
	}

	return collectAttachedParts(msg.Header, body)
}

// collectAttachedParts går igenom MIME-delen av ett mejl. Multipart-delar
// recursas, så att en .eml hittas oavsett hur djupt den ligger.
func collectAttachedParts(header mail.Header, body []byte) []attachedMessage {
	contentType := header.Get("Content-Type")
	mediaType, params, _ := mime.ParseMediaType(contentType)

	if strings.HasPrefix(mediaType, "multipart/") {
		boundary := params["boundary"]
		if boundary == "" {
			return nil
		}

		var found []attachedMessage
		reader := multipart.NewReader(bytes.NewReader(body), boundary)
		for {
			part, err := reader.NextPart()
			if err != nil {
				break
			}
			content, err := io.ReadAll(part)
			part.Close()
			if err != nil {
				continue
			}
			found = append(found, collectAttachedParts(mail.Header(part.Header), content)...)
		}
		return found
	}

	name := attachmentName(header)
	encoding := header.Get("Content-Transfer-Encoding")

	if mediaType == "message/rfc822" {
		if name == "" {
			name = "message.eml"
		}
		return []attachedMessage{{name: name, raw: decodeTransferEncoding(body, encoding)}}
	}

	if strings.EqualFold(path.Ext(name), ".eml") {
		return []attachedMessage{{name: name, raw: decodeTransferEncoding(body, encoding)}}
	}

	return nil
}

// attachmentName hämtar filnamnet på en bilaga, antingen från
// Content-Disposition eller från Content-Type.
func attachmentName(header mail.Header) string {
	if _, params, err := mime.ParseMediaType(header.Get("Content-Disposition")); err == nil {
		if name := params["filename"]; name != "" {
			return name
		}
	}
	if _, params, err := mime.ParseMediaType(header.Get("Content-Type")); err == nil {
		return params["name"]
	}
	return ""
}

// parseAttachedMessage gör om ett rått .eml till ett mejl.
func parseAttachedMessage(raw []byte) (*rules.EmailContext, error) {
	msg, err := mail.ReadMessage(bytes.NewReader(raw))
	if err != nil {
		return nil, fmt.Errorf("kunde inte läsa det bifogade mejlet: %w", err)
	}

	email := &rules.EmailContext{
		Subject: decodeMIMEHeader(msg.Header.Get("Subject")),
		From:    formatAddressList(msg.Header.Get("From")),
		To:      formatAddressList(msg.Header.Get("To")),
		Body:    decodeMessageBody(raw),
	}

	if date, err := mail.ParseDate(msg.Header.Get("Date")); err == nil {
		email.Date = date
	}

	return email, nil
}

// decodeMIMEHeader avkodar krypterade rubriker ("=?UTF-8?Q?...").
func decodeMIMEHeader(value string) string {
	decoded, err := (&mime.WordDecoder{}).DecodeHeader(value)
	if err != nil {
		return value
	}
	return decoded
}

// formatAddressList gör om en adressrubrik till "Namn <adress>".
func formatAddressList(value string) string {
	addresses, err := mail.ParseAddressList(value)
	if err != nil || len(addresses) == 0 {
		return strings.TrimSpace(value)
	}

	formatted := make([]string, 0, len(addresses))
	for _, address := range addresses {
		if address.Name != "" {
			formatted = append(formatted, fmt.Sprintf("%s <%s>", address.Name, address.Address))
			continue
		}
		formatted = append(formatted, address.Address)
	}

	return strings.Join(formatted, ", ")
}

// copyKey ger en nyckel som identifierar innehållet i ett mejl.
//
// Den används för att se om en bifogad .eml redan har lagts in i mappen -
// samma bilaga ska inte läggas in två gånger. Nyckeln byggs av avsändare,
// ämne och brödtext, så att den kopior som servern har formaterat om
// fortfarande matchar originalet.
func copyKey(raw []byte) string {
	text := strings.ReplaceAll(string(raw), "\r\n", "\n")

	header, body, _ := strings.Cut(text, "\n\n")

	subject := ""
	from := ""
	for _, line := range strings.Split(header, "\n") {
		name, value, found := strings.Cut(line, ":")
		if !found {
			continue
		}
		switch strings.ToLower(strings.TrimSpace(name)) {
		case "subject":
			subject = strings.TrimSpace(value)
		case "from":
			from = strings.TrimSpace(value)
		}
	}

	sum := sha256.Sum256([]byte(strings.TrimSpace(body)))

	return strings.ToLower(subject) + "|" + strings.ToLower(from) + "|" + hex.EncodeToString(sum[:])
}

// rawSubject returnerar ämnet i ett rått mejl, som det står i rubriken -
// utan MIME-avkodning. Det används för att jämföra ett mejl med en kopia
// som ligger i brevlådan.
func rawSubject(raw []byte) string {
	text := strings.ReplaceAll(string(raw), "\r\n", "\n")

	header, _, _ := strings.Cut(text, "\n\n")

	subject := ""
	found := false
	for _, line := range strings.Split(header, "\n") {
		if found {
			// En fortsättningsrad av en vikad rubrik.
			if line != "" && (line[0] == ' ' || line[0] == '\t') {
				subject += strings.TrimSpace(line)
				continue
			}
			break
		}

		name, value, ok := strings.Cut(line, ":")
		if ok && strings.EqualFold(strings.TrimSpace(name), "subject") {
			subject = strings.TrimSpace(value)
			found = true
		}
	}

	return subject
}

// subjectKey normaliserar ett ämne för jämförelse - whitespace tas bort och
// versaler och småbokstaver likställs, så att vikade rubriker matchar.
func subjectKey(subject string) string {
	return strings.ToLower(strings.Join(strings.Fields(subject), ""))
}

// hasEmlAttachment svarar på om ett brevstruktur innehåller en .eml-fil.
// Används för att slippa hämta hela mejlet när det inte finns någon bilaga
// att expandera.
func hasEmlAttachment(bs *imap.BodyStructure) bool {
	if bs == nil {
		return false
	}

	if strings.EqualFold(bs.MIMEType, "message") && strings.EqualFold(bs.MIMESubType, "rfc822") {
		return true
	}

	name := bs.Params["name"]
	if name == "" {
		name = bs.DispositionParams["filename"]
	}
	if strings.EqualFold(path.Ext(name), ".eml") {
		return true
	}

	for _, part := range bs.Parts {
		if hasEmlAttachment(part) {
			return true
		}
	}

	return false
}
