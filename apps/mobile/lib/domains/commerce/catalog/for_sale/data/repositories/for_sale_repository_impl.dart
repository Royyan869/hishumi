/// ForSale Repository Implementation
///
/// Uses ForSaleRemoteDatasource for direct backend API integration.
/// No collection dependency.
library;

import 'package:hishumi/core/api/api_failure.dart';
import 'package:hishumi/core/common/result.dart';
import 'package:hishumi/core/media/media_upload_orchestrator.dart';
import 'package:hishumi/core/src/interfaces/services/i_logger_service.dart';
import 'package:hishumi/domains/commerce/catalog/for_sale/data/dto/for_sale_dto.dart';
import 'package:hishumi/domains/commerce/catalog/for_sale/data/mappers/for_sale_dto_mapper.dart';
import 'package:hishumi/domains/commerce/catalog/for_sale/data/remote/for_sale_remote_datasource.dart';
import 'package:hishumi/domains/commerce/catalog/for_sale/domain/domain.dart';
import 'package:hishumi/domains/commerce/catalog/shared/domain/entities/commerce_promotion.dart';

/// ForSale repository implementation
///
/// Direct integration with backend For Sale forSale API.
class ForSaleRepositoryImpl implements ForSaleRepository {
  final ForSaleRemoteDatasource _datasource;
  final ILoggerService _logger;

  ForSaleRepositoryImpl({
    required ForSaleRemoteDatasource datasource,
    required ILoggerService logger,
  }) : _datasource = datasource,
       _logger = logger;

  @override
  Future<Result<List<ForSale>>> getForSales(GetForSalesParams params) async {
    try {
      _logger.info(
        'Getting forSales from backend API',
        extra: {'page': params.page, 'limit': params.limit},
      );

      final result = await _datasource.listForSales(
        page: params.page,
        limit: params.limit,
        sellerId: params.sellerId,
      );

      return result.fold((error) => Result.error(error), (response) {
        final forSales = ForSaleDtoMapper.toEntityList(response.forSales);
        return Result.success(forSales);
      });
    } catch (e, stackTrace) {
      _logger.error(
        'Failed to get forSales',
        extra: {'error': e.toString(), 'stackTrace': stackTrace.toString()},
      );
      return Result.error(ApiFailure.unknown.name);
    }
  }

  @override
  Future<Result<CommercePromotionPage<ForSale>>> getForSaleMarketplacePage(
    GetForSalesParams params,
  ) async {
    try {
      final result = await _datasource.listForSales(
        page: params.page,
        limit: params.limit,
        sellerId: params.sellerId,
      );

      return result.fold((error) => Result.error(error), (response) {
        final organic = ForSaleDtoMapper.toEntityList(response.forSales);
        final promoted = response.promotedItems
            .map((dto) => dto.toEntity())
            .whereType<PromotedCommerceItem>()
            .toList();
        return Result.success(
          CommercePromotionPage<ForSale>(
            items: organic,
            promotedItems: promoted,
            hasMore: response.hasMore,
            nextPage: response.page + 1,
          ),
        );
      });
    } catch (e, stackTrace) {
      _logger.error(
        'Failed to get For Sale marketplace page',
        extra: {'error': e.toString(), 'stackTrace': stackTrace.toString()},
      );
      return Result.error(ApiFailure.unknown.name);
    }
  }

  @override
  Future<Result<ForSale?>> getForSaleById(String forSaleId) async {
    try {
      _logger.info(
        'Getting For Sale by ID from backend API',
        extra: {'id': forSaleId},
      );

      final result = await _datasource.getForSale(forSaleId);

      return result.fold(
        (error) {
          if (error.toString().contains('not found')) {
            return Result.success(null);
          }
          return Result.error(error);
        },
        (dto) {
          final forSale = ForSaleDtoMapper.toEntity(dto);
          return Result.success(forSale);
        },
      );
    } catch (e, stackTrace) {
      _logger.error(
        'Failed to get For Sale',
        extra: {
          'id': forSaleId,
          'error': e.toString(),
          'stackTrace': stackTrace.toString(),
        },
      );
      return Result.error(ApiFailure.unknown.name);
    }
  }

  @override
  Future<Result<List<ForSale>>> getSellerForSales(
    String sellerId, {
    int page = 1,
    int pageSize = 20,
    bool includeWithdrawn = false,
  }) async {
    try {
      _logger.info(
        'Getting seller forSales from backend API',
        extra: {'sellerId': sellerId, 'page': page},
      );

      final result = await _datasource.getSellerForSales(
        sellerId,
        page: page,
        limit: pageSize,
        includeWithdrawn: includeWithdrawn,
      );

      return result.fold((error) => Result.error(error), (response) {
        final forSales = ForSaleDtoMapper.toEntityList(response.forSales);
        return Result.success(forSales);
      });
    } catch (e, stackTrace) {
      _logger.error(
        'Failed to get seller forSales',
        extra: {
          'sellerId': sellerId,
          'error': e.toString(),
          'stackTrace': stackTrace.toString(),
        },
      );
      return Result.error(ApiFailure.unknown.name);
    }
  }

