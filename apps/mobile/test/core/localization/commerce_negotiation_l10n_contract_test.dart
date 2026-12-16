// COMMERCE BATCH 2A (NEGOTIATION OFFER SHEET + PROPOSAL CARD) — NEGATIVE CONTRACT.
import 'dart:io';

import 'package:flutter_test/flutter_test.dart';

const _offerSheet =
    'lib/domains/commerce/negotiation/negotiation/presentation/widgets/'
    'negotiation_offer_sheet.dart';
const _proposalCard =
    'lib/domains/commerce/negotiation/negotiation/presentation/widgets/'
    'negotiation_proposal_card.dart';

const _files = <String, List<String>>{
  _offerSheet: [
    "'Negosiasi Harga'",
    "'Masukkan harga tawaran'",
    "'Harga For Sale belum tersedia'",
    "'Harga tidak valid'",
    "'Harga harus lebih dari 0'",
    "'Tawaran tidak boleh melebihi harga For Sale saat ini'",
    "'Harga For Sale saat ini'",
    "'Masukkan harga tawaran Anda'",
    "'Tawaran harga Anda'",
    "'Batal'",
    "'Kirim Penawaran'",
  ],
  _proposalCard: [
    "'Penawaran Awal'",
    "'Penawaran Balasan • Ronde ",
    "'Harga For Sale'",
    "'Harga Penawaran'",
    "'Terima'",
    "'Counter'",
    "'Tolak'",
    "'Menunggu respons ",
    "'Penawaran Kedaluwarsa'",
    "'Penawaran Ditolak'",
    "'Disetujui'",
    "'Penawaran diterima — harga disepakati'",
    "'Gagal menerima penawaran'",
    "'Penawaran ditolak'",
    "'Gagal menolak penawaran'",
    "'Gagal mengirim counter. Coba lagi.'",
    "'Counter terkirim'",
    "'Berlaku sudah habis'",
    "'Berlaku sisa ",
    "'Tersedia'",
    "'Tidak tersedia'",
    "'Harga Disetujui!'",
    "'Harga Deal: ",
    "'Beli dengan Harga Deal'",
    "'Menunggu pembeli checkout…'",
  ],
};

const _keys = <String>[
  'negotiationSheetTitle',
  'negotiationOfferRequired',
  'negotiationForSalePriceUnavailable',
  'negotiationOfferInvalid',
  'negotiationOfferMustBePositive',
  'negotiationOfferExceedsListing',
  'negotiationCurrentListPrice',
  'negotiationOfferPrompt',
  'negotiationOfferAmountLabel',
  'negotiationSendOffer',
  'negotiationInitialRound',
  'negotiationCounterRound',
  'negotiationListPriceLabel',
  'negotiationOfferPriceLabel',
  'negotiationAcceptAction',
  'negotiationCounterAction',
  'negotiationRejectAction',
  'negotiationWaitingBuyer',
  'negotiationWaitingSeller',
  'negotiationStatusExpired',
  'negotiationStatusRejected',
  'negotiationStatusApproved',
  'negotiationAccepted',
  'negotiationAcceptFailed',
  'negotiationRejected',
  'negotiationRejectFailed',
  'negotiationCounterSendFailed',
  'negotiationCounterSent',
  'negotiationValidityExpired',
  'negotiationValidityRemaining',
  'negotiationAvailable',
  'negotiationUnavailable',
  'negotiationDealApproved',
  'negotiationDealPrice',
  'negotiationBuyAtDeal',
  'negotiationWaitingCheckout',
];

const _reusedKeys = <String>['cancel'];

void main() {
  test('negotiation surfaces own no hardcoded UI copy', () {
    final offenders = <String>[];
    for (final entry in _files.entries) {
      final source = File(entry.key).readAsStringSync();
      for (final literal in entry.value) {
        if (source.contains(literal)) {
          offenders.add('${entry.key}: $literal');
        }
      }
    }
    expect(
      offenders,
      isEmpty,
      reason: 'move this copy into the l10n catalog: $offenders',
    );
  });

  test('negotiation surfaces resolve copy through the catalog', () {
    for (final path in _files.keys) {
      expect(
        File(path).readAsStringSync(),
        contains('.l10n'),
        reason: '$path must read copy from context.l10n',
      );
    }
  });

  test('proposal card money goes through the canonical formatter', () {
    final source = File(_proposalCard).readAsStringSync();
    expect(source.contains('CurrencyUtils.formatInt'), isTrue);
    expect(
      source.contains('formatGroupedAmount'),
      isFalse,
      reason: 'money display must not be hand-assembled in the card',
    );
  });

  test('every negotiation key exists in both catalogs', () {
    final id = File('lib/l10n/app_id.arb').readAsStringSync();
    final en = File('lib/l10n/app_en.arb').readAsStringSync();
    for (final key in [..._keys, ..._reusedKeys]) {
      expect(id.contains('"$key"'), isTrue, reason: 'app_id.arb missing $key');
      expect(en.contains('"$key"'), isTrue, reason: 'app_en.arb missing $key');
    }
  });
}
