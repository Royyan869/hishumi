import 'package:equatable/equatable.dart';

/// Explicit commerce restriction state for the AUTHENTICATED user.
///
/// BACKEND AUTHORITY: this is a projection of `commerce_restrictions` through
/// `GET /users/me`. The backend decides [status] using the canonical rule
/// (`restricted_until > now`); the client never recomputes it from the date.
///
/// [unknown] means the status could not be read. It must never be treated as
/// [inactive]: no active banner is shown, but the state is not a confirmed
/// "not restricted" answer.
enum CommerceRestrictionStatus { active, inactive, unknown }

/// Commerce restriction status object.
///
/// A row that still exists but has expired arrives as [inactive] with its
/// historical deadline. The object is absent when the user has never been
/// restricted.
class CommerceRestriction extends Equatable {
  final CommerceRestrictionStatus status;
  final DateTime? restrictedUntil;

  const CommerceRestriction({required this.status, this.restrictedUntil});

  /// Confirmed active restriction. Only this state may render the banner.
  bool get isActive => status == CommerceRestrictionStatus.active;

  @override
  List<Object?> get props => [status, restrictedUntil];
}
