package imap

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"mime"
	"net/textproto"
	"strconv"
	"strings"
	"time"

	"github.com/emersion/go-imap"
	imapclient "github.com/emersion/go-imap/client"
	"golang.org/x/text/encoding/charmap"
	"golang.org/x/text/unicode/norm"

	"mailagent/config"
	"mailagent/rules"
	"mailagent/sasl"
)

// Client wraps the IMAP connection
type Client struct {
	cfg  *config.MailAccount
	conn *imapclient.Client
}

// NewClient creates a new IMAP client
func NewClient(cfg *config.MailAccount) (*Client, error) {
	return &Client{
		cfg: cfg,
	}, nil
}

// GetAccount returns the mail account configuration
func (c *Client) GetAccount() *config.MailAccount {
	return c.cfg
}

// IsLoggedIn reports whether the connection is still authenticated, so it can
// be reused without logging in again. A server that closes an idle connection
// with BYE leaves the go-imap client in LogoutState while the TCP connection
// stays in our cache - that session must be replaced, not reused.
func (c *Client) IsLoggedIn() bool {
	if c == nil || c.conn == nil {
		return false
	}
	state := c.conn.State()
	return state == imap.AuthenticatedState || state == imap.SelectedState
}

// Connect establishes the IMAP connection
func (c *Client) Connect(password string) error {
	var err error
	addr := fmt.Sprintf("%s:%d", c.cfg.Server, c.cfg.Port)

	// Connect with TLS
	c.conn, err = imapclient.DialTLS(addr, nil)
	if err != nil {
		return fmt.Errorf("failed to connect to %s with TLS: %w", addr, err)
	}

	if c.cfg.UseOAuth2 {
		if err := c.authenticateXOAuth2(password); err != nil {
			c.conn.Close()
			return fmt.Errorf("OAuth2 authentication failed: %w", err)
		}
		return nil
	}

	// one.com/Dovecot uses regular LOGIN authentication.
	if err := c.conn.Login(c.cfg.Username, password); err != nil {
		c.conn.Close()
		return fmt.Errorf("login failed: %w", err)
	}
	return nil
}

// authenticateXOAuth2 authenticates using the raw XOAUTH2 SASL mechanism.
// The access token belongs to Username; SharedMailbox is the mailbox being
// accessed and is therefore used as the XOAUTH2 user identity.
func (c *Client) authenticateXOAuth2(accessToken string) error {
	authUser := c.cfg.Username
	if c.cfg.SharedMailbox != "" {
		authUser = c.cfg.SharedMailbox
	}
	return c.conn.Authenticate(sasl.NewClient(authUser, accessToken))
}

// Close closes the IMAP connection. It is safe to call on a client that never
// connected.
//
// Note that go-imap's Close() only closes the selected mailbox, so the TCP
// connection is terminated with Terminate().
func (c *Client) Close() error {
	if c.conn == nil {
		return nil
	}
	_ = c.conn.Close()
	return c.conn.Terminate()
}

// ListFolders returns all available folders
func (c *Client) ListFolders() ([]string, error) {
	mailboxes := make(chan *imap.MailboxInfo)
	done := make(chan error, 1)

	go func() {
		done <- c.conn.List("", "*", mailboxes)
	}()

	var folders []string
	for m := range mailboxes {
		// Return NFC so names are readable and stable for callers; the
		// server side form is restored in getFolderName.
		folders = append(folders, norm.NFC.String(m.Name))
	}

	if err := <-done; err != nil {
		return nil, err
	}

	return folders, nil
}

// CountEmails returns the total number of emails and unread count in a folder
func (c *Client) CountEmails(folder string) (total int64, unread int64, err error) {
	actualFolder := c.getFolderName(folder)

	// Select the folder to get status
	_, err = c.conn.Select(actualFolder, false)
	if err != nil {
		return 0, 0, fmt.Errorf("failed to select folder: %w", err)
	}

	mbox := c.conn.Mailbox()
	return int64(mbox.Messages), int64(mbox.Unseen), nil
}

