import 'dart:ui' show Locale;

import 'package:flutter_test/flutter_test.dart';
import 'package:hishumi/core/api/api_error_codes.dart';
import 'package:hishumi/core/api/api_failure.dart';
import 'package:hishumi/generated/app_localizations.dart';
import 'package:hishumi/shared/presentation/labels/api_failure_labels.dart';

void main() {
  test('transport codes map to canonical typed failures', () {
    expect(
      apiFailureFromExceptionCode(backendUnreachable),
      ApiFailure.backendUnreachable,
    );
    expect(apiFailureFromExceptionCode(requestTimeout), ApiFailure.timeout);
    expect(apiFailureFromExceptionCode(networkError), ApiFailure.network);
    expect(apiFailureFromExceptionCode(sslError), ApiFailure.ssl);
    expect(apiFailureFromExceptionCode(requestCancelled), ApiFailure.cancelled);
    expect(apiFailureFromExceptionCode(noResponse), ApiFailure.noResponse);
    expect(apiFailureFromExceptionCode(unknownError), ApiFailure.unknown);
  });

  test('business codes keep their backend message', () {
    expect(apiFailureFromExceptionCode('COMMERCE_RESTRICTED'), isNull);
    expect(apiFailureFromExceptionCode('SHIPPING_QUOTE_EXPIRED'), isNull);
  });

  test('every typed failure resolves in both catalogs', () async {
    final id = await AppLocalizations.delegate.load(const Locale('id'));
    final en = await AppLocalizations.delegate.load(const Locale('en'));
    for (final failure in ApiFailure.values) {
      expect(apiFailureMessage(id, failure.name), isNotEmpty);
      expect(apiFailureMessage(en, failure.name), isNotEmpty);
    }
    expect(apiFailureMessage(id, requestTimeout), isNotEmpty);
    expect(apiFailureMessage(id, backendUnreachable), isNotEmpty);
    expect(apiFailureMessage(id, 'EMPTY_DATA'), isNotEmpty);
    expect(apiFailureMessage(id, 'COMMERCE_RESTRICTED'), isNull);
    expect(apiFailureMessage(id, null), isNull);
  });
}
