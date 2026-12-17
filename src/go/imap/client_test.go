package imap

import "testing"

// TestIsLoggedInFalseWithoutConnection checks that a client that never
// connected (or was nil) is not reported as logged in.
func TestIsLoggedInFalseWithoutConnection(t *testing.T) {
	var nilClient *Client
	if nilClient.IsLoggedIn() {
		t.Error("expected a nil client not to be logged in")
	}

	client := &Client{}
	if client.IsLoggedIn() {
		t.Error("expected a client without a connection not to be logged in")
	}
}
