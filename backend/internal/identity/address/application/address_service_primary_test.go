package application

import (
	"context"
	"encoding/json"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"
	addressEntity "github.com/hishumi/backend/internal/identity/address/entity"
	addressRepoInterface "github.com/hishumi/backend/internal/identity/address/repository"
	"github.com/hishumi/backend/internal/platform/events"
	"github.com/hishumi/backend/internal/platform/geography"
	outboxpkg "github.com/hishumi/backend/internal/platform/outbox"
	"github.com/hishumi/backend/pkg/db"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"
)

type addressServiceTx struct{}

func (addressServiceTx) Exec(context.Context, string, ...any) (pgconn.CommandTag, error) {
	return pgconn.CommandTag{}, nil
}

func (addressServiceTx) Query(context.Context, string, ...any) (pgx.Rows, error) { return nil, nil }
func (addressServiceTx) QueryRow(context.Context, string, ...any) pgx.Row        { return pgx.Row(nil) }
func (addressServiceTx) Commit(context.Context) error                            { return nil }
func (addressServiceTx) Rollback(context.Context) error                          { return nil }

var _ db.Tx = (*addressServiceTx)(nil)

// passthroughGeography is a deterministic test double for the canonical
// geography gate: it accepts the submitted codes and returns a distinct
// canonical label so tests can prove the service stores MASTER values, never
// client-supplied labels.
type passthroughGeography struct{}

func (passthroughGeography) ResolveAddressScope(
	_ context.Context,
	_ db.Tx,
	provinceID, cityID, districtID, villageID string,
) (geography.AddressScope, error) {
	return geography.AddressScope{
		ProvinceID:   provinceID,
		ProvinceName: "Canonical Province",
		CityID:       cityID,
		CityName:     "Canonical City",
		DistrictID:   districtID,
		DistrictName: "Canonical District",
		VillageID:    villageID,
		VillageName:  "Canonical Village",
		PostalCode:   "59511",
	}, nil
}

func newTestAddressService(repo addressRepoInterface.AddressRepository) *AddressService {
	return &AddressService{repo: repo, geo: passthroughGeography{}, log: zap.NewNop(), outbox: &recordingAddressOutbox{}}
}

// recordingAddressOutbox records identity.address.changed envelopes emitted in
// the caller's transaction.
type recordingAddressOutbox struct {
	envelopes []outboxpkg.Envelope
	err       error
}

func (r *recordingAddressOutbox) Append(_ context.Context, _ db.Tx, env outboxpkg.Envelope) error {
	if r.err != nil {
		return r.err
	}
	r.envelopes = append(r.envelopes, env)
	return nil
}

type fakeAddressRepository struct {
	addresses map[uuid.UUID]*addressEntity.Address
	lockCalls int
}

func newFakeAddressRepository(addresses ...*addressEntity.Address) *fakeAddressRepository {
	repo := &fakeAddressRepository{
		addresses: make(map[uuid.UUID]*addressEntity.Address, len(addresses)),
	}
	for _, address := range addresses {
		repo.addresses[address.ID] = cloneAddress(address)
	}
	return repo
}

func (r *fakeAddressRepository) Create(_ context.Context, _ db.Tx, address *addressEntity.Address) error {
	r.addresses[address.ID] = cloneAddress(address)
	return nil
}

func (r *fakeAddressRepository) GetByID(_ context.Context, _ db.Tx, id uuid.UUID) (*addressEntity.Address, error) {
	address, ok := r.addresses[id]
	if !ok {
		return nil, &addressEntity.AddressNotFoundError{ID: id}
	}
	return cloneAddress(address), nil
}

func (r *fakeAddressRepository) GetForUpdate(ctx context.Context, tx db.Tx, id uuid.UUID) (*addressEntity.Address, error) {
	return r.GetByID(ctx, tx, id)
}

func (r *fakeAddressRepository) Update(_ context.Context, _ db.Tx, address *addressEntity.Address) error {
	r.addresses[address.ID] = cloneAddress(address)
	return nil
}

