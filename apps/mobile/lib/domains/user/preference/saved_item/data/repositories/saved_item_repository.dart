import 'package:hishumi/core/api/api_client.dart';
import 'package:hishumi/core/api/base_api_repository.dart';
import 'package:hishumi/core/common/result.dart';
import 'package:hishumi/core/src/interfaces/services/i_logger_service.dart';
import 'package:hishumi/domains/user/preference/saved_item/models/saved_item_model.dart';

/// Saved-item repository on the canonical foundation.
///
/// Transport (Dio + auth/refresh interceptors) is owned by [ApiClient] and is
/// deliberately not touched here. Every method returns [Result]: HTTP,
/// business-envelope, and parse failures surface as [Result.error] with the
/// backend code/status preserved by [BaseApiRepository]. No error is ever
/// folded into a business value (in particular, an [isSaved] failure is never
/// reported as `false`).
class SavedItemRepository extends BaseApiRepository {
  SavedItemRepository({required ApiClient apiClient, ILoggerService? logger})
    : super(apiClient, logger: logger);

  Future<Result<List<SavedItemModel>>> getSavedItems({String? type}) async {
    return executeRequest(
      () => apiClient.get(
        '/saved-items',
        queryParameters: {if (type != null) 'type': type},
      ),
      parser: (data) {
        final envelope = data as Map<String, dynamic>;
        final items = envelope['items'] as List<dynamic>? ?? [];
        final auctions = envelope['auctions'] as List<dynamic>? ?? [];

        final result = <SavedItemModel>[];
        for (final item in items) {
          result.add(SavedItemModel.fromJson(item as Map<String, dynamic>));
        }
        for (final auction in auctions) {
          result.add(SavedItemModel.fromJson(auction as Map<String, dynamic>));
        }
        return result;
      },
    );
  }

  Future<Result<SavedItemModel>> addSavedItem({
    required String targetType,
    required String targetId,
  }) async {
    return executeRequest(
      () => apiClient.post(
        '/saved-items',
        data: {'target_type': targetType, 'target_id': targetId},
      ),
      parser: (data) =>
          SavedItemModel.fromJson(data as Map<String, dynamic>),
    );
  }

  Future<Result<void>> removeSavedItem({
    required String targetType,
    required String targetId,
  }) async {
    return executeVoidRequest(
      () => apiClient.delete(
        '/saved-items/$targetId',
        queryParameters: {'type': targetType},
      ),
    );
  }

  Future<Result<void>> clearSavedItems({String? type}) async {
    return executeVoidRequest(
      () => apiClient.delete(
        '/saved-items',
        queryParameters: {if (type != null) 'type': type},
      ),
    );
  }

  Future<Result<int>> getSavedItemsCount({String? type}) async {
    return executeRequest(
      () => apiClient.get(
        '/saved-items/count',
        queryParameters: {if (type != null) 'type': type},
      ),
      parser: (data) => (data as Map<String, dynamic>)['count'] as int,
    );
  }

  /// `false` is returned only when the backend answers `is_saved: false`
  /// with HTTP 200. Any failure (HTTP, envelope, or parse) is [Result.error].
  Future<Result<bool>> isSaved({
    required String targetType,
    required String targetId,
  }) async {
    return executeRequest(
      () => apiClient.get(
        '/saved-items/check',
        queryParameters: {'type': targetType, 'id': targetId},
      ),
      parser: (data) => (data as Map<String, dynamic>)['is_saved'] as bool,
    );
  }
}
