// Package featureflag is the single Platform-owned evaluation boundary for
// platform_configs-backed feature flags.
//
// Ownership:
//   - The canonical key/value definitions live in platform/config/catalog.
//   - This package owns storage reads, name validation, allowlist enforcement
//     for the public surface, and boolean evaluation.
//   - HTTP handlers and domain consumers call this package; no consumer or
//     handler may inspect raw platform config entities or re-interpret flag
//     values locally.
//
// Failure semantics are fail-closed: missing storage, unknown keys, non-public
// flags, wrong value types, and invalid values all return (false, error).
// Read-through evaluation intentionally performs NO caching/invalidation: every
// decision reads the current row inside the caller's transaction. Config
// mutation outbox/cache policy remains OQ-P1A-13 (OPEN/TEKNIS), so no process
// cache or invalidation mechanism is introduced here.
package featureflag

import (
	"context"
	"errors"
	"fmt"

	configcatalog "github.com/hishumi/backend/internal/platform/config/catalog"
	configentity "github.com/hishumi/backend/internal/platform/config/entity"
	"github.com/hishumi/backend/pkg/db"
)

// Canonical feature flag names owned by Platform. Consumers must use these
// constants rather than string literals.
const (
	FlagPromotionDeliveryEnabled = configcatalog.KeyPromotionDeliveryEnabled
)

var (
	// ErrUnknownFlag means the name is empty/malformed, unregistered, or a
	// normal config key that is not a feature flag.
	ErrUnknownFlag = errors.New("unknown feature flag")
	// ErrFlagNotPublic means the flag exists but is not on the public
	// feature-flag allowlist.
	ErrFlagNotPublic = errors.New("feature flag is not public")
	// ErrFlagNotConfigured means the backing platform_configs row is absent.
	ErrFlagNotConfigured = errors.New("feature flag is not configured")
	// ErrInvalidFlagConfig means the backing row has the wrong type or an
	// unknown/invalid value.
	ErrInvalidFlagConfig = errors.New("feature flag configuration is invalid")
)

// Store is the narrow Platform Config storage contract needed for evaluation.
// The canonical platform_config_repository.Repository satisfies it.
type Store interface {
	Get(ctx context.Context, tx db.Tx, key string) (*configentity.Config, error)
}

// Evaluator is the internal consumer contract for feature-flag decisions.
// It fails closed on every evaluation failure.
type Evaluator interface {
	Evaluate(ctx context.Context, tx db.Tx, name string) (bool, error)
}

// PublicEvaluator is the HTTP-facing contract for allowlisted public feature
// flags. It rejects unknown/non-allowlisted flags before touching storage.
type PublicEvaluator interface {
	EvaluatePublic(ctx context.Context, tx db.Tx, name string) (bool, error)
}

// Service is the canonical read-through feature-flag evaluator.
type Service struct {
	store Store
}

// NewService creates the canonical evaluator over the Platform Config store.
func NewService(store Store) *Service {
	return &Service{store: store}
}

var (
	_ Evaluator       = (*Service)(nil)
	_ PublicEvaluator = (*Service)(nil)
)

// IsPublicFlag reports whether name is a registered public feature flag.
// It is a pure registry check used by delivery adapters to reject unknown
// flags before opening a transaction; evaluation still happens in Service.
func IsPublicFlag(name string) bool {
	return configcatalog.IsPublicFeatureFlag(name)
}

// Evaluate resolves a registered feature flag through the canonical definition
// and current stored value. Every failure returns false with a typed error.
func (s *Service) Evaluate(ctx context.Context, tx db.Tx, name string) (bool, error) {
	def, ok := configcatalog.FeatureFlagDefinition(name)
	if !ok {
		return false, fmt.Errorf("%w: %q", ErrUnknownFlag, name)
	}
	return s.evaluateDefinition(ctx, tx, def)
}

// EvaluatePublic evaluates only allowlisted public feature flags. Unknown and
// non-public names fail closed before any storage access.
func (s *Service) EvaluatePublic(ctx context.Context, tx db.Tx, name string) (bool, error) {
	def, ok := configcatalog.FeatureFlagDefinition(name)
	if !ok {
		return false, fmt.Errorf("%w: %q", ErrUnknownFlag, name)
	}
	if !def.PublicFeatureFlag {
		return false, fmt.Errorf("%w: %q", ErrFlagNotPublic, name)
	}
	return s.evaluateDefinition(ctx, tx, def)
}

func (s *Service) evaluateDefinition(ctx context.Context, tx db.Tx, def configcatalog.Definition) (bool, error) {
	if s == nil || s.store == nil {
		return false, fmt.Errorf("%w: %s: config store is not configured", ErrFlagNotConfigured, def.Key)
	}
	cfg, err := s.store.Get(ctx, tx, def.Key)
	if err != nil {
		var notFound *configentity.ConfigNotFoundError
		if errors.As(err, &notFound) {
			return false, fmt.Errorf("%w: %s: %w", ErrFlagNotConfigured, def.Key, err)
		}
		return false, fmt.Errorf("feature flag %s config read failed: %w", def.Key, err)
	}
	if cfg == nil {
		return false, fmt.Errorf("%w: %s: empty config row", ErrFlagNotConfigured, def.Key)
	}
	value, err := cfg.TextValue()
	if err != nil {
		return false, fmt.Errorf("%w: %s: %w", ErrInvalidFlagConfig, def.Key, err)
	}
	enabled, err := configcatalog.ParseFeatureFlagValue(def.Key, value)
	if err != nil {
		return false, fmt.Errorf("%w: %s: %v", ErrInvalidFlagConfig, def.Key, err)
	}
	return enabled, nil
}
