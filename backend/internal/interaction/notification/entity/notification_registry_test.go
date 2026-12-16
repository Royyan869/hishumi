package entity

import (
	"strings"
	"testing"
)

// B2: the registry is the single canonical catalog. These tests fail when a
// wire is added without registering it, duplicated, or dropped from either
// consumer (content authority, policy classifier).

func TestNotificationRegistry_HasNoDuplicateIdentifiers(t *testing.T) {
	seen := make(map[NotificationType]string, len(AllNotificationTypes()))
	byWire := make(map[string]NotificationType, len(AllNotificationTypes()))
	for _, nt := range AllNotificationTypes() {
		if prev, ok := seen[nt]; ok {
			t.Fatalf("duplicate registry constant %s (%s already maps %q)", prev, nt, string(nt))
		}
		seen[nt] = string(nt)
		if prev, ok := byWire[string(nt)]; ok {
			t.Fatalf("duplicate wire %q: %s and %s", string(nt), prev, nt)
		}
		byWire[string(nt)] = nt
	}
	if len(AllNotificationTypes()) == 0 {
		t.Fatal("registry is empty")
	}
}

func TestNotificationRegistry_CoversContentAuthority(t *testing.T) {
	// Every registered wire must resolve to determined copy for both
	// audiences. A wire falling back to generic copy is a coverage bug.
	for _, nt := range AllNotificationTypes() {
		for _, audience := range []Audience{AudiencePersonal, AudienceAdminWork} {
			title, body := NotificationContent(nt, nil, audience)
			if title == "" || body == "" {
				t.Errorf("(%q, %q) has empty content", nt, audience)
			}
			if title == "Notification" || body == "You have a new notification" {
				t.Errorf("(%q, %q) falls back to generic copy", nt, audience)
			}
		}
	}
}

func TestNotificationRegistry_UnknownWireStaysGeneric(t *testing.T) {
	// Unknown wires are deterministic and generic — never a panic, never an
	// invented destination. Intentionally-no-consumer outbox events never
	// reach the content authority; only truly unknown strings land here.
	title, body := NotificationContent("carrier.pigeon", nil, AudiencePersonal)
	if title != "Notification" || body != "You have a new notification" {
		t.Fatalf("unknown fallback = (%q, %q)", title, body)
	}
}

func TestNotificationRegistry_NoSnakeCaseOrLegacyAliases(t *testing.T) {
	// Zero-to-one: no historical aliases, no snake_case bridges, no
	// compat names. Every registered wire is the canonical camelCase/dotted
	// contract used by producers and consumers.
	for _, nt := range AllNotificationTypes() {
		wire := string(nt)
		if strings.Contains(wire, "_id") || strings.HasSuffix(wire, "_event") {
			t.Errorf("wire %q looks like a compatibility alias", wire)
		}
		if wire == "" {
			t.Error("registry contains an empty wire")
		}
	}
}
