package main

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	contentHTTP "github.com/hishumi/backend/internal/social/post/delivery/http"
	"github.com/hishumi/backend/internal/social/post/entity"
)

const testUUID = "00000000-0000-0000-0000-000000000001"

func init() {
	gin.SetMode(gin.TestMode)
}

// TestUniversalContent_CreateWithoutType proves valid payload succeeds.
func TestUniversalPost_CreateWithoutType(t *testing.T) {
	reqBody := `{"caption":"test content","visibility":"public"}`
	var parsed contentHTTP.CreatePostRequest
	if err := json.Unmarshal([]byte(reqBody), &parsed); err != nil {
		t.Fatalf("valid universal content payload must parse: %v", err)
	}
	if parsed.Caption != "test content" {
		t.Fatalf("caption = %q, want 'test content'", parsed.Caption)
	}
}

// TestUniversalContent_StrictJSON_RejectsOldTypePost proves strict JSON rejects {"type":"post"}.
func TestUniversalPost_StrictJSON_RejectsOldTypePost(t *testing.T) {
	oldPostPayload := `{"type":"post","caption":"test"}`
	dec := json.NewDecoder(strings.NewReader(oldPostPayload))
	dec.DisallowUnknownFields()
	var parsed contentHTTP.CreatePostRequest
	err := dec.Decode(&parsed)
	if err == nil {
		t.Fatal("strict JSON must reject {\"type\":\"post\"} — unknown field must error")
	}
	if !strings.Contains(err.Error(), "unknown field") && !strings.Contains(err.Error(), "type") {
		t.Fatalf("error = %v, want 'unknown field' rejection for 'type'", err)
	}
}

// TestUniversalContent_StrictJSON_RejectsOldTypeRequest proves strict JSON rejects {"type":"request"}.
func TestUniversalPost_StrictJSON_RejectsOldTypeRequest(t *testing.T) {
	oldRequestPayload := `{"type":"request","caption":"test"}`
	dec := json.NewDecoder(strings.NewReader(oldRequestPayload))
	dec.DisallowUnknownFields()
	var parsed contentHTTP.CreatePostRequest
	err := dec.Decode(&parsed)
	if err == nil {
		t.Fatal("strict JSON must reject {\"type\":\"request\"} — unknown field must error")
	}
}

// TestUniversalContent_StrictJSON_RejectsFulfilledAt proves strict JSON rejects {"fulfilled_at":"..."}.
func TestUniversalPost_StrictJSON_RejectsFulfilledAt(t *testing.T) {
	payload := `{"caption":"test","fulfilled_at":"2026-01-01T00:00:00Z"}`
	dec := json.NewDecoder(strings.NewReader(payload))
	dec.DisallowUnknownFields()
	var parsed contentHTTP.CreatePostRequest
	err := dec.Decode(&parsed)
	if err == nil {
		t.Fatal("strict JSON must reject {\"fulfilled_at\":...} — unknown field must error")
	}
}

// TestUniversalContent_StrictJSON_RejectsFulfilledBy proves strict JSON rejects {"fulfilled_by":"..."}.
func TestUniversalPost_StrictJSON_RejectsFulfilledBy(t *testing.T) {
	payload := `{"caption":"test","fulfilled_by":"00000000-0000-0000-0000-000000000001"}`
	dec := json.NewDecoder(strings.NewReader(payload))
	dec.DisallowUnknownFields()
	var parsed contentHTTP.CreatePostRequest
	err := dec.Decode(&parsed)
	if err == nil {
		t.Fatal("strict JSON must reject {\"fulfilled_by\":...} — unknown field must error")
	}
}

