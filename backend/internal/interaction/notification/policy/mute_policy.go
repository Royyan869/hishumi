package policy

import (
	"context"
	"fmt"

	"github.com/google/uuid"
)

// MuteChecker defines the interface for checking mute relationships.
// Implementations are responsible for managing their own DB connection;
// the notification policy layer has no transaction context to pass.
type MuteChecker interface {
	ExistsMute(ctx context.Context, muterID, mutedID uuid.UUID) (bool, error)
}

// MuteAction represents the mute policy evaluation result.
type MuteAction struct {
	Suppressed bool   // true if a recipient-muted-sender relationship exists and delivery is suppressed
	Reason     string // for telemetry and logging
}

// MutePolicy evaluates mute relationships for notification delivery.
//
// CANONICAL BUSINESS TRUTH: mute is ENFORCED. When the recipient has muted
// the sender, chat notifications are suppressed on every channel (in-app and
// push). There is no shadow/observe mode and no environment knob — mute is
// normal business behavior, not a staged rollout.
//
// SCOPE: Notification delivery surface only. REST and WebSocket are unaffected.
// DIRECTION: Only recipient-muted-sender suppresses delivery.
//
//	Sender-muted-recipient has no delivery effect.
type MutePolicy struct {
	muteChecker MuteChecker
}

// NewMutePolicy creates a new MutePolicy bound to the given checker.
// There is a single construction model: enforcement is always on.
func NewMutePolicy(checker MuteChecker) *MutePolicy {
	return &MutePolicy{muteChecker: checker}
}

// ShouldApplyMute evaluates mute policy for notification delivery.
//
// When the recipient has muted the sender: Suppressed=true → suppress both
// in-app and push.
//
// Returns an error when the mute lookup itself fails (infrastructure
// failure). Callers must propagate the error for outbox retry instead of
// delivering on an unverified mute state.
func (p *MutePolicy) ShouldApplyMute(
	ctx context.Context,
	senderID, recipientID uuid.UUID,
) (MuteAction, error) {
	if p.muteChecker == nil {
		return MuteAction{Reason: "no_mute_checker"}, nil
	}

	// Check only the recipient-muted-sender direction: recipientID is the muter, senderID is muted.
	muted, err := p.muteChecker.ExistsMute(ctx, recipientID, senderID)
	if err != nil {
		return MuteAction{}, fmt.Errorf("mute check failed: %w", err)
	}

	if !muted {
		return MuteAction{Reason: "not_muted"}, nil
	}

	return MuteAction{Suppressed: true, Reason: "mute_enforced_drop"}, nil
}
