import 'package:hishumi/core/api/api.dart';
import 'package:hishumi/core/common/result.dart';
import 'package:hishumi/domains/user/profile/data/models/api/address_api_models.dart';

/// Address API datasource for HTTP operations
class AddressApiDatasource extends BaseApiRepository {
  AddressApiDatasource(super.apiClient, {super.logger});

  /// Create a new address
  Future<Result<AddressResponseApi>> createAddress(
    CreateAddressRequestApi request,
  ) async {
    return executeRequest(
      () => apiClient.post('/addresses', data: request.toJson()),
      parser: (data) =>
          AddressResponseApi.fromJson(data as Map<String, dynamic>),
    );
  }

  /// Get all addresses for current user
  Future<Result<AddressListResponseApi>> getAddresses() async {
    return executeRequest(
      () => apiClient.get('/addresses'),
      parser: (data) =>
          AddressListResponseApi.fromJson(data as Map<String, dynamic>),
    );
  }

  /// Get the account's primary address
  Future<Result<AddressResponseApi>> getPrimaryAddress() async {
    return executeRequest(
      () => apiClient.get('/addresses/primary'),
      parser: (data) =>
          AddressResponseApi.fromJson(data as Map<String, dynamic>),
    );
  }

  /// Update address
  Future<Result<AddressResponseApi>> updateAddress(
    String addressId,
    UpdateAddressRequestApi request,
  ) async {
    return executeRequest(
      () => apiClient.put('/addresses/$addressId', data: request.toJson()),
      parser: (data) =>
          AddressResponseApi.fromJson(data as Map<String, dynamic>),
    );
  }

  /// Delete address
  ///
  /// The backend answers 204 No Content: a void response is success, not an
  /// "empty data" failure.
  Future<Result<void>> deleteAddress(String addressId) async {
    return executeVoidRequest(() => apiClient.delete('/addresses/$addressId'));
  }

  /// Set address as primary
  ///
  /// The operation confirms with a message envelope and no resource payload;
  /// only the envelope's success flag is meaningful.
  Future<Result<void>> setPrimaryAddress(String addressId) async {
    return executeVoidRequest(
      () => apiClient.post('/addresses/$addressId/primary'),
    );
  }
}
