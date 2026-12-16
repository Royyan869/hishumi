/// Report Repository Implementation
///
/// API-based implementation of ReportRepository.
library;

import 'package:dio/dio.dart';

import '../../domain/entities/entities.dart';
import '../../domain/repositories/report_repository.dart';
import '../mappers/mappers.dart';
import '../remote/report_api_datasource.dart';

/// Report Repository Implementation
class ReportRepositoryImpl implements ReportRepository {
  final ReportApiDatasource _datasource;

  ReportRepositoryImpl({required ReportApiDatasource datasource})
    : _datasource = datasource;

  // =====================
  // User Operations
  // =====================

  @override
  Future<Report> createReport({
    required String reporterId,
    required CreateReportRequest request,
  }) async {
    try {
      final dto = await _datasource.createReport(
        ReportMapper.toCreateRequestDto(request),
      );

      return ReportMapper.toEntity(dto);
    } on DioException catch (e) {
      final statusCode = e.response?.statusCode;

      if (statusCode == 409) {
        throw const ReportRepositoryException(
          type: ReportFailureType.alreadyReported,
        );
      } else if (statusCode == 404) {
        throw const ReportRepositoryException(type: ReportFailureType.notFound);
      } else if (statusCode == 400) {
        throw const ReportRepositoryException(
          type: ReportFailureType.validation,
        );
      }
      throw const ReportRepositoryException(type: ReportFailureType.network);
    } catch (e) {
      if (e is ReportRepositoryException) rethrow;
      throw const ReportRepositoryException(type: ReportFailureType.network);
    }
  }

  @override
  Future<List<Report>> getReportsByUser({
    required String userId,
    int page = 1,
    int limit = 20,
  }) async {
    try {
      final dtos = await _datasource.getMyReports(page: page);
      return dtos.map((dto) => ReportMapper.toEntity(dto)).toList();
    } catch (e) {
      if (e is ReportRepositoryException) rethrow;
      throw const ReportRepositoryException(type: ReportFailureType.network);
    }
  }
}

/// Typed repository failure. Presentation resolves copy from the catalog.
class ReportRepositoryException implements Exception {
  final ReportFailureType type;

  const ReportRepositoryException({this.type = ReportFailureType.unknown});

  @override
  String toString() => 'ReportRepositoryException(${type.name})';
}
