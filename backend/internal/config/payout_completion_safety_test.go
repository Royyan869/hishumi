// Tests for PASS_18S: payout completion-loop safety.
//
// EvaluatePayoutCompletionSafety, ValidatePayoutCompletionPath, and the
// environment-aware branch added to ValidatePayoutGatewayProvider must
// together guarantee that PayoutWorker can never silently submit payout
// requests with no way to reach a confirmed terminal state.
package config

import (
	"strings"
	"testing"
)

// --- EvaluatePayoutCompletionSafety ---

func TestEvaluatePayoutCompletionSafety_WorkerDisabled_NeverDegraded(t *testing.T) {
	cfg := &Config{Payout: PayoutConfig{EnableWorker: false}}

	safety := cfg.EvaluatePayoutCompletionSafety()

	if safety.Degraded {
		t.Fatal("payout worker disabled must never be reported as degraded — no submission loop is running")
	}
	if safety.PayoutWorkerEnabled {
		t.Fatal("expected PayoutWorkerEnabled=false")
	}
}

// TestEvaluatePayoutCompletionSafety_EnabledNoCompletionPath_Unsafe is the
// PASS_18S regression test for the exact runtime gap found in PASS_18Q/R:
// PayoutWorker enabled, PAYOUT_SECRET_KEY unset, reconciliation disabled.
func TestEvaluatePayoutCompletionSafety_EnabledNoCompletionPath_Unsafe(t *testing.T) {
	cfg := &Config{Payout: PayoutConfig{
		EnableWorker:         true,
		SecretKey:            "",
		EnableReconciliation: false,
	}}

	safety := cfg.EvaluatePayoutCompletionSafety()

	if !safety.Degraded {
		t.Fatal("expected Degraded=true: worker enabled with no webhook secret and no reconciliation")
	}
	if safety.CompletionPathAvailable {
		t.Fatal("expected CompletionPathAvailable=false")
	}
	if safety.SafeForRealMoney {
		t.Fatal("expected SafeForRealMoney=false")
	}
	if safety.Reason == "" {
		t.Fatal("expected a human-readable reason to be set")
	}
}

// TestEvaluatePayoutCompletionSafety_WebhookConfigured_Safe proves a
// configured webhook secret alone is recognized as a valid completion path.
func TestEvaluatePayoutCompletionSafety_WebhookConfigured_Safe(t *testing.T) {
	cfg := &Config{Payout: PayoutConfig{
		EnableWorker:    true,
		IrisMerchantKey: "test-only-local-dev-merchant-key",
		GatewayProvider: "midtrans_payout",
	}}

	safety := cfg.EvaluatePayoutCompletionSafety()

	if safety.Degraded {
		t.Fatal("expected Degraded=false when a webhook secret is configured")
	}
	if !safety.CompletionPathAvailable {
		t.Fatal("expected CompletionPathAvailable=true")
	}
	if !safety.SafeForRealMoney {
		t.Fatal("expected SafeForRealMoney=true (webhook configured + non-sandbox gateway)")
	}
}

// TestEvaluatePayoutCompletionSafety_ReconciliationAlone_Safe proves that
// reconciliation is now a real completion path (PAYOUT-03). The reconciliation
// worker genuinely queries the Midtrans Iris gateway and applies canonical
// transitions via WebhookHandler.HandleCallback().
func TestEvaluatePayoutCompletionSafety_ReconciliationAlone_Safe(t *testing.T) {
	cfg := &Config{Payout: PayoutConfig{
		EnableWorker:         true,
		SecretKey:            "",
		EnableReconciliation: true,
	}}

	safety := cfg.EvaluatePayoutCompletionSafety()

	if !safety.PayoutReconciliationEnabled {
		t.Fatal("expected PayoutReconciliationEnabled=true to be reported (it IS enabled)")
	}
	if !safety.CompletionPathAvailable {
		t.Fatal("reconciliation is now a real completion path — CompletionPathAvailable must be true")
	}
	if safety.Degraded {
		t.Fatal("reconciliation is now functional — Degraded must be false")
	}
}