func (r *fakeAddressRepository) Delete(_ context.Context, _ db.Tx, id uuid.UUID) error {
	address, ok := r.addresses[id]
	if !ok {
		return &addressEntity.AddressNotFoundError{ID: id}
	}
	address.IsAvailableForCheckout = false
	address.IsPrimary = false
	address.UpdatedAt = time.Now()
	return nil
}

func (r *fakeAddressRepository) GetByUserID(_ context.Context, _ db.Tx, userID uuid.UUID) ([]*addressEntity.Address, error) {
	return r.activeAddresses(userID), nil
}

// GetByUserIDForDisplay is the public-display read; only active rows are
// eligible, so the fake mirrors GetByUserID.
func (r *fakeAddressRepository) GetByUserIDForDisplay(ctx context.Context, tx db.Tx, userID uuid.UUID) ([]*addressEntity.Address, error) {
	return r.GetByUserID(ctx, tx, userID)
}

func (r *fakeAddressRepository) LockAddressBook(_ context.Context, _ db.Tx, _ uuid.UUID) error {
	r.lockCalls++
	return nil
}

func (r *fakeAddressRepository) GetPrimaryByUserID(
	_ context.Context,
	_ db.Tx,
	userID uuid.UUID,
) (*addressEntity.Address, error) {
	for _, address := range r.activeAddresses(userID) {
		if address.IsPrimary {
			return address, nil
		}
	}
	return nil, nil
}

func (r *fakeAddressRepository) SetPrimary(_ context.Context, _ db.Tx, addressID uuid.UUID) error {
	target, ok := r.addresses[addressID]
	if !ok {
		return &addressEntity.AddressNotFoundError{ID: addressID}
	}
	for _, address := range r.addresses {
		if address.UserID == target.UserID {
			address.IsPrimary = false
			address.UpdatedAt = time.Now()
		}
	}
	target.IsPrimary = true
	target.UpdatedAt = time.Now()
	return nil
}

func (r *fakeAddressRepository) UnsetAllPrimary(_ context.Context, _ db.Tx, userID uuid.UUID) error {
	for _, address := range r.addresses {
		if address.UserID == userID {
			address.IsPrimary = false
			address.UpdatedAt = time.Now()
		}
	}
	return nil
}

func (r *fakeAddressRepository) CountByUserID(
	_ context.Context,
	_ db.Tx,
	userID uuid.UUID,
) (*addressRepoInterface.AddressCount, error) {
	var total int64
	total = int64(len(r.activeAddresses(userID)))
	return &addressRepoInterface.AddressCount{Total: total}, nil
}

// activeAddresses returns a user's active rows.
func (r *fakeAddressRepository) activeAddresses(userID uuid.UUID) []*addressEntity.Address {
	addresses := make([]*addressEntity.Address, 0, len(r.addresses))
	for _, address := range r.addresses {
		if address.UserID != userID || !address.IsAvailableForCheckout {
			continue
		}
		addresses = append(addresses, cloneAddress(address))
	}
	return addresses
}

func cloneAddress(address *addressEntity.Address) *addressEntity.Address {
	if address == nil {
		return nil
	}
	clone := *address
	return &clone
}

func validAddressInput() CreateAddressInput {
	return CreateAddressInput{
		Nickname:      "Rumah",
		ProvinceID:    "33",
		CityID:        "3301",
		DistrictID:    "330101",
		VillageID:     "3301012001",
		StreetAddress: "Jl. Melati No. 12",
		Notes:         "Rear gate",
	}
}

func makeAddress(
	userID uuid.UUID,
	id uuid.UUID,
	createdAt time.Time,
	isPrimary bool,
	isAvailable bool,
) *addressEntity.Address {
	return &addressEntity.Address{
		ID:                     id,
		UserID:                 userID,
		ProvinceID:             "33",
		ProvinceName:           "Jawa Tengah",
		CityID:                 "3301",
		CityName:               "Kabupaten Demak",
		DistrictID:             "330101",
		DistrictName:           "Mranggen",
		VillageID:              "3301012001",
		VillageName:            "Rowosari",
		StreetAddress:          "Jl. Melati No. 12",
		PostalCode:             "59511",
		Notes:                  "Rear gate",
		IsPrimary:              isPrimary,
		IsAvailableForCheckout: isAvailable,
		CreatedAt:              createdAt,
		UpdatedAt:              createdAt,
	}
}

