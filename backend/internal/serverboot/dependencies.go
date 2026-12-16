// Package serverboot owns the canonical core_server dependency graph.
//
// PHASE 1B SPLIT (2026-05-12): formerly co-located in cmd/core_server/main
// package, this file was relocated verbatim ÃƒÂ¢Ã¢â€šÂ¬Ã¢â‚¬Â same imports, same symbols,
// same comments ÃƒÂ¢Ã¢â€šÂ¬Ã¢â‚¬Â so both cmd/core_server and cmd/corpus_driver can import
// the same InitServices/StartWorkers pair. The relocation is purely a

// changed.
package serverboot

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"os"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/hishumi/backend/internal/audit"
	auctionApp "github.com/hishumi/backend/internal/commerce/auction/application"
	auctionHTTP "github.com/hishumi/backend/internal/commerce/auction/delivery/http"
	auctionRepo "github.com/hishumi/backend/internal/commerce/auction/infrastructure/repository"
	commercegovRepo "github.com/hishumi/backend/internal/commerce/governance/commercegov/infrastructure/repository"
	commerceResponse "github.com/hishumi/backend/internal/commerce/response"
	"github.com/hishumi/backend/internal/config"
	bankaccountApp "github.com/hishumi/backend/internal/finance/bankaccount/application"
	bankaccountHTTP "github.com/hishumi/backend/internal/finance/bankaccount/delivery/http"
	bankaccountrepo "github.com/hishumi/backend/internal/finance/bankaccount/infrastructure/repository"
	auditApp "github.com/hishumi/backend/internal/governance/audit/application"
	auditRepo "github.com/hishumi/backend/internal/governance/audit/repository"
	"github.com/hishumi/backend/internal/identity/auth"
	authHTTP "github.com/hishumi/backend/internal/identity/auth/delivery/http"
	biddingApp "github.com/hishumi/backend/internal/interaction/bidding/application"
	biddingHTTP "github.com/hishumi/backend/internal/interaction/bidding/delivery/http"
	chatApp "github.com/hishumi/backend/internal/interaction/chat/application"
	chatHTTP "github.com/hishumi/backend/internal/interaction/chat/delivery/http"
	chatEntity "github.com/hishumi/backend/internal/interaction/chat/entity"
	chatRepo "github.com/hishumi/backend/internal/interaction/chat/infrastructure/repository"
	likerepo "github.com/hishumi/backend/internal/social/like/infrastructure/repository"
	postApp "github.com/hishumi/backend/internal/social/post/application"
	contentHTTP "github.com/hishumi/backend/internal/social/post/delivery/http"

	forSaleApp "github.com/hishumi/backend/internal/commerce/forsale/application"
	forSaleHTTP "github.com/hishumi/backend/internal/commerce/forsale/delivery/http"
	forSaleRepo "github.com/hishumi/backend/internal/commerce/forsale/infrastructure/repository"
	negotiationApp "github.com/hishumi/backend/internal/commerce/negotiation/application"
	negotiationInfraRepo "github.com/hishumi/backend/internal/commerce/negotiation/infrastructure/repository"
	negotiationWorker "github.com/hishumi/backend/internal/commerce/negotiation/worker"
	orderApp "github.com/hishumi/backend/internal/commerce/order/application"
	orderHTTP "github.com/hishumi/backend/internal/commerce/order/delivery/http"
	orderEntity "github.com/hishumi/backend/internal/commerce/order/entity"
	orderRepo "github.com/hishumi/backend/internal/commerce/order/infrastructure/repository"
	ratingApp "github.com/hishumi/backend/internal/commerce/order/rating/application"
	ratingHTTP "github.com/hishumi/backend/internal/commerce/order/rating/delivery/http"
	resolutionApp "github.com/hishumi/backend/internal/commerce/order/resolution/application"
	resolutionHTTP "github.com/hishumi/backend/internal/commerce/order/resolution/delivery/http"
	resolutionEntity "github.com/hishumi/backend/internal/commerce/order/resolution/entity"
	resolutionRepo "github.com/hishumi/backend/internal/commerce/order/resolution/infrastructure/repository"
	paymentmethodHTTP "github.com/hishumi/backend/internal/commerce/paymentmethod/delivery/http"
	paymentmethodentity "github.com/hishumi/backend/internal/commerce/paymentmethod/entity"
	paymentmethodrepo "github.com/hishumi/backend/internal/commerce/paymentmethod/infrastructure/repository"
	commercepromotion "github.com/hishumi/backend/internal/commerce/promotion"
	sellerHTTP "github.com/hishumi/backend/internal/commerce/seller/delivery/http"
	sellerRepoImpl "github.com/hishumi/backend/internal/commerce/seller/infrastructure/repository"
	shippingApp "github.com/hishumi/backend/internal/commerce/shipping/application"
	shippingHTTP "github.com/hishumi/backend/internal/commerce/shipping/delivery/http"
	shippingEntity "github.com/hishumi/backend/internal/commerce/shipping/entity"
	shippingRepo "github.com/hishumi/backend/internal/commerce/shipping/infrastructure/repository"
	shippingQuoteApp "github.com/hishumi/backend/internal/commerce/shipping/quote/application"
	shippingQuoteHTTP "github.com/hishumi/backend/internal/commerce/shipping/quote/delivery/http"
	shippingQuoteRepo "github.com/hishumi/backend/internal/commerce/shipping/quote/infrastructure/repository"
	subscriptionApp "github.com/hishumi/backend/internal/commerce/subscription/application"
	subscriptionHTTP "github.com/hishumi/backend/internal/commerce/subscription/delivery/http"
	subscriptionRepoImpl "github.com/hishumi/backend/internal/commerce/subscription/infrastructure/repository"
	financeApp "github.com/hishumi/backend/internal/finance/application"
	billingrepo "github.com/hishumi/backend/internal/finance/billing/infrastructure/repository"
	financePayoutHTTP "github.com/hishumi/backend/internal/finance/delivery/http"
	financeRepo "github.com/hishumi/backend/internal/finance/infrastructure/repository"
	financeWorker "github.com/hishumi/backend/internal/finance/worker"
	"github.com/hishumi/backend/internal/governance/evaluator"
	moderationApp "github.com/hishumi/backend/internal/governance/moderation/application"
	moderationHTTP "github.com/hishumi/backend/internal/governance/moderation/delivery/http"
	moderationRepo "github.com/hishumi/backend/internal/governance/moderation/infrastructure/repository"
	verificationApp "github.com/hishumi/backend/internal/governance/verification/application"
	verificationHTTP "github.com/hishumi/backend/internal/governance/verification/delivery/http"
	verificationNIKCrypto "github.com/hishumi/backend/internal/governance/verification/infrastructure/nikcrypto"
	verificationRepo "github.com/hishumi/backend/internal/governance/verification/infrastructure/repository"
	addressApp "github.com/hishumi/backend/internal/identity/address/application"
	addressHTTP "github.com/hishumi/backend/internal/identity/address/delivery/http"
	addressRepoImpl "github.com/hishumi/backend/internal/identity/address/infrastructure/repository"
	userApp "github.com/hishumi/backend/internal/identity/user/application"
	userHTTP "github.com/hishumi/backend/internal/identity/user/delivery/http"
	userRepoImpl "github.com/hishumi/backend/internal/identity/user/infrastructure/repository"
	paymentApp "github.com/hishumi/backend/internal/integration/payment/application"
	paymentHTTP "github.com/hishumi/backend/internal/integration/payment/delivery/http"
	"github.com/hishumi/backend/internal/integration/payment/infrastructure/repository"
	notificationpkg "github.com/hishumi/backend/internal/interaction/notification"
	notificationHTTP "github.com/hishumi/backend/internal/interaction/notification/delivery/http"
	notificationRepoImpl "github.com/hishumi/backend/internal/interaction/notification/infrastructure/repository"
	notificationPolicy "github.com/hishumi/backend/internal/interaction/notification/policy"
	notificationService "github.com/hishumi/backend/internal/interaction/notification/service"
	savedItemApp "github.com/hishumi/backend/internal/interaction/saved_item/application"
	savedItemHTTP "github.com/hishumi/backend/internal/interaction/saved_item/delivery/http"
	savedItemRepoImpl "github.com/hishumi/backend/internal/interaction/saved_item/infrastructure/repository"
	"github.com/hishumi/backend/internal/middleware"
	"github.com/hishumi/backend/internal/monitoring"
	platformconfigApp "github.com/hishumi/backend/internal/platform/config/application"
	platformconfigHTTP "github.com/hishumi/backend/internal/platform/config/delivery/http"
	platformconfigRepo "github.com/hishumi/backend/internal/platform/config/infrastructure/repository"
	geographyPlatform "github.com/hishumi/backend/internal/platform/geography"
	geographyHTTP "github.com/hishumi/backend/internal/platform/geography/delivery/http"
	idempotencyRepoPkg "github.com/hishumi/backend/internal/platform/idempotency/repository"
	"github.com/hishumi/backend/internal/platform/logger"
	"github.com/hishumi/backend/internal/platform/mediaresolve"
	mediauploadHTTP "github.com/hishumi/backend/internal/platform/mediaupload"
	ogHTTP "github.com/hishumi/backend/internal/platform/og/delivery/http"
	outboxApp "github.com/hishumi/backend/internal/platform/outbox/application"
	outboxRepo "github.com/hishumi/backend/internal/platform/outbox/infrastructure/repository"
	"github.com/hishumi/backend/internal/platform/response"
	"github.com/hishumi/backend/internal/platform/s3presign"
	"github.com/hishumi/backend/internal/presence"
	presenceHTTP "github.com/hishumi/backend/internal/presence/delivery/http"
	discountHTTP "github.com/hishumi/backend/internal/pricing/discount/delivery/http"
	pricingtokenapp "github.com/hishumi/backend/internal/pricing/token/application"
	pricingtokenHTTP "github.com/hishumi/backend/internal/pricing/token/delivery/http"
	pricingtokenentity "github.com/hishumi/backend/internal/pricing/token/entity"
	"github.com/hishumi/backend/internal/projection"
	"github.com/hishumi/backend/internal/realtime"
	feedApp "github.com/hishumi/backend/internal/social/feed/application"
	feedHTTP "github.com/hishumi/backend/internal/social/feed/delivery/http"
	feedrepo "github.com/hishumi/backend/internal/social/feed/infrastructure/repository"
	socialApp "github.com/hishumi/backend/internal/social/graph/application"
	socialhttp "github.com/hishumi/backend/internal/social/graph/delivery/http"
	socialRepo "github.com/hishumi/backend/internal/social/graph/infrastructure/repository"
	likeApp "github.com/hishumi/backend/internal/social/like/application"
	likeHTTP "github.com/hishumi/backend/internal/social/like/delivery/http"
	postrepo "github.com/hishumi/backend/internal/social/post/infrastructure/repository"
	"github.com/hishumi/backend/internal/worker"
	"github.com/hishumi/backend/pkg/database"
	"github.com/hishumi/backend/pkg/db"
	"github.com/hishumi/backend/pkg/firebase"
	"github.com/hishumi/backend/pkg/midtrans"
	"github.com/hishumi/backend/pkg/money"
	pkgRate "github.com/hishumi/backend/pkg/rate"
	pkgRedis "github.com/hishumi/backend/pkg/redis"
	"github.com/prometheus/client_golang/prometheus"
	"go.uber.org/zap"

	// Admin / Operability handlers - ADMIN HARDENING PACK V1
	appealApp "github.com/hishumi/backend/internal/governance/moderation/application"
	warningApp "github.com/hishumi/backend/internal/governance/moderation/application"
	appealHTTP "github.com/hishumi/backend/internal/governance/moderation/delivery/http"
	appealInfraRepo "github.com/hishumi/backend/internal/governance/moderation/infrastructure/repository"
	warningInfraRepo "github.com/hishumi/backend/internal/governance/moderation/infrastructure/repository"
	supportApp "github.com/hishumi/backend/internal/governance/support/application"
	supportHTTP "github.com/hishumi/backend/internal/governance/support/delivery/http"
	supportInfraRepo "github.com/hishumi/backend/internal/governance/support/infrastructure/repository"
	adminApp "github.com/hishumi/backend/internal/platform/admin/application"
	adminHTTP "github.com/hishumi/backend/internal/platform/admin/delivery/http"
	adminInfraRepo "github.com/hishumi/backend/internal/platform/admin/infrastructure/repository"

	// Promotion domain - RUNTIME HARDENING PACK V1
	promotionApp "github.com/hishumi/backend/internal/pricing/promotion/application"
	contractApp "github.com/hishumi/backend/internal/pricing/promotion/contract/application"
	contractHTTP "github.com/hishumi/backend/internal/pricing/promotion/contract/delivery/http"
	contractRepoImpl "github.com/hishumi/backend/internal/pricing/promotion/contract/infrastructure/repository"
	promotionCutover "github.com/hishumi/backend/internal/pricing/promotion/cutover"
	deliveryApp "github.com/hishumi/backend/internal/pricing/promotion/delivery/application"
	promotionHTTP "github.com/hishumi/backend/internal/pricing/promotion/delivery/http"
	deliveryRepoImpl "github.com/hishumi/backend/internal/pricing/promotion/delivery/infrastructure/repository"
	promotionEntity "github.com/hishumi/backend/internal/pricing/promotion/entity"
	promotionMonitoringHTTP "github.com/hishumi/backend/internal/pricing/promotion/monitoring/delivery/http"
	promotionMonitoringRepoImpl "github.com/hishumi/backend/internal/pricing/promotion/monitoring/infrastructure/repository"

	// Billing domain - for promotion contract funding
	billingApp "github.com/hishumi/backend/internal/finance/billing/application"

	// Refund domain - gateway-aware refund foundation
	refundApp "github.com/hishumi/backend/internal/finance/refund/application"
	refundRepoImpl "github.com/hishumi/backend/internal/finance/refund/infrastructure/repository"

	// Search domain - FEDERATED SEARCH CONTRACT REALIGN PACK V1
	searchApp "github.com/hishumi/backend/internal/discovery/search/application"
	searchHTTP "github.com/hishumi/backend/internal/discovery/search/delivery/http"
	searchES "github.com/hishumi/backend/internal/discovery/search/infrastructure/elasticsearch"
	searchRepo "github.com/hishumi/backend/internal/discovery/search/infrastructure/repository"
	searchIface "github.com/hishumi/backend/internal/discovery/search/repository"

	// Capability domain - SLICE 1: Capability Storage Foundation
	"github.com/hishumi/backend/internal/platform/capability"
	capabilityApp "github.com/hishumi/backend/internal/platform/capability/application"
	capabilityHTTP "github.com/hishumi/backend/internal/platform/capability/delivery/http"
	capabilityEntity "github.com/hishumi/backend/internal/platform/capability/entity"
	capabilityInfra "github.com/hishumi/backend/internal/platform/capability/infrastructure"
	capabilityRepo "github.com/hishumi/backend/internal/platform/capability/infrastructure/repository"

	// Alert domain - ALERT SYSTEM V1
	alertApp "github.com/hishumi/backend/internal/platform/alert/application"
	alertHTTP "github.com/hishumi/backend/internal/platform/alert/delivery/http"
	alertRepo "github.com/hishumi/backend/internal/platform/alert/infrastructure/repository"

	// Fraud domain - ANTI-FRAUD FOUNDATION V1

	// Escrow domain - canonical escrow lifecycle authority
	escrowApp "github.com/hishumi/backend/internal/core/escrow/application"

	// Product domain - wired into AuctionService for inline product creation
	productHTTP "github.com/hishumi/backend/internal/commerce/product/delivery/http"
	productRepoImpl "github.com/hishumi/backend/internal/commerce/product/infrastructure/repository"

	// Canonical Product View authority (per-product detail-open events).
	productViewRepoImpl "github.com/hishumi/backend/internal/commerce/productview/infrastructure/repository"
)

// Dependencies holds all application dependencies
type Dependencies struct {
	// Handlers
	AuthHandler            *authHTTP.AuthHandler // Phase 1: Canonical auth entry point
	ProductShippingHandler *shippingHTTP.ProductShippingHandler
	ShippingHandler        *shippingHTTP.ShippingHandler       // Buyer-facing: check delivery availability
	SellerShippingHandler  *shippingHTTP.SellerShippingHandler // Seller-facing: shipping option management
	PaymentHandler         *CorePaymentHandler
	UserHandler            *CoreUserHandler      // Legacy stub - will be replaced
	UserProfileHandler     *userHTTP.UserHandler // New profile handler
	PaymentWebhookHandler  *paymentHTTP.PaymentWebhookHandler
	PayoutWebhookHandler   *financePayoutHTTP.PayoutWebhookHandler
	// PHASE 2D / TASK 43: canonical seller withdrawal request endpoint.
	WithdrawalHandlerUnified *financePayoutHTTP.WithdrawalHandlerUnified
	// C6.1: seller self-service bank account management.
	BankAccountHandler *bankaccountHTTP.BankAccountHandler
	// Address CRUD endpoints (buyer shipping + seller sender)
	AddressHandler *addressHTTP.AddressHandler
	// Canonical Geography read API ÃƒÂ¢Ã¢â€šÂ¬Ã¢â‚¬Â the ONE geographic reference surface.
	GeographyHandler              *geographyHTTP.Handler
	OrderHandler                  *orderHTTP.OrderHandler
	ResolutionHandler             *resolutionHTTP.Handler
	AdminResolutionHandler        *resolutionHTTP.AdminHandler
	AuctionHandler                *auctionHTTP.AuctionHandler
	AdminAuctionHandler           *auctionHTTP.AdminAuctionHandler // PASS_5B: admin emergency auction cancel/override
	SavedItemHandler              *savedItemHTTP.SavedItemHandler
	BiddingHandler                *biddingHTTP.BiddingHandler
	ForSaleHandler                *forSaleHTTP.ForSaleHandler
	VarietyHandler                *productHTTP.VarietyHandler // GET /api/v1/varieties
	PricingTokenHandler           *pricingtokenHTTP.PricingTokenHandler
	ChatHandler                   *chatHTTP.Handler
	DiscountHandler               *discountHTTP.DiscountHandler
	SellerHandler                 *sellerHTTP.SellerHandler
	SystemHealthHandler           *monitoring.SystemHealthHandler
	RealtimeHandler               *realtime.Handler
	FeedHandler                   *feedHTTP.FeedHandler
	PostHandler                   *contentHTTP.PostHandler
	OGHandler                     *ogHTTP.Handler
	CommentHandler                *contentHTTP.CommentHandler
	LikeHandler                   *likeHTTP.LikeHandler
	NotificationHandler           *notificationHTTP.NotificationHandler
	FCMTokenHandler               *notificationHTTP.FCMTokenHandler
	PresenceHandler               *presenceHTTP.Handler                           // PRESENCE SLICE-4: initial state batch read via BuildSnapshot
	ReportHandler                 *moderationHTTP.ReportHandler                   // SLICE 2: canonical Report intake
	GovernanceAdminHandler        *moderationHTTP.GovernanceAdminHandler          // SLICE 6: admin governance workflow
	FollowHandler                 *socialhttp.FollowHandler                       // SOCIAL domain: follow/block/mute
	ShippingQuoteHandler          *shippingQuoteHTTP.Handler                      // Shipping quote feature (chat-based manual quotes)
	RatingHandler                 *ratingHTTP.RatingHandler                       // RATING DOMAIN: buyerÃƒÂ¢Ã¢â‚¬Â Ã¢â‚¬â„¢seller order ratings
	PromotionContractService      *contractApp.PromotionContractService           // PHASE 4A: canonical contract runtime composition
	PromotionContractHandler      *contractHTTP.ContractHandler                   // PHASE 4A: canonical contract HTTP surface
	PromotionMonitoringHandler    *promotionMonitoringHTTP.AdminMonitoringHandler // READ-ONLY Admin promotion monitoring
	PromotionMeasurementHandler   *promotionHTTP.MeasurementHandler               // CANONICAL delivery measurement ack surface (impressions/clicks)
	PromotionQualificationHandler *promotionHTTP.QualificationHandler             // CANONICAL QVI financial command surface (qualifications)
	PromotionDeliveryHandoff      *contractApp.DeliveryHandoffService             // CANONICAL contract-based selection (feed/search injectors)
	SearchHandler                 *searchHTTP.SearchHandler                       // FEDERATED SEARCH: content, users, forSales
	AdminOrderHandler             *orderHTTP.AdminOrderHandler                    // ADMIN ORDER: read-only order management

	// VERIFICATION (Phase 2 operationalization)
	VerificationHandler      *verificationHTTP.VerificationHandler      // Seller-facing: submit identity/business, status
	AdminVerificationHandler *verificationHTTP.AdminVerificationHandler // Admin-facing: pending queue, approve/reject/request_resubmission

	// MEDIA UPLOAD ÃƒÂ¢Ã¢â€šÂ¬Ã¢â‚¬Â general presigned S3 PUT URL (non-KYC)
	MediaUploadHandler *mediauploadHTTP.Handler

	// Admin / Operability handlers - ADMIN HARDENING PACK V1
	AdminHandler                     *adminHTTP.AdminHandler                            // Admin dashboard, user management, metrics
	CapabilityHandler                *capabilityHTTP.CapabilityHandler                  // Capability management endpoints
	AppealHandler                    *appealHTTP.AppealHandler                          // Appeals system for moderation
	WarningHandler                   *appealHTTP.WarningHandler                         // Warnings system for policy violations
	SupportHandler                   *supportHTTP.Handler                               // Support ticket system
	AdminPayoutHandler               *financePayoutHTTP.AdminPayoutHandler              // Admin payout operations
	AdminFinanceHandler              *financePayoutHTTP.AdminFinanceHandler             // Finance ledger export + verifier
	PlatformConfigHandler            *platformconfigHTTP.PlatformConfigHandler          // Platform configuration management
	AdminSubscriptionConfigHandler   *subscriptionHTTP.AdminSubscriptionConfigHandler   // Admin: seller subscription config CRUD
	AdminSubscriptionRecoveryHandler *subscriptionHTTP.AdminSubscriptionRecoveryHandler // Admin: manual subscription payment recovery (webhook miss)
	AdminAlertHandler                *alertHTTP.AdminAlertHandler                       // Admin alert operations
	AdminReconciliationHandler       *financePayoutHTTP.AdminReconciliationHandler      // Admin reconciliation result visibility (read-only)
	AdminPaymentMethodHandler        *paymentmethodHTTP.AdminPaymentMethodHandler       // PASS_18W: Admin payment method fee config

	// Services
	RoleChecker auth.RoleChecker

	// SLICE 1: Capability Storage Foundation
	CapabilityChecker *capability.Checker            // Capability checking service
	ActorResolver     capabilityEntity.ActorResolver // Actor resolution (role + capabilities)

	// OrderService is exposed for sibling binaries (e.g. corpus_driver
	// scenario modes) that need to invoke canonical order flows ÃƒÂ¢Ã¢â€šÂ¬Ã¢â‚¬Â
	// specifically the gateway refund initiator reachable via
	// OrderService.PaymentService().InitiateGatewayRefundForOrder.
	// Production HTTP handlers do NOT use this field; they hold their own
	// references constructed during InitServices.
	OrderService *orderApp.OrderService

	// ProjectionWorkerFull is the concrete projection worker, exposed for dev
	// tooling (e.g., corpus_driver scenario-projection) that needs RebuildAll /
	// GetProjectionStatus. HTTP routes must use ProjectionAdminHandler instead.
	ProjectionWorkerFull *worker.ProjectionWorker

	// ProjectionAdminHandler provides dev-only HTTP endpoints (status/rebuild/process).
	// Only registered in routes_core.go when cfg.IsDevelopment() is true.
	ProjectionAdminHandler *worker.ProjectionAdminHandler

	// Workers - All registered workers
	PaymentExpiryWorker     Worker
	ReconciliationWorker    Worker
	OrderAutoCompleteWorker Worker
	OutboxWorker            Worker
	ProjectionWorker        Worker
	AuctionStartWorker      Worker
	// SearchUsersReconcileWorker keeps the Elasticsearch Users index
	// convergent with PostgreSQL (watermark-free full sweep). Nil when
	// the Elasticsearch slice is disabled or unusable.
	SearchUsersReconcileWorker Worker
	// SearchForSaleReconcileWorker keeps the Elasticsearch For Sale index
	// convergent with PostgreSQL (same sweep mechanism). Nil when the
	// Elasticsearch slice is disabled or unusable.
	SearchForSaleReconcileWorker Worker
	// SearchAuctionsReconcileWorker keeps the Elasticsearch Auction index
	// convergent with PostgreSQL (same sweep mechanism). SearchAuctions is
	// Elasticsearch-authoritative (S3 cutover complete). Nil when the
	// Elasticsearch slice is disabled or unusable.
	SearchAuctionsReconcileWorker        Worker
	AuctionEndWorker                     Worker
	SystemMonitoringWorker               Worker
	PayoutWorker                         Worker
	PayoutReconciliationWorker           Worker
	NegotiationExpireWorker              Worker
	OrderOverdueReminderWorker           Worker // OVERDUE ENFORCEMENT CLOSURE
	ResolutionTimeoutWorker              Worker // Canonical 24h seller response -> admin review
	AlertDetectionWorker                 Worker // ALERT SYSTEM V1
	SellerSubscriptionExpiryWorker       Worker // SUBSCRIPTION LIFECYCLE - hourly activeÃƒÂ¢Ã¢â‚¬Â Ã¢â‚¬â„¢expired sweep
	OutboxArchivalWorker                 Worker // OUTBOX RETENTION - archives succeeded events older than RetentionDays
	OrderOverdueCancelWorker             Worker // ORDER FULFILLMENT - auto-cancels paid orders past shipment deadline
	SubscriptionReconciliationWorker     Worker // SUBSCRIPTION HARDENING - recovers orphaned subscription payments
	WithdrawalMonitoringWorker           Worker // PAYOUT MONITORING - read-only alert on stuck withdrawals
	PushRetryWorker                      Worker // Z6: PUSH RELIABILITY - retries failed FCM pushes with exponential backoff
	NotificationCleanupWorker            Worker // Z6: PUSH HYGIENE - deletes old delivery logs + expired retry entries
	ChatMediaCleanupWorker               Worker // CHAT MEDIA HYGIENE - sweeps expired PENDING chat media assets (uploads never attached)
	PostTrashPurgeWorker                 Worker // POST TRASH RETENTION - permanently deletes owner-deleted Posts after 30 days
	MediaReadinessWorker                 Worker // MEDIA READINESS - flips processing video rows to ready/failed via poster probe
	EscrowIntegrityWorker                Worker // ESCROW RECONCILIATION - shadow-rollout periodic escrow vs order check
	TotalMoneyInvariantWorker            Worker // TOTAL MONEY INVARIANT - shadow-rollout periodic ledger sum check
	SellerReputationRecomputeWorker      Worker // REPUTATION AUTHORITY - nightly rolling 90-day recompute of seller tier + reputation state
	PresenceSweeper                      Worker // PRESENCE SLICE-2: expiry sweeper ClaimDueUsersÃƒÂ¢Ã¢â‚¬Â Ã¢â‚¬â„¢SweepUserÃƒÂ¢Ã¢â‚¬Â Ã¢â‚¬â„¢PublishChanged
	PresenceSubscriber                   Worker // PRESENCE SLICE-2: cross-instance fan-out via Redis Pub/Sub
	PaymentDiscoveryWorker               Worker // REC-5: payment-centric gateway inquiry for missing webhooks
	SellerStoreImageReconciliationWorker Worker // SELLER STORE HYGIENE - periodic orphan store-photo S3 object cleanup (images/stores/)
	Rec6RefundDispatchWorker             Worker // REC-6: gateway dispatch of created refund intents (settlement axis only)
	AuctionSettlementWorker              Worker // AUCTION SETTLEMENT - waiting_settlement enforcement (violation + reschedule)
	OrderPaymentTimeoutWorker            Worker // ORDER PAYMENT TIMEOUT - unpaid order expiry complementary to PaymentExpiryWorker
	SLAEscalationWorker                  Worker // SLA ESCALATION - support ticket first-response/resolution enforcement
	IdempotencyCleanupWorker             Worker // IDEMPOTENCY HYGIENE - removes expired idempotency keys
	MediaOrphanReconciliationWorker      Worker // MEDIA HYGIENE - reclaims unreferenced S3 objects under general media prefixes
	RatingInvalidationWorker             Worker // RATING INVALIDATION - removes ratings invalidated by refunds
	PromotionFinalizationWorker          Worker // PROMOTION FINALIZATION - finishes planned promotion lifecycle transitions

	// workerLifecycle is the single authoritative worker membership record:
	// one entry per registered worker with its Worker reference, deferred
	// start closure, and shutdown order. StartWorkers and StopWorkers both
	// operate on this one collection.
	workerLifecycle []workerLifecycleEntry
}

// Worker interface for background workers
type Worker interface {
	Start()
	Stop()
	IsRunning() bool
}

// workerLifecycleEntry is one worker's single lifecycle membership record.
// stopOrder preserves the production shutdown sequence; start closure order
// in workerLifecycle preserves startup order.
type workerLifecycleEntry struct {
	worker    Worker
	start     func()
	stopOrder int
	started   bool
	stopped   bool
}

func addWorkerLifecycle(lifecycle *[]workerLifecycleEntry, worker Worker, stopOrder int, start func()) {
	*lifecycle = append(*lifecycle, workerLifecycleEntry{
		worker:    worker,
		start:     start,
		stopOrder: stopOrder,
	})
}

// searchWorkersAsWorker converts a concrete reconcile worker to the
// Worker interface WITHOUT the typed-nil-in-interface trap: a nil
// concrete worker yields a nil interface, so shutdown nil checks behave
// correctly.
func searchUsersWorkerAsWorker(w *worker.SearchUsersReconcileWorker) Worker {
	if w == nil {
		return nil
	}
	return w
}

func searchForSaleWorkerAsWorker(w *worker.SearchForSaleReconcileWorker) Worker {
	if w == nil {
		return nil
	}
	return w
}

func searchAuctionsWorkerAsWorker(w *worker.SearchAuctionsReconcileWorker) Worker {
	if w == nil {
		return nil
	}
	return w
}

// workerEnabled gates background-worker startup on the DISABLE_<NAME> env
// var so corpus-generation runs can pin a deterministic failure mode (e.g.
// halt the auto-complete worker while exercising a refund path).
//
//   - env unset                  -> defaultOn governs
//   - DISABLE_<NAME>=true|1      -> worker disabled
//   - DISABLE_<NAME>=false|0     -> worker enabled
//   - any other value            -> defaultOn governs, treated as fallback
//
// When the result is "disabled" the helper emits a structured
// `worker_disabled` log with worker name, env key, and reason source so the
// runtime posture is greppable at startup.
func workerEnabled(name string, defaultOn bool, log *zap.Logger) bool {
	envKey := "DISABLE_" + strings.ToUpper(name)
	raw := strings.TrimSpace(os.Getenv(envKey))
	disabled := !defaultOn
	source := "default"
	switch strings.ToLower(raw) {
	case "":
		// keep default
	case "1", "true", "yes", "on":
		disabled = true
		source = "env"
	case "0", "false", "no", "off":
		disabled = false
		source = "env"
	default:
		source = "default_fallback_unrecognized_value"
	}
	if disabled {
		log.Info("worker_disabled",
			zap.String("worker", name),
			zap.String("env_key", envKey),
			zap.String("source", source),
		)
		return false
	}
	return true
}

// sellerStoreImageReconciliationStartAllowed gates registration of the
// SellerStoreImageReconciliationWorker. Storage config is validated FIRST:
// an incomplete S3 presign config means every List/DELETE/HEAD would only
// ever fail, so the worker is withheld entirely (explicit warn log) rather
// than started into a guaranteed-error loop. When storage is valid, the
// standard DISABLE_<NAME> env gate applies. Default ON ÃƒÂ¢Ã¢â€šÂ¬Ã¢â‚¬Â the worker deletes
// only grace-period-expired orphan objects behind a row-level cleanup claim.
func sellerStoreImageReconciliationStartAllowed(cfg s3presign.Config, log *zap.Logger) bool {
	if err := cfg.Validate(); err != nil {
		log.Warn("SellerStoreImageReconciliationWorker not registered: invalid S3 storage configuration",
			zap.Error(err),
		)
		return false
	}
	return workerEnabled("SELLER_STORE_IMAGE_RECONCILIATION_WORKER", true, log)
}

// ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬
// DANGEROUS DORMANT WORKER GUARD
// ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬
//
// Some workers are structurally disabled because their current implementation
// uses incorrect primitives (e.g., buyer-hold escrow instead of gateway-funded)
// or depends on services that are nil-wired in the dependency graph. Enabling
// them without prerequisite fixes would cause panics, data corruption, or
// incorrect financial mutations.
//
// The guard requires BOTH:
//   1. DISABLE_<NAME>=false  (standard workerEnabled gate)
//   2. ACK_DANGEROUS_<NAME>=true  (explicit operator acknowledgment)
//
// If (1) passes but (2) is absent, the process log.Fatals at startup to
// prevent accidental enablement via a single env var flip.
// ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬

// dangerousDormantWorkers enumerates every worker that MUST NOT be enabled
// without prerequisite engineering work.  The map value is a human-readable
// prerequisite description emitted in the fatal log line.
//
// PAYMENT_EXPIRY_WORKER was REMOVED from this registry (owner-locked): it is
// a normal lifecycle mechanism, default-ON. Its scope is unpaid pending
// payments only (SQL gate `status='pending' AND expired_at < NOW()`), so it
// never settles payments, never touches escrow, and never moves money ÃƒÂ¢Ã¢â€šÂ¬Ã¢â‚¬Â the
// "gateway-funded refund" rationale that once gated it applies only to PAID
// orders, which this worker can never select.
// dangerousDormantWorkers is intentionally empty: no dormant worker with
// irreversible side effects remains. The ban-coupled order processor was
// removed (owner decision, Task 06: a ban carries no transaction authority),
// and PAYMENT_EXPIRY_WORKER was promoted to a default-ON lifecycle mechanism.
// The guard mechanism stays so a future dangerous-dormant worker can register
// an explicit operator acknowledgement here.
var dangerousDormantWorkers = map[string]string{}

// CheckDangerousDormantGuard returns a non-nil error if the named worker is
// in the dangerous-dormant registry AND the operator has not set
// ACK_DANGEROUS_<NAME>=true.  Exported for unit testing; production callers
// should use dangerousDormantGuard which log.Fatals on failure.
func CheckDangerousDormantGuard(name string) (prerequisite string, err error) {
	prereq, ok := dangerousDormantWorkers[strings.ToUpper(name)]
	if !ok {
		return "", nil // not in the dangerous list ÃƒÂ¢Ã¢â€šÂ¬Ã¢â‚¬Â no guard needed
	}
	ackKey := "ACK_DANGEROUS_" + strings.ToUpper(name)
	if strings.TrimSpace(os.Getenv(ackKey)) == "true" {
		return prereq, nil // operator explicitly acknowledged the risk
	}
	return prereq, fmt.Errorf(
		"worker %q is in the dangerous-dormant registry and cannot be enabled "+
			"without %s=true ÃƒÂ¢Ã¢â€šÂ¬Ã¢â‚¬Â prerequisite: %s",
		name, ackKey, prereq,
	)
}

// dangerousDormantGuard calls CheckDangerousDormantGuard and log.Fatals on
// failure, preventing the process from starting with a misconfigured env.
func dangerousDormantGuard(name string, log *zap.Logger) {
	prereq, err := CheckDangerousDormantGuard(name)
	if err != nil {
		log.Fatal("DANGEROUS_DORMANT_WORKER_GUARD: refusing to start",
			zap.String("worker", name),
			zap.String("required_env", "ACK_DANGEROUS_"+strings.ToUpper(name)+"=true"),
			zap.String("prerequisite", prereq),
			zap.Error(err),
		)
	}
	if prereq != "" {
		log.Warn("DANGEROUS_DORMANT_WORKER_GUARD: acknowledged ÃƒÂ¢Ã¢â€šÂ¬Ã¢â‚¬Â proceeding with caution",
			zap.String("worker", name),
			zap.String("prerequisite", prereq),
		)
	}
}

