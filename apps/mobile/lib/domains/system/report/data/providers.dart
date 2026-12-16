/// Report Data Layer Providers
///
/// Riverpod providers for report data layer.
library;

import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:hishumi/core/core.dart';
import 'package:hishumi/domains/system/report/data/remote/report_api_datasource.dart';
import 'package:hishumi/domains/system/report/data/repositories/report_repository_impl.dart';
import 'package:hishumi/domains/system/report/domain/repositories/report_repository.dart';

// =============================================================================
// DATASOURCE PROVIDERS
// =============================================================================

/// Report ApiDatasource provider
final reportApiDatasourceProvider = Provider<ReportApiDatasource>((ref) {
  final apiClient = ref.watch(apiClientProvider);
  return ReportApiDatasourceImpl(apiClient);
});

// =============================================================================
// REPOSITORY PROVIDERS
// =============================================================================

/// Report Repository provider — the single canonical declaration.
final reportRepositoryProvider = Provider<ReportRepository>((ref) {
  final datasource = ref.watch(reportApiDatasourceProvider);
  return ReportRepositoryImpl(datasource: datasource);
});
