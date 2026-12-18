import 'dart:io';

import 'package:flutter_test/flutter_test.dart';

/// Scope 5 wrong-layer purge: copy must not live in core/data/domain/provider
/// modules. These files were converged to typed/state + catalog resolution and
/// must not regress to inline sentences.
const _purged = <String, List<String>>{
  'lib/core/api/commerce_restriction_presenter.dart': [
    'Aktivitas commerce Anda saat ini dibatasi',
    'Hubungi dukungan untuk informasi lebih lanjut',
  ],
  'lib/domains/user/preference/seller/presentation/providers/withdraw_state.dart':
      [
        'Insufficient available balance',
        'You must be verified to withdraw funds',
        'Please add a default bank account first',
        'Minimum withdrawal amount is',
        'Maximum withdrawal amount is',
        'Invalid withdrawal amount',
      ],
  'lib/shared/providers/block_state_provider.dart': [
    'Anda harus login untuk memblokir user',
    'Tidak bisa memblokir diri sendiri',
    'Gagal memblokir user',
    'Anda harus login',
    'Gagal unblock user',
    'telah diblokir',
    'telah di-unblock',
  ],
  'lib/domains/finance/transaction/payment/presentation/providers/'
      'payment_initiation_notifier.dart': [
    'Mohon tunggu',
    'Batas waktu pembayaran pesanan ini telah berakhir',
    'Pembayaran tidak bisa diproses pada status saat ini',
    'Referensi pembayaran wajib diisi',
    'Koneksi bermasalah',
    'Terjadi kesalahan. Silakan coba lagi.',
    'Order ID is required',
    'Metode pembayaran belum dipilih',
  ],
  'lib/domains/social/comment/presentation/providers/comment_notifier.dart': [
    'Failed to load comments',
    'Tidak ada komentar untuk dikirim ulang',
    'Gagal menghapus komentar',
    'Body cannot be empty',
    'Body too long',
    'Validation failed',
  ],
  'lib/domains/chat/chat/presentation/providers/chat_notifier.dart': [
    'Gagal menyinkronkan percakapan',
    'Sebagian riwayat belum tersinkronkan',
    'Media belum bisa dikirim pada percakapan ini',
    'Upload media gagal',
    'Gagal mengirim pesan.',
  ],
  'lib/domains/system/report/presentation/providers/report/report_notifier.dart':
      [
        'Fitur laporan ini belum tersedia.',
        'Invalid report request',
        'Anda harus login untuk melaporkan',
      ],
  'lib/domains/user/profile/presentation/providers/phone_verification_provider.dart':
      [
        'Invalid phone number format',
        'OTP code must be 6 digits',
        'Verification failed',
        'Invalid OTP code',
        'OTP code expired. Send new code',
        'Phone number already registered to another account',
      ],
  'lib/features/home/presentation/providers/feed_renderers.dart': [
    'Hapus Post?',
    'Post ini akan dihapus.',
    'Post berhasil dihapus',
    'Gagal menghapus post',
    'Dipromosikan',
    'Bid saat ini',
    'Mulai dari',
    'Dimulai dalam',
    'Sisa waktu',
    'Tidak tersedia',
    'Postingan oleh',
  ],
  'lib/domains/commerce/pricing/discount/domain/use_cases/create_discount_use_case.dart':
      [
        'sudah digunakan',
        'Tanggal kedaluwarsa harus di masa depan',
        'Nilai diskon persentase harus antara 1-100',
        'Nilai diskon harus lebih dari 0',
        'Seller ID harus diisi untuk diskon',
        'Gagal membuat diskon',
      ],
  'lib/domains/commerce/pricing/discount/data/datasources/discount_api_datasource.dart':
      ['Terjadi kesalahan. Coba lagi.', 'Request failed'],
  'lib/domains/commerce/catalog/auction/presentation/providers/auction_notifier.dart':
      [
        'Lelang sudah berakhir',
        'Lelang belum dimulai',
        'Lelang tidak aktif',
        'Bid minimum:',
        'Tidak dapat bid pada lelang sendiri',
        'Bid berhasil ditempatkan',
        'Gagal membuat lelang',
        'Lelang berhasil dibuat',
        'Lelang berhasil diupdate',
        'Lelang berhasil dibatalkan',
        'Lelang dijadwalkan ulang',
      ],
  'lib/domains/commerce/catalog/auction/presentation/providers/seller_auctions_pager.dart':
      ['Gagal memuat lelang'],
  'lib/domains/commerce/catalog/for_sale/presentation/providers/seller_for_sale_pager.dart':
      ['Gagal memuat For Sale'],
  'lib/domains/commerce/pricing/discount/domain/use_cases/validate_discount_use_case.dart':
      [
        'Kode promo tidak valid.',
        'Kode promo sedang tidak aktif.',
        'Kode promo sudah kedaluwarsa.',
        'Kuota kode promo sudah habis.',
        'Belum memenuhi minimum pembelian',
        'Kode promo tidak dapat digunakan untuk pesanan ini.',
        'Produk tidak dapat dibeli untuk checkout ini.',
        'Gagal memeriksa kode promo',
      ],
  'lib/domains/commerce/pricing/discount/domain/use_cases/validate_discount_update_use_case.dart':
      [
        "'Description cannot be empty'",
        "'Cannot shorten validity period for discount that has been used'",
        "'Usage limit cannot be less than current usage",
      ],
  'lib/domains/system/report/data/repositories/report_repository_impl.dart': [
    'Anda sudah melaporkan konten ini.',
    'Target laporan tidak ditemukan.',
    'Laporan tidak valid.',
    'Gagal membuat laporan',
    'Gagal mengambil daftar laporan',
  ],
  'lib/domains/user/profile/data/repositories/bank_account_repository_impl.dart':
      [
        'Gagal memuat rekening bank',
        'Gagal menambahkan rekening bank',
        'Gagal menghapus rekening bank',
        'Gagal mengatur rekening utama',
      ],
  'lib/features/home/presentation/providers/feed/feed_notifier.dart': [
    'Coba lagi beberapa saat.',
  ],
  'lib/domains/commerce/transaction/checkout/data/repositories/checkout_repository_impl.dart':
      [
        'ID produk tidak valid',
        'Token harga tidak valid',
        'Terjadi kesalahan jaringan',
        'Terjadi kesalahan pada server',
        'Terjadi kesalahan tidak terduga',
        'Penawaran ongkir tidak ditemukan',
        'Penawaran ongkir sudah kedaluwarsa',
        'Alamat pengiriman tidak sesuai',
        'Kode promo tidak dapat digunakan',
        'Aktivitas commerce Anda saat ini dibatasi.',
      ],
  'lib/domains/commerce/transaction/checkout/domain/usecases/create_order_usecase.dart':
      [
        'ID produk tidak valid',
        'Token harga tidak valid',
        'Nama penerima wajib diisi',
        'Nomor HP penerima wajib diisi',
      ],
  'lib/core/media/media_upload_orchestrator.dart': [
    'Gagal memilih media',
    'Gagal membuka kamera',
    'Gagal memilih video',
    'Gagal memilih foto',
    'Maksimal ',
    'Ukuran video maksimal',
    'Ukuran foto maksimal',
    'Upload media gagal',
  ],
  'lib/domains/user/profile/data/services/phone_verification_service.dart': [
    'Invalid phone number format',
    'Verification failed',
    'Too many requests',
    'Network error. Please check your connection',
    'Invalid OTP code',
    'OTP expired',
    'No verification in progress',
    'Nomor terverifikasi tidak tersedia',
    'Nomor ini belum tersimpan',
    'Nomor yang diverifikasi berbeda',
  ],
  'lib/domains/user/preference/seller/data/repositories/seller_repository_impl.dart':
      [
        'Minimum withdrawal amount',
        'Maximum withdrawal amount',
        'Invalid withdrawal amount',
        'Insufficient available balance',
        'You must be verified to withdraw funds',
        'Rekening bank Anda belum ditinjau',
        'Please add a default bank account first',
        'Failed to get withdrawal history',
      ],
};