// InitServices constructs the full service / repository / handler /
// worker-instance graph that core_server runs. No background workers are
// started here ÃƒÂ¢Ã¢â€šÂ¬Ã¢â‚¬Â every `worker.Start()` call site is recorded as a closure
// in deps.workerLifecycle and invoked later by StartWorkers.
//
// PHASE 1B SPLIT (2026-05-12, mechanical refactor): formerly named
// InitDependencies; the rename + StartWorkers extraction lets corpus_driver
// reuse the canonical service graph without spinning up the worker
// goroutines that would interfere with deterministic corpus generation.
// Production startup posture is preserved because main.go now calls
// StartWorkers(deps) immediately after InitServices(...) returns.

// canonicalPromotionOperabilityAdapterForContract bridges the canonical
// target/seller operability authority to the shared commerce
// OperabilityChecker ÃƒÂ¢Ã¢â€šÂ¬Ã¢â‚¬Â the single truth used by contract queue management,
// delivery selection and qualification. The target type string values equal
// the entity.TargetType values, so the bridge is a typed cast; unknown types
// fail closed inside the checker (unknown target type), never from this
// adapter.
type canonicalPromotionOperabilityAdapterForContract struct {
	checker *promotionApp.OperabilityCheckerImpl
}

func (a *canonicalPromotionOperabilityAdapterForContract) CheckOperability(ctx context.Context, targetType string, targetID *uuid.UUID) (bool, string, error) {
	return a.checker.CheckOperability(ctx, promotionEntity.TargetType(targetType), targetID)
}
func (a *canonicalPromotionOperabilityAdapterForContract) ValidateOwnership(ctx context.Context, sellerID uuid.UUID, targetType string, targetID *uuid.UUID) error {
	return a.checker.ValidateOwnership(ctx, sellerID, promotionEntity.TargetType(targetType), targetID)
}

// registerMetrics registers c with the default Prometheus registry,
// tolerating an already-registered collector of the same type so a second
// InitServices call in one process (wiring tests) cannot panic on duplicate
// registration. Production calls InitServices exactly once per process;
// non-duplicate registration errors still panic, preserving MustRegister
// fail-fast semantics.
func registerMetrics(c prometheus.Collector) {
	if err := prometheus.Register(c); err != nil {
		var already prometheus.AlreadyRegisteredError
		if !errors.As(err, &already) {
			panic(err)
		}
	}
}

