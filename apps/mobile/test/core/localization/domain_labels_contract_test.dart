import 'dart:io';
import 'dart:ui' show Locale;

import 'package:flutter_test/flutter_test.dart';

import 'package:hishumi/core/common/presentation/labels/payment_status_label.dart';
import 'package:hishumi/core/common/presentation/labels/preparation_time_label.dart';
import 'package:hishumi/core/common/types/payment_types.dart';
import 'package:hishumi/core/common/types/preparation_time.dart';
import 'package:hishumi/domains/commerce/catalog/auction/domain/entities/auction_status.dart';
import 'package:hishumi/domains/commerce/catalog/auction/presentation/utils/auction_status_label.dart';
import 'package:hishumi/domains/commerce/transaction/shipping/presentation/utils/transport_label.dart';
import 'package:hishumi/domains/system/notification/domain/entities/notification_filter.dart';
import 'package:hishumi/domains/system/notification/presentation/utils/notification_filter_label.dart';
import 'package:hishumi/domains/user/identity/verification/domain/entities/user_verification_status.dart';
import 'package:hishumi/domains/user/identity/verification/presentation/utils/verification_label.dart';
import 'package:hishumi/generated/app_localizations.dart';

final _id = lookupAppLocalizations(const Locale('id'));
final _en = lookupAppLocalizations(const Locale('en'));

/// Source with comments stripped: prose may name a label, compiled code may not.
String _codeOnly(String path) => File(path)
    .readAsStringSync()
    .replaceAll('\r\n', '\n')
    .replaceAll(RegExp(r'/\*[\s\S]*?\*/'), '')
    .replaceAll(RegExp(r'//[^\n]*'), '');

const _languageFreeDomainFiles = <String>[
  'lib/core/common/types/payment_types.dart',
  'lib/core/common/types/preparation_time.dart',
  'lib/domains/commerce/catalog/auction/domain/entities/auction_status.dart',
  'lib/domains/user/identity/verification/domain/entities/user_verification_status.dart',
  'lib/domains/system/notification/domain/entities/notification_filter.dart',
  'lib/domains/commerce/transaction/shipping/domain/entities/shipping.dart',
  'lib/domains/commerce/transaction/order/domain/entities/shipping_types.dart',
];

void main() {
  group('domain label resolvers', () {
    test('payment status follows the active locale', () {
      expect(
        paymentStatusLabel(_id, PaymentStatus.pending),
        'Menunggu Pembayaran',
      );
      expect(
        paymentStatusLabel(_en, PaymentStatus.pending),
        'Waiting for Payment',
      );
      expect(paymentStatusLabel(_id, PaymentStatus.paid), 'Lunas');
      expect(paymentStatusLabel(_en, PaymentStatus.paid), 'Paid');
    });

    test('auction status and filter follow the active locale', () {
      expect(
        auctionStatusLabel(_id, AuctionStatus.waitingSettlement),
        'Menunggu Penyelesaian',
      );
      expect(
        auctionStatusLabel(_en, AuctionStatus.waitingSettlement),
        'Awaiting Settlement',
      );
      expect(sellerAuctionFilterLabel(_id, null), 'Semua');
      expect(sellerAuctionFilterLabel(_en, null), 'All');
      for (final status in AuctionStatus.values) {
        expect(
          sellerAuctionFilterLabel(_id, status),
          auctionStatusLabel(_id, status),
        );
      }
    });

    test('preparation time label and description follow the locale', () {
      expect(preparationTimeLabel(_id, PreparationTime.days1_3), '1–3 hari');
      expect(preparationTimeLabel(_en, PreparationTime.days1_3), '1–3 days');
      expect(
        preparationTimeDescription(_id, PreparationTime.days8_15),
        contains('stabilisasi'),
      );
      expect(
        preparationTimeDescription(_en, PreparationTime.days8_15),
        contains('stabilization'),
      );
    });

    test('verification labels follow the locale', () {
      expect(
        userVerificationStatusLabel(_id, UserVerificationStatus.approved),
        'Disetujui',
      );
      expect(
        userVerificationStatusLabel(_en, UserVerificationStatus.approved),
        'Approved',
      );
      expect(
        verificationDocumentTypeLabel(
          _id,
          VerificationDocumentType.identitySelfie,
        ),
        'Selfie dengan KTP',
      );
      expect(
        verificationDocumentTypeLabel(
          _en,
          VerificationDocumentType.identitySelfie,
        ),
        'Selfie with ID Card',
      );
    });

    test('notification filter labels follow the locale', () {
      expect(notificationFilterLabel(_id, NotificationFilter.all), 'Semua');
      expect(notificationFilterLabel(_en, NotificationFilter.all), 'All');
      expect(notificationFilterLabel(_id, NotificationFilter.order), 'Pesanan');
      expect(notificationFilterLabel(_en, NotificationFilter.order), 'Orders');
    });

    test('transport labels are single-sourced across both enums', () {
      expect(transportLabel(_id, 'train'), 'Kereta');
      expect(transportLabel(_en, 'train'), 'Train');
      expect(transportLabel(_id, 'plane'), 'Pesawat');
      expect(transportLabel(_en, 'plane'), 'Plane');
      expect(transportLabel(_id, 'unknown-mode'), 'Custom');
    });

    test('no domain file carries display-language literals', () {
      const banned = <String, List<String>>{
        'lib/core/common/types/payment_types.dart': [
          'Menunggu Pembayaran',
          'Lunas',
          'Dikembalikan',
        ],
        'lib/core/common/types/preparation_time.dart': [
          'hari',
          'menyiapkan ikan',
        ],
        'lib/domains/commerce/catalog/auction/domain/entities/auction_status.dart':
            ['Terjadwal', 'Menunggu Penyelesaian', 'Kadaluarsa'],
        'lib/domains/user/identity/verification/domain/entities/user_verification_status.dart':
            ['Belum Diajukan', 'Menunggu Tinjauan', 'Dalam Investigasi'],
        'lib/domains/system/notification/domain/entities/notification_filter.dart':
            ["'Semua'", "'Pesanan'", "'Sengketa'"],
        'lib/domains/commerce/transaction/shipping/domain/entities/shipping.dart':
            ["'Train'", "'Bus'", "'Plane'"],
        'lib/domains/commerce/transaction/order/domain/entities/shipping_types.dart':
            ['Kereta', 'Pesawat Cargo', 'Bus Kargo'],
      };

      banned.forEach((path, literals) {
        final source = _codeOnly(path);
        for (final literal in literals) {
          expect(
            source.contains(literal),
            isFalse,
            reason: '$path still carries the display literal "$literal"',
          );
        }
      });

      for (final path in _languageFreeDomainFiles) {
        expect(File(path).existsSync(), isTrue, reason: '$path is missing');
      }
    });
  });
}
