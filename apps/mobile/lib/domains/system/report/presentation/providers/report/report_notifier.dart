/// Report Notifier
///
/// Riverpod Notifier for report functionality.
/// Replaces UseCase layer - contains business logic orchestration.
///
/// IDENTITY AUTHORITY: the reporter identity is the canonical
/// [currentUserIdProvider] from shared auth (fails closed to `''` during
/// loading / logged-out / degraded states). There is no report-specific
/// identity provider.
library;

import 'package:riverpod/riverpod.dart';

import 'package:hishumi/domains/system/report/data/data.dart'
    show ReportRepositoryException;
import 'package:hishumi/domains/system/report/domain/entities/entities.dart';
import 'package:hishumi/domains/system/report/domain/repositories/report_repository.dart';
import 'package:hishumi/domains/system/report/presentation/providers/report_providers.dart';
import 'package:hishumi/shared/providers/auth_status_providers.dart'
    show currentUserIdProvider;
import 'report_state.dart';

/// Report Actions Notifier - handles user report actions
class ReportActionsNotifier extends Notifier<ReportActionsState> {
  ReportActionsNotifier();

  @override
  ReportActionsState build() {
    return const ReportActionsState();
  }

  // =====================
  // Dependencies
  // =====================

  ReportRepository get _repository => ref.read(reportRepositoryProvider);

  // =====================
  // User Actions
  // =====================

  /// Submit a new report
  Future<bool> submitReport(CreateReportRequest request) async {
    // Guard: block unsupported types before API call
    if (!request.subjectType.isBackendSupported) {
      state = state.copyWith(
        isLoading: false,
        failure: ReportSubmitFailure.unsupportedType,
      );
      return false;
    }

    if (!request.isValid) {
      state = state.copyWith(
        isLoading: false,
        failure: ReportSubmitFailure.invalidRequest,
      );
      return false;
    }

    state = state.copyWith(isLoading: true, failure: null);

    try {
      // Canonical identity authority. Empty means not authenticated — never
      // submit a report with a fabricated/missing reporter.
      final userId = ref.read(currentUserIdProvider);

      if (userId.isEmpty) {
        state = state.copyWith(
          isLoading: false,
          failure: ReportSubmitFailure.loginRequired,
        );
        return false;
      }

      await _repository.createReport(reporterId: userId, request: request);

      state = state.copyWith(isLoading: false);
      return true;
    } on ReportRepositoryException catch (e) {
      state = state.copyWith(
        isLoading: false,
        failure: _failureForType(e.type),
      );
      return false;
    } catch (_) {
      state = state.copyWith(
        isLoading: false,
        failure: ReportSubmitFailure.submitFailed,
      );
      return false;
    }
  }

  /// Clear error state
  void clearError() {
    state = state.copyWith(failure: null);
  }
}

ReportSubmitFailure _failureForType(ReportFailureType type) {
  return switch (type) {
    ReportFailureType.alreadyReported => ReportSubmitFailure.alreadyReported,
    ReportFailureType.notFound => ReportSubmitFailure.targetNotFound,
    ReportFailureType.validation => ReportSubmitFailure.invalidRequest,
    ReportFailureType.network ||
    ReportFailureType.unauthorized ||
    ReportFailureType.unknown => ReportSubmitFailure.submitFailed,
  };
}

/// Report List Notifier - manages user's submitted reports
class ReportListNotifier extends Notifier<ReportListState> {
  ReportListNotifier();

  @override
  ReportListState build() {
    // The single initial-load trigger lives in the screen's initState
    // (fires on every mount, including revisits). Fetching here as well
    // would execute the same request twice on the first mount.
    return const ReportListState(isLoading: true);
  }

  ReportRepository get _repository => ref.read(reportRepositoryProvider);

  /// Load user's reports — the single canonical load behind initial load,
  /// retry, and refresh. Every run transitions through loading with the
  /// stale error cleared while the existing collection is preserved, so a
  /// retry never sits frozen on the previous error and a refresh never
  /// wipes visible data.
  Future<void> loadReports() async {
    state = state.copyWith(isLoading: true, hasError: false);

    try {
      final userId = ref.read(currentUserIdProvider);
      if (userId.isEmpty) {
        state = state.copyWith(isLoading: false, reports: []);
        return;
      }

      final reports = await _repository.getReportsByUser(userId: userId);

      state = state.copyWith(
        reports: reports,
        isLoading: false,
        hasError: false,
      );
    } catch (_) {
      state = state.copyWith(isLoading: false, hasError: true);
    }
  }

  /// Refresh the list — the same canonical load; existing reports stay
  /// visible and a failure surfaces as an inline refresh error.
  Future<void> refresh() => loadReports();
}