func InitServices(
	appCtx context.Context,
	db *database.DB,
	firebaseClient *firebase.Client,
	midtransClient *midtrans.Client,
	redisClient *pkgRedis.Client,
	log *logger.Logger,
	cfg *config.Config,
	schemaReady bool,
) *Dependencies {
	isProduction := cfg.IsProduction()

	// workerLifecycle is the single authoritative worker membership record:
	// each entry carries the worker, its deferred Start closure, and its
	// shutdown order so core_server starts/stops from one collection while
	// corpus_driver can leave workers dormant.
	var workerLifecycle []workerLifecycleEntry

	// ===== AUTH MODULE =====
	adminAuditLogger := audit.NewAdminAuditLoggerDB(db.Pgx().Pool())
	roleChecker := auth.NewRoleCheckerDB(db.Pgx(), adminAuditLogger)
	accountStatusChecker := auth.NewAccountStatusCheckerDB(db.Pgx())

	// ===== SLICE 1: CAPABILITY STORAGE FOUNDATION =====
	// Initialize capability repository and checker
	// This provides the foundation for fine-grained authorization
	capabilityRepository := capabilityRepo.NewCapabilityRepository(db.Pgx())
	capabilityChecker := capability.NewChecker(capabilityRepository)

	// Initialize actor resolver (combines role + capabilities)
	// Uses UserStateQuerierAdapter to load all user state atomically from database
	userStateQuerier := capability.NewUserStateQuerierAdapter(db.Pgx())
	actorResolver := capabilityInfra.NewActorResolver(capabilityRepository, userStateQuerier)

	// Phase 1: Initialize AuthHandler - Canonical auth entry point
	// POST /api/v1/auth/firebase/exchange - verifies Firebase token, creates/links user, generates JWT
	authHandler := authHTTP.NewAuthHandler(db.Pgx().Pool(), firebaseClient, &cfg.JWT, log.Logger)

	// ===== PLATFORM CONFIG MODULE =====
	platformConfigRepo := platformconfigRepo.NewPlatformConfigRepository()
	configService := platformconfigApp.NewConfigService(platformConfigRepo)

	// MANAGEMENT PRE-FIX M1: Platform Config handler with audit logging
	platformConfigHandler := platformconfigHTTP.NewPlatformConfigHandler(
		configService,
		db.Pgx(),
		log.Logger,
	)

	// ===== USER MODULE =====
	// User repository for profile service
	userRepository := userRepoImpl.NewUserRepository(db.Pgx())
	// Note: sellerRepository and sellerSubscriptionRepo are created below in SELLER MODULE
	// We need them for UserProfileService, so we'll initialize the user handler after the seller module

	// ===== PAYMENT MODULE (REPOSITORIES ONLY) =====
	// PAYMENT BOUNDARY HARDENING V1: Order repository for amount validation
	orderRepository := orderRepo.NewOrderRepository()
	paymentRepo := repository.NewPaymentRepository()
	// PASS_18V/18W: canonical payment method fee table ÃƒÂ¢Ã¢â€šÂ¬Ã¢â‚¬Â shared by buyer
	// checkout (CorePaymentHandler) and admin config (AdminPaymentMethodHandler).
	paymentMethodRepository := paymentmethodrepo.NewPaymentMethodRepository()
	// NOTE: PaymentWebhookService is constructed AFTER orderService and
	// escrowService (below) so it can receive the canonical instances.
	// Constructing it here with nil deps is what caused the original
	// MarkPaid nil-deref crash.

	// ===== SHIPPING MODULE =====
	// Wire real shipping repositories
	shippingSetupRepo := shippingRepo.NewShippingSetupRepository()
	coverageRepo := shippingRepo.NewShippingCoverageRepository()
	cityOverrideRepo := shippingRepo.NewCityOverrideRepository()
	productShippingRepo := shippingRepo.NewProductShippingSetupRepository(shippingSetupRepo)

	shippingService := shippingApp.NewShippingService(
		shippingSetupRepo,
		coverageRepo,
		cityOverrideRepo,
		productShippingRepo,
	)

	// ===== PRODUCT SHIPPING MODULE =====
	// Initialize product shipping service and handler for managing shipping options on products.
	// Ownership is validated against products.id through the canonical Product
	// repository ÃƒÂ¢Ã¢â€šÂ¬Ã¢â‚¬Â never through ForSaleRepository (which looks up for_sales.id).
	forSaleRepository := forSaleRepo.NewForSaleRepository()
	productRepository := productRepoImpl.NewProductRepository()
	productShippingService := shippingApp.NewProductShippingService(
		productRepository,
		shippingSetupRepo,
		coverageRepo,
		productShippingRepo,
		orderRepository,
	)
	productShippingHandler := shippingHTTP.NewProductShippingHandler(
		productShippingService,
		db.Pgx(),
		log.Logger,
	)

	// ===== SHIPPING MODULE (Buyer-facing) =====
	// Initialize shipping handler for checking delivery availability
	shippingHandler := shippingHTTP.NewShippingHandler(
		shippingService,
		db.Pgx(),
		log.Logger,
	)

	// ===== SHIPPING MODULE (Seller-facing) =====
	// Initialize seller shipping handler for managing shipping options
	sellerShippingService := shippingApp.NewSellerShippingService(
		shippingSetupRepo,
		coverageRepo,
		cityOverrideRepo,
		productShippingRepo,
	)
	sellerShippingHandler := shippingHTTP.NewSellerShippingHandler(
		sellerShippingService,
		db.Pgx(),
		log.Logger,
	)

	// ===== OUTBOX MODULE =====
	outboxRepository := outboxRepo.NewOutboxRepository(db.Pgx())
	var presenceService *presence.Service

	// ===== OBSERVABILITY: AUDIT EVENT SYSTEM =====
	// Initialize audit event repository and service
	// This provides comprehensive logging of all critical business events
	auditEventRepository := auditRepo.NewAuditEventRepository()
	auditService := auditApp.NewAuditService(auditEventRepository, db.Pgx(), log.Logger)

	// Wire up audit service for payment repository
	paymentRepo.SetAuditService(auditService)

	// PaymentWebhookService audit wiring is performed after construction below.

	// ===== CONTENT REPOSITORIES =====
	// E3.3 ÃƒÂ¢Ã¢â€šÂ¬Ã¢â‚¬Â Content repository is constructed eagerly here because
	// CommentService.AddComment depends on it via contentRepo.GetByID to
	// validate the target content (status check + author lookup for
	// notifications). The prior stale TODO claimed an interface mismatch,
	// but PostRepository.GetByID has long returned (*entity.Content,
	// error) ÃƒÂ¢Ã¢â€šÂ¬Ã¢â‚¬Â exactly what AddComment expects ÃƒÂ¢Ã¢â€šÂ¬Ã¢â‚¬Â and the same constructor
	// is consumed by content_service.go and like_service.go
	// without issue. The previous wiring passed
	// nil into NewCommentService for this slot, causing every POST
	// /api/v1/posts/:id/comments to panic with a nil-pointer
	// dereference at AddComment:100 (s.contentRepo.GetByID).
	postRepo := postrepo.NewPostRepository()

	// ===== ORDER MODULE =====
	// CANONICAL: Initialize escrow service ÃƒÂ¢Ã¢â€šÂ¬Ã¢â‚¬Â the single authority for escrow
	// lifecycle operations (create/release/refund/partial-refund).
	escrowService := escrowApp.NewEscrowService(db.Pgx(), log.Logger)

	orderService := orderApp.NewOrderService(accountStatusChecker, shippingService, outboxRepository, configService, roleChecker, actorResolver, auditService, productShippingRepo, escrowService, nil) // shippingQuoteService - will be set later
	// Gateway-aware release: wire finance ledger recorder into the order
	// payment service so OrderCompletionService.Complete can book
	// SELLER_PAYABLE / PLATFORM_REVENUE / GATEWAY_CLEARING ledger entries.
	orderService.PaymentService().SetFinanceReleaseRecorder(financeApp.NewFinanceService())
	projectionRepo := projection.NewRepository(db.Pgx())
	projectionEnabled := workerEnabled("PROJECTION_WORKER", false, log.Logger)
	orderQueryService := orderApp.NewOrderQueryService(projectionRepo, projectionEnabled)

	// ===== PAYMENT WEBHOOK SERVICE =====
	// Constructed AFTER orderService and escrowService so it receives the
	// canonical instances. Constructing earlier with nil deps was the root
	// cause of the original MarkPaid nil-deref crash.
	paymentWebhookService := paymentApp.NewPaymentWebhookService(
		db.Pgx(),
		midtransClient,
		orderService,
		escrowService,
		log.Logger,
	)
	paymentWebhookHandler := paymentHTTP.NewPaymentWebhookHandler(
		paymentWebhookService,
		log.Logger,
	)
	// Wire up audit service for payment webhook service (includes settlement service)
	paymentWebhookService.SetAuditService(auditService)

	// Wire FinanceService for gateway-funded settlement booking (TASK 39E).
	// Records DR GATEWAY_CLEARING / CR BANK_SETTLEMENT inside the same
	// webhook tx as MarkAsSettlement and CreateEscrowFromGatewaySettlement.
	settlementFinanceService := financeApp.NewFinanceService()
	settlementFinanceService.SetLogger(log.Logger)

	canonicalFinalizationService := paymentApp.NewCanonicalFinalizationService(
		settlementFinanceService,
		orderService,
		escrowService,
		log.Logger,
	)
	canonicalFinalizationService.SetAuditService(auditService)
	paymentWebhookService.SetCanonicalFinalizationService(canonicalFinalizationService)
	paymentWebhookService.SetFinanceService(settlementFinanceService)

	// ===== REFUND MODULE (TASK 34 / Phase 2a) =====
	//
	// Construct the canonical RefundService singleton AFTER orderService,
	// escrowService, and outboxRepository ÃƒÂ¢Ã¢â€šÂ¬Ã¢â‚¬Â those are its required deps ÃƒÂ¢Ã¢â€šÂ¬Ã¢â‚¬Â
	// and AFTER paymentWebhookService so we can hand the refund service to
	// the webhook dispatcher in the same place.
	//
	// SetGatewayClient wires the refund-orchestration surface
	// (RefundService.InitiateGatewayRefund). All escrows are gateway-funded
	// under the canonical model; the legacy non-gateway escrow kill-switch has
	// been demolished.
	//
	// SAFETY: SetRefundService on the webhook dispatcher means refund
	// webhook acks now reach RefundService.HandleGatewayRefundAck. That
	// method updates the refund row's gateway_status / gateway_refund_id
	// and emits a money.refund_succeeded outbox event ÃƒÂ¢Ã¢â€šÂ¬Ã¢â‚¬Â it performs NO
	// financial mutation in this phase.
	refundService := refundApp.NewRefundService(
		escrowService,
		outboxRepository,
	)
	refundService.SetOrderRefundStatusSyncer(orderService)
	refundService.SetGatewayClient(midtransClient, log.Logger)
	// REC-6 SLICE 2: wire the transaction runner so the refund service can
	// act as the refund DISPATCH authority (DispatchPendingRec6Refunds):
	// claim intents in a short tx, call the gateway with NO locks held, and
	// persist the outcome in its own short tx.
	refundService.SetTxRunner(db)
	// PHASE 2B (TASK 41): wire FinanceService so refund.success webhooks
	// book the canonical reversal ledger transaction in the same tx as the
	// gateway-status flip. Reuse a fresh FinanceService instance with the
	// shared logger so observability events surface in the standard pipeline.
	refundReversalFinance := financeApp.NewFinanceService()
	refundReversalFinance.SetLogger(log.Logger)
	refundService.SetFinanceReverser(refundReversalFinance)
	paymentWebhookService.SetRefundService(refundService)
	// CANONICAL REFUND CONVERGENCE: wire RefundService back into the order
	// payment service so every PAID refund path (timeout / manual
	// / expire-with-escrow) dispatches the gateway refund + creates the
	// canonical Refund row in the same tx as the local state move. Without
	// this wire, InitiateGatewayRefundForOrder fails closed and the order
	// flow refuses to advance ÃƒÂ¢Ã¢â€šÂ¬Ã¢â‚¬Â preferring an audible failure over a silent
	// escrow-flip-only "refund".
	orderService.PaymentService().SetGatewayRefundInitiator(refundService)
	// MONEY-SAFETY: wire the refund repository as the canonical refund release
	// guard so OrderCompletionService.Complete blocks release while a refund
	// must still be respected (buyer-owed money not settled at the gateway, or
	// an open refund decision inside the order's own refund window). Without
	// this wire, completion fails closed ÃƒÂ¢Ã¢â€šÂ¬Ã¢â‚¬Â escrow is never released unchecked.
	orderService.SetRefundReleaseGuard(refundRepoImpl.NewRefundRepository())
	// CANONICAL RESOLUTION GUARD for refund intake: refund requests are
	// refused while a Resolution Case is active. Without this wire, intake
	// fails closed.
	refundService.SetResolutionCaseGuard(resolutionRepo.NewResolutionCaseRepository())

	// ===== SUPPORT REPOSITORY =====
	// Initialize support repository (used by SLA escalation worker)
	supportRepo := supportInfraRepo.NewSupportRepository()

	// CANONICAL ORDER RESOLUTION: one case authority for every order problem.
	resolutionService := resolutionApp.NewService(
		db.Pgx(),
		resolutionRepo.NewResolutionCaseRepository(),
		orderRepo.NewOrderRepository(),
		escrowService,
		&resolutionRefundAdapter{refunds: refundService},
		orderService,
		outboxRepository,
	)
	resolutionService.SetLogger(log.Logger)
	refundService.SetResolutionSettler(resolutionService)
	orderService.SetResolutionCaseGuard(resolutionService)
	resolutionHandler := resolutionHTTP.NewHandler(resolutionService)
	adminResolutionHandler := resolutionHTTP.NewAdminHandler(resolutionService, adminAuditLogger)

	// ===== PRICING TOKEN MODULE =====
	// Initialize pricing token service (needed by order handler)
	pricingTokenService := pricingtokenapp.NewPricingTokenService(configService)
	pricingTokenHandler := pricingtokenHTTP.NewPricingTokenHandler(
		configService,
		db.Pgx(),
		log.Logger,
	)

	// Create order handler - includes refund service for buyer protection paths
	orderHandler := orderHTTP.NewOrderHandler(
		orderQueryService,
		orderService,
		refundService,
		pricingTokenService,
		roleChecker,
		db.Pgx(),
		log.Logger,
	)
	// CANONICAL PRE-ORDER PAYMENT METHOD BINDING (Phase 2): resolve the buyer's
	// selected method at order creation and bind the agreed fee onto the order.
	orderHandler.SetPaymentMethodRepo(paymentMethodRepository)
	orderHandler.SetResolutionService(resolutionService)

	// Create admin order handler - read-only admin order management
	adminOrderHandler := orderHTTP.NewAdminOrderHandler(
		orderQueryService,
		db.Pgx(),
		log.Logger,
	)

	// ===== AUCTION MODULE =====
	auctionRepository := auctionRepo.NewAuctionRepository()
	// The auction service needs the address repository to resolve the winner's
	// primary shipping address for Case A/B seller-quote classification at
	// auction end. Declared here (before the For Sale module) so both can share
	// the same instance.
	addressRepository := addressRepoImpl.NewAddressRepository()
	auctionService := auctionApp.NewAuctionService(
		accountStatusChecker,
		shippingService,
		shippingSetupRepo,
		coverageRepo,
		productShippingRepo,
		outboxRepository,
		configService,
		roleChecker,
		addressRepository,
		log.Logger,
	)
	auctionService.SetProductRepo(productRepoImpl.NewProductRepository())
	// CANONICAL PRODUCT VIEW authority (shared by For Sale and Auction detail).
	productViewRepo := productViewRepoImpl.NewProductViewRepository()
	auctionHandler := auctionHTTP.NewAuctionHandler(auctionService, productRepoImpl.NewProductRepository(), pricingTokenService, db.Pgx(), log.Logger, productViewRepo)
	// Creation-intent idempotency (same authority as Content create): claim
	// inside the create tx so retries of one intent never mint a second auction.
	auctionHandler.SetIdempotencyRepository(idempotencyRepoPkg.NewRepository())
	// PASS_5B: admin emergency auction cancel/override (governance authority,
	// not seller authority). Reuses the same auctionService and adminAuditLogger
	// singleton as every other admin money/trust-adjacent handler.
	adminAuctionHandler := auctionHTTP.NewAdminAuctionHandler(auctionService, db.Pgx(), adminAuditLogger, log.Logger)

	// ===== SAVED ITEM MODULE (for_sale + auction) =====
	savedItemService := savedItemApp.NewSavedItemService(accountStatusChecker)
	savedItemRepo := savedItemRepoImpl.NewSavedItemRepository(db.Pgx())
	savedItemService.SetSavedItemRepository(savedItemRepo)
	savedItemService.SetAuctionRepository(*auctionRepository)
	savedItemService.SetDB(db.Pgx())
	savedItemHandler := savedItemHTTP.NewSavedItemHandler(
		savedItemService,
		db.Pgx(),
		log.Logger,
	)

	// ===== BIDDING MODULE =====
	// Initialize bidding service - read-only aggregation of user's auction bids
	biddingService := biddingApp.NewBiddingService()
	biddingHandler := biddingHTTP.NewBiddingHandler(biddingService, db.Pgx(), log.Logger)

	// ===== SHIPPING QUOTE REPOSITORY =====
	// Initialize shipping quote repository early for forSale service dependency
	// The service will be initialized later after chat service is available
	shippingQuoteRepository := shippingQuoteRepo.NewShippingQuoteRepository()

	// ===== FOR SALE MODULE =====
	forSaleService := forSaleApp.NewForSaleService(forSaleApp.ForSaleServiceDependencies{
		ForSaleRepo:         forSaleRepository,
		ProductRepo:         productRepoImpl.NewProductRepository(),
		OutboxRepo:          outboxRepository,
		RoleChecker:         roleChecker,
		ShippingSetupRepo:   shippingSetupRepo,
		ProductShippingRepo: productShippingRepo,
		CoverageRepo:        coverageRepo,
		ShippingQuoteRepo:   shippingQuoteRepository,
		AddressRepo:         addressRepository,
		ChatRepo:            chatRepo.NewChatRepository(),
	})
	forSaleHandler := forSaleHTTP.NewForSaleHandler(
		forSaleService,
		db.Pgx(),
		log.Logger,
		orderRepository,
		// DEAL BINDING: detail wire resolves the viewer's settleable deal.
		negotiationInfraRepo.NewNegotiationRepository(),
		// CANONICAL PRODUCT VIEW authority (shared with Auction detail).
		productViewRepo,
	)
	// Creation-intent idempotency (same authority as Content create): claim
	// inside the create tx so retries of one intent never mint a second for_sale.
	forSaleHandler.SetCreateForSaleUseCase(forSaleApp.NewCreateForSaleUseCase(db.Pgx(), forSaleService, idempotencyRepoPkg.NewRepository()))

	// ===== SOCIAL REPOSITORY =====
	// Create social repository for block filtering in comments and notifications
	// This must be created early as it's used by multiple services
	blockChecker := socialRepo.NewSocialRepository()

	// ===== CHAT MODULE =====
	// Create shared rate limiter for chat and realtime
	chatRateLimiter := pkgRate.NewRateLimiter()

	// Create realtime metrics (shared between hub and chat service)
	realtimeMetrics := monitoring.NewRealtimeMetrics()
	registerMetrics(realtimeMetrics)
	if redisClient != nil {
		presenceService = presence.NewService(
			db.Pgx(),
			presence.NewRedisRepository(redisClient, log.Logger),
			presence.NewDBRepository(db.Pgx()),
			log.Logger,
			outboxRepository,
		)
	}

	// accountStatusChecker (already declared above) is passed to chat and negotiation services.

	// ===== NEGOTIATION MODULE =====
	// Initialize negotiation repository
	negotiationForSaleRepo := forSaleRepo.NewForSaleRepository()

	// Initialize negotiation service
	// NEGOTIATION LIFECYCLE HARDENING: Negotiations are time-bound agreements that do NOT reserve stock
	// BLOCK ENFORCEMENT: the canonical social repository is passed directly.
	// The service holds the pair advisory lock and checks the block inside
	// the session-insert transaction (never a pre-check on another
	// connection), so check and insert are atomic against concurrent Block.
	negotiationService := negotiationApp.NewNegotiationService(
		db.Pgx(),               // Use pkg/db.DB type
		negotiationForSaleRepo, // For validation
		outboxRepository,       // For event emission
		accountStatusChecker,   // Account status enforcement
		blockChecker,           // Block enforcement: denies new negotiation when block exists
		log.Logger,             // For logging
	)

	// Initialize negotiation expire worker
	// Automatically expires negotiations after their expires_at time
	negotiationExpireWorker := negotiationWorker.NewNegotiationExpireWorker(
		negotiationService,
		log.Logger,
		negotiationWorker.DefaultNegotiationExpireConfig(),
	)
	// Default ON: write-time expiry prevents stale accepted negotiations from being checked out.
	// Disable: DISABLE_NEGOTIATION_EXPIRE_WORKER=true
	if workerEnabled("NEGOTIATION_EXPIRE_WORKER", true, log.Logger) {
		addWorkerLifecycle(&workerLifecycle, negotiationExpireWorker, 11, func() {
			negotiationExpireWorker.Start()
			log.Info("NegotiationExpireWorker ENABLED",
				zap.Duration("poll_interval", negotiationWorker.DefaultNegotiationExpirePollInterval),
			)
		})
	}

	chatOrderOwnershipReader := &chatOrderOwnershipAdapter{orderRepo: orderRepository}
	chatService := chatApp.NewServiceWithDefaults(db.Pgx(), outboxRepository, chatRateLimiter, realtimeMetrics, accountStatusChecker, chatOrderOwnershipReader, log.Logger)
	// TASK_4.2 ÃƒÂ¢Ã¢â€šÂ¬Ã¢â‚¬Â THE single canonical notification.updated emission point.
	// Every committed notification-state mutation (HTTP mark-read /
	// mark-all / delete, and the chat-room-read notification sync) emits
	// through this one helper inside the mutation transaction. Realtime is
	// a delivery signal only; CountUnread stays the badge authority.
	notifMutationEmitter := &notificationpkg.MutationRealtimeEmitter{
		Outbox:  outboxRepository,
		Counter: notificationRepoImpl.NewNotificationRepository(),
	}
	// TASK 3 ÃƒÂ¢Ã¢â€šÂ¬Ã¢â‚¬Â CHAT READ COMPLETES CHAT NOTIFICATIONS (one transaction):
	// POST /chat/rooms/:id/read marks this room's chat_message notifications
	// read in the same tx as the chat read-state upsert, so the mobile client
	// needs a single mutation (no second /notifications/read-by-entity call).
	// TASK_4.2: if that sync flips notification state, it also emits
	// notification.updated through the canonical emitter.
	chatService.SetChatNotificationReadSyncer(&notificationpkg.ChatRoomReadSyncer{
		Repo:            notificationRepoImpl.NewNotificationRepository(),
		MutationEmitter: notifMutationEmitter,
	})
	// N6: the deleted POST /chat/rooms/:room_id/order endpoint was the only
	// consumer of orderService/pricingTokenService in the chat handler.
	chatHandler := chatHTTP.NewHandler(
		chatService,
		negotiationService,
		accountStatusChecker,
		db.Pgx(),
		log.Logger,
	)
	// Canonical Chat resource-projection wiring: the adapter maps a message's
	// resource occurrence onto the direct resource identity and delegates the
	// projection to the ONE canonical resolver (the same one feed / content
	// detail / search / comment / share preview use). Chat owns the
	// messageÃƒÂ¢Ã¢â‚¬Â Ã¢â‚¬â„¢identity mapping only ÃƒÂ¢Ã¢â€šÂ¬Ã¢â‚¬Â never visibility, access or payload
	// assembly, and never Commerce business authority.
	chatHandler.SetResourceProjectionResolver(newChatResourceProjectionAdapter(db.Pgx()))

	// Public OG share metadata endpoints (unauthenticated).
	ogHandler := ogHTTP.NewHandler(db.Pgx())

	// ===== DISCOUNT MODULE =====
	discountHandler := discountHTTP.NewDiscountHandler(
		db.Pgx(),
		roleChecker,
		log.Logger,
	)

	// ===== REALTIME MODULE =====
	// Initialize the realtime hub with metrics (singleton for connection management)
	realtimeHub := realtime.NewHubWithMetrics(log.Logger, realtimeMetrics)

	// CHAT-3: DatabaseRoomAuthorizer ÃƒÂ¢Ã¢â€šÂ¬Ã¢â‚¬Â membership check for subscribe governance gate.
	// Uses dedicated repo instances (reads only; no transaction shared with request path).
	realtimeChatRepo := chatRepo.NewChatRepository()
	realtimeOrderRepo := orderRepo.NewOrderRepository()
	realtimeRoomAuthorizer := realtime.NewDatabaseRoomAuthorizer(db.Pgx(), realtimeChatRepo, realtimeOrderRepo, log.Logger)

	// CHAT-3: SubscribeGate ÃƒÂ¢Ã¢â€šÂ¬Ã¢â‚¬Â wraps roomAuthorizer + accountStatusChecker + pure evaluator.
	// Mandatory governance gate; called in ReadPump before every hub.Subscribe().
	realtimeSubscribeGate := realtime.NewSubscribeGate(realtimeRoomAuthorizer, accountStatusChecker, log.Logger)

	// Initialize the realtime WebSocket handler with the subscribe governance gate.
	// PRESENCE-SLICE-1: wire canonical presence lease authority so every
	// authenticated WS session acquires exactly one Redis lease.
	// presenceService is non-nil when Redis is available (production truth);
	// nil only when Redis client is absent (test/dev without Redis).
	// CLOSURE GATE 2: production boot must fail if presence is unavailable;
	// authenticated WS must never run without a lease.
	if isProduction && presenceService == nil {
		log.Fatal("presence service required in production: redis unavailable ÃƒÂ¢Ã¢â€šÂ¬Ã¢â‚¬Â authenticated WS requires presence lease",
			zap.String("gate", "PRESENCE-SLICE-1"),
			zap.Bool("redis_available", redisClient != nil),
		)
	}
	realtimeHandler := realtime.NewHandler(realtimeHub, realtimeSubscribeGate, chatRateLimiter, log.Logger, presenceService)

	// Presence initial-state handler (Slice-4) ÃƒÂ¢Ã¢â€šÂ¬Ã¢â‚¬Â thin transport over BuildSnapshot
	presenceHandler := presenceHTTP.NewHandler(presenceService, log.Logger)

	// Session revocation ÃƒÂ¢Ã¢â‚¬Â Ã¢â‚¬â„¢ realtime eviction authority. The auth/user domains
	// keep the business rule (which sessions are revoked); the Hub only closes
	// the matching live sockets. Local-instance eviction only; multi-instance
	// fan-out is a separate deployment concern.
	authHandler.SetSessionEvictor(realtimeHub)

	// Realtime is an EFFECT of the canonical outbox worker, not a second
	// consumer. The dispatcher is the WS formatter/router; the worker claims
	// the outbox row once and invokes this effect alongside every other
	// registered effect.
	realtimeDispatcher := realtime.NewDispatcher(
		realtimeHub,
		accountStatusChecker,
		log.Logger,
	)

	// ===== PRESENCE MODULE ÃƒÂ¢Ã¢â€šÂ¬Ã¢â‚¬Â SLICE 2 =====
	// Cross-instance fan-out + expiry sweeper.
	// Both use canonical presenceService and realtimeHub; no second authority.
	var presenceSweeper Worker
	var presenceSubscriber Worker
	if presenceService != nil {
		innerSweeper := presence.NewSweeper(presenceService, log.Logger)
		innerSubscriber := realtime.NewPresenceSubscriber(presenceService, realtimeHub, log.Logger)
		presenceSweeper = innerSweeper
		presenceSubscriber = innerSubscriber
		if workerEnabled("PRESENCE_SWEEPER", true, log.Logger) {
			addWorkerLifecycle(&workerLifecycle, innerSweeper, 29, func() {
				innerSweeper.Start()
				log.Info("PresenceSweeper ENABLED ÃƒÂ¢Ã¢â€šÂ¬Ã¢â‚¬Â expiry to presence.changed",
					zap.Duration("interval", presence.PresenceWorkerInterval),
					zap.Int("batch", presence.PresenceMaxClaimBatch),
				)
			})
		}
		if workerEnabled("PRESENCE_SUBSCRIBER", true, log.Logger) {
			addWorkerLifecycle(&workerLifecycle, innerSubscriber, 30, func() {
				innerSubscriber.Start()
				log.Info("PresenceSubscriber ENABLED ÃƒÂ¢Ã¢â€šÂ¬Ã¢â‚¬Â RedisÃƒÂ¢Ã¢â‚¬Â Ã¢â‚¬â„¢Hub fan-out",
					zap.String("channel", presence.RedisEventsChannel),
				)
			})
		}
	} else {
		log.Warn("Presence module disabled: nil presenceService (Redis unavailable ÃƒÂ¢Ã¢â€šÂ¬Ã¢â‚¬Â non-production or test)")
	}

	// ===== SELLER MODULE =====
	// Initialize seller and subscription repositories
	sellerRepository := sellerRepoImpl.NewSellerRepository()
	sellerSubscriptionRepo := subscriptionRepoImpl.NewSellerSubscriptionRepository()

	// Initialize subscription service
	subscriptionService := subscriptionApp.NewSubscriptionService(
		db,
		sellerSubscriptionRepo,
		sellerRepository,
	)

	// Initialize onboarding validation service (SINGLE SOURCE OF TRUTH)
	// Used by both payment flow and onboarding endpoint to ensure consistent validation
	onboardingService := subscriptionApp.NewSellerOnboardingService(
		userRepoImpl.NewUserRepository(db.Pgx()),
		sellerRepository,
		addressRepository,
	)

	// Initialize subscription payment service with STRICT MODE onboarding validation
	subscriptionPaymentService := subscriptionApp.NewSellerSubscriptionPaymentService(
		db,
		paymentRepo,
		sellerSubscriptionRepo,
		sellerRepository,
		userRepoImpl.NewUserRepository(db.Pgx()),
		onboardingService, // ÃƒÂ¢Ã¢â‚¬Â Ã‚Â SINGLE SOURCE OF TRUTH for validation
		financeApp.NewFinanceService(),
		outboxRepo.NewOutboxRepository(db.Pgx()),
	)

	// Inject subscription payment service into payment webhook service
	// This enables STRICT MODE: no subscription payment without complete onboarding
	paymentWebhookService.SetSubscriptionPaymentService(subscriptionPaymentService)

	// ONE canonical Snap creation authority, shared by the order/billing handler
	// and the seller subscription handler.
	snapService := paymentApp.NewSnapService(midtransClient, cfg.App.FrontendURL)

	// Initialize seller handler
	sellerHandler := sellerHTTP.NewSellerHandler(
		subscriptionService,
		db.Pgx(),
		log.Logger,
		userRepoImpl.NewUserRepository(db.Pgx()),
		sellerRepoImpl.NewSellerRepository(),
		onboardingService, // ÃƒÂ¢Ã¢â‚¬Â Ã‚Â SINGLE SOURCE OF TRUTH for validation
		paymentRepo,
		snapService,
		sellerSubscriptionRepo,
	)

	// Wire the canonical configured seller withdrawal fee into the seller
	// earnings surface (same authority as WithdrawService).
	sellerHandler.SetWithdrawalFeeProvider(configService)

	// Wire the canonical payment method authority into subscription payment
	// initiation (PMF-02: universal payment-method fee convergence).
	sellerHandler.SetPaymentMethodRepository(paymentMethodRepository)

	// Admin handler for seller subscription config (singleton row read/update)
	adminSubscriptionConfigHandler := subscriptionHTTP.NewAdminSubscriptionConfigHandler(
		sellerSubscriptionRepo,
		db.Pgx(),
		log.Logger,
	)

	// PASS_18W: Admin handler for payment method fee config (list/get/update/preview)
	adminPaymentMethodHandler := paymentmethodHTTP.NewAdminPaymentMethodHandler(
		paymentMethodRepository,
		db.Pgx(),
		log.Logger,
	)

	// Admin handler for manual subscription payment recovery (webhook miss scenario)
	adminSubscriptionRecoveryHandler := subscriptionHTTP.NewAdminSubscriptionRecoveryHandler(
		subscriptionPaymentService,
		db.Pgx(),
		log.Logger,
	)

	// ===== USER PROFILE SERVICE (moved here after seller repositories are available) =====
	// UserProfileService handles cross-domain composition for user profiles
	// It orchestrates between user, seller, and subscription domains
	userProfileService := userApp.NewUserProfileService(
		userRepository,
		sellerRepository,
		sellerSubscriptionRepo,
		outboxRepository,
		firebaseClient,
		db.Pgx(),
	)
	// Account self-deletion revokes every refresh session; close those live
	// sockets immediately through the same realtime eviction authority.
	userProfileService.SetSessionEvictor(realtimeHub)

	// User handler for profile endpoints - now uses service layer
	userHandler := userHTTP.NewUserHandler(userProfileService, db.Pgx(), log.Logger)

	// ===== REPOSITORIES =====
	// tradeRepository := tradeRepoImpl.NewTradeRepository()
	// ratingRepository := ratingRepoImpl.NewTradeRatingRepository()

	// =====================================================================
	// WORKERS - Initialize ALL workers
	// =====================================================================
	//
	// Worker enablement is gated by `DISABLE_<NAME>` env vars (see
	// workerEnabled below). The gate exists so corpus-generation runs can
	// deterministically pin a failure mode (e.g. halt the auto-complete
	// worker while exercising a refund path). Defaults reflect current
	// production posture; flipping the env var inverts the default.

	// 1. Payment Expiry Worker
	//
	// LIFECYCLE MECHANISM (owner-locked): every unpaid order that passes its
	// payment window MUST automatically become expired ÃƒÂ¢Ã¢â€šÂ¬Ã¢â‚¬Â whether or not a
	// payment row was ever started. Default ON like OrderPaymentTimeoutWorker;
	// the two workers cover complementary populations (this one: orders WITH
	// a payment row; the timeout worker: orphan orders WITHOUT one) and never
	// overlap (its SQL excludes rows this worker owns).
	//
	// SCOPE BOUNDARY: only pending (unpaid) payments past expired_at. It
	// cannot select settled/capture payments, never touches escrow, never
	// writes the ledger, and never initiates a gateway refund ÃƒÂ¢Ã¢â€šÂ¬Ã¢â‚¬Â Expire() on
	// an unpaid order is a pure status flip (no escrow row exists).
	// Emergency off-switch: DISABLE_PAYMENT_EXPIRY_WORKER=true.
	paymentExpiryWorker := worker.NewPaymentExpiryWorker(
		db,
		orderService,
		log.Logger,
		worker.Config{
			PollInterval: 1 * time.Minute,
			BatchSize:    100,
		},
	)
	paymentExpiryWorkerIntended := workerEnabled("PAYMENT_EXPIRY_WORKER", true, log.Logger)
	if paymentExpiryWorkerIntended {
		addWorkerLifecycle(&workerLifecycle, paymentExpiryWorker, 1, func() {
			paymentExpiryWorker.Start()
			log.Info("PaymentExpiryWorker started",
				zap.Duration("poll_interval", 1*time.Minute),
				zap.Int("batch_size", 100),
			)
		})
	} else {
		log.Warn("PaymentExpiryWorker disabled by operator ÃƒÂ¢Ã¢â€šÂ¬Ã¢â‚¬Â orders with payment rows will remain pending_payment after their payment window expires",
			zap.String("emergency_off_switch", "DISABLE_PAYMENT_EXPIRY_WORKER=true"),
		)
		_ = paymentExpiryWorker
	}

	// 1b. Order Payment Timeout Worker - Expires orphan pending_payment orders
	//
	// COMPLEMENTARY to PaymentExpiryWorker:
	// - PaymentExpiryWorker scans payments table ÃƒÂ¢Ã¢â‚¬Â Ã¢â‚¬â„¢ handles orders WITH payment rows.
	// - This worker scans orders table ÃƒÂ¢Ã¢â‚¬Â Ã¢â‚¬â„¢ handles orders WITHOUT payment rows
	//   (buyer created order but never called /checkout/payment).
	//
	// Delegates to OrderService.Expire() for all business logic (stock restore,
	// outbox events). No gateway call expected because no payment
	// was ever made.
	orderPaymentTimeoutWorker := worker.NewOrderPaymentTimeoutWorker(
		db,
		orderService,
		log.Logger,
		worker.DefaultOrderPaymentTimeoutConfig(),
	)
	orderPaymentTimeoutWorkerIntended := workerEnabled("ORDER_PAYMENT_TIMEOUT_WORKER", true, log.Logger)
	if orderPaymentTimeoutWorkerIntended {
		addWorkerLifecycle(&workerLifecycle, orderPaymentTimeoutWorker, 2, func() {
			orderPaymentTimeoutWorker.Start()
			log.Info("OrderPaymentTimeoutWorker started",
				zap.Duration("poll_interval", worker.DefaultPaymentTimeoutPollInterval),
				zap.Int("batch_size", worker.DefaultPaymentTimeoutBatchSize),
			)
		})
	}

	// 2. Reconciliation Worker - MOVED below after all dependencies are initialized

	// 3. Order Auto-Complete Worker - Completes orders after auto_release_at deadline
	//
	// BUSINESS RULE: Auto-complete timer starts when seller marks order as shipped.
	// Buyer has 5 days to confirm or dispute.
	// Buyer may extend once (+3 days) near expiry.
	//
	// SAFETY GUARDS (enforced in OrderService.Complete):
	// - status = 'shipped' (timer starts at shipped)
	// - Only processes orders with no active Resolution Case
	// - Only processes paid orders with a holding escrow row (canonical authority)
	orderAutoCompleteWorker := worker.NewOrderAutoCompleteWorker(
		db,
		orderService,
		log.Logger,
		worker.DefaultOrderAutoCompleteConfig(),
	)
	if workerEnabled("ORDER_AUTO_COMPLETE_WORKER", true, log.Logger) {
		addWorkerLifecycle(&workerLifecycle, orderAutoCompleteWorker, 8, func() {
			orderAutoCompleteWorker.Start()
			log.Info("OrderAutoCompleteWorker started",
				zap.Duration("poll_interval", worker.DefaultAutoCompletePollInterval),
				zap.Int("batch_size", worker.DefaultAutoCompleteBatchSize),
			)
		})
	}

	// =============================================================================
	// MONITORING & METRICS ÃƒÂ¢Ã¢â€šÂ¬Ã¢â‚¬Â constructed BEFORE workers so SetMetricsRecorder
	// happens-before the worker's run() goroutine reads w.metrics. This avoids a
	// data race on the metrics pointer and ensures the very first batch is
	// already attributable.
	// =============================================================================
	monitoringService := monitoring.NewMonitoringService(db.Pgx().Pool(), log.Logger)
	systemHealthHandler := monitoring.NewSystemHealthHandler(monitoringService, realtimeHub)

	// Read-only metrics collector that exposes system health as Prometheus
	// metrics AND accepts sink-only hooks from outbox/projection workers.
	metricsCollector := monitoring.NewMetricsCollector(monitoringService)
	registerMetrics(metricsCollector)

	// 4. Outbox Worker
	//
	// OUTBOX_MAX_ATTEMPTS env override lowers the canonical retry cap (default
	// 20) so corpus-generation runs can reach dead_letter through the natural
	// retry-exhaustion path in handleFailureInTx within a bounded time
	// window. Production posture is preserved when the env is unset.
	outboxCfg := worker.DefaultOutboxWorkerConfig()
	if raw := strings.TrimSpace(os.Getenv("OUTBOX_MAX_ATTEMPTS")); raw != "" {
		if v, parseErr := strconv.Atoi(raw); parseErr == nil && v > 0 {
			outboxCfg.MaxAttempts = v
			log.Info("outbox_max_attempts_override",
				zap.Int("max_attempts", v),
				zap.String("source", "env"),
			)
		} else {
			log.Warn("outbox_max_attempts_invalid_ignored",
				zap.String("value", raw),
			)
		}
	}
	outboxWorker := worker.NewOutboxWorker(
		db.Pgx(),
		log.Logger,
		outboxCfg,
	)
	// Attach metrics sink BEFORE Start so the worker's polling goroutine
	// observes a non-nil recorder from its first poll onward.
	outboxWorker.SetMetricsRecorder(metricsCollector)

	// O2B-P1: OrderAutoCompleteWorker liveness ÃƒÂ¢Ã¢â€šÂ¬Ã¢â‚¬Â constructed above metricsCollector
	// so wired here after the collector is ready.
	orderAutoCompleteWorker.SetMetricsRecorder(metricsCollector)
	addWorkerLifecycle(&workerLifecycle, outboxWorker, 18, func() {
		outboxWorker.Start()
		log.Info("OutboxWorker ENABLED - Safe activation mode")
	})

	// =============================================================================
	// OUTBOX WORKER ÃƒÂ¢Ã¢â€šÂ¬Ã¢â‚¬Â SAFE ACTIVATION PLAN
	// =============================================================================
	//
	// STEP 1: Enable worker with LIMITED handlers (safe activation mode)
	// - Worker processes events from outbox table
	// - Only enabled handlers will execute
	// - Comment/uncomment handlers below to control activation
	//
	// ACTIVATION PLAN:
	// - STEP 1: Worker enabled, ALL handlers DISABLED (test infrastructure)  [DONE]
	// - STEP 2: Enable negotiation handlers (chat integration)                [DONE]
	// - STEP 3: Enable notification handlers (push/in-app)                   [DONE ÃƒÂ¢Ã¢â€šÂ¬Ã¢â‚¬Â NOTIFICATION-ACTIVATION-1]
	// - STEP 4: Enable moderation handlers (content soft-delete)
	// - STEP 5: Enable promotion handlers (auto-stop)
	// - STEP 6: Enable risk handlers (scoring)
	// - STEP 7: Enable user ban handler (safe refunds)
	//
	// MONITORING:
	// - Check logs for "Event processed successfully"
	// - Monitor outbox table for stuck events
	// - Verify no duplicate effects
	// (the corresponding `OutboxWorker ENABLED` log moved into the deferred
	//  startup closure above so it fires at actual start time)

	// 4.1. Setup notification handlers with push service.
	// Full handler set active (NOTIFICATION-ACTIVATION-1). Social types (chat_message, comment,
	// comment.reply, seller.response) receive push via FCM. CommerceCritical push remains
	// suppressed (allowPush=false in direct-insert handlers) ÃƒÂ¢Ã¢â€šÂ¬Ã¢â‚¬Â worker-batch notification suppression.
	//
	// Z6 PUSH RELIABILITY: DeliveryLogger + DBPushRetryQueue now wired.
	// Failed pushes are enqueued for retry (max 10 attempts, 24h window).
	deliveryLogger := notificationService.NewDeliveryLogger(db.Pgx(), log.Logger)
	pushRetryQueue := worker.NewDBPushRetryQueue(db.Pgx())

	var pushSender worker.PushSender
	if firebaseClient != nil {
		pushSender = notificationService.NewPushService(firebaseClient, db.Pgx().Pool(), pushRetryQueue, log.Logger)
		log.Info("PushSender initialized with retry queue (Z6 reliability active)")
	} else {
		log.Warn("Firebase client not available - notifications will be created but push will be skipped")
	}

	// N1: notificationBlockCheckerAdapter ÃƒÂ¢Ã¢â€šÂ¬Ã¢â‚¬Â wraps social repo with a self-managed tx so
	// policy.BlockPolicy never passes nil as the transaction. Fixes the nil-tx bug where
	// SocialRepositoryImpl.ExistsBlock would type-assert nil.(db.Tx) and return
	// "invalid transaction type", causing Social to fail-closed and Commerce to anonymize
	// without a real block relation.
	notifBlockChecker := &notificationBlockCheckerAdapter{db: db.Pgx(), repo: blockChecker}

	// N2: notificationMuteCheckerAdapter ÃƒÂ¢Ã¢â€šÂ¬Ã¢â‚¬Â wraps social repo with a self-managed tx so
	// policy.MutePolicy never passes nil as the transaction. Mirrors the N1 block checker
	// adapter pattern: policy interface is tx-free; adapter owns db.WithTx boundary.
	notifMuteChecker := &notificationMuteCheckerAdapter{db: db.Pgx(), repo: blockChecker}

	// CHAT-5: Mute governance for chat notification delivery.
	// Mute is canonical business behavior: a recipient who muted the sender
	// receives neither in-app nor push notifications for chat messages.
	// There is no shadow/observe mode and no environment knob ÃƒÂ¢Ã¢â€šÂ¬Ã¢â‚¬Â enforcement is
	// the only runtime behavior.
	chatMutePolicy := notificationPolicy.NewMutePolicy(notifMuteChecker)
	log.Info("Chat mute policy initialized (enforced)")

	// NOTIFICATION-ACTIVATION-1: Full handler set. All audited groups active.
	// Dormant by design: order.confirmation_extended (unregistered). Commerce push suppressed (worker-batch notification suppression).
	// Z6: DeliveryLogger now wired (interface-mismatch debt resolved).
	_, notifEventHandler := outboxWorker.SetupNotificationHandlers(db.Pgx(), notifBlockChecker, pushSender, accountStatusChecker, chatMutePolicy)
	notifEventHandler.SetDeliveryLogger(deliveryLogger)
	// TASK_5 ÃƒÂ¢Ã¢â€šÂ¬Ã¢â‚¬Â NOTIFICATION REALTIME DELIVERY: a committed notification INSERT
	// emits a user-targeted notification.created outbox event in the SAME
	// transaction (dedup no-ops emit nothing). The realtime effect on the
	// canonical outbox consumer delivers it over the existing WebSocket hub;
	// the unread_count payload is measured by the same CountUnread authority as
	// GET /notifications/unread-count.
	notifEventHandler.SetRealtimeOutboxInserter(outboxRepository)
	notifEventHandler.SetUnreadCounter(notificationRepoImpl.NewNotificationRepository())
	// Step 7D-1: a push-eligible notification INSERT and its durable dispatch
	// obligation (push_retry_queue sentinel row) commit in the same transaction.
	// The immediate push is only an accelerator; PushRetryWorker recovers the
	// obligation after a crash/restart.
	notifEventHandler.SetPushDispatchQueue(pushRetryQueue)
	log.Info("FULL notification event handlers registered (NOTIFICATION-ACTIVATION-1, Z6 delivery logger active, TASK_5 notification realtime active, Step 7D-1 durable push dispatch active)")

	// THE single realtime delivery effect. It is registered AFTER the
	// notification handlers so order.paid can be composed as
	// realtime ÃƒÂ¢Ã¢â‚¬Â Ã¢â‚¬â„¢ notification: a realtime failure cannot force the idempotent
	// notification effect to re-run, and a later notification failure only
	// re-sends an idempotent invalidation frame.
	outboxWorker.SetupRealtimeHandler(realtimeDispatcher)

	// ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬
	// Z6 PUSH RELIABILITY WORKERS
	// ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬

	// Z6-1. PushRetryWorker ÃƒÂ¢Ã¢â€šÂ¬Ã¢â‚¬Â retries failed FCM pushes with exponential backoff.
	// Default ON: without this, any FCM failure is a permanent miss for the user.
	// Backoff: 1m ÃƒÂ¢Ã¢â‚¬Â Ã¢â‚¬â„¢ 5m ÃƒÂ¢Ã¢â‚¬Â Ã¢â‚¬â„¢ 15m ÃƒÂ¢Ã¢â‚¬Â Ã¢â‚¬â„¢ 1h ÃƒÂ¢Ã¢â‚¬Â Ã¢â‚¬â„¢ 4h ÃƒÂ¢Ã¢â‚¬Â Ã¢â‚¬â„¢ 8h. Max 10 attempts / 24h window.
	// Disable: DISABLE_PUSH_RETRY_WORKER=true
	pushRetryWorker := worker.NewPushRetryWorker(db.Pgx(), pushSender, log.Logger)
	pushRetryWorker.SetDeliveryLogger(deliveryLogger)
	// Step 7D-2: the immediate dispatcher processes the SAME per-token rows as
	// the periodic worker. It is only a latency accelerator, never a second
	// delivery authority.
	notifEventHandler.SetPushAccelerator(pushRetryWorker)
	if workerEnabled("PUSH_RETRY_WORKER", true, log.Logger) {
		addWorkerLifecycle(&workerLifecycle, pushRetryWorker, 33, func() {
			pushRetryWorker.Start()
			log.Info("PushRetryWorker started (Z6 reliability layer)",
				zap.Duration("poll_interval", worker.DefaultPushRetryPollInterval),
				zap.Int("max_attempts", 10),
				zap.Duration("retry_window", 24*time.Hour),
			)
		})
	} else {
		_ = pushRetryWorker
	}

	// Z6-2. CleanupWorker ÃƒÂ¢Ã¢â€šÂ¬Ã¢â‚¬Â deletes old delivery logs + expired retry queue entries.
	// Default ON: delivery log table grows unbounded; orphaned retry rows accumulate.
	// Safe: only deletes rows older than 30 days (logs) or past expires_at (retries).
	// Disable: DISABLE_NOTIFICATION_CLEANUP_WORKER=true
	notificationCleanupWorker := worker.NewCleanupWorker(db.Pgx(), log.Logger)
	if workerEnabled("NOTIFICATION_CLEANUP_WORKER", true, log.Logger) {
		addWorkerLifecycle(&workerLifecycle, notificationCleanupWorker, 34, func() {
			notificationCleanupWorker.Start()
			log.Info("NotificationCleanupWorker started (Z6 hygiene layer)",
				zap.Duration("retention", worker.DefaultCleanupRetention),
				zap.Duration("interval", worker.DefaultCleanupInterval),
			)
		})
	} else {
		_ = notificationCleanupWorker
	}

	// Z6-3. IdempotencyCleanupWorker ÃƒÂ¢Ã¢â€šÂ¬Ã¢â‚¬Â deletes old idempotency_records older than 30 days.
	// Default ON: idempotency_records table grows unbounded without cleanup.
	// Safe: only deletes response-cache rows (NOT ledger/outbox/refund/withdrawal idempotency keys).
	// Retention: 30 days default, 7-day minimum enforced by constructor.
	// Disable: DISABLE_IDEMPOTENCY_CLEANUP_WORKER=true
	idempotencyCleanupWorker := worker.NewIdempotencyCleanupWorker(
		db.Pgx(),
		log.Logger,
		worker.DefaultIdempotencyCleanupConfig(),
	)
	if workerEnabled("IDEMPOTENCY_CLEANUP_WORKER", true, log.Logger) {
		addWorkerLifecycle(&workerLifecycle, idempotencyCleanupWorker, 38, func() {
			idempotencyCleanupWorker.Start()
			log.Info("IdempotencyCleanupWorker started (Z6 hygiene layer)",
				zap.Int("retention_days", worker.DefaultIdempotencyRetentionDays),
				zap.Duration("interval", worker.DefaultIdempotencyCleanupPollInterval),
			)
		})
	} else {
		_ = idempotencyCleanupWorker
	}

	// Z6-4. ChatMediaCleanupWorker ÃƒÂ¢Ã¢â€šÂ¬Ã¢â‚¬Â marks expired PENDING chat media assets
	// deleted. Chat media is register ÃƒÂ¢Ã¢â‚¬Â Ã¢â‚¬â„¢ upload ÃƒÂ¢Ã¢â‚¬Â Ã¢â‚¬â„¢ attach, so an upload that was
	// never attached is the only garbage class this sweep removes; FINALIZED
	// assets are message content and are never touched.
	// Default ON: without it an abandoned upload keeps a pending authority row
	// forever, and every read path has to trust that it will never be attached.
	// Disable: DISABLE_CHAT_MEDIA_CLEANUP_WORKER=true
	chatMediaCleanupWorker := worker.NewChatMediaCleanupWorker(db.Pgx(), log.Logger)
	if workerEnabled("CHAT_MEDIA_CLEANUP_WORKER", true, log.Logger) {
		addWorkerLifecycle(&workerLifecycle, chatMediaCleanupWorker, 35, func() {
			chatMediaCleanupWorker.Start()
			log.Info("ChatMediaCleanupWorker started (chat media hygiene layer)",
				zap.Duration("interval", worker.DefaultChatMediaCleanupInterval),
			)
		})
	} else {
		_ = chatMediaCleanupWorker
	}

	// POST TRASH PURGE. Owner-deleted Posts stay restorable for 30 days
	// (entity.TrashRetention). After that window this worker permanently
	// removes them and the related data that has no meaning without them.
	// Moderation-deleted Posts are excluded by deletion_source.
	// Default ON: without it Trash never releases storage or rows.
	// Disable: DISABLE_POST_TRASH_PURGE_WORKER=true
	postTrashPurgeWorker := worker.NewPostTrashPurgeWorker(
		db.Pgx(),
		log.Logger,
		worker.DefaultPostTrashPurgeConfig(),
	)
	if workerEnabled("POST_TRASH_PURGE_WORKER", true, log.Logger) {
		addWorkerLifecycle(&workerLifecycle, postTrashPurgeWorker, 41, func() {
			postTrashPurgeWorker.Start()
			log.Info("PostTrashPurgeWorker started (30-day Trash retention)",
				zap.Duration("interval", worker.DefaultPostTrashPurgeInterval),
				zap.Int("batch_size", worker.DefaultPostTrashPurgeBatchSize),
			)
		})
	} else {
		_ = postTrashPurgeWorker
	}

	// MEDIA READINESS. Video status sweeper (processing ÃƒÂ¢Ã¢â‚¬Â Ã¢â‚¬â„¢ ready | failed).
	// A video row is born `processing` (mediaref.StatusForNewRow); the remux
	// Lambda never touches the DB, so this worker is the only flipper: HEAD
	// the derived poster URL ÃƒÂ¢Ã¢â‚¬Â Ã¢â‚¬â„¢ ready, or failed past the timeout. Default ON:
	// without it every uploaded video stays `processing` on all read surfaces.
	// Disable: DISABLE_MEDIA_READINESS_WORKER=true
	mediaReadinessWorker := worker.NewMediaReadinessWorker(
		db.Pgx(),
		log.Logger,
		worker.DefaultMediaReadinessConfig(),
	)
	if workerEnabled("MEDIA_READINESS_WORKER", true, log.Logger) {
		addWorkerLifecycle(&workerLifecycle, mediaReadinessWorker, 36, func() {
			mediaReadinessWorker.Start()
			log.Info("MediaReadinessWorker started (video status sweeper)",
				zap.Duration("poll_interval", worker.DefaultMediaReadinessPollInterval),
				zap.Duration("timeout", worker.DefaultMediaReadinessTimeout),
			)
		})
	} else {
		_ = mediaReadinessWorker
	}

	// 4.2. Create notification HTTP handlers
	notificationHandler := notificationHTTP.NewNotificationHandlerWithDefaults(db.Pgx(), log.Logger)
	// TASK_4.2: mutation handlers emit notification.updated through the SAME
	// canonical emitter the chat-room-read sync uses.
	notificationHandler.SetMutationRealtimeEmitter(notifMutationEmitter)
	fcmTokenHandler := notificationHTTP.NewFCMTokenHandler(db.Pgx(), log.Logger)

	// =============================================================================
	// =============================================================================
	// STEP 2: NEGOTIATION EVENT HANDLERS - CHAT INTEGRATION
	// =============================================================================
	//
	// Enables chat room auto-creation for negotiations:
	// - negotiation.started ÃƒÂ¢Ã¢â‚¬Â Ã¢â‚¬â„¢ creates negotiation chat room
	// - negotiation.message_sent ÃƒÂ¢Ã¢â‚¬Â Ã¢â‚¬â„¢ creates proposal messages
	//
	// IDEMPOTENCY: Event ID used as idempotency key
	// NO CROSS-DOMAIN WRITE: Chat handler does not write to negotiation_sessions
	outboxWorker.SetupNegotiationHandlers(
		db.Pgx(),
		chatService,
		notifEventHandler,
	)
	log.Info("Negotiation event handlers registered (chat + notification fanout) - STEP 2")

	// =============================================================================
	// STEP 2.1: ORDER ÃƒÂ¢Ã¢â‚¬Â Ã¢â‚¬â„¢ CHAT LINK CONSUMER (CROSS-DOMAIN TX CLEANUP)
	// =============================================================================
	//
	// Consumes order.chat_link_requested events emitted by the order tx and
	// performs the canonical buyerÃƒÂ¢Ã¢â‚¬Â Ã¢â‚¬Âseller direct-room linkage in the chat
	// domain. Replaces the previous inline cross-domain mutation in
	// OrderCreationService (chat_rooms was being written from the order tx).
	//
	// FAILURE SEMANTICS: eventual consistency. Order is canonical; chat
	// linkage retries via outbox. See RUNTIME-INVARIANTS Ãƒâ€šÃ‚Â§1.2, Ãƒâ€šÃ‚Â§6.4.
	outboxWorker.SetupOrderChatLinkHandler(chatService)
	log.Info("Order chat-link consumer registered (decoupled from order tx)")

	// PROMOTION DOMAIN - RUNTIME HARDENING PACK V1
	// =============================================================================
	//
	// The Promotion domain manages paid promotion of forSales, auctions, and external products.
	//
	// RUNTIME COMPONENTS:
	// 1. Event-driven auto-stop: for_sale.sold, for_sale.withdrawn, auction.ended, auction.cancelled
	// 2. Safety worker: periodic sweep for missed events
	// 3. Operability checker: validates target state before activation
	//
	// IMPORTANT: These components MUST be wired at boot for promotion to be runtime-truthful.

	// Canonical promotion graph ÃƒÂ¢Ã¢â€šÂ¬Ã¢â‚¬Â promotion_contracts is the single lifecycle
	// authority (competing `promotions` aggregate purged by 000081).
	//
	// 1. Operability checker (validates forSale/auction/external state) ÃƒÂ¢Ã¢â€šÂ¬Ã¢â‚¬Â
	//    canonical target/seller authority, shared by queue management,
	//    selection and delivery qualification.
	operabilityChecker := promotionApp.NewOperabilityCheckerImpl(db.Pgx())

	// 2. Canonical contract-based delivery selection: active contracts inside
	//    their planned window with positive allocation balance and a resolved
	//    operable queue target (promotion_contracts + promotion_contract_targets
	//    authority). Consumed by the feed/search injectors. Filter only ÃƒÂ¢Ã¢â€šÂ¬Ã¢â‚¬Â the
	//    hard billing authority is Delivery Ticket issuance + Qualification.
	//    CARRIER OF THE SINGLE CANONICAL DELIVERY GATE: selection enforces the
	//    platform promotion_delivery_enabled config, so a disabled platform
	//    distributes NO promoted cards anywhere (Owner truth: one gate, no
	//    delivery while disabled).
	canonicalDeliveryHandoffService := contractApp.NewDeliveryHandoffService(
		db.Pgx(),
		contractRepoImpl.NewContractRepository(),
		contractRepoImpl.NewContractTargetRepository(),
		&canonicalPromotionOperabilityAdapterForContract{checker: operabilityChecker},
		configService,
	)

	// 3. Canonical delivery measurement: the truthful server-side observation
	//    authority over canonical_promotion_delivery_events (contract_id). It
	//    records ONLY server-issued 'included' observations plus client-explicit
	//    impression/click acknowledgements (exposure echo). Projection only ÃƒÂ¢Ã¢â€šÂ¬Ã¢â‚¬Â
	//    the ledger owns financial truth.
	canonicalDeliveryMeasurementService := deliveryApp.NewDeliveryMeasurementService(
		db.Pgx(),
		deliveryRepoImpl.NewMeasurementRepository(),
	)

	// 3b. Canonical DeliveryService ÃƒÂ¢Ã¢â€šÂ¬Ã¢â‚¬Â THE single production delivery/billing
	//     authority (Delivery Ticket issuance + Qualified Impression
	//     qualification + exact CPM charge). Consumed by the feed/search
	//     injectors as their TicketIssuer; the same instance gates issuance and
	//     qualification via IsPromotionDeliveryEnabled.
	canonicalDeliveryService := deliveryApp.NewDeliveryService(
		db.Pgx(),
		contractRepoImpl.NewContractRepository(),
		deliveryRepoImpl.NewDeliveryRepository(db.Pgx()),
		settlementFinanceService,
		configService,
		operabilityChecker, // canonical target/seller authority (same OperabilityCheckerImpl as queue + selection)
	)
	canonicalDeliveryService.SetGeographyRepository(contractRepoImpl.NewContractGeographyRepository())

	// 4. Client-explicit impression/click acknowledgement surface.
	promotionMeasurementHandler := promotionHTTP.NewMeasurementHandler(
		canonicalDeliveryMeasurementService,
		log.Logger,
	)

	// 4b. QVI financial command surface. It is the ONLY production caller of
	// RecordQualifiedView; the feed/search injectors only receive the
	// issue-only TicketIssuer surface.
	promotionQualificationHandler := promotionHTTP.NewQualificationHandler(
		canonicalDeliveryService,
		log.Logger,
	)

	// Promotion contracts own the external creative lifecycle.
	promotionService := promotionApp.NewPromotionService()

	// Legacy promotion safety/expiration workers purged ÃƒÂ¢Ã¢â€šÂ¬Ã¢â‚¬Â duration billing forbidden (Ãƒâ€šÃ‚Â§28).

	// =============================================================================
	// ORDER OVERDUE REMINDER WORKER - OVERDUE ENFORCEMENT CLOSURE
	// =============================================================================
	// Sends tiered notifications to sellers and buyers for overdue orders.
	// - Tier 1 (Day 0 overdue): Notify seller only
	// - Tier 2 (Day 3 overdue): Notify seller + buyer
	// - Tier 3 (Day 7 overdue): Strong notification to buyer + seller
	//
	// Uses order_overdue_reminders table for deduplication - each order+tier
	// combination is tracked to prevent spam.
	overdueReminderRepo := worker.NewOrderOverdueReminderRepository()
	orderOverdueReminderWorker := worker.NewOrderOverdueReminderWorker(
		db,
		overdueReminderRepo,
		outboxRepository,
		log.Logger,
	)
	// Default ON: overdue reminders are the only seller accountability mechanism.
	// Requires migration 000168 (order_overdue_reminders table) for deduplication.
	// Disable: DISABLE_ORDER_OVERDUE_REMINDER_WORKER=true
	if workerEnabled("ORDER_OVERDUE_REMINDER_WORKER", true, log.Logger) {
		addWorkerLifecycle(&workerLifecycle, orderOverdueReminderWorker, 10, func() {
			orderOverdueReminderWorker.Start()
			log.Info("OrderOverdueReminderWorker started",
				zap.Duration("poll_interval", worker.DefaultOverdueReminderPollInterval),
				zap.Int("batch_size", worker.DefaultOverdueReminderBatchSize),
			)
		})
	}

	// =============================================================================
	// SLA ESCALATION WORKER - Timely response notifications
	// =============================================================================
	// Enforces SLA policies for support tickets and disputes:
	// - First Response: Warning at 45min, Breach at 60min (tickets), 90/120min (disputes)
	// - Resolution: Warning at 75% SLA, Breach at 100% SLA
	//
	// Emits events: sla.warning.first_response, sla.breach.first_response,
	//            sla.warning.resolution, sla.breach.resolution
	//
	// IDEMPOTENCY: Only 1 warning/breach per ticket/dispute per stage
	//
	// Default OFF: ticket.sla.* event emission was removed (no consumer handler;
	// sla_notification_handlers.go was deleted). Admin SLA display is computed
	// on-the-fly. The dispute SLA path retains its event emission.
	// Gate OFF until the SLA notification pipeline is built.
	// Enable: DISABLE_SLA_ESCALATION_WORKER=false
	slaEscalationWorker := worker.NewSLAEscalationWorker(
		db,
		supportRepo, // SLA repository implementation
		outboxRepository,
		log.Logger,
	)
	if workerEnabled("SLA_ESCALATION_WORKER", false, log.Logger) {
		addWorkerLifecycle(&workerLifecycle, slaEscalationWorker, 12, func() {
			slaEscalationWorker.Start()
			log.Info("SLAEscalationWorker ENABLED",
				zap.Duration("poll_interval", worker.DefaultSLAEscalationPollInterval),
				zap.Int("batch_size", worker.DefaultSLAEscalationBatchSize),
			)
		})
	}

	// 5. Projection Worker - Maintains read models by consuming outbox events.
	// Default OFF: schema aligned as of migration 000142 (BATCH F2).
	// Enable once dev/staging smoke test (BATCH F3) passes.
	// Set DISABLE_PROJECTION_WORKER=false to enable.
	projectionWorker := worker.NewProjectionWorker(
		db.Pgx(),
		log.Logger,
		worker.DefaultProjectionWorkerConfig(),
	)
	// Attach metrics sink up-front. The recorder is sink-only so attaching it
	// while the worker is disabled is a no-op until projectionWorker.Start() runs.
	projectionWorker.SetMetricsRecorder(metricsCollector)
	if workerEnabled("PROJECTION_WORKER", false, log.Logger) {
		addWorkerLifecycle(&workerLifecycle, projectionWorker, 20, func() {
			projectionWorker.Start()
			log.Info("ProjectionWorker started")
		})
	}
	projectionAdminHandler := worker.NewProjectionAdminHandler(projectionWorker, log.Logger)

	// 6. Auction Start Worker - Activates scheduled auctions
	auctionStartWorker := worker.NewAuctionStartWorker(
		db,
		auctionService,
		log.Logger,
		worker.DefaultAuctionStartWorkerConfig(),
	)
	if workerEnabled("AUCTION_START_WORKER", true, log.Logger) {
		addWorkerLifecycle(&workerLifecycle, auctionStartWorker, 21, func() {
			auctionStartWorker.Start()
			log.Info("AuctionStartWorker started")
		})
	}

	// 7. Auction End Worker - Ends expired auctions
	// Transitions active auctions past their end_time to ended status.
	// No overlap with AuctionSettlementWorker (different lifecycle phase).
	auctionEndWorker := worker.NewAuctionEndWorker(
		db,
		auctionService,
		log.Logger,
		worker.DefaultAuctionEndWorkerConfig(),
	)
	// O2B-P1: AuctionEndWorker liveness metrics.
	auctionEndWorker.SetMetricsRecorder(metricsCollector)
	if workerEnabled("AUCTION_END_WORKER", true, log.Logger) {
		addWorkerLifecycle(&workerLifecycle, auctionEndWorker, 25, func() {
			auctionEndWorker.Start()
			log.Info("AuctionEndWorker started")
		})
	}

	// 7b. Auction Settlement Worker - canonical deadline enforcement.
	// Detects waiting_settlement auctions past end_at + 24h with shipping
	// unresolved; records the canonical commerce violation + restriction and
	// auto-reschedules the auction (scheduled, start=now). Default ON.
	commercegovRepository := commercegovRepo.NewRepository()

	// COMMERCE RESTRICTION ENFORCEMENT: Wire canonical restriction repository
	// into the for-sale service for seller restriction at create/publish boundaries.
	forSaleService.SetCommerceGovRepository(commercegovRepository)

	// SELF PROFILE STATUS: the same canonical restriction authority feeds the
	// persistent indicator on GET /users/me. This is a read-only projection ÃƒÂ¢Ã¢â€šÂ¬Ã¢â‚¬Â
	// enforcement stays in the commerce services.
	userProfileService.SetCommerceGovRepository(commercegovRepository)
	userProfileService.SetLogger(log.Logger)

	auctionSettlementWorker := worker.NewAuctionSettlementWorker(
		db.Pgx(),
		auctionService,
		commercegovRepository,
		outboxRepository,
		log.Logger,
		worker.DefaultAuctionSettlementWorkerConfig(),
	)
	auctionSettlementWorkerIntended := workerEnabled("AUCTION_SETTLEMENT_WORKER", true, log.Logger)
	if auctionSettlementWorkerIntended {
		addWorkerLifecycle(&workerLifecycle, auctionSettlementWorker, 26, func() {
			auctionSettlementWorker.Start()
			log.Info("AuctionSettlementWorker started")
		})
	}

	// 8. Seller Subscription Expiry Worker - hourly activeÃƒÂ¢Ã¢â‚¬Â Ã¢â‚¬â„¢expired
	// transition. Per-row FOR UPDATE lock, deterministic outbox idempotency
	// keys, 1-entity-1-transaction; blast radius is seller_subscriptions table
	// plus outbox rows.
	sellerSubscriptionExpiryWorker := worker.NewSellerSubscriptionExpiryWorker(
		db,
		sellerSubscriptionRepo,
		sellerRepository,
		outboxRepository,
		log.Logger,
	)
	if workerEnabled("SELLER_SUBSCRIPTION_EXPIRY_WORKER", true, log.Logger) {
		addWorkerLifecycle(&workerLifecycle, sellerSubscriptionExpiryWorker, 15, func() {
			sellerSubscriptionExpiryWorker.Start()
		})
	} else {
		_ = sellerSubscriptionExpiryWorker
	}

	// ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬
	// Z4 WORKER COMPLETION ÃƒÂ¢Ã¢â€šÂ¬Ã¢â‚¬Â P1 operational workers wired to root
	// ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬

	// Z4-1. Outbox Archival Worker ÃƒÂ¢Ã¢â€šÂ¬Ã¢â‚¬Â archives succeeded events older than RetentionDays.
	// Default ON: outbox table grows unbounded without archival (no other deletion mechanism).
	// Disable: DISABLE_OUTBOX_ARCHIVAL_WORKER=true
	outboxArchivalWorker := worker.NewOutboxArchivalWorkerFromConfig(
		db,
		db.Pgx(),
		log.Logger,
		cfg,
	)
	if workerEnabled("OUTBOX_ARCHIVAL_WORKER", true, log.Logger) {
		addWorkerLifecycle(&workerLifecycle, outboxArchivalWorker, 19, func() {
			outboxArchivalWorker.Start()
			log.Info("OutboxArchivalWorker started",
				zap.Int("retention_days", cfg.Outbox.RetentionDays),
				zap.Int("batch_size", cfg.Outbox.ArchiveBatchSize),
			)
		})
	} else {
		_ = outboxArchivalWorker
	}

	// Z4-2. Order Overdue Cancel Worker ÃƒÂ¢Ã¢â€šÂ¬Ã¢â‚¬Â auto-cancels paid orders past shipment deadline.
	// Default ON: without this, overdue orders permanently freeze buyer escrow.
	// Uses canonical OrderService.CancelOverdue ÃƒÂ¢Ã¢â‚¬Â Ã¢â‚¬â„¢ InitiateGatewayRefundForOrder path.
	// Disable: DISABLE_ORDER_OVERDUE_CANCEL_WORKER=true
	orderOverdueCancelWorker := worker.NewOrderOverdueCancelWorker(
		db,
		orderService,
		log.Logger,
		worker.DefaultOrderOverdueCancelConfig(),
	)
	orderOverdueCancelWorkerIntended := workerEnabled("ORDER_OVERDUE_CANCEL_WORKER", true, log.Logger)
	if orderOverdueCancelWorkerIntended {
		addWorkerLifecycle(&workerLifecycle, orderOverdueCancelWorker, 9, func() {
			orderOverdueCancelWorker.Start()
			log.Info("OrderOverdueCancelWorker started",
				zap.Duration("poll_interval", worker.DefaultOverdueCancelPollInterval),
				zap.Int("batch_size", worker.DefaultOverdueCancelBatchSize),
			)
		})
	} else {
		_ = orderOverdueCancelWorker
	}

	// Z4-3. Subscription Reconciliation Worker ÃƒÂ¢Ã¢â€šÂ¬Ã¢â‚¬Â recovers orphaned subscription payments.
	// Default ON: sellers who paid but whose subscription record was not created
	// (due to webhook failure) remain expired indefinitely without this worker.
	// Disable: DISABLE_SUBSCRIPTION_RECONCILIATION_WORKER=true
	subscriptionReconciliationWorker := worker.NewSubscriptionReconciliationWorker(
		db.Pgx().Pool(),
		log.Logger,
		worker.DefaultSubscriptionReconciliationConfig(),
		subscriptionPaymentService,
	)
	if workerEnabled("SUBSCRIPTION_RECONCILIATION_WORKER", true, log.Logger) {
		addWorkerLifecycle(&workerLifecycle, subscriptionReconciliationWorker, 16, func() {
			subscriptionReconciliationWorker.Start()
			log.Info("SubscriptionReconciliationWorker started",
				zap.Duration("interval", worker.DefaultSubscriptionReconciliationInterval),
			)
		})
	} else {
		_ = subscriptionReconciliationWorker
	}

	// CANONICAL BILLING SERVICE: one instance shared by the promotion handler
	// and the payment discovery worker so a lost billing webhook is recoverable
	// through the same billing settlement authority.
	billingService := billingApp.NewBillingService(roleChecker, accountStatusChecker)

	// REC-5: Payment Discovery Worker ÃƒÂ¢Ã¢â€šÂ¬Ã¢â‚¬Â scans stale pending payments and queries
	// gateway truth for missing webhook signals. Routes to canonical domain
	// finalization (CanonicalFinalizationService for orders,
	// SellerSubscriptionPaymentService for subscriptions,
	// BillingService for billing funding).
	// Default ON: missing webhooks are invisible without this scanner.
	// Disable: DISABLE_PAYMENT_DISCOVERY_WORKER=true
	// Gateway inquiry eligibility: 10 minutes after created_at.
	paymentDiscoveryWorker := worker.NewPaymentDiscoveryWorker(
		db,
		midtransClient,
		canonicalFinalizationService,
		subscriptionPaymentService,
		log.Logger,
		worker.DefaultPaymentDiscoveryConfig(),
	)
	// REC-6 SLICE 1: wire the canonical refund-intent authority so the
	// discovery worker can create refund intents for gateway-success
	// payments whose orders are in terminal states.
	paymentDiscoveryWorker.SetRec6RefundCreator(refundService)
	// CANONICAL BILLING RECOVERY: a lost billing/promotion webhook is settled
	// through the same billing authority rather than silently falling through.
	paymentDiscoveryWorker.SetBillingPaymentProcessor(billingService)
	paymentDiscoveryWorkerIntended := workerEnabled("PAYMENT_DISCOVERY_WORKER", true, log.Logger)
	if paymentDiscoveryWorkerIntended {
		addWorkerLifecycle(&workerLifecycle, paymentDiscoveryWorker, 3, func() {
			paymentDiscoveryWorker.Start()
			log.Info("PaymentDiscoveryWorker started",
				zap.Duration("poll_interval", worker.DefaultDiscoveryPollInterval),
				zap.Int("batch_size", worker.DefaultDiscoveryBatchSize),
				zap.Duration("inquiry_eligibility_age", worker.DefaultDiscoveryInquiryEligibilityAge),
			)
		})
	} else {
		log.Warn("PaymentDiscoveryWorker disabled ÃƒÂ¢Ã¢â€šÂ¬Ã¢â‚¬Â missing webhooks will not be auto-discovered",
			zap.String("enable", "DISABLE_PAYMENT_DISCOVERY_WORKER=false"),
		)
		_ = paymentDiscoveryWorker
	}

	// REC-6 SLICE 2: refund DISPATCH worker ÃƒÂ¢Ã¢â€šÂ¬Ã¢â‚¬Â the single authority that submits
	// canonical REC-6 refund intents to the gateway via the existing
	// RefundWithKey capability. It only moves the settlement axis of
	// already-created intents to REQUESTED/SUBMITTED (gateway_status='pending');
	// final confirmation stays with the refund webhook ack path
	// (gateway_status='succeeded'). Idempotent per merchant refund key
	// rec6:payment:<payment_id>; HTTP happens outside any DB transaction; no
	// ledger/escrow/order/seller-payable mutation.
	// Default ON: a created-but-never-dispatched refund silently withholds the
	// buyer's money. Disable: DISABLE_REC6_REFUND_DISPATCH_WORKER=true.
	rec6RefundDispatchWorker := worker.NewRec6RefundDispatchWorker(
		refundService,
		log.Logger,
		worker.DefaultRec6RefundDispatchConfig(),
	)
	rec6RefundDispatchWorkerIntended := workerEnabled("REC6_REFUND_DISPATCH_WORKER", true, log.Logger)
	if rec6RefundDispatchWorkerIntended {
		addWorkerLifecycle(&workerLifecycle, rec6RefundDispatchWorker, 7, func() {
			rec6RefundDispatchWorker.Start()
			log.Info("Rec6RefundDispatchWorker started",
				zap.Duration("poll_interval", worker.DefaultRec6RefundDispatchInterval),
				zap.Int("batch_size", worker.DefaultRec6RefundDispatchBatchSize),
			)
		})
	} else {
		_ = rec6RefundDispatchWorker
	}

	// Z4-4. Withdrawal Monitoring Worker ÃƒÂ¢Ã¢â€šÂ¬Ã¢â‚¬Â read-only alert on stuck withdrawals.
	// Default ON: stuck payouts are invisible to ops without this monitor.
	// READ-ONLY: does NOT mutate ledger or withdrawal state.
	// Disable: DISABLE_WITHDRAWAL_MONITORING_WORKER=true
	withdrawalMonitoringWorker := worker.NewWithdrawalMonitoringWorker(
		db,
		log.Logger,
		worker.DefaultWithdrawalMonitoringConfig(),
	)
	if workerEnabled("WITHDRAWAL_MONITORING_WORKER", true, log.Logger) {
		addWorkerLifecycle(&workerLifecycle, withdrawalMonitoringWorker, 32, func() {
			withdrawalMonitoringWorker.Start()
			log.Info("WithdrawalMonitoringWorker started",
				zap.Duration("interval", worker.DefaultWithdrawalMonitoringInterval),
				zap.Duration("stuck_threshold", worker.DefaultWithdrawalStuckThreshold),
			)
		})
	} else {
		_ = withdrawalMonitoringWorker
	}

	// 10. SellerReputationRecomputeWorker ÃƒÂ¢Ã¢â€šÂ¬Ã¢â‚¬Â CANONICAL REPUTATION AUTHORITY.
	// Queries rolling 90-day window from base tables; writes seller_reputation_state.
	// Late refunds/rating invalidations/dispute resolutions self-correct on next cycle.
	// Default ON. Disable: DISABLE_SELLER_REPUTATION_RECOMPUTE_WORKER=true
	sellerReputationRecomputeWorker := worker.NewSellerReputationRecomputeWorker(
		db,
		sellerRepository,
		outboxRepository,
		log.Logger,
	)
	if workerEnabled("SELLER_REPUTATION_RECOMPUTE_WORKER", true, log.Logger) {
		addWorkerLifecycle(&workerLifecycle, sellerReputationRecomputeWorker, 17, func() {
			sellerReputationRecomputeWorker.Start()
			log.Info("SellerReputationRecomputeWorker started (reputation authority)",
				zap.Duration("interval", worker.DefaultReputationRecomputeInterval),
				zap.Int("window_days", worker.DefaultReputationWindowDays),
			)
		})
	} else {
		_ = sellerReputationRecomputeWorker
	}

	// 11. System Monitoring Worker - READ-ONLY production monitoring checks
	// Runs every 5 minutes, does NOT mutate any data
	systemMonitoringWorker := worker.NewSystemMonitoringWorker(
		db.Pgx().Pool(),
		log.Logger,
		worker.DefaultSystemMonitoringConfig(),
	)
	// TEMPORARILY DISABLED: systemMonitoringWorker.Start()

	// 15-16. MonitoringService + MetricsCollector are constructed earlier (right
	// before outboxWorker) so SetMetricsRecorder can wire into workers before
	// their goroutines start. See the "MONITORING & METRICS" block above.
	_ = monitoringService
	_ = metricsCollector

	// =====================================================================
	// PAYOUT MODULE - Sandbox/Internal-Safe Rail Only
	// =====================================================================
	//
	// PAYMENT PROVIDER ARCHITECTURE:
	// ÃƒÂ¢Ã¢â‚¬ÂÃ…â€™ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ‚Â
	// ÃƒÂ¢Ã¢â‚¬ÂÃ¢â‚¬Å¡ INCOMING PAYMENTS (buyer ÃƒÂ¢Ã¢â‚¬Â Ã¢â‚¬â„¢ platform): Midtrans (canonical provider)         ÃƒÂ¢Ã¢â‚¬ÂÃ¢â‚¬Å¡
	// ÃƒÂ¢Ã¢â‚¬ÂÃ¢â‚¬Å¡ PAYOUTS (platform ÃƒÂ¢Ã¢â‚¬Â Ã¢â‚¬â„¢ seller): Sandbox/internal-safe rail only                ÃƒÂ¢Ã¢â‚¬ÂÃ¢â‚¬Å¡
	// ÃƒÂ¢Ã¢â‚¬ÂÃ¢â‚¬Å¡ REAL PAYOUT PROVIDER: TBD                                                  ÃƒÂ¢Ã¢â‚¬ÂÃ¢â‚¬Å¡
	// ÃƒÂ¢Ã¢â‚¬ÂÃ¢â‚¬ÂÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ‹Å“
	//
	// Initialize payout repositories
	withdrawRepo := financeRepo.NewWithdrawRepository()

	// Create gateway based on provider configuration
	// NOTE: Provider is already validated by cfg.ValidatePayoutGatewayProvider()
	// so we don't need to handle unknown providers here
	var payoutGateway financeWorker.PayoutGateway

	switch strings.ToLower(cfg.Payout.GatewayProvider) {
	case "sandbox":
		// Sandbox gateway for testing (in-memory simulation)
		payoutGateway = financeWorker.NewSandboxPayoutGateway(
			financeWorker.SandboxGatewayConfig{
				SecretKey:           cfg.Payout.SecretKey,
				BaseURL:             cfg.Payout.WebhookURL,
				SimulateRealGateway: false,
				SimulateLatency:     100 * time.Millisecond,
				FailureRate:         0.0,
				AlwaysSucceed:       true,
				Log:                 log.Logger,
			},
		)

		log.Info("Sandbox gateway initialized (in-memory simulation)",
			zap.String("provider", cfg.Payout.GatewayProvider),
			zap.Bool("production_mode", cfg.IsPayoutProduction()),
		)

	case "midtrans_payout":
		// Midtrans Iris disbursement gateway.
		// Requires MIDTRANS_IRIS_OPERATOR_KEY ÃƒÂ¢Ã¢â€šÂ¬Ã¢â‚¬Â NOT the same as MIDTRANS_SERVER_KEY.
		irisGateway, irisErr := financeWorker.NewMidtransPayoutGateway(
			financeWorker.MidtransPayoutGatewayConfig{
				IrisOperatorKey: cfg.Payout.IrisOperatorKey,
				IrisApproverKey: cfg.Payout.IrisApproverKey,
				BankAccountID:   cfg.Payout.IrisBankAccountID,
				IsProduction:    cfg.IsPayoutProduction(),
				SimulateMode:    false, // SimulateMode=false: use real Iris sandbox
			},
			log.Logger,
		)
		if irisErr != nil {
			panic(fmt.Sprintf("Midtrans Iris gateway init failed: %v ÃƒÂ¢Ã¢â€šÂ¬Ã¢â‚¬Â set MIDTRANS_IRIS_OPERATOR_KEY", irisErr))
		}
		payoutGateway = irisGateway

		log.Info("Midtrans Iris payout gateway initialized",
			zap.String("provider", cfg.Payout.GatewayProvider),
			zap.Bool("production_mode", cfg.IsPayoutProduction()),
			zap.Bool("iris_operator_key_set", cfg.Payout.IrisOperatorKey != ""),
			zap.Bool("iris_approver_key_set", cfg.Payout.IrisApproverKey != ""),
			zap.Bool("iris_merchant_key_set", cfg.Payout.IrisMerchantKey != ""),
			zap.String("iris_account_scheme", cfg.Payout.IrisAccountScheme),
			zap.Bool("iris_bank_account_id_set", cfg.Payout.IrisBankAccountID != ""),
			zap.Bool("iris_notification_url_configured", cfg.Payout.IrisNotificationURL != ""),
		)

	default:
		// This should NEVER happen because config validation fails fast on unknown provider
		// If we reach here, it means config validation was not called or bypassed
		panic(fmt.Sprintf("CODE ERROR: Unknown gateway provider '%s' reached dependencies init. "+
			"Config validation should have caught this.", cfg.Payout.GatewayProvider))
	}

	// Create payout webhook handler with signature verification and gateway config for observability
	payoutWebhookHandler := financePayoutHTTP.NewPayoutWebhookHandlerWithConfig(
		withdrawRepo,
		db,
		cfg.Payout.SecretKey,
		log.Logger,
		cfg.Payout.GatewayProvider,
		cfg.IsPayoutProduction(),
		cfg.IsPayoutSandbox(),
		outboxRepository,
	)
	payoutWebhookHandler.SetIrisMerchantKey(cfg.Payout.IrisMerchantKey)

	// Initialize payout worker
	// Parse pilot whitelist from config (comma-separated UUIDs)
	var pilotWhitelist []uuid.UUID
	if cfg.Payout.PilotWhitelist != "" {
		whitelistStrs := strings.Split(cfg.Payout.PilotWhitelist, ",")
		for _, ws := range whitelistStrs {
			ws = strings.TrimSpace(ws)
			if ws != "" {
				if sellerID, err := uuid.Parse(ws); err == nil {
					pilotWhitelist = append(pilotWhitelist, sellerID)
				} else {
					log.Warn("Invalid seller ID in pilot whitelist", zap.String("id", ws))
				}
			}
		}
		log.Info("Pilot mode whitelist loaded",
			zap.Int("whitelisted_sellers", len(pilotWhitelist)),
			zap.Bool("pilot_mode_enabled", cfg.Payout.EnablePilotMode),
		)
	}

	payoutWorkerCfg := financeWorker.PayoutWorkerConfig{
		PollInterval:    financeWorker.DefaultPayoutPollInterval,
		BatchSize:       financeWorker.DefaultPayoutBatchSize,
		RetryBatchSize:  financeWorker.DefaultRetryBatchSize,
		EnablePilotMode: cfg.Payout.EnablePilotMode,
		PilotWhitelist:  pilotWhitelist,
	}

	// Whitelist audit repo: persists every whitelist mutation to DB.
	// Wired always so that staging/production get fail-closed audit on startup.
	whitelistAuditRepo := financeRepo.NewWhitelistAuditRepository(db.Pgx())

	// Initialize ledger repository (required for seller payable balance).
	// Created here so both PayoutWorker and WithdrawService can share it.
	ledgerRepo := financeRepo.NewLedgerRepository()

	payoutWorker, err := financeWorker.NewPayoutWorker(
		db,
		withdrawRepo,
		ledgerRepo,
		payoutGateway,
		log.Logger,
		payoutWorkerCfg,
		whitelistAuditRepo,
	)
	if err != nil {
		log.Fatal("Payout worker initialization failed (whitelist audit)", zap.Error(err))
	}

	// Payout worker starts only when PAYOUT_ENABLE_WORKER=true (never silently).
	// Config validation runs here so it only fires when the worker is actually being activated.
	//
	// PASS_18S: cfg.ValidatePayoutCompletionPath() in main() already fails
	// startup in staging/production if the completion loop is unsafe, so
	// reaching this branch with an unsafe loop only happens in development ÃƒÂ¢Ã¢â€šÂ¬Ã¢â‚¬Â
	// there we still log LOUDLY (not just Warn) rather than starting silently,
	// and the same signal is surfaced continuously via GET /health/ready
	// ("payout_safety").
	if cfg.Payout.EnableWorker {
		if err := financeWorker.ValidatePayoutWorkerConfig(payoutWorkerCfg); err != nil {
			log.Fatal("Payout worker startup blocked by config validation", zap.Error(err))
		}
		payoutSafety := cfg.EvaluatePayoutCompletionSafety()
		if payoutSafety.Degraded {
			log.Error("PAYOUT COMPLETION LOOP UNSAFE ÃƒÂ¢Ã¢â€šÂ¬Ã¢â‚¬Â starting anyway (development only): "+payoutSafety.Reason,
				zap.String("environment", cfg.Payout.Environment),
				zap.Bool("webhook_configured", payoutSafety.PayoutWebhookConfigured),
				zap.Bool("reconciliation_enabled", payoutSafety.PayoutReconciliationEnabled),
				zap.String("fix", "set PAYOUT_SECRET_KEY or disable PAYOUT_ENABLE_WORKER"),
			)
		}
		addWorkerLifecycle(&workerLifecycle, payoutWorker, 5, func() {
			payoutWorker.Start()
			log.Info("Payout worker STARTED",
				zap.String("environment", cfg.Payout.Environment),
				zap.Bool("pilot_mode", cfg.Payout.EnablePilotMode),
				zap.Int("pilot_whitelist_count", len(pilotWhitelist)),
				zap.Bool("sandbox_mode", cfg.IsPayoutSandbox()),
				zap.Bool("completion_path_available", payoutSafety.CompletionPathAvailable),
			)
		})
	} else {
		log.Warn("payout worker not started ÃƒÂ¢Ã¢â€šÂ¬Ã¢â‚¬Â withdrawals will not be processed automatically",
			zap.String("enable", "PAYOUT_ENABLE_WORKER=true"),
			zap.String("environment", cfg.Payout.Environment),
		)
	}

	// Initialize payout reconciliation service
	// PAYOUT-03: Reconciliation now requires gateway and webhook handler for real
	// status queries and canonical transitions.
	reconciliationWebhookHandler := financeWorker.NewWebhookHandler(
		withdrawRepo,
		ledgerRepo,
		outboxRepository,
		log.Logger,
	)
	payoutReconciliationService := financeWorker.NewPayoutReconciliationService(
		withdrawRepo,
		db,
		log.Logger,
		financeWorker.PayoutReconciliationConfig{
			ReconciliationIntervalMinutes: cfg.Payout.ReconciliationIntervalMinutes,
		},
		payoutGateway,
		reconciliationWebhookHandler,
	)

	// Reconciliation worker: read-only ÃƒÂ¢Ã¢â€šÂ¬Ã¢â‚¬Â queries stuck payouts and logs, no mutations.
	// Controlled by PAYOUT_ENABLE_RECONCILIATION (independent of payout worker).
	var payoutReconciliationWorker *financeWorker.PayoutReconciliationWorker
	if cfg.Payout.EnableReconciliation {
		payoutReconciliationWorker = financeWorker.NewPayoutReconciliationWorker(
			payoutReconciliationService,
			log.Logger,
		)
		addWorkerLifecycle(&workerLifecycle, payoutReconciliationWorker, 6, func() {
			payoutReconciliationWorker.Start()
			log.Info("Payout reconciliation worker STARTED (read-only)",
				zap.Int("stuck_threshold_minutes", cfg.Payout.StuckThresholdMinutes),
				zap.Int("reconciliation_interval_minutes", cfg.Payout.ReconciliationIntervalMinutes),
			)
		})
	} else {
		log.Info("Payout reconciliation worker DISABLED: set PAYOUT_ENABLE_RECONCILIATION=true to activate")
	}

	// Wrap nil payout workers in stub to avoid nil pointer issues.
	// NOTE: wrapWorkerOrNil cannot see through a typed-nil concrete pointer
	// (interface non-nil, value nil), which would make deps.X != nil true and
	// crash IsRunning. payoutWorker is fatal-on-error so never nil; the
	// reconciliation worker is genuinely optional, so it is guarded explicitly.
	payoutWorkerWrapper := wrapWorkerOrNil(payoutWorker)
	var payoutReconWorkerWrapper Worker = &noopWorker{}
	if payoutReconciliationWorker != nil {
		payoutReconWorkerWrapper = payoutReconciliationWorker
	}

	// =====================================================================
	// WITHDRAW MODULE - Seller Withdrawal API
	// =====================================================================
	//
	// Seller withdrawal endpoints:
	// - POST /api/v1/withdraw - Request withdrawal
	// - GET /api/v1/withdraw/history - Get withdrawal history
	//
	// Initialize verification service (required for seller verification check
	// in withdraw gate, and the seller-facing + admin verification HTTP).
	//
	// PHASE 2: pass adminAuditLogger and outboxRepository so every admin
	// transition (approve / reject / request_resubmission) writes an audit
	// row and emits a seller.verification.* outbox event atomically.
	userVerificationRepo := verificationRepo.NewUserVerificationRepository()
	verificationService := verificationApp.NewVerificationService(
		db.Pgx(),
		userVerificationRepo,
		adminAuditLogger,
		outboxRepository,
		capabilityChecker,
	)

	// GLOBAL KYC TRANSACTION GATES: every boundary consults the same canonical
	// authority (user_verifications.status == approved) through IsUserVerifiedTx.
	// Buy and Bid share ONE lifetime accumulation rule (completed For Sale +
	// Auction purchases): preflight, order creation, purchase completion, and
	// bid placement all consume order.EvaluatePurchaseKYC/PurchaseKYCRequired.
	// The preflight is read-only and never replaces the mutation gates.
	orderService.SetBuyerKYCGuard(verificationService)
	auctionService.SetBidderKYCGuard(verificationService)

	// ONE canonical Buy rule shared by the preflight CTA check, order creation,
	// and purchase completion. The preflight never writes; the mutation gates
	// remain the final authority.
	purchasePreflightService := orderApp.NewOrderPreflightService()
	purchasePreflightService.SetBuyerKYCGuard(verificationService)
	orderHandler.SetPurchasePreflightService(purchasePreflightService)

	// Initialize bank account repository (required for default bank account check)
	bankAccountRepo := bankaccountrepo.NewBankAccountRepository()

	// C6.1: bank account service + handler ÃƒÂ¢Ã¢â€šÂ¬Ã¢â‚¬Â seller self-service CRUD.
	bankAccountService := bankaccountApp.NewBankAccountService()
	bankAccountService.SetLogger(log.Logger)
	// Wire verification checker + outbox so post-approval mutations emit
	// bank_account.*_after_verification events (Patch E).
	bankAccountService.SetVerificationOutbox(verificationService, outboxRepository)
	bankAccountHandler := bankaccountHTTP.NewBankAccountHandler(bankAccountService, db.Pgx(), log.Logger)

	// ===== CANONICAL GEOGRAPHY MASTER =====
	// ONE master (canonical_geographies) + ONE read API. Address and Shipping
	// writes are validated against it so no consumer can define geographic
	// truth of its own.
	geographyRepo := geographyPlatform.NewRepository(db.Pgx().Pool())
	geographyService := geographyPlatform.NewService(geographyRepo, db.Pgx().Pool())
	geographyValidator := geographyPlatform.NewValidator()
	geographyHandler := geographyHTTP.NewHandler(geographyService, log.Logger)

	// Address handler — buyer shipping + seller sender CRUD.
	addressService := addressApp.NewAddressService()
	addressService.SetLogger(log.Logger)
	addressService.SetGeographyValidator(geographyValidator)
	// GEO deferred healing: the address transaction heals parked For Sale
	// listings once the primary origin is valid again (same-tx, advisory
	// → rows order).
	addressService.SetForSaleRepository(forSaleRepo.NewForSaleRepository())
	addressHandler := addressHTTP.NewAddressHandler(addressService, roleChecker, db.Pgx(), log.Logger)

	// Shipping coverage writes select canonical geographic entities only.
	sellerShippingService.SetGeographyValidator(geographyValidator)

	// Initialize withdraw service
	withdrawService := financeApp.NewWithdrawService(
		db.Pgx(),
		ledgerRepo,
		withdrawRepo,
		bankAccountRepo,
		roleChecker,
		accountStatusChecker,
		adminAuditLogger,
		verificationService,
		outboxRepository,
	)

	// Wire the canonical freeze-aware withdrawal authority into WithdrawService.
	withdrawAuthFinance := financeApp.NewFinanceService()
	withdrawAuthFinance.SetLogger(log.Logger)
	withdrawService.SetCanonicalAuthority(withdrawAuthFinance)

	// Wire the canonical configured seller withdrawal fee (admin-configurable,
	// Rp0 allowed) into WithdrawService. No hardcoded fee fallback exists.
	withdrawService.SetWithdrawalFeeProvider(configService)

	// Wire the unified withdrawal HTTP handler. POST /api/v1/withdraw now
	// drives the canonical finance-shape lifecycle (status=REQUESTED), which
	// is consumed end-to-end by AdminPayoutHandler, PayoutWorker, and
	// PayoutWebhookHandler.
	withdrawalHandlerUnified := financePayoutHTTP.NewWithdrawalHandlerUnified(
		withdrawService,
		db.Pgx(),
		log.Logger,
	)

	// Initialize admin payout handler for admin operations
	adminPayoutHandler := financePayoutHTTP.NewAdminPayoutHandler(
		withdrawService,
		db.Pgx(),
		adminAuditLogger,
		log.Logger,
		whitelistAuditRepo,
	)
	if approver, ok := payoutGateway.(financeWorker.PayoutApprover); ok {
		adminPayoutHandler.SetPayoutApprover(approver)
	}
	// Provider-verified recovery for SUBMISSION_UNCERTAIN: the reconciliation
	// service owns the trusted provider status query and the canonical
	// transition path. Wiring it lets the admin recover endpoint verify before
	// any refund instead of trusting an operator declaration.
	adminPayoutHandler.SetSubmissionResolver(payoutReconciliationService)

	// Initialize admin finance handler: canonical ledger export + invariant verifier endpoint
	adminFinanceHandler := financePayoutHTTP.NewAdminFinanceHandler(
		db.Pgx().Pool(),
		adminAuditLogger,
		log.Logger,
	)

	// ===== VERIFICATION MODULE (Phase 2 ÃƒÂ¢Ã¢â€šÂ¬Ã¢â‚¬Â operationalized) =====
	// Canonical seller verification surface.
	//
	// USER-FACING endpoints (active + email-verified; NO seller gate):
	//   POST /api/v1/verification/documents/upload-url
	//   POST /api/v1/verification/submit
	//   GET  /api/v1/verification/status
	//
	// ADMIN endpoints (gated by RequireCapability("seller.verification.review")):
	//   GET  /api/v1/admin/seller-verifications/pending
	//   POST /api/v1/admin/seller-verifications/:seller_id/approve
	//   POST /api/v1/admin/seller-verifications/:seller_id/reject
	//   POST /api/v1/admin/seller-verifications/:seller_id/request-resubmission
	//
	// Lifecycle truth lives on user_verifications (one row per user, 8
	// canonical statuses); verification_documents holds immutable uploaded
	// evidence (KTP + selfie) with NO independent review state. The document
	// service drives the seller-level lifecycle into pending_review on every
	// submit, atomically; the API derives each document's status from that
	// lifecycle.
	verificationDocumentRepo := verificationRepo.NewVerificationDocumentRepository()
	verificationDocumentService := verificationApp.NewVerificationDocumentService(
		db.Pgx(),
		verificationDocumentRepo,
		userVerificationRepo,
		outboxRepository,
	)
	var kycNIKCipher *verificationNIKCrypto.Cipher
	if cfg.KYC.NIKEncryptionKey != "" || cfg.KYC.NIKFingerprintKey != "" {
		cipher, err := verificationNIKCrypto.New(
			cfg.KYC.NIKEncryptionKey,
			cfg.KYC.NIKFingerprintKey,
		)
		if err != nil {
			// main() validates and exits before InitServices in the canonical
			// server. Tests/corpus drivers may not wire NIK keys; keep the
			// service fail-closed (submit returns KYC_NOT_CONFIGURED).
			log.Logger.Error("KYC NIK protection not configured; submission will fail closed", zap.Error(err))
		} else {
			kycNIKCipher = cipher
		}
	}
	verificationDocumentService.SetNIKProtection(kycNIKCipher, userVerificationRepo)
	verificationHandler := verificationHTTP.NewVerificationHandler(
		verificationDocumentService,
		verificationService,
		log.Logger,
	)
	adminVerificationHandler := verificationHTTP.NewAdminVerificationHandler(
		verificationService,
		verificationDocumentService,
		log.Logger,
	)
	adminVerificationHandler.SetBankAccountReader(db.Pgx(), bankAccountRepo)
	// Wire bank account reader into VerificationService so ApproveVerification
	// can snapshot reviewed_bank_account_ids at KYC approval time (GUARD 5 seed).
	verificationService.SetBankAccountReader(db.Pgx(), bankAccountRepo)
	// Approval is fail-closed without evidence + NIK uniqueness guards.
	verificationService.SetApprovalGuards(verificationDocumentRepo, userVerificationRepo)

	// Wire S3 presign configuration. General media (upload-url, chat, read
	// resolution) targets the private media bucket (S3_BUCKET_NAME), which
	// CloudFront fronts via OAC. KYC documents target a SEPARATE private
	// bucket (S3_KYC_BUCKET_NAME) that is never a CloudFront origin: admin
	// reads are short-lived presigned GET URLs only. There is no fallback
	// from the KYC bucket to the media bucket ÃƒÂ¢Ã¢â€šÂ¬Ã¢â‚¬Â when S3_KYC_BUCKET_NAME is
	// unset, the KYC presigner stays nil and KYC presign routes return 503.
	awsPresignCfg := s3presign.Config{
		Region:    cfg.AWS.S3BucketRegion,
		AccessKey: cfg.AWS.AccessKeyID,
		SecretKey: cfg.AWS.SecretAccessKey,
		Bucket:    cfg.AWS.S3BucketName,
	}
	if cfg.AWS.AccessKeyID != "" && cfg.AWS.SecretAccessKey != "" && cfg.AWS.S3KYCBucketName != "" {
		kycPresignCfg := awsPresignCfg
		kycPresignCfg.Bucket = cfg.AWS.S3KYCBucketName
		kycPresigner := &s3PresignerAdapter{cfg: kycPresignCfg}
		verificationHandler.SetPresigner(kycPresigner)
		adminVerificationHandler.SetPresigner(kycPresigner)
	}
	mediaUploadHandler := mediauploadHTTP.NewHandler(awsPresignCfg, log.Logger)
	// media_staging live-markers for creation-lifecycle orphan safety.
	mediaUploadHandler.SetDB(db.Pgx())

	// External Product creative validation: inspect the actual S3 object before
	// attachment, and make an attached creative key immutable so the validated
	// bytes cannot be replaced under the same reference.
	if err := awsPresignCfg.Validate(); err == nil {
		promotionService.SetMediaValidator(promotionApp.NewExternalProductMediaValidator(
			promotionApp.NewS3ExternalProductMediaObjectStore(awsPresignCfg),
		))
	} else {
		log.Logger.Warn("External Product media validation disabled: S3 media storage is not configured")
	}
	mediaUploadHandler.SetAttachedExternalProductMediaKeyChecker(
		func(ctx context.Context, storageKey string) (bool, error) {
			var attached bool
			err := db.Pgx().Pool().QueryRow(ctx, `
				SELECT EXISTS(
					SELECT 1 FROM promotion_creative_media_assets WHERE storage_key = $1
					UNION ALL
					SELECT 1 FROM external_product_media WHERE storage_key = $1
				)
			`, storageKey).Scan(&attached)
			return attached, err
		},
	)
	// The attached-key checker is REQUIRED: a fixed-key upload must never
	// be treated as unattached merely because the checker is missing.
	// Fail startup rather than registering a partially configured handler.
	if err := mediaUploadHandler.Validate(); err != nil {
		log.Fatal("media upload handler setup failed: required dependency missing",
			zap.Error(err),
			zap.String("gate", "MEDIA-ATTACHMENT-INTEGRITY"),
		)
	}

	// Chat media shares the SAME presign configuration as general
	// media upload: chat owns the room-scoped asset lifecycle (register ÃƒÂ¢Ã¢â‚¬Â Ã¢â‚¬â„¢ attach
	// ÃƒÂ¢Ã¢â‚¬Â Ã¢â‚¬â„¢ sweep), not a second presign implementation. Read URLs on both
	// register responses resolve through mediaresolve (configured below).
	chatHandler.SetMediaPresigner(awsPresignCfg)

	// Configure the shared media read-resolution authority (mediaresolve) once
	// at bootstrap so persisted storage keys resolve to CDN (or presigned GET)
	// read URLs on every read surface ÃƒÂ¢Ã¢â€šÂ¬Ã¢â‚¬Â user profile cover photo included
	// (STAGE 4F-1). When AWS is unconfigured the resolver falls back to
	// pass-through for absolute URLs, matching the pre-existing behavior of
	// the content/for-sale/auction projections.
	mediaresolve.SetDefaultConfig(mediaresolve.Config{
		PresignCfg: awsPresignCfg,
		CDNBaseURL: cfg.AWS.CDNBaseURL,
		ReadTTL:    5 * time.Minute,
	})

	// ===== SELLER STORE IMAGE RECONCILIATION WORKER =====
	// Periodic orphan store-photo cleanup in the shared media bucket
	// (images/stores/). Shares the app's canonical seller repository, the
	// same transaction runner (db.WithTx), and the SAME media-bucket presign
	// config used by upload/read paths. Registration is withheld when the
	// storage config is invalid (sellerStoreImageReconciliationStartAllowed
	// logs the reason explicitly). Start only happens via workerLifecycle, so
	// StartWorkers owns the single-start lifecycle; a second StartWorkers
	// call is a no-op and cannot double-register the goroutine loop.
	// Default ON. Disable: DISABLE_SELLER_STORE_IMAGE_RECONCILIATION_WORKER=true
	sellerStoreImageReconciliationWorker := worker.NewSellerStoreImageReconciliationWorker(
		db.WithTx,
		log.Logger,
		awsPresignCfg,
		sellerRepository,
	)
	if sellerStoreImageReconciliationStartAllowed(awsPresignCfg, log.Logger) {
		addWorkerLifecycle(&workerLifecycle, sellerStoreImageReconciliationWorker, 31, func() {
			sellerStoreImageReconciliationWorker.Start()
			log.Info("SellerStoreImageReconciliationWorker started (store photo hygiene)",
				zap.Duration("grace_period", worker.DefaultStoreImageGracePeriod),
				zap.Duration("interval", worker.DefaultStoreImageReconcileInterval),
			)
		})
	} else {
		_ = sellerStoreImageReconciliationWorker
	}

	// ===== MEDIA ORPHAN RECONCILIATION WORKER =====
	// Reclaims S3 objects under images/content, videos/content,
	// images/commerce, videos/commerce that are older than the safety TTL
	// and referenced by NO valid entity (post_media / comment_media /
	// products.media_urls / external_product_media). This is the orphan
	// cleanup authority that replaces the Owner-locked (rejected) client
	// /media/delete-url endpoint: cleanup is server-side only, and media
	// still cited by a valid entity is NEVER deleted.
	// Default ON. Disable: DISABLE_MEDIA_ORPHAN_RECONCILIATION_WORKER=true
	mediaOrphanReconciliationWorker := worker.NewMediaOrphanReconciliationWorker(
		db.Pgx(),
		awsPresignCfg,
		log.Logger,
	)
	if mediaOrphanReconciliationWorker.Enabled() &&
		!strings.EqualFold(os.Getenv("DISABLE_MEDIA_ORPHAN_RECONCILIATION_WORKER"), "true") {
		addWorkerLifecycle(&workerLifecycle, mediaOrphanReconciliationWorker, 37, func() {
			mediaOrphanReconciliationWorker.Start()
			log.Info("MediaOrphanReconciliationWorker started (creation-media hygiene)")
		})
	} else {
		_ = mediaOrphanReconciliationWorker
	}

	// ===== FEED MODULE =====
	// Initialize feed service
	feedService := feedApp.NewFeedService(feedrepo.NewFeedRepository())

	// Feed evaluator ÃƒÂ¢Ã¢â€šÂ¬Ã¢â‚¬Â canonical business truth = enforce. The
	// observability runner is optional (disabled by default) and never
	// affects the response. Mode validity was already enforced once at
	// /feed enforcement is unconditional.
	var feedShadowRunner *evaluator.FeedShadowRunner
	if strings.EqualFold(os.Getenv("EVALUATOR_SHADOW_FEED_ENABLED"), "true") {
		feedShadowRunner = evaluator.NewFeedShadowRunner(log.Logger)
	}
	// P3A ÃƒÂ¢Ã¢â€šÂ¬Ã¢â‚¬Â Promotion feed injector. Interleaves active promoted items into
	// the organic feed. Nil-safe: a nil injector disables injection entirely.
	// CANONICAL CONVERGENCE: feed uses ONLY canonical handoff.
	// CANONICAL PRODUCTION DELIVERY PATH: the injector receives the issue-only
	// TicketIssuer. It issues a server-issued viewer-bound Delivery Ticket and
	// NEVER qualifies or charges; the authenticated viewer's evidence at
	// POST /promotions/qualifications is the only QVI path.
	feedPromotionInjector := feedHTTP.NewFeedPromotionInjector(
		canonicalDeliveryHandoffService,
		canonicalDeliveryMeasurementService,
		canonicalDeliveryService,
		db.Pgx().Pool(),
		log.Logger,
	)
	feedHandler := feedHTTP.NewFeedHandler(feedService, db.Pgx(), log.Logger, feedShadowRunner, feedPromotionInjector)

	// COMMERCE PROMOTION BRIDGE (Marketplace For Sale + Auction tabs).
	//
	// ONE engine: it consumes the SAME canonical handoff, the SAME issue-only
	// TicketIssuer, and the SAME measurement sink as the Feed bridge. It adds no
	// delivery or billing authority ÃƒÂ¢Ã¢â€šÂ¬Ã¢â‚¬Â only placement assignment and the
	// promoted_items sidecar shape.
	//
	// AD DENSITY: one card per page per tab (owner decision).
	commercePromotionInjector := commercepromotion.New(
		canonicalDeliveryHandoffService,
		canonicalDeliveryService,
		canonicalDeliveryMeasurementService,
		db.Pgx().Pool(),
		log.Logger,
	)
	// REQUIRED DEPENDENCY INVARIANT: a missing canonical authority is a
	// composition defect. Fail loudly at boot rather than silently serving no
	// promotions (or un-billable cards) at runtime.
	if err := commercePromotionInjector.Validate(); err != nil {
		log.Logger.Error("commerce promotion composition failed", zap.Error(err))
		panic(fmt.Sprintf("commerce promotion composition: %v", err))
	}
	forSaleHandler.SetPromotionInjector(commercePromotionInjector)
	auctionHandler.SetPromotionInjector(commercePromotionInjector)

	// ===== LIKE MODULE (constructed here so PostService can receive it
	// as an injected dependency instead of building its own copy) =====
	// LikeService provides governance for content likes: block check,
	// deleted-content guard, outbox event emission, invariant logging.
	likeRepo := likerepo.NewLikeRepository()
	likeService := likeApp.NewService(
		db.Pgx(),
		postRepo,
		likeRepo,
		outboxRepository,
		blockChecker,
		likeApp.NewZapInvariantLogger(log.Logger),
		// Scrub post.liked notifications on UNLIKE so a LIKE after an
		// UNLIKE emits a fresh notification (occurrence-scoped lifecycle).
		&notificationRepoImpl.NotificationRepository{},
	)

	// ===== CONTENT MODULE =====
	// Initialize content service with account status checker
	// contentRepo/likeRepo are injected (shared instances) rather
	// than self-constructed, so PostService no longer hides its own DB
	// wiring behind NewPostService. likeService stays in the like
	// module; its content write path routes through the like handler.
	postService := postApp.NewPostService(
		postRepo,
		likeRepo,
		roleChecker,
		accountStatusChecker,
		nil, // InvariantLogger - optional
	)
	postService.SetIdempotencyRepository(idempotencyRepoPkg.NewRepository())
	postService.SetOutboxInserter(outboxRepository)
	postService.SetBlockChecker(blockChecker)
	// Mention occurrences are the canonical Post Mention write authority.
	postService.SetMentionRepository(postrepo.NewMentionRepository())
	// Content detail evaluator ÃƒÂ¢Ã¢â€šÂ¬Ã¢â‚¬Â canonical business truth = enforce. The
	// observability runner is optional (disabled by default). Mode
	// validity was already enforced once at boot via
	// /posts/:id enforcement is unconditional.
	// F1-W3B ÃƒÂ¢Ã¢â€šÂ¬Ã¢â‚¬Â NewPostDetailShadowRunner no longer accepts a
	// *pgxpool.Pool. Overlay hydration now happens at the handler
	// boundary (content_viewercontext.go); the runner is a pure observer.
	var contentDetailShadowRunner *evaluator.PostDetailShadowRunner
	if strings.EqualFold(os.Getenv("EVALUATOR_SHADOW_CONTENT_DETAIL_ENABLED"), "true") {
		contentDetailShadowRunner = evaluator.NewPostDetailShadowRunner(log.Logger)
	}
	contentHandler := contentHTTP.NewPostHandler(
		postService,
		roleChecker,
		db.Pgx(),
		log.Logger,
		contentDetailShadowRunner,
	)

	// ===== COMMENT MODULE =====
	// Initialize comment repository and service.
	// Constructed AFTER the CONTENT MODULE so the single canonical instance
	// of PostService (built above) can be injected into the comment
	// handler. GET /posts/:id/comments (ListComments) dereferences
	// CommentHandler.contentService for its parent-content visibility gate;
	// wiring nil earlier made the production list endpoint panic at runtime.
	commentRepo := postrepo.NewCommentRepository()
	commentMediaRepo := postrepo.NewCommentMediaRepository()
	// C-IPC ÃƒÂ¢Ã¢â€šÂ¬Ã¢â‚¬Â idempotency_records authority shared with commerce-reference
	// comment creates. Wired so normal comment POST enforces the mandatory
	// Idempotency-Key header (replay vs conflict) inside AddComment.
	idempotencyCommentRepo := idempotencyRepoPkg.NewRepository()
	var commentService *postApp.CommentService
	commentService = postApp.NewCommentService(
		postRepo, // E3.3 ÃƒÂ¢Ã¢â€šÂ¬Ã¢â‚¬Â wired (previously nil, causing AddComment panic)
		commentRepo,
		forSaleService,
		auctionService, // auctionValidator ÃƒÂ¢Ã¢â€šÂ¬Ã¢â‚¬Â canonical Auction loader
		postService,    // visibilityChecker ÃƒÂ¢Ã¢â€šÂ¬Ã¢â‚¬Â canonical V-VISIBILITY via PostService.GetPostVisibleToViewer
		outboxRepository,
		idempotencyCommentRepo,
		blockChecker,
		nil, // invariantLogger - optional
	)

	// ===== COMMERCE RESPONSE AUTHORIZATION =====
	// Canonical Commerce Response resource reference validator: single validation point
	// for ForSale/Auction existence + state validation. Displayability only.
	// Consumed by Create Content, Comment, and Chat.
	commerceRefValidator := commerceResponse.NewValidator(
		forSaleRepository, // ForSaleGetter ÃƒÂ¢Ã¢â€šÂ¬Ã¢â‚¬Â already constructed in FOR SALE MODULE
		auctionRepository, // AuctionGetter ÃƒÂ¢Ã¢â€šÂ¬Ã¢â‚¬Â already constructed in AUCTION MODULE
	)
	postService.SetCommerceReferenceValidator(commerceRefValidator)
	commentService.SetCommerceReferenceValidator(commerceRefValidator)
	commentService.SetCommentMediaRepository(commentMediaRepo)
	// Mention occurrences are the canonical Comment Mention write authority.
	commentService.SetMentionRepository(postrepo.NewMentionRepository())
	chatService.SetCommerceReferenceValidator(commerceRefValidator)

	commentHandler := contentHTTP.NewCommentHandler(
		commentService,
		postService, // canonical PostService instance from CONTENT MODULE above
		roleChecker,
		db.Pgx(),
		log.Logger,
	)

	// ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ DO NOT ENABLE ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬
	// MODERATION MODULE (Trust MVP) - Event Handlers
	// ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬
	// MODERATION ENFORCEMENT (Batch 71 ÃƒÂ¢Ã¢â€šÂ¬Ã¢â‚¬Â safe enablement)
	//
	// Processes moderation.*.removed / .restored events to soft-delete
	// content, comments, forSales, and suspend/restore users.
	//
	// SAFE handlers (zero money risk, zero buyer-hold risk):
	//   content.removed/restored, comment.removed/restored,
	//   forSale.removed/restored, user.suspended/restored
	//
	// PARKED handler (consumed but no-op):
	//   auction.removed ÃƒÂ¢Ã¢â€šÂ¬Ã¢â‚¬Â requires moderation-specific cancel authority
	//   (IsSeller rejects uuid.Nil; CanCancel rejects active-with-bids)
	//
	// Default ON. Disable via DISABLE_MODERATION_EVENT_HANDLER=true.
	// ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬
	// SLICE 5: EnforcementRepository for canonical Enforcement persistence.
	enforcementRepository := moderationRepo.NewEnforcementRepository()

	if workerEnabled("MODERATION_EVENT_HANDLER", true, log.Logger) {
		if _, err := outboxWorker.SetupModerationHandlers(
			db.Pgx(),
			postService,           // SoftDeleteForModeration / RestoreFromModeration
			commentService,        // SoftDeleteForModeration / RestoreFromModeration
			forSaleService,        // Withdraw (idempotent on terminal state)
			auctionService,        // CancelForModeration (governance bypass)
			userRepository,        // Update account_status (suspended / active)
			enforcementRepository, // SLICE 5: enforcement write-back
			notifEventHandler,     // fanout: notification fires AFTER enforcement
		); err != nil {
			log.Fatal("moderation enforcement setup failed: required dependency missing",
				zap.Error(err),
				zap.String("gate", "MODERATION-ENFORCEMENT"),
			)
		}
		log.Info("Moderation event handlers registered with outbox worker (enforcement + notification fanout)")

		// Moderation suspension ÃƒÂ¢Ã¢â‚¬Â Ã¢â‚¬â„¢ WS eviction (mirrors CHAT-3 ban eviction).
		// Must be called AFTER SetupModerationHandlers so fanout picks up the
		// existing handler that sets account_status='suspended'.
		outboxWorker.SetupModerationWSEvictionHandler(realtimeHub)
	} else {
		log.Warn("moderation enforcement disabled ÃƒÂ¢Ã¢â€šÂ¬Ã¢â‚¬Â moderation outbox events will no-op")
	}

	// ===== LIKE MODULE =====
	// likeService/likeRepo were constructed earlier (ahead of the CONTENT
	// MODULE section) so PostService could receive the same shared
	// instances via injection; reused here for likeHandler.
	commentLikeService := likeApp.NewCommentLikeService(
		db.Pgx(),
		postRepo,
		commentRepo,
		likerepo.NewTargetLikeRepository(),
		blockChecker,
	)
	likeHandler := likeHTTP.NewLikeHandler(db.Pgx(), log.Logger, likeService, commentLikeService)

	// ===== MODERATION MODULE ÃƒÂ¢Ã¢â€šÂ¬Ã¢â‚¬Â CANONICAL REPORT + CASE RUNTIME (SLICE 2+3) =====
	// The legacy GovernanceCase intake (CreateCase ÃƒÂ¢Ã¢â‚¬Â Ã¢â‚¬â„¢ moderation_cases) has been
	// removed. The canonical Report service is the single Report authority.
	// SLICE 3: CaseRepository provides atomic Report ÃƒÂ¢Ã¢â‚¬Â Ã¢â‚¬â„¢ Case correlation.
	reportRepository := moderationRepo.NewReportRepository()
	caseRepository := moderationRepo.NewCaseRepository()
	decisionRepository := moderationRepo.NewDecisionRepository()

	reportService := moderationApp.NewReportService(db.Pgx(), reportRepository, caseRepository, outboxRepository)
	reportHandler := moderationHTTP.NewReportHandlerWithDeps(reportService, db.Pgx(), caseRepository, decisionRepository, log.Logger)

	decisionService := moderationApp.NewDecisionService(db.Pgx(), caseRepository, decisionRepository, enforcementRepository, outboxRepository, auditService)

	// SLICE 6: Canonical admin governance handler ÃƒÂ¢Ã¢â€šÂ¬Ã¢â‚¬Â pure adapter to existing services.
	governanceAdminHandler := moderationHTTP.NewGovernanceAdminHandler(
		db.Pgx(),
		caseRepository,
		reportRepository,
		decisionService,
		enforcementRepository,
		decisionRepository,
		auditService,
		log.Logger,
	)

	// ===== SOCIAL MODULE =====
	// Initialize social service for follow/block/mute operations
	socialService := socialApp.NewSocialServiceWithDefaults(db, outboxRepository)
	// Initialize social handler
	followHandler := socialhttp.NewFollowHandler(
		socialService,
		db.Pgx(),
		log.Logger,
	)

	// ===== SHIPPING QUOTE MODULE =====
	// Initialize shipping quote service and handler for manual shipping quotes via chat
	//
	// BUSINESS TRUTH:
	// - ShippingQuote has a bounded lifecycle (active/expired/used/superseded/
	//   invalid/unavailable) with a server-authoritative expiry
	// - Used as fallback when forSale lacks shipping coverage
	// - Seller creates quote ÃƒÂ¢Ã¢â‚¬Â Ã¢â‚¬â„¢ chat message sent ÃƒÂ¢Ã¢â‚¬Â Ã¢â‚¬â„¢ buyer can checkout
	// - API: POST /api/v1/chat/:chat_id/shipping-quote
	// Note: shippingQuoteRepository already initialized above for forSale service
	shippingQuoteRepository = shippingQuoteRepo.NewShippingQuoteRepository()
	chatRepositoryForQuote := chatRepo.NewChatRepository()
	shippingQuoteRoomGetter := &shippingQuoteRoomGetterAdapter{repo: chatRepositoryForQuote}
	forSaleRepositoryForQuote := forSaleRepo.NewForSaleRepository()
	shippingQuoteService := shippingQuoteApp.NewService(
		db.Pgx(),
		shippingQuoteRepository,
		shippingQuoteRoomGetter,
		forSaleRepositoryForQuote,
		auctionRepository,
		chatService,
		orderRepository, // HARD FIX: Order repository for quote reactivation validation
		log.Logger,
	)
	shippingQuoteHandler := shippingQuoteHTTP.NewHandler(
		shippingQuoteService,
		shippingQuoteRoomGetter,
		db.Pgx(),
		log.Logger,
	)

	// HARD FIX: Wire up shipping quote service to order service for quote reactivation
	// This must be done after both services are created to avoid circular dependency
	orderService.SetShippingQuoteService(shippingQuoteService)
	// The SAME Shipping Quote service is the ONE authority for checkout
	// validation + USED transition; order creation delegates to it.
	orderService.SetShippingQuoteCheckoutAuthority(shippingQuoteService)

	// Quote destinations are canonical Geography identities: the master
	// validates the codes and supplies the stored names. Fail closed when the
	// validator is missing.
	shippingQuoteService.SetGeographyValidator(geographyValidator)

	// Conversation shipping-quote projection wiring: the chat message read path
	// projects a viewer-scoped actionability envelope onto shipping-quote
	// messages by delegating to the Shipping commerce authority. Chat never
	// computes quote lifecycle itself. Wired here because shippingQuoteService
	// is constructed after chatHandler.
	chatHandler.SetShippingQuoteProjectionResolver(newShippingQuoteProjectionResolver(shippingQuoteService))
	// Conversation offer capability: the SAME Shipping authority answers
	// whether the seller may offer a quote to THIS room's counterpart. The
	// answer controls CTA visibility only; CreateShippingQuote still validates.
	chatHandler.SetShippingQuoteOfferEligibilityResolver(newShippingQuoteOfferEligibilityResolver(shippingQuoteService))

	// ===== RATING MODULE =====
	// Initialize rating service and handlers for buyerÃƒÂ¢Ã¢â‚¬Â Ã¢â‚¬â„¢seller order ratings
	//
	// BUSINESS TRUTH:
	// - Rating is IMMUTABLE (no update/delete after creation)
	// - Only buyer can rate seller (not sellerÃƒÂ¢Ã¢â‚¬Â Ã¢â‚¬â„¢buyer)
	// - One rating per order (enforced by UNIQUE constraint)
	// - Order must be completed before rating
	//
	// API Endpoints:
	// - POST /api/v1/orders/{id}/ratings - Create rating for completed order
	// - GET /api/v1/orders/{id}/ratings - Rating carried by the order (404 = not rated)
	// - GET /api/v1/users/{id}/ratings - Get ratings received by seller
	// - GET /api/v1/users/{id}/ratings/given - Get ratings given by profile owner
	// - GET /api/v1/users/me/ratings/given - Get ratings given by buyer
	ratingService := ratingApp.NewRatingService()
	ratingHandler := ratingHTTP.NewRatingHandler(
		ratingService,
		roleChecker,
		db.Pgx(),
		log.Logger,
	)

	// Z5. Rating Invalidation Worker — eventual-consistency safety net.
	//
	// PRIMARY PATH: refund settlement (OrderCompletionService.SyncRefundSettlementFromGatewayAck)
	// does not invalidate ratings inline; this worker catches refunded or
	// partially_refunded orders whose ratings still contribute to reputation.
	//
	// MUTATIONS: Sets invalidated_at on order_ratings only. No ledger, no order state.
	// Default ON: without this, a primary-path failure leaves a refunded order contributing
	// to seller reputation indefinitely.
	// Disable: DISABLE_RATING_INVALIDATION_WORKER=true
	ratingInvalidationWorker := worker.NewRatingInvalidationWorker(
		db,
		log.Logger,
		ratingService,
	)
	if workerEnabled("RATING_INVALIDATION_WORKER", true, log.Logger) {
		addWorkerLifecycle(&workerLifecycle, ratingInvalidationWorker, 39, func() {
			ratingInvalidationWorker.Start()
			log.Info("RatingInvalidationWorker started",
				zap.Duration("check_interval", worker.DefaultRatingInvalidationInterval),
				zap.Int("batch_size", worker.DefaultRatingInvalidationBatchSize),
			)
		})
	} else {
		_ = ratingInvalidationWorker
	}

	// Promotion handler ÃƒÂ¢Ã¢â€šÂ¬Ã¢â‚¬Â canonical external-product surface only (legacy package/ownership/instance purged, canonical is promotion_contracts)

	// =============================================================================
	// CANONICAL PROMOTION CONTRACT RUNTIME COMPOSITION (PHASE 4A)
	// =============================================================================
	// Makes the canonical PromotionContractService production-reachable. This
	// composition supplies the delivery repository ONLY so Finalize can
	// invalidate outstanding tickets against the canonical delivery boundary.
	// The active ticket issuance/QVI authority is the separate DeliveryService
	// wired earlier; this contract service performs no delivery activation.
	// The seller eligibility gate delegates to the canonical auth.RoleChecker
	// seller-capability authority (same market authority used by For Sale /
	// Auction creation gates).
	canonicalContractService := contractApp.NewPromotionContractService(
		db.Pgx(),
		settlementFinanceService, // canonical shared FinanceService instance
		configService,
		contractApp.NewRoleCheckerSellerEligibilityGate(roleChecker), // real seller-capability authority
		deliveryRepoImpl.NewDeliveryRepository(db.Pgx()),             // canonical ticket persistence (no trigger)
	)
	canonicalContractService.SetBillingService(billingService)
	canonicalContractService.SetOutbox(outboxRepository)
	canonicalContractService.SetCreativeMediaValidator(func(
		ctx context.Context, userID uuid.UUID, storageKey, mediaType string,
	) (*contractApp.ValidatedCreativeMedia, error) {
		validated, err := promotionService.ValidateExternalProductMedia(
			ctx, userID, storageKey, promotionEntity.ExternalProductMediaType(mediaType),
		)
		if err != nil {
			var invalid *promotionApp.ExternalProductMediaValidationError
			if errors.As(err, &invalid) {
				return nil, fmt.Errorf("%w: %s", contractApp.ErrPromotionCreativeInvalid, invalid.Message)
			}
			var processing *promotionApp.ExternalProductMediaProcessingError
			if errors.As(err, &processing) {
				return nil, fmt.Errorf("%w: %s", contractApp.ErrPromotionMediaValidationUnavailable, processing.Message)
			}
			return nil, err
		}
		return &contractApp.ValidatedCreativeMedia{
			MediaType:  string(validated.MediaType),
			StorageKey: validated.StorageKey,
			URL:        validated.URL,
			Metadata:   validated.Metadata,
		}, nil
	})
	// Single funding/activation authority used by webhook and discovery.
	billingService.SetPromotionContractFundingFinalizer(canonicalContractService)
	// Queue operability wiring: canonical For Sale / Auction authority delegation.
	{
		opChecker := promotionApp.NewOperabilityCheckerImpl(db.Pgx())
		adapter := &canonicalPromotionOperabilityAdapterForContract{checker: opChecker}
		canonicalContractService.SetTargetOperability(adapter)
	}
	canonicalContractHandler := contractHTTP.NewContractHandler(canonicalContractService, canonicalDeliveryMeasurementService, log.Logger)
	canonicalContractHandler.SetPaymentMethodReader(paymentMethodRepository)
	canonicalContractHandler.SetDB(db.Pgx())

	// READ-ONLY Admin Promotion monitoring. This handler projects existing
	// contract/QVI/ticket/ledger rows and owns no lifecycle or financial
	// authority.
	promotionMonitoringHandler := promotionMonitoringHTTP.NewAdminMonitoringHandler(
		promotionMonitoringRepoImpl.NewAdminMonitoringRepository(db.Pgx().Pool()),
		log.Logger,
	)

	// =============================================================================
	// CANONICAL PROMOTION FINALIZATION WORKER
	// =============================================================================
	// One worker finalizes:
	//   - prepared contracts at funding_expires_at (credit release);
	//   - active contracts at planned_finish (delivery settlement + release).
	// The worker owns NO finalization logic and NO ledger writes ÃƒÂ¢Ã¢â€šÂ¬Ã¢â‚¬Â concurrency
	// safety and exact-once release live in the canonical boundary.
	promotionFinalizationWorker := worker.NewPromotionFinalizationWorker(canonicalContractService, log.Logger)
	promotionFinalizationWorker.SetFrozenCheck(func(ctx context.Context) (bool, error) {
		return promotionCutover.IsFrozen(ctx, db.Pgx())
	})
	if workerEnabled("PROMOTION_FINALIZATION_WORKER", true, log.Logger) {
		addWorkerLifecycle(&workerLifecycle, promotionFinalizationWorker, 40, func() {
			promotionFinalizationWorker.Start()
			log.Info("PromotionFinalizationWorker started",
				zap.Duration("check_interval", worker.DefaultPromotionFinalizationInterval),
				zap.Int("batch_size", worker.DefaultPromotionFinalizationBatchSize),
			)
		})
	} else {
		_ = promotionFinalizationWorker
	}

	// =============================================================================
	// CANONICAL PROMOTION DELIVERY COMPOSITION (PHASE 4C ÃƒÂ¢Ã¢â€šÂ¬Ã¢â‚¬Â ACTIVE PATH)
	// =============================================================================
	// The canonical DeliveryService is THE production delivery authority for
	// ticket issuance and THE QVI financial authority for evidence
	// qualification. Feed injectors receive the issue-only TicketIssuer;
	// only POST /promotions/qualifications can create a billable QVI and book
	// the exact cumulative CPM charge through FinanceService. The gate consumes
	// IsPromotionDeliveryEnabled; selection carries the same single gate.
	// Geography wired for hard gate.

	// ===== FEDERATED SEARCH CONTRACT REALIGN PACK V1 =====
	// Initialize search domain for federated search across content, users, forSales
	//
	// FEDERATED SEARCH STRATEGY:
	// - Each domain has its own search endpoint
	// - Search domain provides unified handlers that query domain-specific repositories
	// - No unified search backend abstraction - queries are federated
	//
	// SEARCH ENDPOINTS (canonical ÃƒÂ¢Ã¢â€šÂ¬Ã¢â‚¬Â all served by SearchHandler):
	// - GET /api/v1/search/for-sale  - For Sale search (keyset: next_cursor + has_more)
	// - GET /api/v1/search/auctions  - Auction search (offset + exact total)
	// - GET /api/v1/search/posts     - Post search (offset + total + has_more)
	// - GET /api/v1/search/users     - User search (offset + exact total)
	// - GET /api/v1/search/history   - Get search history
	// - POST /api/v1/search/history  - Save search history
	// - DELETE /api/v1/search/history - Clear search history
	// - DELETE /api/v1/search/history/:id - Delete specific history item
	// Browse (/for-sale, /auctions) is a SEPARATE surface from Search.

	// ===== ELASTICSEARCH FOUNDATION (USERS + FOR SALE + AUCTION SEARCH) =====
	// The ONE Elasticsearch client behind Search, shared by the search
	// repository (candidate queries), the reconcile workers (writes), and
	// the es_reindex command (rebuilds). Boot is fail-soft: an unreachable
	// cluster logs a loud error, /search/users, /search/for-sale and
	// /search/auctions answer structured 503 (entity.ErrSearchUnavailable ÃƒÂ¢Ã¢â€šÂ¬Ã¢â‚¬Â
	// NO SQL fallback), and
	// the reconcile workers retry alias bootstrap every cycle.
	var searchUsersEngine searchIface.UsersSearchEngine
	var searchForSaleEngine searchIface.ForSaleSearchEngine
	var searchESIndex *searchES.Index
	esClient, esErr := searchES.NewClient(cfg.Elasticsearch.URL, cfg.Elasticsearch.Username, cfg.Elasticsearch.Password)
	if esErr != nil {
		log.Error("elasticsearch client construction failed ÃƒÂ¢Ã¢â€šÂ¬Ã¢â‚¬Â /search/users, /search/for-sale and /search/auctions will answer 503 SEARCH_UNAVAILABLE",
			zap.String("url", cfg.Elasticsearch.URL), zap.Error(esErr))
	} else {
		searchESIndex = searchES.NewIndex(esClient, log.Logger)
		searchUsersEngine = searchESIndex
		searchForSaleEngine = searchESIndex
		if pingErr := searchESIndex.Ping(context.Background()); pingErr != nil {
			log.Error("elasticsearch unreachable at boot ÃƒÂ¢Ã¢â€šÂ¬Ã¢â‚¬Â /search/users, /search/for-sale and /search/auctions will answer 503 SEARCH_UNAVAILABLE until it recovers",
				zap.String("url", cfg.Elasticsearch.URL), zap.Error(pingErr))
		} else {
			if ensureErr := searchESIndex.EnsureAlias(context.Background(), searchES.UsersAlias, searchES.UsersIndexDefinition()); ensureErr != nil {
				log.Error("elasticsearch users alias bootstrap failed ÃƒÂ¢Ã¢â€šÂ¬Ã¢â‚¬Â reconcile worker will retry", zap.Error(ensureErr))
			} else {
				log.Info("elasticsearch users index ready", zap.String("alias", searchES.UsersAlias))
			}
			if ensureErr := searchESIndex.EnsureAlias(context.Background(), searchES.ForSaleAlias, searchES.ForSaleIndexDefinition()); ensureErr != nil {
				log.Error("elasticsearch for-sale alias bootstrap failed ÃƒÂ¢Ã¢â€šÂ¬Ã¢â‚¬Â reconcile worker will retry", zap.Error(ensureErr))
			} else {
				log.Info("elasticsearch for-sale index ready", zap.String("alias", searchES.ForSaleAlias))
			}
			if ensureErr := searchESIndex.EnsureAlias(context.Background(), searchES.AuctionsAlias, searchES.AuctionsIndexDefinition()); ensureErr != nil {
				log.Error("elasticsearch auctions alias bootstrap failed ÃƒÂ¢Ã¢â€šÂ¬Ã¢â‚¬Â reconcile worker will retry", zap.Error(ensureErr))
			} else {
				log.Info("elasticsearch auctions index ready", zap.String("alias", searchES.AuctionsAlias))
			}
		}
	}

	reconcileInterval := worker.DefaultSearchReconcileInterval
	if raw := os.Getenv("SEARCH_RECONCILE_INTERVAL_SECONDS"); raw != "" {
		if secs, convErr := strconv.Atoi(raw); convErr == nil && secs > 0 {
			reconcileInterval = time.Duration(secs) * time.Second
		}
	}

	// Search Users reconcile worker ÃƒÂ¢Ã¢â€šÂ¬Ã¢â‚¬Â watermark-free full sweep keeping
	// the ES Users index convergent with PostgreSQL (Owner freshness
	// target 30ÃƒÂ¢Ã¢â€šÂ¬Ã¢â‚¬Å“60s). Default ON. Disable: DISABLE_SEARCH_RECONCILE_WORKER=true
	var searchUsersReconcileWorker *worker.SearchUsersReconcileWorker
	if searchESIndex != nil && workerEnabled("SEARCH_RECONCILE_WORKER", true, log.Logger) {
		searchUsersReconcileWorker = worker.NewSearchUsersReconcileWorker(
			db,
			searchESIndex,
			log.Logger,
			reconcileInterval,
		)
		addWorkerLifecycle(&workerLifecycle, searchUsersReconcileWorker, 22, func() {
			searchUsersReconcileWorker.Start()
			log.Info("SearchUsersReconcileWorker started")
		})
	}

	// Search For Sale reconcile worker ÃƒÂ¢Ã¢â€šÂ¬Ã¢â‚¬Â same mechanism, For Sale doc
	// source. Default ON.
	// Disable: DISABLE_SEARCH_FORSALE_RECONCILE_WORKER=true
	var searchForSaleReconcileWorker *worker.SearchForSaleReconcileWorker
	if searchESIndex != nil && workerEnabled("SEARCH_FORSALE_RECONCILE_WORKER", true, log.Logger) {
		searchForSaleReconcileWorker = worker.NewSearchForSaleReconcileWorker(
			db,
			searchESIndex,
			log.Logger,
			reconcileInterval,
		)
		addWorkerLifecycle(&workerLifecycle, searchForSaleReconcileWorker, 23, func() {
			searchForSaleReconcileWorker.Start()
			log.Info("SearchForSaleReconcileWorker started")
		})
	}

	// Search Auctions reconcile worker ÃƒÂ¢Ã¢â€šÂ¬Ã¢â‚¬Â same mechanism, Auction doc
	// source. Default ON. Keeps the hishumi-auctions index convergent
	// with PostgreSQL; SearchAuctions queries Elasticsearch (cutover
	// complete), PostgreSQL only re-validates eligibility.
	// Disable: DISABLE_SEARCH_AUCTIONS_RECONCILE_WORKER=true
	var searchAuctionsReconcileWorker *worker.SearchAuctionsReconcileWorker
	if searchESIndex != nil && workerEnabled("SEARCH_AUCTIONS_RECONCILE_WORKER", true, log.Logger) {
		searchAuctionsReconcileWorker = worker.NewSearchAuctionsReconcileWorker(
			db,
			searchESIndex,
			log.Logger,
			reconcileInterval,
		)
		addWorkerLifecycle(&workerLifecycle, searchAuctionsReconcileWorker, 24, func() {
			searchAuctionsReconcileWorker.Start()
			log.Info("SearchAuctionsReconcileWorker started")
		})
	}

	// Initialize search repository and service
	var searchAuctionEngine searchIface.AuctionSearchEngine
	if searchESIndex != nil {
		searchAuctionEngine = searchESIndex
	}
	searchRepository := searchRepo.NewSearchRepository(searchUsersEngine, searchForSaleEngine, searchAuctionEngine)
	searchService := searchApp.NewSearchService(searchRepository)

	// Search content evaluator ÃƒÂ¢Ã¢â€šÂ¬Ã¢â‚¬Â canonical business truth = enforce.
	// Handler always runs synchronous enforcement; runner is
	// observability-only. Mode validity was already enforced once at boot
	// Enforcement is unconditional.
	searchPostShadowRunner := evaluator.NewSearchPostShadowRunner(log.Logger)

	// P3B ÃƒÂ¢Ã¢â€šÂ¬Ã¢â‚¬Â Search promotion injector. Canonical contract handoff (feed parity)
	// plus the canonical TicketIssuer: same single delivery/billing path as the
	// feed. Anonymous search viewers receive no promoted delivery (viewer
	// binding is required by the ticket authority).
	searchPromotionInjector := searchHTTP.NewSearchPromotionInjector(
		canonicalDeliveryHandoffService, canonicalDeliveryService, db.Pgx().Pool(), log.Logger,
	)

	// Initialize search handler ÃƒÂ¢Ã¢â€šÂ¬Ã¢â‚¬Â /search/posts enforcement is
	// unconditional; the shadow runner is observability-only.
	searchHandler := searchHTTP.NewSearchHandler(
		searchService,
		db.Pgx(),
		log.Logger,
		searchPostShadowRunner,
		searchPromotionInjector,
	)

	// Canonical commerce violation/restriction repository for auction
	// settlement-failure rollback (order expiry/cancel auto-reschedules the
	// auction + records buyer_bnr violation).
	orderService.SetCommerceViolationRepo(commercegovRepository)

	// GEO-2.2A: wire the canonical address repository into order completion
	// so stock restoration stamps the latest primary origin onto reactivated
	// for_sale rows (best-effort; order completion never fails on origin).
	orderService.SetAddressRepo(addressRepository)

	// COMMERCE RESTRICTION ENFORCEMENT: Wire the canonical commerce restriction
	// repository into the order creation path so buyer restrictions are enforced
	// at the order-mutation boundary (CreateFromSaleSurface, CreateFromAuction).
	orderService.SetCommerceGovRepository(commercegovRepository)

	// BLOCK ENFORCEMENT: wire the canonical bilateral block authority into
	// order creation (all branches: for-sale, negotiation-deal, buy-now,
	// bid-win with the pre-block-bid exception). Lock + check run inside the
	// order mutation transaction. The winning-bid resolver proves the bid-win
	// exception from authoritative bid rows.
	orderService.SetBlockGuard(blockChecker)
	orderService.SetWinningBidLookup(auctionRepo.NewAuctionBidRepository())

	// PROFILE CONTACT AUTHORITY: Wire user_profiles.username + users.phone_number
	// into order creation so sender/recipient snapshots resolve from profiles,
	// never from addresses (contact purge). Fail-closed while unwired.
	orderService.SetProfileContactResolver(orderApp.NewProfileContactResolver(userRepository))

	// COMMERCE RESTRICTION ENFORCEMENT: Wire into auction service for seller
	// restriction at auction creation/activation and bidder restriction
	// at bid and bid-win checkout boundaries.
	auctionService.SetCommerceGovRepository(commercegovRepository)

	// BLOCK ENFORCEMENT: wire the canonical bilateral block authority into
	// bid placement. Lock + check run inside the bid mutation transaction,
	// before the bid row, auction update, or outbox insert.
	auctionService.SetBlockGuard(blockChecker)

	// CROSS-LIFECYCLE QUOTE ISOLATION: Wire shipping quote invalidation into
	// auction service so the auto-reschedule on settlement failure atomically
	// invalidates all ACTIVE quotes for the product, preventing stale quotes
	// from being usable in the next settlement lifecycle.
	auctionService.SetShippingQuoteInvalidator(shippingQuoteService)

	// ===== ADMIN / OPERABILITY HARDENING PACK V1 =====
	// Initialize admin, appeals, warnings, and support handlers

	// 1. Admin Handler - Dashboard, user management, metrics, audit logs
	adminRepository := adminInfraRepo.NewAdminRepository()
	// MODERATION DOMAIN HARD LOCK: Pass outbox repository for ban event emission
	adminSvc := adminApp.NewAdminService(db.Pgx(), adminRepository, adminAuditLogger, outboxRepository)

	// 1.5 Capability Service & Handler - Capability management system
	capabilitySvc := capabilityApp.NewCapabilityService(capabilityRepository, adminAuditLogger)
	capabilityHandler := capabilityHTTP.NewCapabilityHandler(capabilitySvc)

	// Wire capability lister for support ticket admin fanout notifications
	notifEventHandler.SetCapabilityLister(capabilitySvc)
	// Admin fanout is REQUIRED: support/resolution/refund/finance events
	// resolve recipients through this lister. Fail startup rather than
	// registering handlers that silently drop admin notifications.
	if err := notifEventHandler.ValidateCapabilityFanout(); err != nil {
		log.Fatal("notification handler setup failed: required dependency missing",
			zap.Error(err),
			zap.String("gate", "ADMIN-FANOUT-CAPABILITY"),
		)
	}
	// Recipient-policy enforcement is REQUIRED: block, account-status, and
	// mute filters must all be wired or suppressed recipients would receive
	// notifications. Fail startup rather than letting the worker process
	// events without enforcement. Runs before any worker startup below.
	if err := notifEventHandler.ValidatePolicyFilters(); err != nil {
		log.Fatal("notification handler setup failed: required dependency missing",
			zap.Error(err),
			zap.String("gate", "NOTIFICATION-POLICY-INTEGRITY"),
		)
	}

	// Initialize admin handler with capability service for user details
	// Create SLA service for metrics aggregation
	slaSvc := adminApp.NewSLAService(db.Pgx(), supportInfraRepo.NewSupportRepository())
	adminHandler := adminHTTP.NewAdminHandler(adminSvc, adminAuditLogger, capabilitySvc, slaSvc)
	adminHandler.SetDeliveryQuerier(deliveryLogger)    // O4: notification delivery failure monitoring
	adminHandler.SetPushFailureManager(pushRetryQueue) // Step 7D-2: terminal per-token push failures
	adminHandler.SetOutboxDeadLetterManager(
		outboxApp.NewAdminReplayService(db.Pgx(), outboxRepository, adminAuditLogger),
	) // Step 7F: manual dead-letter replay

	// 2. Appeal Handler - Appeals system for moderation decisions
	appealRepository := appealInfraRepo.NewAppealRepository()
	appealSvc := appealApp.NewAppealService(appealRepository, decisionRepository, caseRepository, decisionService, postRepo, commentRepo)
	// Wire forSale/auction repos for expanded appeal eligibility (forSale/auction/user).
	// These are record-only appeals: no auto-restoration; approval is administrative.
	appealSvc.SetForSaleRepo(forSaleRepo.NewForSaleRepository())
	appealSvc.SetAuctionRepo(auctionRepo.NewAuctionRepository())
	appealHandler := appealHTTP.NewAppealHandler(appealSvc, db.Pgx(), log.Logger, adminAuditLogger, outboxRepository) // 3. Warning Handler - Warnings read/revoke (standalone creation removed)
	warningRepository := warningInfraRepo.NewWarningRepository()
	warningSvc := warningApp.NewWarningService(warningRepository)
	warningHandler := appealHTTP.NewWarningHandler(warningSvc, db.Pgx(), log.Logger, adminAuditLogger)

	// 4. Support Handler - Support ticket system
	// Create an adapter for the chat service to match support handler's interface
	supportChatAdapter := &supportChatServiceAdapter{chatService: chatService}
	supportSvc := supportApp.NewServiceWithDefaults(db.Pgx(), supportChatAdapter, outboxRepository, orderService, log.Logger)
	supportHandler := supportHTTP.NewHandler(supportSvc, chatService, db.Pgx(), log.Logger, adminAuditLogger)
	// Response templates (greetings + quick replies) are backend-owned
	// operational content; the handler exposes admin CRUD over them.
	supportHandler.SetTemplateService(supportApp.NewTemplateServiceWithDefaults(db.Pgx()))

	// SUPPORT USER REPLY HANDLER: When a user sends a chat message in a support
	// room, transitions the linked ticket from waiting_user ÃƒÂ¢Ã¢â‚¬Â Ã¢â‚¬â„¢ in_progress.
	outboxWorker.SetupSupportUserReplyHandler(supportSvc)
	log.Info("Support user reply handler registered (ticket status transition)")

	// =============================================================================
	// ALERT SYSTEM V1 - Anomaly Detection and Alerting
	// =============================================================================
	// Detects system anomalies and creates actionable alerts for admin review.
	//
	// DETECTION RULES:
	// - payment_failure_spike: Sudden increase in payment failures
	// - payment_stuck: Payments stuck in pending state
	// - withdrawal_anomaly: Suspicious withdrawal patterns
	//
	// ENDPOINTS:
	// - GET /api/v1/admin/alerts - List alerts with filtering
	// - GET /api/v1/admin/alerts/:id - Get alert details
	// - GET /api/v1/admin/alerts/stats - Alert statistics
	// - POST /api/v1/admin/alerts/:id/acknowledge - Acknowledge alert
	// - POST /api/v1/admin/alerts/:id/resolve - Resolve alert
	// - POST /api/v1/admin/alerts/:id/false-positive - Mark as false positive
	// - POST /api/v1/admin/alerts/cleanup - Cleanup old resolved alerts

	// Initialize alert repository and service
	alertRepository := alertRepo.NewAlertRepository()
	alertService := alertApp.NewAlertService(db.Pgx(), alertRepository, log.Logger)

	// PASS_18T: wire the alert sink into the payment webhook service so a
	// gateway success notification arriving after PaymentExpiryWorker has
	// already expired the payment/order raises a visible operator alert
	// instead of only being logged.
	paymentWebhookService.SetAlertService(alertService)

	// O1A: Wire money.refund_failed ÃƒÂ¢Ã¢â‚¬Â Ã¢â‚¬â„¢ operator alert (CRITICAL severity).
	// Previously audit-only; now creates a row in system_alerts visible to admin.
	// Safe: outboxWorker.Start() is deferred via workerLifecycle, so this
	// registration completes before the worker begins polling.
	outboxWorker.SetupRefundFailedAlertHandler(alertService)

	// T5B: Resolution lifecycle ÃƒÂ¢Ã¢â‚¬Â Ã¢â‚¬â„¢ operator alerts (system_alerts).
	// Composes AFTER the T5A notification handlers for shared events:
	// notification first, alert second. Alert failure retries the outbox event;
	// the notification insert is idempotent on replay.
	outboxWorker.SetupResolutionAlertHandler(alertService)

	if presenceService != nil {
		outboxWorker.SetupPresenceLastSeenHandler(presenceService)
	}

	// AUCTION SETTLEMENT-FAILED NOTIFICATION: auction.settlement_failed ÃƒÂ¢Ã¢â‚¬Â Ã¢â‚¬â„¢
	// NotificationEventHandler (winner/seller settlement-failure notifications).
	outboxWorker.SetupAuctionSettlementFailedHandler(notifEventHandler)

	// Initialize admin alert handler
	adminAlertHandler := alertHTTP.NewAdminAlertHandler(alertService, db.Pgx(), log.Logger, adminAuditLogger)

	// O2C: AlertDetectionWorker ÃƒÂ¢Ã¢â€šÂ¬Ã¢â‚¬Â polls detection rules every 5 minutes, creates
	// operator-visible alerts in system_alerts. All 10 rules are pure reads with
	// no domain mutations. Dedup via AlertService prevents alert spam.
	// Default ON: observational-only, no risk. Disable: DISABLE_ALERT_DETECTION_WORKER=true
	alertDetectionCfg := worker.DefaultAlertDetectionConfig()
	alertDetectionWorker := worker.NewAlertDetectionWorker(
		db,
		alertService,
		log.Logger,
		alertDetectionCfg,
	)
	// O2B-P1: AlertDetectionWorker liveness metrics.
	alertDetectionWorker.SetMetricsRecorder(metricsCollector)
	if workerEnabled("ALERT_DETECTION_WORKER", true, log.Logger) {
		addWorkerLifecycle(&workerLifecycle, alertDetectionWorker, 13, func() {
			alertDetectionWorker.Start()
			log.Info("AlertDetectionWorker started (O2C: operator visibility)",
				zap.Duration("poll_interval", alertDetectionCfg.PollInterval),
				zap.Duration("cleanup_interval", alertDetectionCfg.CleanupInterval),
				zap.Int("retention_days", alertDetectionCfg.RetentionDays),
				zap.Int("rule_count", 10),
			)
		})
	} else {
		log.Warn("alert detection worker disabled ÃƒÂ¢Ã¢â€šÂ¬Ã¢â‚¬Â system_alerts will not be generated",
			zap.String("enable", "DISABLE_ALERT_DETECTION_WORKER=false"),
		)
		_ = alertDetectionWorker
	}

	// ESCROW INTEGRITY WORKER ÃƒÂ¢Ã¢â€šÂ¬Ã¢â‚¬Â shadow-rollout periodic gateway-funded escrow reconciliation.
	//
	// PASS_18R: this is a money/escrow drift DETECTOR and must not be silently
	// dormant. Default ENABLED + SHADOW:
	//   DISABLE_ESCROW_INTEGRITY_WORKER=false   (default ÃƒÂ¢Ã¢â€šÂ¬Ã¢â‚¬Â started)
	//   ESCROW_INTEGRITY_SHADOW_MODE=true        (default ÃƒÂ¢Ã¢â€šÂ¬Ã¢â‚¬Â checker logs only, no alerts)
	//   ESCROW_INTEGRITY_INTERVAL_MINUTES=15     (default)
	//
	// Deactivation path: set DISABLE_ESCROW_INTEGRITY_WORKER=true in env.
	// To promote from shadow to live alerts: set ESCROW_INTEGRITY_SHADOW_MODE=false.
	// Current activation state is also surfaced at runtime via
	// worker.CriticalWorkerStatuses(), consumed by /health/ready.
	escrowIntegrityCfg := worker.ParseEscrowIntegrityConfig()
	escrowIntegrityChecker := escrowApp.NewEscrowIntegrityChecker(
		alertService,
		db.Pgx(),
		log.Logger,
		escrowIntegrityCfg.ShadowMode,
	)
	escrowIntegrityWorker := worker.NewEscrowIntegrityWorker(
		escrowIntegrityChecker,
		log.Logger,
		escrowIntegrityCfg.Interval,
		escrowIntegrityCfg.ShadowMode,
	)
	if workerEnabled("ESCROW_INTEGRITY_WORKER", true, log.Logger) {
		addWorkerLifecycle(&workerLifecycle, escrowIntegrityWorker, 27, func() {
			escrowIntegrityWorker.Start()
			if escrowIntegrityCfg.ShadowMode {
				log.Warn("EscrowIntegrityWorker started in shadow mode ÃƒÂ¢Ã¢â€šÂ¬Ã¢â‚¬Â gateway-funded escrow discrepancies logged only, no alerts will be raised",
					zap.Duration("interval", escrowIntegrityCfg.Interval),
					zap.String("promote", "ESCROW_INTEGRITY_SHADOW_MODE=false"),
				)
			} else {
				log.Info("EscrowIntegrityWorker started",
					zap.Bool("shadow_mode", false),
					zap.Duration("interval", escrowIntegrityCfg.Interval),
				)
			}
		})
	} else {
		log.Error("EscrowIntegrityWorker disabled ÃƒÂ¢Ã¢â€šÂ¬Ã¢â‚¬Â gateway-funded escrow discrepancies will NOT be detected",
			zap.String("enable", "DISABLE_ESCROW_INTEGRITY_WORKER=false"),
		)
		_ = escrowIntegrityWorker
	}

	// TOTAL MONEY INVARIANT WORKER ÃƒÂ¢Ã¢â€šÂ¬Ã¢â‚¬Â shadow-rollout periodic ledger sum check.
	//
	// PASS_18R: this is a money/ledger drift DETECTOR and must not be silently
	// dormant. Default ENABLED + SHADOW:
	//   DISABLE_TOTAL_MONEY_INVARIANT_WORKER=false   (default ÃƒÂ¢Ã¢â€šÂ¬Ã¢â‚¬Â started)
	//   TOTAL_MONEY_INVARIANT_SHADOW_MODE=true        (default ÃƒÂ¢Ã¢â€šÂ¬Ã¢â‚¬Â checker logs only, no alerts)
	//   TOTAL_MONEY_INVARIANT_INTERVAL_MINUTES=15     (default)
	//
	// Deactivation path: set DISABLE_TOTAL_MONEY_INVARIANT_WORKER=true in env.
	// To promote from shadow to live alerts: set TOTAL_MONEY_INVARIANT_SHADOW_MODE=false.
	// Current activation state is also surfaced at runtime via
	// worker.CriticalWorkerStatuses(), consumed by /health/ready.
	totalMoneyInvariantCfg := worker.ParseTotalMoneyInvariantConfig()
	totalMoneyInvariantChecker := financeApp.NewTotalMoneyInvariantChecker(
		alertService,
		db.Pgx(),
		log.Logger,
		totalMoneyInvariantCfg.ShadowMode,
	)
	totalMoneyInvariantWorker := worker.NewTotalMoneyInvariantWorker(
		totalMoneyInvariantChecker,
		log.Logger,
		totalMoneyInvariantCfg.Interval,
		totalMoneyInvariantCfg.ShadowMode,
	)
	if workerEnabled("TOTAL_MONEY_INVARIANT_WORKER", true, log.Logger) {
		addWorkerLifecycle(&workerLifecycle, totalMoneyInvariantWorker, 28, func() {
			totalMoneyInvariantWorker.Start()
			if totalMoneyInvariantCfg.ShadowMode {
				log.Warn("TotalMoneyInvariantWorker started in shadow mode ÃƒÂ¢Ã¢â€šÂ¬Ã¢â‚¬Â ledger violations logged only, no alerts will be raised",
					zap.Duration("interval", totalMoneyInvariantCfg.Interval),
					zap.String("promote", "TOTAL_MONEY_INVARIANT_SHADOW_MODE=false"),
				)
			} else {
				log.Info("TotalMoneyInvariantWorker started",
					zap.Bool("shadow_mode", false),
					zap.Duration("interval", totalMoneyInvariantCfg.Interval),
				)
			}
		})
	} else {
		log.Error("TotalMoneyInvariantWorker disabled ÃƒÂ¢Ã¢â€šÂ¬Ã¢â‚¬Â ledger sum invariants will NOT be checked",
			zap.String("enable", "DISABLE_TOTAL_MONEY_INVARIANT_WORKER=false"),
		)
		_ = totalMoneyInvariantWorker
	}

	// =============================================================================
	// RECONCILIATION SYSTEM V2 ÃƒÂ¢Ã¢â€šÂ¬Ã¢â‚¬Â VERIFICATION + ESCALATION ONLY
	// =============================================================================
	// Constitutional role (RUNTIME-INVARIANTS Ãƒâ€šÃ‚Â§7.1, ADR-002):
	// - Detects ledger inconsistencies (double-entry violations, balance drift)
	// - Persistent audit trail in reconciliation_results
	// - Alert integration for on-call response
	// - Corrective journal entries are NOT this worker's job. Any correction
	//   is the responsibility of an attributable operator invoking canonical
	//   FinanceService methods (e.g. RecordRefundReversal). There is no
	//   "auto-repair" surface anywhere in the codebase.

	// Initialize reconciliation repository for persistent audit trail
	reconcileRepo := financeRepo.NewReconciliationRepository(*db.Pgx())

	// Admin read-only visibility into persisted reconciliation results (list,
	// detail, latest). Strictly GET ÃƒÂ¢Ã¢â€šÂ¬Ã¢â‚¬Â no mutation, no repair, no financial
	// authority; see AdminReconciliationHandler doc comment.
	adminReconciliationHandler := financePayoutHTTP.NewAdminReconciliationHandler(
		db,
		reconcileRepo,
		log.Logger,
	)

	reconciliationWorker := worker.NewReconciliationWorkerV2(
		db,
		log.Logger,
		reconcileRepo,
		alertService,
		worker.ReconciliationConfigV2{
			Interval:            5 * time.Minute,
			Strict:              false,
			EnableAlerting:      true,
			EscalationThreshold: 100, // drift > 1 currency unit escalates non-critical mismatches to HIGH
		},
	)
	// Default ON. Disable: DISABLE_RECONCILIATION_WORKER=true
	if workerEnabled("RECONCILIATION_WORKER", true, log.Logger) {
		addWorkerLifecycle(&workerLifecycle, reconciliationWorker, 4, func() {
			reconciliationWorker.Start() // Financial integrity monitoring (read-only)
		})
	} else {
		log.Warn("ReconciliationWorkerV2 disabled by operator - financial reconciliation results will not be persisted",
			zap.String("disable_env", "DISABLE_RECONCILIATION_WORKER=true"),
		)
	}

	// MODERATION DOMAIN ÃƒÂ¢Ã¢â€šÂ¬Ã¢â‚¬Â USER BAN EVENT HANDLER
	//
	// CHAT-3: WS eviction on ban (event-driven, not polling-based, ADR-005).
	// A ban carries no transaction authority: eviction is the only user.banned
	// business effect. Order, escrow, refund, and resolution lifecycles never
	// change because an account was banned (owner decision, Task 06).
	outboxWorker.SetupWSEvictionHandler(realtimeHub)

	// Expired-seller visibility ÃƒÂ¢Ã¢â€šÂ¬Ã¢â‚¬Â cancel scheduled auctions when seller
	// subscription expires. Active auctions are NOT auto-cancelled in this
	// iteration (PlaceBid + Guard 6 already block new bids and order
	// settlement, so live auctions of expired sellers are functionally inert).
	outboxWorker.SetupSellerSubscriptionExpiredHandler(db.Pgx())

	// Legacy promotion event handlers purged — promotion_instances/ownership removed; operability is read-time via queue resolver.

	// CANONICAL RESOLUTION TIMEOUT: seller gets exactly 24h, then admin review.
	resolutionTimeoutWorker := worker.NewResolutionTimeoutWorker(resolutionService, log.Logger)
	if workerEnabled("RESOLUTION_TIMEOUT_WORKER", true, log.Logger) {
		addWorkerLifecycle(&workerLifecycle, resolutionTimeoutWorker, 14, func() {
			resolutionTimeoutWorker.Start()
			log.Info("ResolutionTimeoutWorker ENABLED (24h seller response)")
		})
	}

	// =============================================================================
	// WALLET-FINANCE RECONCILIATION ÃƒÂ¢Ã¢â€šÂ¬Ã¢â‚¬Â FINAL SAFETY LAYER
	// =============================================================================
	deps := &Dependencies{
		// Handlers
		AuthHandler:            authHandler, // Phase 1: Canonical auth entry point
		ProductShippingHandler: productShippingHandler,
		ShippingHandler:        shippingHandler,       // Buyer-facing: check delivery availability
		SellerShippingHandler:  sellerShippingHandler, // Seller-facing: shipping option management
		PaymentHandler: &CorePaymentHandler{
			db:                     db,
			paymentRepo:            paymentRepo,
			paymentAttemptRepo:     repository.NewPaymentAttemptRepository(log.Logger),
			billingRepo:            billingrepo.NewBillingRepository(),
			orderRepo:              orderRepository, // PAYMENT BOUNDARY HARDENING: Order as source of truth
			paymentMethodRepo:      paymentMethodRepository,
			pricingTokenService:    pricingTokenService,
			snapService:            snapService,
			paymentDiscoverySyncer: paymentDiscoveryWorker,
			log:                    log,
		},
		UserHandler:              &CoreUserHandler{db: db, roleChecker: roleChecker, log: log},
		UserProfileHandler:       userHandler,
		PaymentWebhookHandler:    paymentWebhookHandler,
		PayoutWebhookHandler:     payoutWebhookHandler,
		WithdrawalHandlerUnified: withdrawalHandlerUnified,
		BankAccountHandler:       bankAccountHandler,
		AddressHandler:           addressHandler,
		GeographyHandler:         geographyHandler,
		OrderHandler:             orderHandler,
		ResolutionHandler:        resolutionHandler,
		AdminResolutionHandler:   adminResolutionHandler,
		AuctionHandler:           auctionHandler,
		AdminAuctionHandler:      adminAuctionHandler,
		SavedItemHandler:         savedItemHandler,
		BiddingHandler:           biddingHandler,
		// CollectionHandler:     collectionHandler, // DISABLED: Collection domain being isolated for removal
		// OfferHandler:          offerHandler,      // DISABLED: Offer domain being isolated for removal
		ForSaleHandler:                forSaleHandler,
		VarietyHandler:                productHTTP.NewVarietyHandler(productRepoImpl.NewProductRepository(), db.Pgx()),
		PricingTokenHandler:           pricingTokenHandler,
		ChatHandler:                   chatHandler,
		DiscountHandler:               discountHandler,
		SellerHandler:                 sellerHandler,
		SystemHealthHandler:           systemHealthHandler,
		RealtimeHandler:               realtimeHandler,
		FeedHandler:                   feedHandler,
		PostHandler:                   contentHandler,
		OGHandler:                     ogHandler,
		CommentHandler:                commentHandler,
		LikeHandler:                   likeHandler,
		NotificationHandler:           notificationHandler,
		FCMTokenHandler:               fcmTokenHandler,
		PresenceHandler:               presenceHandler,                 // PRESENCE SLICE-4: initial state batch read
		ReportHandler:                 reportHandler,                   // SLICE 2: canonical Report intake
		GovernanceAdminHandler:        governanceAdminHandler,          // SLICE 6: admin governance workflow
		FollowHandler:                 followHandler,                   // SOCIAL domain: follow/block/mute
		ShippingQuoteHandler:          shippingQuoteHandler,            // Shipping quote feature (chat-based manual quotes)
		RatingHandler:                 ratingHandler,                   // RATING DOMAIN: buyerÃƒÂ¢Ã¢â‚¬Â Ã¢â‚¬â„¢seller order ratings
		PromotionContractService:      canonicalContractService,        // PHASE 4A: canonical contract runtime composition
		PromotionContractHandler:      canonicalContractHandler,        // PHASE 4A: canonical contract HTTP surface
		PromotionMonitoringHandler:    promotionMonitoringHandler,      // READ-ONLY Admin promotion monitoring
		PromotionMeasurementHandler:   promotionMeasurementHandler,     // CANONICAL delivery measurement ack surface (impressions/clicks)
		PromotionQualificationHandler: promotionQualificationHandler,   // CANONICAL QVI financial command surface (qualifications)
		PromotionDeliveryHandoff:      canonicalDeliveryHandoffService, // CANONICAL contract-based selection (feed/search injectors)
		SearchHandler:                 searchHandler,                   // FEDERATED SEARCH: content, users, forSales
		AdminOrderHandler:             adminOrderHandler,               // ADMIN ORDER: read-only order management

		// VERIFICATION (Phase 2 operationalization)
		VerificationHandler:      verificationHandler,
		AdminVerificationHandler: adminVerificationHandler,

		// MEDIA UPLOAD ÃƒÂ¢Ã¢â€šÂ¬Ã¢â‚¬Â general presigned S3 PUT URL
		MediaUploadHandler: mediaUploadHandler,

		// Admin / Operability handlers - ADMIN HARDENING PACK V1
		AdminHandler:                     adminHandler,                     // Admin dashboard, user management, metrics
		CapabilityHandler:                capabilityHandler,                // Capability management endpoints
		AppealHandler:                    appealHandler,                    // Appeals system for moderation
		WarningHandler:                   warningHandler,                   // Warnings system for policy violations
		SupportHandler:                   supportHandler,                   // Support ticket system
		AdminPayoutHandler:               adminPayoutHandler,               // Admin payout operations (approve, reject, list)
		AdminFinanceHandler:              adminFinanceHandler,              // Finance ledger export + verifier endpoint
		PlatformConfigHandler:            platformConfigHandler,            // MANAGEMENT PRE-FIX M1: Platform config with capability enforcement
		AdminSubscriptionConfigHandler:   adminSubscriptionConfigHandler,   // Admin seller subscription config CRUD
		AdminSubscriptionRecoveryHandler: adminSubscriptionRecoveryHandler, // Admin subscription payment recovery
		AdminAlertHandler:                adminAlertHandler,                // ALERT SYSTEM V1: Admin alert operations
		AdminReconciliationHandler:       adminReconciliationHandler,       // Admin reconciliation result visibility (read-only)
		AdminPaymentMethodHandler:        adminPaymentMethodHandler,        // PASS_18W: Admin payment method fee config

		// Services
		RoleChecker: roleChecker,

		// SLICE 1: Capability Storage Foundation
		CapabilityChecker: capabilityChecker,
		ActorResolver:     actorResolver,

		// Canonical order service exposed for corpus_driver scenarios.
		OrderService: orderService,

		// Workers
		PaymentExpiryWorker:                  paymentExpiryWorker,
		ReconciliationWorker:                 reconciliationWorker,
		OrderAutoCompleteWorker:              orderAutoCompleteWorker,
		OutboxWorker:                         outboxWorker,
		ProjectionWorkerFull:                 projectionWorker,
		ProjectionAdminHandler:               projectionAdminHandler,
		ProjectionWorker:                     projectionWorker,
		AuctionStartWorker:                   auctionStartWorker,
		SearchUsersReconcileWorker:           searchUsersWorkerAsWorker(searchUsersReconcileWorker),
		SearchForSaleReconcileWorker:         searchForSaleWorkerAsWorker(searchForSaleReconcileWorker),
		SearchAuctionsReconcileWorker:        searchAuctionsWorkerAsWorker(searchAuctionsReconcileWorker),
		AuctionEndWorker:                     auctionEndWorker,
		SystemMonitoringWorker:               systemMonitoringWorker,
		PayoutWorker:                         payoutWorkerWrapper,
		PayoutReconciliationWorker:           payoutReconWorkerWrapper,
		NegotiationExpireWorker:              negotiationExpireWorker,
		OrderOverdueReminderWorker:           orderOverdueReminderWorker,
		ResolutionTimeoutWorker:              resolutionTimeoutWorker,              // Canonical 24h seller response
		AlertDetectionWorker:                 alertDetectionWorker,                 // ALERT SYSTEM V1
		SellerSubscriptionExpiryWorker:       sellerSubscriptionExpiryWorker,       // SUBSCRIPTION LIFECYCLE - hourly activeÃƒÂ¢Ã¢â‚¬Â Ã¢â‚¬â„¢expired sweep
		OutboxArchivalWorker:                 outboxArchivalWorker,                 // Z4-1: OUTBOX RETENTION
		OrderOverdueCancelWorker:             orderOverdueCancelWorker,             // Z4-2: ORDER FULFILLMENT
		SubscriptionReconciliationWorker:     subscriptionReconciliationWorker,     // Z4-3: SUBSCRIPTION HARDENING
		PaymentDiscoveryWorker:               paymentDiscoveryWorker,               // REC-5: PAYMENT DISCOVERY
		WithdrawalMonitoringWorker:           withdrawalMonitoringWorker,           // Z4-4: PAYOUT MONITORING
		PushRetryWorker:                      pushRetryWorker,                      // Z6-1: PUSH RELIABILITY
		NotificationCleanupWorker:            notificationCleanupWorker,            // Z6-2: PUSH HYGIENE
		ChatMediaCleanupWorker:               chatMediaCleanupWorker,               // Z6-4: CHAT MEDIA HYGIENE
		PostTrashPurgeWorker:                 postTrashPurgeWorker,                 // POST TRASH RETENTION: 30-day permanent delete
		MediaReadinessWorker:                 mediaReadinessWorker,                 // VIDEO READINESS: processing ÃƒÂ¢Ã¢â‚¬Â Ã¢â‚¬â„¢ ready/failed sweeper
		EscrowIntegrityWorker:                escrowIntegrityWorker,                // ESCROW RECONCILIATION (shadow default)
		TotalMoneyInvariantWorker:            totalMoneyInvariantWorker,            // TOTAL MONEY INVARIANT (shadow default)
		SellerReputationRecomputeWorker:      sellerReputationRecomputeWorker,      // REPUTATION AUTHORITY - nightly 90-day rolling recompute
		SellerStoreImageReconciliationWorker: sellerStoreImageReconciliationWorker, // SELLER STORE HYGIENE - orphan store-photo S3 cleanup
		Rec6RefundDispatchWorker:             rec6RefundDispatchWorker,             // REC-6: refund intent gateway dispatch (started default-ON)
		AuctionSettlementWorker:              auctionSettlementWorker,              // AUCTION SETTLEMENT - waiting_settlement enforcement
		OrderPaymentTimeoutWorker:            orderPaymentTimeoutWorker,            // ORDER PAYMENT TIMEOUT - unpaid order expiry
		SLAEscalationWorker:                  slaEscalationWorker,                  // SLA ESCALATION - support ticket enforcement
		IdempotencyCleanupWorker:             idempotencyCleanupWorker,             // IDEMPOTENCY HYGIENE - expired key cleanup
		MediaOrphanReconciliationWorker:      mediaOrphanReconciliationWorker,      // MEDIA HYGIENE - unreferenced S3 reclaim
		RatingInvalidationWorker:             ratingInvalidationWorker,             // RATING INVALIDATION - refund-driven invalidation
		PromotionFinalizationWorker:          promotionFinalizationWorker,          // PROMOTION FINALIZATION - planned lifecycle transitions
		PresenceSweeper:                      presenceSweeper,                      // PRESENCE SLICE-2: expiry sweeper
		PresenceSubscriber:                   presenceSubscriber,                   // PRESENCE SLICE-2: cross-instance fan-out

		workerLifecycle: workerLifecycle,
	}

	// TASK11: required-worker operational liveness (Owner D2, display-only).
	// The snapshot provider is shared by GET /health/system (operational
	// degraded display) and the required-worker liveness alert rule, so both
	// surfaces observe identical state. Intended flags are the exact gate
	// results recorded above — intent can never drift from startup wiring.
	// Payout workers are OPT-IN and intentionally excluded: disabled by
	// default is normal, and their completion-path intent is already
	// surfaced via payout_safety in readiness.
	requiredWorkerSpecs := []worker.RequiredWorkerSpec{
		{
			Name:            "PaymentExpiryWorker",
			Purpose:         "expire unpaid orders past their payment window (orders with payment rows)",
			IntendedEnabled: paymentExpiryWorkerIntended,
			Check:           func() bool { return paymentExpiryWorker.IsRunning() },
		},
		{
			Name:            "OrderPaymentTimeoutWorker",
			Purpose:         "expire orphan pending_payment orders without payment rows",
			IntendedEnabled: orderPaymentTimeoutWorkerIntended,
			Check:           func() bool { return orderPaymentTimeoutWorker.IsRunning() },
		},
		{
			Name:            "PaymentDiscoveryWorker",
			Purpose:         "recover missing gateway webhooks via gateway inquiry",
			IntendedEnabled: paymentDiscoveryWorkerIntended,
			Check:           func() bool { return paymentDiscoveryWorker.IsRunning() },
		},
		{
			Name:            "Rec6RefundDispatchWorker",
			Purpose:         "dispatch created REC-6 refund intents to the gateway",
			IntendedEnabled: rec6RefundDispatchWorkerIntended,
			Check:           func() bool { return rec6RefundDispatchWorker.IsRunning() },
		},
		{
			Name:            "OrderOverdueCancelWorker",
			Purpose:         "auto-cancel paid orders past shipment deadline (buyer escrow release path)",
			IntendedEnabled: orderOverdueCancelWorkerIntended,
			Check:           func() bool { return orderOverdueCancelWorker.IsRunning() },
		},
		{
			Name:            "AuctionSettlementWorker",
			Purpose:         "enforce waiting_settlement auction deadline (violation + reschedule)",
			IntendedEnabled: auctionSettlementWorkerIntended,
			Check:           func() bool { return auctionSettlementWorker.IsRunning() },
		},
	}
	workerLivenessProvider := worker.WorkerLivenessProvider(func() []monitoring.RequiredWorkerStatus {
		return worker.SnapshotRequiredWorkers(requiredWorkerSpecs)
	})
	systemHealthHandler.SetWorkerLivenessProvider(workerLivenessProvider)
	alertDetectionWorker.AddRule(worker.NewRequiredWorkerLivenessRule(
		workerLivenessProvider,
		alertService,
		log.Logger,
	))

	return deps
}

