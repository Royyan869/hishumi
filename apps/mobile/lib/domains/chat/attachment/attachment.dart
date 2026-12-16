/// Unified Attachment Module
/// Single source of truth for all attachment entities, mappers, and widgets
///
/// Usage:
/// ```dart
/// import 'package:hishumi/domains/chat/attachment/attachment.dart';
/// ```
library;

// ===== ENTITIES =====
export 'package:hishumi/shared/attachment/entities/attachment.dart';
export 'package:hishumi/shared/attachment/entities/share_reference.dart';

// ===== MAPPERS =====
export 'mappers/attachment_mapper.dart';

// ===== TRUTH RESOLUTION =====
// Purged: the snapshot-status resolver carried display copy from the domain
// layer and had zero consumers. Business truth stays on the live commerce
// providers; presentation copy stays in the l10n catalog.
