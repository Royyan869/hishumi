import 'package:flutter_test/flutter_test.dart';
import 'package:hishumi/core/api/api_client.dart';
import 'package:hishumi/core/common/result.dart';
import 'package:hishumi/core/src/interfaces/services/i_logger_service.dart';
import 'package:hishumi/domains/commerce/catalog/for_sale/data/dto/for_sale_dto.dart';
import 'package:hishumi/domains/commerce/catalog/for_sale/data/repositories/for_sale_repository_impl.dart';
import 'package:hishumi/domains/commerce/catalog/for_sale/data/remote/for_sale_remote_datasource.dart';
import 'package:hishumi/domains/commerce/catalog/for_sale/domain/domain.dart';

class _Logger implements ILoggerService {
  @override
  Future<Result<void>> info(String message, {Map<String, dynamic>? extra}) =>
      Future.value(Result.success(null));
  @override
  Future<Result<void>> error(
    String message, {
    Map<String, dynamic>? extra,
    StackTrace? stackTrace,
  }) => Future.value(Result.success(null));
  @override
  Future<void> log(String message, {LogLevel level = LogLevel.debug}) async {}
  @override
  dynamic noSuchMethod(Invocation invocation) => null;
}

class _Datasource extends ForSaleRemoteDatasource {
  _Datasource(this.response) : super(ApiClient());
  final Result<ForSaleResponseDto> response;
  String? requestedId;
  @override
  Future<Result<ForSaleResponseDto>> publishForSale(String forSaleId) async {
    requestedId = forSaleId;
    return response;
  }
}

ForSaleResponseDto _dto() => ForSaleResponseDto(
  id: 'sale-1',
  sellerId: 'seller-1',
  title: 'Kohaku',
  description: 'desc',
  price: 1500000,
  quantity: 1,
  inventoryModel: ForSaleInventoryModel.unique,
  visibility: 'public',
  status: 'active',
  createdAt: DateTime.utc(2026),
  updatedAt: DateTime.utc(2026),
);

void main() {
  test('publish maps success and forwards the exact listing id', () async {
    final datasource = _Datasource(Result.success(_dto()));
    final repository = ForSaleRepositoryImpl(
      datasource: datasource,
      logger: _Logger(),
    );

    final result = await repository.publishForSale('sale-1');

    expect(datasource.requestedId, 'sale-1');
    expect(result.isSuccess, isTrue);
    expect(result.data!.forSaleId, 'sale-1');
    expect(result.data!.visibility, ForSaleVisibility.public);
  });

  test('publish preserves backend errors', () async {
    final datasource = _Datasource(
      Result.error('already public', code: 'CONFLICT', statusCode: 409),
    );
    final repository = ForSaleRepositoryImpl(
      datasource: datasource,
      logger: _Logger(),
    );

    final result = await repository.publishForSale('sale-1');

    expect(result.isError, isTrue);
    expect(result.error, 'already public');
    expect(result.errorCode, 'CONFLICT');
    expect(result.statusCode, 409);
  });
}