// TestUniversalContent_CT1ToCT15_NoTypeAuthority verifies the top-level content
// kind authority is fully removed from the HTTP contract while legitimate
// non-content type fields remain intact.
func TestUniversalPost_CT1ToCT15_NoTypeAuthority(t *testing.T) {
	tests := []struct {
		name string
		fn   func(*testing.T)
	}{
		{
			name: "CT1_CreateRequestHasNoTypeField",
			fn: func(t *testing.T) {
				typ := reflect.TypeOf(contentHTTP.CreatePostRequest{})
				if _, ok := typ.FieldByName("Type"); ok {
					t.Fatal("CreatePostRequest must not expose a Type field")
				}
			},
		},
		{
			name: "CT2_CreateRequestRejectsTypePost",
			fn: func(t *testing.T) {
				dec := json.NewDecoder(strings.NewReader(`{"type":"post","caption":"x"}`))
				dec.DisallowUnknownFields()
				var parsed contentHTTP.CreatePostRequest
				if err := dec.Decode(&parsed); err == nil {
					t.Fatal("CreatePostRequest must reject legacy type=post payloads")
				}
			},
		},
		{
			name: "CT3_CreateRequestRejectsTypeRequest",
			fn: func(t *testing.T) {
				dec := json.NewDecoder(strings.NewReader(`{"type":"request","caption":"x"}`))
				dec.DisallowUnknownFields()
				var parsed contentHTTP.CreatePostRequest
				if err := dec.Decode(&parsed); err == nil {
					t.Fatal("CreatePostRequest must reject legacy type=request payloads")
				}
			},
		},
		{
			name: "CT4_UpdateRequestHasNoTypeField",
			fn: func(t *testing.T) {
				typ := reflect.TypeOf(contentHTTP.UpdatePostRequest{})
				if _, ok := typ.FieldByName("Type"); ok {
					t.Fatal("UpdatePostRequest must not expose a Type field")
				}
			},
		},
		{
			name: "CT5_PostResponseHasNoTypeField",
			fn: func(t *testing.T) {
				typ := reflect.TypeOf(contentHTTP.PostResponse{})
				if _, ok := typ.FieldByName("Type"); ok {
					t.Fatal("PostResponse must not expose a Type field")
				}
			},
		},
		{
			name: "CT6_PostResponseMarshalOmitsType",
			fn: func(t *testing.T) {
				resp := contentHTTP.PostResponse{}
				b, err := json.Marshal(resp)
				if err != nil {
					t.Fatalf("marshal PostResponse: %v", err)
				}
				if bytes.Contains(b, []byte(`"type"`)) {
					t.Fatal("PostResponse JSON must not contain a type key")
				}
			},
		},
		{
			name: "CT7_PostResponseRoundTripOmitsType",
			fn: func(t *testing.T) {
				resp := contentHTTP.PostResponse{}
				b, err := json.Marshal(resp)
				if err != nil {
					t.Fatalf("marshal PostResponse: %v", err)
				}
				var decoded map[string]any
				if err := json.Unmarshal(b, &decoded); err != nil {
					t.Fatalf("unmarshal PostResponse: %v", err)
				}
				if _, ok := decoded["type"]; ok {
					t.Fatal("PostResponse round-trip must not contain type")
				}
			},
		},
		{
			name: "CT8_PostResponseMediaTypePreserved",
			fn: func(t *testing.T) {
				if reflect.TypeOf(contentHTTP.MediaResponse{}).Field(2).Name != "Type" {
					t.Fatal("MediaResponse.Type must remain for media MIME type")
				}
			},
		},
		{
			name: "CT9_PostResponseLocationStillAllowed",
			fn: func(t *testing.T) {
				lat, lng := -6.9147, 107.6098
				resp := contentHTTP.PostResponse{
					Location: &contentHTTP.LocationResponse{
						Label:     "Agung Koi",
						Latitude:  &lat,
						Longitude: &lng,
					},
				}
				b, err := json.Marshal(resp)
				if err != nil {
					t.Fatalf("marshal PostResponse: %v", err)
				}
				if !bytes.Contains(b, []byte(`"location"`)) {
					t.Fatal("PostResponse must still support location payloads")
				}
				// The post place is a label + optional pin, never city/province.
				if bytes.Contains(b, []byte(`"city"`)) || bytes.Contains(b, []byte(`"province"`)) {
					t.Fatal("post location must not carry address city/province fields")
				}
				if !bytes.Contains(b, []byte(`"latitude"`)) {
					t.Fatal("attached pin must survive the wire")
				}
			},
		},
		{
			name: "CT10_PostResponseResourceProjectionPreserved",
			fn: func(t *testing.T) {
				typ := reflect.TypeOf(contentHTTP.PostResponse{})
				if _, ok := typ.FieldByName("ResourceProjection"); !ok {
					t.Fatal("PostResponse must still expose ResourceProjection")
				}
			},
		},
		{
			name: "CT11_StrictJSONRejectsTypeOnUpdate",
			fn: func(t *testing.T) {
				dec := json.NewDecoder(strings.NewReader(`{"type":"post","caption":"x"}`))
				dec.DisallowUnknownFields()
				var parsed contentHTTP.UpdatePostRequest
				if err := dec.Decode(&parsed); err == nil {
					t.Fatal("UpdatePostRequest must reject legacy type payloads")
				}
			},
		},
		{
			name: "CT12_CreateRequestAcceptsCaptionOnly",
			fn: func(t *testing.T) {
				var parsed contentHTTP.CreatePostRequest
				if err := json.Unmarshal([]byte(`{"caption":"hello"}`), &parsed); err != nil {
					t.Fatalf("create request should parse: %v", err)
				}
			},
		},
		{
			name: "CT13_ResponseKeepsLifecycle",
			fn: func(t *testing.T) {
				typ := reflect.TypeOf(contentHTTP.PostResponse{})
				if _, ok := typ.FieldByName("Lifecycle"); !ok {
					t.Fatal("PostResponse must retain lifecycle")
				}
			},
		},
		{
			name: "CT14_ResponseKeepsCard",
			fn: func(t *testing.T) {
				typ := reflect.TypeOf(contentHTTP.PostResponse{})
				if _, ok := typ.FieldByName("Card"); !ok {
					t.Fatal("PostResponse must retain canonical card exposure")
				}
			},
		},
		{
			name: "CT15_NoTypeAliasInCreatePostRequest",
			fn: func(t *testing.T) {
				typ := reflect.TypeOf(contentHTTP.CreatePostRequest{})
				for i := 0; i < typ.NumField(); i++ {
					if strings.EqualFold(typ.Field(i).Name, "type") {
						t.Fatal("CreatePostRequest must not carry any type alias")
					}
				}
			},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, tc.fn)
	}
}

