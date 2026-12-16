/// Report Repository Interface
///
/// Defines contract for report data operations.
/// Pure domain interface - no Firebase, no HTTP dependencies.
library;

import '../entities/entities.dart';

/// Report Repository Interface
abstract class ReportRepository {
  // =====================
  // User Operations
  // =====================

  /// Create a new report
  Future<Report> createReport({
    required String reporterId,
    required CreateReportRequest request,
  });

  /// Get reports by user (as reporter)
  Future<List<Report>> getReportsByUser({
    required String userId,
    int page = 1,
    int limit = 20,
  });
}

/// Report Failure types
enum ReportFailureType {
  network,
  notFound,
  unauthorized,
  validation,
  alreadyReported,
  unknown,
}
