package imap

import (
	"encoding/base64"
	"strings"
	"testing"

	"github.com/emersion/go-imap"

	"mailagent/rules"
)

// buildEml builds a complete mail that can be attached as an .eml file.
func buildEml(from, to, subject, body string) string {
	return "From: " + from + "\r\n" +
		"To: " + to + "\r\n" +
		"Subject: " + subject + "\r\n" +
		"Date: Mon, 16 Nov 2026 10:00:00 +0100\r\n" +
		"Content-Type: text/plain; charset=UTF-8\r\n" +
		"\r\n" +
		body + "\r\n"
}

// buildMailWithEmlAttachment builds a mail with an .eml file attached.
func buildMailWithEmlAttachment(subject, filename, attachment string) string {
	encoded := base64.StdEncoding.EncodeToString([]byte(attachment))
	lines := strings.Split(encoded, "\n")
	var encodedBody strings.Builder
	for i, line := range lines {
		if i > 0 {
			encodedBody.WriteString("\r\n")
		}
		encodedBody.WriteString(line)
	}

	return "From: Avsändare <avsandare@example.se>\r\n" +
		"To: Simon <simon@example.se>\r\n" +
		"Subject: " + subject + "\r\n" +
		"Date: Mon, 16 Nov 2026 12:00:00 +0100\r\n" +
		"MIME-Version: 1.0\r\n" +
		"Content-Type: multipart/mixed; boundary=\"OUTER\"\r\n" +
		"\r\n" +
		"--OUTER\r\n" +
		"Content-Type: text/plain; charset=UTF-8\r\n" +
		"\r\n" +
		"Se här kommer det bifogade mejlet.\r\n" +
		"--OUTER\r\n" +
		"Content-Type: application/octet-stream; name=\"" + filename + "\"\r\n" +
		"Content-Disposition: attachment; filename=\"" + filename + "\"\r\n" +
		"Content-Transfer-Encoding: base64\r\n" +
		"\r\n" +
		encodedBody.String() + "\r\n" +
		"--OUTER--\r\n"
}

func TestExpandAttachedMessagesFindsEmlAttachment(t *testing.T) {
	raw := []byte(buildMailWithEmlAttachment(
		"Här är det bifogade mejlet",
		"forward.eml",
		buildEml("Kund <kund@example.se>", "support@example.se", "Re: Supportärende", "Hej! Jag behöver hjälp."),
	))

	expanded := ExpandAttachedMessages(raw)
	if len(expanded) != 1 {
		t.Fatalf("got %d expanded emails, want 1", len(expanded))
	}

	got := expanded[0]
	if got.Subject != "Re: Supportärende" {
		t.Errorf("subject: got %q, want %q", got.Subject, "Re: Supportärende")
	}
	if got.From != "Kund <kund@example.se>" {
		t.Errorf("from: got %q, want %q", got.From, "Kund <kund@example.se>")
	}
	if !strings.Contains(got.Body, "Jag behöver hjälp") {
		t.Errorf("body: got %q", got.Body)
	}
	if got.AttachmentName != "forward.eml" {
		t.Errorf("attachment name: got %q, want %q", got.AttachmentName, "forward.eml")
	}
	if got.Depth != 1 {
		t.Errorf("depth: got %d, want 1", got.Depth)
	}
	if !got.FromAttachment {
		t.Error("FromAttachment should be true for an expanded email")
	}
	if got.Date.IsZero() {
		t.Error("date should be parsed from the Date header")
	}
}

func TestExpandAttachedMessagesFindsRfc822Part(t *testing.T) {
	raw := []byte("From: Avsändare <avsandare@example.se>\r\n" +
		"To: Simon <simon@example.se>\r\n" +
		"Subject: Vidarebefordrat\r\n" +
		"Date: Mon, 16 Nov 2026 12:00:00 +0100\r\n" +
		"MIME-Version: 1.0\r\n" +
		"Content-Type: multipart/mixed; boundary=\"OUTER\"\r\n" +
		"\r\n" +
		"--OUTER\r\n" +
		"Content-Type: text/plain; charset=UTF-8\r\n" +
		"\r\n" +
		"Vidarebefordrat nedan.\r\n" +
		"--OUTER\r\n" +
		"Content-Type: message/rfc822\r\n" +
		"\r\n" +
		strings.ReplaceAll(buildEml("Kund <kund@example.se>", "support@example.se", "Originalt mejl", "Hej!"), "\r\n", "\r\n") +
		"--OUTER--\r\n")

	expanded := ExpandAttachedMessages(raw)
	if len(expanded) != 1 {
		t.Fatalf("got %d expanded emails, want 1", len(expanded))
	}
	if expanded[0].Subject != "Originalt mejl" {
		t.Errorf("subject: got %q, want %q", expanded[0].Subject, "Originalt mejl")
	}
	if !strings.Contains(expanded[0].Body, "Hej!") {
		t.Errorf("body: got %q", expanded[0].Body)
	}
}