// StartWorkers starts every registered worker once, preserving registration
// order. The lifecycle records are retained so StopWorkers can stop exactly
// the workers that were started. corpus_driver intentionally never calls
// StartWorkers, keeping workers dormant.
func StartWorkers(deps *Dependencies) {
	if deps == nil {
		return
	}
	for i := range deps.workerLifecycle {
		entry := &deps.workerLifecycle[i]
		if entry.started {
			continue
		}
		if entry.start != nil {
			entry.start()
		}
		entry.started = true
	}
}

// StopWorkers stops workers started by StartWorkers in the authoritative
// shutdown order recorded on each lifecycle entry. It is a safe no-op for nil
// dependencies, unstarted workers, and repeated calls.
func StopWorkers(deps *Dependencies) {
	if deps == nil {
		return
	}
	entries := make([]*workerLifecycleEntry, 0, len(deps.workerLifecycle))
	for i := range deps.workerLifecycle {
		if deps.workerLifecycle[i].started && !deps.workerLifecycle[i].stopped {
			entries = append(entries, &deps.workerLifecycle[i])
		}
	}
	sort.SliceStable(entries, func(i, j int) bool {
		return entries[i].stopOrder < entries[j].stopOrder
	})
	for _, entry := range entries {
		if entry.worker != nil {
			entry.worker.Stop()
		}
		entry.stopped = true
	}
}

