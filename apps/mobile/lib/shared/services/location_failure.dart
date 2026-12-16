/// Machine-readable location-service failures.
///
/// The service never produces display copy; a presentation consumer resolves
/// these through the catalog when it needs to show one.
enum LocationFailure {
  serviceDisabled,
  permissionDenied,
  permissionDeniedForever,
  locationUnavailable,
  addressNotFound,
  addressLookupFailed,
}
