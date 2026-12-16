package repository

import (
	"context"

	"github.com/google/uuid"
	"github.com/hishumi/backend/internal/governance/support/entity"
)

// TemplateRepository is the persistence boundary for support response
// templates. It is intentionally separate from Repository: ticket operations
// and template authoring are different capabilities, and consumers of one must
// not be forced to implement the other.
type TemplateRepository interface {
	// ListGreetingTemplates returns agent first-reply templates, optionally
	// filtered by locale and active state, in canonical sort order.
	ListGreetingTemplates(ctx context.Context, tx interface{}, locale *string, activeOnly bool) ([]*entity.GreetingTemplate, error)

	// CreateGreetingTemplate inserts a greeting template.
	CreateGreetingTemplate(ctx context.Context, tx interface{}, template *entity.GreetingTemplate) error

	// UpdateGreetingTemplate replaces a greeting template's editable fields.
	// Returns ErrTemplateNotFound when the row does not exist.
	UpdateGreetingTemplate(ctx context.Context, tx interface{}, template *entity.GreetingTemplate) error

	// DeleteGreetingTemplate removes a greeting template.
	// Returns ErrTemplateNotFound when the row does not exist.
	DeleteGreetingTemplate(ctx context.Context, tx interface{}, templateID uuid.UUID) error

	// ListQuickReplies returns canned agent responses, optionally filtered by
	// locale and active state, in canonical sort order.
	ListQuickReplies(ctx context.Context, tx interface{}, locale *string, activeOnly bool) ([]*entity.QuickReplyTemplate, error)

	// CreateQuickReply inserts a quick-reply template.
	CreateQuickReply(ctx context.Context, tx interface{}, reply *entity.QuickReplyTemplate) error

	// UpdateQuickReply replaces a quick-reply template's editable fields.
	// Returns ErrTemplateNotFound when the row does not exist.
	UpdateQuickReply(ctx context.Context, tx interface{}, reply *entity.QuickReplyTemplate) error

	// DeleteQuickReply removes a quick-reply template.
	// Returns ErrTemplateNotFound when the row does not exist.
	DeleteQuickReply(ctx context.Context, tx interface{}, replyID uuid.UUID) error
}
