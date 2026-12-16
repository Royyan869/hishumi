import 'package:hishumi/core/core.dart';
import 'package:hishumi/domains/commerce/transaction/shipping/data/mappers/shipping_mapper.dart';
import 'package:hishumi/domains/commerce/transaction/shipping/data/remote/shipping_remote_datasource.dart';
import 'package:hishumi/domains/commerce/transaction/shipping/domain/domain.dart';

/// Shipping Repository Implementation
/// API-based implementation menggunakan ShippingRemoteDatasource
class ShippingRepositoryImpl implements ShippingRepository {
  final ShippingRemoteDatasource _datasource;
  final ILoggerService _logger;

  ShippingRepositoryImpl({
    required ShippingRemoteDatasource datasource,
    required ILoggerService logger,
  }) : _datasource = datasource,
       _logger = logger;

  // =====================================
  // Shipping Option CRUD
  // =====================================

  @override
  Future<Result<List<ShippingSetup>>> listMyShippingSetups() async {
    try {
      _logger.info('Getting my shipping options');

      final dtos = await _datasource.listMyShippingSetups();
      final options = ShippingSetupMapper.toEntityList(dtos);

      _logger.info('Retrieved ${options.length} shipping options');
      return Result.success(options);
    } catch (e, stackTrace) {
      _logger.error(
        'Failed to get shipping options',
        extra: {'error': e.toString()},
        stackTrace: stackTrace,
      );
      return Result.error(ApiFailure.unknown.name);
    }
  }

  @override
  Future<Result<ShippingSetup>> getShippingSetupById(String optionId) async {
    try {
      _logger.info('Getting shipping option', extra: {'optionId': optionId});

      final dto = await _datasource.getShippingSetup(optionId);
      final option = ShippingSetupMapper.toEntity(dto);

      return Result.success(option);
    } catch (e, stackTrace) {
      _logger.error(
        'Failed to get shipping option',
        extra: {'error': e.toString()},
        stackTrace: stackTrace,
      );
      return Result.error(ApiFailure.unknown.name);
    }
  }

  @override
  Future<Result<ShippingSetup>> createShippingSetup(
    CreateShippingSetupRequest request,
  ) async {
    try {
      _logger.info(
        'Creating shipping option package',
        extra: {
          'name': request.name,
          'type': request.type.name,
          'destinations': request.destinations.length,
        },
      );

      final json = ShippingSetupMapper.toCreateJson(request);
      final dto = await _datasource.createShippingSetup(json);
      final option = ShippingSetupMapper.toEntity(dto);

      _logger.info(
        'Shipping option package created successfully',
        extra: {'optionId': option.id},
      );
      return Result.success(option);
    } catch (e, stackTrace) {
      _logger.error(
        'Failed to create shipping option package',
        extra: {'error': e.toString()},
        stackTrace: stackTrace,
      );
      return Result.error(ApiFailure.unknown.name);
    }
  }

  @override
  Future<Result<ShippingSetup>> updateShippingSetup(
    String optionId,
    UpdateShippingSetupRequest request,
  ) async {
    try {
      _logger.info('Updating shipping option', extra: {'optionId': optionId});

      final dto = await _datasource.updateShippingSetup(
        optionId,
        request.toJson(),
      );
      final option = ShippingSetupMapper.toEntity(dto);

      _logger.info('Shipping option updated successfully');
      return Result.success(option);
    } catch (e, stackTrace) {
      _logger.error(
        'Failed to update shipping option',
        extra: {'error': e.toString()},
        stackTrace: stackTrace,
      );
      return Result.error(ApiFailure.unknown.name);
    }
  }

  @override
  Future<Result<void>> deleteShippingSetup(String optionId) async {
    try {
      _logger.info('Deleting shipping option', extra: {'optionId': optionId});

      await _datasource.deleteShippingSetup(optionId);

      _logger.info('Shipping option deleted successfully');
      return Result.success(null);
    } catch (e, stackTrace) {
      _logger.error(
        'Failed to delete shipping option',
        extra: {'error': e.toString()},
        stackTrace: stackTrace,
      );
      return Result.error(ApiFailure.unknown.name);
    }
  }

  // =====================================
  // Product-Shipping Link
  // =====================================
  // KILLED DESIGN: per-coverage CRUD repository methods are gone —
  // destinations live inside the one-package create/update payload only.