// getFolderName returns the IMAP folder name. A shared mailbox is selected
// through the XOAUTH2 identity, not by prefixing the folder name.
// On one.com, all folders live under INBOX.* namespace.
//
// Folder names are normalised to NFD before they are sent to the server.
// one.com stores mailbox names in decomposed form (A + U+030A instead of
// U+00C5), so an NFC name is not found by the server. Normalising here makes
// callers independent of which form they hold the name in.
func (c *Client) getFolderName(folder string) string {
	// one.com uses INBOX.* namespace - if folder doesn't start with INBOX,
	// assume it's a top-level folder and prefix it
	if !strings.HasPrefix(folder, "INBOX") && c.cfg.Server == "imap.one.com" {
		folder = "INBOX." + folder
	}
	return norm.NFD.String(folder)
}

// ListEmails retrieves emails from a folder
func (c *Client) ListEmails(folder string, limit uint32) ([]*rules.EmailContext, error) {
	// Get the actual folder name (handles shared mailboxes)
	actualFolder := c.getFolderName(folder)

	// Select the folder
	_, err := c.conn.Select(actualFolder, false)
	if err != nil {
		return nil, fmt.Errorf("failed to select folder %s: %w", actualFolder, err)
	}

	mbox := c.conn.Mailbox()
	if mbox.Messages == 0 {
		return []*rules.EmailContext{}, nil
	}

	// Get sequence numbers for emails
	from := uint32(1)
	to := mbox.Messages
	if limit > 0 && to > limit {
		from = to - limit + 1
	}

	seqset := new(imap.SeqSet)
	seqset.AddRange(from, to)

	// Fetch email headers + UID
	items := []imap.FetchItem{
		imap.FetchEnvelope,
		imap.FetchBodyStructure,
		imap.FetchFlags,
		imap.FetchUid,
	}

	messages := make(chan *imap.Message)
	done := make(chan error, 1)

	go func() {
		done <- c.conn.Fetch(seqset, items, messages)
	}()

	var emails []*rules.EmailContext

	for msg := range messages {
		email := c.messageToEmailContext(msg)
		emails = append(emails, email)
	}

	if err := <-done; err != nil {
		return nil, fmt.Errorf("failed to fetch messages: %w", err)
	}

	return emails, nil
}

// ExpandResult är resultatet av att en mapp har expanderats.
type ExpandResult struct {
	// Emails är listan med de expanderade mejlen inlagda direkt under
	// sina moderposter.
	Emails []*rules.EmailContext

	// Appended är antalet mejl som lades in i mappen.
	Appended int

	// Failed är true om någon bilaga inte kunde läggas in. Då visas
	// bilagorna i listan i stället för att bli riktiga mejl.
	Failed bool

	// Archived är antalet moderposter som arkiverades efter att deras
	// bilagor har expanderats.
	Archived int

	// Copies mappar moderpostens UID till UID:er för de kopior av
	// bilagorna som nu ligger i mappen.
	Copies map[uint32][]uint32
}

