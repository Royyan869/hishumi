/// Report Module Providers
///
/// Riverpod providers for Report module presentation layer.
///
/// IDENTITY: there is no report-specific identity provider. Reporter identity
/// is the canonical shared `currentUserIdProvider`.
///
/// REPOSITORY: the single canonical declaration lives in the data layer
/// (`data/providers.dart`) and is re-exported here for presentation consumers
/// and tests — there is no duplicate pass-through provider.
library;

import 'package:riverpod/riverpod.dart';

// Presentation Providers
import 'package:hishumi/domains/system/report/presentation/providers/report/report_state.dart';
import 'package:hishumi/domains/system/report/presentation/providers/report/report_notifier.dart';

// Canonical repository provider (single declaration, re-exported).
export 'package:hishumi/domains/system/report/data/providers.dart'
    show reportRepositoryProvider;

// =====================
// Report Notifier Providers
// =====================

final reportActionsNotifierProvider =
    NotifierProvider<ReportActionsNotifier, ReportActionsState>(() {
      return ReportActionsNotifier();
    });

final reportListNotifierProvider =
    NotifierProvider<ReportListNotifier, ReportListState>(() {
      return ReportListNotifier();
    });
