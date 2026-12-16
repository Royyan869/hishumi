package application

import (
	"context"
	"strings"
	"testing"

	"github.com/google/uuid"

	"github.com/hishumi/backend/internal/governance/support/entity"
	supportRepo "github.com/hishumi/backend/internal/governance/support/repository"
	"github.com/hishumi/backend/pkg/db"
)

type fakeTransactor struct{}

func (fakeTransactor) WithTx(_ context.Context, fn func(tx db.Tx) error) error {
	return fn(nil)
}

type fakeTemplateRepo struct {
	greetings []*entity.GreetingTemplate
	replies   []*entity.QuickReplyTemplate
}

func (f *fakeTemplateRepo) ListGreetingTemplates(_ context.Context, _ interface{}, _ *string, _ bool) ([]*entity.GreetingTemplate, error) {
	return f.greetings, nil
}

func (f *fakeTemplateRepo) CreateGreetingTemplate(_ context.Context, _ interface{}, template *entity.GreetingTemplate) error {
	if template.ID == uuid.Nil {
		template.ID = uuid.New()
	}
	f.greetings = append(f.greetings, template)
	return nil
}

func (f *fakeTemplateRepo) UpdateGreetingTemplate(_ context.Context, _ interface{}, template *entity.GreetingTemplate) error {
	for i, existing := range f.greetings {
		if existing.ID == template.ID {
			f.greetings[i] = template
			return nil
		}
	}
	return supportRepo.ErrTemplateNotFound
}

func (f *fakeTemplateRepo) DeleteGreetingTemplate(_ context.Context, _ interface{}, id uuid.UUID) error {
	for i, existing := range f.greetings {
		if existing.ID == id {
			f.greetings = append(f.greetings[:i], f.greetings[i+1:]...)
			return nil
		}
	}
	return supportRepo.ErrTemplateNotFound
}

func (f *fakeTemplateRepo) ListQuickReplies(_ context.Context, _ interface{}, _ *string, _ bool) ([]*entity.QuickReplyTemplate, error) {
	return f.replies, nil
}

func (f *fakeTemplateRepo) CreateQuickReply(_ context.Context, _ interface{}, reply *entity.QuickReplyTemplate) error {
	if reply.ID == uuid.Nil {
		reply.ID = uuid.New()
	}
	f.replies = append(f.replies, reply)
	return nil
}

func (f *fakeTemplateRepo) UpdateQuickReply(_ context.Context, _ interface{}, reply *entity.QuickReplyTemplate) error {
	for i, existing := range f.replies {
		if existing.ID == reply.ID {
			f.replies[i] = reply
			return nil
		}
	}
	return supportRepo.ErrTemplateNotFound
}

func (f *fakeTemplateRepo) DeleteQuickReply(_ context.Context, _ interface{}, id uuid.UUID) error {
	for i, existing := range f.replies {
		if existing.ID == id {
			f.replies = append(f.replies[:i], f.replies[i+1:]...)
			return nil
		}
	}
	return supportRepo.ErrTemplateNotFound
}

func newTemplateService(repo *fakeTemplateRepo) *TemplateService {
	return NewTemplateService(repo, fakeTransactor{})
}

func TestCreateGreetingTemplateNormalizesLocaleAndBody(t *testing.T) {
	repo := &fakeTemplateRepo{}
	svc := newTemplateService(repo)

	template, err := svc.CreateGreetingTemplate(context.Background(), GreetingTemplateInput{
		Tone:     entity.GreetingToneFriendly,
		Locale:   "   ",
		Body:     "  Halo, ada yang bisa dibantu?  ",
		IsActive: true,
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if template.Locale != "id" {
		t.Fatalf("expected default locale id, got %q", template.Locale)
	}
	if template.Body != "Halo, ada yang bisa dibantu?" {
		t.Fatalf("expected trimmed body, got %q", template.Body)
	}
	if template.ID == uuid.Nil {
		t.Fatal("expected repository to assign an ID")
	}
	if len(repo.greetings) != 1 {
		t.Fatalf("expected one stored template, got %d", len(repo.greetings))
	}
}

func TestCreateGreetingTemplateRejectsInvalidTone(t *testing.T) {
	svc := newTemplateService(&fakeTemplateRepo{})

	_, err := svc.CreateGreetingTemplate(context.Background(), GreetingTemplateInput{
		Tone: entity.GreetingTone("hostile"),
		Body: "Halo",
	})
	if err != supportRepo.ErrInvalidGreetingTone {
		t.Fatalf("expected ErrInvalidGreetingTone, got %v", err)
	}
}

func TestCreateGreetingTemplateRejectsEmptyBody(t *testing.T) {
	svc := newTemplateService(&fakeTemplateRepo{})

	_, err := svc.CreateGreetingTemplate(context.Background(), GreetingTemplateInput{
		Tone: entity.GreetingToneFriendly,
		Body: "   ",
	})
	if err != supportRepo.ErrEmptyTemplateBody {
		t.Fatalf("expected ErrEmptyTemplateBody, got %v", err)
	}
}

func TestCreateGreetingTemplateRejectsOverlongBody(t *testing.T) {
	svc := newTemplateService(&fakeTemplateRepo{})

	_, err := svc.CreateGreetingTemplate(context.Background(), GreetingTemplateInput{
		Tone: entity.GreetingToneFriendly,
		Body: strings.Repeat("a", MaxTemplateBodyLength+1),
	})
	if err != supportRepo.ErrTemplateBodyTooLong {
		t.Fatalf("expected ErrTemplateBodyTooLong, got %v", err)
	}
}

func TestCreateQuickReplyRejectsInvalidCategory(t *testing.T) {
	svc := newTemplateService(&fakeTemplateRepo{})

	_, err := svc.CreateQuickReply(context.Background(), QuickReplyTemplateInput{
		Category: entity.QuickReplyCategory("order_issue"),
		Body:     "Halo",
	})
	if err != supportRepo.ErrInvalidQuickReplyCategory {
		t.Fatalf("expected ErrInvalidQuickReplyCategory, got %v", err)
	}
}

func TestListSupportTemplatesReturnsBothFamilies(t *testing.T) {
	repo := &fakeTemplateRepo{
		greetings: []*entity.GreetingTemplate{
			{ID: uuid.New(), Tone: entity.GreetingToneFriendly, Locale: "id", Body: "Halo", IsActive: true},
		},
		replies: []*entity.QuickReplyTemplate{
			{ID: uuid.New(), Category: entity.QuickReplyCategoryClosing, Locale: "id", Body: "Terima kasih", IsActive: true},
		},
	}
	svc := newTemplateService(repo)

	result, err := svc.ListSupportTemplates(context.Background(), nil, true)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(result.Greetings) != 1 || len(result.QuickReplies) != 1 {
		t.Fatalf("expected one greeting and one quick reply, got %d/%d",
			len(result.Greetings), len(result.QuickReplies))
	}
}

func TestDeleteGreetingTemplateMissingReturnsNotFound(t *testing.T) {
	svc := newTemplateService(&fakeTemplateRepo{})

	err := svc.DeleteGreetingTemplate(context.Background(), uuid.New())
	if err != supportRepo.ErrTemplateNotFound {
		t.Fatalf("expected ErrTemplateNotFound, got %v", err)
	}
}
