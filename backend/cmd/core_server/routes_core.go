package main

import (
	"context"
	"net/http"
	"time"

	"github.com/gin-gonic/gin"
	paymentmethodcatalog "github.com/hishumi/backend/internal/commerce/paymentmethod/catalog"
	"github.com/hishumi/backend/internal/config"
	"github.com/hishumi/backend/internal/identity/auth/application"
	"github.com/hishumi/backend/internal/middleware"
	"github.com/hishumi/backend/internal/platform/capability"
	"github.com/hishumi/backend/internal/platform/logger"
	"github.com/hishumi/backend/internal/platform/response"
	"github.com/hishumi/backend/internal/serverboot"
	"github.com/hishumi/backend/internal/worker"
	"github.com/hishumi/backend/pkg/database"
	"github.com/hishumi/backend/pkg/firebase"
	pkgRedis "github.com/hishumi/backend/pkg/redis"
	"github.com/prometheus/client_golang/prometheus/promhttp"
)

// ============================================================================
// PAYMENT CALLBACK PATH AUTHORITY (INFRA-1)
// ============================================================================
// The Midtrans payment callback path is defined EXACTLY ONCE, here, and is
// consumed by BOTH the route mount below and the boot-time callback-target
// validation (validateMidtransConfig -> validateMidtransNotificationURL in
// main.go). A second literal would be a competing authority: the configured
// callback target could silently point at a path that is not actually mounted.
//
// Midtrans must POST to the FULL path:
//
//	https://<stable-public-host>/webhooks/payment/midtrans
const (
	webhooksGroupPrefix         = "/webhooks"
	paymentWebhookRoutePath     = "/payment/midtrans"
	canonicalPaymentWebhookPath = webhooksGroupPrefix + paymentWebhookRoutePath
)

