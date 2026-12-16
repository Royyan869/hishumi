package http

import (
	"testing"
	"time"

	"github.com/google/uuid"
	supportEntity "github.com/hishumi/backend/internal/governance/support/entity"
	"github.com/hishumi/backend/internal/platform/mediaresolve"
	"github.com/stretchr/testify/assert"
)

func TestTicketToResponse_EmitsCanonicalIdentityFields(t *testing.T) {
	now := time.Now()
	username := "yayan"
	farmName := "Farm Koi Nusantara"

	ticket := &supportEntity.Ticket{
		ID:             uuid.New(),
		UserID:         uuid.New(),
		Username:       username,
		SellerFarmName: farmName,
		ChatRoomID:     uuid.New(),
		Category:       supportEntity.CategoryPaymentIssue,
		Priority:       supportEntity.PriorityMedium,
		Status:         supportEntity.StatusOpen,
		Escalation:     supportEntity.EscalationNone,
		CreatedAt:      now,
		UpdatedAt:      now,
	}

	resp := ticketToResponse(ticket, nil, nil, nil)

	assert.Equal(t, username, resp["username"])
	assert.Equal(t, farmName, resp["seller_farm_name"])
	// No avatar hydrated -> field omitted (never a raw key, never empty).
	_, present := resp["user_avatar"]
	assert.False(t, present, "user_avatar must be omitted when no avatar is hydrated")
}

func TestTicketToResponse_EmitsUserAvatarWhenResolved(t *testing.T) {
	now := time.Now()
	avatar := "https://cdn.example.com/images/avatars/u/1.jpg"

	ticket := &supportEntity.Ticket{
		ID:         uuid.New(),
		UserID:     uuid.New(),
		Username:   "rina",
		ChatRoomID: uuid.New(),
		Category:   supportEntity.CategoryPaymentIssue,
		Priority:   supportEntity.PriorityMedium,
		Status:     supportEntity.StatusOpen,
		Escalation: supportEntity.EscalationNone,
		CreatedAt:  now,
		UpdatedAt:  now,
	}

	resp := ticketToResponse(ticket, nil, nil, &avatar)
	assert.Equal(t, avatar, resp["user_avatar"])

	// Empty avatar string -> omitted.
	empty := ""
	resp = ticketToResponse(ticket, nil, nil, &empty)
	_, present := resp["user_avatar"]
	assert.False(t, present, "empty user_avatar must be omitted")
}

func TestResolveTicketAvatar_BrowserReadyContract(t *testing.T) {
	mediaresolve.SetDefaultConfig(mediaresolve.Config{CDNBaseURL: "https://cdn.example.test"})

	if got := resolveTicketAvatar("", "active", false); got != nil {
		t.Fatalf("empty avatar must omit field, got %q", *got)
	}
	got := resolveTicketAvatar("images/avatars/owner/1699999999999.jpg", "active", false)
	if got == nil || *got != "https://cdn.example.test/images/avatars/owner/1699999999999.jpg" {
		t.Fatalf("storage key must resolve through CDN, got %v", got)
	}
	external := "https://external.example.com/pic.png"
	if got := resolveTicketAvatar(external, "active", false); got == nil || *got != external {
		t.Fatalf("absolute external URL must pass through unchanged, got %v", got)
	}
	if got := resolveTicketAvatar("images/../../secret", "active", false); got != nil {
		t.Fatalf("traversal reference must omit field, got %q", *got)
	}
}

// Privacy matrix (Phase 2D.3D.1B): only active AND not deleted owners emit
// an avatar. Suspended, banned, deleted, and unknown-status owners omit the
// field while username keeps its previous behavior. List and detail share
// the same gate (batchTicketAvatars vs singleTicketAvatar consistency).
func TestTicketAvatar_RedactedByOwnerLifecycle(t *testing.T) {
	mediaresolve.SetDefaultConfig(mediaresolve.Config{CDNBaseURL: "https://cdn.example.test"})
	raw := "images/avatars/owner/1699999999999.jpg"

	for _, tc := range []struct {
		name    string
		status  string
		deleted bool
		want    bool
	}{
		{name: "active not deleted emits", status: "active", deleted: false, want: true},
		{name: "suspended redacted", status: "suspended", deleted: false, want: false},
		{name: "banned redacted", status: "banned", deleted: false, want: false},
		{name: "active but deleted redacted", status: "active", deleted: true, want: false},
		{name: "suspended and deleted redacted", status: "suspended", deleted: true, want: false},
		{name: "unknown status fails closed", status: "", deleted: false, want: false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ticket := &supportEntity.Ticket{
				ID:                 uuid.New(),
				UserID:             uuid.New(),
				Username:           "rina",
				UserAvatar:         raw,
				OwnerAccountStatus: tc.status,
				OwnerDeleted:       tc.deleted,
			}
			// Single (detail/claim/reopen) path.
			if got := singleTicketAvatar(ticket); (got != nil) != tc.want {
				t.Fatalf("single: status %q deleted=%v want emit=%v got %v", tc.status, tc.deleted, tc.want, got)
			}
			// Batch (list) path — same gate.
			m := batchTicketAvatars([]*supportEntity.Ticket{ticket})
			if _, present := m[ticket.UserID]; present != tc.want {
				t.Fatalf("batch: status %q deleted=%v want emit=%v", tc.status, tc.deleted, tc.want)
			}
			// Response shape: avatar omitted, username present.
			resp := ticketToResponse(ticket, nil, nil, singleTicketAvatar(ticket))
			if _, present := resp["user_avatar"]; present != tc.want {
				t.Fatalf("wire: status %q deleted=%v want user_avatar=%v", tc.status, tc.deleted, tc.want)
			}
			if resp["username"] != "rina" {
				t.Fatalf("username must keep previous behavior, got %v", resp["username"])
			}
		})
	}
}