// wrapWorkerOrNil wraps a worker that might be nil in a no-op stub.
func wrapWorkerOrNil(w interface{}) Worker {
	if w == nil {
		return &noopWorker{}
	}
	return w.(Worker)
}

// noopWorker is a stub worker that does nothing.
type noopWorker struct{}

func (n *noopWorker) Start()          {}
func (n *noopWorker) Stop()           {}
func (n *noopWorker) IsRunning() bool { return false }

// =============================================================================
// STUB IMPLEMENTATIONS
// =============================================================================

// CorePaymentHandler handles payment requests
type CorePaymentHandler struct {
	db                  *database.DB
	paymentRepo         *repository.PaymentRepository
	paymentAttemptRepo  *repository.PaymentAttemptRepository
	billingRepo         *billingrepo.BillingRepository
	orderRepo           *orderRepo.OrderRepository // PAYMENT BOUNDARY HARDENING: Order as source of truth
	paymentMethodRepo   *paymentmethodrepo.PaymentMethodRepository
	pricingTokenService interface {
		GetSnapshot(ctx context.Context, tx db.Tx, token uuid.UUID) (*pricingtokenentity.PricingToken, error)
	}
	// snapService is the ONE canonical Midtrans Snap creation authority shared
	// by every incoming payment flow (order, billing, subscription).
	snapService *paymentApp.SnapService
	// paymentDiscoverySyncer reuses the REC-5 discovery pipeline for the
	// on-demand status check (POST /payments/:id/sync). One canonical
	// inquiryÃƒÂ¢Ã¢â‚¬Â Ã¢â‚¬â„¢settleÃƒÂ¢Ã¢â‚¬Â Ã¢â‚¬â„¢finalize authority; the scan loop and this endpoint
	// cannot diverge.
	paymentDiscoverySyncer PaymentDiscoverySyncer
	log                    *logger.Logger
}

