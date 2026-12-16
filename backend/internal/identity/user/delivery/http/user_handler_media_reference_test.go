package http

import (
	"strings"
	"testing"

	"github.com/google/uuid"

	"github.com/hishumi/backend/internal/platform/mediaresolve"
)

// TestIdentityMediaReferenceValidators locks the versioned, caller-owned
// storage-key contract for identity media (avatar + cover) and the explicit
// rejection of the retired fixed-key namespace and the absence of an identity
// key fallback escape.
//
// Design contract (approved by owner):
//   - avatar: images/avatars/{userID}/{version}.jpg|.png  (member of the media
//     bucket, immutable object per upload — CDN links therefore bust every
//     cache by construction)
//   - cover:  images/profile-covers/{userID}/{version}.jpg (jpeg only)
//   - caller cannot claim another user's key, traverse up, or smuggle a
//     nested path; the first filename character is never '.' or '-'
//   - legacy fixed keys (images/avatars/{userID}.jpg) are REJECTED on write
//   - absolute URLs are accepted (backfill/legacy, external references)
func TestIdentityMediaReferenceValidators(t *testing.T) {
	userID := uuid.MustParse("62d7e998-f5d8-4486-be84-63d81f9c0e6f")
	otherID := uuid.MustParse("11111111-2222-3333-4444-555555555555")
	ver := "1699999999999"

	avatarOK := []string{
		"images/avatars/" + userID.String() + "/" + ver + ".jpg",
		"images/avatars/" + userID.String() + "/" + ver + ".png",
		"images/avatars/" + userID.String() + "/1A2_b-c.jpg",
		"https://example.com/legacy-avatar.jpg",
	}
	avatarBad := []string{
		"images/avatars/" + userID.String() + ".jpg",        // retired fixed key
		"images/avatars/" + otherID.String() + "/" + ver + ".jpg", // another user's key
		"images/avatars/" + userID.String() + "/" + ver + ".gif",  // wrong ext
		"images/avatars/" + userID.String() + "/sub/dir/" + ver + ".jpg", // nested path
		"images/avatars/" + userID.String() + "/../escape.jpg",    // traversal
		"images/profile-covers/" + userID.String() + "/" + ver + ".jpg",  // cover namespace
		"images/stores/" + userID.String() + ".jpg",              // store namespace
		"not-a-url-not-a-key",
		"images/avatars/" + userID.String(),                      // missing filename
		"images/avatars/" + userID.String() + "/" + strings.Repeat("a", 300) + ".jpg", // too long
	}
	coverOK := []string{
		"images/profile-covers/" + userID.String() + "/" + ver + ".jpg",
		"https://example.com/legacy-cover.jpg",
	}
	coverBad := []string{
		"images/profile-covers/" + userID.String() + ".jpg",       // retired fixed key
		"images/profile-covers/" + otherID.String() + "/" + ver + ".jpg",
		"images/profile-covers/" + userID.String() + "/" + ver + ".png", // cover is jpeg-only
		"images/profile-covers/" + userID.String() + "/" + ver + ".webp",
		"images/avatars/" + userID.String() + "/" + ver + ".jpg",        // avatar namespace
		"images/profile-covers/" + userID.String() + "/../../etc/passwd.jpg", // traversal
		"images/profile-covers/" + userID.String() + "/" + ver + "/extra.jpg", // nested path
	}

	for _, tc := range avatarOK {
		t.Run("avatar OK: "+tc, func(t *testing.T) {
			if err := validateAvatarReference(tc, userID); err != nil {
				t.Fatalf("validateAvatarReference(%q) = %v; want nil", tc, err)
			}
		})
	}
	for _, tc := range avatarBad {
		t.Run("avatar BAD: "+tc, func(t *testing.T) {
			if err := validateAvatarReference(tc, userID); err == nil {
				t.Fatalf("validateAvatarReference(%q) = nil; want rejection", tc)
			}
		})
	}
	for _, tc := range coverOK {
		t.Run("cover OK: "+tc, func(t *testing.T) {
			if err := validateCoverPhotoReference(tc, userID); err != nil {
				t.Fatalf("validateCoverPhotoReference(%q) = %v; want nil", tc, err)
			}
		})
	}
	for _, tc := range coverBad {
		t.Run("cover BAD: "+tc, func(t *testing.T) {
			if err := validateCoverPhotoReference(tc, userID); err == nil {
				t.Fatalf("validateCoverPhotoReference(%q) = nil; want rejection", tc)
			}
		})
	}
}

// TestIsOwnedVersionedIdentityKey exercises the shared authority used by both
// the profile PATCH validators and the media-upload allowlist.
func TestIsOwnedVersionedIdentityKey(t *testing.T) {
	userID := uuid.MustParse("62d7e998-f5d8-4486-be84-63d81f9c0e6f")

	if !mediaresolve.IsOwnedVersionedIdentityKey("images/avatars/"+userID.String()+"/1699999999999.png", userID, true) {
		t.Fatal("versioned avatar key must be accepted")
	}
	if !mediaresolve.IsOwnedVersionedIdentityKey("images/profile-covers/"+userID.String()+"/1699999999999.jpg", userID, false) {
		t.Fatal("versioned cover key must be accepted")
	}
	if mediaresolve.IsOwnedVersionedIdentityKey("images/profile-covers/"+userID.String()+"/1699999999999.png", userID, false) {
		t.Fatal("cover namespace is jpeg-only")
	}
	if mediaresolve.IsOwnedVersionedIdentityKey("images/avatars/"+userID.String()+"/", userID, true) {
		t.Fatal("missing filename segment must be rejected")
	}
	if mediaresolve.IsOwnedVersionedIdentityKey("images/avatars/"+userID.String()+"/.hidden.jpg", userID, true) {
		t.Fatal("leading dot filename must be rejected")
	}
	if mediaresolve.IsOwnedVersionedIdentityKey("images/avatars//1699999999999.jpg", userID, true) {
		t.Fatal("empty user segment must be rejected")
	}
	if mediaresolve.IsOwnedVersionedIdentityKey("images/avatars/"+userID.String()+"/"+"a/b.jpg", userID, true) {
		t.Fatal("nested path must be rejected")
	}
	if mediaresolve.IsOwnedVersionedIdentityKey("images/avatars/"+userID.String()+"/"+strings.Repeat("a", 200)+".jpg", userID, true) {
		t.Fatal("oversized filename must be rejected")
	}
}