// SetupRoutes configures all application routes for CORE domains only
// CORE domains: finance, outbox, payment, user
func SetupRoutes(
	router *gin.Engine,
	cfg *config.Config,
	deps *serverboot.Dependencies,
	firebaseClient *firebase.Client,
	db *database.DB,
	redisClient *pkgRedis.Client,
	schemaProbe readinessSchemaProbe,
	log *logger.Logger,
) {
	// Health check endpoints
	// NOTE: /health/ready is registered AFTER the payment webhook group below,
	// because its payment-callback readiness view asserts that the canonical
	// callback route is actually registered on this router (INFRA-2).
	router.GET("/health", healthCheckHandler(cfg, db, redisClient))
	router.GET("/health/live", livenessHandler())
	router.GET("/health/system", deps.SystemHealthHandler.GetSystemHealth)

	// Prometheus metrics endpoint (no auth - for monitoring)
	router.GET("/metrics", gin.WrapH(promhttp.Handler()))

	// Public OG metadata endpoints for shared links (unauthenticated).
	router.GET("/og/for-sale/:id", deps.OGHandler.GetForSale)
	router.GET("/og/auction/:id", deps.OGHandler.GetAuction)
	router.GET("/og/profile/:id", deps.OGHandler.GetProfile)
	router.GET("/og/content/:id", deps.OGHandler.GetPost)
	// Public share-path aliases for hosting proxy compatibility.
	// Keep mobile share URLs stable while still serving OG metadata from Go.
	router.GET("/for-sale/:id", deps.OGHandler.GetForSale)
	router.GET("/auction/:id", deps.OGHandler.GetAuction)
	router.GET("/profile/:id", deps.OGHandler.GetProfile)
	router.GET("/content/:id", deps.OGHandler.GetPost)

	// Payment webhook endpoint (no auth - called by Midtrans)
	// This must be mounted before the authenticated routes.
	//
	// webhookDropFilter is a dev-only gateway-loss simulator used by Phase
	// 1B corpus generation. It no-ops unless cfg.Server.Env=development AND
	// WEBHOOK_DROP_ENABLED=true — production traffic always passes through
	// untouched. See webhook_drop_middleware.go.
	webhookDrop := newWebhookDropFilter(cfg, log.Logger)
	webhookGroup := router.Group(webhooksGroupPrefix)
	{
		webhookGroup.POST(paymentWebhookRoutePath,
			webhookDrop.Middleware(),
			deps.PaymentWebhookHandler.HandleMidtransWebhook)
		// Payout webhook endpoint (no auth - called by payout gateway)
		// Signature verification is enforced for security
		webhookGroup.POST("/payout", deps.PayoutWebhookHandler.HandlePayoutWebhook)
		webhookGroup.GET("/payout/health", deps.PayoutWebhookHandler.HandleHealthCheck)
	}

	// Canonical readiness endpoint (no auth). Registered here so the payment
	// callback route above is already mounted when its presence is asserted.
	//
	// The callback probe is injected rather than called inline so readiness can
	// be unit tested deterministically, with no DNS lookup and no outbound HTTP.
	// No new health surface is introduced: this feeds the existing readiness
	// authority, and no payment operation is ever performed by a readiness check.
	callbackRoutePresent := callbackRouteMounted(router)
	router.GET("/health/ready", readinessHandler(cfg, db, redisClient, schemaProbe,
		func(ctx context.Context, c *config.Config) PaymentCallbackHealth {
			return probePaymentCallbackHealth(ctx, c, callbackRoutePresent)
		},
		func(ctx context.Context) PaymentCatalogHealth {
			return probePaymentCatalogHealth(ctx, db, paymentmethodcatalog.Codes())
		}))

	// Dev-only hot-arm endpoint for the webhook drop filter. Mounted ONLY
	// when filter.Armable() is true (i.e. env=development AND
	// WEBHOOK_DROP_ENABLED=true). In production the route does not exist.
	// See webhook_drop_admin.go for the request contract; the Phase 1B
	// scenario-d11 corpus driver calls this between settlement and refund
	// dispatch so the settlement webhook passes through normally and only
	// the later refund callback is suppressed.
	if webhookDrop.Armable() {
		router.POST("/dev/webhook-drop/arm", webhookDropArmHandler(webhookDrop))
		log.Warn("development-only routes mounted — do not use in production")
	}

	// ===== PHASE 1: CANONICAL AUTH ENTRY POINT (Public - Firebase token verified internally) =====
	// POST /api/v1/auth/firebase/exchange - canonical Firebase exchange route
	// This endpoint verifies Firebase ID token from request JSON and returns
	// either a restricted completion token or a full session.
	router.POST("/api/v1/auth/firebase/exchange", deps.AuthHandler.FirebaseExchange)
	router.POST("/api/v1/auth/refresh", deps.AuthHandler.RefreshToken)
	router.POST("/api/v1/auth/complete-profile", deps.AuthHandler.CompleteProfile)

	// HiShumi access JWT authority for protected auth session routes.
	hishumiTokenService := application.NewTokenService(&cfg.JWT, &logger.Logger{Logger: log.Logger})

	// ===== WEBSOCKET BOUNDARY — Phase 5 HiShumi canonical =====
	// WebSocket now uses the same HiShumi access JWT authority as REST.
	// No Firebase fallback, no dual-auth. Validate via HiShumiAuthMiddleware
	// (token_use=access, issuer, expiry, user_id) then UserLookupMiddleware.
	wsGroup := router.Group("/api/v1")
	wsGroup.Use(middleware.ErrorHandler(log.Logger))
	wsGroup.Use(middleware.HiShumiAuthMiddleware(hishumiTokenService))
	wsGroup.Use(middleware.UserLookupMiddleware(middleware.NewDBUserLookupService(db.Pgx())))
	wsGroup.GET("/ws", deps.RealtimeHandler.HandleWebSocket)
	wsGroup.GET("/ws/stats", deps.RealtimeHandler.GetStats)

	authRoutes := router.Group("/api/v1/auth")
	authRoutes.Use(middleware.HiShumiAuthMiddleware(hishumiTokenService))
	authRoutes.Use(middleware.UserLookupMiddleware(middleware.NewDBUserLookupService(db.Pgx())))
	authRoutes.POST("/logout", deps.AuthHandler.Logout)
	authRoutes.POST("/logout-all", deps.AuthHandler.LogoutAll)
	// Canonical Terms acceptance (Batch 3A): records the caller's
	// acceptance of the active Terms version. Authenticated; idempotent.
	authRoutes.POST("/terms/accept", deps.AuthHandler.AcceptTerms)
	authRoutes.GET("/sessions", deps.AuthHandler.ListSessions)
	authRoutes.DELETE("/sessions/:family_id", deps.AuthHandler.RevokeSession)

	// ===== PUBLIC BROWSE ROUTES (StrictBrowseHiShumiAuthMiddleware) =====
	// These routes allow unauthenticated (anonymous) GET access for product discovery.
	// Rules:
	//   - No Authorization header → anonymous viewer (uuid.Nil) — allowed
	//   - Authorization header present but malformed/invalid → 401 (client must fix credentials)
	//   - Valid token → authenticated viewer with full context injected
	//
	// DO NOT move POST/PUT/DELETE routes here.
	// GET /api/v1/feed lives here (Guest Home public content discovery):
	// FeedHandler builds an explicit AnonymousViewer or authenticated
	// ViewerContext, and the feed SQL enforces visibility per viewer.
	v1Browse := router.Group("/api/v1")
	v1Browse.Use(middleware.ErrorHandler(log.Logger))
	v1Browse.Use(middleware.StrictBrowseHiShumiAuthMiddleware(hishumiTokenService))
	v1Browse.Use(middleware.UserLookupMiddleware(middleware.NewDBUserLookupService(db.Pgx())))
	v1Browse.Use(middleware.ActorContextInject(deps.ActorResolver, middleware.ActorContextInjectOptions{Log: log.Logger}))
	{
		// ForSale browse (public discovery)
		v1Browse.GET("/for-sale", deps.ForSaleHandler.ListForSales)
		v1Browse.GET("/for-sale/:id", deps.ForSaleHandler.GetForSale)
		v1Browse.GET("/search/for-sale", deps.SearchHandler.SearchForSales)

		// Master Variety catalog (public read — mobile create/relist sends variety_id)
		v1Browse.GET("/varieties", deps.VarietyHandler.ListActiveVarieties)

		// Auction browse (public discovery)
		v1Browse.GET("/auctions", deps.AuctionHandler.ListAuctions)
		v1Browse.GET("/auctions/:id", deps.AuctionHandler.GetAuction)
		v1Browse.GET("/auctions/:id/bids", deps.AuctionHandler.ListBids)
		v1Browse.GET("/search/auctions", deps.SearchHandler.SearchAuctions)

		// Search browse (public discovery)
		v1Browse.GET("/search/posts", deps.SearchHandler.SearchPost)
		v1Browse.GET("/search/users", deps.SearchHandler.SearchUsers)

		// User profile browse (public)
		v1Browse.GET("/users/:id", deps.UserProfileHandler.GetPublicUser)
		v1Browse.GET("/users/:id/posts", deps.PostHandler.GetUserPosts)
		// Profile ratings are public reputation data. Both received and given
		// ratings are profile-owned projections and do not require the viewer's
		// identity; strict browse auth still rejects malformed credentials while
		// allowing anonymous requests.
		v1Browse.GET("/users/:id/ratings", deps.RatingHandler.ListRatingsReceived)
		v1Browse.GET("/users/:id/ratings/summary", deps.RatingHandler.GetRatingSummary)
		v1Browse.GET("/users/:id/ratings/given", deps.RatingHandler.ListRatingsGivenByUser)
		v1Browse.GET("/users/:id/ratings/given/summary", deps.RatingHandler.GetGivenRatingSummary)
		v1Browse.GET("/posts/trending", deps.PostHandler.GetTrendingPosts)

		// Content browse (public)
		v1Browse.GET("/posts/:id", deps.PostHandler.GetPost)
		v1Browse.GET("/posts/:id/tagged-users", deps.PostHandler.GetPostTaggedUsers)
		// Comment list is a public read: it is gated by the SAME parent-content
		// visibility authority as GET /posts/:id — the canonical
		// PostService.GetPostVisibleToViewer (public → served;
		// followers_only/private/missing/deleted/hidden → non-leaking 404). It
		// lives in the anonymous browse group so an unauthenticated reader can
		// read comments of a public content. Comment MUTATIONS (create, delete,
		// update, commerce-reference) remain in the authenticated group.
		v1Browse.GET("/posts/:id/comments", deps.CommentHandler.ListComments)

		// Like stats (public, viewer-optional)
		v1Browse.GET("/likes/stats", deps.LikeHandler.GetLikeStats)

		// Home feed (Guest Home canonical): GET /api/v1/feed
		// - anonymous viewer → global public content discovery
		// - authenticated viewer → follow/own + public discovery
		v1Browse.GET("/feed", deps.FeedHandler.GetFeed)
	}

	// ===== GLOBAL MIDDLEWARE CHAIN FOR /api/v1 =====
	// All authenticated routes under /api/v1 share the same middleware pipeline:
	// 1. HiShumiAuthMiddleware - Validates canonical HiShumi Access JWT (user_id, token_use=access)
	// 2. UserLookupMiddleware - Validates canonical user_id exists
	// 3. ActorContextInject - Injects Actor (role + capabilities) into request context
	//
	// DATABASE-BASED AUTHORIZATION: Actor is resolved from PostgreSQL on every request via ActorResolver.
	// This allows immediate role/capability revocation without requiring token refresh.
	//
	// USER PROVISIONING REMOVED: Middleware no longer creates users automatically.
	// Users must be created through explicit signup flow (POST /api/v1/auth/firebase/exchange).
	// If user not found in database, middleware returns "USER_NOT_PROVISIONED" error.

	v1 := router.Group("/api/v1")
	v1.Use(middleware.ErrorHandler(log.Logger))
	v1.Use(middleware.HiShumiAuthMiddleware(hishumiTokenService))
	v1.Use(middleware.UserLookupMiddleware(middleware.NewDBUserLookupService(db.Pgx())))
	// CANONICAL AUTHORITY PIPELINE: inject Actor (role + capabilities) into context
	v1.Use(middleware.ActorContextInject(deps.ActorResolver, middleware.ActorContextInjectOptions{Log: log.Logger}))
	{
		// Ping endpoint for testing
		v1.GET("/ping", func(c *gin.Context) {
			response.Success(c, gin.H{
				"message": "pong from core server",
			})
		})

		// Payment domain routes (CORE)
		paymentRoutes := v1.Group("/payments")
		paymentRoutes.POST("", deps.PaymentHandler.CreatePayment)
		paymentRoutes.POST("/billing", deps.PaymentHandler.CreateBillingPayment)
		// CANONICAL PRE-ORDER PRICING CONTRACT (Phase 1): discloses methods +
		// backend-computed fee + final payable for a valid pricing token, before
		// any order exists. Read-only; the token is consumed only by POST /orders.
		paymentRoutes.GET("/pre-order-methods", deps.PaymentHandler.ListPreOrderPaymentMethods)
		paymentRoutes.GET("/methods", deps.PaymentHandler.ListPaymentMethods)
		paymentRoutes.POST("/:id/sync", deps.PaymentHandler.SyncPayment)
		paymentRoutes.GET("/:id", deps.PaymentHandler.GetPayment)
		// NOTE: Midtrans webhook is at POST /webhooks/payment/midtrans (no auth required)

		// User domain routes (CORE)
		// NOTE: GET /:id and GET /:id/posts moved to v1Browse (public browse group)
		userRoutes := v1.Group("/users")
		// Own profile endpoints - get/update authenticated user's profile
		userRoutes.GET("/me", deps.UserProfileHandler.GetMyProfile)
		userRoutes.PATCH("/me/profile", deps.UserProfileHandler.UpdateMyProfile)
		// Initial locale sync: adopts the device locale only when the server
		// has no established preference. Structurally distinct from PATCH
		// (explicit change) — it can never overwrite an existing value.
		userRoutes.POST("/me/profile/locale/sync", deps.UserProfileHandler.SyncMyProfileLocale)
		userRoutes.POST("/me/verification/refresh", deps.UserProfileHandler.RefreshMyVerification)
		userRoutes.DELETE("/me", deps.UserProfileHandler.DeleteMyAccount)

		// Presence initial state — canonical batch read via BuildSnapshot (Slice-4)
		// viewer-scoped, privacy/block/lifecycle fail-closed. No direct Redis.
		v1.GET("/users/presence", deps.PresenceHandler.GetPresence)

		// General media upload — presigned S3 PUT URL for non-KYC files.
		// Requires auth; no seller gate. KYC uploads use a separate endpoint
		// in the seller verification group.
		v1.POST("/media/upload-url", deps.MediaUploadHandler.RequestUploadURL)

		// Pricing token routes (CORE)
		pricingRoutes := v1.Group("/pricing")
		pricingRoutes.POST("/preview", deps.PricingTokenHandler.GeneratePreview)
		pricingRoutes.POST("/validate", deps.PricingTokenHandler.ValidateToken)
		pricingRoutes.GET("/tokens/:token", deps.PricingTokenHandler.GetToken)

		// Order domain routes (CORE)
		orderRoutes := v1.Group("/orders")
		orderRoutes.GET("", deps.OrderHandler.ListMyOrders)
		// Read-only Buy KYC preflight for the FIRST transaction CTA. It creates
		// no order, escrow, ledger, bid, or pricing token. The client sends no
		// price; the backend resolves the canonical amount.
		orderRoutes.POST("/purchase-preflight", middleware.RequireActiveAccount(db.Pgx()), deps.OrderHandler.PurchasePreflight)
		orderRoutes.GET("/:id", deps.OrderHandler.GetOrder)
		orderRoutes.POST("", middleware.RequireActiveAccount(db.Pgx()), deps.OrderHandler.CreateOrder)

		// Order action routes - buyer actions for protection window
		// B4A: "Terima Barang" = /complete. mark-delivered route removed from buyer flow.
		// Auth: active account required — suspended/banned/deleted users must not mutate order state.
		orderRoutes.POST("/:id/extend-confirmation", middleware.RequireActiveAccount(db.Pgx()), deps.OrderHandler.ExtendConfirmation)
		orderRoutes.POST("/:id/complete", middleware.RequireActiveAccount(db.Pgx()), deps.OrderHandler.CompleteOrder)

		// Order action routes - seller actions
		orderRoutes.POST("/:id/ship", middleware.RequireActiveAccount(db.Pgx()), deps.OrderHandler.MarkShipped)

		// Order action routes - buyer protection
		orderRoutes.POST("/:id/cancel", middleware.RequireActiveAccount(db.Pgx()), deps.OrderHandler.CancelOrder)
		// CANONICAL ONE-DOOR: buyer opens exactly one Resolution Case.
		orderRoutes.POST("/:id/resolution-case", middleware.RequireActiveAccount(db.Pgx()), deps.ResolutionHandler.Create)
		orderRoutes.GET("/:id/resolution-case", deps.ResolutionHandler.GetByOrder)

		// Resolution Case seller response (the seller's one response).
		resolutionRoutes := v1.Group("/resolution-cases")
		resolutionRoutes.GET("/:id", deps.ResolutionHandler.GetByID)
		resolutionRoutes.POST("/:id/seller-response", middleware.RequireActiveAccount(db.Pgx()), deps.ResolutionHandler.SellerRespond)

		// Auction domain routes (CORE)
		// NOTE: GET "", GET /:id, GET /:id/bids moved to v1Browse (public browse group)
		auctionRoutes := v1.Group("/auctions")

		// Seller-only endpoints
		// RequireActiveAccount runs FIRST (email verification gate, matching for_sale seller routes).
		// RequireSellerMiddleware runs SECOND (4-gate seller authority).
		auctionSellerRoutes := auctionRoutes.Group("")
		auctionSellerRoutes.Use(middleware.RequireActiveAccount(db.Pgx()))
		auctionSellerRoutes.Use(middleware.RequireSellerMiddleware(deps.RoleChecker))
		{
			auctionSellerRoutes.POST("", deps.AuctionHandler.CreateAuction)
			auctionSellerRoutes.PUT("/:id", deps.AuctionHandler.UpdateAuction)
			auctionSellerRoutes.POST("/:id/cancel", deps.AuctionHandler.CancelAuction)
			// Owner business truth: an auction that ended with no bids can be relisted.
			auctionSellerRoutes.POST("/:id/relist", deps.AuctionHandler.RelistAuction)
		}

		// Authenticated buyer endpoints
		// Auction bid-win has NO dedicated endpoint: the winner completes the
		// shared Checkout (POST /pricing/preview → POST /orders), which binds
		// the order and the auction settlement in one transaction.
		// Read-only Bid KYC preflight for the "Pasang Bid" CTA. No bid is
		// created or mutated; PlaceBid re-checks the same canonical rule.
		auctionRoutes.GET("/:id/bid-preflight", middleware.RequireActiveAccount(db.Pgx()), deps.AuctionHandler.BidPreflight)
		auctionRoutes.POST("/:id/bid", middleware.RequireActiveAccount(db.Pgx()), deps.AuctionHandler.PlaceBid)

		// Saved Items endpoints (for_sale + auction)
		savedItemsRoutes := v1.Group("/saved-items")
		{
			// Get user's saved items (for_sale + auctions)
			savedItemsRoutes.GET("", deps.SavedItemHandler.GetSavedItems)

			// Add item to saved items
			savedItemsRoutes.POST("", deps.SavedItemHandler.AddSavedItem)

			// Remove item from saved items
			savedItemsRoutes.DELETE("/:id", deps.SavedItemHandler.RemoveSavedItem)

			// Clear all saved items (or by type with ?type=for_sale|auction)
			savedItemsRoutes.DELETE("", deps.SavedItemHandler.ClearSavedItems)

			// Get saved items count
			savedItemsRoutes.GET("/count", deps.SavedItemHandler.GetSavedItemsCount)

			// Check if item is saved
			savedItemsRoutes.GET("/check", deps.SavedItemHandler.IsSaved)
		}

		// Bidding endpoints (authenticated users)
		// Returns all auctions where the user has placed bids
		v1.GET("/bidding", deps.BiddingHandler.GetMyBidding)

		// ForSale domain routes (CORE)
		// NOTE: GET "", GET /:id moved to v1Browse (public browse group);
		// public search lives in the Search domain (GET /search/for-sale).
		// Seller-only endpoints (for_sale CRUD operations)
		forSaleSellerRoutes := v1.Group("/for-sale")
		{
			// ForSale creation: workspace gate first, then market authority is
			// checked inside the create transaction.
			forSaleSellerRoutes.POST("",
				middleware.RequireActiveAccount(db.Pgx()),
				middleware.RequireSellerIdentityMiddleware(deps.RoleChecker),
				deps.ForSaleHandler.CreateForSale,
			)
			// Canonical Private → Public transition. Seller-only; the server
			// decides the transition (the body carries no seller/recipient/
			// visibility input). Market authority + commerce restriction are
			// enforced inside the transaction.
			forSaleSellerRoutes.POST("/:id/publish",
				middleware.RequireActiveAccount(db.Pgx()),
				middleware.RequireSellerIdentityMiddleware(deps.RoleChecker),
				deps.ForSaleHandler.PublishForSale,
			)
			// Canonical Withdrawn → Active relist. Seller-only; the server
			// decides the transition (the body carries no seller/status
			// input). Market authority + commerce restriction are enforced
			// inside the transaction. Sold listings are never relistable.
			forSaleSellerRoutes.POST("/:id/relist",
				middleware.RequireActiveAccount(db.Pgx()),
				middleware.RequireSellerIdentityMiddleware(deps.RoleChecker),
				deps.ForSaleHandler.RelistForSale,
			)
			// ForSale owner mutations: workspace authority only. There is no
			// draft state to edit into, so this PUT only serves canonical
			// rejection paths (live immutability / dedicated lifecycle endpoints).
			forSaleSellerRoutes.PUT("/:id",
				middleware.RequireActiveAccount(db.Pgx()),
				middleware.RequireSellerIdentityMiddleware(deps.RoleChecker),
				deps.ForSaleHandler.UpdateForSale,
			)
			forSaleSellerRoutes.DELETE("/:id",
				middleware.RequireActiveAccount(db.Pgx()),
				middleware.RequireSellerIdentityMiddleware(deps.RoleChecker),
				deps.ForSaleHandler.DeleteForSale,
			)
		}

		productSellerRoutes := v1.Group("/products")
		{
			productSellerRoutes.GET("/:id/shipping",
				middleware.RequireActiveAccount(db.Pgx()),
				middleware.RequireSellerMiddleware(deps.RoleChecker),
				deps.ProductShippingHandler.GetProductShippingSetups,
			)
			productSellerRoutes.PUT("/:id/shipping",
				middleware.RequireActiveAccount(db.Pgx()),
				middleware.RequireSellerMiddleware(deps.RoleChecker),
				deps.ProductShippingHandler.SetProductShippingSetups,
			)
		}

		// ===== SHIPPING DOMAIN (CORE) =====
		// Shipping delivery options for buyers and sellers
		//
		// DESIGN PRINCIPLES:
		// - Buyer routes: Check availability for a product
		// - Seller routes: manage global options and the per-product selection
		//
		// CURRENT IMPLEMENTATION:
		// - GET /api/v1/shipping/options - Check delivery availability (buyer-facing)
		// - GET/PUT /api/v1/products/:id/shipping - Read/replace the product selection

		// Buyer-facing shipping routes (authenticated users)
		shippingRoutes := v1.Group("/shipping")
		{
			// Check delivery availability for a product
			// Query params: product_id (required), province_code (required), city_code (optional)
			// Returns: Available delivery options with rates
			shippingRoutes.GET("/options", deps.ShippingHandler.GetDeliveryOptions)

			// Flutter-compatible endpoint (POST with JSON body)
			// Request body: product_id (required), province_code (required), city_code (optional)
			// Returns: Available delivery options with rates
			shippingRoutes.POST("/check", deps.ShippingHandler.CheckDelivery)
		}

		// ===== FEDERATED SEARCH CONTRACT REALIGN PACK V1 =====
		// Search domain routes (CORE)
		// Federated search across content, users, for_sale items, auctions
		//
		// FEDERATED SEARCH STRATEGY:
		// - Each domain has its own search endpoint
		// - Search domain provides unified handlers that query domain-specific repositories
		// - No unified search backend abstraction - queries are federated
		//
		// SEARCH ENDPOINTS:
		// - GET /api/v1/search/posts - Search content/posts
		// - GET /api/v1/search/users - Search users/profiles
		// - GET /api/v1/search/auctions - Search auctions (PHASE 3.5)
		// - GET /api/v1/search/for-sale - Search for_sale items (canonical
		//   Search-domain authority, cursor keyset + promoted sidecar)
		// - GET /api/v1/search/history - Get search history
		// - POST /api/v1/search/history - Save search history
		// - DELETE /api/v1/search/history - Clear search history
		// - DELETE /api/v1/search/history/:id - Delete specific history item
		// NOTE: GET /search/posts, /search/users, /search/auctions, /search/for-sale moved to v1Browse (public browse group)
		// Search history management (authenticated — requires user context)
		searchRoutes := v1.Group("/search")
		{
			searchRoutes.GET("/history", deps.SearchHandler.GetSearchHistory)
			searchRoutes.POST("/history", deps.SearchHandler.AddSearchHistory)
			searchRoutes.DELETE("/history", deps.SearchHandler.ClearSearchHistory)      // Clear all
			searchRoutes.DELETE("/history/:id", deps.SearchHandler.DeleteSearchHistory) // Delete specific
		}

		// Chat domain routes (CORE)
		// All authenticated users can access chat
		chatRoutes := v1.Group("/chat")
		{
			// List all rooms for the authenticated user
			chatRoutes.GET("/rooms", deps.ChatHandler.ListRooms)

			// Server-authoritative unread total for the app-level chat badge.
			// The ONLY badge source; the client never sums a page of rooms.
			chatRoutes.GET("/unread-summary", deps.ChatHandler.GetUnreadSummary)

			// Get a single room by ID (canonical conversation-open read).
			// Uses the existing canonical room reader + participant authority.
			chatRoutes.GET("/rooms/:room_id", deps.ChatHandler.GetRoom)

			// Get or create a direct chat room with another user
			chatRoutes.POST("/direct/:user_id", middleware.RequireActiveAccount(db.Pgx()), deps.ChatHandler.GetOrCreateDirectRoom)

			// READ-ONLY resolution of an existing direct room by user id.
			// A missing room is a 404 — opening a conversation never
			// persists anything.
			chatRoutes.GET("/direct/:user_id", deps.ChatHandler.GetDirectRoom)

			// ATOMIC first-message path for a direct conversation addressed
			// by user id: the room (when absent) and the message commit as
			// ONE unit. This is the ONLY way a chat opened by user id
			// becomes persistent.
			chatRoutes.POST("/direct/:user_id/messages", middleware.RequireActiveAccount(db.Pgx()), deps.ChatHandler.SendDirectMessage)

			// Link order to chat (order↔chat commerce continuity)
			// Mutation: requires active account + email verification (PASS_6A / F2).
			chatRoutes.PUT("/rooms/:room_id/link-order", middleware.RequireActiveAccount(db.Pgx()), deps.ChatHandler.LinkOrderToChat)

			// Get room by order ID for resolution case review
			chatRoutes.GET("/rooms/by-order/:order_id", deps.ChatHandler.GetRoomByOrderID)

			// List messages in a room
			chatRoutes.GET("/rooms/:room_id/messages", deps.ChatHandler.ListMessages)

			// Send a message to a room
			chatRoutes.POST("/rooms/:room_id/messages", middleware.RequireActiveAccount(db.Pgx()), deps.ChatHandler.SendMessage)

			// Register a chat media upload (step 1 of register → upload → attach).
			// Returns a room-scoped presigned PUT URL plus the PENDING asset id the
			// message later references via media_asset_ids. Mutation: requires an
			// active account (same gate as sending the message itself).
			chatRoutes.POST("/rooms/:room_id/media", middleware.RequireActiveAccount(db.Pgx()), deps.ChatHandler.RegisterMedia)

			// Mark messages as read in a room
			// Mutation: requires active account + email verification (PASS_6A / F2).
			chatRoutes.POST("/rooms/:room_id/read", middleware.RequireActiveAccount(db.Pgx()), deps.ChatHandler.MarkAsRead)

			// Get unread message count for a room
			chatRoutes.GET("/rooms/:room_id/unread", deps.ChatHandler.GetUnreadCount)

			// ===== NEGOTIATION ROUTES (Chat-Owned) =====
			// Price negotiation endpoints scoped to chat rooms.
			// All business logic delegated to NegotiationService; chat handler provides room membership gating.
			chatRoutes.POST("/rooms/:room_id/negotiate", middleware.RequireActiveAccount(db.Pgx()), deps.ChatHandler.StartNegotiation)
			chatRoutes.POST("/rooms/:room_id/counter", middleware.RequireActiveAccount(db.Pgx()), deps.ChatHandler.SendCounterOffer)
			chatRoutes.POST("/rooms/:room_id/respond", middleware.RequireActiveAccount(db.Pgx()), deps.ChatHandler.RespondToNegotiation)
			chatRoutes.GET("/rooms/:room_id/negotiation", deps.ChatHandler.GetNegotiation)

			// ===== SHIPPING QUOTE ROUTES =====
			// Shipping quote endpoints for manual shipping quotes via chat
			// Used as fallback when for_sale lacks shipping coverage
			chatRoutes.POST("/:chat_id/shipping-quote", middleware.RequireActiveAccount(db.Pgx()), deps.ShippingQuoteHandler.CreateShippingQuote)
		}

		// Shipping quote direct routes (by ID)
		v1.GET("/shipping-quote/:quote_id", middleware.RequireActiveAccount(db.Pgx()), deps.ShippingQuoteHandler.GetShippingQuoteByID)

		// Seller domain routes (CORE)
		// Seller onboarding route (authenticated users who want to become sellers).
		// Gate: verified email + active account. Suspended/banned users cannot
		// onboard; unverified users still cannot onboard either.
		v1.POST("/seller/onboarding", middleware.RequireActiveAccount(db.Pgx()), deps.SellerHandler.Onboarding)

		// Seller store DATA (GET/PATCH /seller/profile): the user's own store
		// name/photo/tier. This is identity DATA, NOT Seller authority, so it is
		// reachable BEFORE activation — the registration wizard persists and
		// confirms store identity here. It grants no Seller capability and is
		// deliberately NOT gated by seller identity or market authority.
		v1.GET("/seller/profile", middleware.RequireActiveAccount(db.Pgx()), deps.SellerHandler.GetProfile)
		v1.PATCH("/seller/profile", middleware.RequireActiveAccount(db.Pgx()), deps.SellerHandler.UpdateProfile)

		// Subscription payment initiation (pre-seller: user has onboarded but
		// does not yet have seller authority). Gate: active account only.
		v1.POST("/seller/subscription/initiate", middleware.RequireActiveAccount(db.Pgx()), deps.SellerHandler.InitiateSubscriptionPayment)

		// Subscription config disclosure for the seller upgrade/onboarding flow.
		// This is authenticated-account scoped, not seller-authority scoped.
		v1.GET("/seller/subscription/config", middleware.RequireActiveAccount(db.Pgx()), deps.SellerHandler.GetSubscriptionConfig)

		// Canonical payment-method disclosure for the seller subscription flow
		// (PMF-02). Subscription-scoped sibling of GET /payments/methods: the
		// seller explicitly selects a method here, then sends its code to
		// /seller/subscription/initiate. The backend stays the sole fee authority.
		// Gate: active account only (the upgrade wizard renders this before
		// onboarding completes).
		v1.GET("/seller/subscription/payment-methods", middleware.RequireActiveAccount(db.Pgx()), deps.SellerHandler.GetSubscriptionPaymentMethods)

		// ===== SELLER MARKET AUTHORITY ROUTES =====
		// Require active subscription (RequireSellerMiddleware).
		// Expired sellers are rejected — these routes create new market obligations.
		//
		// SELLER_WORKSPACE_DOCTRINE: workspace/payout-prep routes are in a
		// separate group below that uses RequireSellerIdentityMiddleware instead.
		sellerRoutes := v1.Group("/seller")
		sellerRoutes.Use(middleware.RequireActiveAccount(db.Pgx()))
		sellerRoutes.Use(middleware.RequireSellerMiddleware(deps.RoleChecker))
		{
			// Seller subscription status (own metadata — market-scoped)
			sellerRoutes.GET("/subscription", deps.SellerHandler.GetSubscription)

			// Seller performance (market operation surface)
			sellerRoutes.GET("/performance", deps.SellerHandler.GetPerformance)

			// ===== SELLER SHIPPING MANAGEMENT (market configuration) =====
			// Shipping option management for sellers
			//
			// DESIGN PRINCIPLES:
			// - Sellers create and manage their shipping options
			// - Shipping options are linked to products for buyer visibility
			// - Coverage defines which provinces are served and at what rate
			//
			// SHIPPING OPTION — ONE-PACKAGE CONTRACT (Owner-locked business truth):
			// An option is always saved as ONE package: identity (name, transport
			// type, seller-private note) + destinations (provinces with all-in
			// shipping+packing rates, optional city qualifications). Bare options
			// without destinations cannot exist. Coverage CRUD endpoints are a
			// killed design and must not be reintroduced.
			// - POST   /api/v1/seller/shipping/options           - Create package
			// - GET    /api/v1/seller/shipping/options           - List options
			// - GET    /api/v1/seller/shipping/options/:id       - Get full package
			// - PUT    /api/v1/seller/shipping/options/:id       - Replace package
			// - PATCH  /api/v1/seller/shipping/options/:id/active - Retire/restore
			// - DELETE /api/v1/seller/shipping/options/:id       - Delete (guarded:
			//   refused while the option is linked to any listing)
			sellerRoutes.POST("/shipping/options", deps.SellerShippingHandler.CreateShippingSetup)
			sellerRoutes.GET("/shipping/options", deps.SellerShippingHandler.ListShippingSetups)
			sellerRoutes.GET("/shipping/options/:id", deps.SellerShippingHandler.GetShippingSetup)
			sellerRoutes.PUT("/shipping/options/:id", deps.SellerShippingHandler.UpdateShippingSetup)
			sellerRoutes.PATCH("/shipping/options/:id/active", deps.SellerShippingHandler.SetShippingSetupActive)
			sellerRoutes.DELETE("/shipping/options/:id", deps.SellerShippingHandler.DeleteShippingSetup)

		}

		// ===== SELLER WORKSPACE / PAYOUT-PREP ROUTES =====
		// SELLER_WORKSPACE_DOCTRINE: these routes require seller IDENTITY — the
		// user has activated at least once (owns a seller subscription, active or
		// expired). A user who has only saved store data (never paid) is NOT a
		// seller and is rejected here.
		// Expired subscription does NOT close access to earnings visibility or
		// bank account management for payout. KYC is deliberately NOT in this
		// group: it is user identity and lives on /verification below.
		//
		// Gate: RequireSellerIdentityMiddleware (account active + seller identity)
		// NOT gated by subscription status. Service-layer payout/trust guards remain.
		sellerWorkspaceRoutes := v1.Group("/seller")
		sellerWorkspaceRoutes.Use(middleware.RequireActiveAccount(db.Pgx()))
		sellerWorkspaceRoutes.Use(middleware.RequireSellerIdentityMiddleware(deps.RoleChecker))
		{
			// Earnings / balance visibility — survives subscription expiry.
			// Expired sellers earned balance is theirs; they must be able to see it.
			sellerWorkspaceRoutes.GET("/earnings", deps.SellerHandler.GetEarnings)

			// Riwayat Penghasilan — credited earnings per order (ledger-derived),
			// distinct from withdrawal history. Seller-only.
			sellerWorkspaceRoutes.GET("/earnings/history", deps.SellerHandler.GetEarningsHistory)
			sellerWorkspaceRoutes.GET("/earnings/history/:order_id", deps.SellerHandler.GetEarningDetail)

			// Seller Analytics — read projection over canonical Product View +
			// sale/auction data. Survives subscription expiry so historical
			// products and their views remain visible to the seller.
			sellerWorkspaceRoutes.GET("/analytics", deps.SellerHandler.GetAnalytics)

		}

		// ===== GLOBAL KYC / IDENTITY VERIFICATION (user-scoped) =====
		// KYC is USER identity, not seller identity. These routes must be
		// reachable by any active, email-verified user without a seller
		// profile or subscription. The transaction threshold and auction
		// enforcement have their own acceptance gates and are not applied here.
		//
		// Step 1: Request a presigned S3 PUT URL for a KYC document.
		// Step 2: PUT the file bytes to upload_url with matching Content-Type.
		// Step 3: Submit KYC with the storage_key values returned by Step 1.
		verificationRoutes := v1.Group("/verification")
		verificationRoutes.Use(middleware.RequireActiveAccount(db.Pgx()))
		{
			verificationRoutes.POST("/documents/upload-url", deps.VerificationHandler.RequestUploadURL)
			verificationRoutes.POST("/submit", deps.VerificationHandler.SubmitKYC)
			verificationRoutes.GET("/status", deps.VerificationHandler.GetStatus)
		}

		// Bank account domain routes (CORE)
		// Bank account management is a payout-prep surface. Owner decision
		// (OQ-P1A-01 RESOLVED): adding/editing bank accounts does NOT require
		// an active seller subscription. The route retains active-account
		// authentication plus resource ownership, bank validation, and the
		// applicable security/financial controls at the service layer.
		// Actor ID is always sourced from auth context, never from request body.
		bankAccountRoutes := v1.Group("/bank-accounts")
		bankAccountRoutes.Use(middleware.RequireActiveAccount(db.Pgx()))
		{
			bankAccountRoutes.POST("", deps.BankAccountHandler.CreateBankAccount)
			bankAccountRoutes.GET("", deps.BankAccountHandler.ListBankAccounts)
			bankAccountRoutes.GET("/:id", deps.BankAccountHandler.GetBankAccount)
			bankAccountRoutes.PATCH("/:id/default", deps.BankAccountHandler.SetDefaultBankAccount)
			bankAccountRoutes.DELETE("/:id", deps.BankAccountHandler.DeleteBankAccount)
		}

		// Address domain routes (CORE).
		// ONE account address book: CRUD plus explicit primary switch. There are
		// no shipping/sender roles. Active account gate applies to the whole book
		// so suspended/banned users cannot mutate structured addresses.
		addressRoutes := v1.Group("/addresses")
		addressRoutes.Use(middleware.RequireActiveAccount(db.Pgx()))
		{
			addressRoutes.POST("", deps.AddressHandler.CreateAddress)
			addressRoutes.GET("", deps.AddressHandler.ListAddresses)
			addressRoutes.GET("/primary", deps.AddressHandler.GetPrimary)
			addressRoutes.GET("/count", deps.AddressHandler.GetCount)
			addressRoutes.GET("/:id", deps.AddressHandler.GetAddress)
			addressRoutes.PUT("/:id", deps.AddressHandler.UpdateAddress)
			addressRoutes.DELETE("/:id", deps.AddressHandler.DeleteAddress)
			addressRoutes.POST("/:id/primary", deps.AddressHandler.SetPrimary)
		}

		// Geography domain routes (CANONICAL — ONE master read path).
		// Every consumer (address picker, seller shipping coverage, promotion
		// targeting) reads geographic reference data from here only. There is
		// intentionally no second geography endpoint.
		geographyRoutes := v1.Group("/geographies")
		{
			geographyRoutes.GET("/provinces", deps.GeographyHandler.ListProvinces)
			geographyRoutes.GET("/provinces/:code/regencies", deps.GeographyHandler.ListRegencies)
			geographyRoutes.GET("/regencies/:code/districts", deps.GeographyHandler.ListDistricts)
			geographyRoutes.GET("/districts/:code/villages", deps.GeographyHandler.ListVillages)
			geographyRoutes.GET("/villages/:code", deps.GeographyHandler.GetByCode)
		}

		// Withdraw domain routes (CORE)
		// PAYOUT AUTHORITY DOCTRINE: Payout authority is independent of seller
		// subscription authority. Owner decision (OQ-P1A-01 RESOLVED): adding
		// or editing bank accounts and requesting withdrawals do NOT require an
		// active seller subscription (nor a seller-subscription identity row).
		// Authenticated, active-account, KYC-approved, ledger-balance,
		// single-in-flight, and reviewed-bank-account guards still apply.
		withdrawRoutes := v1.Group("/withdraw")
		{
			// Request a withdrawal — PHASE 2D / TASK 43 canonical path.
			// Authority: finance.SELLER_PAYABLE ledger balance.
			// Books DR SELLER_PAYABLE / CR WITHDRAWAL_PENDING in the same
			// tx as the withdrawals row insert.
			withdrawRoutes.POST("",
				middleware.RequireActiveAccount(db.Pgx()),
				deps.WithdrawalHandlerUnified.RequestWithdraw,
			)

			// Withdrawal history — read-only finance visibility.
			// Historical finance records survive subscription expiry;
			// sellerID is sourced from auth context (no cross-seller leak).
			withdrawRoutes.GET("/history",
				middleware.RequireActiveAccount(db.Pgx()),
				deps.WithdrawalHandlerUnified.ListWithdrawals,
			)
		}

		// Discount domain routes (CORE)
		discountRoutes := v1.Group("/discounts")
		{
			// Public endpoints - authenticated users
			discountRoutes.GET("/code/:code", deps.DiscountHandler.GetDiscountByCode)
			discountRoutes.POST("/validate", deps.DiscountHandler.ValidateDiscount)
			discountRoutes.GET("/active", deps.DiscountHandler.ListActiveDiscounts)
			discountRoutes.GET("/seller/:sellerId", deps.DiscountHandler.GetDiscountsBySeller)

			// Seller-only endpoints (create/update own discounts)
			discountSellerRoutes := v1.Group("/discounts")
			discountSellerRoutes.Use(middleware.RequireActiveAccount(db.Pgx()))
			discountSellerRoutes.Use(middleware.RequireSellerMiddleware(deps.RoleChecker))
			discountSellerRoutes.POST("", deps.DiscountHandler.CreateDiscount)
			discountSellerRoutes.PUT("/:id", deps.DiscountHandler.UpdateDiscount)
			discountSellerRoutes.DELETE("/:id", deps.DiscountHandler.DeactivateDiscount)
		}

		// Admin routes - requires active account + admin role
		adminRoutes := v1.Group("/admin")
		adminRoutes.Use(middleware.RequireActiveAccount(db.Pgx()))
		adminRoutes.Use(middleware.RequireAdminMiddleware(deps.RoleChecker))
		{
			// Set user role (SLICE 5: MIGRATED to capability-based auth)
			// DUAL PROTECTION: RequireAdminMiddleware (existing) + RequireCapability (new)
			adminRoutes.PUT("/users/:id/role",
				middleware.RequireCapability("governance.role.assign"),
				deps.RoleHandler.SetRole)

			// Current admin identity (used by admin web on startup)
			adminRoutes.GET("/me", deps.AdminHandler.GetAdminMe)

			// ===== AUCTION ADMIN EMERGENCY CANCEL/OVERRIDE (PASS_5B) =====
			// Governance authority, not seller authority — cancels ANY seller's
			// auction (unreachable/abusive seller, trust-and-safety stop).
			// Never mutates money/escrow/order/refund state; see
			// AuctionService.AdminCancel for the safe/conflict state contract.
			adminRoutes.POST("/auctions/:id/cancel",
				middleware.RequireCapability("governance.auction.cancel"),
				deps.AdminAuctionHandler.CancelAuction)

			// CANONICAL ORDER RESOLUTION — admin review is a stage of the SAME
			// Resolution Case. One decision authority; no separate refund
			// execution route.
			adminRoutes.GET("/resolution-cases",
				middleware.RequireCapability("finance.resolution.manage"),
				deps.AdminResolutionHandler.List)
			adminRoutes.GET("/resolution-cases/:id",
				middleware.RequireCapability("finance.resolution.manage"),
				deps.AdminResolutionHandler.Detail)
			adminRoutes.POST("/resolution-cases/:id/decision",
				middleware.RequireCapability("finance.resolution.manage"),
				deps.AdminResolutionHandler.Decide)
			adminRoutes.POST("/resolution-cases/:id/retry-settlement",
				middleware.RequireCapability("finance.resolution.manage"),
				deps.AdminResolutionHandler.RetrySettlement)

			// Order management routes - admin only (read-only)
			// RBAC IMPLEMENTATION: Added order.read capability
			adminRoutes.GET("/orders",
				middleware.RequireCapability("order.read"),
				deps.AdminOrderHandler.ListOrders) // List all orders
			adminRoutes.GET("/orders/:id",
				middleware.RequireCapability("order.read"),
				deps.AdminOrderHandler.GetOrderDetail) // Get order details
			adminRoutes.GET("/orders/:id/timeline",
				middleware.RequireCapability("order.read"),
				deps.AdminOrderHandler.GetOrderTimeline) // Get order timeline

			// ===== USER VERIFICATION REVIEW (Phase 2) =====
			// Review queue + transition handlers. Capability gate:
			// seller.verification.review. Reject and request-resubmission
			// require a reason in the body (mandatory per doctrine).
			adminRoutes.GET("/user-verifications/pending",
				middleware.RequireCapability("seller.verification.review"),
				deps.AdminVerificationHandler.ListPending)
			adminRoutes.GET("/user-verifications/:user_id",
				middleware.RequireCapability("seller.verification.review"),
				deps.AdminVerificationHandler.GetDetail)
			adminRoutes.POST("/user-verifications/:user_id/approve",
				middleware.RequireCapability("seller.verification.review"),
				deps.AdminVerificationHandler.Approve)
			adminRoutes.POST("/user-verifications/:user_id/reject",
				middleware.RequireCapability("seller.verification.review"),
				deps.AdminVerificationHandler.Reject)
			adminRoutes.POST("/user-verifications/:user_id/request-resubmission",
				middleware.RequireCapability("seller.verification.review"),
				deps.AdminVerificationHandler.RequestResubmission)
			adminRoutes.POST("/user-verifications/:user_id/suspend",
				middleware.RequireCapability("seller.verification.review"),
				deps.AdminVerificationHandler.Suspend)
			adminRoutes.POST("/user-verifications/:user_id/revoke",
				middleware.RequireCapability("seller.verification.review"),
				deps.AdminVerificationHandler.Revoke)
			adminRoutes.POST("/user-verifications/:user_id/investigate",
				middleware.RequireCapability("seller.verification.review"),
				deps.AdminVerificationHandler.Investigate)
			adminRoutes.POST("/user-verifications/:user_id/restore",
				middleware.RequireCapability("seller.verification.review"),
				deps.AdminVerificationHandler.Restore)
			// Bank-account review queue (manual KYC-name vs holder-name review).
			// Bank-account status is owned by bank_accounts; approving requires
			// the user's KYC to be approved and forbids self-review.
			adminRoutes.GET("/bank-accounts/pending",
				middleware.RequireCapability("seller.verification.review"),
				deps.AdminBankAccountHandler.ListPending)
			adminRoutes.POST("/user-verifications/:user_id/bank-accounts/:bank_account_id/approve",
				middleware.RequireCapability("seller.verification.review"),
				deps.AdminBankAccountHandler.Approve)
			adminRoutes.POST("/user-verifications/:user_id/bank-accounts/:bank_account_id/reject",
				middleware.RequireCapability("seller.verification.review"),
				deps.AdminBankAccountHandler.Reject)
			// Short-lived presigned GET URL for a KYC document (5 min TTL).
			// Useful when the URL embedded in GetDetail has expired.
			adminRoutes.GET("/user-verifications/:user_id/documents/:document_id/view-url",
				middleware.RequireCapability("seller.verification.review"),
				deps.AdminVerificationHandler.GetDocumentViewURL)

			// ===== CANONICAL GOVERNANCE ADMIN ROUTES (SLICE 6) =====
			// Admin governance workflow: View Cases → Create Decision → Observe Enforcement.
			// Uses canonical Case/Decision/Enforcement runtime only.
			// Capability: moderation.case.read for reads, moderation.case.resolve for decisions.
			governanceRoutes := adminRoutes.Group("/governance")
			{
				// Case list — all Cases (open/resolved), filterable by status
				governanceRoutes.GET("/cases",
					middleware.RequireCapability("moderation.case.read"),
					deps.GovernanceAdminHandler.ListCases)

				// Case detail — Case + related Reports + Decisions + Enforcement
				governanceRoutes.GET("/cases/:id",
					middleware.RequireCapability("moderation.case.read"),
					deps.GovernanceAdminHandler.GetCase)

				// Case audit — governance audit trail for a Case
				governanceRoutes.GET("/cases/:id/audit",
					middleware.RequireCapability("moderation.case.read"),
					deps.GovernanceAdminHandler.GetCaseAudit)

				// Create Decision — immutable Decision + atomic Enforcement + Outbox
				governanceRoutes.POST("/cases/:id/decisions",
					middleware.RequireCapability("moderation.case.resolve"),
					deps.GovernanceAdminHandler.CreateDecision)

				// Decision detail — immutable Decision info + Enforcement
				governanceRoutes.GET("/decisions/:id",
					middleware.RequireCapability("moderation.case.read"),
					deps.GovernanceAdminHandler.GetDecision)

				// Enforcement status — lifecycle per Decision
				governanceRoutes.GET("/decisions/:id/enforcement",
					middleware.RequireCapability("moderation.case.read"),
					deps.GovernanceAdminHandler.GetEnforcement)
			}

			// PURGED: PROMOTION EXTERNAL REVIEW — External Advertisement is
			// no longer a review authority. Campaign review (promotion.contract.review)
			// is the single authority; the old product tables are read-only archive.

			// PURGED: PROMOTION PACKAGES ADMIN — Promotion Package is forbidden (§28). All CRUD disabled (410).
			// Legacy package table dropped by 000079. Admin package management no longer exists.

			// PURGED: PROMOTION CAMPAIGNS ADMIN — legacy instance campaigns removed (000079).

			// ===== PROMOTION CONTRACT MONITORING (READ-ONLY) =====
			// Canonical contract visibility for Admin operations. These routes are
			// GET-only projections over promotion_contracts, QVI, tickets, events
			// and the immutable ledger. They expose no lifecycle or financial
			// action and reuse the existing read-only finance capability.
			adminRoutes.GET("/promotions/contracts",
				middleware.RequireCapability("finance.withdraw.read"),
				deps.PromotionMonitoringHandler.ListContracts)
			adminRoutes.GET("/promotions/contracts/:id",
				middleware.RequireCapability("finance.withdraw.read"),
				deps.PromotionMonitoringHandler.GetContract)
			// Admin STOP — terminates a running (or paused) contract on the
			// platform's behalf and releases its allocation exactly once.
			// A separate capability from creative review: stopping a live
			// campaign is a distinct authority.
			adminRoutes.POST("/promotions/contracts/:id/stop",
				middleware.RequireCapability("promotion.contract.stop"),
				deps.PromotionContractHandler.AdminStopContract)
			// ===== PROMOTION CAMPAIGN REVIEW (WRITE) =====
			// Approval is the ONLY producer of the funding snapshot. Rejection is
			// terminal and moves no money. Both require the review capability.
			adminRoutes.GET("/promotions/reviews",
				middleware.RequireCapability("promotion.contract.review"),
				deps.PromotionContractHandler.ListReviews)
			adminRoutes.GET("/promotions/contracts/:id/review-history",
				middleware.RequireCapability("promotion.contract.review"),
				deps.PromotionContractHandler.GetReviewHistory)
			adminRoutes.POST("/promotions/contracts/:id/approve",
				middleware.RequireCapability("promotion.contract.review"),
				deps.PromotionContractHandler.ApproveContract)
			adminRoutes.POST("/promotions/contracts/:id/reject",
				middleware.RequireCapability("promotion.contract.review"),
				deps.PromotionContractHandler.RejectContract)
			adminRoutes.POST("/promotions/contracts/:id/creative/invalidate",
				middleware.RequireCapability("promotion.contract.review"),
				deps.PromotionContractHandler.InvalidateCreative)
			adminRoutes.POST("/promotions/contracts/:id/creative/restore",
				middleware.RequireCapability("promotion.contract.review"),
				deps.PromotionContractHandler.RestoreCreative)

			// ========================================================================
			// ADMIN / OPERABILITY HARDENING PACK V1
			// ========================================================================

			// ===== ADMIN DASHBOARD & USER MANAGEMENT =====
			// AdminHandler routes - complete admin operability
			// RBAC IMPLEMENTATION: Added governance.dashboard.view and governance.user.read
			adminRoutes.GET("/dashboard",
				middleware.RequireCapability("governance.dashboard.view"),
				deps.AdminHandler.GetDashboard) // Platform metrics
			adminRoutes.GET("/users",
				middleware.RequireCapability("governance.user.read"),
				deps.AdminHandler.ListUsers) // User listing with filters
			adminRoutes.GET("/users/:id",
				middleware.RequireCapability("governance.user.read"),
				deps.AdminHandler.GetUserDetails) // User details
			adminRoutes.POST("/users/:id/suspend",
				middleware.RequireCapability("governance.user.suspend"),
				deps.AdminHandler.SuspendUser) // Suspend user
			adminRoutes.POST("/users/:id/activate",
				middleware.RequireCapability("governance.user.activate"),
				deps.AdminHandler.ActivateUser) // Activate suspended user (cannot revive banned)
			adminRoutes.POST("/users/:id/ban",
				middleware.RequireCapability("governance.user.ban"),
				deps.AdminHandler.BanUser) // Ban user
			adminRoutes.POST("/users/:id/unban",
				middleware.RequireCapability("governance.user.unban"),
				deps.AdminHandler.UnbanUser) // Unban user (explicit ban reversal)
			adminRoutes.GET("/audit-logs",
				middleware.RequireCapability("governance.audit.read"),
				deps.AdminHandler.GetAuditLogs) // Audit logs

			// ===== CAPABILITY MANAGEMENT (Admin) =====
			// CapabilityHandler routes - manage user capabilities
			// RBAC IMPLEMENTATION: All endpoints require governance.capability.assign
			adminRoutes.GET("/capabilities",
				middleware.RequireCapability("governance.capability.assign"),
				deps.CapabilityHandler.ListCapabilities) // List all available capabilities
			adminRoutes.GET("/users/:id/capabilities",
				middleware.RequireCapability("governance.capability.assign"),
				deps.CapabilityHandler.GetUserCapabilities) // Get user's capabilities
			adminRoutes.POST("/users/:id/capabilities",
				middleware.RequireCapability("governance.capability.assign"),
				deps.CapabilityHandler.AssignCapability) // Assign capability to user
			adminRoutes.DELETE("/users/:id/capabilities/:cap",
				middleware.RequireCapability("governance.capability.assign"),
				deps.CapabilityHandler.RevokeCapability) // Revoke capability from user

			adminRoutes.GET("/sla/metrics",
				middleware.RequireCapability("governance.dashboard.view"),
				deps.AdminHandler.GetSLAMetrics) // SLA metrics for support

			// ===== O4: NOTIFICATION DELIVERY MONITORING =====
			adminRoutes.GET("/notifications/failed-deliveries",
				middleware.RequireCapability("governance.dashboard.view"),
				deps.AdminHandler.GetFailedDeliveries) // Failed notification delivery log
			adminRoutes.GET("/notifications/push-failures",
				middleware.RequireCapability("governance.dashboard.view"),
				deps.AdminHandler.GetPushFailures) // Terminal per-token push failures
			adminRoutes.POST("/notifications/push-failures/:id/replay",
				middleware.RequireCapability("governance.notification.replay"),
				deps.AdminHandler.ReplayPushFailure) // Authorized manual per-token replay

			// ===== PHASE 2C.1: ADMIN WORK INBOX =====
			// Canonical Admin Work Inbox scoped to the authenticated admin
			// (recipient_id = self, audience = admin_work). No new capability:
			// the group already requires admin authority, and each work-item
			// detail route keeps its own domain capability.
			adminRoutes.GET("/notifications",
				middleware.RequireCapability("governance.dashboard.view"),
				deps.NotificationHandler.GetAdminNotifications) // Scoped admin_work inbox page
			adminRoutes.GET("/notifications/unread-count",
				middleware.RequireCapability("governance.dashboard.view"),
				deps.NotificationHandler.GetAdminUnreadCount) // Scoped admin_work unread count
			adminRoutes.POST("/notifications/read-all",
				middleware.RequireCapability("governance.dashboard.view"),
				deps.NotificationHandler.MarkAllAdminAsRead) // Mark scoped admin_work rows read

			// ===== STEP 7F: OUTBOX DEAD-LETTER REPLAY =====
			adminRoutes.GET("/outbox/dead-letters",
				middleware.RequireCapability("governance.outbox.replay"),
				deps.AdminHandler.GetOutboxDeadLetters) // Terminal outbox events (payload excluded)
			adminRoutes.POST("/outbox/dead-letters/:id/replay",
				middleware.RequireCapability("governance.outbox.replay"),
				deps.AdminHandler.ReplayOutboxDeadLetter) // Return one dead-letter event to the canonical worker

			// ===== APPEALS SYSTEM (Admin) =====
			// AppealHandler admin routes - moderation appeal review
			// PASS_13B: appeal content is escalation/governance content and requires
			// its own trust boundary — moderation.case.read (generic case reading)
			// no longer implies appeal read access. See moderation.appeal.read.
			adminRoutes.GET("/appeals",
				middleware.RequireCapability("moderation.appeal.read"),
				deps.AppealHandler.AdminListAppeals) // List all appeals (filter status=pending for the pending queue)
			adminRoutes.GET("/appeals/:id",
				middleware.RequireCapability("moderation.appeal.read"),
				deps.AppealHandler.AdminGetAppeal) // W1-B2: Get appeal with original case context
			// SLICE 7: MIGRATED to capability-based auth with moderation.appeal.review
			// DUAL PROTECTION: RequireAdminMiddleware (existing) + RequireCapability (new)
			adminRoutes.PUT("/appeals/:id/review",
				middleware.RequireCapability("moderation.appeal.review"),
				deps.AppealHandler.AdminReviewAppeal) // Review/appeal decision

			// ===== WARNINGS SYSTEM (Admin) =====
			// WarningHandler admin routes - list and revoke warnings
			adminRoutes.GET("/warnings",
				middleware.RequireCapability("moderation.case.read"),
				deps.WarningHandler.AdminListWarnings) // List all warnings
			adminRoutes.DELETE("/warnings/:id/revoke",
				middleware.RequireCapability("moderation.case.resolve"),
				deps.WarningHandler.AdminRevokeWarning) // Revoke warning

			// ===== SUPPORT SYSTEM (Admin) =====
			// SupportHandler admin routes - support ticket management
			// RBAC IMPLEMENTATION: Added support.ticket.read for viewing tickets
			adminRoutes.GET("/support/tickets",
				middleware.RequireCapability("support.ticket.read"),
				deps.SupportHandler.ListAllTickets) // List all tickets
			adminRoutes.GET("/support/tickets/:id",
				middleware.RequireCapability("support.ticket.read"),
				deps.SupportHandler.AdminGetTicket) // Get ticket details
			adminRoutes.PUT("/support/tickets/:id/claim",
				middleware.RequireCapability("support.ticket.claim"),
				deps.SupportHandler.ClaimTicket) // Claim ticket
			adminRoutes.PUT("/support/tickets/:id/resolve",
				middleware.RequireCapability("support.ticket.resolve"),
				deps.SupportHandler.ResolveTicket) // Resolve ticket
			adminRoutes.PUT("/support/tickets/:id/reopen",
				middleware.RequireCapability("support.ticket.resolve"),
				deps.SupportHandler.AdminReopenTicket) // Reopen a resolved ticket
			adminRoutes.PUT("/support/tickets/:id/close",
				middleware.RequireCapability("support.ticket.resolve"),
				deps.SupportHandler.CloseTicket) // Close ticket
			adminRoutes.PUT("/support/tickets/:id/priority",
				middleware.RequireCapability("support.ticket.resolve"),
				deps.SupportHandler.UpdateTicketPriority) // Update priority
			adminRoutes.PUT("/support/tickets/:id/category",
				middleware.RequireCapability("support.ticket.resolve"),
				deps.SupportHandler.UpdateTicketCategory) // Update category
			adminRoutes.PUT("/support/tickets/:id/waiting",
				middleware.RequireCapability("support.ticket.resolve"),
				deps.SupportHandler.SetWaitingForUser) // Set waiting for user
			adminRoutes.GET("/support/statistics",
				middleware.RequireCapability("support.admin.read"),
				deps.SupportHandler.GetStatistics) // Support statistics
			adminRoutes.POST("/support/tickets/:id/messages",
				middleware.RequireCapability("support.ticket.respond"),
				deps.SupportHandler.SendMessage) // Send message to ticket
			adminRoutes.GET("/support/tickets/:id/messages",
				middleware.RequireCapability("support.ticket.read"),
				deps.SupportHandler.AdminListMessages) // List ticket messages
			// Legacy ticket→dispute escalation is removed. Order problems must
			// enter the one canonical Resolution Case path.

			// ===== SUPPORT RESPONSE TEMPLATES (backend authority) =====
			// Greeting + quick-reply templates are operational agent content.
			// Read with ticket.read; authoring requires the responder capability.
			adminRoutes.GET("/support/templates",
				middleware.RequireCapability("support.ticket.read"),
				deps.SupportHandler.ListTemplates) // List greeting + quick-reply templates
			adminRoutes.POST("/support/greeting-templates",
				middleware.RequireCapability("support.ticket.respond"),
				deps.SupportHandler.CreateGreetingTemplate)
			adminRoutes.PUT("/support/greeting-templates/:id",
				middleware.RequireCapability("support.ticket.respond"),
				deps.SupportHandler.UpdateGreetingTemplate)
			adminRoutes.DELETE("/support/greeting-templates/:id",
				middleware.RequireCapability("support.ticket.respond"),
				deps.SupportHandler.DeleteGreetingTemplate)
			adminRoutes.POST("/support/quick-replies",
				middleware.RequireCapability("support.ticket.respond"),
				deps.SupportHandler.CreateQuickReply)
			adminRoutes.PUT("/support/quick-replies/:id",
				middleware.RequireCapability("support.ticket.respond"),
				deps.SupportHandler.UpdateQuickReply)
			adminRoutes.DELETE("/support/quick-replies/:id",
				middleware.RequireCapability("support.ticket.respond"),
				deps.SupportHandler.DeleteQuickReply)

			// ===== ADMIN BLOCK VISIBILITY (Operational) =====
			// Admin visibility into block relationships for abuse investigation
			// RBAC IMPLEMENTATION: Using governance.user.read for viewing user blocks
			adminRoutes.GET("/users/:id/blocks",
				middleware.RequireCapability("governance.user.read"),
				deps.FollowHandler.GetAdminUserBlockedUsers) // View user's blocked list

			// ===== ADMIN PAYOUT OPERATIONS (Payout Hardening Batch #1) =====
			// Admin endpoints for payout withdrawal management
			// These endpoints provide operational control over the payout lifecycle
			//
			// List withdrawals with filtering
			// GET /api/v1/admin/payouts/withdrawals?page=1&page_size=20&status=REQUESTED
			// RBAC IMPLEMENTATION: Added finance.withdraw.read for viewing withdrawals
			adminRoutes.GET("/payouts/withdrawals",
				middleware.RequireCapability("finance.withdraw.read"),
				deps.AdminPayoutHandler.ListWithdrawals)

			// Get withdrawal details
			// GET /api/v1/admin/payouts/withdrawals/:id
			// RBAC IMPLEMENTATION: Added finance.withdraw.read for viewing withdrawal details
			adminRoutes.GET("/payouts/withdrawals/:id",
				middleware.RequireCapability("finance.withdraw.read"),
				deps.AdminPayoutHandler.GetWithdrawalDetails)

			// Approve withdrawal (REQUESTED -> PROCESSING)
			// POST /api/v1/admin/payouts/withdrawals/:id/approve
			// SLICE 3: MIGRATED to capability-based auth with finance.withdraw.review
			// DUAL PROTECTION: RequireAdminMiddleware (existing) + RequireCapability (new)
			adminRoutes.POST("/payouts/withdrawals/:id/approve",
				middleware.RequireCapability("finance.withdraw.review"),
				deps.AdminPayoutHandler.ApproveWithdrawal)

			// Explicit Midtrans Iris approval (AWAITING_APPROVAL -> SUBMITTED).
			// POST /api/v1/admin/payouts/withdrawals/:id/approve-iris
			// OTP is optional and supplied by the operator. This never refunds
			// on failure/ambiguity.
			adminRoutes.POST("/payouts/withdrawals/:id/approve-iris",
				middleware.RequireCapability("finance.withdraw.review"),
				deps.AdminPayoutHandler.ApproveIrisPayout)

			// Reject withdrawal (REQUESTED -> FAILED, funds returned to seller)
			// POST /api/v1/admin/payouts/withdrawals/:id/reject
			// SLICE 3: MIGRATED to capability-based auth with finance.withdraw.review
			// DUAL PROTECTION: RequireAdminMiddleware (existing) + RequireCapability (new)
			adminRoutes.POST("/payouts/withdrawals/:id/reject",
				middleware.RequireCapability("finance.withdraw.review"),
				deps.AdminPayoutHandler.RejectWithdrawal)

			// Mark withdrawal as processed (PROCESSING -> SETTLED, manual completion)
			// POST /api/v1/admin/payouts/withdrawals/:id/mark-processed
			// SLICE 3: MIGRATED to capability-based auth with finance.withdraw.review
			// DUAL PROTECTION: RequireAdminMiddleware (existing) + RequireCapability (new)
			// CRITICAL: Cannot be used if withdrawal has external_reference_id set (gateway submitted)
			adminRoutes.POST("/payouts/withdrawals/:id/mark-processed",
				middleware.RequireCapability("finance.withdraw.review"),
				deps.AdminPayoutHandler.MarkWithdrawalProcessed)

			// Operator recovery for withdrawals the automated lifecycle can no
			// longer advance: ambiguous submission (SUBMISSION_UNCERTAIN) or a
			// retry-exhausted failure (FAILED_RETRYABLE).
			// POST /api/v1/admin/payouts/withdrawals/:id/recover
			// action=refund|retry|attach_reference|verify_provider.
			// Ambiguous submissions MUST use verify_provider, which queries the
			// provider and applies the matching canonical transition; a blind
			// refund is not permitted.
			adminRoutes.POST("/payouts/withdrawals/:id/recover",
				middleware.RequireCapability("finance.withdraw.review"),
				deps.AdminPayoutHandler.RecoverWithdrawal)

			// ===== PAYOUT OPS HARDENING: FINANCE CANONICAL VISIBILITY =====
			// Read-only canonical ledger and verifier endpoints.
			// Protected by RequireAdminMiddleware + finance.withdraw.read capability.
			// NO mutations from any of these endpoints.

			// Canonical ledger export
			// GET /api/v1/admin/finance/ledger?from=&to=&reference_type=&limit=&offset=
			adminRoutes.GET("/finance/ledger",
				middleware.RequireCapability("finance.withdraw.read"),
				deps.AdminFinanceHandler.ListLedger)

			// Invariant verifier (forensic by default, ?mode=strict to escalate all findings)
			// POST /api/v1/admin/finance/verify?mode=forensic|strict
			adminRoutes.POST("/finance/verify",
				middleware.RequireCapability("finance.withdraw.read"),
				deps.AdminFinanceHandler.RunVerifier)

			// ===== PASS_18Z: FINANCE/RECONCILIATION SUMMARY (read-only) =====
			// GET /api/v1/admin/finance/summary
			// Aggregates existing ledger/alert/reconciliation data for
			// owner/admin visibility. Introduces no new accounting model —
			// see AdminFinanceHandler.GetSummary doc comment. Reuses
			// finance.withdraw.read (same capability as the sibling
			// ledger/verifier/reconciliation endpoints above); no more
			// specific "finance.summary.view" capability exists yet.
			adminRoutes.GET("/finance/summary",
				middleware.RequireCapability("finance.withdraw.read"),
				deps.AdminFinanceHandler.GetSummary)

			// Payout pilot whitelist audit history (read-only, append-only log)
			// GET /api/v1/admin/payouts/whitelist/audit?seller_id=<uuid>&limit=50&cursor=<opaque>
			// Read-only payout whitelist audit access uses its own capability,
			// deliberately separate from finance.withdraw.read.
			adminRoutes.GET("/payouts/whitelist/audit",
				middleware.RequireCapability(string(capability.CapFinancePayoutWhitelistAuditRead)),
				deps.AdminPayoutHandler.ListWhitelistAudit)

			// Dev-only: mock webhook test + signature generator for sandbox payout completion proof.
			// POST /api/v1/admin/payouts/webhooks/test  — inject SUCCESS/FAILED callback without signature
			// POST /api/v1/admin/payouts/webhooks/sign  — generate HMAC signature for real webhook testing
			// NOT mounted in production (cfg.IsDevelopment() guard).
			if cfg.IsDevelopment() {
				adminRoutes.POST("/payouts/webhooks/test",
					middleware.RequireCapability("finance.withdraw.review"),
					deps.PayoutWebhookHandler.MockWebhookTestHandler)
				adminRoutes.POST("/payouts/webhooks/sign",
					middleware.RequireCapability("finance.withdraw.review"),
					deps.PayoutWebhookHandler.GenerateTestSignature)

				// Dev-only projection worker control — BATCH F3 smoke test surface.
				// GET  /api/v1/admin/projection/status   — lag + row counts
				// POST /api/v1/admin/projection/rebuild  — full RebuildAll (slow, idempotent)
				// POST /api/v1/admin/projection/process  — one incremental batch
				adminRoutes.GET("/projection/status",
					middleware.RequireCapability("order.read"),
					deps.ProjectionAdminHandler.GetStatus)
				adminRoutes.POST("/projection/rebuild",
					middleware.RequireCapability("order.read"),
					deps.ProjectionAdminHandler.Rebuild)
				adminRoutes.POST("/projection/process",
					middleware.RequireCapability("order.read"),
					deps.ProjectionAdminHandler.Process)
			}

			// ===== MANAGEMENT PRE-FIX M1: PLATFORM CONFIG =====
			// Platform configuration management with capability-based authority
			//
			// List all configs (GET /api/v1/admin/config)
			// MANAGEMENT PRE-FIX M1: DUAL PROTECTION - RequireAdminMiddleware + RequireCapability
			adminRoutes.GET("/config",
				middleware.RequireCapability("config.view"),
				deps.PlatformConfigHandler.GetAllConfigs)

			// Get single config (GET /api/v1/admin/config/:key)
			// MANAGEMENT PRE-FIX M1: DUAL PROTECTION - RequireAdminMiddleware + RequireCapability
			adminRoutes.GET("/config/:key",
				middleware.RequireCapability("config.view"),
				deps.PlatformConfigHandler.GetConfig)

			// Update config (PUT /api/v1/admin/config/:key)
			// MANAGEMENT PRE-FIX M1: DUAL PROTECTION - RequireAdminMiddleware + RequireCapability
			// + Audit logging in handler for all mutations
			// STEP 2: Split capabilities - accepts either config.update.general or config.update.financial
			// Handler enforces specific capability based on config key type.
			// Canonical middleware.RequireAnyCapability: 401 with no actor,
			// 403 when none of the capabilities is held — never a role fallback.
			adminRoutes.PUT("/config/:key",
				middleware.RequireAnyCapability("config.update.general", "config.update.financial"),
				deps.PlatformConfigHandler.UpdateConfig)

			// ===== SELLER SUBSCRIPTION CONFIG - Admin singleton read/update =====
			// GET  /api/v1/admin/seller-subscription-config  — read active config row
			// PUT  /api/v1/admin/seller-subscription-config  — update active config row (financial capability)
			// DUAL PROTECTION: RequireAdminMiddleware (group) + RequireCapability (per route)
			adminRoutes.GET("/seller-subscription-config",
				middleware.RequireCapability("config.view"),
				deps.AdminSubscriptionConfigHandler.GetConfig)
			adminRoutes.PUT("/seller-subscription-config",
				middleware.RequireCapability("config.update.financial"),
				deps.AdminSubscriptionConfigHandler.UpdateConfig)

			// ===== PASS_18W: PAYMENT METHOD FEE CONFIG - Admin governance =====
			// GET  /api/v1/admin/payment-methods              — list all methods (enabled+disabled)
			// GET  /api/v1/admin/payment-methods/:code         — get one method's full config
			// PUT  /api/v1/admin/payment-methods/:code         — edit fee formula/enabled/channels/etc
			// POST /api/v1/admin/payment-methods/:code/preview — simulate fee for a sample base amount
			// DUAL PROTECTION: RequireAdminMiddleware (group) + RequireCapability (per route)
			// SAFETY: only ever writes payment_methods; never touches existing
			// orders/payments — see AdminPaymentMethodHandler package doc comment.
			adminRoutes.GET("/payment-methods",
				middleware.RequireCapability("finance.payment_method.view"),
				deps.AdminPaymentMethodHandler.ListMethods)
			adminRoutes.GET("/payment-methods/:code",
				middleware.RequireCapability("finance.payment_method.view"),
				deps.AdminPaymentMethodHandler.GetMethod)
			adminRoutes.PUT("/payment-methods/:code",
				middleware.RequireCapability("finance.payment_method.manage"),
				deps.AdminPaymentMethodHandler.UpdateMethod)
			adminRoutes.POST("/payment-methods/:code/preview",
				middleware.RequireCapability("finance.payment_method.view"),
				deps.AdminPaymentMethodHandler.PreviewFee)

			// ===== SELLER SUBSCRIPTION RECOVERY - Manual webhook-miss remediation =====
			// POST /api/v1/admin/seller-subscriptions/recover/:payment_id
			// Recovers a settled subscription payment that has no seller_subscriptions row.
			// DUAL PROTECTION: RequireAdminMiddleware (group) + RequireCapability (per route)
			adminRoutes.POST("/seller-subscriptions/recover/:payment_id",
				middleware.RequireCapability("seller.subscription.recover"),
				deps.AdminSubscriptionRecoveryHandler.Recover)

			// ===== ALERT SYSTEM V1 - Anomaly Detection and Alerting =====
			// Alert system endpoints for managing system alerts
			//
			// List alerts with filtering (GET /api/v1/admin/alerts)
			// SLICE 1: DUAL PROTECTION - RequireAdminMiddleware + RequireCapability
			adminRoutes.GET("/alerts-v1",
				middleware.RequireCapability("governance.alert.read"),
				deps.AdminAlertHandler.ListAlerts) // List all alerts with filters

			// Get alert details (GET /api/v1/admin/alerts/:id)
			// SLICE 1: DUAL PROTECTION - RequireAdminMiddleware + RequireCapability
			adminRoutes.GET("/alerts-v1/:id",
				middleware.RequireCapability("governance.alert.read"),
				deps.AdminAlertHandler.GetAlertDetail) // Get alert details

			// Get alert statistics (GET /api/v1/admin/alerts/stats)
			// SLICE 1: DUAL PROTECTION - RequireAdminMiddleware + RequireCapability
			adminRoutes.GET("/alerts-v1/stats",
				middleware.RequireCapability("governance.alert.read"),
				deps.AdminAlertHandler.GetAlertStats) // Alert statistics summary

			// Acknowledge alert (POST /api/v1/admin/alerts/:id/acknowledge)
			// SLICE 1: DUAL PROTECTION - RequireAdminMiddleware + RequireCapability
			adminRoutes.POST("/alerts-v1/:id/acknowledge",
				middleware.RequireCapability("governance.alert.resolve"),
				deps.AdminAlertHandler.AcknowledgeAlert) // Mark alert as acknowledged

			// Resolve alert (POST /api/v1/admin/alerts/:id/resolve)
			// SLICE 1: DUAL PROTECTION - RequireAdminMiddleware + RequireCapability
			adminRoutes.POST("/alerts-v1/:id/resolve",
				middleware.RequireCapability("governance.alert.resolve"),
				deps.AdminAlertHandler.ResolveAlert) // Mark alert as resolved

			// Mark as false positive (POST /api/v1/admin/alerts/:id/false-positive)
			// SLICE 1: DUAL PROTECTION - RequireAdminMiddleware + RequireCapability
			adminRoutes.POST("/alerts-v1/:id/false-positive",
				middleware.RequireCapability("governance.alert.resolve"),
				deps.AdminAlertHandler.MarkAsFalsePositive) // Mark alert as false positive

			// Cleanup old alerts (POST /api/v1/admin/alerts/cleanup)
			// SLICE 1: DUAL PROTECTION - RequireAdminMiddleware + RequireCapability
			adminRoutes.POST("/alerts-v1/cleanup",
				middleware.RequireCapability("governance.alert.resolve"),
				deps.AdminAlertHandler.CleanupOldAlerts) // Cleanup old resolved alerts

			// ===== RECONCILIATION VISIBILITY - Read-only result history (PASS_9B) =====
			// Reconciliation is verification-only (RUNTIME-INVARIANTS §7.1, ADR-002).
			// These routes are strictly GET — no mutation, no repair. Reuses
			// finance.withdraw.read, the existing capability already gating the
			// sibling read-only ledger/verifier finance-visibility endpoints below.
			adminRoutes.GET("/reconciliation",
				middleware.RequireCapability("finance.withdraw.read"),
				deps.AdminReconciliationHandler.ListReconciliationResults)
			adminRoutes.GET("/reconciliation/latest",
				middleware.RequireCapability("finance.withdraw.read"),
				deps.AdminReconciliationHandler.GetLatestReconciliationResult)
			adminRoutes.GET("/reconciliation/:id",
				middleware.RequireCapability("finance.withdraw.read"),
				deps.AdminReconciliationHandler.GetReconciliationResult)
		}

		// ===== MANAGEMENT PRE-FIX M1: PUBLIC FEATURE FLAG ENDPOINT =====
		// Feature flag check (GET /api/v1/config/feature/:key)
		// Accessible by any authenticated user for client-side feature availability
		v1.GET("/config/feature/:key", deps.PlatformConfigHandler.GetFeatureFlag)

		// Home Feed route moved to v1Browse (public browse group): Guest Home
		// canonical public content discovery + authenticated follow/own feed.

		// Like domain routes (CORE - Content and Comment Engagement)
		// Like system for: content (post/request), comment
		// NOTE: GET /stats moved to v1Browse (public browse group)
		likeRoutes := v1.Group("/likes")
		{
			// Toggle like/unlike on supported target types
			// Interaction gate: verified email + active account (mirrors
			// CreatePost / ShareToFeed — social mutations require
			// the same interaction authority, not just active account).
			likeRoutes.POST("/toggle", middleware.RequireActiveAccount(db.Pgx()), deps.LikeHandler.ToggleLike)
		}

		// Content domain routes (CORE - Social Content)
		// Social posts and requests
		// NOTE: GET /:id moved to v1Browse (public browse group)
		contentRoutes := v1.Group("/posts")
		contentRoutes.POST("", middleware.RequireActiveAccount(db.Pgx()), deps.PostHandler.CreatePost)
		contentRoutes.PUT("/:id", middleware.RequireActiveAccount(db.Pgx()), deps.PostHandler.UpdatePost)
		contentRoutes.DELETE("/:id", middleware.RequireActiveAccount(db.Pgx()), deps.PostHandler.DeletePost)

		// Owner-scoped Post Trash. The caller identity is the path/query-free
		// authority: the list is /me and mutations are authorized against the
		// authenticated token in the service layer.
		v1.GET("/me/posts/trash", middleware.RequireActiveAccount(db.Pgx()), deps.PostHandler.ListTrashPosts)
		contentRoutes.POST("/:id/restore", middleware.RequireActiveAccount(db.Pgx()), deps.PostHandler.RestorePost)
		contentRoutes.DELETE("/:id/permanent", middleware.RequireActiveAccount(db.Pgx()), deps.PostHandler.PermanentlyDeletePost)

		// Share to Feed routes (canonical internal share authority)
		// Resource-agnostic: the shared source can be content, for_sale,
		// auction, or profile — never scoped under /posts/{id}. Share IS
		// content creation — same interaction-authority gate as POST /posts.
		sharesRoutes := v1.Group("/shares")
		sharesRoutes.POST("", middleware.RequireActiveAccount(db.Pgx()), deps.PostHandler.ShareToFeed)

		// Canonical resource-projection read (identity-based). One read-only
		// authority for surfaces that hold a resource identity but not a domain
		// response carrying the projection — today the Share composer, so the
		// preview is byte-identical to the Feed card after publication. The viewer
		// is the authenticated token identity; a viewer id is never accepted from
		// the client. A dead/invisible target returns the canonical TOMBSTONE
		// envelope (200), never an error and never a private-resource leak.
		v1.GET("/resource-projections/:type/:id", deps.PostHandler.GetResourceProjection)
		// Comment domain routes (CORE - Content Comments)
		// Comment system for content engagement
		// Interaction gate: verified email + active account.
		contentRoutes.POST("/:id/comments", middleware.RequireActiveAccount(db.Pgx()), deps.CommentHandler.CreateComment)
		// NOTE: GET /:id/comments moved to v1Browse (public read group). The
		// comment list is enforced by the canonical parent-content visibility
		// authority, so it belongs with the other anonymous browse reads.

		// Comment-specific routes (delete/edit by comment ID)
		// Content-removal doctrine: comment deletion is content removal, not a social-graph
		// reduction (unlike unfollow/unblock). All content operations require active account.
		v1.DELETE("/comments/:id", middleware.RequireActiveAccount(db.Pgx()), deps.CommentHandler.DeleteComment)
		v1.PUT("/comments/:id", middleware.RequireActiveAccount(db.Pgx()), deps.CommentHandler.UpdateComment)

		// Commerce reference comment routes (seller responses to requests / auctions)
		contentRoutes.POST("/:id/comments/reference", middleware.RequireActiveAccount(db.Pgx()), deps.CommentHandler.CreateCommerceReferenceComment)

		// Notification domain routes (CORE)
		// Push notification management and delivery
		notificationRoutes := v1.Group("/notifications")
		{
			// List notifications for authenticated user
			notificationRoutes.GET("", deps.NotificationHandler.GetNotifications)

			// Get unread count
			notificationRoutes.GET("/unread-count", deps.NotificationHandler.GetUnreadCount)

			// Get one notification owned by the authenticated user (B4-A).
			// Static routes above take precedence over this param route.
			notificationRoutes.GET("/:id", deps.NotificationHandler.GetNotificationByID)

			// Mark notification as read
			notificationRoutes.POST("/:id/read", deps.NotificationHandler.MarkNotificationAsRead)

			// Mark notifications as read by entity type and entity ID
			// Used for cross-domain sync (e.g., chat read → chat notifications read)
			notificationRoutes.POST("/read-by-entity", deps.NotificationHandler.MarkAsReadByEntity)

			// Mark all notifications as read
			notificationRoutes.POST("/read-all", deps.NotificationHandler.MarkAllAsRead)

			// Delete a notification
			notificationRoutes.DELETE("/:id", deps.NotificationHandler.DeleteNotification)

			// Register FCM token for push notifications
			notificationRoutes.POST("/fcm-token", deps.FCMTokenHandler.RegisterToken)

			// Unregister FCM token
			notificationRoutes.DELETE("/fcm-token", deps.FCMTokenHandler.UnregisterToken)
		}

		// ===== MODERATION MODULE =====
		// CANONICAL REPORT RUNTIME (SLICE 2)
		// The legacy POST /moderation/cases (CreateCase → GovernanceCase →
		// moderation_cases) intake has been removed. The canonical Report
		// contract is the single Report authority:
		//   POST /reports      — create an immutable Report
		//   GET  /reports/mine — list own Reports
		//   GET  /reports/:id  — get own Report by ID
		reportRoutes := v1.Group("/reports")
		{
			// Report submission is an interaction — require verified email + active account.
			reportRoutes.POST("", middleware.RequireActiveAccount(db.Pgx()), deps.ReportHandler.CreateReport)
			// Get user's own reports
			reportRoutes.GET("/mine", deps.ReportHandler.ListMyReports)
			// Get specific report (user's own reports only)
			reportRoutes.GET("/:id", deps.ReportHandler.GetMyReport)
		}

		// ========================================================================
		// ADMIN / OPERABILITY HARDENING PACK V1 - USER FACING ROUTES
		// ========================================================================

		// ===== APPEALS SYSTEM (User) =====
		// AppealHandler user routes - create and view appeals
		v1.POST("/appeals", deps.AppealHandler.CreateAppeal)    // Create appeal for moderation decision
		v1.GET("/appeals/:id", deps.AppealHandler.GetAppeal)    // Get specific appeal
		v1.GET("/appeals/me", deps.AppealHandler.ListMyAppeals) // List my appeals

		// ===== WARNINGS SYSTEM (User) =====
		// WarningHandler user routes - view own warnings
		v1.GET("/warnings/:id", deps.WarningHandler.GetWarning)                     // Get specific warning
		v1.GET("/warnings", deps.WarningHandler.ListWarnings)                       // List my warnings
		v1.GET("/users/:id/warnings/active", deps.WarningHandler.GetActiveWarnings) // Get active warnings for user
		v1.GET("/users/:id/warnings", deps.WarningHandler.GetUserWarnings)          // Get all warnings for user

		// ===== SUPPORT SYSTEM (User) =====
		// SupportHandler user routes - create and manage support tickets
		v1.POST("/support/tickets", deps.SupportHandler.CreateTicket)           // Create support ticket
		v1.GET("/support/tickets", deps.SupportHandler.ListMyTickets)           // List my tickets
		v1.GET("/support/tickets/:id", deps.SupportHandler.GetTicket)           // Get ticket details
		v1.GET("/support/tickets/:id/events", deps.SupportHandler.ListEvents)   // List ticket events
		v1.PUT("/support/tickets/:id/reopen", deps.SupportHandler.ReopenTicket) // Reopen my resolved ticket
		// Canonical user conversation routes. Support ticket ownership is the
		// authorization authority; messages are chat transport.
		v1.GET("/support/tickets/:id/messages", deps.SupportHandler.ListMessages)   // Read my ticket conversation
		v1.POST("/support/tickets/:id/messages", deps.SupportHandler.SendMyMessage) // Reply to my ticket

		// ===== SOCIAL DOMAIN (CORE) =====
		// Social graph operations: follow, block, mute
		//
		// DESIGN PRINCIPLES:
		// - follow = social graph connection (bidirectional visibility)
		// - block = hard restriction (removes follows, prevents interactions)
		// - mute = content filtering (hides content, doesn't prevent interactions)

		// User-scoped routes (original handler pattern)
		// These routes operate on a target user ID in the path
		userSocialRoutes := v1.Group("/users/:id")
		{
			// Follow operations
			// Follow is an interaction that requires verified email + active account;
			// unfollow is left open so that REDUCING a relationship is never blocked
			// by an interaction gate.
			userSocialRoutes.POST("/follow", middleware.RequireActiveAccount(db.Pgx()), deps.FollowHandler.FollowUser)
			userSocialRoutes.DELETE("/follow", deps.FollowHandler.UnfollowUser)

			// Block operations
			// Adding a block is a write action — requires active account.
			// Removing a block is a reducing action — intentionally open (matches unfollow doctrine).
			userSocialRoutes.POST("/block", middleware.RequireActiveAccount(db.Pgx()), deps.FollowHandler.BlockUser)
			userSocialRoutes.DELETE("/block", deps.FollowHandler.UnblockUser)

			// Mute operations
			// Same doctrine as block: adding mute requires active account; removing mute is open.
			userSocialRoutes.POST("/mute", middleware.RequireActiveAccount(db.Pgx()), deps.FollowHandler.MuteUser)
			userSocialRoutes.DELETE("/mute", deps.FollowHandler.UnmuteUser)
		}

		// Follow list routes (get followers/following for a user)
		v1.GET("/users/:id/followers", deps.FollowHandler.ListFollowers)
		v1.GET("/users/:id/following", deps.FollowHandler.ListFollowing)

		// Follow status check (between current user and target user)
		v1.GET("/follows/status/:userId", deps.FollowHandler.GetFollowStatus)

		// Current user's blocked/muted lists (uses authenticated user from context)
		v1.GET("/blocks", deps.FollowHandler.GetBlockedUsers)
		v1.GET("/mutes", deps.FollowHandler.GetMutedUsers)

		// ===== RATING DOMAIN (CORE) =====
		// Buyer→Seller order ratings (immutable, no edit/delete)
		//
		// BUSINESS TRUTH:
		// - Rating is IMMUTABLE (no update/delete after creation)
		// - Only buyer can rate seller (not seller→buyer)
		// - Order must be completed before rating
		// - One rating per order (enforced by UNIQUE constraint)
		//
		// Canonical RESTful endpoints:
		// - POST /api/v1/orders/{id}/ratings - Create rating for completed order
		// - GET /api/v1/orders/{id}/ratings - Rating carried by the order (404 = not rated yet)
		// - GET /api/v1/users/{id}/ratings - Get ratings received by seller
		// - GET /api/v1/users/{id}/ratings/summary - Aggregated summary of ratings RECEIVED by the seller
		// - GET /api/v1/users/{id}/ratings/given - Get ratings given by profile owner (Diberikan tab)
		// - GET /api/v1/users/{id}/ratings/given/summary - Aggregated summary of ratings GIVEN by the profile owner (Diberikan tab)
		// - GET /api/v1/users/me/ratings/given - Get ratings given by authenticated buyer (self-scoped)
		orderRoutes.POST("/:id/ratings", middleware.RequireActiveAccount(db.Pgx()), deps.RatingHandler.CreateRating)
		// Read-only rating status for the order; v1-group auth applies (no
		// active-account gate — reads are not account-state mutations).
		// Authorization is participant-or-admin inside the handler (buyer /
		// seller of the order, or admin) — unrelated callers get 403.
		orderRoutes.GET("/:id/ratings", deps.RatingHandler.GetByOrder)
		// Profile-owned given-rating routes are registered in v1Browse above so
		// anonymous profile visitors can use the public "Diberikan" tab.
		// Historical authenticated registrations (intentionally not active):
		// v1.GET("/users/:id/ratings/given", deps.RatingHandler.ListRatingsGivenByUser)
		// v1.GET("/users/:id/ratings/given/summary", deps.RatingHandler.GetGivenRatingSummary)
		// Keep only the self-scoped endpoint authenticated.
		v1.GET("/users/me/ratings/given", deps.RatingHandler.ListRatingsGiven)

		// ===== PROMOTION DISCOVERY ROUTES (Phase 4) =====
		// Public discovery endpoints for promoted items
		// These are used by search, home, and other discovery surfaces
		//
		// GET /api/v1/promotions/discover - Get all promoted items
		// GET /api/v1/promotions/discover/:target_type - Get promoted items by type
		promotionRoutes := v1.Group("/promotions")
		{
			// PURGED: legacy package/ownership/instance/discovery authority is removed.
			// Canonical authority is promotion_contracts + promotion_contract_targets + Delivery Ticket/QI.
			// Legacy endpoints below are disabled and return 410. See 000079 purge.
			// promotionRoutes.GET("/discover", ...) REMOVED — use canonical SelectionService via feed/search injectors.
			// promotionRoutes.GET("/packages", ...) REMOVED — Promotion Package is forbidden (§28).
			// promotionRoutes.GET("/my/ownerships", ...) REMOVED — ownership is forbidden.
			// promotionRoutes.GET("/my/instances", ...) REMOVED — instance wall-clock is forbidden.
			// All legacy activation/resume/reassign/deactivate/events routes are purged.

			// ===== CANONICAL PROMOTION CONTRACT SURFACE =====
			// Canonical lifecycle: Create / List / Get / Finalize.
			// Create is a seller growth action (active account + seller capability
			// middleware AND the service-level EnsureCanPromote gate). Finalize is
			// an owner lifecycle action — ownership is enforced by
			// PromotionContractService, and degraded sellers must still be able to
			// finalize their own contracts. This surface creates no delivery trigger.
			contractRoutes := promotionRoutes.Group("/contracts")
			contractRoutes.POST("",
				middleware.RequireActiveAccount(db.Pgx()),
				middleware.RequireSellerMiddleware(deps.RoleChecker),
				deps.PromotionContractHandler.CreateContract)
			// Preview funding — read-only shortage projection (no mutations).
			contractRoutes.POST("/preview-funding",
				middleware.RequireActiveAccount(db.Pgx()),
				middleware.RequireSellerMiddleware(deps.RoleChecker),
				deps.PromotionContractHandler.PreviewFunding)
			promotionRoutes.GET("/credit", deps.PromotionContractHandler.GetCredit)
			contractRoutes.GET("", deps.PromotionContractHandler.ListContracts)
			contractRoutes.GET("/:id", deps.PromotionContractHandler.GetContract)
			contractRoutes.GET("/:id/funding", deps.PromotionContractHandler.GetFunding)
			contractRoutes.POST("/:id/finalize", deps.PromotionContractHandler.FinalizeContract)
			// Seller cancel: pending_review (no money) or prepared (canonical
			// refund/finalization authority). Same boundary as finalize.
			contractRoutes.POST("/:id/cancel", deps.PromotionContractHandler.CancelContract)
			// PAUSE/RESUME — owner lifecycle actions for BOTH kinds. Pause
			// invalidates issued tickets so nothing bills while suspended;
			// resume restores the unconsumed purchased duration.
			contractRoutes.POST("/:id/pause", deps.PromotionContractHandler.PauseContract)
			contractRoutes.POST("/:id/resume", deps.PromotionContractHandler.ResumeContract)
			// Target queue — Internal rolling queue max 10, External same authority; position-ordered.
			contractRoutes.POST("/:id/targets", deps.PromotionContractHandler.AddTarget)
			contractRoutes.DELETE("/:id/targets/:target_id", deps.PromotionContractHandler.RemoveTarget)
			contractRoutes.GET("/:id/targets", deps.PromotionContractHandler.ListTargets)
			// Contract-scoped delivery measurement projection (owner-only).
			contractRoutes.GET("/:id/analytics", deps.PromotionContractHandler.GetContractAnalytics)

			// Competing `promotions` aggregate purged (000081). Impression/click
			// acknowledgement is the canonical delivery measurement projection
			// over canonical_promotion_delivery_events (contract_id authority).
			// ===== CANONICAL IMPRESSION ACKNOWLEDGEMENT (CLIENT-EXPLICIT) =====
			promotionRoutes.POST("/impressions",
				middleware.RequireActiveAccount(db.Pgx()),
				deps.PromotionMeasurementHandler.AcknowledgeImpression)
			// QVI is the ONLY financial qualification command. Inclusion and
			// analytics impressions never charge.
			promotionRoutes.POST("/qualifications",
				middleware.RequireActiveAccount(db.Pgx()),
				deps.PromotionQualificationHandler.RecordQualifiedView)
			promotionRoutes.POST("/clicks",
				middleware.RequireActiveAccount(db.Pgx()),
				deps.PromotionMeasurementHandler.AcknowledgeClick)

			// PURGED: External Advertisement user APIs — campaign submission owns the
			// External creative; there is no separate product registration,
			// picker, media attach, submit, or review flow.

		}
	}
}