// PaymentDiscoverySyncer abstracts the on-demand single-payment discovery
// capability of PaymentDiscoveryWorker. Implemented by *worker.PaymentDiscoveryWorker.
type PaymentDiscoverySyncer interface {
	SyncPaymentByID(ctx context.Context, paymentID uuid.UUID) (midtrans.ProviderState, bool, error)
}

// CreatePaymentRequest holds the request payload for creating a payment
type CreatePaymentRequest struct {
	OrderID uuid.UUID `json:"order_id" binding:"required"`
	// PaymentMethodCode is the canonical method the buyer selected (see
	// payment_methods table / GET /payments/methods). The backend looks up
	// the method's fee formula and computes gross_amount itself ÃƒÂ¢Ã¢â€šÂ¬Ã¢â‚¬Â the
	// client never submits a fee or gross amount (PASS_18V).
	PaymentMethodCode string     `json:"payment_method_code" binding:"required"`
	PriceSnapshotID   *uuid.UUID `json:"price_snapshot_id"`
}

// CreateBillingPaymentRequest holds the request payload for initiating a billing payment.
//
// PASS_18V: payment_method_code is required ÃƒÂ¢Ã¢â€šÂ¬Ã¢â‚¬Â the backend is the sole authority
// for the buyer payment fee. The client never submits a fee or gross amount.
type CreateBillingPaymentRequest struct {
	BillingID         uuid.UUID `json:"billing_id" binding:"required"`
	PaymentMethodCode string    `json:"payment_method_code" binding:"required"`
}