// ExpandFolder expanderar de .eml-bilagor som ligger i en mapp.
//
// Varje bilaga läggs in som ett eget mejl i samma mapp, så att den blir ett
// riktigt mejl som kan analyseras, arkiveras och flyttas precis som andra
// mejl. Det är det som gör att "processa mejl" också går igenom de
// expanderade mejlen.
//
// En moderpost som redan har kopior i mappen expanderas inte igen - annars
// skulle samma bilaga läggas in varje gång listan hämtas. Kopiorna märks med
// X-Pappa-Expanded-From, som innehåller moderpostens UID.
//
// När alla bilagor har lagts in arkiveras moderposten. Den har då gjort sitt
// jobb - de extraherade mejlen ligger i mappen som vanliga mejl och kan
// analyseras, arkiveras och flyttas precis som andra mejl.
//
// Kan inte servern läggas in i (APPEND stängs av) visas bilagorna i listan
// i stället, som rader utan egen UID, och moderposten ligger kvar.
func (c *Client) ExpandFolder(folder string, emails []*rules.EmailContext) (*ExpandResult, error) {
	result := &ExpandResult{Emails: emails, Copies: make(map[uint32][]uint32)}

	rows := make(map[uint32][]*rules.EmailContext)
	archived := make(map[uint32]bool)

	for _, email := range emails {
		if email.FromAttachment || !email.HasEmlAttachment {
			continue
		}

		raw, err := c.fetchRaw(folder, email.UID)
		if err != nil {
			return result, err
		}
		if len(raw) == 0 {
			continue
		}

		expanded := ExpandAttached(raw)
		if len(expanded) == 0 {
			continue
		}

		copies, err := c.expandedCopyUIDs(folder, email.UID)
		if err != nil {
			return result, err
		}

		// Vilka av bilagorna finns redan i mappen? Jämför innehållet, så
		// att samma bilaga inte läggs in två gånger.
		missing, err := c.missingAttachments(folder, copies, expanded, emails, email.UID)
		if err != nil {
			return result, err
		}

		if len(missing) == 0 {
			// Alla bilagor är redan uttagna. Moderposten har inget kvar
			// att göra i mappen och arkiveras.
			if err := c.ArchiveEmail(folder, email.UID); err != nil {
				fmt.Printf("[imap] kunde inte arkivera moderposten UID %d: %v\n", email.UID, err)
				continue
			}
			archived[email.UID] = true
			result.Archived++
			continue
		}

		children := make([]*rules.EmailContext, 0, len(missing))
		failed := false
		for _, attachment := range missing {
			if err := c.appendExpanded(folder, email.UID, attachment); err != nil {
				fmt.Printf("[imap] kunde inte lägga in bilagan %s: %v\n", attachment.Name, err)
				result.Failed = true
				failed = true
				children = append(children, attachment.Email)
				continue
			}
			result.Appended++
		}

		rows[email.UID] = children

		if failed {
			// En bilaga kunde inte läggas in - moderposten ligger kvar,
			// så att bilagan inte försvinner.
			result.Copies[email.UID] = copies
			continue
		}

		// Bilagorna ligger nu i mappen som egna mejl - moderposten
		// arkiveras, så att listan visar de extraherade mejlen som
		// vanliga mejl.
		if err := c.ArchiveEmail(folder, email.UID); err != nil {
			fmt.Printf("[imap] kunde inte arkivera moderposten UID %d: %v\n", email.UID, err)
			continue
		}
		archived[email.UID] = true
		result.Archived++
	}

	result.Emails = withoutArchived(flattenExpanded(emails, rows), archived)
	return result, nil
}

// withoutArchived tar bort de mejl som arkiverats ur listan.
func withoutArchived(emails []*rules.EmailContext, archived map[uint32]bool) []*rules.EmailContext {
	if len(archived) == 0 {
		return emails
	}

	kept := make([]*rules.EmailContext, 0, len(emails))
	for _, email := range emails {
		if archived[email.UID] {
			continue
		}
		kept = append(kept, email)
	}
	return kept
}

// expandedCopyUIDs svarar på vilka kopior av ett expanderat mejl som
// redan ligger i mappen.
func (c *Client) expandedCopyUIDs(folder string, uid uint32) ([]uint32, error) {
	actualFolder := c.getFolderName(folder)

	if _, err := c.conn.Select(actualFolder, false); err != nil {
		return nil, fmt.Errorf("failed to select folder %s: %w", actualFolder, err)
	}

	criteria := &imap.SearchCriteria{
		Header: textproto.MIMEHeader{
			expandedMarkerHeader: []string{fmt.Sprintf("%d", uid)},
		},
	}

	uids, err := c.conn.UidSearch(criteria)
	if err != nil {
		return nil, fmt.Errorf("search failed: %w", err)
	}

	return uids, nil
}

