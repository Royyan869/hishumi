import 'package:dio/dio.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:hishumi/core/api/exceptions/api_exception.dart' as api;
import 'package:hishumi/domains/system/report/data/dto/dto.dart';
import 'package:hishumi/domains/system/report/data/remote/report_api_datasource.dart';
import 'package:hishumi/domains/system/report/data/repositories/report_repository_impl.dart';
import 'package:hishumi/domains/system/report/domain/entities/report.dart';
import 'package:hishumi/domains/system/report/domain/repositories/report_repository.dart'
    show ReportFailureType;

void main() {
  group('ReportRepositoryImpl.getReportsByUser', () {
    test('maps backend-unreachable DioException to network failure', () async {
      final repo = ReportRepositoryImpl(
        datasource: FakeReportApiDatasource(
          error: DioException(
            requestOptions: RequestOptions(path: '/reports/mine'),
            type: DioExceptionType.connectionError,
            error: const api.NetworkException(
              message: 'Cannot reach HiShumi server',
            ),
          ),
        ),
      );

      await expectLater(
        () => repo.getReportsByUser(userId: 'user-1'),
        throwsA(isA<ReportRepositoryException>()),
      );
    });

    test('maps timeout DioException to network failure', () async {
      final repo = ReportRepositoryImpl(
        datasource: FakeReportApiDatasource(
          error: DioException(
            requestOptions: RequestOptions(path: '/reports/mine'),
            type: DioExceptionType.receiveTimeout,
            error: const api.TimeoutException(),
          ),
        ),
      );

      await expectLater(
        () => repo.getReportsByUser(userId: 'user-1'),
        throwsA(isA<ReportRepositoryException>()),
      );
    });

    test('maps malformed payload to network failure', () async {
      final repo = ReportRepositoryImpl(
        datasource: FakeReportApiDatasource(
          error: const FormatException('bad json'),
        ),
      );

      await expectLater(
        () => repo.getReportsByUser(userId: 'user-1'),
        throwsA(isA<ReportRepositoryException>()),
      );
    });
  });

  group('ReportRepositoryImpl.createReport error mapping', () {
    test('maps 409 to alreadyReported', () async {
      final repo = ReportRepositoryImpl(
        datasource: FakeReportApiDatasource(
          error: DioException(
            requestOptions: RequestOptions(path: '/reports'),
            response: Response(
              requestOptions: RequestOptions(path: '/reports'),
              statusCode: 409,
              data: {'message': 'already reported'},
            ),
            type: DioExceptionType.badResponse,
          ),
        ),
      );
      try {
        await repo.createReport(
          reporterId: 'u1',
          request: const CreateReportRequest(
            subjectId: 't1',
            subjectType: ReportTargetType.post,
            reason: ReportReasonType.other,
          ),
        );
        fail('expected exception');
      } catch (e) {
        expect(
          (e as ReportRepositoryException).type,
          ReportFailureType.alreadyReported,
        );
      }
    });

    test('maps 404 to notFound', () async {
      final repo = ReportRepositoryImpl(
        datasource: FakeReportApiDatasource(
          error: DioException(
            requestOptions: RequestOptions(path: '/reports'),
            response: Response(
              requestOptions: RequestOptions(path: '/reports'),
              statusCode: 404,
              data: {'message': 'not found'},
            ),
            type: DioExceptionType.badResponse,
          ),
        ),
      );
      try {
        await repo.createReport(
          reporterId: 'u1',
          request: const CreateReportRequest(
            subjectId: 't1',
            subjectType: ReportTargetType.post,
            reason: ReportReasonType.other,
          ),
        );
        fail('expected exception');
      } catch (e) {
        expect(
          (e as ReportRepositoryException).type,
          ReportFailureType.notFound,
        );
      }
    });

    test('maps 400 to validation', () async {
      final repo = ReportRepositoryImpl(
        datasource: FakeReportApiDatasource(
          error: DioException(
            requestOptions: RequestOptions(path: '/reports'),
            response: Response(
              requestOptions: RequestOptions(path: '/reports'),
              statusCode: 400,
              data: {'message': 'cannot report your own'},
            ),
            type: DioExceptionType.badResponse,
          ),
        ),
      );
      try {
        await repo.createReport(
          reporterId: 'u1',
          request: const CreateReportRequest(
            subjectId: 't1',
            subjectType: ReportTargetType.post,
            reason: ReportReasonType.other,
          ),
        );
        fail('expected exception');
      } catch (e) {
        expect(
          (e as ReportRepositoryException).type,
          ReportFailureType.validation,
        );
      }
    });
  });
}

class FakeReportApiDatasource implements ReportApiDatasource {
  final Object? error;

  FakeReportApiDatasource({this.error});

  @override
  Future<List<ReportDto>> getMyReports({int page = 1}) async {
    if (error != null) {
      throw error!;
    }
    return const [];
  }

  @override
  Future<ReportDto> createReport(CreateReportRequestDto request) async {
    if (error != null) {
      throw error!;
    }
    throw UnimplementedError();
  }
}