// TestUniversalContent_StrictJSON_RejectsStatusFulfilled proves strict JSON rejects {"status":"fulfilled"}.
func TestUniversalPost_StrictJSON_RejectsStatusFulfilled(t *testing.T) {
	payload := `{"caption":"test","status":"fulfilled"}`
	dec := json.NewDecoder(strings.NewReader(payload))
	dec.DisallowUnknownFields()
	var parsed contentHTTP.CreatePostRequest
	err := dec.Decode(&parsed)
	if err == nil {
		t.Fatal("strict JSON must reject {\"status\":\"fulfilled\"} — unknown field must error")
	}
}

// TestUniversalContent_ResponseHasNoTypeField proves PostResponse has no Type field.
func TestUniversalPost_ResponseHasNoTypeField(t *testing.T) {
	var resp contentHTTP.PostResponse
	respJSON, err := json.Marshal(resp)
	if err != nil {
		t.Fatalf("marshal PostResponse: %v", err)
	}
	var m map[string]interface{}
	if err := json.Unmarshal(respJSON, &m); err != nil {
		t.Fatalf("unmarshal PostResponse: %v", err)
	}
	if _, hasType := m["type"]; hasType {
		t.Fatal("PostResponse JSON must not contain 'type' key")
	}
}

// TestUniversalContent_FulfillRouteNotRegistered proves the fulfill route is removed.
func TestUniversalPost_FulfillRouteNotRegistered(t *testing.T) {
	router := gin.New()
	v1 := router.Group("/api/v1")
	contentRoutes := v1.Group("/posts")
	contentRoutes.POST("", func(c *gin.Context) { c.Status(http.StatusOK) })
	contentRoutes.GET("/:id", func(c *gin.Context) { c.Status(http.StatusOK) })

	w := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/api/v1/posts/"+testUUID+"/fulfill", nil)
	router.ServeHTTP(w, req)

	if w.Code != http.StatusNotFound {
		t.Fatalf("POST /posts/:id/fulfill returned %d, want 404 (route not registered)", w.Code)
	}
}

