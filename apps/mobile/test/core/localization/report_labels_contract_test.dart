import 'dart:io';
import 'dart:ui' show Locale;

import 'package:flutter_test/flutter_test.dart';

import 'package:hishumi/domains/system/report/domain/entities/report.dart';
import 'package:hishumi/domains/system/report/presentation/utils/report_label.dart';
import 'package:hishumi/generated/app_localizations.dart';

final _id = lookupAppLocalizations(const Locale('id'));
final _en = lookupAppLocalizations(const Locale('en'));

String _codeOnly(String path) => File(path)
    .readAsStringSync()
    .replaceAll('\r\n', '\n')
    .replaceAll(RegExp(r'/\*[\s\S]*?\*/'), '')
    .replaceAll(RegExp(r'//[^\n]*'), '');

Report _report({ReportTargetProjection? target}) => Report(
  id: 'r1',
  reporterId: 'u1',
  subjectId: 's1',
  subjectType: ReportTargetType.post,
  reason: ReportReasonType.scamOrFraud,
  createdAt: DateTime.utc(2026, 1, 1),
  targetProjection: target,
);

void main() {
  group('report labels', () {
    test('target types follow the locale', () {
      expect(reportTargetTypeLabel(_id, ReportTargetType.user), 'Pengguna');
      expect(reportTargetTypeLabel(_en, ReportTargetType.user), 'User');
      expect(reportTargetTypeLabel(_id, ReportTargetType.comment), 'Komentar');
      expect(reportTargetTypeLabel(_en, ReportTargetType.comment), 'Comment');
      expect(reportTargetTypeLabel(_id, ReportTargetType.auction), 'Lelang');
      expect(reportTargetTypeLabel(_en, ReportTargetType.forSale), 'For Sale');
    });

    test('reasons carry a label and a description in both locales', () {
      expect(
        reportReasonLabel(_id, ReportReasonType.scamOrFraud),
        'Penipuan / Fraud',
      );
      expect(
        reportReasonLabel(_en, ReportReasonType.scamOrFraud),
        'Scam / Fraud',
      );
      expect(
        reportReasonDescription(_id, ReportReasonType.impersonation),
        'Menyamar sebagai orang lain',
      );
      expect(
        reportReasonDescription(_en, ReportReasonType.impersonation),
        'Pretending to be someone else',
      );
    });

    test('display states follow the locale', () {
      expect(
        reportDisplayStateLabel(_id, ReportDisplayState.underReview),
        'Sedang Ditinjau',
      );
      expect(
        reportDisplayStateLabel(_en, ReportDisplayState.underReview),
        'Under Review',
      );
      expect(
        reportDisplayStateLabel(_id, ReportDisplayState.reviewedViolation),
        'Pelanggaran Terkonfirmasi',
      );
    });

    test(
      'target title prefers the resolved title, else the localized type',
      () {
        expect(reportTargetTitle(_id, _report()), 'Post');
        expect(
          reportTargetTitle(
            _id,
            _report(
              target: const ReportTargetProjection(
                subjectType: 'post',
                subjectId: 's1',
                title: 'Kohaku Indah',
              ),
            ),
          ),
          'Kohaku Indah',
        );
      },
    );

    test('the report entity carries no display language', () {
      final source = _codeOnly(
        'lib/domains/system/report/domain/entities/report.dart',
      );
      for (final literal in const [
        "'User'",
        "'Comment'",
        "'Scam / Fraud'",
        "'Submitted'",
        "'For Sale'",
      ]) {
        expect(
          source.contains(literal),
          isFalse,
          reason: 'report.dart still carries $literal',
        );
      }
    });
  });
}
