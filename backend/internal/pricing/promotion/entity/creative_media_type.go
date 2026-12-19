package entity

// CreativeMediaType identifies the kind of uploaded asset.
type CreativeMediaType string

const (
	CreativeMediaTypeImage CreativeMediaType = "image"
	CreativeMediaTypeVideo CreativeMediaType = "video"
)

// IsValid returns true if the media type is canonical.
func (t CreativeMediaType) IsValid() bool {
	switch t {
	case CreativeMediaTypeImage, CreativeMediaTypeVideo:
		return true
	default:
		return false
	}
}

// String returns the string representation.
func (t CreativeMediaType) String() string {
	return string(t)
}
