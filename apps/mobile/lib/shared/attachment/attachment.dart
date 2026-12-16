/// Unified Attachment Module
/// Single source of truth for all attachment entities, mappers, and widgets
///
/// Usage:
/// ```dart
/// import 'package:hishumi/shared/attachment/attachment.dart';
/// ```
library;

// ===== ENTITIES =====
export 'entities/attachment.dart';
export 'entities/share_reference.dart';

// ===== MAPPERS =====
// Canonical mapper lives in domains/chat/attachment/mappers/attachment_mapper.dart

// ===== TRUTH RESOLUTION =====
// Purged: the snapshot-status resolver had zero consumers; live business truth
// is owned by the commerce providers, presentation copy by the l10n catalog.