// appendExpanded lägger en bifogad .eml in i mappen som ett eget mejl.
func (c *Client) appendExpanded(folder string, parentUID uint32, attachment ExpandedMessage) error {
	actualFolder := c.getFolderName(folder)

	// Kopian märks med moderpostens UID, så att samma bilaga inte läggs in
	// igen nästa gång mappen hämtas.
	raw := addHeader(attachment.Raw, expandedMarkerHeader, fmt.Sprintf("%d", parentUID))

	date := attachment.Email.Date
	if date.IsZero() {
		date = time.Now()
	}

	literal := &bytesLiteral{data: raw}
	if err := c.conn.Append(actualFolder, nil, date, literal); err != nil {
		return fmt.Errorf("append to %s failed: %w", actualFolder, err)
	}

	return nil
}

// fetchRaw hämtar ett helt mejl som byte-array.
func (c *Client) fetchRaw(folder string, uid uint32) ([]byte, error) {
	actualFolder := c.getFolderName(folder)

	if _, err := c.conn.Select(actualFolder, false); err != nil {
		return nil, fmt.Errorf("failed to select folder %s: %w", actualFolder, err)
	}

	uidSet := new(imap.SeqSet)
	uidSet.AddNum(uid)
	seqNums, err := c.conn.UidSearch(&imap.SearchCriteria{Uid: uidSet})
	if err != nil {
		return nil, fmt.Errorf("search failed: %w", err)
	}
	if len(seqNums) == 0 {
		return nil, fmt.Errorf("email with UID %d not found", uid)
	}

	seqSet := new(imap.SeqSet)
	seqSet.AddNum(seqNums[0])

	items := []imap.FetchItem{imap.FetchItem("BODY.PEEK[]")}

	messages := make(chan *imap.Message)
	done := make(chan error, 1)

	go func() {
		done <- c.conn.UidFetch(seqSet, items, messages)
	}()

	msg := <-messages
	if err := <-done; err != nil {
		return nil, fmt.Errorf("fetch failed: %w", err)
	}

	return literalBytes(msg, imap.FetchItem("BODY.PEEK[]")), nil
}

// missingAttachments returnerar de bifogade .eml som inte redan ligger i
// mappen.
//
// De kopior som redan finns jämförs med bilagorna på innehållet - en bilaga
// ska bara läggas in en gång, även om den redan har en kopia i mappen.
// Finns ingen markerad kopia jämförs bilagorna med övriga mejl i mappen på
// ämne och datum, så att en moderpost som flyttats inte ger dubbletter.
func (c *Client) missingAttachments(folder string, copies []uint32, expanded []ExpandedMessage, mailbox []*rules.EmailContext, parentUID uint32) ([]ExpandedMessage, error) {
	existing := map[string]int{}
	if len(copies) > 0 {
		raws, err := c.fetchRaws(folder, copies)
		if err != nil {
			return nil, err
		}
		for _, raw := range raws {
			existing[copyKey(raw)]++
		}
	}

	// Nycklar för de mejl som redan finns i mappen, som en sista möjlighet
	// att hitta en kopia.
	fallback := map[string]int{}
	for _, email := range mailbox {
		if email.UID == parentUID {
			continue
		}
		fallback[mailKey(email.Subject, email.Date)]++
	}

	missing := make([]ExpandedMessage, 0, len(expanded))

	for _, attachment := range expanded {
		key := copyKey(attachment.Raw)
		if existing[key] > 0 {
			existing[key]--
			continue
		}

		alt := mailKey(rawSubject(attachment.Raw), attachment.Email.Date)
		if fallback[alt] > 0 {
			fallback[alt]--
			continue
		}

		missing = append(missing, attachment)
	}

	return missing, nil
}