// TestEvaluatePayoutCompletionSafety_SandboxGateway_NeverSafeForRealMoney
// proves the fake sandbox gateway can never be reported safe for real
// money, even with a webhook configured.
func TestEvaluatePayoutCompletionSafety_SandboxGateway_NeverSafeForRealMoney(t *testing.T) {
	cfg := &Config{Payout: PayoutConfig{
		EnableWorker:    true,
		SecretKey:       "test-only-local-dev-secret",
		GatewayProvider: "sandbox",
	}}

	safety := cfg.EvaluatePayoutCompletionSafety()

	if safety.SafeForRealMoney {
		t.Fatal("the fake AlwaysSucceed sandbox gateway must never be reported safe for real money")
	}
	// The completion path (webhook) is still "available" — it's the gateway
	// that disqualifies real-money safety, not the completion loop itself.
	if !safety.CompletionPathAvailable {
		t.Fatal("expected CompletionPathAvailable=true (webhook is configured)")
	}
}

// TestEvaluatePayoutCompletionSafety_IrisProvider_RequiresMerchantKey proves
// the internal PAYOUT_SECRET_KEY does NOT satisfy the Iris webhook path.
func TestEvaluatePayoutCompletionSafety_IrisProvider_RequiresMerchantKey(t *testing.T) {
	cfg := &Config{Payout: PayoutConfig{
		EnableWorker:    true,
		SecretKey:       "internal-secret-is-not-the-iris-merchant-key",
		GatewayProvider: "midtrans_payout",
	}}

	safety := cfg.EvaluatePayoutCompletionSafety()
	if !safety.Degraded {
		t.Fatal("midtrans_payout with only PAYOUT_SECRET_KEY must be Degraded: Iris needs MIDTRANS_IRIS_MERCHANT_KEY")
	}
	if safety.CompletionPathAvailable {
		t.Fatal("internal PAYOUT_SECRET_KEY must not count as an Iris completion path")
	}
}

// --- ValidateIrisConfiguration ---

func validIrisConfig() *Config {
	return &Config{Payout: PayoutConfig{
		GatewayProvider:     "midtrans_payout",
		IrisOperatorKey:     "creator-key-present",
		IrisMerchantKey:     "merchant-key-present",
		IrisNotificationURL: "https://api.example.com/webhooks/payout",
		IrisAccountScheme:   "aggregator",
		IrisBankAccountID:   "registered-bank-account-id",
	}}
}

func TestValidateIrisConfiguration_ValidAggregator(t *testing.T) {
	if err := validIrisConfig().ValidateIrisConfiguration(); err != nil {
		t.Fatalf("expected valid aggregator config, got: %v", err)
	}
}

// TestValidateIrisConfiguration_MissingBankAccountID_DoesNotBlockStartup is the
// staging unblock regression: a missing MIDTRANS_IRIS_BANK_ACCOUNT_ID must NOT
// fail startup while the platform account is under Midtrans verification.
// Disbursement stays fail-closed (enforced by the gateway, not this validator).
func TestValidateIrisConfiguration_MissingBankAccountID_DoesNotBlockStartup(t *testing.T) {
	for _, scheme := range []string{"aggregator", "facilitator"} {
		t.Run(scheme, func(t *testing.T) {
			cfg := validIrisConfig()
			cfg.Payout.IrisAccountScheme = scheme
			cfg.Payout.IrisBankAccountID = ""
			if err := cfg.ValidateIrisConfiguration(); err != nil {
				t.Fatalf("%s without MIDTRANS_IRIS_BANK_ACCOUNT_ID must not block startup, got: %v", scheme, err)
			}
		})
	}
}

// TestValidateIrisConfiguration_BankAccountIDPresent_Valid proves a fully
// configured Iris payout setup stays valid after the startup relaxation.
func TestValidateIrisConfiguration_BankAccountIDPresent_Valid(t *testing.T) {
	cfg := validIrisConfig()
	cfg.Payout.IrisBankAccountID = "registered-bank-account-id"
	if err := cfg.ValidateIrisConfiguration(); err != nil {
		t.Fatalf("expected config with bank_account_id to pass, got: %v", err)
	}
}

// --- IrisPayoutConfigWarning ---

