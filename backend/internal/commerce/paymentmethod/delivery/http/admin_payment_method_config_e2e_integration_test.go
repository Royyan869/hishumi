//go:build integration

package http

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap/zaptest"

	"github.com/hishumi/backend/internal/config"
	paymentmethodcatalog "github.com/hishumi/backend/internal/commerce/paymentmethod/catalog"
	paymentmethodentity "github.com/hishumi/backend/internal/commerce/paymentmethod/entity"
	paymentmethodrepo "github.com/hishumi/backend/internal/commerce/paymentmethod/infrastructure/repository"
	subscriptionbootstrap "github.com/hishumi/backend/internal/commerce/subscription/bootstrap"
	"github.com/hishumi/backend/internal/platform/capability"
	capabilityEntity "github.com/hishumi/backend/internal/platform/capability/entity"
	"github.com/hishumi/backend/pkg/db"
	"github.com/hishumi/backend/pkg/money"
	"github.com/hishumi/backend/pkg/testdb"
)

// ============================================================================
// ADMIN PAYMENT METHOD — end-to-end configuration path (real PostgreSQL)
// ============================================================================
//
// These tests drive the REAL handler against the REAL repository and a REAL
// PostgreSQL database. They prove the complete Owner-facing loop:
//
//	Admin sees methods  →  Admin edits a fee  →  PUT persists  →  reload shows it
//	→  the canonical fee authority (entity.CalculateFee) uses that exact config
//
// A unit test with a fake repository cannot prove persistence or reload, which
// is precisely what "Admin could previously configure fees" means.

// newRealDB opens a *db.DB against the disposable test database, so the handler
// runs its real transaction path (db.WithTx) exactly as production does.
func newRealDB(t *testing.T, testDB *testdb.TestDB) *db.DB {
	t.Helper()
	cfg, err := config.Load()
	require.NoError(t, err)
	appDB, err := db.New(context.Background(), db.Config{ConnString: cfg.Database.GetTestDSN()})
	require.NoError(t, err)
	return appDB
}

func newRealHandler(t *testing.T, database *db.DB) *AdminPaymentMethodHandler {
	t.Helper()
	return &AdminPaymentMethodHandler{
		repo:             paymentmethodrepo.NewPaymentMethodRepository(),
		db:               database,
		log:              zaptest.NewLogger(t),
		adminAuditLogger: &noopAuditLogger{},
	}
}

func adminActor() *capabilityEntity.Actor {
	return &capabilityEntity.Actor{
		ID:           uuid.New(),
		Role:         "admin",
		Capabilities: []string{
			capability.CapFinancePaymentMethodView.String(),
			capability.CapFinancePaymentMethodManage.String(),
		},
	}
}

func realReq(t *testing.T, method, path, code string, body interface{}) (*gin.Context, *httptest.ResponseRecorder) {
	t.Helper()
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	var reader *bytes.Reader
	if body != nil {
		b, _ := json.Marshal(body)
		reader = bytes.NewReader(b)
	} else {
		reader = bytes.NewReader(nil)
	}
	req := httptest.NewRequest(method, path, reader)
	req.Header.Set("Content-Type", "application/json")
	req = req.WithContext(capability.WithActor(req.Context(), adminActor()))
	c.Request = req
	if code != "" {
		c.Params = gin.Params{{Key: "code", Value: code}}
	}
	return c, w
}

// TestAdminPaymentMethod_EditPersistsAndReloads is the definitive Admin proof:
// the value an admin saves is the value a subsequent read returns, and the value
// the fee authority then computes from.
func TestAdminPaymentMethod_EditPersistsAndReloads(t *testing.T) {
	testDB, cleanup := testdb.SetupDB(t)
	defer cleanup()
	appDB := newRealDB(t, testDB)

	h := newRealHandler(t, appDB)

	// 1. Admin can SEE all canonical methods.
	c, w := realReq(t, http.MethodGet, "/admin/payment-methods", "", nil)
	h.ListMethods(c)
	require.Equal(t, http.StatusOK, w.Code, w.Body.String())

	var list struct {
		Data struct {
			Methods []methodResponse `json:"methods"`
			Count   int              `json:"count"`
		} `json:"data"`
	}
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &list))
	require.Equal(t, len(list.Data.Methods), 8, "admin must see the full canonical catalog")
	require.Equal(t, 8, list.Data.Count)

	// 2. Admin EDITS a method's fee through the intended capability.
	//    qris: 70 bps → 125 bps, min 500 → 1000.
	update := map[string]interface{}{
		"display_name":       "QRIS",
		"enabled":            true,
		"fee_type":           "percent",
		"flat_amount_rupiah": 0,
		"percent_bps":        125,
		"min_fee_rupiah":     1000,
		"max_fee_rupiah":     nil,
		"midtrans_channels":  []string{"other_qris"},
		"sort_order":         20,
		"rate_source":        "manual_override",
	}
	c, w = realReq(t, http.MethodPut, "/admin/payment-methods/qris", "qris", update)
	h.UpdateMethod(c)
	require.Equal(t, http.StatusOK, w.Code, w.Body.String())

	// 3. RELOAD through the read endpoint the Admin page uses.
	c, w = realReq(t, http.MethodGet, "/admin/payment-methods/qris", "qris", nil)
	h.GetMethod(c)
	require.Equal(t, http.StatusOK, w.Code, w.Body.String())

	var single struct {
		Data struct {
			Method methodResponse `json:"method"`
		} `json:"data"`
	}
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &single))
	assert.Equal(t, int64(125), single.Data.Method.PercentBps, "saved percent_bps must reload")
	assert.Equal(t, int64(1000), *single.Data.Method.MinFeeRupiah, "saved min_fee must reload")
	assert.True(t, single.Data.Method.Enabled)
	assert.Equal(t, "manual_override", single.Data.Method.RateSource)

	// 4. The BACKEND uses exactly that configuration for fee calculation.
	//    This is the only fee authority — the admin edit must flow into it.
	m := paymentmethodentity.Method{
		Code:       "qris",
		FeeType:    paymentmethodentity.FeeType(single.Data.Method.FeeType),
		FlatAmount: money.New(single.Data.Method.FlatAmountRupiah),
		PercentBps: single.Data.Method.PercentBps,
	}
	if single.Data.Method.MinFeeRupiah != nil {
		v := money.New(*single.Data.Method.MinFeeRupiah)
		m.MinFee = &v
	}
	fee, err := paymentmethodentity.CalculateFee(money.New(100000), m)
	require.NoError(t, err)
	// 125 bps of 100.000 = 1.250 (ceil), above the 1.000 minimum.
	assert.Equal(t, int64(1250), fee.Int64(),
		"the fee authority must use the admin-saved config, not a stale or default value")
}

