// COMMERCE BATCH 2C — DEAD ATTACHMENT TRUTH RESOLVER PURGE.
//
// The snapshot-status resolver lived in `catalog/shared`, carried 28 display
// strings from the domain layer, and had ZERO consumers (lib, test, web,
// admin, backend). Business truth is owned by the live commerce providers;
// presentation copy belongs to the l10n catalog. This contract keeps the
// scaffolding dead.
import 'dart:io';

import 'package:flutter_test/flutter_test.dart';

const _resolverPath =
    'lib/domains/commerce/catalog/shared/attachment_truth_resolver.dart';
const _chatBarrel = 'lib/domains/chat/attachment/attachment.dart';
const _sharedBarrel = 'lib/shared/attachment/attachment.dart';

const _symbols = <String>[
  'ForSaleAttachmentStatusData',
  'AuctionAttachmentStatusData',
  'ForSaleAttachmentStatus',
  'AuctionAttachmentStatus',
  'forSaleAttachmentStatusProvider',
  'auctionAttachmentStatusProvider',
  'attachment_truth_resolver',
];

const _resolverCopy = <String>[
  'Barang ini sudah terjual',
  'For Sale telah ditarik oleh penjual',
  'Stok barang telah habis',
  'For Sale ini tidak tersedia saat ini',
  'Barang ini tidak tersedia saat ini',
  'Lelang tidak ditemukan',
  'Lelang berakhir tanpa pemenang',
  'Lelang telah dibatalkan',
  'Lelang akan dimulai segera',
  'Lelang kadaluarsa sebelum tayang',
  'Lelang telah selesai, menunggu penyelesaian',
];

bool _isSource(String path) {
  final normalized = path.replaceAll('\\', '/');
  return normalized.endsWith('.dart') &&
      !normalized.contains('/lib/l10n/') &&
      !normalized.contains('/lib/generated/');
}

void main() {
  test('the dead attachment truth resolver file stays deleted', () {
    expect(File(_resolverPath).existsSync(), isFalse);
  });

  test('no lib source references the purged resolver or its symbols', () {
    final offenders = <String>[];
    for (final entity in Directory('lib').listSync(recursive: true)) {
      if (entity is! File || !_isSource(entity.path)) continue;
      final source = entity.readAsStringSync();
      for (final symbol in _symbols) {
        if (source.contains(symbol)) {
          offenders.add('${entity.path}: $symbol');
        }
      }
    }
    expect(
      offenders,
      isEmpty,
      reason: 'the purged resolver must not be resurrected: $offenders',
    );
  });

  test('attachment barrels carry no resolver export', () {
    for (final path in [_chatBarrel, _sharedBarrel]) {
      final source = File(path).readAsStringSync();
      expect(
        source.contains('attachment_truth_resolver'),
        isFalse,
        reason: '$path must not export the purged resolver',
      );
    }
  });

  test('the resolver display copy does not return to lib', () {
    final offenders = <String>[];
    for (final entity in Directory('lib').listSync(recursive: true)) {
      if (entity is! File || !_isSource(entity.path)) continue;
      final source = entity.readAsStringSync();
      for (final copy in _resolverCopy) {
        if (source.contains(copy)) {
          offenders.add('${entity.path}: $copy');
        }
      }
    }
    expect(
      offenders,
      isEmpty,
      reason:
          'attachment display copy belongs to the l10n catalog, not the '
          'data/domain layer: $offenders',
    );
  });
}