const _requiredKeys = [
  'commerceRestrictionSnackbar',
  'sellerWithdrawRequestFailed',
  'sellerWithdrawInvalidAmount',
  'blockActionLoginRequired',
  'blockActionUnblockLoginRequired',
  'blockActionCannotBlockSelf',
  'paymentInitiationCooldown',
  'paymentInitiationWindowClosed',
  'paymentInitiationUnknown',
  'discussionBodyEmpty',
  'discussionBodyTooLong',
  'discussionNothingToRetry',
  'reportUnsupportedType',
  'reportLoginRequired',
  'phoneInvalidNumber',
  'phoneOtpLength',
  'phoneOtpInvalid',
  'phoneOtpExpired',
  'phoneAlreadyRegistered',
  'phoneVerificationFailed',
  'phoneVerificationUnknown',
  'feedPostByAuthor',
  'feedAuctionCurrentBid',
  'feedAuctionStartPrice',
  'feedAuctionBidCount',
  'discountCreateCodeAlreadyUsed',
  'discountCreateExpiryNotFuture',
  'discountCreatePercentageOutOfRange',
  'discountCreateAmountNotPositive',
  'discountCreateSellerRequired',
  'discountCreateFailed',
  'auctionLoadFailed',
  'auctionBidNotStarted',
  'auctionBidOwnAuction',
  'auctionCreateFailed',
  'auctionUpdateFailed',
  'auctionCancelFailed',
  'auctionBidPlacedSuccess',
  'auctionCreateSuccess',
  'auctionUpdateSuccess',
  'auctionCancelSuccess',
  'auctionRelistSuccess',
  'promotionProductLoadFailed',
  'commercePickerLoadFailed',
  'discountInvalidCode',
  'discountInactive',
  'discountExpired',
  'discountUsageLimitExceeded',
  'discountMinPurchaseNotMet',
  'discountNotApplicableForOrder',
  'discountContextUnavailable',
  'discountSystemError',
  'discountUpdateDescriptionRequired',
  'discountUpdateCannotShortenValidity',
  'discountUpdateUsageLimitBelowCurrent',
  'reportAlreadyReported',
  'reportTargetNotFound',
  'checkoutInvalidResponse',
  'checkoutResourceConflict',
  'checkoutValidationFailed',
  'checkoutNetworkError',
  'checkoutServerError',
  'checkoutUnexpectedError',
  'checkoutIncompleteResponse',
  'checkoutProductSoldOut',
  'checkoutPreviewInvalid',
  'checkoutCommerceRestricted',
  'mediaPickFailed',
  'mediaPickVideoFailed',
  'mediaPickPhotoFailed',
  'mediaLimitPhotos',
  'mediaLimitPhotosVideos',
  'mediaVideoMaxSize',
  'mediaPhotoMaxSize',
  'mediaUploadFailedOne',
  'mediaUploadFailedMany',
  'sellerWithdrawInsufficientBalance',
  'sellerWithdrawNotVerified',
  'sellerWithdrawBankNotApproved',
  'sellerWithdrawBankMissing',
];