// healthCheckHandler returns the health status of the service
func healthCheckHandler(cfg *config.Config, db *database.DB, redisClient *pkgRedis.Client) gin.HandlerFunc {
	return func(c *gin.Context) {
		status := "healthy"
		httpStatus := http.StatusOK

		// Check database
		if db != nil {
			if err := database.HealthCheck(db); err != nil {
				status = "unhealthy"
				httpStatus = http.StatusServiceUnavailable
			}
		}

		c.JSON(httpStatus, gin.H{
			"status":      status,
			"version":     cfg.App.Version,
			"environment": cfg.Server.Env,
		})
	}
}

// evaluateReadiness computes the overall readiness result from basic infra
// checks (DB/Redis), the canonical migration-ledger schema state, the runtime
// activation state of money-safety-critical detector workers (PASS_18R), the
// payout completion-loop safety state (PASS_18S), and the payment callback
// dependency (INFRA-2). Extracted as a pure function, independent of
// gin/HTTP/DB/Redis, so it can be unit tested directly without a real server.
//
// Semantics:
//   - dbOK/redisOK/schemaOK false always fails readiness, in every environment.
//     schemaOK is derived from pkg/migration (ledger at chain head), never from
//     ad-hoc table probes.
//   - A critical detector worker fully disabled ("dark"), the payout
//     completion loop being unsafe (PayoutWorker enabled with neither a
//     configured webhook nor a functional reconciliation path), a payment
//     callback defect (missing/invalid configuration, unresolvable callback
//     host, canonical callback route not mounted), OR an incomplete payment
//     method catalog (a provider-supported method row is absent, so an entry
//     point cannot be served at all) degrades readiness. In
//     development this is reported but does not block boot — local/dev must
//     remain usable. In staging, production, or an unknown/nil config
//     (fail-closed — never assume development), any of these conditions fails
//     readiness, so an operator cannot mistake a dark safety net, an unsafe
//     payout loop, an undeliverable payment callback, or a payment surface that
//     cannot list any method for a healthy runtime.
//
// INFRA-2 note: PaymentCatalogHealth.Degraded never includes "zero enabled
// methods" — that is a legitimate operational configuration, not a broken
// runtime, so it is reported as a count instead of a gate.
//
// INFRA-2 note: PaymentCallbackHealth.Degraded never includes outbound-probe
// failure — a process-local outbound failure cannot distinguish blocked egress
// from a real ingress outage, so it is reported as evidence, not as a gate.
func evaluateReadiness(cfg *config.Config, dbOK, redisOK, schemaOK bool, workerStatuses []worker.CriticalWorkerStatus, payoutSafety config.PayoutCompletionSafety, callback PaymentCallbackHealth, catalog PaymentCatalogHealth) (ready bool, degraded bool) {
	ready = dbOK && redisOK && schemaOK
	degraded = worker.AnyCriticalWorkerDark(workerStatuses) || payoutSafety.Degraded || callback.Degraded ||
		catalog.Degraded || catalog.SubscriptionConfig.Degraded

	isDevelopment := cfg != nil && cfg.IsDevelopment()
	if degraded && !isDevelopment {
		ready = false
	}

	return ready, degraded
}

