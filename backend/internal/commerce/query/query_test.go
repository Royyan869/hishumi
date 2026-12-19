package query

import "testing"

func TestFirstMediaURL_StringArray(t *testing.T) {
	raw := []byte(`["https://img.example.com/1.jpg", "https://img.example.com/2.jpg"]`)
	if got := firstMediaURL(raw); got != "https://img.example.com/1.jpg" {
		t.Fatalf("firstMediaURL(string array) = %q", got)
	}
}

func TestFirstMediaURL_ObjectArray(t *testing.T) {
	raw := []byte(`[{"url":"https://img.example.com/1.jpg","type":"image"}]`)
	if got := firstMediaURL(raw); got != "https://img.example.com/1.jpg" {
		t.Fatalf("firstMediaURL(object array) = %q", got)
	}
}

func TestFirstMediaURL_Empty(t *testing.T) {
	if got := firstMediaURL(nil); got != "" {
		t.Fatalf("firstMediaURL(nil) = %q", got)
	}
	if got := firstMediaURL([]byte("[]")); got != "" {
		t.Fatalf("firstMediaURL(empty array) = %q", got)
	}
}
