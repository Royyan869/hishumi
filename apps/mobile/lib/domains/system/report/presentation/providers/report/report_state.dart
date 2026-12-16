/// Report State
///
/// State management for report functionality.
library;

import 'package:hishumi/domains/system/report/domain/entities/entities.dart';

/// Typed user-report submit failure codes. Presentation owns the copy.
enum ReportSubmitFailure {
  unsupportedType,
  invalidRequest,
  loginRequired,
  alreadyReported,
  targetNotFound,
  submitFailed,
}

/// Report Actions State
class ReportActionsState {
  final bool isLoading;

  /// Typed submit failure. The screen resolves copy from the catalog.
  final ReportSubmitFailure? failure;

  const ReportActionsState({this.isLoading = false, this.failure});

  ReportActionsState copyWith({bool? isLoading, ReportSubmitFailure? failure}) {
    return ReportActionsState(
      isLoading: isLoading ?? this.isLoading,
      failure: failure,
    );
  }
}

/// Report List State (for user reports)
class ReportListState {
  final List<Report> reports;
  final bool isLoading;

  /// True when the last list load/refresh failed. The screen renders a
  /// generic error surface; the raw message is never shown.
  final bool hasError;

  const ReportListState({
    this.reports = const [],
    this.isLoading = false,
    this.hasError = false,
  });

  ReportListState copyWith({
    List<Report>? reports,
    bool? isLoading,
    bool? hasError,
  }) {
    return ReportListState(
      reports: reports ?? this.reports,
      isLoading: isLoading ?? this.isLoading,
      hasError: hasError ?? this.hasError,
    );
  }
}
