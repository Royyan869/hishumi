package application

import (
	"context"
	"errors"
	"testing"

	geographyPlatform "github.com/hishumi/backend/internal/platform/geography"
	"github.com/stretchr/testify/require"
)

type fakeGeographyRepository struct {
	geographyPlatform.Repository
	byCode map[string]*geographyPlatform.Entity
	err    error
	calls  []string
}

func (f *fakeGeographyRepository) GetByCode(
	_ context.Context,
	_ geographyPlatform.Querier,
	code string,
) (*geographyPlatform.Entity, error) {
	f.calls = append(f.calls, code)
	if f.err != nil {
		return nil, f.err
	}
	entity, ok := f.byCode[code]
	if !ok {
		return nil, geographyPlatform.ErrGeographyNotFound
	}
	return entity, nil
}

func TestCanonicalizeCityIDs_UsesPlatformGeographyContract(t *testing.T) {
	provinceID := "32"
	repo := &fakeGeographyRepository{
		byCode: map[string]*geographyPlatform.Entity{
			"3273": {
				Code:       "3273",
				Level:      geographyPlatform.LevelRegency,
				Name:       "Kota Bandung",
				ParentCode: &provinceID,
			},
		},
	}
	svc := &PromotionContractService{canonicalGeography: repo}

	geos, err := svc.canonicalizeCityIDs(
		context.Background(),
		nil,
		[]string{" 3273 ", "3273"},
	)
	require.NoError(t, err)
	require.Len(t, geos, 1)
	require.Equal(t, "3273", geos[0].CityID)
	require.Equal(t, "Kota Bandung", geos[0].CityName)
	require.Equal(t, "32", geos[0].ProvinceID)
	require.Equal(t, []string{"3273"}, repo.calls)
}

func TestCanonicalizeCityIDs_FailClosedOnMissingOrWrongLevel(t *testing.T) {
	tests := map[string]struct {
		repo geographyPlatform.Repository
		code string
	}{
		"nil contract": {
			repo: nil,
			code: "3273",
		},
		"unknown code": {
			repo: &fakeGeographyRepository{byCode: map[string]*geographyPlatform.Entity{}},
			code: "9999",
		},
		"wrong level": {
			repo: &fakeGeographyRepository{byCode: map[string]*geographyPlatform.Entity{
				"32": {
					Code:  "32",
					Level: geographyPlatform.LevelProvince,
					Name:  "Jawa Barat",
				},
			}},
			code: "32",
		},
		"missing parent": {
			repo: &fakeGeographyRepository{byCode: map[string]*geographyPlatform.Entity{
				"3273": {
					Code:  "3273",
					Level: geographyPlatform.LevelRegency,
					Name:  "Kota Bandung",
				},
			}},
			code: "3273",
		},
	}

	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			svc := &PromotionContractService{canonicalGeography: tc.repo}
			_, err := svc.canonicalizeCityIDs(context.Background(), nil, []string{tc.code})
			require.Error(t, err)
		})
	}
}

func TestCanonicalizeCityIDs_PropagatesRepositoryFailure(t *testing.T) {
	repo := &fakeGeographyRepository{err: errors.New("db unavailable")}
	svc := &PromotionContractService{canonicalGeography: repo}
	_, err := svc.canonicalizeCityIDs(context.Background(), nil, []string{"3273"})
	require.ErrorContains(t, err, "db unavailable")
	require.NotErrorIs(t, err, geographyPlatform.ErrGeographyNotFound)
}
