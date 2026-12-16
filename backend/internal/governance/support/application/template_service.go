package application

import (
	"context"
	"strings"

	"github.com/google/uuid"

	"github.com/hishumi/backend/internal/governance/support/entity"
	infraRepo "github.com/hishumi/backend/internal/governance/support/infrastructure/repository"
	supportRepo "github.com/hishumi/backend/internal/governance/support/repository"
	"github.com/hishumi/backend/pkg/db"
)

// MaxTemplateBodyLength bounds a single template body.
const MaxTemplateBodyLength = 2000

// GreetingTemplateInput is the editable greeting-template payload.
type GreetingTemplateInput struct {
	Tone      entity.GreetingTone
	Locale    string
	Body      string
	SortOrder int
	IsActive  bool
}

// QuickReplyTemplateInput is the editable quick-reply payload.
type QuickReplyTemplateInput struct {
	Category  entity.QuickReplyCategory
	Locale    string
	Body      string
	SortOrder int
	IsActive  bool
}

// TemplateService owns support response templates. It is separate from Service
// (ticket lifecycle) so the two capabilities have independent persistence
// boundaries.
type TemplateService struct {
	repo supportRepo.TemplateRepository
	db   Transactor
}

// NewTemplateService creates a template service.
func NewTemplateService(repo supportRepo.TemplateRepository, database Transactor) *TemplateService {
	return &TemplateService{repo: repo, db: database}
}

// NewTemplateServiceWithDefaults injects the canonical repository.
func NewTemplateServiceWithDefaults(database Transactor) *TemplateService {
	return NewTemplateService(infraRepo.NewSupportRepository(), database)
}

// ListSupportTemplates returns both template families for the requested locale
// (nil = all locales) and active state.
func (s *TemplateService) ListSupportTemplates(ctx context.Context, locale *string, activeOnly bool) (*entity.SupportTemplates, error) {
	var result *entity.SupportTemplates
	err := s.db.WithTx(ctx, func(tx db.Tx) error {
		greetings, err := s.repo.ListGreetingTemplates(ctx, tx, locale, activeOnly)
		if err != nil {
			return err
		}
		replies, err := s.repo.ListQuickReplies(ctx, tx, locale, activeOnly)
		if err != nil {
			return err
		}
		result = &entity.SupportTemplates{
			Greetings:    greetings,
			QuickReplies: replies,
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return result, nil
}

// CreateGreetingTemplate validates and inserts a greeting template.
func (s *TemplateService) CreateGreetingTemplate(ctx context.Context, input GreetingTemplateInput) (*entity.GreetingTemplate, error) {
	template := &entity.GreetingTemplate{
		Tone:      input.Tone,
		Locale:    input.Locale,
		Body:      input.Body,
		SortOrder: input.SortOrder,
		IsActive:  input.IsActive,
	}
	if err := normalizeGreetingTemplate(template); err != nil {
		return nil, err
	}
	if err := s.db.WithTx(ctx, func(tx db.Tx) error {
		return s.repo.CreateGreetingTemplate(ctx, tx, template)
	}); err != nil {
		return nil, err
	}
	return template, nil
}

// UpdateGreetingTemplate validates and replaces a greeting template.
func (s *TemplateService) UpdateGreetingTemplate(ctx context.Context, id uuid.UUID, input GreetingTemplateInput) (*entity.GreetingTemplate, error) {
	template := &entity.GreetingTemplate{
		ID:        id,
		Tone:      input.Tone,
		Locale:    input.Locale,
		Body:      input.Body,
		SortOrder: input.SortOrder,
		IsActive:  input.IsActive,
	}
	if err := normalizeGreetingTemplate(template); err != nil {
		return nil, err
	}
	if err := s.db.WithTx(ctx, func(tx db.Tx) error {
		return s.repo.UpdateGreetingTemplate(ctx, tx, template)
	}); err != nil {
		return nil, err
	}
	return template, nil
}

// DeleteGreetingTemplate removes a greeting template.
func (s *TemplateService) DeleteGreetingTemplate(ctx context.Context, id uuid.UUID) error {
	return s.db.WithTx(ctx, func(tx db.Tx) error {
		return s.repo.DeleteGreetingTemplate(ctx, tx, id)
	})
}

// CreateQuickReply validates and inserts a quick-reply template.
func (s *TemplateService) CreateQuickReply(ctx context.Context, input QuickReplyTemplateInput) (*entity.QuickReplyTemplate, error) {
	reply := &entity.QuickReplyTemplate{
		Category:  input.Category,
		Locale:    input.Locale,
		Body:      input.Body,
		SortOrder: input.SortOrder,
		IsActive:  input.IsActive,
	}
	if err := normalizeQuickReply(reply); err != nil {
		return nil, err
	}
	if err := s.db.WithTx(ctx, func(tx db.Tx) error {
		return s.repo.CreateQuickReply(ctx, tx, reply)
	}); err != nil {
		return nil, err
	}
	return reply, nil
}

// UpdateQuickReply validates and replaces a quick-reply template.
func (s *TemplateService) UpdateQuickReply(ctx context.Context, id uuid.UUID, input QuickReplyTemplateInput) (*entity.QuickReplyTemplate, error) {
	reply := &entity.QuickReplyTemplate{
		ID:        id,
		Category:  input.Category,
		Locale:    input.Locale,
		Body:      input.Body,
		SortOrder: input.SortOrder,
		IsActive:  input.IsActive,
	}
	if err := normalizeQuickReply(reply); err != nil {
		return nil, err
	}
	if err := s.db.WithTx(ctx, func(tx db.Tx) error {
		return s.repo.UpdateQuickReply(ctx, tx, reply)
	}); err != nil {
		return nil, err
	}
	return reply, nil
}

// DeleteQuickReply removes a quick-reply template.
func (s *TemplateService) DeleteQuickReply(ctx context.Context, id uuid.UUID) error {
	return s.db.WithTx(ctx, func(tx db.Tx) error {
		return s.repo.DeleteQuickReply(ctx, tx, id)
	})
}

func normalizeGreetingTemplate(template *entity.GreetingTemplate) error {
	if !entity.IsValidGreetingTone(template.Tone) {
		return supportRepo.ErrInvalidGreetingTone
	}
	locale, err := normalizeTemplateContent(&template.Locale, &template.Body)
	if err != nil {
		return err
	}
	template.Locale = locale
	return nil
}

func normalizeQuickReply(reply *entity.QuickReplyTemplate) error {
	if !entity.IsValidQuickReplyCategory(reply.Category) {
		return supportRepo.ErrInvalidQuickReplyCategory
	}
	locale, err := normalizeTemplateContent(&reply.Locale, &reply.Body)
	if err != nil {
		return err
	}
	reply.Locale = locale
	return nil
}

// normalizeTemplateContent trims locale/body and applies the canonical defaults
// and limits. It returns the normalized locale.
func normalizeTemplateContent(locale, body *string) (string, error) {
	trimmedLocale := strings.TrimSpace(*locale)
	if trimmedLocale == "" {
		trimmedLocale = "id"
	}
	if len(trimmedLocale) > 16 {
		return "", supportRepo.ErrInvalidTemplateLocale
	}
	trimmedBody := strings.TrimSpace(*body)
	if trimmedBody == "" {
		return "", supportRepo.ErrEmptyTemplateBody
	}
	if len([]rune(trimmedBody)) > MaxTemplateBodyLength {
		return "", supportRepo.ErrTemplateBodyTooLong
	}
	*body = trimmedBody
	return trimmedLocale, nil
}