func (h *CorePaymentHandler) loadOrderPricingTokenSnapshot(
	ctx context.Context,
	tx db.Tx,
	order *orderEntity.Order,
) (*pricingtokenentity.PricingToken, error) {
	if order.PricingTokenID == nil || *order.PricingTokenID == uuid.Nil {
		return nil, fmt.Errorf("order is missing pricing token snapshot")
	}
	if h.pricingTokenService == nil {
		return nil, fmt.Errorf("pricing token service not configured")
	}

	pricingToken, err := h.pricingTokenService.GetSnapshot(ctx, tx, *order.PricingTokenID)
	if err != nil {
		return nil, err
	}
	if pricingToken == nil {
		return nil, fmt.Errorf("pricing token snapshot not found")
	}

	expectedBase := pricingToken.DiscountedProductAmount + pricingToken.ShippingTotal.Int64()
	if order.BuyerFundedBaseAmount.Int64() != expectedBase {
		return nil, fmt.Errorf("order pricing snapshot mismatch")
	}

	return pricingToken, nil
}

// errOrderPaymentSnapshotInvalid means an order that already carries a bound
// payment method has a missing or inconsistent fee snapshot. There is no safe
// fallback to the current payment-method configuration: that would silently
// change the amount the buyer already agreed to.
var errOrderPaymentSnapshotInvalid = errors.New("order payment snapshot invalid")

// orderPaymentAmounts is the ONE resolved money triple for an order payment.
// Bound orders take all three values from the order snapshot; unbound orders
// (auction bid-win) compute F from the current canonical method config on the
// immutable buyer-funded base and then persist that snapshot atomically.
type orderPaymentAmounts struct {
	ServiceFee    money.Money
	GrossAmount   money.Money
	BoundSnapshot bool
}

// resolveOrderPaymentAmounts resolves the amount POST /payments must charge.
// The caller must already have validated the requested method identity against
// order.PaymentMethodCode; this function owns the fee-authority decision.
func resolveOrderPaymentAmounts(
	order *orderEntity.Order,
	method paymentmethodentity.Method,
) (orderPaymentAmounts, error) {
	if order == nil {
		return orderPaymentAmounts{}, fmt.Errorf("%w: order is nil", errOrderPaymentSnapshotInvalid)
	}
	base := order.BuyerFundedBaseAmount
	if base.Int64() <= 0 {
		return orderPaymentAmounts{}, fmt.Errorf(
			"%w: buyer-funded base must be positive (got %d)",
			errOrderPaymentSnapshotInvalid, base.Int64(),
		)
	}

	if order.PaymentMethodCode != nil && *order.PaymentMethodCode != "" {
		// A non-null bound method is the snapshot-presence marker. Zero fee is
		// legitimate: a zero-fee method has fee=0 and total=base. Missing/corrupt
		// snapshots are caught by the base + fee == total invariant below.
		if order.ServiceFeeAmount.IsNegative() || order.TotalPayableAmount.IsNegative() {
			return orderPaymentAmounts{}, fmt.Errorf(
				"%w: bound fee/total is negative (fee=%d total=%d)",
				errOrderPaymentSnapshotInvalid,
				order.ServiceFeeAmount.Int64(),
				order.TotalPayableAmount.Int64(),
			)
		}
		expectedTotal := base.Add(order.ServiceFeeAmount)
		if !order.TotalPayableAmount.Equal(expectedTotal) {
			return orderPaymentAmounts{}, fmt.Errorf(
				"%w: total %d must equal base %d + fee %d",
				errOrderPaymentSnapshotInvalid,
				order.TotalPayableAmount.Int64(),
				base.Int64(),
				order.ServiceFeeAmount.Int64(),
			)
		}
		return orderPaymentAmounts{
			ServiceFee:    order.ServiceFeeAmount,
			GrossAmount:   order.TotalPayableAmount,
			BoundSnapshot: true,
		}, nil
	}

	fee, err := paymentmethodentity.CalculateFee(base, method)
	if err != nil {
		return orderPaymentAmounts{}, err
	}
	gross := base.Add(fee)
	if gross.Int64() <= 0 {
		return orderPaymentAmounts{}, fmt.Errorf("gross amount must be positive")
	}
	return orderPaymentAmounts{
		ServiceFee:  fee,
		GrossAmount: gross,
	}, nil
}

// CreatePayment creates a new payment for an order
// PAYMENT BOUNDARY HARDENING V1: Payment amount is DERIVED from Order, not received from client
func (h *CorePaymentHandler) CreatePayment(c *gin.Context) {
	ctx := c.Request.Context()

	userIDVal, exists := c.Get("user_id")
	if !exists {
		response.Unauthorized(c, "User not authenticated")
		return
	}
	userID, ok := userIDVal.(uuid.UUID)
	if !ok {
		response.InternalServerError(c, "Invalid user ID in context")
		return
	}

	var req CreatePaymentRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, fmt.Sprintf("Invalid request: %v", err))
		return
	}

	// =============================================================================
	// PAYMENT BOUNDARY HARDENING V1: PHASE 1 - HARD VALIDATION
	// =============================================================================
	// RULE 1: CLIENT IS NOT SOURCE OF TRUTH - Fetch order to get EscrowAmount
	// RULE 2: ORDER = SINGLE SOURCE OF PAYMENT AMOUNT
	// RULE 3: NO SILENT CORRECTION - Reject if mismatch
	// =============================================================================

	var order *orderEntity.Order
	err := h.db.WithTx(ctx, func(tx db.Tx) error {
		var err error
		order, err = h.orderRepo.GetByID(ctx, tx, req.OrderID)
		return err
	})
	if err != nil {
		h.log.Error("Order not found for payment validation",
			zap.String("order_id", req.OrderID.String()),
			zap.Error(err),
		)
		response.NotFound(c, "Order not found")
		return
	}

	// Validate that the order belongs to the authenticated user (buyer check)
	if order.BuyerID != userID {
		h.log.Warn("Payment creation attempted by non-buyer",
			zap.String("order_id", req.OrderID.String()),
			zap.String("user_id", userID.String()),
			zap.String("buyer_id", order.BuyerID.String()),
		)
		response.Forbidden(c, "You can only create payment for your own orders")
		return
	}

	// =============================================================================
	// PAYMENT BOUNDARY HARDENING V2: ORDER PAYABILITY GUARD
	// =============================================================================
	// RULE: Payment row INSERT and Midtrans Snap call are ONLY allowed when the
	// order is still payable. An order is payable when:
	//   1. Status == pending_payment  (the only status that accepts a payment)
	//   2. PaymentExpiresAt > now     (the payment window has not closed)
	//
	// This guard runs AFTER ownership check and BEFORE any payment-side write,
	// so a cancelled/expired/paid/completed/refunded order can never reach
	// Midtrans or produce a dangling payment row.
	// =============================================================================
	if order.Status != orderEntity.StatusPending {
		h.log.Warn("Payment creation rejected: order not in pending_payment status",
			zap.String("order_id", req.OrderID.String()),
			zap.String("order_status", string(order.Status)),
			zap.String("user_id", userID.String()),
		)
		response.Conflict(c, fmt.Sprintf(
			"Order is not payable. Current status: %s", order.Status,
		))
		return
	}
	if time.Now().After(order.PaymentExpiresAt) {
		h.log.Warn("Payment creation rejected: payment window expired",
			zap.String("order_id", req.OrderID.String()),
			zap.Time("payment_expires_at", order.PaymentExpiresAt),
			zap.String("user_id", userID.String()),
		)
		response.Gone(c, "Payment window has expired for this order")
		return
	}

	// =============================================================================
	// PAYMENT REUSE GUARD: Return existing active pending payment (idempotency)
	// =============================================================================
	// If a non-expired pending payment with a Snap URL already exists for this
	// order, return it immediately. This prevents duplicate Midtrans calls when
	// the buyer retries the pay-now CTA (e.g. after closing the Snap sheet).
	// =============================================================================
	// =============================================================================
	// PASS_18V: PAYMENT METHOD RESOLUTION + BUYER FEE CALCULATION
	// =============================================================================
	// The buyer selects a payment method code (see GET /payments/methods);
	// the backend is the sole authority for the fee. The client never
	// submits a fee or gross amount.
	// =============================================================================
	var method *paymentmethodentity.Method
	err = h.db.WithTx(ctx, func(tx db.Tx) error {
		var err error
		method, err = h.paymentMethodRepo.GetByCode(ctx, tx, req.PaymentMethodCode)
		return err
	})
	if err != nil {
		if errors.Is(err, paymentmethodrepo.ErrMethodNotFound) {
			response.BadRequest(c, fmt.Sprintf("Unknown payment method: %s", req.PaymentMethodCode))
			return
		}
		h.log.Error("Failed to load payment method",
			zap.String("method_code", req.PaymentMethodCode),
			zap.Error(err),
		)
		response.InternalServerError(c, "Failed to load payment method")
		return
	}
	if !method.Enabled {
		response.BadRequest(c, fmt.Sprintf("Payment method is disabled: %s", method.Code))
		return
	}

	baseAmount := order.BuyerFundedBaseAmount
	err = h.db.WithTx(ctx, func(tx db.Tx) error {
		// Integrity check only: the loader fails closed when the order's
		// canonical buyer-funded base does not match the token's PD + S
		// decomposition. The snapshot itself carries no payment-time input.
		_, err := h.loadOrderPricingTokenSnapshot(ctx, tx, order)
		return err
	})
	if err != nil {
		h.log.Error("Failed to load order pricing token snapshot",
			zap.String("order_id", req.OrderID.String()),
			zap.Error(err),
		)
		response.InternalServerError(c, "Failed to load pricing token snapshot")
		return
	}

	// =============================================================================
	// PRE-ORDER PAYMENT METHOD BINDING (Phase 2 follow-up)
	// =============================================================================
	// The order carries the EXACT method the buyer selected before "Buat Pesanan"
	// (orders.payment_method_code). A payment requesting a DIFFERENT method is
	// rejected by IDENTITY - not merely by fee - so two methods with the same fee
	// (including two zero-fee methods) can never be substituted. An order with no
	// bound method (auction bid-win) binds the requested method at first payment.
	if order.PaymentMethodCode != nil && *order.PaymentMethodCode != "" {
		if req.PaymentMethodCode != *order.PaymentMethodCode {
			h.log.Warn("Payment rejected: method differs from the order's bound method",
				zap.String("order_id", req.OrderID.String()),
				zap.String("bound_method", *order.PaymentMethodCode),
				zap.String("requested_method", req.PaymentMethodCode),
			)
			response.Conflict(c, "Payment method does not match the method selected at checkout")
			return
		}
	}

	// FEE SNAPSHOT AUTHORITY: a bound order already agreed on F when the order
	// was created. POST /payments must charge that exact F and total; a later
	// admin edit to payment_methods may only affect new, unbound orders. An
	// invalid/missing bound snapshot fails closed instead of repricing silently.
	amounts, err := resolveOrderPaymentAmounts(order, *method)
	if err != nil {
		if errors.Is(err, errOrderPaymentSnapshotInvalid) {
			h.log.Error("Payment rejected: invalid order payment snapshot",
				zap.String("order_id", req.OrderID.String()),
				zap.String("method_code", method.Code),
				zap.Error(err),
			)
			response.Error(c, http.StatusConflict, "INVALID_PAYMENT_SNAPSHOT",
				"Order payment fee snapshot is invalid; recreate the order")
			return
		}
		h.log.Error("Failed to calculate buyer payment fee",
			zap.String("order_id", req.OrderID.String()),
			zap.String("method_code", method.Code),
			zap.Error(err),
		)
		response.InternalServerError(c, "Failed to calculate payment fee")
		return
	}

	buyerPaymentFee := amounts.ServiceFee
	grossMoney := amounts.GrossAmount
	if grossMoney.Int64() <= 0 {
		response.BadRequest(c, "Gross amount must be positive")
		return
	}

	if baseAmount.LessThan(order.CommissionAmount) {
		h.log.Error("PAYMENT BOUNDARY VIOLATION: Order base amount < CommissionAmount",
			zap.String("order_id", req.OrderID.String()),
			zap.Int64("base_amount", baseAmount.Int64()),
			zap.Int64("commission_amount", order.CommissionAmount.Int64()),
		)
		response.InternalServerError(c, "Invalid order configuration: base amount below commission")
		return
	}

	paymentNumber := fmt.Sprintf("PAY-%d", time.Now().UnixNano())
	midtransOrderID := fmt.Sprintf("LAB-%s", uuid.New().String())
	expiredAt := order.PaymentExpiresAt

	// Payment intent lifecycle (order payments):
	//
	//   INSERT/REUSE TX ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬> gateway (Snap) ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬ÃƒÂ¢Ã¢â‚¬ÂÃ¢â€šÂ¬> persist URL
	//
	// A pending row is ONLY returnable as a successful continuation when it
	// carries a usable URL. A pending row without a URL is an incomplete intent:
	// the next request drives it back through the gateway on the SAME row
	// (same midtrans_order_id), so a transient gateway failure is recoverable
	// without creating a second payable intent. Expired pending rows are
	// terminalized before a replacement is inserted.
	var payment *repository.Payment
	var paymentAttempt *repository.PaymentAttempt
	var reusedActivePayment bool
	var needsGatewaySession bool
	methodCode := method.Code
	now := time.Now()
	errActivePaymentDifferentIntent := errors.New("active payment already exists with different intent")
	errActivePaymentUnderReview := errors.New("active payment is under fraud review")
	errPaymentInsertRace := errors.New("concurrent payment insert")

	// beginGatewayAttempt records one gateway-initialization attempt for the
	// row that will actually be driven through Snap (new or recovered).
	beginGatewayAttempt := func(tx db.Tx) error {
		if !needsGatewaySession || h.paymentAttemptRepo == nil {
			return nil
		}
		userAgent := c.GetHeader("User-Agent")
		ipAddress := c.ClientIP()
		attempt, attemptErr := h.paymentAttemptRepo.Create(ctx, tx, repository.CreatePaymentAttemptInput{
			OrderID:               req.OrderID,
			UserID:                userID,
			UserAgent:             &userAgent,
			IPAddress:             &ipAddress,
			PaymentMethodSelected: &methodCode,
		})
		if attemptErr != nil {
			h.log.Warn("Failed to create payment attempt (non-critical)",
				zap.String("order_id", req.OrderID.String()),
				zap.Error(attemptErr),
			)
			return nil
		}
		paymentAttempt = attempt
		return nil
	}

	// applyExisting inspects the one active payment that owns this order's
	// intent and decides whether it is reusable, needs the gateway, or must be
	// expired. It returns true when the row fully determines the outcome.
	applyExisting := func(tx db.Tx, existing *repository.Payment) (bool, error) {
		if existing == nil {
			return false, nil
		}

		decision := decidePaymentIntentReuse(existing, now)
		if decision == paymentIntentReuseUnderReview {
			// challenge is an ACTIVE intent under fraud review. It blocks any
			// replacement (unique index), but it is not a continuable intent and
			// there is no proven transition to terminalize it. Reject the attempt
			// with a clear state error instead of inserting a duplicate. The
			// method identity is irrelevant here: no payment action is offered.
			return false, errActivePaymentUnderReview
		}
		if existing.PaymentMethodCode == nil || *existing.PaymentMethodCode != methodCode {
			return false, errActivePaymentDifferentIntent
		}

		switch decision {
		case paymentIntentReuseSettled, paymentIntentReuseReady:
			payment = existing
			reusedActivePayment = true
			return true, nil

		case paymentIntentReuseNeedsGatewaySession:
			// The intent exists but never produced a payable page. Reuse the
			// SAME row and re-drive Snap; NEVER report this as success.
			payment = existing
			reusedActivePayment = true
			needsGatewaySession = true
			return true, nil

		case paymentIntentReuseExpired:
			// A pending row whose window closed cannot be continued and cannot
			// block a replacement: terminalize it as expire, then insert.
			if expireErr := h.paymentRepo.MarkAsFailed(ctx, tx, existing.ID, repository.PaymentStatusExpire); expireErr != nil {
				return false, fmt.Errorf("expire unusable pending payment: %w", expireErr)
			}
			return false, nil

		default:
			return false, nil
		}
	}

	insertPayment := func(tx db.Tx) (*repository.Payment, error) {
		input := repository.CreatePaymentInput{
			UserID:            userID,
			PaymentNumber:     paymentNumber,
			MidtransOrderID:   midtransOrderID,
			GrossAmount:       grossMoney,
			ServiceFeeAmount:  buyerPaymentFee,
			ReferenceType:     repository.ReferenceTypeOrder,
			ReferenceID:       &req.OrderID,
			PriceSnapshotID:   req.PriceSnapshotID,
			ExpiredAt:         expiredAt,
			PaymentMethodCode: &methodCode,
		}
		return h.paymentRepo.CreatePayment(ctx, tx, input)
	}

	// A unique-index race aborts the whole Postgres transaction, so the winner
	// must be re-read in a FRESH transaction. Two attempts are sufficient: the
	// conflicting insert only completes after the winner commits (or rolls
	// back), so the retry sees its row.
	const paymentInsertAttempts = 2
	for attempt := 0; attempt < paymentInsertAttempts; attempt++ {
		payment = nil
		paymentAttempt = nil
		reusedActivePayment = false
		needsGatewaySession = false

		err = h.db.WithTx(ctx, func(tx db.Tx) error {
			existingPayment, findErr := h.paymentRepo.FindExistingPaymentForOrderForUpdate(ctx, tx, req.OrderID)
			if findErr != nil && findErr.Error() != "no rows in result set" {
				return findErr
			}

			handled, applyErr := applyExisting(tx, existingPayment)
			if applyErr != nil {
				return applyErr
			}
			if handled {
				return beginGatewayAttempt(tx)
			}

			// No reusable active intent (none, or the expired one was just closed).
			p, insertErr := insertPayment(tx)
			if insertErr != nil {
				if errors.Is(insertErr, repository.ErrReferenceIDRequired) {
					return fmt.Errorf("payment reference_id is required")
				}
				if db.IsUniqueViolation(insertErr) || strings.Contains(strings.ToLower(insertErr.Error()), "duplicate key") {
					return errPaymentInsertRace
				}
				return insertErr
			}

			payment = p
			needsGatewaySession = true

			// Bound orders already own their agreed snapshot. Only the first
			// payment of an unbound order may persist the selected method and
			// its computed fee/total.
			if !amounts.BoundSnapshot {
				if err := h.orderRepo.UpdatePaymentSelectionTx(ctx, tx, req.OrderID, buyerPaymentFee, grossMoney, method.Code); err != nil {
					return fmt.Errorf("update order payment selection: %w", err)
				}
			}

			return beginGatewayAttempt(tx)
		})
		if !errors.Is(err, errPaymentInsertRace) {
			break
		}
	}
	if err != nil {
		if errors.Is(err, errActivePaymentUnderReview) {
			h.log.Warn("Payment creation rejected: active payment is under fraud review",
				zap.String("order_id", req.OrderID.String()),
			)
			response.Error(c, http.StatusConflict, "INVALID_PAYMENT_STATUS",
				"Payment is under review; check payment status.")
			return
		}
		if errors.Is(err, errActivePaymentDifferentIntent) {
			response.Conflict(c, "Active payment already exists with different intent")
			return
		}
		h.log.Error("Failed to create payment inside transaction",
			zap.String("order_id", req.OrderID.String()),
			zap.Error(err),
		)
		response.InternalServerError(c, "Failed to create payment")
		return
	}
	if payment == nil {
		response.InternalServerError(c, "Failed to create payment")
		return
	}

	respondPayment := func(paymentURL string) {
		response.Success(c, gin.H{
			"payment_id":               payment.ID,
			"status":                   repository.CanonicalWireStatus(payment.Status),
			"payment_number":           payment.PaymentNumber,
			"payment_url":              paymentURL,
			"payment_method_code":      methodCode,
			"buyer_payment_fee_amount": payment.ServiceFeeAmount.Int64(),
			"gross_amount":             payment.GrossAmount.Int64(),
			"reference_type":           payment.ReferenceType,
			"reference_id":             payment.ReferenceID,
			"expired_at":               payment.ExpiredAt,
		})
	}

	// Only a row with a usable URL (or a settled/captured payment) may be
	// returned without touching the gateway.
	if reusedActivePayment && !needsGatewaySession {
		paymentURL := ""
		if payment.PaymentURL != nil {
			paymentURL = *payment.PaymentURL
		}
		respondPayment(paymentURL)
		return
	}

	paymentURL, err := h.createMidtransTransaction(ctx, payment, order, paymentAttempt, method.MidtransChannels)
	if err != nil {
		if h.isDefinitiveMidtransSnapRefusal(err) {
			if compErr := h.compensateDefinitiveMidtransRefusal(ctx, payment.ID, repository.PaymentStatusDeny); compErr != nil {
				h.log.Error("Failed to compensate definitive Midtrans refusal",
					zap.String("payment_id", payment.ID.String()),
					zap.Error(compErr),
				)
				response.InternalServerError(c, "Failed to initialize payment gateway")
				return
			}
			response.InternalServerError(c, "Failed to initialize payment gateway")
			return
		}
		h.log.Error("Failed to create Midtrans transaction",
			zap.String("payment_id", payment.ID.String()),
			zap.Error(err),
		)

		// A duplicate/existing gateway transaction means another request may
		// have created (and be persisting) the session for this same intent.
		// Give that request a bounded window to publish the URL; otherwise fail
		// honestly. Never emit a success with an empty URL.
		if isSnapExistingTransactionPossible(err) {
			if persisted := h.waitForPersistedPayment(ctx, payment.ID); persisted != nil {
				// Respond with the freshly-read row: a concurrent webhook may
				// have settled it while the gateway call was in flight.
				payment = persisted
				respondPayment(*persisted.PaymentURL)
				return
			}
			response.InternalServerError(c, "Payment initialization is already in progress; please retry")
			return
		}

		response.InternalServerError(c, "Failed to initialize payment gateway")
		return
	}

	// The URL is part of the intent's integrity: if it cannot be persisted, the
	// request is NOT a success. The row stays pending without a URL, so a retry
	// re-drives the same gateway intent instead of reporting it as continuable.
	if persistErr := h.db.WithTx(ctx, func(tx db.Tx) error {
		return h.paymentRepo.UpdatePendingPaymentURL(ctx, tx, payment.ID, paymentURL)
	}); persistErr != nil {
		h.log.Error("Failed to persist payment URL",
			zap.String("payment_id", payment.ID.String()),
			zap.Error(persistErr),
		)
		response.InternalServerError(c, "Failed to persist payment URL")
		return
	}

	respondPayment(paymentURL)
}

// canonicalPaymentMethodOption is one enabled payment method with the
// backend-computed buyer fee and the resulting final payable amount for a
// given cash base. It is the SINGLE shape both the PRE-ORDER disclosure
// (ListPreOrderPaymentMethods) and the order-scoped disclosure
// (ListPaymentMethods) build from, so the fee formula can never diverge between
// the two lifecycle stages.
type canonicalPaymentMethodOption struct {
	MethodCode            string
	DisplayName           string
	BuyerPaymentFeeAmount int64
	FinalPayableAmount    int64
	QuoteVersion          string
	Disclosure            paymentmethodentity.PaymentFeeDisclosure
}

// buildCanonicalPaymentMethodOptions computes, per enabled method, the canonical
// buyer fee F = paymentmethodentity.CalculateFee(cash, method) and the resulting
// final payable cash + F. Methods whose fee formula is invalid are skipped (the
// callback receives the code and cause) rather than failing the whole list,
// matching the canonical subscription/promotion disclosures.
//
// AUTHORITY: the fee is ALWAYS paymentmethodentity.CalculateFee and the base is
// ALWAYS the caller-supplied cash amount ÃƒÂ¢Ã¢â€šÂ¬Ã¢â‚¬Â never a client value.
func buildCanonicalPaymentMethodOptions(
	cash money.Money,
	methods []paymentmethodentity.Method,
	onInvalid func(code string, err error),
) []canonicalPaymentMethodOption {
	options := make([]canonicalPaymentMethodOption, 0, len(methods))
	for _, m := range methods {
		fee, err := paymentmethodentity.CalculateFee(cash, m)
		if err != nil {
			if onInvalid != nil {
				onInvalid(m.Code, err)
			}
			continue
		}
		options = append(options, canonicalPaymentMethodOption{
			MethodCode:            m.Code,
			DisplayName:           m.DisplayName,
			BuyerPaymentFeeAmount: fee.Int64(),
			FinalPayableAmount:    cash.Add(fee).Int64(),
			QuoteVersion:          m.ConfigVersion(),
			Disclosure:            paymentmethodentity.NewPaymentFeeDisclosure(cash, m),
		})
	}
	return options
}

// ListPaymentMethods returns the enabled canonical payment methods, each with
// the buyer payment fee and resulting total calculated for the given order's
// canonical buyer base (buyer_funded_base_amount = (PÃƒÂ¢Ã‹â€ Ã¢â‚¬â„¢D)+S; the payment fee
// is computed on that base). Mobile/admin
// use this to render a method picker BEFORE calling CreatePayment ÃƒÂ¢Ã¢â€šÂ¬Ã¢â‚¬Â they
// never calculate the fee themselves (PASS_18V).
//
// LIFECYCLE: this is the POST-ORDER disclosure ÃƒÂ¢Ã¢â€šÂ¬Ã¢â‚¬Â it is keyed by order_id.
// The PRE-ORDER equivalent is ListPreOrderPaymentMethods.
func (h *CorePaymentHandler) ListPaymentMethods(c *gin.Context) {
	ctx := c.Request.Context()

	userIDVal, exists := c.Get("user_id")
	if !exists {
		response.Unauthorized(c, "User not authenticated")
		return
	}
	userID, ok := userIDVal.(uuid.UUID)
	if !ok {
		response.InternalServerError(c, "Invalid user ID in context")
		return
	}

	orderIDParam := c.Query("order_id")
	orderID, err := uuid.Parse(orderIDParam)
	if err != nil {
		response.BadRequest(c, "order_id query parameter is required and must be a valid UUID")
		return
	}

	var order *orderEntity.Order
	err = h.db.WithTx(ctx, func(tx db.Tx) error {
		var err error
		order, err = h.orderRepo.GetByID(ctx, tx, orderID)
		return err
	})
	if err != nil {
		response.NotFound(c, "Order not found")
		return
	}
	if order.BuyerID != userID {
		response.Forbidden(c, "You can only view payment methods for your own orders")
		return
	}

	var methods []paymentmethodentity.Method
	err = h.db.WithTx(ctx, func(tx db.Tx) error {
		var err error
		methods, err = h.paymentMethodRepo.ListEnabled(ctx, tx)
		return err
	})
	if err != nil {
		h.log.Error("Failed to list payment methods", zap.Error(err))
		response.InternalServerError(c, "Failed to load payment methods")
		return
	}

	baseAmount := order.BuyerFundedBaseAmount
	err = h.db.WithTx(ctx, func(tx db.Tx) error {
		// Integrity check only (see loadOrderPricingTokenSnapshot).
		_, err := h.loadOrderPricingTokenSnapshot(ctx, tx, order)
		return err
	})
	if err != nil {
		h.log.Error("Failed to load order pricing token snapshot",
			zap.String("order_id", orderID.String()),
			zap.Error(err),
		)
		response.InternalServerError(c, "Failed to load pricing token snapshot")
		return
	}

	cashAmount := baseAmount

	options := buildCanonicalPaymentMethodOptions(cashAmount, methods, func(code string, err error) {
		h.log.Warn("Skipping payment method with invalid fee formula",
			zap.String("method_code", code), zap.Error(err))
	})
	out := make([]gin.H, 0, len(options))
	for _, o := range options {
		out = append(out, gin.H{
			"method_code":              o.MethodCode,
			"display_name":             o.DisplayName,
			"cash_amount":              cashAmount.Int64(),
			"buyer_payment_fee_amount": o.BuyerPaymentFeeAmount,
			"total_payable_amount":     o.FinalPayableAmount,
			"fee_disclosure":           o.Disclosure,
		})
	}

	response.Success(c, gin.H{
		"order_id":    order.ID,
		"base_amount": baseAmount.Int64(),
		"methods":     out,
	})
}

// ListPreOrderPaymentMethods handles
// GET /api/v1/payments/pre-order-methods?pricing_token=<uuid>.
//
// CANONICAL PRE-ORDER PRICING CONTRACT (Phase 1): discloses the enabled payment
// methods with the backend-computed buyer fee and the FINAL payable amount for
// a valid, unconsumed, unexpired pricing token ÃƒÂ¢Ã¢â€šÂ¬Ã¢â‚¬Â BEFORE any durable order is
// created. This is what lets the buyer see the final total and choose a method
// before "Buat Pesanan".
//
// READ-ONLY: no order row is created, no payment row is created, no Midtrans
// call is made, and the pricing token is NOT consumed. The token remains
// single-use and is consumed only by POST /orders.
//
// AUTHORITY:
//   - base = pricing_tokens.escrow_amount ((PÃƒÂ¢Ã‹â€ Ã¢â‚¬â„¢D)+S), the immutable snapshot.
//   - F = paymentmethodentity.CalculateFee(base, method) ÃƒÂ¢Ã¢â€šÂ¬Ã¢â‚¬Â the SAME formula
//     POST /payments charges, so the disclosed final equals the charged final.
//   - final_payable_amount = base + F.
//
// SEMANTIC BOUNDARY: this surface emits `final_payable_amount` (after the
// payment fee). It deliberately does NOT emit `total_payable_amount`, which is
// the pre-fee preview amount on POST /pricing/preview ÃƒÂ¢Ã¢â€šÂ¬Ã¢â‚¬Â the two must never be
// confused.
//
// Rejections: missing/invalid token ÃƒÂ¢Ã¢â‚¬Â Ã¢â‚¬â„¢ 400, unknown token ÃƒÂ¢Ã¢â‚¬Â Ã¢â‚¬â„¢ 404, another
// buyer's token ÃƒÂ¢Ã¢â‚¬Â Ã¢â‚¬â„¢ 403, already consumed ÃƒÂ¢Ã¢â‚¬Â Ã¢â‚¬â„¢ 409, expired ÃƒÂ¢Ã¢â‚¬Â Ã¢â‚¬â„¢ 410.
func (h *CorePaymentHandler) ListPreOrderPaymentMethods(c *gin.Context) {
	ctx := c.Request.Context()

	userIDVal, exists := c.Get("user_id")
	if !exists {
		response.Unauthorized(c, "User not authenticated")
		return
	}
	userID, ok := userIDVal.(uuid.UUID)
	if !ok {
		response.InternalServerError(c, "Invalid user ID in context")
		return
	}

	tokenParam := c.Query("pricing_token")
	tokenID, err := uuid.Parse(tokenParam)
	if err != nil {
		response.BadRequest(c, "pricing_token query parameter is required and must be a valid UUID")
		return
	}

	// Load the immutable pricing snapshot WITHOUT consuming it.
	var token *pricingtokenentity.PricingToken
	err = h.db.WithTx(ctx, func(tx db.Tx) error {
		var loadErr error
		token, loadErr = h.pricingTokenService.GetSnapshot(ctx, tx, tokenID)
		return loadErr
	})
	if err != nil {
		if errors.Is(err, pricingtokenentity.ErrTokenNotFound) {
			response.NotFound(c, "Pricing token not found")
			return
		}
		h.log.Error("Failed to load pricing token for pre-order methods",
			zap.String("pricing_token", tokenID.String()), zap.Error(err))
		response.InternalServerError(c, "Failed to load pricing token")
		return
	}
	if token.UserID != userID {
		response.Forbidden(c, "You can only view pricing for your own checkout")
		return
	}
	if token.IsUsed {
		response.Conflict(c, "Pricing token has already been used")
		return
	}
	if token.IsExpired() {
		response.Gone(c, "Pricing token has expired")
		return
	}

	// Canonical buyer-funded base from the immutable snapshot.
	baseAmount := token.EscrowAmount
	cashAmount := baseAmount

	var methods []paymentmethodentity.Method
	err = h.db.WithTx(ctx, func(tx db.Tx) error {
		var listErr error
		methods, listErr = h.paymentMethodRepo.ListEnabled(ctx, tx)
		return listErr
	})
	if err != nil {
		h.log.Error("Failed to list payment methods for pre-order pricing", zap.Error(err))
		response.InternalServerError(c, "Failed to load payment methods")
		return
	}

	options := buildCanonicalPaymentMethodOptions(cashAmount, methods, func(code string, err error) {
		h.log.Warn("Skipping payment method with invalid fee formula",
			zap.String("method_code", code), zap.Error(err))
	})
	out := make([]gin.H, 0, len(options))
	for _, o := range options {
		out = append(out, gin.H{
			"method_code":              o.MethodCode,
			"display_name":             o.DisplayName,
			"buyer_payment_fee_amount": o.BuyerPaymentFeeAmount,
			"final_payable_amount":     o.FinalPayableAmount,
			"quote_version":            o.QuoteVersion,
			"fee_disclosure":           o.Disclosure,
		})
	}

	response.Success(c, gin.H{
		"pricing_token": token.Token,
		"expires_at":    token.ExpiresAt,
		"escrow_amount": baseAmount.Int64(),
		"cash_amount":   cashAmount.Int64(),
		"currency":      "IDR",
		"methods":       out,
	})
}

