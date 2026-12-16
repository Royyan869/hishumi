import 'dart:io';

import 'package:flutter_test/flutter_test.dart';

/// Scope 5 wrong-layer purge: the dead static-copy module was deleted; the one
/// live string moved to the ARB catalog and renders through `context.l10n`.
const _deadFile =
    'lib/domains/commerce/transaction/shipping/presentation/utils/'
    'shipping_honesty_messages.dart';

const _deadSymbols = [
  'ShippingHonestyMessages',
  'ShippingHonestyTooltips',
  'ShippingSectionLabels',
];

const _deadLiterals = [
  'Platform tidak mengontrol pengiriman secara langsung',
  'Opsi dan biaya pengiriman ditentukan oleh penjual',
  'Biaya pengiriman adalah perkiraan dari penjual',
  'Nomor resi dan bukti pengiriman diberikan oleh penjual',
  'Platform tidak memiliki integrasi live tracking dengan kurir',
  'Ongkir berasal dari konfigurasi penjual',
];

List<String> scanShippingHonesty(String source) {
  final hits = <String>[];
  for (final symbol in _deadSymbols) {
    if (source.contains(symbol)) hits.add(symbol);
  }
  for (final literal in _deadLiterals) {
    if (source.contains(literal)) hits.add(literal);
  }
  return hits;
}

void main() {
  test(
    'dead shipping-copy module stays deleted and copy lives in the catalog',
    () {
      expect(File(_deadFile).existsSync(), isFalse);

      final offenders = <String>[];
      final files = Directory('lib')
          .listSync(recursive: true)
          .whereType<File>()
          .where((file) {
            final path = file.path.replaceAll('\\', '/');
            if (!path.endsWith('.dart')) return false;
            return !path.contains('/generated/') && !path.contains('/l10n/');
          });
      for (final file in files) {
        final path = file.path.replaceAll('\\', '/');
        for (final hit in scanShippingHonesty(file.readAsStringSync())) {
          offenders.add('$path: $hit');
        }
      }
      expect(offenders, isEmpty, reason: offenders.join('\n'));

      for (final path in ['lib/l10n/app_id.arb', 'lib/l10n/app_en.arb']) {
        expect(
          File(path).readAsStringSync(),
          contains('"shippingHonestySellerManaged"'),
          reason: '$path must carry the migrated honesty key',
        );
      }
    },
  );

  test('the detector can actually fail (negative proof)', () {
    expect(scanShippingHonesty('class ShippingHonestyMessages {}'), isNotEmpty);
    expect(scanShippingHonesty('final value = 1;'), isEmpty);
  });
}