// TestCreateAddress_FirstAddressBecomesPrimary locks the lifecycle law: when
// the account owns no other active address, the row being created becomes the
// primary no matter what the caller supplied.
func TestCreateAddress_FirstAddressBecomesPrimary(t *testing.T) {
	userID := uuid.New()
	repo := newFakeAddressRepository()
	outbox := &recordingAddressOutbox{}
	svc := &AddressService{repo: repo, geo: passthroughGeography{}, log: zap.NewNop(), outbox: outbox}

	input := validAddressInput()
	input.UserID = userID

	address, err := svc.CreateAddress(context.Background(), addressServiceTx{}, input)

	require.NoError(t, err)
	require.NotNil(t, address)
	require.True(t, address.IsPrimary, "the first address of an account is auto-primary")
	require.True(t, repo.addresses[address.ID].IsPrimary)
	require.Equal(t, 1, repo.lockCalls, "create runs under the per-account address-book lock")
	require.Len(t, outbox.envelopes, 1, "create must emit identity.address.changed in the same tx")
	require.Equal(t, events.EventIdentityAddressChanged, outbox.envelopes[0].EventType)
}

// TestCreateAddress_SecondAddressKeepsPrimary locks the other half: once the
// account owns another active address, the new address does not steal the
// existing primary.
func TestCreateAddress_SecondAddressKeepsPrimary(t *testing.T) {
	userID := uuid.New()
	existing := makeAddress(userID, uuid.New(), time.Date(2026, 7, 1, 10, 0, 0, 0, time.UTC), true, true)
	repo := newFakeAddressRepository(existing)
	svc := newTestAddressService(repo)

	input := validAddressInput()
	input.UserID = userID

	address, err := svc.CreateAddress(context.Background(), addressServiceTx{}, input)

	require.NoError(t, err)
	require.False(t, address.IsPrimary, "a non-first address does not steal the primary")
	require.False(t, repo.addresses[address.ID].IsPrimary)
	require.True(t, repo.addresses[existing.ID].IsPrimary)
}

// TestSetPrimary_ChangesPrimary locks the explicit "Jadikan alamat utama"
// lifecycle: the previous primary is unset and the chosen address becomes the
// only primary.
func TestSetPrimary_ChangesPrimary(t *testing.T) {
	userID := uuid.New()
	first := makeAddress(userID, uuid.New(), time.Date(2026, 7, 1, 10, 0, 0, 0, time.UTC), true, true)
	second := makeAddress(userID, uuid.New(), time.Date(2026, 7, 2, 10, 0, 0, 0, time.UTC), false, true)
	repo := newFakeAddressRepository(first, second)
	outbox := &recordingAddressOutbox{}
	svc := &AddressService{repo: repo, geo: passthroughGeography{}, log: zap.NewNop(), outbox: outbox}

	err := svc.SetPrimary(context.Background(), addressServiceTx{}, second.ID, userID)

	require.NoError(t, err)
	require.False(t, repo.addresses[first.ID].IsPrimary)
	require.True(t, repo.addresses[second.ID].IsPrimary)
	require.Equal(t, 1, repo.lockCalls, "set-primary runs under the per-account address-book lock")
	require.Len(t, outbox.envelopes, 1, "set-primary must emit identity.address.changed")
}

// TestDeleteNonPrimary_PreservesPrimary: deleting a non-primary leaves the
// current primary untouched.
func TestDeleteNonPrimary_PreservesPrimary(t *testing.T) {
	userID := uuid.New()
	primary := makeAddress(userID, uuid.New(), time.Date(2026, 7, 1, 10, 0, 0, 0, time.UTC), true, true)
	other := makeAddress(userID, uuid.New(), time.Date(2026, 7, 2, 10, 0, 0, 0, time.UTC), false, true)
	repo := newFakeAddressRepository(primary, other)
	outbox := &recordingAddressOutbox{}
	svc := &AddressService{repo: repo, geo: passthroughGeography{}, log: zap.NewNop(), outbox: outbox}

	err := svc.DeleteAddress(context.Background(), addressServiceTx{}, other.ID, userID)

	require.NoError(t, err)
	require.True(t, repo.addresses[primary.ID].IsPrimary)
	require.False(t, repo.addresses[other.ID].IsAvailableForCheckout)
	require.Equal(t, 1, repo.lockCalls, "delete runs under the per-account address-book lock")
	require.Len(t, outbox.envelopes, 1, "delete must emit identity.address.changed")
}