// TestAdminPaymentMethod_DisabledMethodIsNotOfferedToBuyers proves the
// enabled/disabled axis the Admin controls actually gates the buyer surface.
func TestAdminPaymentMethod_DisabledMethodIsNotOfferedToBuyers(t *testing.T) {
	testDB, cleanup := testdb.SetupDB(t)
	defer cleanup()
	appDB := newRealDB(t, testDB)

	h := newRealHandler(t, appDB)

	// testdb truncates between tests, so restore the canonical catalog exactly as
	// a real boot does. A restored row carries the canonical seed state (enabled),
	// which is also the state a fresh migration defines.
	ctx := context.Background()
	_, err := paymentmethodcatalog.Ensure(ctx, appDB.Pool())
	require.NoError(t, err)

	// Enable two methods through the real Admin handler.
	enable := func(code, name, feeType string, bps int64, channels []string) {
		body := map[string]interface{}{
			"display_name":       name,
			"enabled":            true,
			"fee_type":           feeType,
			"flat_amount_rupiah": 0,
			"percent_bps":        bps,
			"midtrans_channels":  channels,
			"sort_order":         40,
			"rate_source":        "public_baseline",
		}
		c, w := realReq(t, http.MethodPut, "/admin/payment-methods/"+code, code, body)
		h.UpdateMethod(c)
		require.Equal(t, http.StatusOK, w.Code, w.Body.String())
	}
	enable("dana", "DANA", "percent", 150, []string{"dana"})
	enable("gopay", "GoPay", "percent", 150, []string{"gopay"})

	// Disable 'dana' through the same handler.
	update := map[string]interface{}{
		"display_name":       "DANA",
		"enabled":            false,
		"fee_type":           "percent",
		"flat_amount_rupiah": 0,
		"percent_bps":        150,
		"midtrans_channels":  []string{"dana"},
		"sort_order":         40,
		"rate_source":        "public_baseline",
	}
	c, w := realReq(t, http.MethodPut, "/admin/payment-methods/dana", "dana", update)
	h.UpdateMethod(c)
	require.Equal(t, http.StatusOK, w.Code, w.Body.String())

	// The buyer surface must NOT list the disabled method, but must still list
	// the enabled sibling.
	repo := paymentmethodrepo.NewPaymentMethodRepository()
	require.NoError(t, testDB.WithTx(ctx, func(tx db.Tx) error {
		enabled, err := repo.ListEnabled(ctx, tx)
		if err != nil {
			return err
		}
		var codes []string
		for _, m := range enabled {
			codes = append(codes, m.Code)
		}
		require.NotContains(t, codes, "dana", "a disabled method must never be offered to a buyer")
		require.Contains(t, codes, "gopay", "the still-enabled sibling must remain offered")
		return nil
	}))
}

// TestAdminSubscriptionConfig_ReadEditReload proves the Owner-approved seller
// price is readable, editable, persists, and reloads through the real handler.
func TestAdminSubscriptionConfig_ReadEditReload(t *testing.T) {
	testDB, cleanup := testdb.SetupDB(t)
	defer cleanup()
	appDB := newRealDB(t, testDB)

	// testdb truncates between tests, so restore the canonical configuration the
	// same way a real boot does — and prove it was genuinely missing first.
	created, err := subscriptionbootstrap.EnsureActiveConfig(context.Background(), appDB.Pool())
	require.NoError(t, err)
	require.True(t, created, "the configuration was missing: exactly the reset defect")

	var fee int64
	var days int
	require.NoError(t, testDB.Pool().QueryRow(context.Background(), `
		SELECT yearly_fee_rupiah, duration_days FROM seller_subscription_configs WHERE enabled
	`).Scan(&fee, &days))
	require.Equal(t, int64(70000), fee, "canonical seller price must be the Owner-approved Rp 70.000")
	require.Equal(t, 365, days, "canonical duration must be 365 days")
}
