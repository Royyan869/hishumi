package elasticsearch

import (
	"strings"
	"testing"
)

func TestNewClient_NoAuth(t *testing.T) {
	client, err := NewClient("http://localhost:9200", "", "")
	if err != nil {
		t.Fatalf("NewClient without auth: %v", err)
	}
	if client == nil {
		t.Fatal("client must not be nil")
	}
}

func TestNewClient_EmptyURL(t *testing.T) {
	_, err := NewClient("", "user", "pass")
	if err == nil || !strings.Contains(err.Error(), "url is empty") {
		t.Fatalf("empty URL must fail with url-is-empty error, got %v", err)
	}
}

func TestNewClient_OnlyUsername(t *testing.T) {
	_, err := NewClient("http://localhost:9200", "elastic", "")
	if err == nil || !strings.Contains(err.Error(), "misconfigured") {
		t.Fatalf("username-only must fail with misconfiguration error, got %v", err)
	}
}

func TestNewClient_OnlyPassword(t *testing.T) {
	_, err := NewClient("http://localhost:9200", "", "secret")
	if err == nil || !strings.Contains(err.Error(), "misconfigured") {
		t.Fatalf("password-only must fail with misconfiguration error, got %v", err)
	}
}

func TestNewClient_MisconfigErrorDoesNotEchoValues(t *testing.T) {
	// Use distinctive values that cannot appear in any legitimate error text.
	// Only username is set — triggers the misconfiguration error.
	_, err := NewClient("http://localhost:9200", "myuser", "")
	if err == nil {
		t.Fatal("expected error for username-only config")
	}
	msg := err.Error()
	if strings.Contains(msg, "myuser") {
		t.Errorf("error message must not echo username, got: %s", msg)
	}
}

func TestNewClient_WithAuth(t *testing.T) {
	client, err := NewClient("http://localhost:9200", "elastic", "changeme")
	if err != nil {
		t.Fatalf("NewClient with auth: %v", err)
	}
	if client == nil {
		t.Fatal("client must not be nil")
	}
}