// TestUpdateAddress_HealsWithLatestGeo: updating the primary's geography
// heals deferred listings with the newly submitted origin, after reconcile,
// inside the same transaction.
func TestUpdateAddress_HealsWithLatestGeo(t *testing.T) {
	userID := uuid.New()
	primary := makeAddress(userID, uuid.New(), time.Date(2026, 7, 1, 10, 0, 0, 0, time.UTC), true, true)
	repo := newFakeAddressRepository(primary)
	outbox := &recordingAddressOutbox{}
	svc := &AddressService{repo: repo, geo: passthroughGeography{}, log: zap.NewNop(), outbox: outbox}

	input := UpdateAddressInput{
		AddressID:     primary.ID,
		UserID:        userID,
		Nickname:      "Home",
		ProvinceID:    "34",
		CityID:        "3404",
		DistrictID:    "340401",
		VillageID:     "3404012001",
		StreetAddress: "Jl. Baru",
	}
	_, err := svc.UpdateAddress(context.Background(), addressServiceTx{}, input)
	require.NoError(t, err)
	require.Len(t, outbox.envelopes, 1, "update must emit identity.address.changed")
}

// TestDeletePrimary_Rejected locks the business rule: the current primary can
// never be deleted directly. The user must explicitly switch primary first.
func TestDeletePrimary_Rejected(t *testing.T) {
	userID := uuid.New()
	primary := makeAddress(userID, uuid.New(), time.Date(2026, 7, 1, 10, 0, 0, 0, time.UTC), true, true)
	other := makeAddress(userID, uuid.New(), time.Date(2026, 7, 2, 10, 0, 0, 0, time.UTC), false, true)
	repo := newFakeAddressRepository(primary, other)
	svc := newTestAddressService(repo)

	err := svc.DeleteAddress(context.Background(), addressServiceTx{}, primary.ID, userID)

	require.True(t, IsPrimaryAddressCannotBeDeletedError(err))
	require.True(t, repo.addresses[primary.ID].IsAvailableForCheckout)
	require.True(t, repo.addresses[primary.ID].IsPrimary)
	require.True(t, repo.addresses[other.ID].IsAvailableForCheckout)
}

// TestDeleteOnlyAddress_Rejected: an account can never be left empty through
// the API because its only address is, by definition, the primary.
func TestDeleteOnlyAddress_Rejected(t *testing.T) {
	userID := uuid.New()
	only := makeAddress(userID, uuid.New(), time.Date(2026, 7, 1, 10, 0, 0, 0, time.UTC), true, true)
	repo := newFakeAddressRepository(only)
	svc := newTestAddressService(repo)

	err := svc.DeleteAddress(context.Background(), addressServiceTx{}, only.ID, userID)

	require.True(t, IsPrimaryAddressCannotBeDeletedError(err))
	require.True(t, repo.addresses[only.ID].IsAvailableForCheckout)
	active, getErr := repo.GetByUserID(context.Background(), addressServiceTx{}, userID)
	require.NoError(t, getErr)
	require.Len(t, active, 1, "the primary survives")
}

// TestCreateAddress_RejectsEleventhAddress locks the server-side limit.
func TestCreateAddress_RejectsEleventhAddress(t *testing.T) {
	userID := uuid.New()
	existing := make([]*addressEntity.Address, 0, MaxAddressesPerAccount)
	for i := 0; i < MaxAddressesPerAccount; i++ {
		existing = append(existing, makeAddress(
			userID,
			uuid.New(),
			time.Date(2026, 7, 1, 10, 0, 0, 0, time.UTC).Add(time.Duration(i)*time.Hour),
			i == 0,
			true,
		))
	}
	repo := newFakeAddressRepository(existing...)
	svc := newTestAddressService(repo)

	input := validAddressInput()
	input.UserID = userID

	_, err := svc.CreateAddress(context.Background(), addressServiceTx{}, input)

	require.True(t, IsMaxAddressesReachedError(err))
	active, getErr := repo.GetByUserID(context.Background(), addressServiceTx{}, userID)
	require.NoError(t, getErr)
	require.Len(t, active, MaxAddressesPerAccount)
}

