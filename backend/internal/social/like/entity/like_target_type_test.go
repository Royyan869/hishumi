package entity

import "testing"

func TestIsValidTargetType_CanonicalPostAndCommentOnly(t *testing.T) {
	tests := []struct {
		name       string
		targetType TargetType
		want       bool
	}{
		{name: "post", targetType: TargetTypePost, want: true},
		{name: "comment", targetType: TargetTypeComment, want: true},
		{name: "content alias", targetType: TargetType("content"), want: false},
		{name: "unknown", targetType: TargetType("collection"), want: false},
		{name: "empty", targetType: TargetType(""), want: false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := IsValidTargetType(tt.targetType); got != tt.want {
				t.Fatalf("IsValidTargetType(%q) = %v, want %v", tt.targetType, got, tt.want)
			}
		})
	}
}

func TestTargetType_CanonicalWireValues(t *testing.T) {
	if TargetTypePost != "post" {
		t.Fatalf("TargetTypePost = %q, want %q", TargetTypePost, "post")
	}
	if TargetTypeComment != "comment" {
		t.Fatalf("TargetTypeComment = %q, want %q", TargetTypeComment, "comment")
	}
}
