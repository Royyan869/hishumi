import 'package:flutter_test/flutter_test.dart';
import 'package:hishumi/core/api/api_client.dart';
import 'package:hishumi/core/common/result.dart';
import 'package:hishumi/core/src/interfaces/services/i_logger_service.dart';
import 'package:hishumi/domains/commerce/catalog/for_sale/data/dto/for_sale_dto.dart';
import 'package:hishumi/domains/commerce/catalog/for_sale/data/repositories/for_sale_repository_impl.dart';
import 'package:hishumi/domains/commerce/catalog/for_sale/data/remote/for_sale_remote_datasource.dart';
import 'package:hishumi/domains/commerce/catalog/for_sale/domain/domain.dart';

class _NoOpLogger implements ILoggerService {
  @override
  Future<Result<void>> info(String message, {Map<String, dynamic>? extra}) {
    return Future.value(Result.success(null));
  }

  @override
  Future<Result<void>> error(
    String message, {
    Map<String, dynamic>? extra,
    StackTrace? stackTrace,
  }) {
    return Future.value(Result.success(null));
  }

  @override
  Future<void> log(String message, {LogLevel level = LogLevel.debug}) async {}

  @override
  dynamic noSuchMethod(Invocation invocation) => null;
}

class _ErrorForSaleDatasource extends ForSaleRemoteDatasource {
  _ErrorForSaleDatasource() : super(ApiClient());

  @override
  Future<Result<ForSaleResponseDto>> createForSale(
    CreateForSaleRequestDto request, {
    String? idempotencyKey,
  }) async {
    return Result.error(
      'Harga minimal Rp 10.000',
      code: 'INVALID_PRICE',
      statusCode: 400,
      details: <String, dynamic>{'field': 'price'},
    );
  }
}

void main() {
  test('createForSale preserves backend error code and message', () async {
    final repository = ForSaleRepositoryImpl(
      datasource: _ErrorForSaleDatasource(),
      logger: _NoOpLogger(),
    );

    final result = await repository.createForSale(
      const CreateForSaleRequest(
        title: 'Kohaku',
        description: 'ForSale invalid price',
        price: 1500000,
        quantity: 1,
        inventoryModel: ForSaleInventoryModel.unique,
      ),
    );

    expect(result.isError, isTrue);
    expect(result.errorCode, 'INVALID_PRICE');
    expect(result.error, 'Harga minimal Rp 10.000');
  });

  test(
    'empty shipping selection omits the wire key (optional shipping)',
    () async {
      final dto = CreateForSaleRequestDto(
        title: 'Kohaku',
        description: '',
        price: 1500000,
        quantity: 1,
        inventoryModel: ForSaleInventoryModel.unique,
      ).toJson();

      expect(dto.containsKey('shipping_setup_ids'), isFalse);
    },
  );
}