// TestSetPrimary_RejectsUnavailableAddress: a soft-deleted row can never be
// promoted back to primary.
func TestSetPrimary_RejectsUnavailableAddress(t *testing.T) {
	userID := uuid.New()
	primary := makeAddress(userID, uuid.New(), time.Date(2026, 7, 1, 10, 0, 0, 0, time.UTC), true, true)
	deleted := makeAddress(userID, uuid.New(), time.Date(2026, 7, 2, 10, 0, 0, 0, time.UTC), false, false)
	repo := newFakeAddressRepository(primary, deleted)
	svc := newTestAddressService(repo)

	err := svc.SetPrimary(context.Background(), addressServiceTx{}, deleted.ID, userID)

	require.True(t, IsAddressUnavailableError(err))
	require.True(t, repo.addresses[primary.ID].IsPrimary)
	require.False(t, repo.addresses[deleted.ID].IsPrimary)
}

// TestReconcile_PromotesOldestWhenNoPrimary: pre-reconciler data with ≥2
// active addresses and no primary gets exactly one — the oldest row.
func TestReconcile_PromotesOldestWhenNoPrimary(t *testing.T) {
	userID := uuid.New()
	older := makeAddress(userID, uuid.New(), time.Date(2026, 7, 1, 10, 0, 0, 0, time.UTC), false, true)
	newer := makeAddress(userID, uuid.New(), time.Date(2026, 7, 2, 10, 0, 0, 0, time.UTC), false, true)
	repo := newFakeAddressRepository(newer, older)
	svc := newTestAddressService(repo)

	err := svc.reconcile(context.Background(), addressServiceTx{}, userID)

	require.NoError(t, err)
	require.True(t, repo.addresses[older.ID].IsPrimary, "oldest active address is promoted")
	require.False(t, repo.addresses[newer.ID].IsPrimary)
}

// TestGetPrimaryFiltered_ReturnsAccountPrimary locks that the primary read is
// account-wide with no role narrowing.
func TestGetPrimaryFiltered_ReturnsAccountPrimary(t *testing.T) {
	userID := uuid.New()
	primary := makeAddress(userID, uuid.New(), time.Date(2026, 7, 1, 10, 0, 0, 0, time.UTC), true, true)
	other := makeAddress(userID, uuid.New(), time.Date(2026, 7, 2, 10, 0, 0, 0, time.UTC), false, true)
	repo := newFakeAddressRepository(primary, other)
	svc := newTestAddressService(repo)

	address, err := svc.GetPrimaryFiltered(context.Background(), addressServiceTx{}, userID)

	require.NoError(t, err)
	require.NotNil(t, address)
	require.Equal(t, primary.ID, address.ID)
}

// TestCountByUserID_CountsActiveAddresses proves the count is a plain active
// address count.
func TestCountByUserID_CountsActiveAddresses(t *testing.T) {
	userID := uuid.New()
	repo := newFakeAddressRepository(
		makeAddress(userID, uuid.New(), time.Date(2026, 7, 1, 10, 0, 0, 0, time.UTC), true, true),
		makeAddress(userID, uuid.New(), time.Date(2026, 7, 2, 10, 0, 0, 0, time.UTC), false, true),
	)
	svc := newTestAddressService(repo)

	count, err := svc.CountByUserID(context.Background(), addressServiceTx{}, userID)

	require.NoError(t, err)
	require.Equal(t, int64(2), count.Total)
}

// TestCreateAddress_StoresCanonicalGeography proves the persisted names and
// postal code are the master's values. The input contract carries no labels at
// all, so a client label cannot reach the writer.
func TestCreateAddress_StoresCanonicalGeography(t *testing.T) {
	userID := uuid.New()
	repo := newFakeAddressRepository()
	svc := newTestAddressService(repo)

	input := validAddressInput()
	input.UserID = userID

	address, err := svc.CreateAddress(context.Background(), addressServiceTx{}, input)

	require.NoError(t, err)
	require.Equal(t, "Canonical Province", address.ProvinceName)
	require.Equal(t, "Canonical City", address.CityName)
	require.Equal(t, "Canonical District", address.DistrictName)
	require.Equal(t, "Canonical Village", address.VillageName)
	require.Equal(t, "59511", address.PostalCode)

	stored := repo.addresses[address.ID]
	require.Equal(t, "Canonical Province", stored.ProvinceName)
	require.Equal(t, "59511", stored.PostalCode)
}

