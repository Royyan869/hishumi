package repository

import (
	"os"
	"strings"
	"testing"
)

func TestCreateTxUsesCanonicalPricingColumns(t *testing.T) {
	source, err := os.ReadFile("pricing_token_repository_impl.go")
	if err != nil {
		t.Fatal(err)
	}
	code := string(source)
	for _, legacy := range []string{"max_coins_allowed", "coins_used", "coin_discount_amount"} {
		if strings.Contains(code, legacy) {
			t.Fatalf("pricing token repository references legacy column %q", legacy)
		}
	}
	if !strings.Contains(code, "discounted_product_amount") {
		t.Fatal("pricing token repository must keep discounted_product_amount")
	}
}
