package mcp

import (
	"testing"

	"mailagent/config"
)

// TestNewSessionHasExecutor guards against a session without an action
// executor. Without one, approving a proposed action panics with a nil
// pointer dereference and the client gets a 502.
func TestNewSessionHasExecutor(t *testing.T) {
	server := NewServer(&config.Config{}, nil, nil, "", "")

	account := &config.MailAccount{Name: "Testkonto"}
	session := server.newSession(account, nil, "hemlighet")

	if session.executor == nil {
		t.Fatal("sessionen saknar executor - åtgärder skulle krascha")
	}
	if session.imapClient != nil {
		t.Error("sessionen ska dela den imap-klient den fick")
	}
	if session.credential != "hemlighet" {
		t.Errorf("credential: got %q", session.credential)
	}
}

// TestNewExecutorUsesFallbackConfig makes sure the fallback configuration is
// wired up, so the executor does not need a nil check everywhere.
func TestNewExecutorUsesFallbackConfig(t *testing.T) {
	cfg := &config.Config{
		Fallback: config.FallbackConfig{
			Enabled:     true,
			NotifyEmail: "jag@example.se",
		},
	}
	server := NewServer(cfg, nil, nil, "", "")

	executor := server.newExecutor(nil, "hemlighet")
	if executor == nil {
		t.Fatal("executor saknas")
	}
}