// mailKey ger en nyckel för ett mejl, baserad på ämne och datum.
//
// Ämnet avkodas först - servern returnerar ibland rubriken avkodad och
// ibland som den skrevs, och då ska de räknas som samma mejl.
func mailKey(subject string, date time.Time) string {
	return subjectKey(decodeMIMEHeader(subject)) + "|" + strconv.FormatInt(date.Unix(), 10)
}

// fetchRaws hämtar de råa mejlen för flera UID:er i ett svep.
func (c *Client) fetchRaws(folder string, uids []uint32) ([][]byte, error) {
	if len(uids) == 0 {
		return nil, nil
	}

	actualFolder := c.getFolderName(folder)

	if _, err := c.conn.Select(actualFolder, false); err != nil {
		return nil, fmt.Errorf("failed to select folder %s: %w", actualFolder, err)
	}

	uidSet := new(imap.SeqSet)
	for _, uid := range uids {
		uidSet.AddNum(uid)
	}

	seqNums, err := c.conn.UidSearch(&imap.SearchCriteria{Uid: uidSet})
	if err != nil {
		return nil, fmt.Errorf("search failed: %w", err)
	}
	if len(seqNums) == 0 {
		return nil, fmt.Errorf("no emails with UIDs %v found", uids)
	}

	seqSet := new(imap.SeqSet)
	for _, seq := range seqNums {
		seqSet.AddNum(seq)
	}

	items := []imap.FetchItem{imap.FetchItem("BODY.PEEK[]")}

	messages := make(chan *imap.Message)
	done := make(chan error, 1)

	go func() {
		done <- c.conn.UidFetch(seqSet, items, messages)
	}()

	var raws [][]byte
	for msg := range messages {
		raws = append(raws, literalBytes(msg, imap.FetchItem("BODY.PEEK[]")))
	}

	if err := <-done; err != nil {
		return nil, fmt.Errorf("fetch failed: %w", err)
	}

	return raws, nil
}

// bytesLiteral gör en byte-array till en IMAP-literal.
type bytesLiteral struct {
	data []byte
	read int
}

func (l *bytesLiteral) Len() int {
	return len(l.data)
}

func (l *bytesLiteral) Read(p []byte) (int, error) {
	if l.read >= len(l.data) {
		return 0, io.EOF
	}
	n := copy(p, l.data[l.read:])
	l.read += n
	return n, nil
}

// flattenExpanded lägger in de expanderade mejlen efter sitt moderpost i
// listan, så att de syns som egna mejl direkt under mejlet de kom från.
func flattenExpanded(emails []*rules.EmailContext, expanded map[uint32][]*rules.EmailContext) []*rules.EmailContext {
	if len(expanded) == 0 {
		return emails
	}

	result := make([]*rules.EmailContext, 0, len(emails))
	for _, email := range emails {
		result = append(result, email)
		attached := expanded[email.UID]
		email.Attached = attached
		result = appendExpanded(result, email.UID, attached)
	}

	return result
}

// appendExpanded lägger in de expanderade mejlen (och deras egna bilagor)
// i listan.
func appendExpanded(dst []*rules.EmailContext, parentUID uint32, attached []*rules.EmailContext) []*rules.EmailContext {
	for _, child := range attached {
		child.ParentUID = parentUID
		dst = append(dst, child)
		dst = appendExpanded(dst, parentUID, child.Attached)
	}
	return dst
}

// literalBytes läser ett hämtat brevpart som byte-array.
func literalBytes(msg *imap.Message, item imap.FetchItem) []byte {
	sectionName, err := imap.ParseBodySectionName(item)
	if err != nil {
		return nil
	}
	literal := msg.GetBody(sectionName)
	if literal == nil {
		return nil
	}
	buf := make([]byte, literal.Len())
	if _, err := io.ReadFull(literal, buf); err != nil {
		return nil
	}
	return buf
}

