package viewercontext

import (
	"context"

	"github.com/google/uuid"
	identityquery "github.com/hishumi/backend/internal/identity/query"
	"github.com/hishumi/backend/pkg/db"
)

// ResolveViewerGeography resolves the canonical viewer geography from the
// Identity owner query contract (primary address). The viewer overlay never
// issues cross-domain SQL itself; Identity owns the address/geography snapshot.
func ResolveViewerGeography(
	ctx context.Context,
	reader identityquery.Reader,
	tx db.Tx,
	viewerID uuid.UUID,
) GeographyOverlay {
	if viewerID == uuid.Nil || reader == nil {
		return NewGeographyOverlay("", "", "", false, true)
	}
	geo, err := reader.GetPrimaryAddressGeography(ctx, tx, viewerID)
	if err != nil || geo == nil || geo.CityID == "" {
		return NewGeographyOverlay("", "", "", false, true)
	}
	return NewGeographyOverlay(geo.ProvinceID, geo.CityID, geo.CityName, true, true)
}
