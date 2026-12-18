package http

import (
	"context"
	"errors"
	"strconv"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	bankaccountApp "github.com/hishumi/backend/internal/finance/bankaccount/application"
	bankaccountRepo "github.com/hishumi/backend/internal/finance/bankaccount/infrastructure/repository"
	"github.com/hishumi/backend/internal/middleware"
	"github.com/hishumi/backend/internal/platform/masking"
	"github.com/hishumi/backend/internal/platform/response"
	"github.com/hishumi/backend/pkg/db"
	"go.uber.org/zap"
)

// BankAccountReviewService is the admin review surface of BankAccountService.
type BankAccountReviewService interface {
	ListPendingReview(ctx context.Context, tx db.Tx, limit, offset int) ([]*bankaccountRepo.PendingReviewItem, int, error)
	ApproveBankAccount(ctx context.Context, tx db.Tx, actorID uuid.UUID, userID uuid.UUID, bankAccountID uuid.UUID) error
	RejectBankAccount(ctx context.Context, tx db.Tx, actorID uuid.UUID, userID uuid.UUID, bankAccountID uuid.UUID, reason string) error
}

// AdminBankAccountHandler handles manual admin review of payout bank accounts.
type AdminBankAccountHandler struct {
	service BankAccountReviewService
	db      *db.DB
	log     *zap.Logger
}

func NewAdminBankAccountHandler(
	service BankAccountReviewService,
	database *db.DB,
	log *zap.Logger,
) *AdminBankAccountHandler {
	if log == nil {
		log = zap.NewNop()
	}
	return &AdminBankAccountHandler{service: service, db: database, log: log}
}

type PendingBankAccountItem struct {
	ID                string `json:"id"`
	UserID            string `json:"user_id"`
	Username          string `json:"username"`
	FullName          string `json:"full_name"`
	KYCStatus         string `json:"kyc_status"`
	BankName          string `json:"bank_name"`
	BankCode          string `json:"bank_code"`
	AccountNumber     string `json:"account_number"`
	AccountHolderName string `json:"account_holder_name"`
	IsDefault         bool   `json:"is_default"`
	Status            string `json:"status"`
	CreatedAt         string `json:"created_at"`
}

type BankAccountReviewDecisionRequest struct {
	Reason string `json:"reason"`
}

func (h *AdminBankAccountHandler) ListPending(c *gin.Context) {
	ctx := c.Request.Context()
	page := 1
	if raw := c.Query("page"); raw != "" {
		if p, err := strconv.Atoi(raw); err == nil && p > 0 {
			page = p
		}
	}
	pageSize := 20
	if raw := c.Query("page_size"); raw != "" {
		if ps, err := strconv.Atoi(raw); err == nil && ps > 0 && ps <= 100 {
			pageSize = ps
		}
	}

	var items []*bankaccountRepo.PendingReviewItem
	var total int
	if err := h.db.WithTx(ctx, func(tx db.Tx) error {
		var err error
		items, total, err = h.service.ListPendingReview(ctx, tx, pageSize, (page-1)*pageSize)
		return err
	}); err != nil {
		h.log.Error("admin bank account: list pending failed", zap.Error(err))
		response.InternalServerError(c, "Failed to load pending bank accounts")
		return
	}

	result := make([]PendingBankAccountItem, 0, len(items))
	for _, item := range items {
		result = append(result, PendingBankAccountItem{
			ID:                item.ID.String(),
			UserID:            item.UserID.String(),
			Username:          item.Username,
			FullName:          item.FullName,
			KYCStatus:         item.KYCStatus,
			BankName:          item.BankName,
			BankCode:          item.BankCode,
			AccountNumber:     masking.MaskAccountNumber(item.AccountNumber),
			AccountHolderName: item.AccountHolderName,
			IsDefault:         item.IsDefault,
			Status:            string(item.Status),
			CreatedAt:         item.CreatedAt.UTC().Format("2006-01-02T15:04:05Z07:00"),
		})
	}
	totalPages := 0
	if total > 0 {
		totalPages = (total + pageSize - 1) / pageSize
	}
	response.Success(c, gin.H{
		"items":       result,
		"count":       total,
		"page":        page,
		"page_size":   pageSize,
		"total_pages": totalPages,
	})
}

func (h *AdminBankAccountHandler) Approve(c *gin.Context) {
	h.decide(c, true)
}

func (h *AdminBankAccountHandler) Reject(c *gin.Context) {
	h.decide(c, false)
}

func (h *AdminBankAccountHandler) decide(c *gin.Context, approve bool) {
	ctx := c.Request.Context()
	actorID, ok := middleware.MustGetUserIDFromContext(c)
	if !ok {
		return
	}
	userID, err := uuid.Parse(c.Param("user_id"))
	if err != nil {
		response.BadRequest(c, "Invalid user ID")
		return
	}
	accountID, err := uuid.Parse(c.Param("bank_account_id"))
	if err != nil {
		response.BadRequest(c, "Invalid bank account ID")
		return
	}
	var req BankAccountReviewDecisionRequest
	_ = c.ShouldBindJSON(&req)

	err = h.db.WithTx(ctx, func(tx db.Tx) error {
		if approve {
			return h.service.ApproveBankAccount(ctx, tx, actorID, userID, accountID)
		}
		return h.service.RejectBankAccount(ctx, tx, actorID, userID, accountID, req.Reason)
	})
	if err != nil {
		h.writeReviewError(c, accountID, actorID, approve, err)
		return
	}

	status := "approved"
	message := "Bank account approved for withdrawal"
	if !approve {
		status = "rejected"
		message = "Bank account rejected for withdrawal"
	}
	response.SuccessWithMessage(c, message, gin.H{
		"bank_account_id": accountID,
		"status":          status,
	})
}

func (h *AdminBankAccountHandler) writeReviewError(
	c *gin.Context,
	accountID, actorID uuid.UUID,
	approve bool,
	err error,
) {
	var notFound *bankaccountApp.ErrBankAccountNotFound
	if errors.As(err, &notFound) {
		response.NotFound(c, "Bank account not found")
		return
	}
	var forbidden *bankaccountApp.ErrBankAccountReviewForbidden
	if errors.As(err, &forbidden) {
		response.Forbidden(c, "Missing seller.verification.review capability")
		return
	}
	var self *bankaccountApp.ErrSelfBankAccountReviewForbidden
	if errors.As(err, &self) {
		response.Forbidden(c, "You cannot review your own bank account")
		return
	}
	var kyc *bankaccountApp.ErrBankKYCNotApproved
	if errors.As(err, &kyc) {
		response.Conflict(c, "User must have approved KYC before a bank account can be approved")
		return
	}
	var reviewed *bankaccountApp.ErrBankAccountAlreadyReviewed
	if errors.As(err, &reviewed) {
		response.Conflict(c, "Bank account is no longer pending review")
		return
	}
	h.log.Error("admin bank account: review failed",
		zap.String("bank_account_id", accountID.String()),
		zap.String("actor_id", actorID.String()),
		zap.Bool("approve", approve),
		zap.Error(err),
	)
	response.InternalServerError(c, "Failed to review bank account")
}
