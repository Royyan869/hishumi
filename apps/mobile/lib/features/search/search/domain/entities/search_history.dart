import 'package:equatable/equatable.dart';

/// Search history entry.
///
/// Backend contract: id, query, created_at only. No type or resultCount
/// are persisted or returned by the backend.
class SearchHistory extends Equatable {
  final String id;
  final String userId;
  final String query;
  final DateTime searchedAt;

  const SearchHistory({
    required this.id,
    required this.userId,
    required this.query,
    required this.searchedAt,
  });

  @override
  List<Object?> get props => [id, userId, query, searchedAt];
}
