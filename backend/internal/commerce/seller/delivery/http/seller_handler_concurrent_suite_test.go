//go:build integration

package http

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	sellerrepository "github.com/hishumi/backend/internal/commerce/seller/infrastructure/repository"
	sellerrepoiface "github.com/hishumi/backend/internal/commerce/seller/repository"
	subscriptionApp "github.com/hishumi/backend/internal/commerce/subscription/application"
	subscriptionrepo "github.com/hishumi/backend/internal/commerce/subscription/infrastructure/repository"
	"github.com/hishumi/backend/internal/config"
	addressEntity "github.com/hishumi/backend/internal/identity/address/entity"
	addressrepository "github.com/hishumi/backend/internal/identity/address/infrastructure/repository"
	userEntity "github.com/hishumi/backend/internal/identity/user/domain/entity"
	userrepoimpl "github.com/hishumi/backend/internal/identity/user/infrastructure/repository"
	userrepository "github.com/hishumi/backend/internal/identity/user/repository"
	"github.com/hishumi/backend/pkg/db"
	"github.com/hishumi/backend/pkg/testdb"
	"github.com/stretchr/testify/require"
	"github.com/stretchr/testify/suite"
	"go.uber.org/zap"
)

// SellerHandlerTestSuite provides a minimal integration harness for onboarding tests.
type SellerHandlerTestSuite struct {
	suite.Suite

	testDB      *testdb.TestDB
	db          *db.DB
	appDB       *db.DB
	userRepo    userrepository.UserRepository
	sellerRepo  sellerrepoiface.SellerRepository
	addressRepo *addressrepository.AddressRepositoryImpl

	handler *SellerHandler
	router  *gin.Engine

	currentUserID uuid.UUID
}

func TestSellerHandlerTestSuite(t *testing.T) {
	suite.Run(t, new(SellerHandlerTestSuite))
}

func (s *SellerHandlerTestSuite) SetupSuite() {
	gin.SetMode(gin.TestMode)

	testDB, _ := testdb.SetupDB(s.T())
	s.testDB = testDB
	s.T().Cleanup(func() {
		if s.testDB != nil {
			s.testDB.Pool().Close()
		}
		if s.appDB != nil {
			s.appDB.Close()
		}
	})

	cfg, err := config.Load()
	require.NoError(s.T(), err)

	s.appDB, err = db.New(context.Background(), db.Config{
		ConnString: cfg.Database.GetTestDSN(),
	})
	require.NoError(s.T(), err)

	userRepo := userrepoimpl.NewUserRepository(s.appDB)
	sellerRepo := sellerrepository.NewSellerRepository()
	addressRepo := addressrepository.NewAddressRepository()
	onboardingService := subscriptionApp.NewSellerOnboardingService(userRepo, sellerRepo, addressRepo)
	subscriptionRepo := subscriptionrepo.NewSellerSubscriptionRepository()
	subscriptionService := subscriptionApp.NewSubscriptionService(s.appDB, subscriptionRepo, sellerRepo)

	s.db = s.appDB
	s.userRepo = userRepo
	s.sellerRepo = sellerRepo
	s.addressRepo = addressRepo

	s.handler = &SellerHandler{
		db:                  s.appDB,
		log:                 zap.NewNop(),
		userRepo:            userRepo,
		sellerRepo:          sellerRepo,
		onboardingService:   onboardingService,
		subscriptionService: subscriptionService,
	}

	s.router = gin.New()
	s.router.POST(
		"/api/v1/seller/onboarding",
		func(c *gin.Context) {
			c.Set("user_id", s.currentUserID)
			s.handler.Onboarding(c)
		},
	)
	s.router.GET(
		"/api/v1/seller/profile",
		func(c *gin.Context) {
			c.Set("user_id", s.currentUserID)
			s.handler.GetProfile(c)
		},
	)
	s.router.PATCH(
		"/api/v1/seller/profile",
		func(c *gin.Context) {
			c.Set("user_id", s.currentUserID)
			s.handler.UpdateProfile(c)
		},
	)
}

// seedSellerProfileFixture creates a users row (FK prerequisite) and a
// seller profile row for the given user.
func (s *SellerHandlerTestSuite) seedSellerProfileFixture(
	ctx context.Context,
	userID uuid.UUID,
	storeName string,
	storeImageURL *string,
) error {
	return s.db.WithTx(ctx, func(tx db.Tx) error {
		now := time.Now()
		email := "seed+" + userID.String()[:8] + "@example.com"
		// Create the users row first (FK prerequisite).
		if _, err := tx.Exec(ctx, `
			INSERT INTO users (id, firebase_uid, email, account_status, email_verified_at, created_at, updated_at)
			VALUES ($1, $2, $3, 'active', $4, $5, $5)
			ON CONFLICT (id) DO NOTHING
		`, userID, "seed-"+userID.String(), &email, &now, &now); err != nil {
			return err
		}
		_, err := tx.Exec(ctx, `
			INSERT INTO seller_profiles (id, user_id, store_name, store_image_url, store_image_updated_at, tier, created_at, updated_at)
			VALUES ($1, $2, $3, $4, CASE WHEN $4::text IS NOT NULL THEN NOW() ELSE NULL END, 'basic', NOW(), NOW())
			ON CONFLICT (user_id) DO NOTHING
		`, uuid.New(), userID, storeName, storeImageURL)
		return err
	})
}

// performSellerProfileRequest sends a PATCH /seller/profile request as the
// given user.
func (s *SellerHandlerTestSuite) performSellerProfileRequest(
	userID uuid.UUID,
	body io.Reader,
) *httptest.ResponseRecorder {
	s.currentUserID = userID
	return s.performRequest("PATCH", "/api/v1/seller/profile", body)
}

func (s *SellerHandlerTestSuite) performRequest(method, path string, body io.Reader) *httptest.ResponseRecorder {
	req, err := http.NewRequest(method, path, body)
	require.NoError(s.T(), err)
	req.Header.Set("Content-Type", "application/json")

	w := httptest.NewRecorder()
	s.router.ServeHTTP(w, req)
	return w
}

func (s *SellerHandlerTestSuite) seedCompleteOnboardingFixture(
	ctx context.Context,
	tx db.Tx,
	userID uuid.UUID,
	storeName string,
) error {
	now := time.Now()

	username := "seller-" + userID.String()[:8]
	bio := "Test seller bio"
	if _, err := s.userRepo.UpdateProfile(ctx, tx, userID, &userEntity.UpdateProfileInput{
		Username: &username,
		Bio:      &bio,
	}); err != nil {
		return err
	}

	address := &addressEntity.Address{
		ID:                     uuid.New(),
		UserID:                 userID,
		Nickname:               "Farm",
		ProvinceID:             "32",
		ProvinceName:           "Jawa Barat",
		CityID:                 "3204",
		CityName:               "Bandung",
		DistrictID:             "320401",
		DistrictName:           "Coblong",
		VillageID:              "3204011001",
		VillageName:            "Dago",
		StreetAddress:          "Jl. Test No. 1",
		PostalCode:             "40135",
		IsPrimary:              true,
		IsAvailableForCheckout: true,
		CreatedAt:              now,
		UpdatedAt:              now,
	}

	if err := s.addressRepo.Create(ctx, tx, address); err != nil {
		return err
	}

	return nil
}