// ReadEmail retrieves full email content
func (c *Client) ReadEmail(folder string, uid uint32) (*rules.EmailContext, error) {
	// Get the actual folder name (handles shared mailboxes)
	actualFolder := c.getFolderName(folder)

	// Select folder
	_, err := c.conn.Select(actualFolder, false)
	if err != nil {
		return nil, fmt.Errorf("failed to select folder: %w", err)
	}

	// Search for the UID using UidSearch
	uidSet := new(imap.SeqSet)
	uidSet.AddNum(uid)
	seqNums, err := c.conn.UidSearch(&imap.SearchCriteria{
		Uid: uidSet,
	})
	if err != nil {
		return nil, fmt.Errorf("search failed: %w", err)
	}

	if len(seqNums) == 0 {
		return nil, fmt.Errorf("email with UID %d not found", uid)
	}

	// Fetch the message using UID
	seqSet := new(imap.SeqSet)
	seqSet.AddNum(seqNums[0])

	items := []imap.FetchItem{
		imap.FetchEnvelope,
		imap.FetchBodyStructure,
		imap.FetchFlags,
		imap.FetchItem("BODY.PEEK[]"),
	}

	messages := make(chan *imap.Message)
	done := make(chan error, 1)

	go func() {
		done <- c.conn.UidFetch(seqSet, items, messages)
	}()

	msg := <-messages
	if err := <-done; err != nil {
		return nil, fmt.Errorf("fetch failed: %w", err)
	}

	email := c.messageToEmailContext(msg)
	email.UID = uid
	email.Folder = folder

	// Brödtexten avkodas från hela meddelandet så att quoted-printable och
	// charset hanteras korrekt.
	if raw := literalBytes(msg, imap.FetchItem("BODY.PEEK[]")); len(raw) > 0 {
		if text, err := rawMessageText(bytes.NewReader(raw)); err == nil {
			email.Body = text
		}

		// Bifogade .eml-filer expanderas till egna mejl.
		email.Attached = ExpandAttachedMessages(raw)
	}

	return email, nil
}

// ArchiveEmail moves email to Archive folder
func (c *Client) ArchiveEmail(folder string, uid uint32) error {
	// Use INBOX.Archive for one.com (IMAP namespace), plain Archive for others
	archiveFolder := "Archive"
	if c.cfg.Server == "imap.one.com" {
		archiveFolder = "INBOX.Archive"
	}
	return c.MoveEmail(folder, archiveFolder, uid)
}

// MoveEmail moves an email to another folder. Creates destination if needed.
func (c *Client) MoveEmail(fromFolder, toFolder string, uid uint32) error {
	actualFromFolder := c.getFolderName(fromFolder)
	actualToFolder := c.getFolderName(toFolder)

	// Try to create destination folder if it doesn't exist
	if err := c.ensureFolderExists(actualToFolder); err != nil {
		// Log but continue
	}

	// Select source folder
	_, err := c.conn.Select(actualFromFolder, false)
	if err != nil {
		return fmt.Errorf("select source folder: %w", err)
	}

	// Build UID seqset and try UidMove directly
	uidSet := new(imap.SeqSet)
	uidSet.AddNum(uid)

	if err := c.conn.UidMove(uidSet, actualToFolder); err != nil {
		// Try UidCopy + Delete
		if copyErr := c.conn.UidCopy(uidSet, actualToFolder); copyErr != nil {
			return fmt.Errorf("move/copy email UID %d: %w (copy err: %v)", uid, err, copyErr)
		}
		// Mark deleted and expunge
		if storeErr := c.conn.UidStore(uidSet, imap.AddFlags, []interface{}{imap.DeletedFlag}, nil); storeErr != nil {
			return fmt.Errorf("mark deleted: %w", storeErr)
		}
		done := make(chan uint32)
		if expungeErr := c.conn.Expunge(done); expungeErr != nil {
			return fmt.Errorf("expunge: %w", expungeErr)
		}
	}

	return nil
}