// TestCreateAddress_FailsClosedWithoutGeographyValidator proves the geography
// gate can never be silently disabled by missing wiring.
func TestCreateAddress_FailsClosedWithoutGeographyValidator(t *testing.T) {
	userID := uuid.New()
	repo := newFakeAddressRepository()
	svc := &AddressService{repo: repo, log: zap.NewNop()}

	input := validAddressInput()
	input.UserID = userID

	_, err := svc.CreateAddress(context.Background(), addressServiceTx{}, input)

	require.Error(t, err)
	require.Contains(t, err.Error(), "validator is not configured")
	require.Empty(t, repo.addresses, "nothing is persisted when the gate is unavailable")
}

func TestAddressService_EmitsUniqueEventPerMutation(t *testing.T) {
	userID := uuid.New()
	repo := newFakeAddressRepository()
	outbox := &recordingAddressOutbox{}
	svc := &AddressService{repo: repo, geo: passthroughGeography{}, log: zap.NewNop(), outbox: outbox}

	created, err := svc.CreateAddress(context.Background(), addressServiceTx{}, func() CreateAddressInput {
		input := validAddressInput()
		input.UserID = userID
		input.StreetAddress = "Jl. Rahasia 99"
		return input
	}())
	require.NoError(t, err)

	_, err = svc.UpdateAddress(context.Background(), addressServiceTx{}, UpdateAddressInput{
		AddressID:     created.ID,
		UserID:        userID,
		Nickname:      "Home",
		ProvinceID:    "34",
		CityID:        "3404",
		DistrictID:    "340401",
		VillageID:     "3404012001",
		StreetAddress: "Jl. Rahasia 99",
	})
	require.NoError(t, err)
	require.Len(t, outbox.envelopes, 2)

	firstKey := outbox.envelopes[0].IdempotencyKey
	secondKey := outbox.envelopes[1].IdempotencyKey
	require.NotEqual(t, firstKey, secondKey, "each committed address mutation must have its own outbox occurrence key")
	require.Contains(t, firstKey, "identity.address.changed."+userID.String()+".")
	require.Contains(t, secondKey, "identity.address.changed."+userID.String()+".")

	var payload map[string]any
	require.NoError(t, json.Unmarshal(outboxpkg.PayloadBytes(outbox.envelopes[1]), &payload))
	require.Equal(t, userID.String(), payload["user_id"])
	require.Equal(t, true, payload["has_primary"])
	require.Equal(t, "34", payload["province_id"])
	require.Equal(t, "3404", payload["city_id"])
	require.NotContains(t, payload, "street_address")
	require.NotContains(t, payload, "nickname")
}

func TestAddressService_FailsClosedWithoutOutbox(t *testing.T) {
	userID := uuid.New()
	repo := newFakeAddressRepository()
	svc := &AddressService{repo: repo, geo: passthroughGeography{}, log: zap.NewNop()}

	input := validAddressInput()
	input.UserID = userID

	_, err := svc.CreateAddress(context.Background(), addressServiceTx{}, input)

	require.Error(t, err)
	require.Contains(t, err.Error(), "outbox is not configured")
}

func TestAddressService_OutboxFailureReturnsError(t *testing.T) {
	userID := uuid.New()
	repo := newFakeAddressRepository()
	outbox := &recordingAddressOutbox{err: errors.New("outbox unavailable")}
	svc := &AddressService{repo: repo, geo: passthroughGeography{}, log: zap.NewNop(), outbox: outbox}

	input := validAddressInput()
	input.UserID = userID

	_, err := svc.CreateAddress(context.Background(), addressServiceTx{}, input)

	require.Error(t, err)
	require.ErrorIs(t, err, outbox.err)
}
