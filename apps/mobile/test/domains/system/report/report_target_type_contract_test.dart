import 'dart:ui' show Locale;

import 'package:flutter_test/flutter_test.dart';
import 'package:hishumi/domains/system/report/report.dart';
import 'package:hishumi/domains/system/report/presentation/utils/report_label.dart';
import 'package:hishumi/generated/app_localizations.dart';

void main() {
  test('forSale serializes to for_sale for backend requests', () {
    expect(ReportTargetType.forSale.backendValue, 'for_sale');
    expect(
      reportTargetTypeLabel(
        lookupAppLocalizations(const Locale('id')),
        ReportTargetType.forSale,
      ),
      'For Sale',
    );
  });

  test('canonical targets only — chat_message is not a target', () {
    expect(ReportTargetType.values.map((e) => e.backendValue), [
      'post',
      'comment',
      'user',
      'for_sale',
      'auction',
    ]);
  });
}