// ensureFolderExists creates a folder if it doesn't already exist.
// Silently succeeds if the folder already exists.
func (c *Client) ensureFolderExists(folder string) error {
	// Just try to create it - IMAP servers return success or "already exists" error
	if err := c.conn.Create(folder); err != nil {
		// "ALREADYEXISTS" or similar means the folder is already there - that's fine
		return nil
	}
	return nil
}

// MarkAsRead marks an email as read
func (c *Client) MarkAsRead(folder string, uid uint32) error {
	actualFolder := c.getFolderName(folder)
	_, err := c.conn.Select(actualFolder, false)
	if err != nil {
		return err
	}

	// UidStore tolkar mängden som UIDs - Store tolkar den som
	// sekvensnummer, vilket skulle flagga fel mejl.
	uidSet := new(imap.SeqSet)
	uidSet.AddNum(uid)

	return c.conn.UidStore(uidSet, imap.AddFlags, []interface{}{imap.SeenFlag}, nil)
}

// MarkAsUnread marks an email as unread
func (c *Client) MarkAsUnread(folder string, uid uint32) error {
	actualFolder := c.getFolderName(folder)
	_, err := c.conn.Select(actualFolder, false)
	if err != nil {
		return err
	}

	// UidStore tolkar mängden som UIDs - Store tolkar den som
	// sekvensnummer, vilket skulle flagga fel mejl.
	uidSet := new(imap.SeqSet)
	uidSet.AddNum(uid)

	return c.conn.UidStore(uidSet, imap.RemoveFlags, []interface{}{imap.SeenFlag}, nil)
}

// WaitForNewEmails waits for new emails using IDLE
func (c *Client) WaitForNewEmails(ctx context.Context, folder string) error {
	actualFolder := c.getFolderName(folder)
	_, err := c.conn.Select(actualFolder, false)
	if err != nil {
		return err
	}

	// Create status channel for updates
	status := make(chan imapclient.Update, 10)
	c.conn.Updates = status

	// Start IDLE in a goroutine
	stop := make(chan struct{})
	idleErr := make(chan error, 1)
	go func() {
		idleErr <- c.conn.Idle(stop, nil)
	}()

	for {
		select {
		case <-ctx.Done():
			close(stop)
			return ctx.Err()
		case update := <-status:
			if _, ok := update.(*imapclient.MailboxUpdate); ok {
				// New emails available
				close(stop)
				return nil
			}
		case err := <-idleErr:
			if err != nil {
				return err
			}
			// Restart idle
			stop = make(chan struct{})
			go func() {
				idleErr <- c.conn.Idle(stop, nil)
			}()
		case <-time.After(2 * time.Minute):
			// Send NOOP to keep connection alive
			c.conn.Noop()
		}
	}
}

// Watch continuously monitors a folder for changes
func (c *Client) Watch(ctx context.Context, folder string, callback func([]*rules.EmailContext)) error {
	// Initial fetch
	emails, err := c.ListEmails(folder, 50)
	if err != nil {
		return err
	}
	callback(emails)

	// Create status channel for updates
	status := make(chan imapclient.Update, 10)
	c.conn.Updates = status

	// Start IDLE
	stop := make(chan struct{})
	idleErr := make(chan error, 1)
	go func() {
		idleErr <- c.conn.Idle(stop, nil)
	}()

	for {
		select {
		case <-ctx.Done():
			close(stop)
			return nil
		case update := <-status:
			if _, ok := update.(*imapclient.MailboxUpdate); ok {
				// New emails available - check for new emails
				emails, err := c.ListEmails(folder, 10)
				if err != nil {
					continue
				}
				if len(emails) > 0 {
					callback(emails)
				}
			}
		case err := <-idleErr:
			if err != nil {
				return err
			}
			// Restart idle
			stop = make(chan struct{})
			go func() {
				idleErr <- c.conn.Idle(stop, nil)
			}()
		case <-time.After(2 * time.Minute):
			// NOOP to keep alive
			c.conn.Noop()
		}
	}
}

