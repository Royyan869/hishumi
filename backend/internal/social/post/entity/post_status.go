package entity

// Status represents the content status state machine.
//
// CONTRACT ALIGNMENT V1:
// Post is a social publishing object, NOT a commerce object.
// Status transitions follow social semantics, not request-closure semantics.
//
// State Transition Rules:
//   - active     -> deleted
//   - deleted    -> active (owner Trash restore only, within retention;
//     moderation deletions are never restorable)
type Status string

const (
	// StatusActive means content is published and visible.
	// This is the initial state for all newly created content.
	StatusActive Status = "active"

	// StatusDeleted is the soft-deleted (Trash) state. Owner deletions may be
	// restored within TrashRetention; moderation deletions may not.
	StatusDeleted Status = "deleted"
)

// transitionAllowed defines valid state transitions for unified content.
var transitionAllowed = map[Status][]Status{
	StatusActive:  {StatusDeleted},
	StatusDeleted: {StatusActive},
}

// CanTransition checks if a state transition is allowed.
func CanTransition(from, to Status) bool {
	allowed, exists := transitionAllowed[from]
	if !exists {
		return false
	}
	for _, s := range allowed {
		if s == to {
			return true
		}
	}
	return false
}

// IsTerminal reports whether the status is the deleted (Trash) state.
func (s Status) IsTerminal() bool {
	return s == StatusDeleted
}

// IsActive returns true if content is in an active state (published).
func (s Status) IsActive() bool {
	return s == StatusActive
}

// PublicLifecycle maps the internal content status onto the coarsened public
// lifecycle vocabulary defined by the public-card-boundary contract:
// { active, unavailable, removed }.
//
// Internal moderation vocabulary is NEVER leaked to the wire — every public
// response that needs to surface content state MUST go through this projection.
//
//	active     -> "active"
//	deleted    -> "removed"
//	<anything else> -> "removed"  (fail-closed; unknown internal state is
//	                              treated as not-publicly-visible)
func (s Status) PublicLifecycle() string {
	switch s {
	case StatusActive:
		return "active"
	case StatusDeleted:
		return "removed"
	default:
		return "removed"
	}
}

// PublicLifecycleFromString is a string-typed shim for surfaces that carry
// the status as a bare string (e.g. feed projections that decouple from the
// content domain enum). Same coarsening rules as Status.PublicLifecycle.
func PublicLifecycleFromString(raw string) string {
	return Status(raw).PublicLifecycle()
}
