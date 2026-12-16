/// Auction Refactor - Domain Layer
/// Pure Dart entities and repository interfaces
library;

// Entities
export 'entities/auction.dart';
export 'entities/auction_bid.dart';
export 'entities/auction_media_identity.dart';
export 'entities/auction_status.dart';

// Repositories
export 'repositories/auction_repository.dart';

// Timing (UI mirror of the backend authority)
export 'auction_timing_rules.dart';
