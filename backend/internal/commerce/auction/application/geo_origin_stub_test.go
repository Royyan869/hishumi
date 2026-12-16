package application

import (
	"context"

	"github.com/google/uuid"

	addressEntity "github.com/hishumi/backend/internal/identity/address/entity"
	addressRepoTypes "github.com/hishumi/backend/internal/identity/address/repository"
	"github.com/hishumi/backend/pkg/db"
)

// stubOriginAddressRepo is a minimal AddressRepository stub for create-path
// tests: it serves one canonical primary address (GEO-1 default 34/3404) and
// no-ops the address-book lock. LockAddressBook calls are counted so tests
// can prove the create path serializes against primary changes.
type stubOriginAddressRepo struct {
	primary   *addressEntity.Address
	err       error
	lockCalls int
}

func newStubOriginAddressRepo() *stubOriginAddressRepo {
	return &stubOriginAddressRepo{
		primary: &addressEntity.Address{
			ID:           uuid.New(),
			ProvinceID:   "34",
			ProvinceName: "Daerah Istimewa Yogyakarta",
			CityID:       "3404",
			CityName:     "Kabupaten Sleman",
			IsPrimary:    true,
		},
	}
}

func (s *stubOriginAddressRepo) GetPrimaryByUserID(_ context.Context, _ db.Tx, _ uuid.UUID) (*addressEntity.Address, error) {
	if s.err != nil {
		return nil, s.err
	}
	return s.primary, nil
}

func (s *stubOriginAddressRepo) LockAddressBook(_ context.Context, _ db.Tx, _ uuid.UUID) error {
	s.lockCalls++
	return nil
}

func (s *stubOriginAddressRepo) Create(_ context.Context, _ db.Tx, _ *addressEntity.Address) error {
	return nil
}
func (s *stubOriginAddressRepo) GetByID(_ context.Context, _ db.Tx, _ uuid.UUID) (*addressEntity.Address, error) {
	return nil, nil
}
func (s *stubOriginAddressRepo) GetForUpdate(_ context.Context, _ db.Tx, _ uuid.UUID) (*addressEntity.Address, error) {
	return nil, nil
}
func (s *stubOriginAddressRepo) Update(_ context.Context, _ db.Tx, _ *addressEntity.Address) error {
	return nil
}
func (s *stubOriginAddressRepo) Delete(_ context.Context, _ db.Tx, _ uuid.UUID) error { return nil }
func (s *stubOriginAddressRepo) GetByUserID(_ context.Context, _ db.Tx, _ uuid.UUID) ([]*addressEntity.Address, error) {
	return nil, nil
}
func (s *stubOriginAddressRepo) GetByUserIDForDisplay(_ context.Context, _ db.Tx, _ uuid.UUID) ([]*addressEntity.Address, error) {
	return nil, nil
}
func (s *stubOriginAddressRepo) SetPrimary(_ context.Context, _ db.Tx, _ uuid.UUID) error { return nil }
func (s *stubOriginAddressRepo) UnsetAllPrimary(_ context.Context, _ db.Tx, _ uuid.UUID) error {
	return nil
}
func (s *stubOriginAddressRepo) CountByUserID(_ context.Context, _ db.Tx, _ uuid.UUID) (*addressRepoTypes.AddressCount, error) {
	return nil, nil
}