func TestIrisPayoutConfigWarning_MissingBankAccountID_NonEmptySecretFree(t *testing.T) {
	cfg := validIrisConfig()
	cfg.Payout.IrisBankAccountID = ""

	warning := cfg.IrisPayoutConfigWarning()
	if warning == "" {
		t.Fatal("expected a warning when MIDTRANS_IRIS_BANK_ACCOUNT_ID is unset")
	}
	if !strings.Contains(warning, "MIDTRANS_IRIS_BANK_ACCOUNT_ID") {
		t.Fatalf("warning must name the missing variable, got: %q", warning)
	}
	// Never leak any configured credential value.
	for _, secret := range []string{
		cfg.Payout.IrisOperatorKey,
		cfg.Payout.IrisMerchantKey,
		cfg.Payout.IrisApproverKey,
	} {
		if secret != "" && strings.Contains(warning, secret) {
			t.Fatalf("warning must not include secret values, got: %q", warning)
		}
	}
}

func TestIrisPayoutConfigWarning_PresentOrNonIris_Empty(t *testing.T) {
	// ID present → no warning.
	if w := validIrisConfig().IrisPayoutConfigWarning(); w != "" {
		t.Fatalf("expected no warning when the bank account ID is set, got: %q", w)
	}
	// Non-Iris provider → no warning.
	sandbox := &Config{Payout: PayoutConfig{GatewayProvider: "sandbox"}}
	if w := sandbox.IrisPayoutConfigWarning(); w != "" {
		t.Fatalf("expected no warning for a non-Iris provider, got: %q", w)
	}
}

func TestValidateIrisConfiguration_RejectsMissingAndUnsafeValues(t *testing.T) {
	tests := []struct {
		name   string
		mutate func(*Config)
	}{
		{"missing merchant key", func(c *Config) { c.Payout.IrisMerchantKey = "" }},
		{"missing notification URL", func(c *Config) { c.Payout.IrisNotificationURL = "" }},
		{"missing account scheme", func(c *Config) { c.Payout.IrisAccountScheme = "" }},
		{"invalid account scheme", func(c *Config) { c.Payout.IrisAccountScheme = "unknown" }},
		{"missing operator key", func(c *Config) { c.Payout.IrisOperatorKey = "" }},
		{"http URL", func(c *Config) { c.Payout.IrisNotificationURL = "http://api.example.com/webhooks/payout" }},
		{"localhost URL", func(c *Config) { c.Payout.IrisNotificationURL = "https://localhost/webhooks/payout" }},
		{"loopback IP URL", func(c *Config) { c.Payout.IrisNotificationURL = "https://127.0.0.1/webhooks/payout" }},
		{"private IP URL", func(c *Config) { c.Payout.IrisNotificationURL = "https://10.0.0.5/webhooks/payout" }},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			cfg := validIrisConfig()
			tt.mutate(cfg)
			if err := cfg.ValidateIrisConfiguration(); err == nil {
				t.Fatal("expected validation error")
			}
		})
	}
}

func TestValidateIrisConfiguration_NonIrisProviderIgnored(t *testing.T) {
	cfg := &Config{Payout: PayoutConfig{GatewayProvider: "sandbox"}}
	if err := cfg.ValidateIrisConfiguration(); err != nil {
		t.Fatalf("non-Iris provider must not require Iris config, got: %v", err)
	}
}

// --- ValidatePayoutCompletionPath ---

func TestValidatePayoutCompletionPath_Development_NeverBlocksEvenIfUnsafe(t *testing.T) {
	cfg := &Config{
		Server: ServerConfig{Env: "development"},
		Payout: PayoutConfig{EnableWorker: true, SecretKey: ""},
	}

	if err := cfg.ValidatePayoutCompletionPath(); err != nil {
		t.Fatalf("development must never block boot on payout completion safety, got: %v", err)
	}
}

// TestValidatePayoutCompletionPath_StagingAndProduction_BlocksWhenUnsafe is
// the PASS_18S core fix: a production-like environment must refuse to boot
// with PayoutWorker enabled and no completion path.
func TestValidatePayoutCompletionPath_StagingAndProduction_BlocksWhenUnsafe(t *testing.T) {
	for _, env := range []string{"staging", "production"} {
		cfg := &Config{
			Server: ServerConfig{Env: env},
			Payout: PayoutConfig{EnableWorker: true, SecretKey: ""},
		}

		if err := cfg.ValidatePayoutCompletionPath(); err == nil {
			t.Errorf("env=%s: expected an error when PayoutWorker is enabled with no completion path", env)
		}
	}
}