void main() {
  test('wrong-layer copy stays purged', () {
    final offenders = <String>[];
    for (final entry in _purged.entries) {
      final source = File(entry.key).readAsStringSync();
      for (final literal in entry.value) {
        if (source.contains(literal)) {
          offenders.add('${entry.key}: $literal');
        }
      }
    }
    expect(offenders, isEmpty, reason: offenders.join('\n'));

    for (final path in ['lib/l10n/app_id.arb', 'lib/l10n/app_en.arb']) {
      final source = File(path).readAsStringSync();
      for (final key in _requiredKeys) {
        expect(source, contains('"$key"'), reason: '$path missing $key');
      }
    }
  });

  test('the presenter resolves the sentence through the catalog', () {
    final source = File(
      'lib/core/api/commerce_restriction_presenter.dart',
    ).readAsStringSync();
    expect(source, contains('commerceRestrictionSnackbar'));
  });

  test('withdraw errors are typed, not copy', () {
    final state = File(
      'lib/domains/user/preference/seller/presentation/providers/'
      'withdraw_state.dart',
    ).readAsStringSync();
    expect(state, contains('enum WithdrawErrorCode'));
    expect(state, isNot(contains('final String message')));

    final resolver = File(
      'lib/domains/user/preference/seller/presentation/utils/'
      'withdraw_error_labels.dart',
    );
    expect(resolver.existsSync(), isTrue);
    expect(resolver.readAsStringSync(), contains('withdrawErrorMessage'));
  });

  test('block actions are typed, not copy, with one state authority', () {
    final state = File(
      'lib/shared/providers/block_action_state.dart',
    ).readAsStringSync();
    expect(state, contains('enum BlockActionFailure'));
    expect(state, isNot(contains('String? error')));
    expect(state, isNot(contains('successMessage')));

    final provider = File(
      'lib/shared/providers/block_state_provider.dart',
    ).readAsStringSync();
    expect(provider, isNot(contains('class BlockActionState')));

    final resolver = File(
      'lib/shared/presentation/labels/block_action_labels.dart',
    );
    expect(resolver.existsSync(), isTrue);
    expect(resolver.readAsStringSync(), contains('blockActionFailureMessage'));
  });

  test('payment initiation failures are typed, not copy', () {
    final state = File(
      'lib/domains/finance/transaction/payment/presentation/providers/'
      'payment_initiation_state.dart',
    ).readAsStringSync();
    expect(state, contains('enum PaymentInitiationFailure'));
    expect(state, isNot(contains('final String? error')));

    final notifier = File(
      'lib/domains/finance/transaction/payment/presentation/providers/'
      'payment_initiation_notifier.dart',
    ).readAsStringSync();
    expect(notifier, isNot(contains('state.copyWith(error')));

    final resolver = File(
      'lib/domains/finance/transaction/payment/presentation/utils/'
      'payment_initiation_labels.dart',
    );
    expect(resolver.existsSync(), isTrue);
    expect(
      resolver.readAsStringSync(),
      contains('paymentInitiationFailureMessage'),
    );
  });

  test('comment failures are typed, not copy', () {
    final state = File(
      'lib/domains/social/comment/presentation/providers/comment_state.dart',
    ).readAsStringSync();
    expect(state, contains('enum CommentLoadFailure'));
    expect(state, isNot(contains('final String? error')));

    final codes = File(
      'lib/domains/social/comment/presentation/providers/'
      'comment_failure_codes.dart',
    );
    expect(codes.existsSync(), isTrue);
    expect(codes.readAsStringSync(), contains('commentBodyEmptyCode'));

    final screen = File(
      'lib/domains/social/comment/presentation/screens/discussion_screen.dart',
    ).readAsStringSync();
    expect(screen, contains('_commentFailureCopy'));
  });

  test('chat failures are typed signals, not copy', () {
    final state = File(
      'lib/domains/chat/chat/presentation/providers/chat_state.dart',
    ).readAsStringSync();
    expect(state, contains('enum ChatDetailFailure'));
    expect(state, contains('enum ChatRecoveryFailure'));
    expect(state, isNot(contains('String? recoveryError')));
    expect(state, contains('ChatDetailFailure? failure'));
    expect(state, contains('ChatRecoveryFailure? recoveryFailure'));

    final listScreen = File(
      'lib/domains/chat/chat/presentation/screens/chat_list_screen.dart',
    ).readAsStringSync();
    expect(listScreen, contains('state.hasError'));
  });

  test('report failures are typed, not copy', () {
    final state = File(
      'lib/domains/system/report/presentation/providers/report/report_state.dart',
    ).readAsStringSync();
    expect(state, contains('enum ReportSubmitFailure'));
    expect(state, isNot(contains('final String? error')));
    expect(state, contains('bool hasError'));
  });

  test('phone verification failures are typed, not copy', () {
    final state = File(
      'lib/domains/user/profile/presentation/providers/'
      'phone_verification_provider.dart',
    ).readAsStringSync();
    expect(state, contains('enum PhoneVerificationFailure'));
    expect(state, isNot(contains('String? errorMessage')));

    final resolver = File(
      'lib/domains/user/profile/presentation/utils/'
      'phone_verification_labels.dart',
    );
    expect(resolver.existsSync(), isTrue);
    expect(
      resolver.readAsStringSync(),
      contains('phoneVerificationFailureMessage'),
    );
  });

  test('seller withdrawal failures are typed, not copy', () {
    final repository = File(
      'lib/domains/user/preference/seller/data/repositories/'
      'seller_repository_impl.dart',
    ).readAsStringSync();
    expect(repository, contains('WithdrawFailure'));
    expect(repository, isNot(contains("Result.error('Minimum withdrawal")));

    final state = File(
      'lib/domains/user/preference/seller/presentation/providers/'
      'withdraw_state.dart',
    ).readAsStringSync();
    expect(state, contains('enum WithdrawErrorCode'));
    expect(state, isNot(contains('serverMessage')));

    final resolver = File(
      'lib/domains/user/preference/seller/presentation/utils/'
      'withdraw_error_labels.dart',
    ).readAsStringSync();
    expect(resolver, contains('sellerWithdrawInsufficientBalance'));
    expect(resolver, contains('sellerWithdrawBankNotApproved'));
  });

  test('phone verification service emits machine codes, not copy', () {
    final service = File(
      'lib/domains/user/profile/data/services/phone_verification_service.dart',
    ).readAsStringSync();
    expect(service, contains('invalid_otp_code'));
    expect(service, isNot(contains('Invalid OTP code')));
    expect(service, isNot(contains('No verification in progress')));
    expect(service, isNot(contains('Nomor ini belum tersimpan')));
  });

  test('media orchestrator resolves pick copy through the catalog', () {
    final source = File(
      'lib/core/media/media_upload_orchestrator.dart',
    ).readAsStringSync();
    expect(source, contains('context.l10n.mediaPickFailed'));
    expect(source, contains('context.l10n.mediaCameraOpenFailed'));
    expect(source, isNot(contains("'Gagal memilih media")));
    expect(source, isNot(contains("'Maksimal ")));
  });

  test('checkout failures are typed, not copy', () {
    final repository = File(
      'lib/domains/commerce/transaction/checkout/data/repositories/'
      'checkout_repository_impl.dart',
    ).readAsStringSync();
    expect(repository, contains('enum CheckoutFailure'));
    expect(repository, isNot(contains('userFriendlyMessage')));

    final useCase = File(
      'lib/domains/commerce/transaction/checkout/domain/usecases/'
      'create_order_usecase.dart',
    ).readAsStringSync();
    expect(useCase, contains('CheckoutFailure'));
    expect(useCase, isNot(contains("Result.error('ID produk")));

    final resolver = File(
      'lib/domains/commerce/transaction/checkout/presentation/utils/'
      'checkout_failure_labels.dart',
    );
    expect(resolver.existsSync(), isTrue);
    expect(resolver.readAsStringSync(), contains('checkoutFailureMessage'));
  });

  test('feed failures are boolean signals, not copy', () {
    final state = File(
      'lib/features/home/presentation/providers/feed/feed_state.dart',
    ).readAsStringSync();
    expect(state, contains('bool hasError'));
    expect(state, contains('bool hasRefreshError'));
    expect(state, isNot(contains('String? errorMessage')));
    expect(state, isNot(contains('String? refreshError')));

    final notifier = File(
      'lib/features/home/presentation/providers/feed/feed_notifier.dart',
    ).readAsStringSync();
    expect(notifier, isNot(contains('errorMessage:')));
    expect(notifier, isNot(contains('refreshError:')));
  });

  test('report and bank failures are typed, not copy', () {
    final reportState = File(
      'lib/domains/system/report/presentation/providers/report/'
      'report_state.dart',
    ).readAsStringSync();
    expect(reportState, isNot(contains('serverMessage')));
    expect(reportState, contains('alreadyReported'));

    final reportRepository = File(
      'lib/domains/system/report/data/repositories/report_repository_impl.dart',
    ).readAsStringSync();
    expect(reportRepository, contains('ReportRepositoryException'));
    expect(reportRepository, isNot(contains('_extractErrorMessage')));

    final bankRepository = File(
      'lib/domains/user/profile/data/repositories/'
      'bank_account_repository_impl.dart',
    ).readAsStringSync();
    expect(bankRepository, contains('BankAccountFailure'));
    expect(bankRepository, isNot(contains("Result.error('Gagal")));

    final bankResolver = File(
      'lib/domains/user/profile/presentation/utils/'
      'bank_account_error_labels.dart',
    );
    expect(bankResolver.existsSync(), isTrue);
    expect(
      bankResolver.readAsStringSync(),
      contains('bankAccountFailureMessage'),
    );
  });

  test('discount validation failures are typed, not copy', () {
    final result = File(
      'lib/domains/commerce/pricing/discount/domain/entities/'
      'discount_validation_result.dart',
    ).readAsStringSync();
    expect(result, contains('enum DiscountValidationFailure'));
    expect(result, isNot(contains('String? errorMessage')));

    final validate = File(
      'lib/domains/commerce/pricing/discount/domain/use_cases/'
      'validate_discount_use_case.dart',
    ).readAsStringSync();
    expect(validate, isNot(contains("return 'Kode promo")));

    final update = File(
      'lib/domains/commerce/pricing/discount/domain/use_cases/'
      'validate_discount_update_use_case.dart',
    ).readAsStringSync();
    expect(update, contains('enum DiscountUpdateFailure'));

    final resolver = File(
      'lib/domains/commerce/pricing/discount/presentation/utils/'
      'discount_validation_labels.dart',
    );
    expect(resolver.existsSync(), isTrue);
    expect(
      resolver.readAsStringSync(),
      contains('discountValidationFailureMessage'),
    );
  });

  test('auction failures are typed, not copy', () {
    final state = File(
      'lib/domains/commerce/catalog/auction/presentation/providers/'
      'auction_state.dart',
    ).readAsStringSync();
    expect(state, contains('enum AuctionFailure'));
    expect(state, isNot(contains('final String? error;')));
    expect(state, isNot(contains('final String? successMessage;')));

    final notifier = File(
      'lib/domains/commerce/catalog/auction/presentation/providers/'
      'auction_notifier.dart',
    ).readAsStringSync();
    expect(notifier, isNot(contains('successMessage:')));

    final resolver = File(
      'lib/domains/commerce/catalog/auction/presentation/utils/'
      'auction_action_labels.dart',
    );
    expect(resolver.existsSync(), isTrue);
    expect(resolver.readAsStringSync(), contains('auctionFailureMessage'));
  });

  test('seller pagers carry signals, not copy', () {
    final forSale = File(
      'lib/domains/commerce/catalog/for_sale/presentation/providers/'
      'seller_for_sale_pager.dart',
    ).readAsStringSync();
    expect(forSale, contains('hasInitialError'));
    expect(forSale, isNot(contains('String? initialError')));

    final auctions = File(
      'lib/domains/commerce/catalog/auction/presentation/providers/'
      'seller_auctions_pager.dart',
    ).readAsStringSync();
    expect(auctions, contains('hasLoadMoreError'));
    expect(auctions, isNot(contains('String? loadMoreError')));
  });

  test('create-discount failures are typed, not copy', () {
    final useCase = File(
      'lib/domains/commerce/pricing/discount/domain/use_cases/'
      'create_discount_use_case.dart',
    ).readAsStringSync();
    expect(useCase, contains('enum CreateDiscountFailure'));

    final resolver = File(
      'lib/domains/commerce/pricing/discount/presentation/utils/'
      'discount_create_failure_labels.dart',
    );
    expect(resolver.existsSync(), isTrue);
    expect(
      resolver.readAsStringSync(),
      contains('createDiscountFailureMessage'),
    );
  });

  test('the detector can actually fail (negative proof)', () {
    const synthetic =
        r"final msg = 'Aktivitas commerce Anda saat ini dibatasi. $action';";
    expect(synthetic.contains(_purged.values.first.first), isTrue);
  });
}