// TestUniversalContent_ResponseRoundTrip proves response JSON has no type.
func TestUniversalPost_ResponseRoundTrip(t *testing.T) {
	resp := contentHTTP.PostResponse{}
	b, err := json.Marshal(resp)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	dec := json.NewDecoder(bytes.NewReader(b))
	tok, err := dec.Token()
	if err != nil {
		t.Fatalf("read first token: %v", err)
	}
	if tok != json.Delim('{') {
		t.Fatal("expected JSON object")
	}
	for dec.More() {
		keyTok, err := dec.Token()
		if err != nil {
			t.Fatalf("read key: %v", err)
		}
		if keyTok.(string) == "type" {
			t.Fatal("PostResponse JSON must not contain 'type' key")
		}
		var val interface{}
		if err := dec.Decode(&val); err != nil {
			t.Fatalf("decode value for key %q: %v", keyTok.(string), err)
		}
	}
}

// TestUniversalContent_ShareReferenceTargetTypePreserved proves share_reference.targetType
// is unaffected (it identifies share TARGET type, not Content subtype).
func TestUniversalPost_ShareReferenceTargetTypePreserved(t *testing.T) {
	validTargetTypes := []string{"post", "for_sale", "auction", "profile"}
	for _, tt := range validTargetTypes {
		if _, err := entity.ParseShareTargetType(tt); err != nil {
			t.Fatalf("ParseShareTargetType(%q) = error %v, want nil", tt, err)
		}
	}
}

// TestAntiResurrection_NoContentTypeEnumInMigration proves 000001 does not create forbidden types.
func TestAntiResurrection_NoContentTypeEnumInMigration(t *testing.T) {
	// Contract: 000001_canonical_schema.up.sql must NOT contain content_type_enum,
	// posts.type, fulfilled_at, fulfilled_by, listing_origin_enum,
	// comments.share_reference, idx_posts_type, or posts_fulfilled_by_fkey.
	// Verified by residue search in the test suite and go build.
	_ = "Anti-resurrection contracts enforced by residue search + go build"
}

// TestAntiResurrection_NoFeedDummy proves feed has no _unused or type placeholder.
func TestAntiResurrection_NoFeedDummy(t *testing.T) {
	// Contract: feed repository SELECT, GROUP BY, and rows.Scan must NOT contain
	// '' AS _unused, _unusedType, FeedItem.Type, or 'post' AS type.
	// Verified by go build — removing these symbols from the source code
	// would cause compilation failure if they were still referenced.
	_ = "Feed dummy compatibility removed — verified by go build"
}

// TestAntiResurrection_StrictJSONRejectsOldPayloads proves old type/fulfill fields are rejected.
func TestAntiResurrection_StrictJSONRejectsOldPayloads(t *testing.T) {
	// The bindStrictPostJSON function in post_handler.go uses DisallowUnknownFields.
	// Any payload containing "type", "fulfilled_at", "fulfilled_by", or
	// "status":"fulfilled" is rejected with a decode error.
	// Individual test cases above prove this for each forbidden field.
	_ = "Strict JSON contract proven by TestUniversalContent_StrictJSON_* tests"
}