// BillingPaymentResult holds the outcome of a billing payment initiation.
type BillingPaymentResult struct {
	PaymentID     uuid.UUID
	PaymentURL    string
	GrossAmount   int64
	ExpiredAt     time.Time
	ReferenceType string
	ReferenceID   *uuid.UUID
}

// InitiateBillingPayment creates a payment for a billing transaction and
// initiates the Midtrans Snap redirect. This is the canonical billingÃƒÂ¢Ã¢â‚¬Â Ã¢â‚¬â„¢payment
// engine reused by POST /payments/billing and the promotion funding obligation
// initiation endpoint.
//
// AUTHORITY: single canonical billing payment initiation. No second path.
//
// URL PERSISTENCE CONTRACT: a Snap redirect URL is returned ONLY after it has
// been durably attached to a still-pending payment row. A gateway success whose
// URL cannot be persisted is a FAILURE for the caller (no false success). A
// retry reuses the same payment intent/midtrans_order_id; if the gateway reports
// that a transaction may already exist, the handler waits briefly for a
// concurrently persisted URL and otherwise fails explicitly.
func (h *CorePaymentHandler) InitiateBillingPayment(
	ctx context.Context,
	userID uuid.UUID,
	billingID uuid.UUID,
	paymentMethodCode string,
) (*BillingPaymentResult, error) {
	// Load payment method
	var method *paymentmethodentity.Method
	err := h.db.WithTx(ctx, func(tx db.Tx) error {
		var err error
		method, err = h.paymentMethodRepo.GetByCode(ctx, tx, paymentMethodCode)
		return err
	})
	if err != nil {
		return nil, fmt.Errorf("load payment method: %w", err)
	}
	if !method.Enabled {
		return nil, fmt.Errorf("payment method is disabled: %s", method.Code)
	}

	payment, err := h.claimBillingPaymentIntent(ctx, billingID, userID, method)
	if err != nil {
		return nil, err
	}
	if payment == nil {
		return nil, fmt.Errorf("failed to create billing payment")
	}

	dbNow, err := h.currentDBTime(ctx)
	if err != nil {
		return nil, err
	}
	var paymentURL string
	if payment.PaymentURL != nil && *payment.PaymentURL != "" &&
		payment.Status == repository.PaymentStatusPending &&
		payment.ExpiredAt.After(dbNow) {
		paymentURL = *payment.PaymentURL
	} else {
		// CANONICAL CHANNEL RESTRICTION: the selected method's MidtransChannels
		// restrict the Snap page exactly as the order path does. Billing must
		// never expose a broader channel set than the method the buyer chose.
		createdURL, snapErr := h.createMidtransTransaction(ctx, payment, nil, nil, method.MidtransChannels)
		if snapErr != nil {
			// A duplicate/existing gateway transaction means a session MAY
			// already exist for this midtrans_order_id. Another request (or an
			// earlier timed-out attempt) may be persisting its URL; wait briefly
			// for that durable URL. Never report an unpersisted session as
			// success and never create a second payment intent.
			if isSnapExistingTransactionPossible(snapErr) {
				persisted := h.waitForPersistedPayment(ctx, payment.ID)
				if persisted == nil {
					return nil, fmt.Errorf("billing payment initialization is already in progress; retry")
				}
				if !persisted.IsPending() {
					// The concurrently-read row is no longer a continuable
					// intent; never hand back its URL as if it were.
					return nil, fmt.Errorf("billing payment is no longer pending: %w", repository.ErrPaymentNotPending)
				}
				payment = persisted
				paymentURL = *persisted.PaymentURL
			} else {
				return nil, fmt.Errorf("create midtrans transaction: %w", snapErr)
			}
		} else {
			paymentURL = createdURL

			// The URL is part of the intent's integrity: persist it ONLY while
			// the payment is still pending. A persistence failure is NOT a
			// success ÃƒÂ¢Ã¢â€šÂ¬Ã¢â‚¬Â the caller must never receive a URL that is not durably
			// attached to a continuable intent.
			if persistErr := h.db.WithTx(ctx, func(tx db.Tx) error {
				return h.paymentRepo.UpdatePendingPaymentURL(ctx, tx, payment.ID, paymentURL)
			}); persistErr != nil {
				h.log.Error("Failed to persist billing payment URL",
					zap.String("payment_id", payment.ID.String()),
					zap.Error(persistErr),
				)
				return nil, fmt.Errorf("persist billing payment URL: %w", persistErr)
			}
		}
	}

	return &BillingPaymentResult{
		PaymentID:     payment.ID,
		PaymentURL:    paymentURL,
		GrossAmount:   payment.GrossAmount.Int64(),
		ExpiredAt:     payment.ExpiredAt,
		ReferenceType: payment.ReferenceType,
		ReferenceID:   payment.ReferenceID,
	}, nil
}

// CreateBillingPayment creates a payment for a billing transaction.
//
// Canonical use-case: Promotion contract funding.
// Source of truth for amount is billing.gross_amount (server-derived).
func (h *CorePaymentHandler) CreateBillingPayment(c *gin.Context) {
	ctx := c.Request.Context()

	userIDVal, exists := c.Get("user_id")
	if !exists {
		response.Unauthorized(c, "User not authenticated")
		return
	}
	userID, ok := userIDVal.(uuid.UUID)
	if !ok {
		response.InternalServerError(c, "Invalid user ID in context")
		return
	}

	var req CreateBillingPaymentRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, fmt.Sprintf("Invalid request: %v", err))
		return
	}

	result, err := h.InitiateBillingPayment(ctx, userID, req.BillingID, req.PaymentMethodCode)
	if err != nil {
		if errors.Is(err, auth.ErrOwnerRequired) {
			response.Forbidden(c, "You can only create payment for your own billing")
			return
		}
		if errors.Is(err, ErrPaymentIntentProcessing) {
			response.Error(c, 409, "PAYMENT_INTENT_PROCESSING", "A payment for this billing is being processed.")
			return
		}
		if errors.Is(err, ErrPaymentIntentUnderReview) {
			response.Error(c, 409, "PAYMENT_INTENT_UNDER_REVIEW", "A payment for this billing is under review.")
			return
		}
		if errors.Is(err, ErrPaymentIntentContention) {
			response.Error(c, 409, "PAYMENT_INTENT_CONTENTION", "Payment intent changed concurrently; retry.")
			return
		}
		if errors.Is(err, ErrPromotionNotApproved) {
			response.Error(c, 409, "PROMOTION_NOT_APPROVED", "Promotion campaign is not approved.")
			return
		}
		if errors.Is(err, ErrPromotionCreativeInvalidated) {
			response.Error(c, 409, "PROMOTION_CREATIVE_INVALIDATED", "Promotion creative is invalidated; payment is blocked.")
			return
		}
		if errors.Is(err, ErrPromotionNotPayable) {
			response.Error(c, 409, "PROMOTION_NOT_PAYABLE", "Promotion campaign is not payable.")
			return
		}
		if errors.Is(err, promotionCutover.ErrPromotionFrozen) {
			response.Error(c, 409, "PROMOTION_WRITE_FROZEN", "Promotion writes are frozen for cutover; retry after unfreeze.")
			return
		}
		if errors.Is(err, promotionCutover.ErrFreezeAuthorityMissing) {
			response.Error(c, 503, "PROMOTION_FREEZE_UNAVAILABLE", "Promotion freeze authority is unavailable.")
			return
		}
		if errors.Is(err, repository.ErrPaymentNotPending) {
			response.Conflict(c, "Billing payment is no longer pending; refresh billing status.")
			return
		}
		if strings.Contains(err.Error(), "persist billing payment URL") {
			response.InternalServerError(c, "Failed to persist billing payment URL")
			return
		}
		if strings.Contains(err.Error(), "not pending") {
			response.Conflict(c, "Billing is not payable")
			return
		}
		if strings.Contains(err.Error(), "payment method is disabled") {
			response.BadRequest(c, err.Error())
			return
		}
		if strings.Contains(err.Error(), "load payment method") {
			response.BadRequest(c, err.Error())
			return
		}
		h.log.Error("Failed to create billing payment",
			zap.String("user_id", userID.String()),
			zap.String("billing_id", req.BillingID.String()),
			zap.Error(err),
		)
		response.InternalServerError(c, "Failed to create billing payment")
		return
	}

	response.Success(c, gin.H{
		"payment_id":     result.PaymentID,
		"payment_url":    result.PaymentURL,
		"gross_amount":   result.GrossAmount,
		"expired_at":     result.ExpiredAt,
		"reference_type": result.ReferenceType,
		"reference_id":   result.ReferenceID,
	})
}

// createMidtransTransaction calls the real Midtrans Snap API (sandbox-only in this build)
// and returns the redirect URL. Replaces the prior simulator stub.
//
// Safety contract:
//   - Refuses to run if the Midtrans client is nil.
//   - Refuses to run if the client is configured for production.
//   - Refuses an empty RedirectURL response from the provider.
//   - Marks payment_attempt.gateway_reached only AFTER a successful Snap response,
//     so the metric reflects actual provider reach.
func (h *CorePaymentHandler) createMidtransTransaction(
	ctx context.Context,
	payment *repository.Payment,
	order *orderEntity.Order,
	paymentAttempt *repository.PaymentAttempt,
	enabledPayments []string,
) (string, error) {
	if h.snapService == nil {
		return "", fmt.Errorf("snap service not configured")
	}

	orderNumber := ""
	if order != nil && order.OrderNumber != nil {
		orderNumber = *order.OrderNumber
	}

	paymentURL, err := h.snapService.CreateSession(paymentApp.SnapSessionInput{
		MidtransOrderID: payment.MidtransOrderID,
		GrossAmount:     payment.GrossAmount.Int64(),
		ExpiredAt:       payment.ExpiredAt,
		OrderNumber:     orderNumber,
		// Buyer left empty intentionally for STEP B ÃƒÂ¢Ã¢â€šÂ¬Ã¢â‚¬Â buyer enrichment is a
		// separate follow-up requiring a user repository.
		Buyer:           paymentApp.SnapBuyerInfo{},
		Now:             time.Now(),
		EnabledPayments: enabledPayments,
	})
	if err != nil {
		return "", fmt.Errorf("midtrans snap call: %w", err)
	}

	// Mark gateway_reached only after a confirmed real provider response.
	if paymentAttempt != nil && h.paymentAttemptRepo != nil {
		mErr := h.db.WithTx(ctx, func(tx db.Tx) error {
			return h.paymentAttemptRepo.MarkGatewayReached(ctx, tx, paymentAttempt.ID, payment.MidtransOrderID)
		})
		if mErr != nil {
			h.log.Warn("Failed to mark gateway reached (non-critical)",
				zap.String("payment_attempt_id", paymentAttempt.ID.String()),
				zap.Error(mErr),
			)
		}
	}

	h.log.Info("Midtrans Snap transaction created",
		zap.String("payment_id", payment.ID.String()),
		zap.String("midtrans_order_id", payment.MidtransOrderID),
	)

	return paymentURL, nil
}

func (h *CorePaymentHandler) isDefinitiveMidtransSnapRefusal(err error) bool {
	var apiErr *midtrans.APIError
	if !errors.As(err, &apiErr) {
		return false
	}
	return apiErr.DefinitiveRefusal()
}

// compensateDefinitiveMidtransRefusal atomically terminalizes the payment
// after a provider-side Snap refusal that proves the transaction was not
// created.
func (h *CorePaymentHandler) compensateDefinitiveMidtransRefusal(
	ctx context.Context,
	paymentID uuid.UUID,
	failedStatus string,
) error {
	return h.db.WithTx(ctx, func(tx db.Tx) error {
		payment, err := h.paymentRepo.GetByIDForUpdate(ctx, tx, paymentID)
		if err != nil {
			return fmt.Errorf("lock payment for definitive refusal compensation: %w", err)
		}

		switch {
		case payment.IsSettled():
			return nil
		case payment.IsPending():
			if err := h.paymentRepo.MarkAsFailed(ctx, tx, payment.ID, failedStatus); err != nil {
				return fmt.Errorf("terminalize payment after definitive refusal: %w", err)
			}
		case payment.IsFailed():
			// Already terminalized by a prior compensation attempt or another
			// canonical failure path.
			return nil
		default:
			return fmt.Errorf("payment not eligible for definitive refusal compensation: current status=%s", payment.Status)
		}
		return nil
	})
}

// SyncPayment handles POST /payments/:id/sync
//
// On-demand payment status sync: runs the SAME canonical gateway-inquiry ÃƒÂ¢Ã¢â‚¬Â Ã¢â‚¬â„¢
// settle ÃƒÂ¢Ã¢â‚¬Â Ã¢â‚¬â„¢ domain-finalization pipeline as the REC-5 discovery worker scan
// loop (single shared authority ÃƒÂ¢Ã¢â€šÂ¬Ã¢â‚¬Â no competing settle path), for the caller's
// own payment. It exists so a payer is never stranded waiting for a webhook
// that cannot reach a non-public backend, and so the mobile "Cek status
// pembayaran" flow actively asks the gateway instead of only re-reading the
// local row.
//
// Authorization: only the payment's owner may sync it. The response is a
// status projection, never the full payment row (GET /payments/:id remains
// the read authority).
func (h *CorePaymentHandler) SyncPayment(c *gin.Context) {
	ctx := c.Request.Context()

	userIDVal, exists := c.Get("user_id")
	if !exists {
		response.Unauthorized(c, "User not authenticated")
		return
	}
	userID, ok := userIDVal.(uuid.UUID)
	if !ok {
		response.InternalServerError(c, "Invalid user ID in context")
		return
	}

	paymentID, err := uuid.Parse(c.Param("id"))
	if err != nil {
		response.BadRequest(c, "Invalid payment ID")
		return
	}

	if h.paymentDiscoverySyncer == nil {
		h.log.Error("payment sync unavailable ÃƒÂ¢Ã¢â€šÂ¬Ã¢â‚¬Â discovery syncer not wired",
			zap.String("payment_id", paymentID.String()),
		)
		response.InternalServerError(c, "Payment sync is not available")
		return
	}

	// Ownership must hold BEFORE any gateway interaction: sync is an
	// owner-scoped operation, not a public probe.
	var payment *repository.Payment
	err = h.db.WithTx(ctx, func(tx db.Tx) error {
		var fetchErr error
		payment, fetchErr = h.paymentRepo.GetByID(ctx, tx, paymentID)
		return fetchErr
	})
	if err != nil || payment == nil {
		response.NotFound(c, "Payment not found")
		return
	}
	if payment.UserID != userID {
		h.log.Warn("Unauthorized payment sync attempt",
			zap.String("payment_id", paymentID.String()),
			zap.String("user_id", userID.String()),
			zap.String("payment_owner_id", payment.UserID.String()),
		)
		response.Forbidden(c, "You can only sync your own payments")
		return
	}

	providerState, mutated, err := h.paymentDiscoverySyncer.SyncPaymentByID(ctx, paymentID)
	if err != nil {
		if errors.Is(err, worker.ErrPaymentNotFound) {
			response.NotFound(c, "Payment not found")
			return
		}
		h.log.Error("Payment sync failed",
			zap.String("payment_id", paymentID.String()),
			zap.String("user_id", userID.String()),
			zap.Error(err),
		)
		response.InternalServerError(c, "Failed to sync payment status")
		return
	}

	// Re-read AFTER the sync so the projection reflects the row the canonical
	// pipeline may have just mutated. GET /payments/:id remains the full-row
	// read authority; this is a post-sync status projection.
	err = h.db.WithTx(ctx, func(tx db.Tx) error {
		var fetchErr error
		payment, fetchErr = h.paymentRepo.GetByID(ctx, tx, paymentID)
		return fetchErr
	})
	if err != nil || payment == nil {
		response.InternalServerError(c, "Failed to reload payment status")
		return
	}

	h.log.Info("Payment synced on demand",
		zap.String("payment_id", paymentID.String()),
		zap.String("user_id", userID.String()),
		zap.String("provider_state", string(providerState)),
		zap.Bool("mutated", mutated),
		zap.String("status", payment.Status),
	)

	response.Success(c, gin.H{
		"payment_id":     paymentID.String(),
		"status":         repository.CanonicalWireStatus(payment.Status),
		"provider_state": string(providerState),
		"settled":        payment.IsSettled(),
		"mutated":        mutated,
	})
}

func (h *CorePaymentHandler) GetPayment(c *gin.Context) {
	ctx := context.Background()

	// Get authenticated user ID from context
	userIDVal, exists := c.Get("user_id")
	if !exists {
		response.Unauthorized(c, "User not authenticated")
		return
	}
	userID, ok := userIDVal.(uuid.UUID)
	if !ok {
		response.InternalServerError(c, "Invalid user ID in context")
		return
	}

	// Parse payment ID from URL parameter
	paymentID, err := uuid.Parse(c.Param("id"))
	if err != nil {
		response.BadRequest(c, "Invalid payment ID")
		return
	}

	// Fetch payment from database
	var payment *repository.Payment
	err = h.db.WithTx(ctx, func(tx db.Tx) error {
		var fetchErr error
		payment, fetchErr = h.paymentRepo.GetByID(ctx, tx, paymentID)
		return fetchErr
	})

	if err != nil {
		h.log.Error("Failed to fetch payment",
			zap.String("payment_id", paymentID.String()),
			zap.String("user_id", userID.String()),
			zap.Error(err),
		)
		response.NotFound(c, "Payment not found")
		return
	}

	// Authorization check: ensure user owns the payment
	if payment.UserID != userID {
		h.log.Warn("Unauthorized payment access attempt",
			zap.String("payment_id", paymentID.String()),
			zap.String("user_id", userID.String()),
			zap.String("payment_owner_id", payment.UserID.String()),
		)
		response.Forbidden(c, "You can only view your own payments")
		return
	}

	// Convert to response format (snake_case to match Flutter PaymentDto expectations)
	paymentData := gin.H{
		"id":                payment.ID.String(),
		"payment_number":    payment.PaymentNumber,
		"user_id":           payment.UserID.String(),
		"gross_amount":      payment.GrossAmount.Int64(),
		"status":            repository.CanonicalWireStatus(payment.Status),
		"midtrans_order_id": payment.MidtransOrderID,
		"midtrans_transaction_id": func() *string {
			if payment.TransactionID != nil && *payment.TransactionID != "" {
				return payment.TransactionID
			}
			return nil
		}(),
		"midtrans_payment_type": func() *string {
			if payment.PaymentType != nil && *payment.PaymentType != "" {
				return payment.PaymentType
			}
			return nil
		}(),
		"reference_type": payment.ReferenceType,
		"reference_id": func() *string {
			if payment.ReferenceID != nil {
				refID := payment.ReferenceID.String()
				return &refID
			}
			return nil
		}(),
		"created_at":  payment.CreatedAt,
		"paid_at":     payment.PaidAt,
		"expired_at":  payment.ExpiredAt,
		"payment_url": payment.PaymentURL,
		"price_snapshot_id": func() *string {
			if payment.PriceSnapshotID != nil {
				psID := payment.PriceSnapshotID.String()
				return &psID
			}
			return nil
		}(),
		"updated_at": payment.UpdatedAt,
	}

	response.Success(c, paymentData)
}

type CoreUserHandler struct {
	db          *database.DB
	roleChecker auth.RoleChecker
	log         *logger.Logger
}

type SetRoleRequest struct {
	Role string `json:"role" binding:"required"`
}

// SetRole handles PUT /api/v1/admin/users/:id/role
//
// SLICE 5: MIGRATED to capability-based auth with governance.role.assign
// DUAL PROTECTION: RequireAdminMiddleware (existing) + RequireCapability (new)
//
// This handler implements:
// - Secondary capability check (defense-in-depth)
// - No self-escalation guard
// - Invalid role guard
func (h *CoreUserHandler) SetRole(c *gin.Context) {
	ctx := c.Request.Context()

	// SLICE 5: Handler-level defense - check capability explicitly
	// This provides defense-in-depth even if middleware is bypassed
	actor := middleware.GetActorFromContext(c)
	if actor == nil {
		response.Unauthorized(c, "Authentication required")
		return
	}
	if !actor.HasCapability("governance.role.assign") {
		response.Forbidden(c, "Insufficient permissions: governance.role.assign required")
		return
	}

	callerIDVal, exists := c.Get("user_id")
	if !exists {
		response.Unauthorized(c, "User not authenticated")
		return
	}
	callerID, ok := callerIDVal.(uuid.UUID)
	if !ok {
		response.InternalServerError(c, "Invalid user ID in context")
		return
	}

	targetUserID, err := middleware.GetUUIDParam(c, "id")
	if err != nil {
		response.BadRequest(c, "Invalid user ID")
		return
	}

	var req SetRoleRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, fmt.Sprintf("Invalid request: %v", err))
		return
	}

	// SLICE 5: No self-escalation guard
	// Users cannot modify their own role to admin
	if callerID == targetUserID {
		if req.Role == capabilityEntity.AdminRole {
			h.logError(c, "Self-escalation attempt blocked", nil)
			response.Forbidden(c, "Cannot assign elevated role to yourself")
			return
		}
	}

	// SLICE 5: Invalid role guard (defense-in-depth)
	// Service layer also validates, but we check here too for early rejection
	validRoles := map[string]bool{
		"user":  true,
		"admin": true,
	}
	if !validRoles[req.Role] {
		response.BadRequest(c, "Invalid role: "+req.Role)
		return
	}

	roleCheckerDB, ok := h.roleChecker.(*auth.RoleCheckerDB)
	if !ok {
		response.InternalServerError(c, "Role checker not available")
		return
	}

	if err := roleCheckerDB.SetRole(ctx, callerID, targetUserID, req.Role); err != nil {
		h.logError(c, "Failed to set user role", err)
		response.InternalServerError(c, "Failed to update user role")
		return
	}

	response.Success(c, gin.H{
		"user_id": targetUserID,
		"role":    req.Role,
		"message": fmt.Sprintf("User role updated to %s", req.Role),
	})
}

func (h *CoreUserHandler) logError(c *gin.Context, msg string, err error) {
	if h.log != nil {
		h.log.Error(msg, zap.Error(err))
	} else {
		fmt.Printf("[ERROR] %s: %v\n", msg, err)
	}
}

// =============================================================================
// STUB SERVICES
// =============================================================================

type stubShippingService struct{}

func newStubShippingServiceWithRepos() *shippingApp.ShippingService {
	shippingSetupRepo := &stubShippingSetupRepository{}
	coverageRepo := &stubShippingCoverageRepository{}
	cityOverrideRepo := &stubCityOverrideRepository{}
	productShippingRepo := &stubProductShippingSetupRepository{}

	return shippingApp.NewShippingService(
		shippingSetupRepo,
		coverageRepo,
		cityOverrideRepo,
		productShippingRepo,
	)
}

func (s *stubShippingService) CheckDeliveryAvailability(
	ctx context.Context,
	tx db.Tx,
	input shippingApp.CheckDeliveryAvailabilityInput,
) ([]shippingApp.DeliveryOption, error) {
	return []shippingApp.DeliveryOption{}, nil
}

type stubShippingSetupRepository struct{}

func (r *stubShippingSetupRepository) Create(ctx context.Context, tx db.Tx, option *shippingEntity.ShippingSetup) error {
	return nil
}
func (r *stubShippingSetupRepository) Update(ctx context.Context, tx db.Tx, option *shippingEntity.ShippingSetup) error {
	return nil
}
func (r *stubShippingSetupRepository) GetByID(ctx context.Context, tx db.Tx, id uuid.UUID) (*shippingEntity.ShippingSetup, error) {
	return nil, nil
}
func (r *stubShippingSetupRepository) GetForUpdate(ctx context.Context, tx db.Tx, id uuid.UUID) (*shippingEntity.ShippingSetup, error) {
	return nil, nil
}
func (r *stubShippingSetupRepository) GetBySeller(ctx context.Context, tx db.Tx, sellerID uuid.UUID, onlyActive bool) ([]*shippingEntity.ShippingSetup, error) {
	return nil, nil
}
func (r *stubShippingSetupRepository) GetByName(ctx context.Context, tx db.Tx, sellerID uuid.UUID, name string) (*shippingEntity.ShippingSetup, error) {
	return nil, nil
}
func (r *stubShippingSetupRepository) Delete(ctx context.Context, tx db.Tx, id uuid.UUID) error {
	return nil
}

type stubShippingCoverageRepository struct{}

func (r *stubShippingCoverageRepository) Create(ctx context.Context, tx db.Tx, coverage *shippingEntity.ShippingCoverage) error {
	return nil
}
func (r *stubShippingCoverageRepository) Update(ctx context.Context, tx db.Tx, coverage *shippingEntity.ShippingCoverage) error {
	return nil
}
func (r *stubShippingCoverageRepository) GetByID(ctx context.Context, tx db.Tx, id uuid.UUID) (*shippingEntity.ShippingCoverage, error) {
	return nil, nil
}
func (r *stubShippingCoverageRepository) GetByShippingSetup(ctx context.Context, tx db.Tx, shippingSetupID uuid.UUID) ([]*shippingEntity.ShippingCoverage, error) {
	return nil, nil
}
func (r *stubShippingCoverageRepository) GetByOptionAndProvince(ctx context.Context, tx db.Tx, shippingSetupID uuid.UUID, provinceCode string) (*shippingEntity.ShippingCoverage, error) {
	return nil, nil
}
func (r *stubShippingCoverageRepository) Delete(ctx context.Context, tx db.Tx, id uuid.UUID) error {
	return nil
}
func (r *stubShippingCoverageRepository) DeleteByShippingSetup(ctx context.Context, tx db.Tx, shippingSetupID uuid.UUID) error {
	return nil
}

type stubCityOverrideRepository struct{}

func (r *stubCityOverrideRepository) Create(ctx context.Context, tx db.Tx, override *shippingEntity.CityOverride) error {
	return nil
}
func (r *stubCityOverrideRepository) Update(ctx context.Context, tx db.Tx, override *shippingEntity.CityOverride) error {
	return nil
}
func (r *stubCityOverrideRepository) GetByID(ctx context.Context, tx db.Tx, id uuid.UUID) (*shippingEntity.CityOverride, error) {
	return nil, nil
}
func (r *stubCityOverrideRepository) GetByCoverage(ctx context.Context, tx db.Tx, shippingCoverageID uuid.UUID) ([]*shippingEntity.CityOverride, error) {
	return nil, nil
}
func (r *stubCityOverrideRepository) GetByCoverageAndCity(ctx context.Context, tx db.Tx, shippingCoverageID uuid.UUID, cityCode string) (*shippingEntity.CityOverride, error) {
	return nil, nil
}
func (r *stubCityOverrideRepository) Delete(ctx context.Context, tx db.Tx, id uuid.UUID) error {
	return nil
}
func (r *stubCityOverrideRepository) DeleteByCoverage(ctx context.Context, tx db.Tx, shippingCoverageID uuid.UUID) error {
	return nil
}

type stubProductShippingSetupRepository struct{}

func (r *stubProductShippingSetupRepository) Create(ctx context.Context, tx db.Tx, productID uuid.UUID, shippingSetupID uuid.UUID, sortOrder int) error {
	return nil
}
func (r *stubProductShippingSetupRepository) Delete(ctx context.Context, tx db.Tx, productID uuid.UUID, shippingSetupID uuid.UUID) error {
	return nil
}
func (r *stubProductShippingSetupRepository) GetByProduct(ctx context.Context, tx db.Tx, productID uuid.UUID) ([]*shippingEntity.ShippingSetup, error) {
	return nil, nil
}
func (r *stubProductShippingSetupRepository) DeleteByProduct(ctx context.Context, tx db.Tx, productID uuid.UUID) error {
	return nil
}
func (r *stubProductShippingSetupRepository) DeleteByShippingSetup(ctx context.Context, tx db.Tx, shippingSetupID uuid.UUID) error {
	return nil
}
func (r *stubProductShippingSetupRepository) CreateBulk(ctx context.Context, tx db.Tx, productID uuid.UUID, shippingSetupIDs []uuid.UUID) error {
	return nil
}
func (r *stubProductShippingSetupRepository) CountLinksByShippingSetup(ctx context.Context, tx db.Tx, shippingSetupID uuid.UUID) (int64, error) {
	return 0, nil
}

func (r *stubProductShippingSetupRepository) CountByProduct(ctx context.Context, tx db.Tx, productID uuid.UUID) (int64, error) {
	return 0, nil
}

// =============================================================================
// SUPPORT CHAT SERVICE ADAPTER
// =============================================================================
// supportChatServiceAdapter adapts the chat service to the support application's ChatService interface.
// This is a minimal bridge to enable the support system to work with the existing chat infrastructure.
type supportChatServiceAdapter struct {
	chatService *chatApp.Service
}

// CreateSupportTicketRoom provisions a NEW support conversation for exactly one
// support ticket (one ticket = one room). The room owner is the ticket owner;
// agent access is authorized by the Support domain, not by chat participation.
// Support rooms are block-exempt.
func (a *supportChatServiceAdapter) CreateSupportTicketRoom(ctx context.Context, userID uuid.UUID) (*chatEntity.ChatRoom, error) {
	return a.chatService.CreateSupportTicketRoom(ctx, userID)
}

// =============================================================================
// CHAT ORDER OWNERSHIP ADAPTER (PASS_6A / F1)
// =============================================================================
// chatOrderOwnershipAdapter adapts the order repository to chat's narrow
// OrderOwnershipReader contract (buyer/seller IDs only), so LinkOrderToChat
// can validate that a room's participants match the order it links to
// without the chat domain depending on the full order entity/repository.
type chatOrderOwnershipAdapter struct {
	orderRepo *orderRepo.OrderRepository
}

func (a *chatOrderOwnershipAdapter) GetOrderParticipants(ctx context.Context, tx db.Tx, orderID uuid.UUID) (uuid.UUID, uuid.UUID, error) {
	order, err := a.orderRepo.GetByID(ctx, tx, orderID)
	if err != nil {
		return uuid.Nil, uuid.Nil, err
	}
	return order.BuyerID, order.SellerID, nil
}

// resolutionRefundAdapter maps the canonical Resolution Case reason taxonomy
// onto the financial refund metadata enum. The case remains the business
// authority; the refund row is only the execution outcome.
type resolutionRefundAdapter struct {
	refunds *refundApp.RefundService
}

func (a *resolutionRefundAdapter) EnsureResolutionRefund(
	ctx context.Context, tx db.Tx, in resolutionApp.RefundExecutionInput,
) (resolutionApp.RefundExecutionResult, error) {
	result, err := a.refunds.EnsureResolutionRefund(ctx, tx, refundApp.ResolutionRefundInput{
		OrderID: in.OrderID, BuyerID: in.BuyerID, SellerID: in.SellerID,
		ReviewerID: in.ReviewerID, ProductAmount: in.ProductAmount,
		ShippingAmount: in.ShippingAmount, PD: in.PD, S: in.S, C: in.C,
		Reason:      resolutionApp.MapToRefundReason(resolutionEntity.ReasonCode(in.Reason)),
		Description: in.Description, IdempotencyKey: in.IdempotencyKey,
	})
	if err != nil {
		return resolutionApp.RefundExecutionResult{}, err
	}
	if result == nil {
		return resolutionApp.RefundExecutionResult{}, nil
	}
	outcome := resolutionApp.RefundUnknown
	switch result.Outcome {
	case refundApp.ResolutionRefundSucceeded:
		outcome = resolutionApp.RefundSucceeded
	case refundApp.ResolutionRefundPending:
		outcome = resolutionApp.RefundPending
	case refundApp.ResolutionRefundFailed:
		outcome = resolutionApp.RefundFailed
	case refundApp.ResolutionRefundUnknown:
		outcome = resolutionApp.RefundUnknown
	}
	return resolutionApp.RefundExecutionResult{
		RefundID: result.RefundID,
		Outcome:  outcome,
	}, nil
}

// =============================================================================
// PAYOUT PILOT MODE HELPER
// =============================================================================
// parsePilotWhitelist can be implemented in the future if pilot mode is
// needed for a new payout provider. It should be implemented as part of
// that provider's adapter, not as a standalone helper function.
// ============================================================================

// =============================================================================
// NOTIFICATION BLOCK CHECKER ADAPTER
// =============================================================================

// notificationBlockCheckerAdapter satisfies worker.BlockChecker (and policy.BlockChecker)
// by wrapping the social repository's bidirectional ExistsBlock behind a self-managed
// transaction. The notification policy layer has no tx context; this adapter opens its own.
type notificationBlockCheckerAdapter struct {
	db   *db.DB
	repo interface {
		ExistsBlock(ctx context.Context, tx interface{}, userA, userB uuid.UUID) (bool, error)
	}
}

func (a *notificationBlockCheckerAdapter) ExistsBlock(ctx context.Context, userA, userB uuid.UUID) (bool, error) {
	var blocked bool
	err := a.db.WithTx(ctx, func(tx db.Tx) error {
		var e error
		blocked, e = a.repo.ExistsBlock(ctx, tx, userA, userB)
		return e
	})
	return blocked, err
}

// =============================================================================
// NOTIFICATION MUTE CHECKER ADAPTER
// =============================================================================

// notificationMuteCheckerAdapter satisfies policy.MuteChecker by wrapping the
// social repository's ExistsMute behind a self-managed transaction.
// The notification policy layer has no tx context; this adapter opens its own.
// Mirrors the N1 notificationBlockCheckerAdapter pattern exactly.
type notificationMuteCheckerAdapter struct {
	db   *db.DB
	repo interface {
		ExistsMute(ctx context.Context, tx interface{}, muterID, mutedID uuid.UUID) (bool, error)
	}
}

func (a *notificationMuteCheckerAdapter) ExistsMute(ctx context.Context, muterID, mutedID uuid.UUID) (bool, error) {
	var muted bool
	err := a.db.WithTx(ctx, func(tx db.Tx) error {
		var e error
		muted, e = a.repo.ExistsMute(ctx, tx, muterID, mutedID)
		return e
	})
	return muted, err
}

// s3PresignerAdapter wraps the s3presign package functions behind the
// verificationHTTP.S3Presigner interface so both verification handlers can
// generate short-lived presigned URLs without holding AWS credentials.
type s3PresignerAdapter struct {
	cfg s3presign.Config
}

func (a *s3PresignerAdapter) PresignPUT(key, contentType string, ttl time.Duration) (string, error) {
	return s3presign.PresignPUT(a.cfg, key, contentType, ttl)
}

func (a *s3PresignerAdapter) PresignGET(key string, ttl time.Duration) (string, error) {
	return s3presign.PresignGET(a.cfg, key, ttl)
}