// readinessSchemaProbe returns the canonical schema view for one readiness
// request. Production wires schemaProbeFor (same schemaVersionSource as the
// boot guard); tests inject a fixed status.
type readinessSchemaProbe func(ctx context.Context) schemaStatus

// readinessCatalogProbe supplies the payment method catalog view for one
// readiness request. Injected so readiness is testable without a database.
type readinessCatalogProbe func(ctx context.Context) PaymentCatalogHealth

// readinessHandler checks if the service is ready to accept traffic.
//
// readinessSchemaProbe supplies the canonical migration-ledger view.
// readinessCallbackProbe supplies the payment-callback readiness view for one
// request. Both are injected so the handler can be tested deterministically
// without DNS or outbound HTTP; production passes schemaProbeFor and
// probePaymentCallbackHealth.
func readinessHandler(cfg *config.Config, db *database.DB, redisClient *pkgRedis.Client, schemaProbe readinessSchemaProbe, callbackProbe readinessCallbackProbe, catalogProbe readinessCatalogProbe) gin.HandlerFunc {
	return func(c *gin.Context) {
		dbOK := true
		if db != nil {
			if err := database.HealthCheck(db); err != nil {
				dbOK = false
			}
		}

		redisOK := true
		if redisClient != nil {
			ctx, cancel := context.WithTimeout(c.Request.Context(), 3*time.Second)
			defer cancel()
			if err := redisClient.HealthCheck(ctx); err != nil {
				redisOK = false
			}
		}

		// Fail closed until a schema authority proves otherwise. A request is
		// never ready merely because DB/Redis pings were skipped.
		schema := schemaStatus{Ready: false, Reason: schemaReasonProbeUnavailable}
		switch {
		case db != nil && !dbOK:
			schema = schemaStatus{Ready: false, Reason: schemaReasonDatabaseUnavailable}
		case schemaProbe != nil:
			schema = schemaProbe(c.Request.Context())
		}

		workerStatuses := worker.CriticalWorkerStatuses()
		var payoutSafety config.PayoutCompletionSafety
		if cfg != nil {
			payoutSafety = cfg.EvaluatePayoutCompletionSafety()
		}
		var callback PaymentCallbackHealth
		if callbackProbe != nil {
			callback = callbackProbe(c.Request.Context(), cfg)
		}
		var catalog PaymentCatalogHealth
		if catalogProbe != nil {
			catalog = catalogProbe(c.Request.Context())
		}

		ready, degraded := evaluateReadiness(cfg, dbOK, redisOK, schema.Ready, workerStatuses, payoutSafety, callback, catalog)

		status := http.StatusOK
		if !ready {
			status = http.StatusServiceUnavailable
		}

		c.JSON(status, gin.H{
			"ready":            ready,
			"degraded":         degraded,
			"database":         gin.H{"connected": dbOK},
			"schema":           schema,
			"worker_safety":    workerStatuses,
			"payout_safety":    payoutSafety,
			"payment_callback": callback,
			"payment_catalog":  catalog,
		})
	}
}

// livenessHandler checks if the service is alive
func livenessHandler() gin.HandlerFunc {
	return func(c *gin.Context) {
		c.JSON(http.StatusOK, gin.H{
			"alive": true,
		})
	}
}
