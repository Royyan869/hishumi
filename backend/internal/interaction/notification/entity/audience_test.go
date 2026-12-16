package entity

import (
	"testing"

	"github.com/google/uuid"
)

// Phase 2C.1: audience is a closed classification written once at insert.
func TestAudience_Validate(t *testing.T) {
	for _, valid := range []Audience{AudiencePersonal, AudienceAdminWork, AudienceAdminAlert} {
		if err := valid.Validate(); err != nil {
			t.Errorf("audience %q must be valid: %v", valid, err)
		}
	}
	for _, invalid := range []Audience{"", "admin", "ADMIN_WORK", "personal_notifications", "all"} {
		if err := invalid.Validate(); err == nil {
			t.Errorf("audience %q must be rejected", invalid)
		}
	}
}

func TestNewNotification_DefaultsToPersonal(t *testing.T) {
	n := NewNotification(uuid.New(), SystemActor(), TypeOrderCreated, uuid.New(), nil)
	if n.Audience != AudiencePersonal {
		t.Errorf("default audience = %q, want personal", n.Audience)
	}
}

func TestNewNotificationWithAudience(t *testing.T) {
	n, err := NewNotificationWithAudience(uuid.New(), SystemActor(), TypeOrderCreated, uuid.New(), nil, AudienceAdminWork)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if n.Audience != AudienceAdminWork {
		t.Errorf("audience = %q, want admin_work", n.Audience)
	}

	if _, err := NewNotificationWithAudience(uuid.New(), SystemActor(), TypeOrderCreated, uuid.New(), nil, "support"); err == nil {
		t.Error("invalid audience must be rejected")
	}
}

func TestAdminWorkCategoryTypes_CoversInboxScope(t *testing.T) {
	// Every inbox category resolves to at least one admin-fanout type.
	for _, category := range []AdminWorkCategory{
		AdminWorkCategoryVerification,
		AdminWorkCategoryModeration,
		AdminWorkCategoryAppeal,
		AdminWorkCategorySupport,
		AdminWorkCategoryResolution,
		AdminWorkCategoryWithdrawal,
	} {
		types, ok := AdminWorkCategoryTypes(category)
		if !ok || len(types) == 0 {
			t.Errorf("category %q must resolve to admin-fanout types", category)
		}
		if !ValidAdminWorkCategory(category) {
			t.Errorf("category %q must be valid", category)
		}
	}
	if _, ok := AdminWorkCategoryTypes("everything"); ok {
		t.Error("unknown category must not resolve")
	}
	if ValidAdminWorkCategory("everything") {
		t.Error("unknown category must not be valid")
	}

	// Shared types resolve identically for both copies: the audience column,
	// not the category mapping, separates seller/buyer rows from admin rows.
	withdrawal, ok := AdminWorkCategoryTypes(AdminWorkCategoryWithdrawal)
	if !ok || len(withdrawal) != 1 || withdrawal[0] != "withdrawal.requested" {
		t.Errorf("withdrawal category = %v, want [withdrawal.requested]", withdrawal)
	}
}
