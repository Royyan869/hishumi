/// Report API Datasource
///
/// Handles HTTP communication with the canonical Report API endpoints.
/// This isolates all API calls to a single class.
library;

import 'package:hishumi/core/api/api_client.dart';
import 'package:dio/dio.dart';
import '../dto/dto.dart';

/// Abstract interface for the canonical Report API.
abstract class ReportApiDatasource {
  // =====================
  // Report APIs (POST /reports, GET /reports/mine)
  // =====================

  Future<ReportDto> createReport(CreateReportRequestDto request);
  Future<List<ReportDto>> getMyReports({int page = 1});
}

/// Implementation using core ApiClient
class ReportApiDatasourceImpl implements ReportApiDatasource {
  final ApiClient _apiClient;

  ReportApiDatasourceImpl(this._apiClient);

  // Helper method to extract data from response
  Map<String, dynamic> _extractData(Response response) {
    return response.data['data'] as Map<String, dynamic>;
  }

  // =====================
  // Report APIs
  // =====================

  @override
  Future<ReportDto> createReport(CreateReportRequestDto request) async {
    final response = await _apiClient.post('/reports', data: request.toJson());
    return ReportDto.fromJson(_extractData(response));
  }

  @override
  Future<List<ReportDto>> getMyReports({int page = 1}) async {
    final response = await _apiClient.get(
      '/reports/mine',
      queryParameters: {'page': page, 'limit': 20},
    );
    final data = response.data['data'] as Map<String, dynamic>;
    final reports = data['reports'] as List<dynamic>? ?? [];
    return reports
        .map((json) => ReportDto.fromJson(json as Map<String, dynamic>))
        .toList();
  }
}