func TestExpandAttachedMessagesFindsEmlInsideAlternativePart(t *testing.T) {
	// Bilagan ligger i en multipart/alternative inuti en multipart/mixed.
	raw := []byte("From: Avsändare <avsandare@example.se>\r\n" +
		"Subject: Nestad\r\n" +
		"MIME-Version: 1.0\r\n" +
		"Content-Type: multipart/mixed; boundary=\"OUTER\"\r\n" +
		"\r\n" +
		"--OUTER\r\n" +
		"Content-Type: multipart/alternative; boundary=\"INNER\"\r\n" +
		"\r\n" +
		"--INNER\r\n" +
		"Content-Type: text/plain; charset=UTF-8\r\n" +
		"\r\n" +
		"Text\r\n" +
		"--INNER\r\n" +
		"Content-Type: application/octet-stream; name=\"nested.eml\"\r\n" +
		"Content-Disposition: attachment; filename=\"nested.eml\"\r\n" +
		"Content-Transfer-Encoding: base64\r\n" +
		"\r\n" +
		base64.StdEncoding.EncodeToString([]byte(buildEml("A <a@example.se>", "b@example.se", "Nästad mejl", "Inne i ett mejl."))) + "\r\n" +
		"--INNER--\r\n" +
		"--OUTER--\r\n")

	expanded := ExpandAttachedMessages(raw)
	if len(expanded) != 1 {
		t.Fatalf("got %d expanded emails, want 1", len(expanded))
	}
	if expanded[0].Subject != "Nästad mejl" {
		t.Errorf("subject: got %q", expanded[0].Subject)
	}
}

func TestExpandAttachedMessagesExpandsNestedEml(t *testing.T) {
	deepest := buildEml("Inre <inre@example.se>", "mellan@example.se", "Innermost", "Längst in.")
	inner := buildMailWithEmlAttachment("Mellan", "mellan.eml", deepest)
	outer := buildMailWithEmlAttachment("Yttre", "ytter.eml", inner)

	expanded := ExpandAttachedMessages([]byte(outer))
	if len(expanded) != 1 {
		t.Fatalf("got %d expanded emails, want 1", len(expanded))
	}
	if expanded[0].Subject != "Mellan" {
		t.Errorf("subject: got %q, want %q", expanded[0].Subject, "Mellan")
	}
	if len(expanded[0].Attached) != 1 {
		t.Fatalf("got %d nested emails, want 1", len(expanded[0].Attached))
	}
	if expanded[0].Attached[0].Subject != "Innermost" {
		t.Errorf("nested subject: got %q", expanded[0].Attached[0].Subject)
	}
	if expanded[0].Attached[0].Depth != 2 {
		t.Errorf("nested depth: got %d, want 2", expanded[0].Attached[0].Depth)
	}
}

func TestExpandAttachedMessagesWithoutEml(t *testing.T) {
	raw := []byte(buildMailWithEmlAttachment("Vanligt mejl", "rapport.pdf", "%PDF-1.4"))
	if expanded := ExpandAttachedMessages(raw); len(expanded) != 0 {
		t.Fatalf("got %d expanded emails, want 0", len(expanded))
	}
}

func TestExpandAttachedMessagesPlainMail(t *testing.T) {
	raw := []byte(buildEml("A <a@example.se>", "b@example.se", "Hej", "Text"))
	if expanded := ExpandAttachedMessages(raw); len(expanded) != 0 {
		t.Fatalf("got %d expanded emails, want 0", len(expanded))
	}
}

func TestHasEmlAttachment(t *testing.T) {
	// Servrar rapporterar MIME-typer i olika casing - båda ska hittas.
	message := &imap.BodyStructure{
		MIMEType:    "message",
		MIMESubType: "rfc822",
	}
	if !hasEmlAttachment(message) {
		t.Error("a message/rfc822 part should be detected as an .eml attachment")
	}

	upper := &imap.BodyStructure{
		MIMEType:    "MESSAGE",
		MIMESubType: "RFC822",
	}
	if !hasEmlAttachment(upper) {
		t.Error("a MESSAGE/RFC822 part should be detected as an .eml attachment")
	}

	named := &imap.BodyStructure{
		MIMEType:          "application",
		MIMESubType:       "octet-stream",
		Disposition:       "attachment",
		DispositionParams: map[string]string{"filename": "forward.eml"},
	}
	if !hasEmlAttachment(named) {
		t.Error("an attachment named .eml should be detected")
	}

	plain := &imap.BodyStructure{
		MIMEType:    "text",
		MIMESubType: "plain",
	}
	if hasEmlAttachment(plain) {
		t.Error("a plain text part is not an .eml attachment")
	}
}