  @override
  Future<Result<List<String>>> getProductShippingSetups(
    String productId,
  ) async {
    try {
      final ids = await _datasource.getProductShippingSetups(productId);
      return Result.success(ids);
    } catch (e, stackTrace) {
      _logger.error(
        'Failed to get product shipping options',
        extra: {'productId': productId, 'error': e.toString()},
        stackTrace: stackTrace,
      );
      return Result.error(ApiFailure.unknown.name);
    }
  }

  @override
  Future<Result<void>> setProductShippingSetups(
    String productId,
    List<String> shippingSetupIds,
  ) async {
    try {
      _logger.info(
        'Setting product shipping options',
        extra: {'productId': productId, 'count': shippingSetupIds.length},
      );

      await _datasource.setProductShippingSetups(productId, shippingSetupIds);

      _logger.info('Product shipping options updated');
      return Result.success(null);
    } catch (e, stackTrace) {
      _logger.error(
        'Failed to set product shipping options',
        extra: {'productId': productId, 'error': e.toString()},
        stackTrace: stackTrace,
      );
      return Result.error(ApiFailure.unknown.name);
    }
  }

  // =====================================
  // Delivery Check
  // =====================================

  @override
  Future<Result<DeliveryAvailability>> checkDeliveryAvailability(
    CheckDeliveryRequest request,
  ) async {
    try {
      _logger.info(
        'Checking delivery availability',
        extra: {
          'productId': request.productId,
          'provinceId': request.provinceId,
          'cityId': request.cityId,
        },
      );

      final json = DeliveryOptionMapper.checkDeliveryToJson(request);
      final responseDto = await _datasource.checkDeliveryAvailability(json);
      final options = DeliveryOptionMapper.toEntityList(responseDto.options);

      _logger.info(
        'Found ${options.length} available delivery options',
        extra: {'productConfigured': responseDto.productConfigured},
      );
      return Result.success(
        DeliveryAvailability(
          options: options,
          productConfigured: responseDto.productConfigured,
        ),
      );
    } catch (e, stackTrace) {
      _logger.error(
        'Failed to check delivery availability',
        extra: {'error': e.toString()},
        stackTrace: stackTrace,
      );
      return Result.error(ApiFailure.unknown.name);
    }
  }
}

/// Shipping Proof Repository Implementation
class ShippingProofRepositoryImpl implements ShippingProofRepository {
  final ShippingRemoteDatasource _datasource;
  final ILoggerService _logger;

  ShippingProofRepositoryImpl({
    required ShippingRemoteDatasource datasource,
    required ILoggerService logger,
  }) : _datasource = datasource,
       _logger = logger;

  @override
  Future<Result<ShippingProof>> uploadShippingProof(
    String orderId,
    CreateShippingProofRequest request,
  ) async {
    try {
      _logger.info('Uploading shipping proof', extra: {'orderId': orderId});

      final json = ShippingProofMapper.createToJson(request);
      final dto = await _datasource.uploadShippingProof(orderId, json);
      final proof = ShippingProofMapper.toEntity(dto);

      _logger.info(
        'Shipping proof uploaded successfully',
        extra: {'proofId': proof.id},
      );
      return Result.success(proof);
    } catch (e, stackTrace) {
      _logger.error(
        'Failed to upload shipping proof',
        extra: {'error': e.toString()},
        stackTrace: stackTrace,
      );
      return Result.error(ApiFailure.unknown.name);
    }
  }

  @override
  Future<Result<ShippingProof>> getShippingProof(String orderId) async {
    try {
      _logger.info('Getting shipping proof', extra: {'orderId': orderId});

      final dto = await _datasource.getShippingProof(orderId);
      final proof = ShippingProofMapper.toEntity(dto);

      return Result.success(proof);
    } catch (e, stackTrace) {
      _logger.error(
        'Failed to get shipping proof',
        extra: {'error': e.toString()},
        stackTrace: stackTrace,
      );
      return Result.error(ApiFailure.unknown.name);
    }
  }

  @override
  Future<Result<ShippingProof>> updateShippingProof(
    String orderId,
    UpdateShippingProofRequest request,
  ) async {
    try {
      _logger.info('Updating shipping proof', extra: {'orderId': orderId});

      final json = ShippingProofMapper.updateToJson(request);
      final dto = await _datasource.updateShippingProof(orderId, json);
      final proof = ShippingProofMapper.toEntity(dto);

      _logger.info('Shipping proof updated successfully');
      return Result.success(proof);
    } catch (e, stackTrace) {
      _logger.error(
        'Failed to update shipping proof',
        extra: {'error': e.toString()},
        stackTrace: stackTrace,
      );
      return Result.error(ApiFailure.unknown.name);
    }
  }
}