// TestValidatePayoutCompletionPath_StagingAndProduction_PassesWhenSafe
// proves a genuinely configured webhook unblocks staging/production boot.
func TestValidatePayoutCompletionPath_StagingAndProduction_PassesWhenSafe(t *testing.T) {
	for _, env := range []string{"staging", "production"} {
		cfg := &Config{
			Server: ServerConfig{Env: env},
			Payout: PayoutConfig{
				EnableWorker:    true,
				IrisMerchantKey: "configured-iris-merchant-key",
				GatewayProvider: "midtrans_payout",
			},
		}

		if err := cfg.ValidatePayoutCompletionPath(); err != nil {
			t.Errorf("env=%s: expected no error with a configured webhook secret, got: %v", env, err)
		}
	}
}

// TestValidatePayoutCompletionPath_WorkerDisabled_NeverBlocks proves a
// disabled payout worker never fails this check, in any environment.
func TestValidatePayoutCompletionPath_WorkerDisabled_NeverBlocks(t *testing.T) {
	for _, env := range []string{"development", "staging", "production"} {
		cfg := &Config{
			Server: ServerConfig{Env: env},
			Payout: PayoutConfig{EnableWorker: false},
		}

		if err := cfg.ValidatePayoutCompletionPath(); err != nil {
			t.Errorf("env=%s: disabled payout worker must never block boot, got: %v", env, err)
		}
	}
}

// --- ValidatePayoutGatewayProvider environment-aware empty-provider guard ---

func TestValidatePayoutGatewayProvider_EmptyInDevelopment_DefaultsToSandbox(t *testing.T) {
	cfg := &Config{Server: ServerConfig{Env: "development"}, Payout: PayoutConfig{GatewayProvider: ""}}

	cfg.ValidatePayoutGatewayProvider() // must not panic

	if cfg.Payout.GatewayProvider != "sandbox" {
		t.Fatalf("expected empty provider to default to sandbox in development, got %q", cfg.Payout.GatewayProvider)
	}
}

// TestValidatePayoutGatewayProvider_EmptyInProductionLikeEnv_Panics is the
// PASS_18S gateway-safety fix: an unset PAYOUT_GATEWAY_PROVIDER must not
// silently become the fake sandbox gateway in staging/production.
func TestValidatePayoutGatewayProvider_EmptyInProductionLikeEnv_Panics(t *testing.T) {
	for _, env := range []string{"staging", "production"} {
		cfg := &Config{Server: ServerConfig{Env: env}, Payout: PayoutConfig{GatewayProvider: ""}}

		func() {
			defer func() {
				if r := recover(); r == nil {
					t.Errorf("env=%s: expected panic on empty PAYOUT_GATEWAY_PROVIDER", env)
				}
			}()
			cfg.ValidatePayoutGatewayProvider()
		}()
	}
}

func TestValidatePayoutGatewayProvider_UnknownProvider_AlwaysPanics(t *testing.T) {
	for _, env := range []string{"development", "staging", "production"} {
		cfg := &Config{Server: ServerConfig{Env: env}, Payout: PayoutConfig{GatewayProvider: "totally-fake-gateway"}}

		func() {
			defer func() {
				if r := recover(); r == nil {
					t.Errorf("env=%s: expected panic on unknown gateway provider", env)
				}
			}()
			cfg.ValidatePayoutGatewayProvider()
		}()
	}
}

func TestValidatePayoutGatewayProvider_ValidProvider_NeverPanics(t *testing.T) {
	for _, env := range []string{"development", "staging", "production"} {
		for _, provider := range []string{"sandbox", "midtrans_payout", "MIDTRANS_PAYOUT"} {
			cfg := &Config{Server: ServerConfig{Env: env}, Payout: PayoutConfig{GatewayProvider: provider}}
			cfg.ValidatePayoutGatewayProvider() // must not panic
		}
	}
}
