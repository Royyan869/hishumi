// COMMENT DELETE — VOID-ENVELOPE + ERROR-CODE FORWARDING CONTRACT.
//
// The backend answers DELETE /comments/:id with `{success:true,data:null}`
// (`SuccessWithMessage` + nil data). That is the CANONICAL void shape, so the
// datasource must consume it through `executeVoidRequest`; routing it through
// `executeRequest` reported the successful delete as an `EMPTY_DATA` failure
// and the UI kept a row the server had already removed.
//
// The error branch must FORWARD the machine-readable code + HTTP status
// (`Result.map`, never a bare `fold`) so UI copy can branch on the code.
import 'package:dio/dio.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:hishumi/core/api/api_client.dart';
import 'package:hishumi/domains/social/comment/data/comment_repository_impl.dart';
import 'package:hishumi/domains/social/comment/data/remote/comment_api_datasource.dart';

/// Serves one canned DELETE response and records the path it was asked for.
/// The success branch never throws a DioException, so `extractException`
/// (the only member that would need real Dio internals) is never called.
class _FakeApiClient implements ApiClient {
  _FakeApiClient(this.response);

  Response<dynamic> response;
  String? lastDeletePath;

  @override
  Future<Response<T>> delete<T>(
    String path, {
    Map<String, dynamic>? queryParameters,
    Options? options,
    CancelToken? cancelToken,
    dynamic data,
  }) async {
    lastDeletePath = path;
    return Response<T>(
      requestOptions: RequestOptions(path: path),
      data: response.data as T?,
      statusCode: response.statusCode,
    );
  }

  @override
  dynamic noSuchMethod(Invocation invocation) => super.noSuchMethod(invocation);
}

Response<dynamic> _response(Map<String, dynamic> body, {int statusCode = 200}) {
  return Response<dynamic>(
    requestOptions: RequestOptions(path: '/comments/x'),
    data: body,
    statusCode: statusCode,
  );
}

void main() {
  group('CommentApiDatasource.deleteComment — canonical void envelope', () {
    test('`{success:true,data:null}` is SUCCESS, not EMPTY_DATA', () async {
      final client = _FakeApiClient(
        _response(<String, dynamic>{
          'success': true,
          'message': 'Comment deleted successfully',
          // `data` omitted: response.SuccessWithMessage(nil) → omitempty.
        }),
      );

      final result = await CommentApiDatasource(client).deleteComment('c1');

      expect(result.isSuccess, isTrue);
      expect(client.lastDeletePath, '/comments/c1');
    });

    test('error envelope keeps code and statusCode on the Result', () async {
      final client = _FakeApiClient(
        _response(<String, dynamic>{
          'success': false,
          'error': <String, dynamic>{
            'code': 'FORBIDDEN',
            'message': 'Only the comment author can delete this comment',
          },
        }, statusCode: 403),
      );
      final repo = CommentRepositoryImpl(CommentApiDatasource(client));

      final result = await repo.deleteComment('c1');

      expect(result.isError, isTrue);
      expect(result.errorCode, 'FORBIDDEN');
      expect(result.statusCode, 403);
    });

    test('NOT_FOUND is forwarded for a missing comment', () async {
      final client = _FakeApiClient(
        _response(<String, dynamic>{
          'success': false,
          'error': <String, dynamic>{
            'code': 'NOT_FOUND',
            'message': 'Comment not found',
          },
        }, statusCode: 404),
      );
      final repo = CommentRepositoryImpl(CommentApiDatasource(client));

      final result = await repo.deleteComment('missing');

      expect(result.isError, isTrue);
      expect(result.errorCode, 'NOT_FOUND');
      expect(result.statusCode, 404);
    });
  });
}
