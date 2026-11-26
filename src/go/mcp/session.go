package mcp

import (
	"errors"
	"fmt"
	"io"
	"net"
	"strings"
	"sync"

	"mailagent/actions"
	"mailagent/config"
	"mailagent/imap"
	"mailagent/oauth"
	"mailagent/rules"
)

// accountSession holds the live state for one mail account: the IMAP
// connection, the action executor and the credentials in use.
type accountSession struct {
	account    *config.MailAccount
	imapClient *imap.Client
	executor   *actions.Executor
	// credential is the password or OAuth2 access token used for the
	// connection. It is needed for SMTP as well.
	credential string
	// broken marks a session whose connection died. The next request for the
	// account reconnects instead of reusing the dead connection.
	broken bool
}

// sessionStore keeps one session per account so switching accounts in the UI
// does not require a new login every time.
type sessionStore struct {
	mu       sync.Mutex
	sessions map[string]*accountSession
}

func newSessionStore() *sessionStore {
	return &sessionStore{sessions: make(map[string]*accountSession)}
}

// get returns the cached session for an account name.
func (s *sessionStore) get(account string) (*accountSession, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	session, ok := s.sessions[account]
	return session, ok
}

// put stores a session for an account name.
func (s *sessionStore) put(account string, session *accountSession) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.sessions[account] = session
}

// remove closes and forgets the session for an account name.
func (s *sessionStore) remove(account string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if session, ok := s.sessions[account]; ok {
		if session.imapClient != nil {
			_ = session.imapClient.Close()
		}
		delete(s.sessions, account)
	}
}

// markBroken flags a session as dead so the next request reconnects.
func (s *sessionStore) markBroken(account string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if session, ok := s.sessions[account]; ok {
		session.broken = true
	}
}

// isBroken reports whether the session for an account is dead.
func (s *sessionStore) isBroken(account string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	session, ok := s.sessions[account]
	return ok && session.broken
}

// markIfBroken flags the session as dead when the error came from a dead
// connection, so the next request reconnects instead of failing again.
func (s *Server) markIfBroken(session *accountSession, err error) error {
	if isConnectionError(err) {
		s.sessions.markBroken(session.account.Name)
	}
	return err
}

// listEmails lists the emails of a folder. A connection that died between
// requests is reestablished once, since mail servers regularly drop idle
// connections.
func (s *Server) listEmails(session *accountSession, folder string, limit uint32) ([]*rules.EmailContext, error) {
	emails, err := session.imapClient.ListEmails(folder, limit)
	if err == nil || !isConnectionError(err) {
		return emails, s.markIfBroken(session, err)
	}

	// The connection died. Reconnect and try once more.
	s.sessions.remove(session.account.Name)
	fresh, connErr := s.ensureConnectionFor(session.account.Name)
	if connErr != nil {
		return nil, err
	}
	emails, err = fresh.imapClient.ListEmails(folder, limit)
	return emails, s.markIfBroken(fresh, err)
}

// folderListing är resultatet av att en mapp hämtats och expanderats.
type folderListing struct {
	// Emails är listan av mejl i mappen.
	Emails []*rules.EmailContext

	// Copies mappar moderpostens UID till UID:er för de kopior av
	// bifogade .eml-filer som nu ligger i mappen.
	Copies map[uint32][]uint32
}

// listEmailsWithExpansion hämtar mejlen i en mapp och expanderar de
// bifogade .eml-filerna.
//
// Varje bifogad .eml läggs in som ett eget mejl i samma mapp, så att det
// blir ett riktigt mejl - det kan analyseras, arkiveras och flyttas precis
// som andra mejl. När listan hämtas igen syns de som vanliga mejl i mappen.
// Moderposten arkiveras när bilagorna har lagts in, så att korgen bara
// visar de extraherade mejlen.
//
// Kan inte servern läggas in i (APPEND stängs av) visas bilagorna i listan i
// stället, som rader utan egen UID.
func (s *Server) listEmailsWithExpansion(session *accountSession, folder string, limit uint32) (*folderListing, error) {
	emails, err := s.listEmails(session, folder, limit)
	if err != nil {
		return nil, err
	}

	listing := &folderListing{Emails: emails}

	result, err := session.imapClient.ExpandFolder(folder, emails)
	if err != nil {
		// Expansionen får inte stoppa listan - bilagorna syns då inte,
		// men resten av mappen fungerar.
		fmt.Printf("[mcp] kunde inte expandera mappen %s: %v\n", folder, err)
		return listing, nil
	}

	listing.Copies = result.Copies

	if result.Failed {
		// Någon bilaga kunde inte läggas in - bilagorna visas under
		// sina moderposter i stället för att bli riktiga mejl.
		listing.Emails = result.Emails
		return listing, nil
	}

	if result.Appended > 0 || result.Archived > 0 {
		// De nya mejlen är nu riktiga mejl i mappen och moderposterna
		// är arkiverade - hämta listan igen så att det syns.
		refreshed, err := s.listEmails(session, folder, limit)
		if err != nil {
			return nil, err
		}
		listing.Emails = refreshed
		return listing, nil
	}

	listing.Emails = result.Emails
	return listing, nil
}

// mailboxEmails returns only the emails that exist in the mailbox.
//
// A list can contain emails that were expanded out of an attached .eml file.
// Such emails have no UID of their own and can therefore not be archived,
// moved or read from the server - they are only shown to the user.
func mailboxEmails(emails []*rules.EmailContext) []*rules.EmailContext {
	filtered := make([]*rules.EmailContext, 0, len(emails))
	for _, email := range emails {
		if email.FromAttachment {
			continue
		}
		filtered = append(filtered, email)
	}
	return filtered
}

// isConnectionError reports whether an error came from a dead connection
// rather than from the mail server rejecting the request.
func isConnectionError(err error) bool {
	if err == nil {
		return false
	}
	if errors.Is(err, io.EOF) || errors.Is(err, net.ErrClosed) {
		return true
	}
	message := err.Error()
	for _, fragment := range []string{
		"broken pipe",
		"connection reset",
		"connection refused",
		"use of closed network connection",
		"i/o timeout",
		"EOF",
	} {
		if strings.Contains(message, fragment) {
			return true
		}
	}
	return false
}

// credentialFor returns the credential used to log in to an account. For
// OAuth2 accounts it is a cached access token, for the rest it is the
// password from the environment.
func credentialFor(account *config.MailAccount) (string, error) {
	if account.UseOAuth2 {
		token, err := oauth.CachedToken(account.OAuthConfig())
		if err != nil {
			return "", fmt.Errorf("account is not logged in: %w", err)
		}
		return token, nil
	}
	return account.GetPassword()
}

// accountByName returns the configured account with the given name. An empty
// name returns the first configured account.
func (s *Server) accountByName(name string) (*config.MailAccount, error) {
	if s.cfg == nil || len(s.cfg.Mail) == 0 {
		return nil, fmt.Errorf("no mail accounts configured")
	}
	if name == "" {
		return &s.cfg.Mail[0], nil
	}
	for i := range s.cfg.Mail {
		if s.cfg.Mail[i].Name == name {
			return &s.cfg.Mail[i], nil
		}
	}
	return nil, fmt.Errorf("unknown account %q", name)
}
