//go:build integration

package tests

// Canonical explicit recipient contact used by integration fixtures that call
// the order-creation service directly. The backend now requires both values and
// has no username/profile fallback (Owner canonical), so every fixture must
// provide them.
func orderRecipientName() *string {
	name := "Budi Penerima"
	return &name
}

func orderRecipientPhone() *string {
	phone := "081234567890"
	return &phone
}
