package entity

// TransportType represents the general transportation category.
type TransportType string

const (
	// TransportTrain represents train-based shipping.
	TransportTrain TransportType = "train"
	// TransportBus represents bus-based shipping.
	TransportBus TransportType = "bus"
	// TransportTravel represents travel/shuttle-based shipping.
	TransportTravel TransportType = "travel"
	// TransportPlane represents air freight shipping.
	TransportPlane TransportType = "plane"
	// TransportCustom represents other/custom transport types.
	TransportCustom TransportType = "custom"
)

// IsValid reports whether the transport type is one of the canonical values.
// This is the SINGLE transport vocabulary gate: sellers, quotes and any other
// producer must use the same five values.
func (t TransportType) IsValid() bool {
	switch t {
	case TransportTrain, TransportBus, TransportTravel, TransportPlane, TransportCustom:
		return true
	}
	return false
}