func (c *Client) messageToEmailContext(msg *imap.Message) *rules.EmailContext {
	email := &rules.EmailContext{
		UID: uint32(msg.Uid),
	}

	if msg.Envelope != nil {
		email.Date = msg.Envelope.Date
		email.Subject = decodeHeader(msg.Envelope.Subject)
		email.From = extractAddress(msg.Envelope.From)
		email.To = extractAddress(msg.Envelope.To)
	}

	if msg.BodyStructure != nil {
		email.HasAttachment = hasAttachments(msg.BodyStructure)
		email.HasEmlAttachment = hasEmlAttachment(msg.BodyStructure)
	}

	// Extract body text
	email.Body = extractBodyText(msg)

	return email
}

// extractBodyText extracts the plain text body from an IMAP message
func extractBodyText(msg *imap.Message) string {
	// Try to get the body using GetBody method which handles section parsing
	// BODY[TEXT] gives us the entire body
	bodySection := "BODY[TEXT]"
	sectionName, err := imap.ParseBodySectionName(imap.FetchItem(bodySection))
	if err == nil {
		if literal := msg.GetBody(sectionName); literal != nil {
			buf := make([]byte, literal.Len())
			literal.Read(buf)
			return string(buf)
		}
	}

	// Fallback: try to find any body section with text specifier
	for spec, literal := range msg.Body {
		if spec != nil && spec.Specifier == imap.TextSpecifier {
			buf := make([]byte, literal.Len())
			literal.Read(buf)
			return string(buf)
		}
	}

	return ""
}

func hasAttachments(bs *imap.BodyStructure) bool {
	if bs == nil {
		return false
	}

	disposition := strings.ToLower(bs.Disposition)
	if disposition == "attachment" {
		return true
	}

	if bs.MIMEType == "MULTIPART" && bs.Parts != nil {
		for _, part := range bs.Parts {
			if hasAttachments(part) {
				return true
			}
		}
	}

	return false
}

func extractAddress(addrs []*imap.Address) string {
	if len(addrs) == 0 {
		return ""
	}
	addr := addrs[0]
	if addr.HostName != "" {
		return addr.PersonalName + " <" + addr.MailboxName + "@" + addr.HostName + ">"
	}
	return addr.MailboxName
}

// headerDecoder avkodar MIME-header, t.ex. "=?Windows-1252?Q?Välkommen?=".
//
// go-imap avkodar bara UTF-8 och US-ASCII - ämnesrader från Outlook
// använder ofta Windows-1252, som annars visas rått i granskningsvyn.
var headerDecoder = mime.WordDecoder{CharsetReader: charsetReader}

// decodeHeader avkodar en header ord för ord.
//
// En kodad word får inte innehålla mellanslag, så delningen är säker.
// Det behövs också för att behålla mellanslag mellan två kodade ord - MIME
// säger att sådana mellanslag ska ignoreras, vilket gör att
// "=?UTF-8?Q?Sm=C3=A5lj?= =?UTF-8?Q?v=C3=A4lkommen?=" annars blir
// "Småljvälkommen".
func decodeHeader(s string) string {
	parts := strings.Split(s, " ")
	for i, part := range parts {
		if decoded, err := headerDecoder.DecodeHeader(part); err == nil {
			parts[i] = decoded
		}
	}
	return strings.Join(parts, " ")
}

// charsetReader avkodar teckenkodningar som inte stöds av Go standardbibliotek.
func charsetReader(charset string, input io.Reader) (io.Reader, error) {
	switch strings.ToLower(strings.TrimSpace(charset)) {
	case "windows-1252", "cp1252":
		return charmap.Windows1252.NewDecoder().Reader(input), nil
	case "iso-8859-1", "latin1":
		return charmap.ISO8859_1.NewDecoder().Reader(input), nil
	case "iso-8859-15", "latin9":
		return charmap.ISO8859_15.NewDecoder().Reader(input), nil
	default:
		return nil, fmt.Errorf("okänd teckenkodning %q", charset)
	}
}
