package shared

import (
	"context"
	"errors"
	"testing"

	"github.com/google/uuid"
	addressEntity "github.com/hishumi/backend/internal/identity/address/entity"
	addressRepo "github.com/hishumi/backend/internal/identity/address/repository"
	"github.com/hishumi/backend/pkg/db"
)

// lockOrderAddressRepo records the order of lock vs read calls to prove the
// GEO-1 concurrency contract: the address book is locked BEFORE the primary
// is read.
type lockOrderAddressRepo struct {
	addressRepo.AddressRepository

	primary   *addressEntity.Address
	lookupErr error
	lockErr   error
	calls     []string
}

func (r *lockOrderAddressRepo) LockAddressBook(_ context.Context, _ db.Tx, _ uuid.UUID) error {
	r.calls = append(r.calls, "lock")
	if r.lockErr != nil {
		return r.lockErr
	}
	return nil
}

func (r *lockOrderAddressRepo) GetPrimaryByUserID(_ context.Context, _ db.Tx, _ uuid.UUID) (*addressEntity.Address, error) {
	r.calls = append(r.calls, "read")
	if r.lookupErr != nil {
		return nil, r.lookupErr
	}
	return r.primary, nil
}

func validPrimary() *addressEntity.Address {
	return &addressEntity.Address{
		ID:                     uuid.New(),
		ProvinceID:             "34",
		CityID:                 "3404",
		IsPrimary:              true,
		IsAvailableForCheckout: true,
	}
}

func TestResolveListingOriginForWrite_LocksBeforeReading(t *testing.T) {
	repo := &lockOrderAddressRepo{primary: validPrimary()}

	prov, city, err := ResolveListingOriginForWrite(context.Background(), stubTx{}, repo, uuid.New())
	if err != nil {
		t.Fatalf("ResolveListingOriginForWrite() error = %v", err)
	}
	if prov != "34" || city != "3404" {
		t.Fatalf("ResolveListingOriginForWrite() = (%q, %q), want (34, 3404)", prov, city)
	}
	if len(repo.calls) != 2 || repo.calls[0] != "lock" || repo.calls[1] != "read" {
		t.Fatalf("call order = %v, want [lock read]: the book must be locked before the primary is read", repo.calls)
	}
}

func TestResolveListingOriginForWrite_NoValidPrimary(t *testing.T) {
	blankProvince := validPrimary()
	blankProvince.ProvinceID = ""
	blankCity := validPrimary()
	blankCity.CityID = ""

	cases := []struct {
		name string
		repo *lockOrderAddressRepo
	}{
		{"nil primary", &lockOrderAddressRepo{}},
		{"blank province", &lockOrderAddressRepo{primary: blankProvince}},
		{"blank city", &lockOrderAddressRepo{primary: blankCity}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, _, err := ResolveListingOriginForWrite(context.Background(), stubTx{}, tc.repo, uuid.New())
			if !errors.Is(err, ErrListingOriginNotConfigured) {
				t.Fatalf("ResolveListingOriginForWrite() error = %v, want ErrListingOriginNotConfigured", err)
			}
		})
	}
}

func TestResolveListingOriginForWrite_LookupErrorIsInfraError(t *testing.T) {
	repo := &lockOrderAddressRepo{lookupErr: errors.New("db down")}

	_, _, err := ResolveListingOriginForWrite(context.Background(), stubTx{}, repo, uuid.New())
	if err == nil {
		t.Fatal("ResolveListingOriginForWrite() = nil on lookup failure, want infrastructure error")
	}
	if errors.Is(err, ErrListingOriginNotConfigured) {
		t.Fatalf("lookup failure must NOT map to origin-not-configured (got %v): infra errors must stay visible", err)
	}
}

func TestResolveListingOriginForWrite_NilRepoFailsClosed(t *testing.T) {
	_, _, err := ResolveListingOriginForWrite(context.Background(), stubTx{}, nil, uuid.New())
	if err == nil {
		t.Fatal("ResolveListingOriginForWrite() = nil with nil repo, want infrastructure error")
	}
	if errors.Is(err, ErrListingOriginNotConfigured) {
		t.Fatalf("nil repo must NOT map to origin-not-configured (got %v): a missing repository is infrastructure failure, never business-invalid origin", err)
	}
}

func TestResolveListingOriginForWrite_LockFailureIsInfraError(t *testing.T) {
	repo := &lockOrderAddressRepo{primary: validPrimary(), lockErr: errors.New("advisory lock failed")}

	_, _, err := ResolveListingOriginForWrite(context.Background(), stubTx{}, repo, uuid.New())
	if err == nil {
		t.Fatal("ResolveListingOriginForWrite() = nil, want lock failure")
	}
	if errors.Is(err, ErrListingOriginNotConfigured) {
		t.Fatalf("lock failure must NOT map to origin-not-configured (got %v): infra errors must stay visible", err)
	}
}