  @override
  Future<Result<ForSale>> createForSale(
    CreateForSaleRequest request, {
    String? idempotencyKey,
  }) async {
    try {
      _logger.info(
        'Creating forSale via backend API',
        extra: {'title': request.title},
      );

      // Convert domain request to DTO — typed media[] carries blurhash;
      // legacy media_urls is never sent (backend rejects mixed payloads).
      final dto = CreateForSaleRequestDto(
        title: request.title,
        description: request.description,
        price: request.price.toInt(),
        quantity: request.quantity,
        inventoryModel: request.inventoryModel,
        negotiationEnabled: request.negotiationEnabled,
        visibility: request.visibility.name,
        chatRoomId: request.chatRoomId,
        media: await MediaUploadOrchestrator.typedWriteItems(request.mediaUrls),
        varietyId: request.varietyId,
        varietyCustom: request.varietyCustom,
        sizeCm: request.sizeCm?.toInt(),
        ageMonths: request.ageMonths,
        gender: request.gender,
        breeder: request.breeder,
        bloodline: request.bloodline,
        certificates: request.certificates,
        shippingSetupIds: request.shippingSetupIds,
        preparationTime: request.preparationTime?.toJson(),
      );

      final result = await _datasource.createForSale(
        dto,
        idempotencyKey: idempotencyKey,
      );

      if (result.isError) {
        // Preserve the API code (e.g. EMAIL_VERIFICATION_REQUIRED) so the
        // call site can react via Result.errorCode.
        return Result.error(
          result.error ?? ApiFailure.unknown.name,
          code: result.errorCode,
        );
      }
      final forSale = ForSaleDtoMapper.toEntity(result.data!);
      _logger.info(
        'Successfully created forSale',
        extra: {'id': forSale.forSaleId},
      );
      return Result.success(forSale);
    } catch (e, stackTrace) {
      _logger.error(
        'Failed to create forSale',
        extra: {'error': e.toString(), 'stackTrace': stackTrace.toString()},
      );
      return Result.error(ApiFailure.unknown.name);
    }
  }

  @override
  Future<Result<ForSale>> updateForSale(
    String forSaleId,
    UpdateForSaleRequest request,
  ) async {
    try {
      _logger.info(
        'Updating For Sale via backend API',
        extra: {'id': forSaleId},
      );

      // Convert domain request to DTO (F01C: no quantity — stock not editable via PUT)
      final dto = UpdateForSaleRequestDto(
        title: request.title,
        description: request.description,
        price: request.price?.toInt(),
        negotiationEnabled: request.negotiationEnabled,
        status: request.status?.name, // Convert enum to string for backend
        media: request.mediaUrls == null
            ? null
            : await MediaUploadOrchestrator.typedWriteItems(request.mediaUrls!),
        variety: request.variety,
        sizeCm: request.sizeCm?.toInt(),
        ageMonths: request.ageMonths,
        gender: request.gender,
        breeder: request.breeder,
        bloodline: request.bloodline,
        certificates: request.certificates,
        preparationTime: request.preparationTime?.toJson(),
      );

      final result = await _datasource.updateForSale(forSaleId, dto);

      return result.fold((error) => Result.error(error), (responseDto) {
        final forSale = ForSaleDtoMapper.toEntity(responseDto);
        _logger.info(
          'Successfully updated For Sale',
          extra: {'id': forSale.forSaleId},
        );
        return Result.success(forSale);
      });
    } catch (e, stackTrace) {
      _logger.error(
        'Failed to update For Sale',
        extra: {
          'id': forSaleId,
          'error': e.toString(),
          'stackTrace': stackTrace.toString(),
        },
      );
      return Result.error(ApiFailure.unknown.name);
    }
  }

  @override
  Future<Result<ForSale>> publishForSale(String forSaleId) async {
    try {
      final result = await _datasource.publishForSale(forSaleId);
      return result.fold(
        (error) => Result.error(
          error,
          code: result.errorCode,
          statusCode: result.statusCode,
          details: result.errorDetails,
        ),
        (dto) => Result.success(ForSaleDtoMapper.toEntity(dto)),
      );
    } catch (e, stackTrace) {
      _logger.error(
        'Failed to publish For Sale',
        extra: {
          'id': forSaleId,
          'error': e.toString(),
          'stackTrace': stackTrace.toString(),
        },
      );
      return Result.error(ApiFailure.unknown.name);
    }
  }

  @override
  Future<Result<ForSale>> relistForSale(String forSaleId) async {
    try {
      final result = await _datasource.relistForSale(forSaleId);
      return result.fold(
        (error) => Result.error(
          error,
          code: result.errorCode,
          statusCode: result.statusCode,
          details: result.errorDetails,
        ),
        (dto) => Result.success(ForSaleDtoMapper.toEntity(dto)),
      );
    } catch (e, stackTrace) {
      _logger.error(
        'Failed to relist For Sale',
        extra: {
          'id': forSaleId,
          'error': e.toString(),
          'stackTrace': stackTrace.toString(),
        },
      );
      return Result.error(ApiFailure.unknown.name);
    }
  }

  @override
  Future<Result<void>> deleteForSale(String forSaleId) async {
    try {
      _logger.info(
        'Deleting For Sale via backend API',
        extra: {'id': forSaleId},
      );

      final result = await _datasource.deleteForSale(forSaleId);

      return result.fold(
        (error) {
          _logger.error('Failed to delete For Sale', extra: {'error': error});
          return Result.error(error);
        },
        (_) {
          _logger.info(
            'Successfully deleted For Sale',
            extra: {'id': forSaleId},
          );
          return Result.success(null);
        },
      );
    } catch (e, stackTrace) {
      _logger.error(
        'Failed to delete For Sale',
        extra: {
          'id': forSaleId,
          'error': e.toString(),
          'stackTrace': stackTrace.toString(),
        },
      );
      return Result.error(ApiFailure.unknown.name);
    }
  }
}