func TestAddHeader(t *testing.T) {
	raw := []byte("From: a@example.se\r\nSubject: Hej\r\n\r\nBrödtext\r\n")
	got := string(addHeader(raw, "X-Pappa-Expanded-From", "43"))

	want := "From: a@example.se\r\nSubject: Hej\r\nX-Pappa-Expanded-From: 43\r\n\r\nBrödtext\r\n"
	if got != want {
		t.Fatalf("got %q, want %q", got, want)
	}
}

func TestAddHeaderWithoutHeaderBlock(t *testing.T) {
	raw := []byte("Brödtext utan rubriker")
	got := string(addHeader(raw, "X-Pappa-Expanded-From", "43"))

	if !strings.HasPrefix(got, "X-Pappa-Expanded-From: 43\r\n") {
		t.Fatalf("got %q", got)
	}
	if !strings.HasSuffix(got, "Brödtext utan rubriker") {
		t.Fatalf("got %q", got)
	}
}

func TestExpandAttachedKeepsRawContent(t *testing.T) {
	inner := buildEml("Kund <kund@example.se>", "support@example.se", "Supportärende", "Hej!")
	raw := []byte(buildMailWithEmlAttachment("Bifogat", "forward.eml", inner))

	expanded := ExpandAttached(raw)
	if len(expanded) != 1 {
		t.Fatalf("got %d expanded messages, want 1", len(expanded))
	}
	if expanded[0].Name != "forward.eml" {
		t.Errorf("name: got %q", expanded[0].Name)
	}
	if !strings.Contains(string(expanded[0].Raw), "Subject: Supportärende") {
		t.Errorf("raw content should be the attached mail, got %q", string(expanded[0].Raw))
	}
	if expanded[0].Email.Subject != "Supportärende" {
		t.Errorf("subject: got %q", expanded[0].Email.Subject)
	}
}

func TestDecodeMIMEHeader(t *testing.T) {
	got := decodeMIMEHeader("=?UTF-8?Q?V=C3=A4lkommen?=")
	if got != "Välkommen" {
		t.Fatalf("got %q, want %q", got, "Välkommen")
	}
}

func TestFormatAddressList(t *testing.T) {
	got := formatAddressList("=?UTF-8?Q?Kund_Blom?= <kund@example.se>")
	if got != "Kund Blom <kund@example.se>" {
		t.Fatalf("got %q", got)
	}
}

// TestWithoutArchivedRemovesArchivedParent kontrollerar att en moderpost
// som arkiverats efter att bilagorna expanderats inte syns i listan - de
// extraherade mejlen ska syns som vanliga mejl i stället.
func TestWithoutArchivedRemovesArchivedParent(t *testing.T) {
	emails := []*rules.EmailContext{
		{UID: 43},
		{UID: 44},
		{UID: 59},
	}

	kept := withoutArchived(emails, map[uint32]bool{43: true, 59: true})

	if len(kept) != 1 {
		t.Fatalf("got %d emails, want 1", len(kept))
	}
	if kept[0].UID != 44 {
		t.Fatalf("got UID %d, want 44", kept[0].UID)
	}
}

// TestWithoutArchivedKeepsEverythingWithoutArchived kontrollerar att listan
// är oförändrad när inget har arkiverats.
func TestWithoutArchivedKeepsEverythingWithoutArchived(t *testing.T) {
	emails := []*rules.EmailContext{{UID: 1}, {UID: 2}}

	kept := withoutArchived(emails, map[uint32]bool{})

	if len(kept) != 2 {
		t.Fatalf("got %d emails, want 2", len(kept))
	}
}

// TestCopyKeyIgnoresMarkerHeader kontrollerar att en kopia av ett mejl
// får samma nyckel som originalet - kopian har ju en extra rubrik.
func TestCopyKeyIgnoresMarkerHeader(t *testing.T) {
	original := buildEml("Kund <kund@example.se>", "support@example.se", "Supportärende", "Hej!")
	copy := addHeader([]byte(original), expandedMarkerHeader, "43")

	if copyKey([]byte(original)) != copyKey(copy) {
		t.Fatal("kopian ska ha samma nyckel som originalet")
	}
}

// TestCopyKeySeparatesDifferentEmails kontrollerar att två olika mejl får
// olika nycklar.
func TestCopyKeySeparatesDifferentEmails(t *testing.T) {
	first := buildEml("Kund <kund@example.se>", "support@example.se", "Supportärende", "Hej!")
	second := buildEml("Kund <kund@example.se>", "support@example.se", "Supportärende", "Hej hej!")

	if copyKey([]byte(first)) == copyKey([]byte(second)) {
		t.Fatal("olika mejl ska ha olika nycklar")
	}
}
