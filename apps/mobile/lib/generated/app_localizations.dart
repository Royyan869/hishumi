import 'dart:async';

import 'package:flutter/foundation.dart';
import 'package:flutter/widgets.dart';
import 'package:flutter_localizations/flutter_localizations.dart';
import 'package:intl/intl.dart' as intl;

import 'app_localizations_en.dart';
import 'app_localizations_id.dart';

// ignore_for_file: type=lint

/// Callers can lookup localized strings with an instance of AppLocalizations
/// returned by `AppLocalizations.of(context)`.
///
/// Applications need to include `AppLocalizations.delegate()` in their app's
/// `localizationDelegates` list, and the locales they support in the app's
/// `supportedLocales` list. For example:
///
/// ```dart
/// import 'generated/app_localizations.dart';
///
/// return MaterialApp(
///   localizationsDelegates: AppLocalizations.localizationsDelegates,
///   supportedLocales: AppLocalizations.supportedLocales,
///   home: MyApplicationHome(),
/// );
/// ```
///
/// ## Update pubspec.yaml
///
/// Please make sure to update your pubspec.yaml to include the following
/// packages:
///
/// ```yaml
/// dependencies:
///   # Internationalization support.
///   flutter_localizations:
///     sdk: flutter
///   intl: any # Use the pinned version from flutter_localizations
///
///   # Rest of dependencies
/// ```
///
/// ## iOS Applications
///
/// iOS applications define key application metadata, including supported
/// locales, in an Info.plist file that is built into the application bundle.
/// To configure the locales supported by your app, you’ll need to edit this
/// file.
///
/// First, open your project’s ios/Runner.xcworkspace Xcode workspace file.
/// Then, in the Project Navigator, open the Info.plist file under the Runner
/// project’s Runner folder.
///
/// Next, select the Information Property List item, select Add Item from the
/// Editor menu, then select Localizations from the pop-up menu.
///
/// Select and expand the newly-created Localizations item then, for each
/// locale your application supports, add a new item and select the locale
/// you wish to add from the pop-up menu in the Value field. This list should
/// be consistent with the languages listed in the AppLocalizations.supportedLocales
/// property.
abstract class AppLocalizations {
  AppLocalizations(String locale)
    : localeName = intl.Intl.canonicalizedLocale(locale.toString());

  final String localeName;

  static AppLocalizations? of(BuildContext context) {
    return Localizations.of<AppLocalizations>(context, AppLocalizations);
  }

  static const LocalizationsDelegate<AppLocalizations> delegate =
      _AppLocalizationsDelegate();

  /// A list of this localizations delegate along with the default localizations
  /// delegates.
  ///
  /// Returns a list of localizations delegates containing this delegate along with
  /// GlobalMaterialLocalizations.delegate, GlobalCupertinoLocalizations.delegate,
  /// and GlobalWidgetsLocalizations.delegate.
  ///
  /// Additional delegates can be added by appending to this list in
  /// MaterialApp. This list does not have to be used at all if a custom list
  /// of delegates is preferred or required.
  static const List<LocalizationsDelegate<dynamic>> localizationsDelegates =
      <LocalizationsDelegate<dynamic>>[
        delegate,
        GlobalMaterialLocalizations.delegate,
        GlobalCupertinoLocalizations.delegate,
        GlobalWidgetsLocalizations.delegate,
      ];

  /// A list of this localizations delegate's supported locales.
  static const List<Locale> supportedLocales = <Locale>[
    Locale('en'),
    Locale('id'),
  ];

  /// The application name
  ///
  /// In id, this message translates to:
  /// **'HiShumi'**
  String get appName;

  /// Login button text
  ///
  /// In id, this message translates to:
  /// **'Masuk'**
  String get login;

  /// Register button text
  ///
  /// In id, this message translates to:
  /// **'Daftar'**
  String get register;

  /// Logout button text
  ///
  /// In id, this message translates to:
  /// **'Keluar'**
  String get logout;

  /// Language change success message
  ///
  /// In id, this message translates to:
  /// **'Bahasa berhasil diubah'**
  String get languageChanged;

  /// Language setting label
  ///
  /// In id, this message translates to:
  /// **'Bahasa'**
  String get language;

  /// Indonesian language name
  ///
  /// In id, this message translates to:
  /// **'Bahasa Indonesia'**
  String get indonesian;

  /// English language name
  ///
  /// In id, this message translates to:
  /// **'English'**
  String get english;

  /// Koi community title
  ///
  /// In id, this message translates to:
  /// **'Komunitas Koi Indonesia'**
  String get koiCommunity;

  /// Home tab label
  ///
  /// In id, this message translates to:
  /// **'Beranda'**
  String get home;

  /// No description provided for @navHome.
  ///
  /// In id, this message translates to:
  /// **'Beranda'**
  String get navHome;

  /// No description provided for @navMarketplace.
  ///
  /// In id, this message translates to:
  /// **'Pasar'**
  String get navMarketplace;

  /// No description provided for @navCreate.
  ///
  /// In id, this message translates to:
  /// **'Buat'**
  String get navCreate;

  /// No description provided for @navOrders.
  ///
  /// In id, this message translates to:
  /// **'Pesanan'**
  String get navOrders;

  /// No description provided for @navSettings.
  ///
  /// In id, this message translates to:
  /// **'Setelan'**
  String get navSettings;

  /// Collections tab label
  ///
  /// In id, this message translates to:
  /// **'Koleksi'**
  String get products;

  /// Articles tab label
  ///
  /// In id, this message translates to:
  /// **'Artikel'**
  String get articles;

  /// Settings tab label
  ///
  /// In id, this message translates to:
  /// **'Pengaturan'**
  String get settings;

  /// Help and support menu item
  ///
  /// In id, this message translates to:
  /// **'Bantuan & Dukungan'**
  String get helpSupport;

  /// Theme setting label
  ///
  /// In id, this message translates to:
  /// **'Tema'**
  String get theme;

  /// Light theme option
  ///
  /// In id, this message translates to:
  /// **'Terang'**
  String get lightTheme;

  /// Dark theme option
  ///
  /// In id, this message translates to:
  /// **'Gelap'**
  String get darkTheme;

  /// Profile label
  ///
  /// In id, this message translates to:
  /// **'Profil'**
  String get profile;

  /// Edit profile button
  ///
  /// In id, this message translates to:
  /// **'Edit Profil'**
  String get editProfile;

  /// Share button
  ///
  /// In id, this message translates to:
  /// **'Bagikan'**
  String get share;

  /// Follow button
  ///
  /// In id, this message translates to:
  /// **'Ikuti'**
  String get follow;

  /// Chat button
  ///
  /// In id, this message translates to:
  /// **'Chat'**
  String get chat;

  /// Save button
  ///
  /// In id, this message translates to:
  /// **'Simpan'**
  String get save;

  /// Cancel button
  ///
  /// In id, this message translates to:
  /// **'Batal'**
  String get cancel;

  /// Auction tab label
  ///
  /// In id, this message translates to:
  /// **'Lelang'**
  String get auction;

  /// Messages label
  ///
  /// In id, this message translates to:
  /// **'Pesan'**
  String get messages;

  /// Notifications label
  ///
  /// In id, this message translates to:
  /// **'Notifikasi'**
  String get notifications;

  /// App preferences section
  ///
  /// In id, this message translates to:
  /// **'Preferensi Aplikasi'**
  String get appPreferences;

  /// Security menu
  ///
  /// In id, this message translates to:
  /// **'Keamanan'**
  String get security;

  /// Notification settings menu
  ///
  /// In id, this message translates to:
  /// **'Pengaturan Notifikasi'**
  String get notificationSettings;

  /// Blocked users setting
  ///
  /// In id, this message translates to:
  /// **'Pengguna Diblokir'**
  String get blockedUsers;

  /// Analytics setting
  ///
  /// In id, this message translates to:
  /// **'Analitik'**
  String get analytics;

  /// Support and legal section
  ///
  /// In id, this message translates to:
  /// **'Dukungan & Hukum'**
  String get supportLegal;

  /// Help and support title
  ///
  /// In id, this message translates to:
  /// **'Bantuan & Dukungan'**
  String get helpSupportTitle;

  /// Help support description
  ///
  /// In id, this message translates to:
  /// **'Dapatkan bantuan dan hubungi dukungan'**
  String get getHelpContactSupport;

  /// Terms of service
  ///
  /// In id, this message translates to:
  /// **'Syarat Layanan'**
  String get termsOfService;

  /// Terms description
  ///
  /// In id, this message translates to:
  /// **'Baca syarat dan ketentuan kami'**
  String get readTermsConditions;

  /// Privacy policy
  ///
  /// In id, this message translates to:
  /// **'Kebijakan Privasi'**
  String get privacyPolicy;

  /// Privacy policy description
  ///
  /// In id, this message translates to:
  /// **'Pelajari bagaimana kami melindungi data Anda'**
  String get learnDataProtection;

  /// About HiShumi
  ///
  /// In id, this message translates to:
  /// **'Tentang HiShumi'**
  String get aboutHiShumi;

  /// About app description
  ///
  /// In id, this message translates to:
  /// **'Versi aplikasi dan informasi'**
  String get appVersionInformation;

  /// Account management section
  ///
  /// In id, this message translates to:
  /// **'Manajemen Akun'**
  String get accountManagement;

  /// Sign out
  ///
  /// In id, this message translates to:
  /// **'Keluar'**
  String get signOut;

  /// Sign out description
  ///
  /// In id, this message translates to:
  /// **'Keluar dari akun Anda'**
  String get signOutAccount;

  /// Deactivate account
  ///
  /// In id, this message translates to:
  /// **'Nonaktifkan Akun'**
  String get deactivateAccount;

  /// Guest role
  ///
  /// In id, this message translates to:
  /// **'Tamu'**
  String get guest;

  /// User role
  ///
  /// In id, this message translates to:
  /// **'Pengguna'**
  String get user;

  /// Admin role
  ///
  /// In id, this message translates to:
  /// **'Admin'**
  String get admin;

  /// Tombstone shown when a chat message is hidden by moderation
  ///
  /// In id, this message translates to:
  /// **'Pesan disembunyikan moderator'**
  String get hiddenMessageByModerator;

  /// Buyer role
  ///
  /// In id, this message translates to:
  /// **'Pembeli'**
  String get buyer;

  /// App description in about
  ///
  /// In id, this message translates to:
  /// **'HiShumi - Platform Koi untuk Perdagangan Sosial'**
  String get koiSocialCommercePlatform;

  /// App version
  ///
  /// In id, this message translates to:
  /// **'Versi 1.0.0'**
  String get version;

  /// Copyright text
  ///
  /// In id, this message translates to:
  /// **'© {year} Tim HiShumi'**
  String copyrightHiShumiTeam(Object year);

  /// HiShumi description
  ///
  /// In id, this message translates to:
  /// **'HiShumi adalah platform social commerce pertama yang dirancang khusus untuk komunitas koi Indonesia.'**
  String get hishumiDescription;

  /// Close button
  ///
  /// In id, this message translates to:
  /// **'Tutup'**
  String get close;

  /// Sign out confirmation
  ///
  /// In id, this message translates to:
  /// **'Apakah Anda yakin ingin keluar dari akun Anda?'**
  String get signOutConfirm;

  /// Sign out success message
  ///
  /// In id, this message translates to:
  /// **'Berhasil keluar'**
  String get signedOutSuccessfully;

  /// Deactivate account dialog title
  ///
  /// In id, this message translates to:
  /// **'Nonaktifkan Akun'**
  String get deactivateAccountTitle;

  /// Deactivate account description
  ///
  /// In id, this message translates to:
  /// **'Akun Anda akan dinonaktifkan sementara. Anda dapat mengaktifkannya kembali kapan saja dengan masuk lagi.'**
  String get deactivateAccountDescription;

  /// Deactivation reason label
  ///
  /// In id, this message translates to:
  /// **'Alasan nonaktivasi:'**
  String get reasonForDeactivation;

  /// Select reason placeholder
  ///
  /// In id, this message translates to:
  /// **'Pilih alasan'**
  String get selectReason;

  /// Privacy concerns reason
  ///
  /// In id, this message translates to:
  /// **'Masalah privasi'**
  String get privacyConcerns;

  /// Not using app reason
  ///
  /// In id, this message translates to:
  /// **'Tidak menggunakan aplikasi'**
  String get notUsingApp;

  /// Technical issues reason
  ///
  /// In id, this message translates to:
  /// **'Masalah teknis'**
  String get technicalIssues;

  /// Security concerns reason
  ///
  /// In id, this message translates to:
  /// **'Masalah keamanan'**
  String get securityConcerns;

  /// Taking break reason
  ///
  /// In id, this message translates to:
  /// **'Mengambil istirahat'**
  String get takingBreak;

  /// Other reason
  ///
  /// In id, this message translates to:
  /// **'Lainnya'**
  String get other;

  /// Additional notes label
  ///
  /// In id, this message translates to:
  /// **'Catatan tambahan (opsional)'**
  String get additionalNotesOptional;

  /// Additional notes placeholder
  ///
  /// In id, this message translates to:
  /// **'Tolong beri tahu kami lebih lanjut...'**
  String get pleaseTellUsMore;

  /// Deactivate button
  ///
  /// In id, this message translates to:
  /// **'Nonaktifkan'**
  String get deactivate;

  /// Account deactivated success
  ///
  /// In id, this message translates to:
  /// **'Akun berhasil dinonaktifkan'**
  String get accountDeactivatedSuccessfully;

  /// Failed to deactivate account error
  ///
  /// In id, this message translates to:
  /// **'Gagal menonaktifkan akun'**
  String get failedToDeactivateAccount;

  /// Security screen title
  ///
  /// In id, this message translates to:
  /// **'Keamanan'**
  String get securityTitle;

  /// Login required message
  ///
  /// In id, this message translates to:
  /// **'Silakan masuk untuk mengelola akun Anda'**
  String get pleaseLoginToManage;

  /// Email address label
  ///
  /// In id, this message translates to:
  /// **'Alamat Email'**
  String get emailAddress;

  /// Verified status
  ///
  /// In id, this message translates to:
  /// **'Terverifikasi'**
  String get verified;

  /// Resend verification button
  ///
  /// In id, this message translates to:
  /// **'Kirim Ulang Email Verifikasi'**
  String get resendVerificationEmail;

  /// Current password field
  ///
  /// In id, this message translates to:
  /// **'Kata Sandi Saat Ini'**
  String get currentPassword;

  /// Password management section
  ///
  /// In id, this message translates to:
  /// **'Manajemen Kata Sandi'**
  String get passwordManagement;

  /// Change password title
  ///
  /// In id, this message translates to:
  /// **'Ubah Kata Sandi'**
  String get changePassword;

  /// Current password placeholder
  ///
  /// In id, this message translates to:
  /// **'Masukkan kata sandi saat ini'**
  String get enterCurrentPassword;

  /// New password field
  ///
  /// In id, this message translates to:
  /// **'Kata Sandi Baru'**
  String get newPassword;

  /// New password placeholder
  ///
  /// In id, this message translates to:
  /// **'Masukkan kata sandi baru Anda'**
  String get enterNewPassword;

  /// Confirm password field
  ///
  /// In id, this message translates to:
  /// **'Konfirmasi Kata Sandi Baru'**
  String get confirmNewPassword;

  /// Confirm password placeholder
  ///
  /// In id, this message translates to:
  /// **'Konfirmasi kata sandi baru Anda'**
  String get confirmNewPasswordPlaceholder;

  /// Update password button
  ///
  /// In id, this message translates to:
  /// **'Perbarui Kata Sandi'**
  String get updatePassword;

  /// Strong password message
  ///
  /// In id, this message translates to:
  /// **'Pilih kata sandi yang kuat dengan minimal 8 karakter, termasuk huruf besar, huruf kecil, dan angka.'**
  String get strongPasswordMessage;

  /// Advanced security section
  ///
  /// In id, this message translates to:
  /// **'Keamanan Lanjutan'**
  String get advancedSecurity;

  /// Login sessions setting
  ///
  /// In id, this message translates to:
  /// **'Sesi Login'**
  String get loginSessions;

  /// No description provided for @noActiveSessions.
  ///
  /// In id, this message translates to:
  /// **'Tidak ada sesi aktif'**
  String get noActiveSessions;

  /// No description provided for @revokeSession.
  ///
  /// In id, this message translates to:
  /// **'Cabut'**
  String get revokeSession;

  /// No description provided for @revokeSessionTitle.
  ///
  /// In id, this message translates to:
  /// **'Cabut Sesi?'**
  String get revokeSessionTitle;

  /// No description provided for @revokeSessionMessage.
  ///
  /// In id, this message translates to:
  /// **'Perangkat ini akan keluar. Anda perlu masuk kembali di perangkat tersebut.'**
  String get revokeSessionMessage;

  /// No description provided for @signOutAllDevices.
  ///
  /// In id, this message translates to:
  /// **'Keluar dari semua perangkat'**
  String get signOutAllDevices;

  /// No description provided for @signOutAllDevicesTitle.
  ///
  /// In id, this message translates to:
  /// **'Keluar dari semua perangkat?'**
  String get signOutAllDevicesTitle;

  /// No description provided for @signOutAllDevicesMessage.
  ///
  /// In id, this message translates to:
  /// **'Semua sesi aktif akan dihentikan. Anda perlu masuk kembali di semua perangkat.'**
  String get signOutAllDevicesMessage;

  /// No description provided for @sessionRevokedSuccess.
  ///
  /// In id, this message translates to:
  /// **'Sesi berhasil dicabut'**
  String get sessionRevokedSuccess;

  /// No description provided for @allSessionsRevokedSuccess.
  ///
  /// In id, this message translates to:
  /// **'Berhasil keluar dari semua perangkat'**
  String get allSessionsRevokedSuccess;

  /// No description provided for @failedToLoadSessions.
  ///
  /// In id, this message translates to:
  /// **'Gagal memuat sesi. Silakan coba lagi.'**
  String get failedToLoadSessions;

  /// No description provided for @lastActive.
  ///
  /// In id, this message translates to:
  /// **'Terakhir aktif'**
  String get lastActive;

  /// No description provided for @profileJoinedAt.
  ///
  /// In id, this message translates to:
  /// **'Bergabung'**
  String get profileJoinedAt;

  /// Login sessions description
  ///
  /// In id, this message translates to:
  /// **'Kelola sesi aktif Anda'**
  String get manageActiveSessions;

  /// Delete account setting
  ///
  /// In id, this message translates to:
  /// **'Hapus Akun'**
  String get deleteAccount;

  /// Delete account confirmation. Must not claim permanent erasure: verified identity and linked sanction history are retained.
  ///
  /// In id, this message translates to:
  /// **'Akun Anda akan dinonaktifkan dan Anda akan keluar. Data identitas terverifikasi dan riwayat pelanggaran yang terkait tetap disimpan untuk keamanan dan tidak dapat digunakan untuk mendaftar ulang. Tindakan ini tidak dapat dibatalkan.'**
  String get deleteAccountConfirm;

  /// Delete button
  ///
  /// In id, this message translates to:
  /// **'Hapus'**
  String get delete;

  /// Generic error message
  ///
  /// In id, this message translates to:
  /// **'Terjadi kesalahan. Silakan coba lagi.'**
  String get anErrorOccurred;

  /// Password mismatch error
  ///
  /// In id, this message translates to:
  /// **'Kata sandi baru tidak cocok'**
  String get newPasswordsDoNotMatch;

  /// Current password required error
  ///
  /// In id, this message translates to:
  /// **'Kata sandi saat ini diperlukan'**
  String get currentPasswordRequired;

  /// New password required error
  ///
  /// In id, this message translates to:
  /// **'Kata sandi baru diperlukan'**
  String get newPasswordRequired;

  /// Confirm password required error
  ///
  /// In id, this message translates to:
  /// **'Silakan konfirmasi kata sandi baru Anda'**
  String get confirmPasswordRequired;

  /// Password update success
  ///
  /// In id, this message translates to:
  /// **'Kata sandi berhasil diperbarui!'**
  String get passwordUpdatedSuccessfully;

  /// Shipping address section
  ///
  /// In id, this message translates to:
  /// **'Alamat Pengiriman'**
  String get shippingAddress;

  /// Personal information section
  ///
  /// In id, this message translates to:
  /// **'Informasi Pribadi'**
  String get personalInformation;

  /// Street address field
  ///
  /// In id, this message translates to:
  /// **'Alamat Jalan'**
  String get streetAddress;

  /// City field
  ///
  /// In id, this message translates to:
  /// **'Kota'**
  String get city;

  /// Province field
  ///
  /// In id, this message translates to:
  /// **'Provinsi'**
  String get province;

  /// Postal code field
  ///
  /// In id, this message translates to:
  /// **'Kode Pos'**
  String get postalCode;

  /// Postal code placeholder
  ///
  /// In id, this message translates to:
  /// **'Masukkan kode pos'**
  String get enterPostalCode;

  /// Country field
  ///
  /// In id, this message translates to:
  /// **'Negara'**
  String get country;

  /// Contact and identity title
  ///
  /// In id, this message translates to:
  /// **'Informasi Kontak & Identitas'**
  String get contactIdentityInformation;

  /// Phone number field
  ///
  /// In id, this message translates to:
  /// **'Nomor Telepon'**
  String get phoneNumber;

  /// Account number field
  ///
  /// In id, this message translates to:
  /// **'Nomor Rekening'**
  String get accountNumber;

  /// Account holder name field
  ///
  /// In id, this message translates to:
  /// **'Nama Pemegang Rekening'**
  String get accountHolderName;

  /// Back button
  ///
  /// In id, this message translates to:
  /// **'Kembali'**
  String get back;

  /// Continue button
  ///
  /// In id, this message translates to:
  /// **'Lanjutkan'**
  String get continueButton;

  /// Quick help section title
  ///
  /// In id, this message translates to:
  /// **'Bantuan Cepat'**
  String get quickHelp;

  /// Browse by category section title
  ///
  /// In id, this message translates to:
  /// **'Jelajahi berdasarkan Kategori'**
  String get browseByCategory;

  /// Popular articles section title
  ///
  /// In id, this message translates to:
  /// **'Artikel Populer'**
  String get popularArticles;

  /// Help center header title
  ///
  /// In id, this message translates to:
  /// **'Bagaimana kami bisa membantu hari ini?'**
  String get howCanWeHelp;

  /// Help center header description
  ///
  /// In id, this message translates to:
  /// **'Temukan jawaban dengan cepat atau hubungi tim support kami.'**
  String get helpCenterDescription;

  /// Search help articles placeholder
  ///
  /// In id, this message translates to:
  /// **'Cari artikel bantuan...'**
  String get searchHelpArticles;

  /// Orders category
  ///
  /// In id, this message translates to:
  /// **'Pesanan'**
  String get orders;

  /// Payments category
  ///
  /// In id, this message translates to:
  /// **'Pembayaran'**
  String get payments;

  /// Selling category
  ///
  /// In id, this message translates to:
  /// **'Jual Beli'**
  String get selling;

  /// Account category
  ///
  /// In id, this message translates to:
  /// **'Akun'**
  String get account;

  /// Verification category
  ///
  /// In id, this message translates to:
  /// **'Verifikasi'**
  String get verification;

  /// Technical category
  ///
  /// In id, this message translates to:
  /// **'Teknis'**
  String get technical;

  /// Order help subtitle
  ///
  /// In id, this message translates to:
  /// **'Lacak, batalkan, atau refund pesanan'**
  String get orderHelpSubtitle;

  /// Payment help subtitle
  ///
  /// In id, this message translates to:
  /// **'Metode pembayaran dan transaksi gagal'**
  String get paymentHelpSubtitle;

  /// Selling help subtitle
  ///
  /// In id, this message translates to:
  /// **'Jadi penjual dan kelola toko Anda'**
  String get sellingHelpSubtitle;

  /// Account help subtitle
  ///
  /// In id, this message translates to:
  /// **'Profil, kata sandi, dan pengaturan'**
  String get accountHelpSubtitle;

  /// Verification help subtitle
  ///
  /// In id, this message translates to:
  /// **'Verifikasi identitas dan KTP'**
  String get verificationHelpSubtitle;

  /// Technical help subtitle
  ///
  /// In id, this message translates to:
  /// **'Masalah aplikasi dan pemecahan masalah'**
  String get technicalHelpSubtitle;

  /// Still need help section title
  ///
  /// In id, this message translates to:
  /// **'Masih butuh bantuan?'**
  String get stillNeedHelp;

  /// Contact support description
  ///
  /// In id, this message translates to:
  /// **'Tim support kami siap membantu menjawab pertanyaan atau masalah Anda.'**
  String get contactSupportDescription;

  /// Contact support button
  ///
  /// In id, this message translates to:
  /// **'Hubungi Support'**
  String get contactSupport;

  /// Help article screen title
  ///
  /// In id, this message translates to:
  /// **'Artikel Bantuan'**
  String get helpArticle;

  /// Was this helpful feedback question
  ///
  /// In id, this message translates to:
  /// **'Apakah ini membantu?'**
  String get wasThisHelpful;

  /// Yes button
  ///
  /// In id, this message translates to:
  /// **'Ya'**
  String get yes;

  /// No button
  ///
  /// In id, this message translates to:
  /// **'Tidak'**
  String get no;

  /// Feedback thanks message
  ///
  /// In id, this message translates to:
  /// **'Terima kasih atas masukan Anda!'**
  String get feedbackThanks;

  /// Article: How to pay
  ///
  /// In id, this message translates to:
  /// **'Cara membayar pesanan saya?'**
  String get articleHowToPay;

  /// Article: How to pay content
  ///
  /// In id, this message translates to:
  /// **'Untuk membayar pesanan:\n\n1. Buka pesanan dari layar Pesanan\n2. Tap tombol \'Bayar Sekarang\'\n3. Pilih metode pembayaran (GoPay, Transfer Bank, dll)\n4. Ikuti instruksi untuk menyelesaikan pembayaran\n\nSelesaikan pembayaran sebelum batas waktu yang tertera di layar pesanan. Jika batas waktu terlewat, pesanan otomatis dibatalkan.\n\nStatus pesanan diperbarui begitu pembayaran dikonfirmasi. Jika pembayaran gagal, Anda bisa mencoba lagi dari layar pesanan.'**
  String get articleHowToPayPost;

  /// Article: Track order
  ///
  /// In id, this message translates to:
  /// **'Cara melacak pesanan saya?'**
  String get articleTrackOrder;

  /// Article: Track order content
  ///
  /// In id, this message translates to:
  /// **'Untuk melacak pesanan:\n\n1. Buka \'Pesanan Saya\' dari menu profil\n2. Tap pesanan yang ingin dilacak\n3. Anda akan melihat status terkini, info pengiriman, dan nomor resi\n\nStatus pesanan:\n- Menunggu Pembayaran: Pesanan sudah dibuat, segera selesaikan pembayaran Anda\n- Diproses: Pembayaran diterima, penjual sedang menyiapkan pesanan Anda\n- Dalam Pengiriman: Pesanan sudah dikirim\n- Selesai: Pesanan tuntas\n\nJika penjual tidak mengirim dalam estimasi waktu persiapan yang tertera pada pesanan, pesanan bisa dibatalkan.'**
  String get articleTrackOrderPost;

  /// Article: Request refund
  ///
  /// In id, this message translates to:
  /// **'Cara meminta refund?'**
  String get articleRequestRefund;

  /// Article: Request refund content
  ///
  /// In id, this message translates to:
  /// **'Untuk meminta refund:\n\n1. Buka detail pesanan\n2. Tap \'Ajukan Pengembalian\'\n3. Pilih alasan dan jelaskan masalah\n4. Upload video unboxing sebagai bukti (wajib)\n5. Kirim permintaan\n\nPenjual akan meninjau permintaan. Jika ditolak, Anda bisa naik banding ke admin untuk keputusan final.'**
  String get articleRequestRefundPost;

  /// Article: Become seller
  ///
  /// In id, this message translates to:
  /// **'Cara menjadi penjual?'**
  String get articleBecomeSeller;

  /// Article: Become seller content
  ///
  /// In id, this message translates to:
  /// **'Untuk menjadi penjual di HiShumi:\n\n1. Buka Pengaturan → Upgrade ke Penjual\n2. Pilih paket (Basic atau Pro)\n3. Isi informasi bisnis\n4. Selesaikan pembayaran langganan\n5. Tunggu persetujuan verifikasi\n\nSetelah disetujui, Anda bisa mulai membuat For Sale untuk koi Anda!'**
  String get articleBecomeSellerPost;

  /// Article: Cancel order
  ///
  /// In id, this message translates to:
  /// **'Cara membatalkan pesanan?'**
  String get articleCancelOrder;

  /// Article: Cancel order content
  ///
  /// In id, this message translates to:
  /// **'Pembatalan pesanan tergantung status:\n\n- Menunggu Pembayaran: Batalkan dari detail pesanan, atau biarkan hangus otomatis jika batas waktu pembayaran terlewat\n- Diproses atau Dalam Pengiriman: Pesanan tidak bisa dibatalkan langsung, gunakan proses refund\n- Penjual terlambat mengirim: Anda bisa membatalkan pesanan dari detail pesanan\n- Selesai: Gunakan proses refund jika ada masalah\n\nUntuk membahas pembatalan, buka pesanan dan pilih \'Chat Penjual\'.'**
  String get articleCancelOrderPost;

  /// Article: Complete order
  ///
  /// In id, this message translates to:
  /// **'Cara menyelesaikan pesanan?'**
  String get articleConfirmDelivery;

  /// Article: Complete order content
  ///
  /// In id, this message translates to:
  /// **'Untuk menyelesaikan pesanan setelah barang diterima:\n\n1. Buka detail pesanan\n2. Tap tombol \'Terima Barang\'\n3. Pastikan barang sesuai pesanan\n\nAnda punya 5 hari sejak penjual menandai pesanan dikirim untuk konfirmasi terima atau membuka dispute. Jika tidak dikonfirmasi, pesanan selesai otomatis.\n\nJika pesanan belum tiba dan 5 hari hampir habis, gunakan \'Perpanjang Konfirmasi\' satu kali untuk menambah 3 hari.'**
  String get articleConfirmDeliveryPost;

  /// Article: Payment failed
  ///
  /// In id, this message translates to:
  /// **'Pembayaran gagal, apa yang harus dilakukan?'**
  String get articlePaymentFailed;

  /// Article: Payment failed content
  ///
  /// In id, this message translates to:
  /// **'Jika pembayaran gagal:\n\n1. Cek saldo metode pembayaran\n2. Coba metode pembayaran lain\n3. Pastikan koneksi internet stabil\n4. Coba lagi dari layar pesanan\n\nJika masalah berlanjut, hubungi support dengan nomor pesanan.'**
  String get articlePaymentFailedPost;

  /// Article: Refund time
  ///
  /// In id, this message translates to:
  /// **'Berapa lama proses refund?'**
  String get articleRefundTime;

  /// Article: Refund time content
  ///
  /// In id, this message translates to:
  /// **'Proses refund tergantung kasusnya:\n\n1. Kirim permintaan refund dengan bukti yang diminta\n2. Penjual meninjau permintaan. Jika ditolak, Anda bisa naik banding ke admin untuk keputusan final\n3. Jika disetujui, dana dikembalikan ke metode pembayaran awal Anda\n\nWaktu peninjauan dan waktu dana kembali tergantung kasus dan penyedia pembayaran Anda. Anda bisa memantau statusnya dari detail pesanan.'**
  String get articleRefundTimePost;

  /// Article: Create For Sale
  ///
  /// In id, this message translates to:
  /// **'Cara membuat For Sale?'**
  String get articleCreateForSale;

  /// Article: Create For Sale content
  ///
  /// In id, this message translates to:
  /// **'Untuk membuat For Sale baru:\n\n1. Tap tombol + di layar utama\n2. Pilih \'For Sale\'\n3. Tambah foto koi (beberapa sudut direkomendasikan)\n4. Isi detail (jenis, ukuran, harga, lokasi)\n5. Tulis deskripsi\n6. Publish For Sale Anda\n\nFor Sale Anda langsung terlihat oleh pembeli!'**
  String get articleCreateForSalePost;

  /// Article: Shipping setup
  ///
  /// In id, this message translates to:
  /// **'Cara mengatur pengiriman?'**
  String get articleShippingSetup;

  /// Article: Shipping setup content
  ///
  /// In id, this message translates to:
  /// **'Untuk mengatur pengiriman:\n\n1. Buka Pengaturan → Pengiriman, atau Dasbor Penjual → Atur Pengiriman\n2. Tambahkan opsi pengiriman (kereta, bus, travel, pesawat, atau custom)\n3. Atur cakupan provinsi beserta tarif yang Anda tetapkan untuk setiap provinsi\n4. Aktifkan opsi tersebut agar tersedia untuk For Sale Anda\n5. Saat membuat For Sale, pilih opsi mana yang berlaku untuk For Sale tersebut\n\nPengiriman dikelola sendiri oleh penjual: Anda menentukan opsi, tarif, dan kurir. Untuk kasus khusus (ikan besar, penanganan khusus), kirim penawaran ongkir ke pembeli melalui chat sebagai cadangan.\n\nSelalu gunakan kemasan yang benar dengan oksigen untuk pengiriman koi hidup!'**
  String get articleShippingSetupPost;

  /// Article: Edit profile
  ///
  /// In id, this message translates to:
  /// **'Cara mengedit profil saya?'**
  String get articleEditProfile;

  /// Article: Edit profile content
  ///
  /// In id, this message translates to:
  /// **'Untuk mengedit profil:\n\n1. Buka layar profil\n2. Tap ikon edit\n3. Update informasi:\n   - Foto profil\n   - Nama tampilan\n   - Bio\n   - Lokasi\n4. Tap \'Simpan\' untuk menyimpan'**
  String get articleEditProfilePost;

  /// Article: Change password
  ///
  /// In id, this message translates to:
  /// **'Cara mengubah kata sandi?'**
  String get articleChangePassword;

  /// Article: Change password content
  ///
  /// In id, this message translates to:
  /// **'Untuk mengubah kata sandi:\n\n1. Buka Pengaturan → Keamanan\n2. Tap \'Ubah Kata Sandi\'\n3. Masukkan kata sandi saat ini\n4. Masukkan kata sandi baru (min 8 karakter)\n5. Konfirmasi kata sandi baru\n6. Tap \'Update Kata Sandi\'\n\nAnda akan keluar dari perangkat lain setelah mengubah kata sandi.'**
  String get articleChangePasswordPost;

  /// Article: Identity verification
  ///
  /// In id, this message translates to:
  /// **'Syarat verifikasi identitas'**
  String get articleIdentityVerification;

  /// Article: Identity verification content
  ///
  /// In id, this message translates to:
  /// **'Verifikasi identitas memerlukan:\n\n1. KTP valid (Kartu Tanda Penduduk)\n2. Foto jelas KTP\n3. Foto selfie memegang KTP\n4. Nomor KTP (16 digit)\n5. Nama sesuai KTP\n\nVerifikasi biasanya memakan waktu 1-2 hari kerja.'**
  String get articleIdentityVerificationPost;

  /// Article: App not working
  ///
  /// In id, this message translates to:
  /// **'Aplikasi tidak berfungsi?'**
  String get articleAppNotWorking;

  /// Article: App not working content
  ///
  /// In id, this message translates to:
  /// **'Jika aplikasi tidak berfungsi dengan baik:\n\n1. Cek koneksi internet\n2. Tutup dan buka kembali aplikasi\n3. Pastikan Anda memakai versi aplikasi terbaru\n4. Restart HP\n\nJika masalah berlanjut, hubungi support dengan detail masalah yang Anda alami.'**
  String get articleAppNotWorkingPost;

  /// Article: App slow or not loading
  ///
  /// In id, this message translates to:
  /// **'Aplikasi lambat atau tidak memuat?'**
  String get articleAppSlowOrNotLoading;

  /// Article: App slow or not loading content
  ///
  /// In id, this message translates to:
  /// **'Jika aplikasi terasa lambat atau ada layar yang tidak memuat:\n\n1. Cek koneksi internet — coba Wi-Fi atau data seluler\n2. Tutup aplikasi sepenuhnya lalu buka kembali\n3. Pastikan Anda memakai versi aplikasi terbaru\n4. Restart HP\n\nJika masalah berlanjut, hubungi support dan sebutkan layar mana yang bermasalah.'**
  String get articleAppSlowOrNotLoadingPost;

  /// Article: Withdrawal failed
  ///
  /// In id, this message translates to:
  /// **'Penarikan gagal, apa yang harus dilakukan?'**
  String get articleWithdrawalFailed;

  /// Article: Withdrawal failed content
  ///
  /// In id, this message translates to:
  /// **'Jika penarikan Anda gagal:\n\n1. Periksa apakah data rekening bank sudah benar\n2. Pastikan verifikasi penjual (KTP) Anda sudah selesai\n3. Pastikan jumlahnya memenuhi minimum penarikan yang tertera di layar Pendapatan\n\nPenarikan ditinjau admin terlebih dahulu. Setelah disetujui, dana ditransfer ke rekening terdaftar dalam 1-3 hari kerja.\n\nLangkah berikutnya:\n• Buka layar Pendapatan dan cek status penarikan\n• Jika status penarikan gagal, periksa data rekening lalu ajukan permintaan baru\n• Hubungi support jika saldo Anda sudah terpotong tetapi dana belum diterima'**
  String get articleWithdrawalFailedPost;

  /// Article: For Sale not visible
  ///
  /// In id, this message translates to:
  /// **'Kenapa For Sale saya tidak terlihat?'**
  String get articleForSaleNotVisible;

  /// Article: For Sale not visible content
  ///
  /// In id, this message translates to:
  /// **'For Sale Anda mungkin tidak terlihat oleh pembeli karena:\n\n1. Sudah terjual — stoknya habis sehingga tidak lagi ditawarkan\n2. Ditarik — For Sale sudah dihapus dari penjualan\n3. Detailnya belum lengkap — pastikan foto, harga, dan opsi pengiriman sudah diisi\n\nFor Sale baru langsung tayang begitu Anda buat — tidak ada tahap review atau persetujuan.\n\nLangkah berikutnya:\n• Buka For Sale Saya dan cek statusnya\n• Lengkapi detail yang kurang lalu simpan lagi\n\nJika For Sale masih aktif tetapi tetap tidak terlihat pembeli, hubungi support.'**
  String get articleForSaleNotVisiblePost;

  /// Article: Seller payment pending
  ///
  /// In id, this message translates to:
  /// **'Pembayaran dari pesanan belum diterima?'**
  String get articleSellerPaymentPending;

  /// Article: Seller payment pending content
  ///
  /// In id, this message translates to:
  /// **'Pembayaran pesanan sampai ke penjual melalui tahap berikut:\n\n1. Pembayaran selesai → dana ditahan di eskrow selama pesanan berjalan\n2. Pesanan dikirim → dana tetap di eskrow sampai pembeli mengonfirmasi penerimaan\n3. Pesanan selesai → dana dilepas ke pendapatan Anda dan langsung bisa ditarik\n\nCek layar berikut:\n• Status pesanan di Dasbor Penjual\n• Layar Pendapatan untuk saldo yang tersedia\n\nSetelah pembeli menekan \'Terima Barang\' (atau pesanan selesai otomatis), nilai pesanan masuk ke pendapatan Anda dan tidak ada masa tunggu sebelum bisa ditarik.\n\nJika pesanan yang sudah selesai tidak muncul di pendapatan, hubungi support dengan nomor pesanan.'**
  String get articleSellerPaymentPendingPost;

  /// Article: Shipment and delivery issues
  ///
  /// In id, this message translates to:
  /// **'Masalah pengiriman dan pelacakan'**
  String get articleOrderShipmentHelp;

  /// Article: Shipment and delivery content
  ///
  /// In id, this message translates to:
  /// **'Untuk masalah pengiriman:\n\n1. Buka detail pesanan\n2. Cek nomor resi di info pengiriman\n3. Lacak paket lewat situs atau aplikasi kurir\n\nMasalah umum:\n• Resi belum update — butuh waktu sebelum kurir mencatat scan pertama\n• Pengiriman terlambat — hubungi penjual lewat chat pesanan untuk update\n• Alamat salah — segera kirim pesan ke penjual\n\nJika paket belum diterima:\n• Cek status pesanan dan konfirmasi pengiriman\n• Hubungi penjual lewat chat pesanan\n• Jika batas waktu pengiriman sudah lewat, buka dispute dari pesanan\n\nMasih bermasalah? Hubungi support dengan nomor pesanan.'**
  String get articleOrderShipmentHelpPost;

  /// Article: Item not received
  ///
  /// In id, this message translates to:
  /// **'Barang sudah dibayar tapi belum diterima?'**
  String get articleItemNotReceived;

  /// Article: Item not received content
  ///
  /// In id, this message translates to:
  /// **'Jika Anda sudah membayar tetapi belum menerima barang:\n\nLangkah 1: Cek status pesanan\n• Diproses: penjual sedang menyiapkan pesanan Anda\n• Dalam Pengiriman: cek nomor resi pada pesanan\n\nLangkah 2: Hubungi penjual\n• Gunakan tombol \'Chat Penjual\' pada pesanan\n• Tanyakan update pengiriman atau nomor resi\n\nLangkah 3: Manfaatkan masa perlindungan\n• Anda punya 5 hari sejak penjual mengirim untuk konfirmasi terima atau membuka dispute\n• Jika butuh waktu tambahan, gunakan \'Perpanjang Konfirmasi\' satu kali untuk menambah 3 hari\n• Jika penjual tidak kunjung mengirim, pesanan bisa dibatalkan\n\nLangkah berikutnya:\n1. Chat penjual dulu (paling cepat)\n2. Jika tidak ada respons, hubungi support dengan detail pesanan Anda'**
  String get articleItemNotReceivedPost;

  /// Label for Pro tier seller badge
  ///
  /// In id, this message translates to:
  /// **'Penjual Pro'**
  String get sellerTierPro;

  /// Label for Elite tier seller badge
  ///
  /// In id, this message translates to:
  /// **'Penjual Elite'**
  String get sellerTierElite;

  /// Title for suspended account screen
  ///
  /// In id, this message translates to:
  /// **'Akun Ditangguhkan'**
  String get accountSuspendedTitle;

  /// Title for banned account screen
  ///
  /// In id, this message translates to:
  /// **'Akun Diblokir'**
  String get accountBannedTitle;

  /// Title of the canonical page-level load error state
  ///
  /// In id, this message translates to:
  /// **'Terjadi Kesalahan'**
  String get pageErrorTitle;

  /// Safe user-facing message of the canonical page-level load error state; never contains technical error detail
  ///
  /// In id, this message translates to:
  /// **'Data belum bisa dimuat. Silakan coba lagi.'**
  String get pageErrorMessage;

  /// Retry action label used by the canonical page-level error state
  ///
  /// In id, this message translates to:
  /// **'Coba Lagi'**
  String get retryAction;

  /// Generic collection-empty title: the request succeeded and the collection has zero items
  ///
  /// In id, this message translates to:
  /// **'Belum Ada Data'**
  String get emptyCollectionTitle;

  /// Generic collection-empty supporting message
  ///
  /// In id, this message translates to:
  /// **'Belum ada item untuk ditampilkan'**
  String get emptyCollectionMessage;

  /// Search/filter-empty title: the collection exists but the active query or filter matched nothing
  ///
  /// In id, this message translates to:
  /// **'Tidak Ada Hasil'**
  String get emptySearchTitle;

  /// Search/filter-empty supporting message
  ///
  /// In id, this message translates to:
  /// **'Coba kata kunci atau filter yang lain.'**
  String get emptySearchMessage;

  /// Primary action that clears the active search query or filter on an empty state
  ///
  /// In id, this message translates to:
  /// **'Atur Ulang'**
  String get resetFilterAction;

  /// Reusable first-use action that takes the user to the marketplace
  ///
  /// In id, this message translates to:
  /// **'Jelajahi Marketplace'**
  String get exploreMarketplaceAction;

  /// First-use action that starts creating a For Sale listing
  ///
  /// In id, this message translates to:
  /// **'Buat For Sale'**
  String get createForSaleAction;

  /// First-use action that starts a new chat
  ///
  /// In id, this message translates to:
  /// **'Mulai Chat'**
  String get startChatAction;

  /// First-use action that creates a support ticket
  ///
  /// In id, this message translates to:
  /// **'Buat Tiket'**
  String get createTicketAction;

  /// First-use action that adds a shipping address
  ///
  /// In id, this message translates to:
  /// **'Tambah Alamat'**
  String get addAddressAction;

  /// Collection-empty title for public For Sale surfaces
  ///
  /// In id, this message translates to:
  /// **'Belum ada For Sale'**
  String get emptyForSaleTitle;

  /// Collection-empty title for auction surfaces
  ///
  /// In id, this message translates to:
  /// **'Belum ada lelang'**
  String get emptyAuctionTitle;

  /// Collection-empty message for public marketplace tabs
  ///
  /// In id, this message translates to:
  /// **'Cek lagi nanti ya!'**
  String get emptyCheckBackMessage;

  /// Collection-empty message on a seller's public store tab
  ///
  /// In id, this message translates to:
  /// **'Seller ini belum memiliki For Sale aktif'**
  String get emptySellerForSaleMessage;

  /// Collection-empty message on a seller's public auction tab
  ///
  /// In id, this message translates to:
  /// **'Seller ini belum memiliki lelang aktif'**
  String get emptySellerAuctionMessage;

  /// Collection-empty title on the seller's own For Sale management screen
  ///
  /// In id, this message translates to:
  /// **'Belum Ada For Sale'**
  String get myForSalesTitle;

  /// First-use message on the seller's own For Sale screen
  ///
  /// In id, this message translates to:
  /// **'Mulai buat For Sale untuk menjual produk Anda'**
  String get firstUseForSaleMessage;

  /// Collection-empty title on the saved items screen
  ///
  /// In id, this message translates to:
  /// **'Belum ada item yang disimpan'**
  String get emptySavedTitle;

  /// Collection-empty message on the saved items screen
  ///
  /// In id, this message translates to:
  /// **'Item For Sale dan lelang yang kamu simpan akan muncul di sini.'**
  String get emptySavedMessage;

  /// Collection-empty title for the buyer order list
  ///
  /// In id, this message translates to:
  /// **'Belum Ada Pesanan'**
  String get emptyOrdersTitle;

  /// Collection-empty message for the buyer order list
  ///
  /// In id, this message translates to:
  /// **'Mulai berbelanja dari koleksi Koi terbaik'**
  String get emptyOrdersMessage;

  /// Status-filter-empty title for the buyer order list. Neutral on purpose: a status tab being empty must not imply the buyer has never ordered (orders may exist under other statuses).
  ///
  /// In id, this message translates to:
  /// **'Tidak Ada Pesanan'**
  String get emptyOrdersByStatusTitle;

  /// Status-filter-empty message for the buyer order list
  ///
  /// In id, this message translates to:
  /// **'Belum ada pesanan dengan status ini'**
  String get emptyOrdersByStatusMessage;

  /// Collection-empty title for the seller incoming-orders list
  ///
  /// In id, this message translates to:
  /// **'Belum Ada Pesanan Masuk'**
  String get emptyIncomingOrdersTitle;

  /// Collection-empty message for the seller incoming-orders list
  ///
  /// In id, this message translates to:
  /// **'Pesanan dari pembeli akan muncul di sini'**
  String get emptyIncomingOrdersMessage;

  /// Collection-empty title on the chat list
  ///
  /// In id, this message translates to:
  /// **'Belum Ada Pesan'**
  String get emptyChatsTitle;

  /// Collection-empty message on the chat list
  ///
  /// In id, this message translates to:
  /// **'Hubungi penjual untuk menanyakan produk'**
  String get emptyChatsMessage;

  /// Search-empty title on the chat list when the active search matched nothing
  ///
  /// In id, this message translates to:
  /// **'Tidak Ada Chat Ditemukan'**
  String get emptyChatSearchTitle;

  /// Collection-empty title on the followers list
  ///
  /// In id, this message translates to:
  /// **'Belum ada pengikut'**
  String get emptyFollowersTitle;

  /// Collection-empty title on the following list
  ///
  /// In id, this message translates to:
  /// **'Belum mengikuti siapa pun'**
  String get emptyFollowingTitle;

  /// Collection-empty title on the my-reports screen
  ///
  /// In id, this message translates to:
  /// **'Belum ada laporan'**
  String get emptyReportsTitle;

  /// Collection-empty message on the my-reports screen
  ///
  /// In id, this message translates to:
  /// **'Kamu belum pernah mengirim laporan. Gunakan aksi lapor pada konten untuk melaporkannya.'**
  String get emptyReportsMessage;

  /// Collection-empty title on the support tickets screen
  ///
  /// In id, this message translates to:
  /// **'Belum ada tiket bantuan'**
  String get emptySupportTicketsTitle;

  /// Collection-empty message on the support tickets screen
  ///
  /// In id, this message translates to:
  /// **'Buat tiket untuk mendapatkan bantuan dari tim dukungan'**
  String get emptySupportTicketsMessage;

  /// Support ticket category label (category identity: order_issue)
  ///
  /// In id, this message translates to:
  /// **'Masalah Pesanan'**
  String get supportCategoryOrderIssue;

  /// Support ticket category label (category identity: payment_issue)
  ///
  /// In id, this message translates to:
  /// **'Masalah Pembayaran'**
  String get supportCategoryPaymentIssue;

  /// Support ticket category label (category identity: account_issue)
  ///
  /// In id, this message translates to:
  /// **'Bantuan Akun'**
  String get supportCategoryAccountIssue;

  /// Support ticket category label (category identity: product_issue)
  ///
  /// In id, this message translates to:
  /// **'Masalah Produk'**
  String get supportCategoryProductIssue;

  /// Support ticket category label (category identity: shipping_issue)
  ///
  /// In id, this message translates to:
  /// **'Masalah Pengiriman'**
  String get supportCategoryShippingIssue;

  /// Support ticket category label (category identity: refund_request)
  ///
  /// In id, this message translates to:
  /// **'Permintaan Refund'**
  String get supportCategoryRefundRequest;

  /// Support ticket category label (category identity: dispute)
  ///
  /// In id, this message translates to:
  /// **'Sengketa'**
  String get supportCategoryDispute;

  /// Support ticket category label (category identity: technical_issue)
  ///
  /// In id, this message translates to:
  /// **'Bantuan Teknis'**
  String get supportCategoryTechnicalIssue;

  /// Support ticket category label (category identity: other)
  ///
  /// In id, this message translates to:
  /// **'Lainnya'**
  String get supportCategoryOther;

  /// Support ticket status label (status identity: open)
  ///
  /// In id, this message translates to:
  /// **'Baru'**
  String get supportStatusOpen;

  /// Support ticket status label (status identity: in_progress)
  ///
  /// In id, this message translates to:
  /// **'Diproses'**
  String get supportStatusInProgress;

  /// Support ticket status label (status identity: waiting_user)
  ///
  /// In id, this message translates to:
  /// **'Menunggu User'**
  String get supportStatusWaitingUser;

  /// Support ticket status label (status identity: resolved)
  ///
  /// In id, this message translates to:
  /// **'Selesai'**
  String get supportStatusResolved;

  /// Support ticket status label (status identity: closed)
  ///
  /// In id, this message translates to:
  /// **'Ditutup'**
  String get supportStatusClosed;

  /// Support ticket priority label (priority identity: low)
  ///
  /// In id, this message translates to:
  /// **'Rendah'**
  String get supportPriorityLow;

  /// Support ticket priority label (priority identity: medium)
  ///
  /// In id, this message translates to:
  /// **'Sedang'**
  String get supportPriorityMedium;

  /// Support ticket priority label (priority identity: high)
  ///
  /// In id, this message translates to:
  /// **'Tinggi'**
  String get supportPriorityHigh;

  /// Support ticket priority label (priority identity: urgent)
  ///
  /// In id, this message translates to:
  /// **'Mendesak'**
  String get supportPriorityUrgent;

  /// Support ticket activity label (event identity: ticket_created)
  ///
  /// In id, this message translates to:
  /// **'Tiket Dibuat'**
  String get supportEventTicketCreated;

  /// Support ticket activity label (event identity: ticket_claimed)
  ///
  /// In id, this message translates to:
  /// **'Tiket Ditangani'**
  String get supportEventTicketClaimed;

  /// Support ticket activity label (event identity: ticket_waiting_user)
  ///
  /// In id, this message translates to:
  /// **'Menunggu Balasan Anda'**
  String get supportEventTicketWaitingUser;

  /// Support ticket activity label (event identity: status_changed)
  ///
  /// In id, this message translates to:
  /// **'Status Berubah'**
  String get supportEventStatusChanged;

  /// Support ticket activity label (event identity: priority_changed)
  ///
  /// In id, this message translates to:
  /// **'Prioritas Berubah'**
  String get supportEventPriorityChanged;

  /// Support ticket activity label (event identity: category_changed)
  ///
  /// In id, this message translates to:
  /// **'Kategori Berubah'**
  String get supportEventCategoryChanged;

  /// Support ticket activity label (event identity: ticket_resolved)
  ///
  /// In id, this message translates to:
  /// **'Tiket Diselesaikan'**
  String get supportEventTicketResolved;

  /// Support ticket activity label (event identity: ticket_closed)
  ///
  /// In id, this message translates to:
  /// **'Tiket Ditutup'**
  String get supportEventTicketClosed;

  /// Support ticket activity label (event identity: ticket_reopened)
  ///
  /// In id, this message translates to:
  /// **'Tiket Dibuka Kembali'**
  String get supportEventTicketReopened;

  /// Support ticket activity label (event identity: admin_assigned)
  ///
  /// In id, this message translates to:
  /// **'Agen Support Ditugaskan'**
  String get supportEventAdminAssigned;

  /// Support ticket activity label (event identity: admin_unassigned)
  ///
  /// In id, this message translates to:
  /// **'Agen Support Dilepas'**
  String get supportEventAdminUnassigned;

  /// Support ticket activity label (event identity: ticket_escalated)
  ///
  /// In id, this message translates to:
  /// **'Dieskalasi ke Sengketa'**
  String get supportEventTicketEscalated;

  /// Support ticket activity label for an unrecognised event type
  ///
  /// In id, this message translates to:
  /// **'Aktivitas Tiket'**
  String get supportEventUnknown;

  /// Support ticket activity detail: a localized state transition between two canonical labelled values
  ///
  /// In id, this message translates to:
  /// **'Dari {from} ke {to}'**
  String supportEventTransition(String from, String to);

  /// Section title for the read-only Support ticket activity timeline
  ///
  /// In id, this message translates to:
  /// **'Riwayat Aktivitas'**
  String get supportTimelineTitle;

  /// Section empty state for the Support ticket activity timeline
  ///
  /// In id, this message translates to:
  /// **'Belum ada aktivitas tercatat'**
  String get supportTimelineEmpty;

  /// Collection-empty title on the address book
  ///
  /// In id, this message translates to:
  /// **'Belum ada alamat'**
  String get emptyAddressTitle;

  /// Collection-empty message on the address book
  ///
  /// In id, this message translates to:
  /// **'Tambahkan alamat untuk belanja dan pengiriman'**
  String get emptyAddressMessage;

  /// Collection-empty title on another user's profile content tab
  ///
  /// In id, this message translates to:
  /// **'Belum ada konten'**
  String get emptyProfilePostTitle;

  /// Collection-empty message on another user's profile content tab
  ///
  /// In id, this message translates to:
  /// **'Pengguna ini belum membagikan konten'**
  String get emptyProfilePostMessage;

  /// Order action CTA for backend label_key action.mark_shipped
  ///
  /// In id, this message translates to:
  /// **'Kirim Pesanan'**
  String get orderActionMarkShipped;

  /// Order action CTA for backend label_key action.confirm_receipt
  ///
  /// In id, this message translates to:
  /// **'Terima Barang'**
  String get orderActionConfirmReceipt;

  /// Order action CTA for backend label_key action.provide_evidence
  ///
  /// In id, this message translates to:
  /// **'Sediakan Bukti'**
  String get orderActionProvideEvidence;

  /// Order action CTA for backend label_key action.cancel_order_overdue
  ///
  /// In id, this message translates to:
  /// **'Batalkan Pesanan'**
  String get orderActionCancelOrderOverdue;

  /// Order action CTA for backend label_key action.pay_now
  ///
  /// In id, this message translates to:
  /// **'Bayar Sekarang'**
  String get orderActionPayNow;

  /// Order action CTA for backend label_key action.payment_continue
  ///
  /// In id, this message translates to:
  /// **'Lanjutkan Pembayaran'**
  String get orderActionPaymentContinue;

  /// Order action CTA for backend label_key action.payment_check_status
  ///
  /// In id, this message translates to:
  /// **'Cek Status Pembayaran'**
  String get orderActionPaymentCheckStatus;

  /// Order action CTA for backend label_key action.pay_again
  ///
  /// In id, this message translates to:
  /// **'Bayar Ulang'**
  String get orderActionPayAgain;

  /// Order action CTA for backend label_key action.cancel_order
  ///
  /// In id, this message translates to:
  /// **'Batalkan'**
  String get orderActionCancelOrder;

  /// Order action CTA for backend label_key action.extend_confirmation
  ///
  /// In id, this message translates to:
  /// **'Perpanjang Konfirmasi'**
  String get orderActionExtendConfirmation;

  /// Order action CTA for backend label_key action.open_resolution
  ///
  /// In id, this message translates to:
  /// **'Ajukan Masalah'**
  String get orderActionOpenResolution;

  /// Order action CTA for backend label_key action.view_resolution
  ///
  /// In id, this message translates to:
  /// **'Lihat Kasus'**
  String get orderActionViewResolution;

  /// Order action CTA for backend label_key action.respond_resolution
  ///
  /// In id, this message translates to:
  /// **'Tanggapi Kasus'**
  String get orderActionRespondResolution;

  /// Seller Resolution response refund type selector label
  ///
  /// In id, this message translates to:
  /// **'Jenis refund jika disetujui'**
  String get orderResolutionSellerRefundType;

  /// Seller Resolution response accept action
  ///
  /// In id, this message translates to:
  /// **'Setujui Kasus'**
  String get orderResolutionAcceptAction;

  /// Seller Resolution response full refund option
  ///
  /// In id, this message translates to:
  /// **'Refund penuh (produk + ongkir)'**
  String get orderResolutionRefundFull;

  /// Seller Resolution response product-price refund option
  ///
  /// In id, this message translates to:
  /// **'Refund harga produk saja'**
  String get orderResolutionRefundProductPrice;

  /// Order action CTA for backend label_key action.chat_seller
  ///
  /// In id, this message translates to:
  /// **'Chat Penjual'**
  String get orderActionChatSeller;

  /// Order action CTA for backend label_key action.contact_support
  ///
  /// In id, this message translates to:
  /// **'Hubungi Dukungan'**
  String get orderActionContactSupport;

  /// Order action CTA for backend label_key action.rate_seller
  ///
  /// In id, this message translates to:
  /// **'Beri Penilaian'**
  String get orderActionRateSeller;

  /// First-use empty title on the home feed
  ///
  /// In id, this message translates to:
  /// **'🎯 Kamu ingin apa hari ini?'**
  String get homeFirstUseTitle;

  /// Security screen: Change Password is unavailable because the account has no HiShumi password credential (Google-only)
  ///
  /// In id, this message translates to:
  /// **'Password dikelola melalui Google'**
  String get passwordManagedByGoogleTitle;

  /// Security screen: explanation body shown instead of the Change Password form for accounts without a password credential
  ///
  /// In id, this message translates to:
  /// **'Kamu masuk dengan Google dan akun ini belum memiliki password HiShumi. Untuk mengubah password, kelola password di akun Google kamu.'**
  String get passwordManagedByGoogleBody;

  /// No description provided for @commonAll.
  ///
  /// In id, this message translates to:
  /// **'Semua'**
  String get commonAll;

  /// No description provided for @paymentStatusPending.
  ///
  /// In id, this message translates to:
  /// **'Menunggu Pembayaran'**
  String get paymentStatusPending;

  /// No description provided for @paymentStatusProcessing.
  ///
  /// In id, this message translates to:
  /// **'Memproses'**
  String get paymentStatusProcessing;

  /// No description provided for @paymentStatusPaid.
  ///
  /// In id, this message translates to:
  /// **'Lunas'**
  String get paymentStatusPaid;

  /// No description provided for @paymentStatusFailed.
  ///
  /// In id, this message translates to:
  /// **'Gagal'**
  String get paymentStatusFailed;

  /// No description provided for @paymentStatusExpired.
  ///
  /// In id, this message translates to:
  /// **'Kedaluwarsa'**
  String get paymentStatusExpired;

  /// No description provided for @paymentStatusRefunded.
  ///
  /// In id, this message translates to:
  /// **'Dikembalikan'**
  String get paymentStatusRefunded;

  /// No description provided for @auctionStatusScheduled.
  ///
  /// In id, this message translates to:
  /// **'Terjadwal'**
  String get auctionStatusScheduled;

  /// No description provided for @auctionStatusActive.
  ///
  /// In id, this message translates to:
  /// **'Aktif'**
  String get auctionStatusActive;

  /// No description provided for @auctionStatusEnded.
  ///
  /// In id, this message translates to:
  /// **'Berakhir'**
  String get auctionStatusEnded;

  /// No description provided for @auctionStatusWaitingSettlement.
  ///
  /// In id, this message translates to:
  /// **'Menunggu Penyelesaian'**
  String get auctionStatusWaitingSettlement;

  /// No description provided for @auctionStatusCancelled.
  ///
  /// In id, this message translates to:
  /// **'Dibatalkan'**
  String get auctionStatusCancelled;

  /// No description provided for @auctionStatusLapsed.
  ///
  /// In id, this message translates to:
  /// **'Kadaluarsa'**
  String get auctionStatusLapsed;

  /// No description provided for @preparationTime1to3.
  ///
  /// In id, this message translates to:
  /// **'1–3 hari'**
  String get preparationTime1to3;

  /// No description provided for @preparationTime4to7.
  ///
  /// In id, this message translates to:
  /// **'4–7 hari'**
  String get preparationTime4to7;

  /// No description provided for @preparationTime8to15.
  ///
  /// In id, this message translates to:
  /// **'8–15 hari'**
  String get preparationTime8to15;

  /// No description provided for @preparationTime1to3Description.
  ///
  /// In id, this message translates to:
  /// **'Penjual perlu 1–3 hari untuk menyiapkan ikan setelah pembayaran'**
  String get preparationTime1to3Description;

  /// No description provided for @preparationTime4to7Description.
  ///
  /// In id, this message translates to:
  /// **'Penjual perlu 4–7 hari untuk karantina/persiapan ikan'**
  String get preparationTime4to7Description;

  /// No description provided for @preparationTime8to15Description.
  ///
  /// In id, this message translates to:
  /// **'Penjual perlu 8–15 hari untuk karantina/stabilisasi ikan'**
  String get preparationTime8to15Description;

  /// No description provided for @transportTrain.
  ///
  /// In id, this message translates to:
  /// **'Kereta'**
  String get transportTrain;

  /// No description provided for @transportBus.
  ///
  /// In id, this message translates to:
  /// **'Bus'**
  String get transportBus;

  /// No description provided for @transportTravel.
  ///
  /// In id, this message translates to:
  /// **'Travel'**
  String get transportTravel;

  /// No description provided for @transportPlane.
  ///
  /// In id, this message translates to:
  /// **'Pesawat'**
  String get transportPlane;

  /// No description provided for @transportCustom.
  ///
  /// In id, this message translates to:
  /// **'Custom'**
  String get transportCustom;

  /// No description provided for @verificationStatusNotSubmitted.
  ///
  /// In id, this message translates to:
  /// **'Belum Diajukan'**
  String get verificationStatusNotSubmitted;

  /// No description provided for @verificationStatusPendingReview.
  ///
  /// In id, this message translates to:
  /// **'Menunggu Tinjauan'**
  String get verificationStatusPendingReview;

  /// No description provided for @verificationStatusNeedsResubmission.
  ///
  /// In id, this message translates to:
  /// **'Perlu Pengajuan Ulang'**
  String get verificationStatusNeedsResubmission;

  /// No description provided for @verificationStatusApproved.
  ///
  /// In id, this message translates to:
  /// **'Disetujui'**
  String get verificationStatusApproved;

  /// No description provided for @verificationStatusRejected.
  ///
  /// In id, this message translates to:
  /// **'Ditolak'**
  String get verificationStatusRejected;

  /// No description provided for @verificationStatusSuspended.
  ///
  /// In id, this message translates to:
  /// **'Ditangguhkan'**
  String get verificationStatusSuspended;

  /// No description provided for @verificationStatusRevoked.
  ///
  /// In id, this message translates to:
  /// **'Dicabut'**
  String get verificationStatusRevoked;

  /// No description provided for @verificationStatusUnderInvestigation.
  ///
  /// In id, this message translates to:
  /// **'Dalam Investigasi'**
  String get verificationStatusUnderInvestigation;

  /// No description provided for @verificationDocumentKtp.
  ///
  /// In id, this message translates to:
  /// **'KTP'**
  String get verificationDocumentKtp;

  /// No description provided for @verificationDocumentSelfieKtp.
  ///
  /// In id, this message translates to:
  /// **'Selfie dengan KTP'**
  String get verificationDocumentSelfieKtp;

  /// No description provided for @notificationFilterOrder.
  ///
  /// In id, this message translates to:
  /// **'Pesanan'**
  String get notificationFilterOrder;

  /// No description provided for @notificationFilterDispute.
  ///
  /// In id, this message translates to:
  /// **'Sengketa'**
  String get notificationFilterDispute;

  /// No description provided for @notificationFilterPayout.
  ///
  /// In id, this message translates to:
  /// **'Pembayaran'**
  String get notificationFilterPayout;

  /// No description provided for @notificationFilterSupport.
  ///
  /// In id, this message translates to:
  /// **'Bantuan'**
  String get notificationFilterSupport;

  /// No description provided for @resourceTypeProfile.
  ///
  /// In id, this message translates to:
  /// **'Profil'**
  String get resourceTypeProfile;

  /// No description provided for @resourceTypePost.
  ///
  /// In id, this message translates to:
  /// **'Post'**
  String get resourceTypePost;

  /// No description provided for @resourceTypeForSale.
  ///
  /// In id, this message translates to:
  /// **'For Sale'**
  String get resourceTypeForSale;

  /// No description provided for @resourceTypeAuction.
  ///
  /// In id, this message translates to:
  /// **'Lelang'**
  String get resourceTypeAuction;

  /// No description provided for @resourceTypeOrder.
  ///
  /// In id, this message translates to:
  /// **'Pesanan'**
  String get resourceTypeOrder;

  /// No description provided for @resourceUnavailable.
  ///
  /// In id, this message translates to:
  /// **'{type} tidak tersedia'**
  String resourceUnavailable(String type);

  /// No description provided for @resourceValueUnavailable.
  ///
  /// In id, this message translates to:
  /// **'Tidak dapat ditampilkan'**
  String get resourceValueUnavailable;

  /// No description provided for @commerceStatusAvailable.
  ///
  /// In id, this message translates to:
  /// **'Tersedia'**
  String get commerceStatusAvailable;

  /// No description provided for @commerceStatusSold.
  ///
  /// In id, this message translates to:
  /// **'Terjual'**
  String get commerceStatusSold;

  /// No description provided for @commerceStatusUnavailable.
  ///
  /// In id, this message translates to:
  /// **'Tidak tersedia'**
  String get commerceStatusUnavailable;

  /// No description provided for @commerceStatusUnknown.
  ///
  /// In id, this message translates to:
  /// **'Status tidak tersedia'**
  String get commerceStatusUnknown;

  /// No description provided for @auctionEndedNoWinner.
  ///
  /// In id, this message translates to:
  /// **'Berakhir tanpa pemenang'**
  String get auctionEndedNoWinner;

  /// No description provided for @auctionNoBids.
  ///
  /// In id, this message translates to:
  /// **'Belum ada penawaran'**
  String get auctionNoBids;

  /// No description provided for @auctionBuyNow.
  ///
  /// In id, this message translates to:
  /// **'Beli langsung {amount}'**
  String auctionBuyNow(String amount);

  /// No description provided for @commerceNegotiable.
  ///
  /// In id, this message translates to:
  /// **'Nego'**
  String get commerceNegotiable;

  /// No description provided for @identityRemoved.
  ///
  /// In id, this message translates to:
  /// **'Pengguna dihapus'**
  String get identityRemoved;

  /// No description provided for @identityUnavailable.
  ///
  /// In id, this message translates to:
  /// **'Pengguna tidak tersedia'**
  String get identityUnavailable;

  /// No description provided for @forSaleStatusActive.
  ///
  /// In id, this message translates to:
  /// **'Aktif'**
  String get forSaleStatusActive;

  /// No description provided for @forSaleStatusWithdrawn.
  ///
  /// In id, this message translates to:
  /// **'Ditarik'**
  String get forSaleStatusWithdrawn;

  /// No description provided for @forSaleStatusSold.
  ///
  /// In id, this message translates to:
  /// **'Terjual'**
  String get forSaleStatusSold;

  /// No description provided for @forSaleVisibilityPrivate.
  ///
  /// In id, this message translates to:
  /// **'Privat'**
  String get forSaleVisibilityPrivate;

  /// No description provided for @forSaleVisibilityPublic.
  ///
  /// In id, this message translates to:
  /// **'Publik'**
  String get forSaleVisibilityPublic;

  /// No description provided for @commonAllStatuses.
  ///
  /// In id, this message translates to:
  /// **'Semua Status'**
  String get commonAllStatuses;

  /// No description provided for @shareExternalMore.
  ///
  /// In id, this message translates to:
  /// **'Lihat selengkapnya di HiShumi App:'**
  String get shareExternalMore;

  /// No description provided for @refundReasonItemNotReceived.
  ///
  /// In id, this message translates to:
  /// **'Barang tidak diterima'**
  String get refundReasonItemNotReceived;

  /// No description provided for @refundReasonItemNotAsDescribed.
  ///
  /// In id, this message translates to:
  /// **'Barang tidak sesuai deskripsi'**
  String get refundReasonItemNotAsDescribed;

  /// No description provided for @refundReasonItemDamaged.
  ///
  /// In id, this message translates to:
  /// **'Barang rusak/cacat'**
  String get refundReasonItemDamaged;

  /// No description provided for @refundReasonDefectiveItem.
  ///
  /// In id, this message translates to:
  /// **'Ikan mati/sakit'**
  String get refundReasonDefectiveItem;

  /// No description provided for @refundReasonWrongItem.
  ///
  /// In id, this message translates to:
  /// **'Barang yang dikirim salah'**
  String get refundReasonWrongItem;

  /// No description provided for @refundReasonChangeOfMind.
  ///
  /// In id, this message translates to:
  /// **'Berubah pikiran'**
  String get refundReasonChangeOfMind;

  /// No description provided for @refundReasonDeliveryDelay.
  ///
  /// In id, this message translates to:
  /// **'Pengiriman terlambat'**
  String get refundReasonDeliveryDelay;

  /// No description provided for @refundReasonOther.
  ///
  /// In id, this message translates to:
  /// **'Lainnya'**
  String get refundReasonOther;

  /// No description provided for @refundStatusPendingSellerReview.
  ///
  /// In id, this message translates to:
  /// **'Menunggu Tinjauan Penjual'**
  String get refundStatusPendingSellerReview;

  /// No description provided for @refundStatusSellerApproved.
  ///
  /// In id, this message translates to:
  /// **'Disetujui Penjual'**
  String get refundStatusSellerApproved;

  /// No description provided for @refundStatusSellerRejected.
  ///
  /// In id, this message translates to:
  /// **'Ditolak Penjual'**
  String get refundStatusSellerRejected;

  /// No description provided for @refundStatusEscalatedToAdmin.
  ///
  /// In id, this message translates to:
  /// **'Menunggu Keputusan Admin'**
  String get refundStatusEscalatedToAdmin;

  /// No description provided for @refundStatusAdminApproved.
  ///
  /// In id, this message translates to:
  /// **'Disetujui Admin'**
  String get refundStatusAdminApproved;

  /// No description provided for @refundStatusRejected.
  ///
  /// In id, this message translates to:
  /// **'Ditolak'**
  String get refundStatusRejected;

  /// No description provided for @refundStatusRefunded.
  ///
  /// In id, this message translates to:
  /// **'Dana Dikembalikan'**
  String get refundStatusRefunded;

  /// No description provided for @reportTargetUser.
  ///
  /// In id, this message translates to:
  /// **'Pengguna'**
  String get reportTargetUser;

  /// No description provided for @reportTargetComment.
  ///
  /// In id, this message translates to:
  /// **'Komentar'**
  String get reportTargetComment;

  /// No description provided for @reportReasonScamOrFraud.
  ///
  /// In id, this message translates to:
  /// **'Penipuan / Fraud'**
  String get reportReasonScamOrFraud;

  /// No description provided for @reportReasonProhibitedPost.
  ///
  /// In id, this message translates to:
  /// **'Konten Terlarang'**
  String get reportReasonProhibitedPost;

  /// No description provided for @reportReasonHarassmentOrAbuse.
  ///
  /// In id, this message translates to:
  /// **'Pelecehan / Penyalahgunaan'**
  String get reportReasonHarassmentOrAbuse;

  /// No description provided for @reportReasonImpersonation.
  ///
  /// In id, this message translates to:
  /// **'Peniruan Identitas'**
  String get reportReasonImpersonation;

  /// No description provided for @reportReasonMisleadingInformation.
  ///
  /// In id, this message translates to:
  /// **'Informasi Menyesatkan'**
  String get reportReasonMisleadingInformation;

  /// No description provided for @reportReasonCommerceViolation.
  ///
  /// In id, this message translates to:
  /// **'Pelanggaran Aturan Jual Beli'**
  String get reportReasonCommerceViolation;

  /// No description provided for @reportReasonOther.
  ///
  /// In id, this message translates to:
  /// **'Lainnya'**
  String get reportReasonOther;

  /// No description provided for @reportReasonScamOrFraudDescription.
  ///
  /// In id, this message translates to:
  /// **'Upaya penipuan atau aktivitas mencurigakan'**
  String get reportReasonScamOrFraudDescription;

  /// No description provided for @reportReasonProhibitedPostDescription.
  ///
  /// In id, this message translates to:
  /// **'Konten yang melanggar aturan platform'**
  String get reportReasonProhibitedPostDescription;

  /// No description provided for @reportReasonHarassmentOrAbuseDescription.
  ///
  /// In id, this message translates to:
  /// **'Perilaku mengintimidasi atau melecehkan'**
  String get reportReasonHarassmentOrAbuseDescription;

  /// No description provided for @reportReasonImpersonationDescription.
  ///
  /// In id, this message translates to:
  /// **'Menyamar sebagai orang lain'**
  String get reportReasonImpersonationDescription;

  /// No description provided for @reportReasonMisleadingInformationDescription.
  ///
  /// In id, this message translates to:
  /// **'Informasi menyesatkan atau tidak benar'**
  String get reportReasonMisleadingInformationDescription;

  /// No description provided for @reportReasonCommerceViolationDescription.
  ///
  /// In id, this message translates to:
  /// **'Melanggar aturan transaksi'**
  String get reportReasonCommerceViolationDescription;

  /// No description provided for @reportReasonOtherDescription.
  ///
  /// In id, this message translates to:
  /// **'Alasan lain yang tidak tercantum di atas'**
  String get reportReasonOtherDescription;

  /// No description provided for @reportStateSubmitted.
  ///
  /// In id, this message translates to:
  /// **'Terkirim'**
  String get reportStateSubmitted;

  /// No description provided for @reportStateUnderReview.
  ///
  /// In id, this message translates to:
  /// **'Sedang Ditinjau'**
  String get reportStateUnderReview;

  /// No description provided for @reportStateReviewedNoViolation.
  ///
  /// In id, this message translates to:
  /// **'Tidak Ada Pelanggaran'**
  String get reportStateReviewedNoViolation;

  /// No description provided for @reportStateReviewedViolation.
  ///
  /// In id, this message translates to:
  /// **'Pelanggaran Terkonfirmasi'**
  String get reportStateReviewedViolation;

  /// No description provided for @reportSubjectHeader.
  ///
  /// In id, this message translates to:
  /// **'Melaporkan {type}'**
  String reportSubjectHeader(String type);

  /// No description provided for @reportReviewNote.
  ///
  /// In id, this message translates to:
  /// **'Tim kami akan meninjau {type} ini'**
  String reportReviewNote(String type);

  /// No description provided for @koiGenderMale.
  ///
  /// In id, this message translates to:
  /// **'Jantan'**
  String get koiGenderMale;

  /// No description provided for @koiGenderFemale.
  ///
  /// In id, this message translates to:
  /// **'Betina'**
  String get koiGenderFemale;

  /// No description provided for @koiGenderUnknown.
  ///
  /// In id, this message translates to:
  /// **'Tidak Diketahui'**
  String get koiGenderUnknown;

  /// No description provided for @passwordStrengthWeak.
  ///
  /// In id, this message translates to:
  /// **'Lemah'**
  String get passwordStrengthWeak;

  /// No description provided for @passwordStrengthMedium.
  ///
  /// In id, this message translates to:
  /// **'Sedang'**
  String get passwordStrengthMedium;

  /// No description provided for @passwordStrengthStrong.
  ///
  /// In id, this message translates to:
  /// **'Kuat'**
  String get passwordStrengthStrong;

  /// No description provided for @sellerStateNotSeller.
  ///
  /// In id, this message translates to:
  /// **'Bukan Penjual'**
  String get sellerStateNotSeller;

  /// No description provided for @sellerStateActive.
  ///
  /// In id, this message translates to:
  /// **'Aktif'**
  String get sellerStateActive;

  /// No description provided for @sellerStateExpired.
  ///
  /// In id, this message translates to:
  /// **'Kedaluwarsa'**
  String get sellerStateExpired;

  /// No description provided for @sellerStateBannerExpired.
  ///
  /// In id, this message translates to:
  /// **'Langganan Anda telah berakhir'**
  String get sellerStateBannerExpired;

  /// No description provided for @sellerStateCtaStartSelling.
  ///
  /// In id, this message translates to:
  /// **'Mulai Jualan'**
  String get sellerStateCtaStartSelling;

  /// No description provided for @sellerStateCtaRenew.
  ///
  /// In id, this message translates to:
  /// **'Perpanjang Langganan'**
  String get sellerStateCtaRenew;

  /// No description provided for @themeSystem.
  ///
  /// In id, this message translates to:
  /// **'Sistem'**
  String get themeSystem;

  /// Relative timestamp for less than a minute
  ///
  /// In id, this message translates to:
  /// **'baru saja'**
  String get timeAgoJustNow;

  /// Relative timestamp in minutes
  ///
  /// In id, this message translates to:
  /// **'{count, plural, =1{1 menit lalu} other{{count} menit lalu}}'**
  String timeAgoMinutes(int count);

  /// Relative timestamp in hours
  ///
  /// In id, this message translates to:
  /// **'{count, plural, =1{1 jam lalu} other{{count} jam lalu}}'**
  String timeAgoHours(int count);

  /// Relative timestamp in days
  ///
  /// In id, this message translates to:
  /// **'{count, plural, =1{1 hari lalu} other{{count} hari lalu}}'**
  String timeAgoDays(int count);

  /// Relative timestamp in weeks
  ///
  /// In id, this message translates to:
  /// **'{count, plural, =1{1 minggu lalu} other{{count} minggu lalu}}'**
  String timeAgoWeeks(int count);

  /// Relative timestamp in months
  ///
  /// In id, this message translates to:
  /// **'{count, plural, =1{1 bulan lalu} other{{count} bulan lalu}}'**
  String timeAgoMonths(int count);

  /// Relative timestamp in years
  ///
  /// In id, this message translates to:
  /// **'{count, plural, =1{1 tahun lalu} other{{count} tahun lalu}}'**
  String timeAgoYears(int count);

  /// No description provided for @sellerDashboard.
  ///
  /// In id, this message translates to:
  /// **'Dashboard Penjual'**
  String get sellerDashboard;

  /// No description provided for @manageStoreAndSales.
  ///
  /// In id, this message translates to:
  /// **'Kelola toko dan penjualan Anda'**
  String get manageStoreAndSales;

  /// No description provided for @shipping.
  ///
  /// In id, this message translates to:
  /// **'Pengiriman'**
  String get shipping;

  /// No description provided for @manageShippingOptionsRates.
  ///
  /// In id, this message translates to:
  /// **'Kelola opsi dan tarif pengiriman untuk produk Anda'**
  String get manageShippingOptionsRates;

  /// No description provided for @becomeSeller.
  ///
  /// In id, this message translates to:
  /// **'Jadi Penjual'**
  String get becomeSeller;

  /// No description provided for @startSellingKoiProducts.
  ///
  /// In id, this message translates to:
  /// **'Mulai jual produk koi Anda'**
  String get startSellingKoiProducts;

  /// No description provided for @notificationScope.
  ///
  /// In id, this message translates to:
  /// **'Cakupan saat ini'**
  String get notificationScope;

  /// No description provided for @deviceNotifications.
  ///
  /// In id, this message translates to:
  /// **'Notifikasi perangkat'**
  String get deviceNotifications;

  /// No description provided for @deviceNotificationsSubtitle.
  ///
  /// In id, this message translates to:
  /// **'Kelola izin push dari pengaturan ponsel atau tablet Anda.'**
  String get deviceNotificationsSubtitle;

  /// No description provided for @backendPreferences.
  ///
  /// In id, this message translates to:
  /// **'Preferensi backend'**
  String get backendPreferences;

  /// No description provided for @backendPreferencesSubtitle.
  ///
  /// In id, this message translates to:
  /// **'Belum tersedia di build ini, jadi tidak ada aksi simpan.'**
  String get backendPreferencesSubtitle;

  /// No description provided for @inAppDelivery.
  ///
  /// In id, this message translates to:
  /// **'Pengiriman dalam aplikasi'**
  String get inAppDelivery;

  /// No description provided for @inAppDeliverySubtitle.
  ///
  /// In id, this message translates to:
  /// **'Daftar notifikasi dan API status baca tetap tersedia di bagian lain aplikasi.'**
  String get inAppDeliverySubtitle;

  /// No description provided for @whatChanged.
  ///
  /// In id, this message translates to:
  /// **'Yang berubah'**
  String get whatChanged;

  /// No description provided for @notificationReadOnlyBody.
  ///
  /// In id, this message translates to:
  /// **'Layar ini sengaja hanya-baca untuk sementara. Aman dibuka dari Pengaturan, tetapi tidak mengirim pembaruan preferensi yang tidak didukung.'**
  String get notificationReadOnlyBody;

  /// No description provided for @notificationUnderDevelopmentTitle.
  ///
  /// In id, this message translates to:
  /// **'Pengaturan notifikasi sedang dikembangkan'**
  String get notificationUnderDevelopmentTitle;

  /// No description provided for @notificationUnderDevelopmentBody.
  ///
  /// In id, this message translates to:
  /// **'Anda dapat membuka halaman ini dengan aman, tetapi preferensi belum disimpan dari layar ini.'**
  String get notificationUnderDevelopmentBody;

  /// No description provided for @emptyNotificationsAllTitle.
  ///
  /// In id, this message translates to:
  /// **'Belum ada notifikasi'**
  String get emptyNotificationsAllTitle;

  /// No description provided for @emptyNotificationsAllSubtitle.
  ///
  /// In id, this message translates to:
  /// **'Anda akan menerima notifikasi untuk aktivitas penting di sini'**
  String get emptyNotificationsAllSubtitle;

  /// No description provided for @emptyNotificationsOrderTitle.
  ///
  /// In id, this message translates to:
  /// **'Belum ada notifikasi pesanan'**
  String get emptyNotificationsOrderTitle;

  /// No description provided for @emptyNotificationsOrderSubtitle.
  ///
  /// In id, this message translates to:
  /// **'Notifikasi untuk pesanan Anda akan muncul di sini'**
  String get emptyNotificationsOrderSubtitle;

  /// No description provided for @emptyNotificationsDisputeTitle.
  ///
  /// In id, this message translates to:
  /// **'Belum ada notifikasi sengketa'**
  String get emptyNotificationsDisputeTitle;

  /// No description provided for @emptyNotificationsDisputeSubtitle.
  ///
  /// In id, this message translates to:
  /// **'Notifikasi untuk sengketa dan banding akan muncul di sini'**
  String get emptyNotificationsDisputeSubtitle;

  /// No description provided for @emptyNotificationsPayoutTitle.
  ///
  /// In id, this message translates to:
  /// **'Belum ada notifikasi pembayaran'**
  String get emptyNotificationsPayoutTitle;

  /// No description provided for @emptyNotificationsPayoutSubtitle.
  ///
  /// In id, this message translates to:
  /// **'Notifikasi untuk pembayaran dan penarikan akan muncul di sini'**
  String get emptyNotificationsPayoutSubtitle;

  /// No description provided for @emptyNotificationsSupportTitle.
  ///
  /// In id, this message translates to:
  /// **'Belum ada notifikasi bantuan'**
  String get emptyNotificationsSupportTitle;

  /// No description provided for @emptyNotificationsSupportSubtitle.
  ///
  /// In id, this message translates to:
  /// **'Notifikasi untuk tiket bantuan dan keamanan akan muncul di sini'**
  String get emptyNotificationsSupportSubtitle;

  /// No description provided for @markAllAsRead.
  ///
  /// In id, this message translates to:
  /// **'Tandai Semua Dibaca'**
  String get markAllAsRead;

  /// No description provided for @needsAction.
  ///
  /// In id, this message translates to:
  /// **'Perlu tindakan'**
  String get needsAction;

  /// No description provided for @newBadge.
  ///
  /// In id, this message translates to:
  /// **'BARU'**
  String get newBadge;

  /// No description provided for @failedToDeleteTryAgain.
  ///
  /// In id, this message translates to:
  /// **'Gagal menghapus. Coba lagi.'**
  String get failedToDeleteTryAgain;

  /// No description provided for @welcomeBack.
  ///
  /// In id, this message translates to:
  /// **'Selamat Datang Kembali'**
  String get welcomeBack;

  /// No description provided for @signInSubtitle.
  ///
  /// In id, this message translates to:
  /// **'Masuk ke akun HiShumi Anda'**
  String get signInSubtitle;

  /// No description provided for @rememberMe.
  ///
  /// In id, this message translates to:
  /// **'Ingat saya'**
  String get rememberMe;

  /// No description provided for @forgotPassword.
  ///
  /// In id, this message translates to:
  /// **'Lupa kata sandi?'**
  String get forgotPassword;

  /// No description provided for @signInAction.
  ///
  /// In id, this message translates to:
  /// **'Masuk'**
  String get signInAction;

  /// No description provided for @authOrDivider.
  ///
  /// In id, this message translates to:
  /// **'atau'**
  String get authOrDivider;

  /// No description provided for @signInWithGoogle.
  ///
  /// In id, this message translates to:
  /// **'Masuk dengan Google'**
  String get signInWithGoogle;

  /// No description provided for @dontHaveAccount.
  ///
  /// In id, this message translates to:
  /// **'Belum punya akun? '**
  String get dontHaveAccount;

  /// No description provided for @signUpAction.
  ///
  /// In id, this message translates to:
  /// **'Daftar'**
  String get signUpAction;

  /// No description provided for @passwordRequired.
  ///
  /// In id, this message translates to:
  /// **'Kata sandi wajib diisi'**
  String get passwordRequired;

  /// No description provided for @authInvalidCredentials.
  ///
  /// In id, this message translates to:
  /// **'Email atau kata sandi salah!'**
  String get authInvalidCredentials;

  /// No description provided for @authUserNotFound.
  ///
  /// In id, this message translates to:
  /// **'Email belum terdaftar. Silakan daftar dulu.'**
  String get authUserNotFound;

  /// No description provided for @authWrongPassword.
  ///
  /// In id, this message translates to:
  /// **'Kata sandi salah. Periksa kembali kata sandi Anda.'**
  String get authWrongPassword;

  /// No description provided for @authInvalidEmailFormat.
  ///
  /// In id, this message translates to:
  /// **'Format email tidak valid. Contoh: nama@email.com'**
  String get authInvalidEmailFormat;

  /// No description provided for @authUserDisabled.
  ///
  /// In id, this message translates to:
  /// **'Akun Anda dinonaktifkan. Hubungi dukungan.'**
  String get authUserDisabled;

  /// No description provided for @authTooManyRequests.
  ///
  /// In id, this message translates to:
  /// **'Terlalu banyak percobaan masuk. Coba lagi nanti.'**
  String get authTooManyRequests;

  /// No description provided for @authLoginFailed.
  ///
  /// In id, this message translates to:
  /// **'Gagal masuk. Periksa kredensial Anda dan coba lagi.'**
  String get authLoginFailed;

  /// No description provided for @authServerUnavailable.
  ///
  /// In id, this message translates to:
  /// **'Tidak dapat menghubungi server. Periksa koneksi Anda dan coba lagi.'**
  String get authServerUnavailable;

  /// No description provided for @authEmailAlreadyInUse.
  ///
  /// In id, this message translates to:
  /// **'Email ini sudah terdaftar. Silakan masuk dengan Google atau gunakan email lain.'**
  String get authEmailAlreadyInUse;

  /// No description provided for @authWeakPassword.
  ///
  /// In id, this message translates to:
  /// **'Kata sandi terlalu lemah.'**
  String get authWeakPassword;

  /// No description provided for @authOperationNotAllowed.
  ///
  /// In id, this message translates to:
  /// **'Operasi ini tidak diizinkan.'**
  String get authOperationNotAllowed;

  /// No description provided for @authRequiresRecentLogin.
  ///
  /// In id, this message translates to:
  /// **'Sesi terlalu lama. Masuk ulang lalu coba lagi.'**
  String get authRequiresRecentLogin;

  /// No description provided for @authNetworkUnavailable.
  ///
  /// In id, this message translates to:
  /// **'Tidak ada koneksi internet.'**
  String get authNetworkUnavailable;

  /// No description provided for @authGoogleUnavailable.
  ///
  /// In id, this message translates to:
  /// **'Masuk dengan Google tidak tersedia di perangkat ini.'**
  String get authGoogleUnavailable;

  /// No description provided for @authGoogleCancelled.
  ///
  /// In id, this message translates to:
  /// **'Masuk dengan Google dibatalkan.'**
  String get authGoogleCancelled;

  /// No description provided for @authGooglePopupBlocked.
  ///
  /// In id, this message translates to:
  /// **'Popup Google Sign-In diblokir. Izinkan popup atau gunakan email/kata sandi.'**
  String get authGooglePopupBlocked;

  /// No description provided for @authGoogleSignInFailed.
  ///
  /// In id, this message translates to:
  /// **'Gagal masuk dengan Google. Coba lagi nanti.'**
  String get authGoogleSignInFailed;

  /// No description provided for @authGooglePlayServicesOutdated.
  ///
  /// In id, this message translates to:
  /// **'Perbarui Google Play Services di perangkat Anda.'**
  String get authGooglePlayServicesOutdated;

  /// No description provided for @authGoogleConfigError.
  ///
  /// In id, this message translates to:
  /// **'Gagal masuk dengan Google. Silakan coba lagi atau gunakan email/kata sandi.'**
  String get authGoogleConfigError;

  /// No description provided for @authGoogleAlreadyLinked.
  ///
  /// In id, this message translates to:
  /// **'Akun Google ini sudah terhubung ke akun HiShumi lain. Masuk dengan metode semula.'**
  String get authGoogleAlreadyLinked;

  /// No description provided for @authGoogleLinkFailed.
  ///
  /// In id, this message translates to:
  /// **'Gagal menautkan akun Google.'**
  String get authGoogleLinkFailed;

  /// No description provided for @authAccountExistsDifferentCredential.
  ///
  /// In id, this message translates to:
  /// **'Akun ini terdaftar dengan metode masuk berbeda. Masuk dengan metode semula, lalu tautkan Google setelah verifikasi email.'**
  String get authAccountExistsDifferentCredential;

  /// No description provided for @authSessionNotFound.
  ///
  /// In id, this message translates to:
  /// **'Sesi tidak ditemukan. Masuk dengan email dulu, lalu coba lagi.'**
  String get authSessionNotFound;

  /// No description provided for @authSessionExpired.
  ///
  /// In id, this message translates to:
  /// **'Sesi Anda telah berakhir. Silakan masuk lagi.'**
  String get authSessionExpired;

  /// No description provided for @authSessionUserMismatch.
  ///
  /// In id, this message translates to:
  /// **'Sesi pengguna tidak cocok. Masuk ulang.'**
  String get authSessionUserMismatch;

  /// No description provided for @authIdentityConflict.
  ///
  /// In id, this message translates to:
  /// **'Akun ini sudah terhubung dengan kredensial lain. Gunakan metode masuk yang asli, atau hubungi support.'**
  String get authIdentityConflict;

  /// No description provided for @authAccountNotActive.
  ///
  /// In id, this message translates to:
  /// **'Akun Anda tidak aktif.'**
  String get authAccountNotActive;

  /// No description provided for @authBackendSyncFailed.
  ///
  /// In id, this message translates to:
  /// **'Gagal menyinkronkan sesi dengan server.'**
  String get authBackendSyncFailed;

  /// No description provided for @authBackendUserMissing.
  ///
  /// In id, this message translates to:
  /// **'Data pengguna tidak ditemukan.'**
  String get authBackendUserMissing;

  /// No description provided for @authUsernameAlreadyExists.
  ///
  /// In id, this message translates to:
  /// **'Username sudah digunakan. Pilih username lain.'**
  String get authUsernameAlreadyExists;

  /// No description provided for @authUsernameRequired.
  ///
  /// In id, this message translates to:
  /// **'Username wajib diisi.'**
  String get authUsernameRequired;

  /// No description provided for @authSignUpFailed.
  ///
  /// In id, this message translates to:
  /// **'Gagal membuat akun. Coba lagi.'**
  String get authSignUpFailed;

  /// No description provided for @authSignUpDataMissing.
  ///
  /// In id, this message translates to:
  /// **'Data pendaftaran tidak lengkap. Coba lagi.'**
  String get authSignUpDataMissing;

  /// No description provided for @authPermissionDenied.
  ///
  /// In id, this message translates to:
  /// **'Tidak punya izin membuat akun. Hubungi dukungan.'**
  String get authPermissionDenied;

  /// No description provided for @authSignInFailed.
  ///
  /// In id, this message translates to:
  /// **'Gagal masuk. Coba lagi.'**
  String get authSignInFailed;

  /// No description provided for @authSignOutFailed.
  ///
  /// In id, this message translates to:
  /// **'Gagal keluar. Coba lagi.'**
  String get authSignOutFailed;

  /// No description provided for @authUpdateProfileFailed.
  ///
  /// In id, this message translates to:
  /// **'Gagal memperbarui profil.'**
  String get authUpdateProfileFailed;

  /// No description provided for @authCompleteProfileFailed.
  ///
  /// In id, this message translates to:
  /// **'Gagal menyelesaikan profil. Coba lagi.'**
  String get authCompleteProfileFailed;

  /// No description provided for @authChangePasswordFailed.
  ///
  /// In id, this message translates to:
  /// **'Gagal mengubah kata sandi.'**
  String get authChangePasswordFailed;

  /// No description provided for @authSendEmailVerificationFailed.
  ///
  /// In id, this message translates to:
  /// **'Gagal mengirim email verifikasi.'**
  String get authSendEmailVerificationFailed;

  /// No description provided for @authInvalidState.
  ///
  /// In id, this message translates to:
  /// **'Status autentikasi tidak valid. Muat ulang aplikasi.'**
  String get authInvalidState;

  /// No description provided for @authUnknownError.
  ///
  /// In id, this message translates to:
  /// **'Terjadi kesalahan. Silakan coba lagi.'**
  String get authUnknownError;

  /// No description provided for @authUnknownDevice.
  ///
  /// In id, this message translates to:
  /// **'Perangkat tidak dikenal'**
  String get authUnknownDevice;

  /// No description provided for @authUsernameTaken.
  ///
  /// In id, this message translates to:
  /// **'Username ini sudah digunakan. Silakan pilih username lain.'**
  String get authUsernameTaken;

  /// No description provided for @authUsernameReserved.
  ///
  /// In id, this message translates to:
  /// **'Username ini tidak dapat digunakan. Silakan pilih username lain.'**
  String get authUsernameReserved;

  /// No description provided for @authUsernameInvalidFormat.
  ///
  /// In id, this message translates to:
  /// **'Format username tidak valid. Gunakan 3-30 karakter huruf kecil, angka, dan underscore.'**
  String get authUsernameInvalidFormat;

  /// No description provided for @authUsernameImmutable.
  ///
  /// In id, this message translates to:
  /// **'Username tidak dapat diubah setelah pendaftaran.'**
  String get authUsernameImmutable;

  /// No description provided for @authUsernameRaceLost.
  ///
  /// In id, this message translates to:
  /// **'Username ini baru saja diambil orang lain. Silakan pilih yang lain.'**
  String get authUsernameRaceLost;

  /// No description provided for @emailSentTitle.
  ///
  /// In id, this message translates to:
  /// **'Email Terkirim!'**
  String get emailSentTitle;

  /// No description provided for @forgotPasswordTitle.
  ///
  /// In id, this message translates to:
  /// **'Lupa Kata Sandi?'**
  String get forgotPasswordTitle;

  /// No description provided for @resetEmailSentSubtitle.
  ///
  /// In id, this message translates to:
  /// **'Klik tautan di email untuk mengatur ulang kata sandi Anda.'**
  String get resetEmailSentSubtitle;

  /// No description provided for @forgotPasswordSubtitle.
  ///
  /// In id, this message translates to:
  /// **'Masukkan email Anda untuk menerima tautan reset kata sandi'**
  String get forgotPasswordSubtitle;

  /// No description provided for @passwordResetEmailSent.
  ///
  /// In id, this message translates to:
  /// **'Email reset kata sandi telah dikirim!\nPeriksa kotak masuk dan folder spam Anda.'**
  String get passwordResetEmailSent;

  /// No description provided for @passwordResetEmailFailed.
  ///
  /// In id, this message translates to:
  /// **'Gagal mengirim email reset kata sandi.'**
  String get passwordResetEmailFailed;

  /// No description provided for @sendResetEmail.
  ///
  /// In id, this message translates to:
  /// **'Kirim Email Reset'**
  String get sendResetEmail;

  /// No description provided for @resendEmail.
  ///
  /// In id, this message translates to:
  /// **'Kirim Ulang Email'**
  String get resendEmail;

  /// No description provided for @backToPrefix.
  ///
  /// In id, this message translates to:
  /// **'Kembali ke '**
  String get backToPrefix;

  /// No description provided for @pleaseWait.
  ///
  /// In id, this message translates to:
  /// **'Mohon tunggu...'**
  String get pleaseWait;

  /// No description provided for @tryAgain.
  ///
  /// In id, this message translates to:
  /// **'Coba Lagi'**
  String get tryAgain;

  /// No description provided for @authPasswordLabel.
  ///
  /// In id, this message translates to:
  /// **'Kata Sandi'**
  String get authPasswordLabel;

  /// No description provided for @authPasswordHint.
  ///
  /// In id, this message translates to:
  /// **'Masukkan kata sandi'**
  String get authPasswordHint;

  /// No description provided for @authConfirmPasswordLabel.
  ///
  /// In id, this message translates to:
  /// **'Konfirmasi Kata Sandi'**
  String get authConfirmPasswordLabel;

  /// No description provided for @authConfirmPasswordHint.
  ///
  /// In id, this message translates to:
  /// **'Masukkan ulang kata sandi'**
  String get authConfirmPasswordHint;

  /// No description provided for @hidePassword.
  ///
  /// In id, this message translates to:
  /// **'Sembunyikan kata sandi'**
  String get hidePassword;

  /// No description provided for @showPassword.
  ///
  /// In id, this message translates to:
  /// **'Tampilkan kata sandi'**
  String get showPassword;

  /// No description provided for @passwordsMatch.
  ///
  /// In id, this message translates to:
  /// **'Kata sandi cocok'**
  String get passwordsMatch;

  /// No description provided for @passwordsDoNotMatch.
  ///
  /// In id, this message translates to:
  /// **'Kata sandi tidak cocok'**
  String get passwordsDoNotMatch;

  /// No description provided for @createAccount.
  ///
  /// In id, this message translates to:
  /// **'Buat Akun'**
  String get createAccount;

  /// No description provided for @joinCommunityToday.
  ///
  /// In id, this message translates to:
  /// **'Bergabung dengan komunitas kami hari ini'**
  String get joinCommunityToday;

  /// No description provided for @createStrongPassword.
  ///
  /// In id, this message translates to:
  /// **'Buat kata sandi yang kuat'**
  String get createStrongPassword;

  /// No description provided for @mustAgreeTerms.
  ///
  /// In id, this message translates to:
  /// **'Anda harus menyetujui Syarat dan Ketentuan'**
  String get mustAgreeTerms;

  /// No description provided for @iAgreeWith.
  ///
  /// In id, this message translates to:
  /// **'Saya menyetujui '**
  String get iAgreeWith;

  /// No description provided for @termsAndConditions.
  ///
  /// In id, this message translates to:
  /// **'Syarat dan Ketentuan'**
  String get termsAndConditions;

  /// No description provided for @signUpWithGoogle.
  ///
  /// In id, this message translates to:
  /// **'Daftar dengan Google'**
  String get signUpWithGoogle;

  /// No description provided for @alreadyHaveAccount.
  ///
  /// In id, this message translates to:
  /// **'Sudah punya akun? '**
  String get alreadyHaveAccount;

  /// No description provided for @registrationFailedTryAgain.
  ///
  /// In id, this message translates to:
  /// **'Pendaftaran gagal. Coba lagi.'**
  String get registrationFailedTryAgain;

  /// No description provided for @googleSignUpFailedTryAgain.
  ///
  /// In id, this message translates to:
  /// **'Pendaftaran dengan Google gagal. Coba lagi.'**
  String get googleSignUpFailedTryAgain;

  /// No description provided for @accountCreatedVerifyEmailSent.
  ///
  /// In id, this message translates to:
  /// **'Akun dibuat! Email verifikasi terkirim.'**
  String get accountCreatedVerifyEmailSent;

  /// No description provided for @usernameLabel.
  ///
  /// In id, this message translates to:
  /// **'Nama Pengguna'**
  String get usernameLabel;

  /// No description provided for @usernameHint.
  ///
  /// In id, this message translates to:
  /// **'Pilih username unik'**
  String get usernameHint;

  /// No description provided for @usernameRequired.
  ///
  /// In id, this message translates to:
  /// **'Username tidak boleh kosong'**
  String get usernameRequired;

  /// No description provided for @usernameFormatRule.
  ///
  /// In id, this message translates to:
  /// **'Username harus 3-30 karakter: huruf kecil, angka, dan garis bawah'**
  String get usernameFormatRule;

  /// No description provided for @usernameHelper.
  ///
  /// In id, this message translates to:
  /// **'Username unik untuk profil Anda'**
  String get usernameHelper;

  /// No description provided for @verifyEmailTitle.
  ///
  /// In id, this message translates to:
  /// **'Verifikasi Email'**
  String get verifyEmailTitle;

  /// No description provided for @verifyEmailBodyWithUsername.
  ///
  /// In id, this message translates to:
  /// **'Hampir selesai, {username}! Kami mengirim tautan verifikasi ke email kamu. Buka tautan itu, lalu kembali ke sini — pendaftaran lanjut otomatis.'**
  String verifyEmailBodyWithUsername(String username);

  /// No description provided for @verifyEmailBody.
  ///
  /// In id, this message translates to:
  /// **'Kami mengirim tautan verifikasi ke email kamu. Buka tautan itu, lalu kembali ke sini untuk melanjutkan masuk.'**
  String get verifyEmailBody;

  /// No description provided for @iveVerified.
  ///
  /// In id, this message translates to:
  /// **'Saya Sudah Verifikasi'**
  String get iveVerified;

  /// No description provided for @resendInCountdown.
  ///
  /// In id, this message translates to:
  /// **'Kirim Ulang dalam {time}'**
  String resendInCountdown(String time);

  /// No description provided for @switchAccount.
  ///
  /// In id, this message translates to:
  /// **'Ganti Akun'**
  String get switchAccount;

  /// No description provided for @verificationEmailResent.
  ///
  /// In id, this message translates to:
  /// **'Email verifikasi telah dikirim ulang'**
  String get verificationEmailResent;

  /// No description provided for @verificationEmailResendFailed.
  ///
  /// In id, this message translates to:
  /// **'Gagal mengirim email verifikasi. Coba lagi beberapa saat.'**
  String get verificationEmailResendFailed;

  /// No description provided for @completeYourProfile.
  ///
  /// In id, this message translates to:
  /// **'Lengkapi Profil Anda'**
  String get completeYourProfile;

  /// No description provided for @chooseUsernameToContinue.
  ///
  /// In id, this message translates to:
  /// **'Pilih username untuk melanjutkan'**
  String get chooseUsernameToContinue;

  /// No description provided for @completeProfileAction.
  ///
  /// In id, this message translates to:
  /// **'Lengkapi Profil'**
  String get completeProfileAction;

  /// No description provided for @signedInWith.
  ///
  /// In id, this message translates to:
  /// **'Masuk dengan: {email}'**
  String signedInWith(String email);

  /// No description provided for @usernameLooksGood.
  ///
  /// In id, this message translates to:
  /// **'Username terlihat baik — ketersediaan diputuskan server saat disimpan.'**
  String get usernameLooksGood;

  /// No description provided for @usernameFormatHint.
  ///
  /// In id, this message translates to:
  /// **'Gunakan 3-30 karakter: huruf kecil, angka, dan underscore.'**
  String get usernameFormatHint;

  /// No description provided for @completeProfileFailedTryAgain.
  ///
  /// In id, this message translates to:
  /// **'Gagal melengkapi profil. Coba lagi.'**
  String get completeProfileFailedTryAgain;

  /// No description provided for @accountBannedBody.
  ///
  /// In id, this message translates to:
  /// **'Akun Anda telah diblokir secara permanen karena pelanggaran ketentuan layanan. Anda tidak dapat mengakses fitur aplikasi.'**
  String get accountBannedBody;

  /// No description provided for @accountSuspendedBody.
  ///
  /// In id, this message translates to:
  /// **'Akun Anda sedang ditangguhkan sementara. Selama masa penangguhan, Anda tidak dapat mengakses fitur aplikasi.'**
  String get accountSuspendedBody;

  /// No description provided for @accountRestrictionSupportHint.
  ///
  /// In id, this message translates to:
  /// **'Jika Anda merasa ini adalah kesalahan, hubungi tim dukungan melalui email support.'**
  String get accountRestrictionSupportHint;

  /// No description provided for @welcomeTitle.
  ///
  /// In id, this message translates to:
  /// **'Komunitas Koi\nIndonesia'**
  String get welcomeTitle;

  /// No description provided for @welcomeSubtitle.
  ///
  /// In id, this message translates to:
  /// **'Platform social commerce untuk\npecinta koi di Indonesia'**
  String get welcomeSubtitle;

  /// No description provided for @joinNow.
  ///
  /// In id, this message translates to:
  /// **'Gabung Sekarang'**
  String get joinNow;

  /// No description provided for @welcomeSignInCta.
  ///
  /// In id, this message translates to:
  /// **'Sudah punya akun? Masuk'**
  String get welcomeSignInCta;

  /// No description provided for @welcomeFooter.
  ///
  /// In id, this message translates to:
  /// **'Dari pecinta koi, untuk pecinta koi'**
  String get welcomeFooter;

  /// No description provided for @changeTheme.
  ///
  /// In id, this message translates to:
  /// **'Ganti Tema'**
  String get changeTheme;

  /// No description provided for @pressBackAgainToExit.
  ///
  /// In id, this message translates to:
  /// **'Tekan sekali lagi untuk keluar'**
  String get pressBackAgainToExit;

  /// No description provided for @splashTagline.
  ///
  /// In id, this message translates to:
  /// **'Komunitas Koi Indonesia'**
  String get splashTagline;

  /// No description provided for @splashLoading.
  ///
  /// In id, this message translates to:
  /// **'Memuat aplikasi...'**
  String get splashLoading;

  /// No description provided for @splashServerUnreachableTitle.
  ///
  /// In id, this message translates to:
  /// **'Server Tidak Bisa Dijangkau'**
  String get splashServerUnreachableTitle;

  /// No description provided for @splashServerUnreachableBody.
  ///
  /// In id, this message translates to:
  /// **'Tidak bisa terhubung ke server HiShumi. Pastikan backend sedang berjalan dan HP berada di jaringan yang sama.'**
  String get splashServerUnreachableBody;

  /// No description provided for @splashBackendFailureTitle.
  ///
  /// In id, this message translates to:
  /// **'Gagal Memuat Data'**
  String get splashBackendFailureTitle;

  /// No description provided for @manageShipping.
  ///
  /// In id, this message translates to:
  /// **'Atur Pengiriman'**
  String get manageShipping;

  /// No description provided for @loadingShippingOptions.
  ///
  /// In id, this message translates to:
  /// **'Memuat opsi pengiriman...'**
  String get loadingShippingOptions;

  /// No description provided for @shippingOptionsLoadFailed.
  ///
  /// In id, this message translates to:
  /// **'Gagal memuat opsi pengiriman.'**
  String get shippingOptionsLoadFailed;

  /// No description provided for @noShippingOptionsTitle.
  ///
  /// In id, this message translates to:
  /// **'Belum Ada Opsi Pengiriman'**
  String get noShippingOptionsTitle;

  /// No description provided for @noShippingOptionsBody.
  ///
  /// In id, this message translates to:
  /// **'Opsi pengiriman bersifat opsional. Boleh dikosongkan — ongkir dapat disepakati lewat penawaran ongkir (shipping quote) di chat.'**
  String get noShippingOptionsBody;

  /// No description provided for @shippingNoteLabel.
  ///
  /// In id, this message translates to:
  /// **'Catatan: {note}'**
  String shippingNoteLabel(String note);

  /// No description provided for @shippingCoverageSummary.
  ///
  /// In id, this message translates to:
  /// **'{provinces} provinsi · {cities} kota/kabupaten · {special} tarif khusus · {excluded} nonaktif'**
  String shippingCoverageSummary(
    int provinces,
    int cities,
    int special,
    int excluded,
  );

  /// No description provided for @shippingCoverageSemantic.
  ///
  /// In id, this message translates to:
  /// **'{provinces} provinsi, {cities} kota/kabupaten, {special} tarif khusus, {excluded} nonaktif'**
  String shippingCoverageSemantic(
    int provinces,
    int cities,
    int special,
    int excluded,
  );

  /// No description provided for @selectShippingOptionHint.
  ///
  /// In id, this message translates to:
  /// **'pilih opsi pengiriman ini'**
  String get selectShippingOptionHint;

  /// No description provided for @deselectShippingOptionHint.
  ///
  /// In id, this message translates to:
  /// **'batalkan pilihan opsi pengiriman ini'**
  String get deselectShippingOptionHint;

  /// No description provided for @productShippingHint.
  ///
  /// In id, this message translates to:
  /// **'Pilih opsi pengiriman yang berlaku untuk produk ini. Kosongkan untuk menghapus semua pilihan.'**
  String get productShippingHint;

  /// No description provided for @productShippingLoadFailed.
  ///
  /// In id, this message translates to:
  /// **'Gagal memuat pengaturan pengiriman.'**
  String get productShippingLoadFailed;

  /// No description provided for @shippingSettingsSaved.
  ///
  /// In id, this message translates to:
  /// **'Pengaturan pengiriman disimpan'**
  String get shippingSettingsSaved;

  /// No description provided for @saveShipping.
  ///
  /// In id, this message translates to:
  /// **'Simpan Pengiriman'**
  String get saveShipping;

  /// No description provided for @shippingQuoteForSaleNotEligible.
  ///
  /// In id, this message translates to:
  /// **'Penawaran ongkir hanya dapat dibuat untuk produk yang sedang aktif.'**
  String get shippingQuoteForSaleNotEligible;

  /// No description provided for @shippingQuoteAuctionNotEligible.
  ///
  /// In id, this message translates to:
  /// **'Penawaran ongkir lelang hanya dapat dibuat saat lelang menunggu penyelesaian pembeli.'**
  String get shippingQuoteAuctionNotEligible;

  /// No description provided for @shippingQuoteRecipientMismatch.
  ///
  /// In id, this message translates to:
  /// **'Chat ini bukan dengan pemenang lelang yang berhak menerima penawaran ongkir.'**
  String get shippingQuoteRecipientMismatch;

  /// No description provided for @shippingQuoteForSaleNotFound.
  ///
  /// In id, this message translates to:
  /// **'For Sale untuk penawaran ongkir ini tidak ditemukan.'**
  String get shippingQuoteForSaleNotFound;

  /// No description provided for @shippingQuoteForbidden.
  ///
  /// In id, this message translates to:
  /// **'Kamu tidak berwenang membuat penawaran ongkir untuk produk ini.'**
  String get shippingQuoteForbidden;

  /// No description provided for @shippingQuoteBadRequest.
  ///
  /// In id, this message translates to:
  /// **'Data penawaran ongkir tidak valid. Periksa kembali isian kamu.'**
  String get shippingQuoteBadRequest;

  /// No description provided for @shippingQuoteCreateFailed.
  ///
  /// In id, this message translates to:
  /// **'Gagal mengirim penawaran ongkir. Coba lagi.'**
  String get shippingQuoteCreateFailed;

  /// No description provided for @shippingQuoteProductNotReady.
  ///
  /// In id, this message translates to:
  /// **'Produk belum siap untuk penawaran ongkir ini'**
  String get shippingQuoteProductNotReady;

  /// No description provided for @shippingQuoteSent.
  ///
  /// In id, this message translates to:
  /// **'Penawaran ongkir terkirim'**
  String get shippingQuoteSent;

  /// No description provided for @shippingSetupTitle.
  ///
  /// In id, this message translates to:
  /// **'Opsi Pengiriman'**
  String get shippingSetupTitle;

  /// No description provided for @shippingDetailLoadFailedBody.
  ///
  /// In id, this message translates to:
  /// **'Gagal memuat detail opsi pengiriman. Coba lagi.'**
  String get shippingDetailLoadFailedBody;

  /// No description provided for @shippingDetailLoadFailedTitle.
  ///
  /// In id, this message translates to:
  /// **'Gagal memuat detail opsi pengiriman'**
  String get shippingDetailLoadFailedTitle;

  /// No description provided for @infoLabel.
  ///
  /// In id, this message translates to:
  /// **'Info'**
  String get infoLabel;

  /// No description provided for @shippingProvincesLoadFailed.
  ///
  /// In id, this message translates to:
  /// **'Gagal memuat provinsi'**
  String get shippingProvincesLoadFailed;

  /// No description provided for @shippingTypeLabel.
  ///
  /// In id, this message translates to:
  /// **'Jenis transportasi'**
  String get shippingTypeLabel;

  /// No description provided for @shippingTypeHint.
  ///
  /// In id, this message translates to:
  /// **'Pilih jenis transportasi'**
  String get shippingTypeHint;

  /// No description provided for @shippingNameLabel.
  ///
  /// In id, this message translates to:
  /// **'Nama ekspedisi / layanan'**
  String get shippingNameLabel;

  /// No description provided for @shippingNameHint.
  ///
  /// In id, this message translates to:
  /// **'Contoh: Bus Kencana'**
  String get shippingNameHint;

  /// No description provided for @shippingPersonalNote.
  ///
  /// In id, this message translates to:
  /// **'Catatan Pribadi'**
  String get shippingPersonalNote;

  /// No description provided for @shippingPersonalNoteTooltip.
  ///
  /// In id, this message translates to:
  /// **'Pengingat pribadi untuk memilih opsi ini saat membuat For Sale — tidak pernah tampil ke pembeli.'**
  String get shippingPersonalNoteTooltip;

  /// No description provided for @shippingPersonalNoteHint.
  ///
  /// In id, this message translates to:
  /// **'Contoh: kantong besar, untuk 10 ekor'**
  String get shippingPersonalNoteHint;

  /// No description provided for @shippingDestinationsAndRates.
  ///
  /// In id, this message translates to:
  /// **'Tujuan dan tarif'**
  String get shippingDestinationsAndRates;

  /// No description provided for @shippingAllInTooltip.
  ///
  /// In id, this message translates to:
  /// **'Input biaya pengiriman beserta biaya packing jika ada. Di sisi pembeli, tarif ini tampil sebagai \"Ongkir + Packing\".'**
  String get shippingAllInTooltip;

  /// No description provided for @shippingNoProvinceData.
  ///
  /// In id, this message translates to:
  /// **'Belum ada data provinsi. Coba muat ulang halaman ini.'**
  String get shippingNoProvinceData;

  /// No description provided for @saveShippingSetup.
  ///
  /// In id, this message translates to:
  /// **'Simpan Ekspedisi'**
  String get saveShippingSetup;

  /// No description provided for @shippingInfoPackageTitle.
  ///
  /// In id, this message translates to:
  /// **'Satu paket pengiriman'**
  String get shippingInfoPackageTitle;

  /// No description provided for @shippingInfoPackageBody.
  ///
  /// In id, this message translates to:
  /// **'Jenis transportasi, nama ekspedisi/layanan, dan catatan pribadi disimpan bersama seluruh tujuan.'**
  String get shippingInfoPackageBody;

  /// No description provided for @shippingInfoCoverageTitle.
  ///
  /// In id, this message translates to:
  /// **'Tujuan, cakupan, dan tarif'**
  String get shippingInfoCoverageTitle;

  /// No description provided for @shippingInfoCoverageBody.
  ///
  /// In id, this message translates to:
  /// **'Aktifkan provinsi yang Anda layani. Semua kota/kabupaten otomatis mengikuti tarif provinsi; atur tarif khusus atau tandai kota yang tidak dilayani bila perlu.'**
  String get shippingInfoCoverageBody;

  /// No description provided for @shippingInfoSaveTitle.
  ///
  /// In id, this message translates to:
  /// **'Penyimpanan'**
  String get shippingInfoSaveTitle;

  /// No description provided for @shippingInfoSaveBody.
  ///
  /// In id, this message translates to:
  /// **'Seluruh provinsi, tarif, dan pengecualian tersimpan sekaligus saat Anda menekan Simpan Ekspedisi.'**
  String get shippingInfoSaveBody;

  /// No description provided for @shippingValidationTypeRequired.
  ///
  /// In id, this message translates to:
  /// **'Pilih jenis transportasi.'**
  String get shippingValidationTypeRequired;

  /// No description provided for @shippingValidationNameRequired.
  ///
  /// In id, this message translates to:
  /// **'Nama opsi wajib diisi.'**
  String get shippingValidationNameRequired;

  /// No description provided for @shippingValidationNoProvince.
  ///
  /// In id, this message translates to:
  /// **'Aktifkan minimal satu provinsi tujuan beserta tarifnya.'**
  String get shippingValidationNoProvince;

  /// No description provided for @shippingValidationProvinceRate.
  ///
  /// In id, this message translates to:
  /// **'Tarif untuk {province} harus lebih dari 0.'**
  String shippingValidationProvinceRate(String province);

  /// No description provided for @shippingValidationCityProvinceMismatch.
  ///
  /// In id, this message translates to:
  /// **'Kota {city} tidak cocok dengan provinsi {province}.'**
  String shippingValidationCityProvinceMismatch(String city, String province);

  /// No description provided for @shippingValidationCityRate.
  ///
  /// In id, this message translates to:
  /// **'Tarif khusus untuk {city} harus lebih dari 0.'**
  String shippingValidationCityRate(String city);

  /// No description provided for @shippingValidationProvinceTariffRequired.
  ///
  /// In id, this message translates to:
  /// **'Masukkan tarif provinsi yang valid sebelum mengatur kota/kabupaten.'**
  String get shippingValidationProvinceTariffRequired;

  /// No description provided for @shippingDiscardTitle.
  ///
  /// In id, this message translates to:
  /// **'Buang perubahan?'**
  String get shippingDiscardTitle;

  /// No description provided for @shippingDiscardBody.
  ///
  /// In id, this message translates to:
  /// **'Ada perubahan yang belum disimpan. Jika kembali, semua draft pada halaman ini akan dibuang.'**
  String get shippingDiscardBody;

  /// No description provided for @shippingDiscardConfirm.
  ///
  /// In id, this message translates to:
  /// **'Buang'**
  String get shippingDiscardConfirm;

  /// No description provided for @shippingDiscardCancel.
  ///
  /// In id, this message translates to:
  /// **'Tetap di sini'**
  String get shippingDiscardCancel;

  /// No description provided for @shippingCreateFailed.
  ///
  /// In id, this message translates to:
  /// **'Gagal membuat opsi pengiriman.'**
  String get shippingCreateFailed;

  /// No description provided for @shippingInvalidRateFormat.
  ///
  /// In id, this message translates to:
  /// **'Format tarif tidak valid. Periksa kembali tarif provinsi dan kota.'**
  String get shippingInvalidRateFormat;

  /// No description provided for @shippingCityRuleSaveFailed.
  ///
  /// In id, this message translates to:
  /// **'Gagal menyimpan aturan kota/kabupaten. Coba lagi.'**
  String get shippingCityRuleSaveFailed;

  /// No description provided for @shippingProvinceUnavailable.
  ///
  /// In id, this message translates to:
  /// **'Provinsi ditandai tidak tersedia'**
  String get shippingProvinceUnavailable;

  /// No description provided for @shippingProvinceRateLabel.
  ///
  /// In id, this message translates to:
  /// **'Tarif provinsi (ongkir + packing)'**
  String get shippingProvinceRateLabel;

  /// No description provided for @shippingManageCities.
  ///
  /// In id, this message translates to:
  /// **'Atur kota/kabupaten'**
  String get shippingManageCities;

  /// No description provided for @shippingAllCitiesInherit.
  ///
  /// In id, this message translates to:
  /// **'Semua kota/kabupaten mengikuti tarif provinsi.'**
  String get shippingAllCitiesInherit;

  /// No description provided for @shippingProvinceSummary.
  ///
  /// In id, this message translates to:
  /// **'{special} tarif khusus · {excluded} kota nonaktif'**
  String shippingProvinceSummary(int special, int excluded);

  /// No description provided for @informationLabel.
  ///
  /// In id, this message translates to:
  /// **'Informasi'**
  String get informationLabel;

  /// No description provided for @shippingProvinceBaseRate.
  ///
  /// In id, this message translates to:
  /// **'Tarif dasar provinsi: {amount}'**
  String shippingProvinceBaseRate(String amount);

  /// No description provided for @shippingCitiesCount.
  ///
  /// In id, this message translates to:
  /// **'{count} kota/kabupaten'**
  String shippingCitiesCount(String count);

  /// No description provided for @shippingSpecialRatesCount.
  ///
  /// In id, this message translates to:
  /// **'{count} tarif khusus'**
  String shippingSpecialRatesCount(int count);

  /// No description provided for @shippingInactiveCount.
  ///
  /// In id, this message translates to:
  /// **'{count} nonaktif'**
  String shippingInactiveCount(int count);

  /// No description provided for @shippingProvinceUnavailableNotice.
  ///
  /// In id, this message translates to:
  /// **'Provinsi ini ditandai tidak tersedia. Kota tidak dapat diaktifkan sampai provinsi tersedia.'**
  String get shippingProvinceUnavailableNotice;

  /// No description provided for @searchCitiesHint.
  ///
  /// In id, this message translates to:
  /// **'Cari kota/kabupaten'**
  String get searchCitiesHint;

  /// No description provided for @clearSearch.
  ///
  /// In id, this message translates to:
  /// **'Hapus pencarian'**
  String get clearSearch;

  /// No description provided for @shippingCitiesLoadFailed.
  ///
  /// In id, this message translates to:
  /// **'Gagal memuat kota/kabupaten. Coba lagi.'**
  String get shippingCitiesLoadFailed;

  /// No description provided for @shippingNoCityData.
  ///
  /// In id, this message translates to:
  /// **'Belum ada data kota/kabupaten.'**
  String get shippingNoCityData;

  /// No description provided for @shippingNoCityFound.
  ///
  /// In id, this message translates to:
  /// **'Kota/kabupaten tidak ditemukan.'**
  String get shippingNoCityFound;

  /// No description provided for @doneLabel.
  ///
  /// In id, this message translates to:
  /// **'Selesai'**
  String get doneLabel;

  /// No description provided for @shippingNotServed.
  ///
  /// In id, this message translates to:
  /// **'Tidak dilayani'**
  String get shippingNotServed;

  /// No description provided for @shippingNotServedWithRate.
  ///
  /// In id, this message translates to:
  /// **'Tidak dilayani · tarif khusus tersimpan {amount}'**
  String shippingNotServedWithRate(String amount);

  /// No description provided for @shippingSpecialRate.
  ///
  /// In id, this message translates to:
  /// **'Tarif khusus: {amount}'**
  String shippingSpecialRate(String amount);

  /// No description provided for @shippingInheritsProvinceRate.
  ///
  /// In id, this message translates to:
  /// **'Mengikuti tarif provinsi: {amount}'**
  String shippingInheritsProvinceRate(String amount);

  /// No description provided for @shippingSetRate.
  ///
  /// In id, this message translates to:
  /// **'Atur tarif'**
  String get shippingSetRate;

  /// No description provided for @shippingSetRateForCity.
  ///
  /// In id, this message translates to:
  /// **'Atur tarif {city}'**
  String shippingSetRateForCity(String city);

  /// No description provided for @shippingSpecialRateInvalid.
  ///
  /// In id, this message translates to:
  /// **'Masukkan tarif khusus yang valid.'**
  String get shippingSpecialRateInvalid;

  /// No description provided for @shippingCityRateTitle.
  ///
  /// In id, this message translates to:
  /// **'Tarif {city}'**
  String shippingCityRateTitle(String city);

  /// No description provided for @shippingCurrentProvinceRate.
  ///
  /// In id, this message translates to:
  /// **'Tarif provinsi saat ini: {amount}'**
  String shippingCurrentProvinceRate(String amount);

  /// No description provided for @shippingSpecialRateLabel.
  ///
  /// In id, this message translates to:
  /// **'Tarif khusus (ongkir + packing)'**
  String get shippingSpecialRateLabel;

  /// No description provided for @shippingSpecialRateHelper.
  ///
  /// In id, this message translates to:
  /// **'Menggantikan tarif provinsi, bukan ditambahkan ke tarif provinsi.'**
  String get shippingSpecialRateHelper;

  /// No description provided for @shippingUseProvinceRate.
  ///
  /// In id, this message translates to:
  /// **'Gunakan tarif provinsi'**
  String get shippingUseProvinceRate;

  /// No description provided for @shippingQuoteTitle.
  ///
  /// In id, this message translates to:
  /// **'Kirim Penawaran Ongkir'**
  String get shippingQuoteTitle;

  /// No description provided for @shippingQuoteCostLabel.
  ///
  /// In id, this message translates to:
  /// **'Ongkir + Packing (Rp)'**
  String get shippingQuoteCostLabel;

  /// No description provided for @shippingQuoteCostHint.
  ///
  /// In id, this message translates to:
  /// **'Contoh: 25000'**
  String get shippingQuoteCostHint;

  /// No description provided for @shippingQuoteCostInvalid.
  ///
  /// In id, this message translates to:
  /// **'Masukkan nominal ongkir yang valid.'**
  String get shippingQuoteCostInvalid;

  /// No description provided for @shippingQuoteProvinceLabel.
  ///
  /// In id, this message translates to:
  /// **'Provinsi Tujuan'**
  String get shippingQuoteProvinceLabel;

  /// No description provided for @shippingQuoteProvinceRequired.
  ///
  /// In id, this message translates to:
  /// **'Pilih provinsi tujuan.'**
  String get shippingQuoteProvinceRequired;

  /// No description provided for @shippingQuoteCityLabel.
  ///
  /// In id, this message translates to:
  /// **'Kota/Kabupaten Tujuan'**
  String get shippingQuoteCityLabel;

  /// No description provided for @shippingQuoteCityRequired.
  ///
  /// In id, this message translates to:
  /// **'Pilih kota/kabupaten tujuan.'**
  String get shippingQuoteCityRequired;

  /// No description provided for @shippingQuoteNoteLabel.
  ///
  /// In id, this message translates to:
  /// **'Catatan'**
  String get shippingQuoteNoteLabel;

  /// No description provided for @shippingQuoteNoteHint.
  ///
  /// In id, this message translates to:
  /// **'Contoh: termasuk kantong + oksigen'**
  String get shippingQuoteNoteHint;

  /// No description provided for @shippingQuoteInfo.
  ///
  /// In id, this message translates to:
  /// **'Penawaran berlaku 24 jam dan otomatis menggantikan penawaran ongkir sebelumnya untuk pembeli ini. Ongkir hanya berlaku untuk alamat tujuan di kota/kabupaten yang dipilih.'**
  String get shippingQuoteInfo;

  /// No description provided for @shippingQuoteSendToBuyer.
  ///
  /// In id, this message translates to:
  /// **'Kirim ke Pembeli'**
  String get shippingQuoteSendToBuyer;

  /// No description provided for @checkoutSelectAddressFirst.
  ///
  /// In id, this message translates to:
  /// **'Pilih alamat pengiriman terlebih dahulu'**
  String get checkoutSelectAddressFirst;

  /// No description provided for @checkoutShippingLoadFailedTitle.
  ///
  /// In id, this message translates to:
  /// **'Gagal memuat opsi pengiriman'**
  String get checkoutShippingLoadFailedTitle;

  /// No description provided for @checkoutCheckConnection.
  ///
  /// In id, this message translates to:
  /// **'Periksa koneksi Anda lalu coba lagi.'**
  String get checkoutCheckConnection;

  /// No description provided for @checkoutAddressOutOfCoverage.
  ///
  /// In id, this message translates to:
  /// **'Alamat ini di luar area pengiriman penjual'**
  String get checkoutAddressOutOfCoverage;

  /// No description provided for @checkoutSellerNoShipping.
  ///
  /// In id, this message translates to:
  /// **'Penjual belum mengatur pengiriman untuk produk ini'**
  String get checkoutSellerNoShipping;

  /// No description provided for @checkoutContactSellerOutOfCoverage.
  ///
  /// In id, this message translates to:
  /// **'Hubungi penjual untuk meminta opsi pengiriman atau penawaran ongkir.'**
  String get checkoutContactSellerOutOfCoverage;

  /// No description provided for @checkoutContactSellerNoShipping.
  ///
  /// In id, this message translates to:
  /// **'Hubungi penjual untuk meminta opsi pengiriman.'**
  String get checkoutContactSellerNoShipping;

  /// No description provided for @contactSeller.
  ///
  /// In id, this message translates to:
  /// **'Hubungi Penjual'**
  String get contactSeller;

  /// No description provided for @checkoutShippingQuoteTitle.
  ///
  /// In id, this message translates to:
  /// **'Ongkir Penawaran Penjual'**
  String get checkoutShippingQuoteTitle;

  /// No description provided for @checkoutTransportLabel.
  ///
  /// In id, this message translates to:
  /// **'Transportasi'**
  String get checkoutTransportLabel;

  /// No description provided for @checkoutCourierLabel.
  ///
  /// In id, this message translates to:
  /// **'Kurir/Ekspedisi'**
  String get checkoutCourierLabel;

  /// No description provided for @checkoutDestinationLabel.
  ///
  /// In id, this message translates to:
  /// **'Tujuan'**
  String get checkoutDestinationLabel;

  /// No description provided for @checkoutShippingPackingLabel.
  ///
  /// In id, this message translates to:
  /// **'Ongkir + Packing'**
  String get checkoutShippingPackingLabel;

  /// No description provided for @checkoutValidUntil.
  ///
  /// In id, this message translates to:
  /// **'Berlaku sampai'**
  String get checkoutValidUntil;

  /// No description provided for @checkoutQuoteExpired.
  ///
  /// In id, this message translates to:
  /// **'Penawaran ini sudah tidak berlaku. Minta penawaran baru ke penjual melalui chat.'**
  String get checkoutQuoteExpired;

  /// No description provided for @checkoutQuoteAddressMismatch.
  ///
  /// In id, this message translates to:
  /// **'Alamat terpilih{selected} tidak sesuai dengan tujuan penawaran{destination}. Pilih alamat di kota/kabupaten tersebut atau minta penawaran baru ke penjual.'**
  String checkoutQuoteAddressMismatch(String selected, String destination);

  /// No description provided for @checkoutProductIdUnavailable.
  ///
  /// In id, this message translates to:
  /// **'ID produk tidak tersedia untuk checkout ini'**
  String get checkoutProductIdUnavailable;

  /// No description provided for @checkoutProductNotFound.
  ///
  /// In id, this message translates to:
  /// **'Produk tidak ditemukan'**
  String get checkoutProductNotFound;

  /// No description provided for @checkoutProductUnavailable.
  ///
  /// In id, this message translates to:
  /// **'Produk tidak tersedia'**
  String get checkoutProductUnavailable;

  /// No description provided for @checkoutInvalidResponse.
  ///
  /// In id, this message translates to:
  /// **'Format respons tidak valid. Silakan coba lagi.'**
  String get checkoutInvalidResponse;

  /// No description provided for @checkoutResourceConflict.
  ///
  /// In id, this message translates to:
  /// **'Produk mungkin telah terjual atau harga berubah. Silakan refresh harga.'**
  String get checkoutResourceConflict;

  /// No description provided for @checkoutValidationFailed.
  ///
  /// In id, this message translates to:
  /// **'Data tidak lengkap atau tidak valid. Mohon periksa kembali formulir.'**
  String get checkoutValidationFailed;

  /// No description provided for @checkoutNetworkError.
  ///
  /// In id, this message translates to:
  /// **'Terjadi kesalahan jaringan. Silakan periksa koneksi dan coba lagi.'**
  String get checkoutNetworkError;

  /// No description provided for @checkoutServerError.
  ///
  /// In id, this message translates to:
  /// **'Terjadi kesalahan pada server. Silakan coba lagi nanti.'**
  String get checkoutServerError;

  /// No description provided for @checkoutUnexpectedError.
  ///
  /// In id, this message translates to:
  /// **'Terjadi kesalahan tidak terduga. Silakan coba lagi.'**
  String get checkoutUnexpectedError;

  /// No description provided for @checkoutIncompleteResponse.
  ///
  /// In id, this message translates to:
  /// **'Pesanan tidak dapat dilanjutkan karena respons server tidak lengkap. Silakan coba lagi.'**
  String get checkoutIncompleteResponse;

  /// No description provided for @checkoutProductSoldOut.
  ///
  /// In id, this message translates to:
  /// **'Maaf, produk ini tidak tersedia atau telah habis terjual.'**
  String get checkoutProductSoldOut;

  /// No description provided for @checkoutPreviewInvalid.
  ///
  /// In id, this message translates to:
  /// **'Data preview tidak valid. Silakan kembali dan ulangi proses checkout.'**
  String get checkoutPreviewInvalid;

  /// No description provided for @checkoutCommerceRestricted.
  ///
  /// In id, this message translates to:
  /// **'Aktivitas commerce Anda saat ini dibatasi.'**
  String get checkoutCommerceRestricted;

  /// No description provided for @checkoutPriceUpdated.
  ///
  /// In id, this message translates to:
  /// **'Harga berhasil diperbarui'**
  String get checkoutPriceUpdated;

  /// No description provided for @checkoutPriceRefreshFailed.
  ///
  /// In id, this message translates to:
  /// **'Gagal memperbarui harga. Silakan coba lagi'**
  String get checkoutPriceRefreshFailed;

  /// No description provided for @checkoutSelectAnotherProduct.
  ///
  /// In id, this message translates to:
  /// **'Silakan kembali dan pilih produk lain'**
  String get checkoutSelectAnotherProduct;

  /// No description provided for @checkoutProductUnavailableBody.
  ///
  /// In id, this message translates to:
  /// **'Produk mungkin telah terjual atau dihapus oleh penjual'**
  String get checkoutProductUnavailableBody;

  /// No description provided for @checkoutSellerInactive.
  ///
  /// In id, this message translates to:
  /// **'Penjual tidak aktif'**
  String get checkoutSellerInactive;

  /// No description provided for @checkoutSellerInactiveBody.
  ///
  /// In id, this message translates to:
  /// **'Penjual ini tidak memiliki langganan aktif. Transaksi tidak dapat dilanjutkan.'**
  String get checkoutSellerInactiveBody;

  /// No description provided for @checkoutForSaleInvalid.
  ///
  /// In id, this message translates to:
  /// **'For Sale tidak valid'**
  String get checkoutForSaleInvalid;

  /// No description provided for @checkoutProductIdUnavailableTitle.
  ///
  /// In id, this message translates to:
  /// **'ID produk tidak tersedia'**
  String get checkoutProductIdUnavailableTitle;

  /// No description provided for @checkoutProductIdUnavailableBody.
  ///
  /// In id, this message translates to:
  /// **'Checkout ini membutuhkan product authority dari backend. Silakan buka kembali dari sumber yang menyediakan ID produk.'**
  String get checkoutProductIdUnavailableBody;

  /// No description provided for @checkoutSelectShippingFirst.
  ///
  /// In id, this message translates to:
  /// **'Pilih opsi pengiriman terlebih dahulu'**
  String get checkoutSelectShippingFirst;

  /// No description provided for @checkoutPriceNotLoadedTitle.
  ///
  /// In id, this message translates to:
  /// **'Harga belum dimuat'**
  String get checkoutPriceNotLoadedTitle;

  /// No description provided for @checkoutPriceNotLoadedBody.
  ///
  /// In id, this message translates to:
  /// **'Mohon tunggu harga dimuat dari server'**
  String get checkoutPriceNotLoadedBody;

  /// No description provided for @checkoutPaymentMethodLoading.
  ///
  /// In id, this message translates to:
  /// **'Metode pembayaran masih dimuat. Mohon tunggu sebentar.'**
  String get checkoutPaymentMethodLoading;

  /// No description provided for @checkoutSelectPaymentMethod.
  ///
  /// In id, this message translates to:
  /// **'Pilih metode pembayaran terlebih dahulu'**
  String get checkoutSelectPaymentMethod;

  /// No description provided for @checkoutSecureWinWithTotal.
  ///
  /// In id, this message translates to:
  /// **'Amankan Kemenangan - {total}'**
  String checkoutSecureWinWithTotal(String total);

  /// No description provided for @checkoutCreateOrderWithTotal.
  ///
  /// In id, this message translates to:
  /// **'Buat Pesanan - {total}'**
  String checkoutCreateOrderWithTotal(String total);

  /// No description provided for @checkoutSecureWin.
  ///
  /// In id, this message translates to:
  /// **'Amankan Kemenangan'**
  String get checkoutSecureWin;

  /// No description provided for @checkoutCreateOrder.
  ///
  /// In id, this message translates to:
  /// **'Buat Pesanan'**
  String get checkoutCreateOrder;

  /// No description provided for @checkoutTotalPayment.
  ///
  /// In id, this message translates to:
  /// **'Total Pembayaran'**
  String get checkoutTotalPayment;

  /// No description provided for @checkoutNotAvailable.
  ///
  /// In id, this message translates to:
  /// **'Belum tersedia'**
  String get checkoutNotAvailable;

  /// No description provided for @checkoutAuctionWonTitle.
  ///
  /// In id, this message translates to:
  /// **'Selamat! Anda Memenangkan Lelang 🎉'**
  String get checkoutAuctionWonTitle;

  /// No description provided for @checkoutAuctionWonBody.
  ///
  /// In id, this message translates to:
  /// **'Harga final sudah terkunci. Selesaikan checkout untuk mengamankan kemenangan Anda.'**
  String get checkoutAuctionWonBody;

  /// No description provided for @checkoutPaymentAfterOrderTitle.
  ///
  /// In id, this message translates to:
  /// **'Metode Pembayaran Dipilih Setelah Pesanan'**
  String get checkoutPaymentAfterOrderTitle;

  /// No description provided for @checkoutPaymentAfterOrderBody.
  ///
  /// In id, this message translates to:
  /// **'Total di atas adalah harga barang + pengiriman. Pilih metode pembayaran (beserta biaya layanannya) setelah pesanan dibuat, saat menyelesaikan pembayaran.'**
  String get checkoutPaymentAfterOrderBody;

  /// No description provided for @checkoutOfferApprovedTitle.
  ///
  /// In id, this message translates to:
  /// **'Tawaran Sudah Disetujui'**
  String get checkoutOfferApprovedTitle;

  /// No description provided for @checkoutOfferApprovedBody.
  ///
  /// In id, this message translates to:
  /// **'Tawaran sudah disetujui, tetapi belum diamankan. Selesaikan checkout untuk mengunci produk.'**
  String get checkoutOfferApprovedBody;

  /// No description provided for @checkoutLowStockTitle.
  ///
  /// In id, this message translates to:
  /// **'Stok Terbatas'**
  String get checkoutLowStockTitle;

  /// No description provided for @checkoutLowStockBody.
  ///
  /// In id, this message translates to:
  /// **'Barang bisa habis kapan saja. Segera selesaikan pembayaran.'**
  String get checkoutLowStockBody;

  /// No description provided for @checkoutNotesLabel.
  ///
  /// In id, this message translates to:
  /// **'Catatan untuk Penjual (Opsional)'**
  String get checkoutNotesLabel;

  /// No description provided for @checkoutNotesHint.
  ///
  /// In id, this message translates to:
  /// **'Tambahkan catatan untuk seller...'**
  String get checkoutNotesHint;

  /// No description provided for @checkoutProductSectionTitle.
  ///
  /// In id, this message translates to:
  /// **'Produk'**
  String get checkoutProductSectionTitle;

  /// No description provided for @checkoutPaymentSummaryTitle.
  ///
  /// In id, this message translates to:
  /// **'Ringkasan Pembayaran'**
  String get checkoutPaymentSummaryTitle;

  /// No description provided for @checkoutAuctionBadge.
  ///
  /// In id, this message translates to:
  /// **'Lelang'**
  String get checkoutAuctionBadge;

  /// No description provided for @checkoutPriceLabel.
  ///
  /// In id, this message translates to:
  /// **'Harga'**
  String get checkoutPriceLabel;

  /// No description provided for @checkoutPriceUndetermined.
  ///
  /// In id, this message translates to:
  /// **'Belum ditentukan'**
  String get checkoutPriceUndetermined;

  /// No description provided for @checkoutUnitPriceLabel.
  ///
  /// In id, this message translates to:
  /// **'Harga satuan'**
  String get checkoutUnitPriceLabel;

  /// No description provided for @checkoutQuantityLabel.
  ///
  /// In id, this message translates to:
  /// **'Jumlah'**
  String get checkoutQuantityLabel;

  /// No description provided for @checkoutProductSubtotalLabel.
  ///
  /// In id, this message translates to:
  /// **'Subtotal produk'**
  String get checkoutProductSubtotalLabel;

  /// No description provided for @checkoutProductPriceLabel.
  ///
  /// In id, this message translates to:
  /// **'Harga Produk'**
  String get checkoutProductPriceLabel;

  /// No description provided for @checkoutPriceAfterDiscountLabel.
  ///
  /// In id, this message translates to:
  /// **'Harga Setelah Diskon'**
  String get checkoutPriceAfterDiscountLabel;

  /// No description provided for @checkoutShippingPackingQuoteLabel.
  ///
  /// In id, this message translates to:
  /// **'Ongkir + Packing (Penawaran)'**
  String get checkoutShippingPackingQuoteLabel;

  /// No description provided for @checkoutAwaitingConfirmation.
  ///
  /// In id, this message translates to:
  /// **'Menunggu konfirmasi'**
  String get checkoutAwaitingConfirmation;

  /// No description provided for @checkoutServiceFeeLabel.
  ///
  /// In id, this message translates to:
  /// **'Biaya layanan'**
  String get checkoutServiceFeeLabel;

  /// No description provided for @checkoutDiscountLabel.
  ///
  /// In id, this message translates to:
  /// **'Diskon'**
  String get checkoutDiscountLabel;

  /// No description provided for @checkoutPromoCodeTitle.
  ///
  /// In id, this message translates to:
  /// **'Kode Promo'**
  String get checkoutPromoCodeTitle;

  /// No description provided for @checkoutPromoApplied.
  ///
  /// In id, this message translates to:
  /// **'Kode \"{code}\" berhasil diterapkan'**
  String checkoutPromoApplied(String code);

  /// No description provided for @checkoutDiscountAmount.
  ///
  /// In id, this message translates to:
  /// **'Diskon -{amount}'**
  String checkoutDiscountAmount(String amount);

  /// No description provided for @checkoutPriceAfterDiscountAmount.
  ///
  /// In id, this message translates to:
  /// **'Harga setelah diskon {amount}'**
  String checkoutPriceAfterDiscountAmount(String amount);

  /// No description provided for @checkoutRefreshAction.
  ///
  /// In id, this message translates to:
  /// **'Muat Ulang'**
  String get checkoutRefreshAction;

  /// No description provided for @paymentResultCheckingTitle.
  ///
  /// In id, this message translates to:
  /// **'Menunggu Konfirmasi Pembayaran'**
  String get paymentResultCheckingTitle;

  /// No description provided for @paymentResultCheckingBody.
  ///
  /// In id, this message translates to:
  /// **'Mohon tunggu, kami sedang mengecek status pembayaran Anda...\nOrder: {order}'**
  String paymentResultCheckingBody(String order);

  /// No description provided for @paymentResultPollAttempt.
  ///
  /// In id, this message translates to:
  /// **'Pengecekan ke {current}/{max}'**
  String paymentResultPollAttempt(int current, int max);

  /// No description provided for @paymentResultViewOrderDetail.
  ///
  /// In id, this message translates to:
  /// **'Lihat Detail Pesanan'**
  String get paymentResultViewOrderDetail;

  /// No description provided for @paymentResultSuccessTitle.
  ///
  /// In id, this message translates to:
  /// **'Pembayaran Berhasil'**
  String get paymentResultSuccessTitle;

  /// No description provided for @paymentResultSuccessBody.
  ///
  /// In id, this message translates to:
  /// **'Pesanan Anda telah dibayar.\nOrder: {order}'**
  String paymentResultSuccessBody(String order);

  /// No description provided for @paymentResultViewOrder.
  ///
  /// In id, this message translates to:
  /// **'Lihat Pesanan'**
  String get paymentResultViewOrder;

  /// No description provided for @paymentResultBackToHome.
  ///
  /// In id, this message translates to:
  /// **'Kembali ke Beranda'**
  String get paymentResultBackToHome;

  /// No description provided for @paymentResultFailedDefault.
  ///
  /// In id, this message translates to:
  /// **'Pembayaran tidak dapat diproses. Silakan coba lagi.'**
  String get paymentResultFailedDefault;

  /// No description provided for @paymentResultFailureBody.
  ///
  /// In id, this message translates to:
  /// **'{reason}\nOrder: {order}'**
  String paymentResultFailureBody(String reason, String order);

  /// No description provided for @paymentResultHelpTitle.
  ///
  /// In id, this message translates to:
  /// **'Butuh bantuan pembayaran?'**
  String get paymentResultHelpTitle;

  /// No description provided for @paymentResultHelpBody.
  ///
  /// In id, this message translates to:
  /// **'Cek panduan pembayaran atau hubungi support untuk bantuan langsung.'**
  String get paymentResultHelpBody;

  /// No description provided for @paymentResultGuideAction.
  ///
  /// In id, this message translates to:
  /// **'Panduan'**
  String get paymentResultGuideAction;

  /// No description provided for @paymentResultSupportAction.
  ///
  /// In id, this message translates to:
  /// **'Support'**
  String get paymentResultSupportAction;

  /// No description provided for @paymentResultTimeoutTitle.
  ///
  /// In id, this message translates to:
  /// **'Status Pembayaran Belum Diketahui'**
  String get paymentResultTimeoutTitle;

  /// No description provided for @paymentResultTimeoutBody.
  ///
  /// In id, this message translates to:
  /// **'Kami tidak dapat memverifikasi status pembayaran Anda setelah {count}x pengecekan.\nOrder: {order}'**
  String paymentResultTimeoutBody(int count, String order);

  /// No description provided for @paymentResultTimeoutInfo.
  ///
  /// In id, this message translates to:
  /// **'Jika sudah membayar, status pembayaran akan diperbarui dalam beberapa menit. Silakan cek halaman pesanan Anda.'**
  String get paymentResultTimeoutInfo;

  /// No description provided for @paymentResultCheckAgain.
  ///
  /// In id, this message translates to:
  /// **'Cek Status Lagi'**
  String get paymentResultCheckAgain;

  /// No description provided for @paymentResultNetworkErrorTitle.
  ///
  /// In id, this message translates to:
  /// **'Gagal Terhubung ke Server'**
  String get paymentResultNetworkErrorTitle;

  /// No description provided for @paymentResultUnexpectedError.
  ///
  /// In id, this message translates to:
  /// **'Terjadi kesalahan. Silakan coba lagi.'**
  String get paymentResultUnexpectedError;

  /// No description provided for @paymentResultNextStepsTitle.
  ///
  /// In id, this message translates to:
  /// **'Apa Selanjutnya?'**
  String get paymentResultNextStepsTitle;

  /// No description provided for @paymentResultNextStepPrepareTitle.
  ///
  /// In id, this message translates to:
  /// **'Penjual mempersiapkan pesanan'**
  String get paymentResultNextStepPrepareTitle;

  /// No description provided for @paymentResultNextStepPrepareBody.
  ///
  /// In id, this message translates to:
  /// **'Penjual akan menyiapkan ikan sesuai dengan spesifikasi pesanan'**
  String get paymentResultNextStepPrepareBody;

  /// No description provided for @paymentResultNextStepShippingTitle.
  ///
  /// In id, this message translates to:
  /// **'Pengiriman diatur oleh penjual'**
  String get paymentResultNextStepShippingTitle;

  /// No description provided for @paymentResultNextStepShippingBody.
  ///
  /// In id, this message translates to:
  /// **'Setelah siap, penjual akan mengirim pesanan dan mengupdate resi'**
  String get paymentResultNextStepShippingBody;

  /// No description provided for @paymentResultNextStepTrackTitle.
  ///
  /// In id, this message translates to:
  /// **'Pantau melalui Pesanan / Chat'**
  String get paymentResultNextStepTrackTitle;

  /// No description provided for @paymentResultNextStepTrackBody.
  ///
  /// In id, this message translates to:
  /// **'Anda dapat memantau status pesanan dan berkomunikasi dengan penjual'**
  String get paymentResultNextStepTrackBody;

  /// No description provided for @paymentResultElapsedVerifying.
  ///
  /// In id, this message translates to:
  /// **'Pembayaran sedang diverifikasi sistem'**
  String get paymentResultElapsedVerifying;

  /// No description provided for @paymentResultElapsedPaidInfo.
  ///
  /// In id, this message translates to:
  /// **'Jika sudah membayar, silakan cek kembali di halaman pesanan'**
  String get paymentResultElapsedPaidInfo;

  /// No description provided for @paymentResultTitleOrderCancelled.
  ///
  /// In id, this message translates to:
  /// **'Pesanan Dibatalkan'**
  String get paymentResultTitleOrderCancelled;

  /// No description provided for @paymentResultTitleRefunded.
  ///
  /// In id, this message translates to:
  /// **'Pembayaran Dikembalikan'**
  String get paymentResultTitleRefunded;

  /// No description provided for @paymentResultTitleDispute.
  ///
  /// In id, this message translates to:
  /// **'Pesanan Dalam Sengketa'**
  String get paymentResultTitleDispute;

  /// No description provided for @paymentResultTitleExpired.
  ///
  /// In id, this message translates to:
  /// **'Pembayaran Kedaluwarsa'**
  String get paymentResultTitleExpired;

  /// No description provided for @paymentResultTitlePaymentFailed.
  ///
  /// In id, this message translates to:
  /// **'Pembayaran Gagal'**
  String get paymentResultTitlePaymentFailed;

  /// No description provided for @paymentResultTitleNotSuccessful.
  ///
  /// In id, this message translates to:
  /// **'Pembayaran Tidak Berhasil'**
  String get paymentResultTitleNotSuccessful;

  /// No description provided for @paymentResultReasonOrderCancelled.
  ///
  /// In id, this message translates to:
  /// **'Pesanan dibatalkan.'**
  String get paymentResultReasonOrderCancelled;

  /// No description provided for @paymentResultReasonOrderCancelledTimeout.
  ///
  /// In id, this message translates to:
  /// **'Pesanan dibatalkan karena batas waktu telah terlewati.'**
  String get paymentResultReasonOrderCancelledTimeout;

  /// No description provided for @paymentResultReasonRefunded.
  ///
  /// In id, this message translates to:
  /// **'Pembayaran telah dikembalikan.'**
  String get paymentResultReasonRefunded;

  /// No description provided for @paymentResultReasonPartiallyRefunded.
  ///
  /// In id, this message translates to:
  /// **'Pembayaran telah dikembalikan sebagian.'**
  String get paymentResultReasonPartiallyRefunded;

  /// No description provided for @paymentResultReasonDispute.
  ///
  /// In id, this message translates to:
  /// **'Pesanan sedang dalam sengketa.'**
  String get paymentResultReasonDispute;

  /// No description provided for @paymentResultReasonExpired.
  ///
  /// In id, this message translates to:
  /// **'Pembayaran kedaluwarsa. Silakan buat pesanan baru.'**
  String get paymentResultReasonExpired;

  /// No description provided for @paymentResultReasonOrderInvalidStatus.
  ///
  /// In id, this message translates to:
  /// **'Status pesanan tidak valid.'**
  String get paymentResultReasonOrderInvalidStatus;

  /// No description provided for @paymentResultReasonPaymentFailed.
  ///
  /// In id, this message translates to:
  /// **'Pembayaran gagal.'**
  String get paymentResultReasonPaymentFailed;

  /// No description provided for @orderStatusPending.
  ///
  /// In id, this message translates to:
  /// **'Menunggu Pembayaran'**
  String get orderStatusPending;

  /// No description provided for @orderStatusPaid.
  ///
  /// In id, this message translates to:
  /// **'Pembayaran Berhasil'**
  String get orderStatusPaid;

  /// No description provided for @orderStatusShipped.
  ///
  /// In id, this message translates to:
  /// **'Dalam Pengiriman'**
  String get orderStatusShipped;

  /// No description provided for @orderStatusCompleted.
  ///
  /// In id, this message translates to:
  /// **'Selesai'**
  String get orderStatusCompleted;

  /// No description provided for @orderStatusCancelled.
  ///
  /// In id, this message translates to:
  /// **'Dibatalkan'**
  String get orderStatusCancelled;

  /// No description provided for @orderStatusCancelledTimeout.
  ///
  /// In id, this message translates to:
  /// **'Dibatalkan (Timeout)'**
  String get orderStatusCancelledTimeout;

  /// No description provided for @orderStatusRefunded.
  ///
  /// In id, this message translates to:
  /// **'Dikembalikan'**
  String get orderStatusRefunded;

  /// No description provided for @orderStatusDispute.
  ///
  /// In id, this message translates to:
  /// **'Sedang Dispute'**
  String get orderStatusDispute;

  /// No description provided for @orderStatusPartiallyRefunded.
  ///
  /// In id, this message translates to:
  /// **'Pengembalian Sebagian'**
  String get orderStatusPartiallyRefunded;

  /// No description provided for @orderStatusExpired.
  ///
  /// In id, this message translates to:
  /// **'Kedaluwarsa'**
  String get orderStatusExpired;

  /// No description provided for @orderStatusTimelineTitle.
  ///
  /// In id, this message translates to:
  /// **'Status Pesanan'**
  String get orderStatusTimelineTitle;

  /// No description provided for @orderTimelineCreated.
  ///
  /// In id, this message translates to:
  /// **'Pesanan Dibuat'**
  String get orderTimelineCreated;

  /// No description provided for @orderTimelinePayNow.
  ///
  /// In id, this message translates to:
  /// **'Segera selesaikan pembayaran'**
  String get orderTimelinePayNow;

  /// No description provided for @orderTimelineCancelReason.
  ///
  /// In id, this message translates to:
  /// **'Alasan: {reason}'**
  String orderTimelineCancelReason(String reason);

  /// No description provided for @orderTimelineCancelled.
  ///
  /// In id, this message translates to:
  /// **'Pesanan telah dibatalkan'**
  String get orderTimelineCancelled;

  /// No description provided for @orderTimelineCancelledTimeout.
  ///
  /// In id, this message translates to:
  /// **'Penjual tidak mengirim dalam batas waktu'**
  String get orderTimelineCancelledTimeout;

  /// No description provided for @orderTimelineRefundProcessing.
  ///
  /// In id, this message translates to:
  /// **'Pengembalian dana sedang diproses'**
  String get orderTimelineRefundProcessing;

  /// No description provided for @orderTimelineExpired.
  ///
  /// In id, this message translates to:
  /// **'Waktu pembayaran habis'**
  String get orderTimelineExpired;

  /// No description provided for @orderInfoTitle.
  ///
  /// In id, this message translates to:
  /// **'Informasi Pesanan'**
  String get orderInfoTitle;

  /// No description provided for @orderIdLabel.
  ///
  /// In id, this message translates to:
  /// **'ID Pesanan'**
  String get orderIdLabel;

  /// No description provided for @orderDateLabel.
  ///
  /// In id, this message translates to:
  /// **'Tanggal'**
  String get orderDateLabel;

  /// No description provided for @orderStatusLabel.
  ///
  /// In id, this message translates to:
  /// **'Status'**
  String get orderStatusLabel;

  /// No description provided for @orderNotesLabel.
  ///
  /// In id, this message translates to:
  /// **'Catatan'**
  String get orderNotesLabel;

  /// No description provided for @orderBuyerInfoTitle.
  ///
  /// In id, this message translates to:
  /// **'Info Pembeli'**
  String get orderBuyerInfoTitle;

  /// No description provided for @orderSellerInfoTitle.
  ///
  /// In id, this message translates to:
  /// **'Info Penjual'**
  String get orderSellerInfoTitle;

  /// No description provided for @orderBuyerLabel.
  ///
  /// In id, this message translates to:
  /// **'Pembeli'**
  String get orderBuyerLabel;

  /// No description provided for @orderSellerLabel.
  ///
  /// In id, this message translates to:
  /// **'Penjual'**
  String get orderSellerLabel;

  /// No description provided for @orderItemsTitle.
  ///
  /// In id, this message translates to:
  /// **'Item Pesanan ({count})'**
  String orderItemsTitle(int count);

  /// No description provided for @orderTotalLabel.
  ///
  /// In id, this message translates to:
  /// **'Total'**
  String get orderTotalLabel;

  /// No description provided for @orderShippingInfoTitle.
  ///
  /// In id, this message translates to:
  /// **'Info Pengiriman'**
  String get orderShippingInfoTitle;

  /// No description provided for @orderRecipientLabel.
  ///
  /// In id, this message translates to:
  /// **'Penerima'**
  String get orderRecipientLabel;

  /// No description provided for @orderPhoneLabel.
  ///
  /// In id, this message translates to:
  /// **'Telepon'**
  String get orderPhoneLabel;

  /// No description provided for @orderAddressLabel.
  ///
  /// In id, this message translates to:
  /// **'Alamat'**
  String get orderAddressLabel;

  /// No description provided for @orderCourierLabel.
  ///
  /// In id, this message translates to:
  /// **'Kurir'**
  String get orderCourierLabel;

  /// No description provided for @orderShippingReferenceTracking.
  ///
  /// In id, this message translates to:
  /// **'Nomor Resi'**
  String get orderShippingReferenceTracking;

  /// No description provided for @orderShippingReferencePhone.
  ///
  /// In id, this message translates to:
  /// **'No. HP / WA Pengiriman'**
  String get orderShippingReferencePhone;

  /// No description provided for @orderShippingReferenceOther.
  ///
  /// In id, this message translates to:
  /// **'Referensi Pengiriman'**
  String get orderShippingReferenceOther;

  /// No description provided for @orderCannotOpenPhone.
  ///
  /// In id, this message translates to:
  /// **'Tidak dapat membuka aplikasi telepon'**
  String get orderCannotOpenPhone;

  /// No description provided for @orderShippingNoteTitle.
  ///
  /// In id, this message translates to:
  /// **'Catatan Pengiriman'**
  String get orderShippingNoteTitle;

  /// No description provided for @orderCopySemantic.
  ///
  /// In id, this message translates to:
  /// **'Salin'**
  String get orderCopySemantic;

  /// No description provided for @orderTrackingCopied.
  ///
  /// In id, this message translates to:
  /// **'Nomor resi disalin'**
  String get orderTrackingCopied;

  /// No description provided for @orderTrackingCopyFailed.
  ///
  /// In id, this message translates to:
  /// **'Gagal menyalin nomor resi'**
  String get orderTrackingCopyFailed;

  /// No description provided for @orderContactSupport.
  ///
  /// In id, this message translates to:
  /// **'Hubungi Support'**
  String get orderContactSupport;

  /// No description provided for @orderActionChatBuyer.
  ///
  /// In id, this message translates to:
  /// **'Chat Pembeli'**
  String get orderActionChatBuyer;

  /// No description provided for @orderPaymentInfoTitle.
  ///
  /// In id, this message translates to:
  /// **'Info Pembayaran'**
  String get orderPaymentInfoTitle;

  /// No description provided for @orderPaymentMethodLabel.
  ///
  /// In id, this message translates to:
  /// **'Metode'**
  String get orderPaymentMethodLabel;

  /// No description provided for @orderPaidAtLabel.
  ///
  /// In id, this message translates to:
  /// **'Tanggal Bayar'**
  String get orderPaidAtLabel;

  /// No description provided for @orderPricingDetailTitle.
  ///
  /// In id, this message translates to:
  /// **'Rincian Pembayaran'**
  String get orderPricingDetailTitle;

  /// No description provided for @orderServiceFeeLabel.
  ///
  /// In id, this message translates to:
  /// **'Biaya Layanan Pembayaran'**
  String get orderServiceFeeLabel;

  /// No description provided for @orderCalculatedByServer.
  ///
  /// In id, this message translates to:
  /// **'Akan dihitung server'**
  String get orderCalculatedByServer;

  /// No description provided for @orderSellerEarningsDetailTitle.
  ///
  /// In id, this message translates to:
  /// **'Rincian Pendapatan'**
  String get orderSellerEarningsDetailTitle;

  /// No description provided for @orderPricingNetEarnings.
  ///
  /// In id, this message translates to:
  /// **'Pendapatan Bersih'**
  String get orderPricingNetEarnings;

  /// No description provided for @orderPricingEstimatedNetEarnings.
  ///
  /// In id, this message translates to:
  /// **'Perkiraan Pendapatan Bersih'**
  String get orderPricingEstimatedNetEarnings;

  /// No description provided for @orderPricingSellerServiceFee.
  ///
  /// In id, this message translates to:
  /// **'Biaya Layanan Penjual'**
  String get orderPricingSellerServiceFee;

  /// No description provided for @orderPricingSellerDiscount.
  ///
  /// In id, this message translates to:
  /// **'Diskon Penjual'**
  String get orderPricingSellerDiscount;

  /// No description provided for @orderPricingAuctionPriceLabel.
  ///
  /// In id, this message translates to:
  /// **'Harga Kemenangan'**
  String get orderPricingAuctionPriceLabel;

  /// No description provided for @orderPricingNetPendingNote.
  ///
  /// In id, this message translates to:
  /// **'Dana akan tersedia setelah pesanan selesai.'**
  String get orderPricingNetPendingNote;

  /// No description provided for @orderPricingNetCancelledNote.
  ///
  /// In id, this message translates to:
  /// **'Pesanan tidak selesai — tidak ada pendapatan.'**
  String get orderPricingNetCancelledNote;

  /// No description provided for @orderPricingNetPartiallyRefundedNote.
  ///
  /// In id, this message translates to:
  /// **'Pesanan direfund sebagian — pendapatan mengikuti hasil refund.'**
  String get orderPricingNetPartiallyRefundedNote;

  /// No description provided for @orderOverdueBadgeCritical.
  ///
  /// In id, this message translates to:
  /// **'Sangat Terlambat'**
  String get orderOverdueBadgeCritical;

  /// No description provided for @orderOverdueBadgeSevere.
  ///
  /// In id, this message translates to:
  /// **'Terlambat'**
  String get orderOverdueBadgeSevere;

  /// No description provided for @orderOverdueBadgeWarningShort.
  ///
  /// In id, this message translates to:
  /// **'Lewat Estimasi'**
  String get orderOverdueBadgeWarningShort;

  /// No description provided for @orderOverdueBadgeWarning.
  ///
  /// In id, this message translates to:
  /// **'Melewati Estimasi'**
  String get orderOverdueBadgeWarning;

  /// No description provided for @orderOverdueDaysCount.
  ///
  /// In id, this message translates to:
  /// **'({days} hari)'**
  String orderOverdueDaysCount(int days);

  /// No description provided for @orderOverdueInfoTitle.
  ///
  /// In id, this message translates to:
  /// **'Pesanan Lewat Waktu'**
  String get orderOverdueInfoTitle;

  /// No description provided for @orderOverdueCardCritical.
  ///
  /// In id, this message translates to:
  /// **'Pesanan ini sangat terlambat. Segera kirim pesanan atau hubungi pembeli.'**
  String get orderOverdueCardCritical;

  /// No description provided for @orderOverdueCardSevere.
  ///
  /// In id, this message translates to:
  /// **'Pesanan ini terlambat. Mohon segera kirim pesanan.'**
  String get orderOverdueCardSevere;

  /// No description provided for @orderOverdueCardWarning.
  ///
  /// In id, this message translates to:
  /// **'Pesanan ini melewati estimasi siap kirim.'**
  String get orderOverdueCardWarning;

  /// No description provided for @orderReadyToShipTarget.
  ///
  /// In id, this message translates to:
  /// **'Target siap kirim: {date}'**
  String orderReadyToShipTarget(String date);

  /// No description provided for @orderOverdueLateDays.
  ///
  /// In id, this message translates to:
  /// **'Telat {days} hari'**
  String orderOverdueLateDays(int days);

  /// No description provided for @orderNotParticipant.
  ///
  /// In id, this message translates to:
  /// **'Anda tidak terlibat dalam pesanan ini'**
  String get orderNotParticipant;

  /// No description provided for @orderFallbackTitle.
  ///
  /// In id, this message translates to:
  /// **'Pesanan'**
  String get orderFallbackTitle;

  /// No description provided for @orderDetailTitle.
  ///
  /// In id, this message translates to:
  /// **'Detail Pesanan'**
  String get orderDetailTitle;

  /// No description provided for @orderLoadFailed.
  ///
  /// In id, this message translates to:
  /// **'Data belum bisa dimuat.'**
  String get orderLoadFailed;

  /// No description provided for @orderActionConfigMissingTitle.
  ///
  /// In id, this message translates to:
  /// **'Konfigurasi Aksi Tidak Tersedia'**
  String get orderActionConfigMissingTitle;

  /// No description provided for @orderActionConfigMissingStatus.
  ///
  /// In id, this message translates to:
  /// **'Status pesanan: {status}'**
  String orderActionConfigMissingStatus(String status);

  /// No description provided for @orderActionConfigMissingBody.
  ///
  /// In id, this message translates to:
  /// **'Silakan hubungi support'**
  String get orderActionConfigMissingBody;

  /// No description provided for @orderSellerEarningsTitle.
  ///
  /// In id, this message translates to:
  /// **'Pesanan Selesai'**
  String get orderSellerEarningsTitle;

  /// No description provided for @orderSellerEarningsBody.
  ///
  /// In id, this message translates to:
  /// **'Pesanan telah selesai dan diproses.'**
  String get orderSellerEarningsBody;

  /// No description provided for @orderSellerEarningsAction.
  ///
  /// In id, this message translates to:
  /// **'Lihat Penghasilan'**
  String get orderSellerEarningsAction;

  /// No description provided for @orderPreparationOverdueTitle.
  ///
  /// In id, this message translates to:
  /// **'Pesanan Terlambat'**
  String get orderPreparationOverdueTitle;

  /// No description provided for @orderPreparationPendingTitle.
  ///
  /// In id, this message translates to:
  /// **'Menunggu Penjual Menyiapkan Ikan'**
  String get orderPreparationPendingTitle;

  /// No description provided for @orderPreparationOverdueBody.
  ///
  /// In id, this message translates to:
  /// **'Pesanan melewati estimasi siap kirim'**
  String get orderPreparationOverdueBody;

  /// No description provided for @orderPreparationPendingBody.
  ///
  /// In id, this message translates to:
  /// **'Penjual sedang menyiapkan pesanan Anda'**
  String get orderPreparationPendingBody;

  /// No description provided for @orderEstimatedReady.
  ///
  /// In id, this message translates to:
  /// **'Estimasi siap kirim: {time}'**
  String orderEstimatedReady(String time);

  /// No description provided for @orderOverdueRemindSeller.
  ///
  /// In id, this message translates to:
  /// **'Ingatkan Penjual'**
  String get orderOverdueRemindSeller;

  /// No description provided for @orderOverdueWarningCritical.
  ///
  /// In id, this message translates to:
  /// **'Pesanan ini sangat terlambat dari estimasi siap kirim. Disarankan menghubungi support bantuan.'**
  String get orderOverdueWarningCritical;

  /// No description provided for @orderOverdueWarningSevere.
  ///
  /// In id, this message translates to:
  /// **'Pesanan ini terlambat dari estimasi siap kirim. Anda dapat menghubungi penjual atau support.'**
  String get orderOverdueWarningSevere;

  /// No description provided for @orderOverdueWarningNormal.
  ///
  /// In id, this message translates to:
  /// **'Pesanan ini sudah melewati estimasi siap kirim. Jika perlu, Anda dapat mengingatkan penjual.'**
  String get orderOverdueWarningNormal;

  /// No description provided for @orderCompleteConfirmBody.
  ///
  /// In id, this message translates to:
  /// **'Anda yakin barang sudah diterima dengan baik?'**
  String get orderCompleteConfirmBody;

  /// No description provided for @orderCompleteConfirmDetail.
  ///
  /// In id, this message translates to:
  /// **'Dengan menerima barang, pesanan akan selesai dan pembayaran akan diteruskan ke penjual. Tindakan ini tidak dapat dibatalkan.'**
  String get orderCompleteConfirmDetail;

  /// No description provided for @orderCompleteConfirmAction.
  ///
  /// In id, this message translates to:
  /// **'Ya, Terima Barang'**
  String get orderCompleteConfirmAction;

  /// No description provided for @orderActionNotAvailableTitle.
  ///
  /// In id, this message translates to:
  /// **'Aksi Tidak Tersedia'**
  String get orderActionNotAvailableTitle;

  /// No description provided for @ok.
  ///
  /// In id, this message translates to:
  /// **'OK'**
  String get ok;

  /// No description provided for @orderActionInfoTitle.
  ///
  /// In id, this message translates to:
  /// **'Info Aksi'**
  String get orderActionInfoTitle;

  /// No description provided for @orderActionInfoType.
  ///
  /// In id, this message translates to:
  /// **'Tipe: {type}'**
  String orderActionInfoType(String type);

  /// No description provided for @orderActionInfoEndpoint.
  ///
  /// In id, this message translates to:
  /// **'Endpoint: {endpoint}'**
  String orderActionInfoEndpoint(String endpoint);

  /// No description provided for @orderActionInfoMethod.
  ///
  /// In id, this message translates to:
  /// **'Metode: {method}'**
  String orderActionInfoMethod(String method);

  /// No description provided for @orderActionInfoFinancial.
  ///
  /// In id, this message translates to:
  /// **'Aksi Finansial'**
  String get orderActionInfoFinancial;

  /// No description provided for @orderShipConfirmTitle.
  ///
  /// In id, this message translates to:
  /// **'Konfirmasi Pengiriman'**
  String get orderShipConfirmTitle;

  /// No description provided for @orderCancelReasonLabel.
  ///
  /// In id, this message translates to:
  /// **'Alasan Pembatalan'**
  String get orderCancelReasonLabel;

  /// No description provided for @orderCancelReasonHint.
  ///
  /// In id, this message translates to:
  /// **'Alasan pembatalan...'**
  String get orderCancelReasonHint;

  /// No description provided for @orderCancelReasonTooLong.
  ///
  /// In id, this message translates to:
  /// **'Alasan pembatalan maksimal 500 karakter.'**
  String get orderCancelReasonTooLong;

  /// No description provided for @orderExtendConfirmBody.
  ///
  /// In id, this message translates to:
  /// **'Perpanjang masa konfirmasi penerimaan pesanan?'**
  String get orderExtendConfirmBody;

  /// No description provided for @orderExtendConfirmAction.
  ///
  /// In id, this message translates to:
  /// **'Perpanjang'**
  String get orderExtendConfirmAction;

  /// No description provided for @orderShipReferenceMinLength.
  ///
  /// In id, this message translates to:
  /// **'Nomor referensi minimal {min} karakter.'**
  String orderShipReferenceMinLength(int min);

  /// No description provided for @orderShipReferenceHelp.
  ///
  /// In id, this message translates to:
  /// **'Masukkan nomor resi, nomor pelacakan kurir, atau nomor referensi lain yang terkait dengan pesanan ini.'**
  String get orderShipReferenceHelp;

  /// No description provided for @orderShipReferenceLabel.
  ///
  /// In id, this message translates to:
  /// **'Nomor Referensi'**
  String get orderShipReferenceLabel;

  /// No description provided for @orderShipReferenceHint.
  ///
  /// In id, this message translates to:
  /// **'Contoh: ABC12345'**
  String get orderShipReferenceHint;

  /// No description provided for @orderShipNoteLabel.
  ///
  /// In id, this message translates to:
  /// **'Catatan (opsional)'**
  String get orderShipNoteLabel;

  /// No description provided for @orderShipNoteHint.
  ///
  /// In id, this message translates to:
  /// **'Catatan tambahan untuk pembeli'**
  String get orderShipNoteHint;

  /// No description provided for @orderCancelStatusUnknown.
  ///
  /// In id, this message translates to:
  /// **'Status pembatalan belum dapat dipastikan. Periksa detail pesanan.'**
  String get orderCancelStatusUnknown;

  /// No description provided for @orderCancelFailed.
  ///
  /// In id, this message translates to:
  /// **'Gagal membatalkan pesanan. Coba lagi.'**
  String get orderCancelFailed;

  /// No description provided for @orderCancelSuccess.
  ///
  /// In id, this message translates to:
  /// **'Pesanan berhasil dibatalkan'**
  String get orderCancelSuccess;

  /// No description provided for @orderShipReferenceRequired.
  ///
  /// In id, this message translates to:
  /// **'Referensi pengiriman wajib diisi'**
  String get orderShipReferenceRequired;

  /// No description provided for @orderShipStatusUnknown.
  ///
  /// In id, this message translates to:
  /// **'Status pengiriman belum dapat dipastikan. Periksa detail pesanan.'**
  String get orderShipStatusUnknown;

  /// No description provided for @orderShipSuccess.
  ///
  /// In id, this message translates to:
  /// **'Pesanan berhasil dikirim'**
  String get orderShipSuccess;

  /// No description provided for @orderShipInvalidState.
  ///
  /// In id, this message translates to:
  /// **'Pesanan tidak dapat dikirim pada status saat ini.'**
  String get orderShipInvalidState;

  /// No description provided for @orderShipInvalidProof.
  ///
  /// In id, this message translates to:
  /// **'Referensi pengiriman tidak valid.'**
  String get orderShipInvalidProof;

  /// No description provided for @orderShipDeadlineExceeded.
  ///
  /// In id, this message translates to:
  /// **'Batas waktu pengiriman telah lewat.'**
  String get orderShipDeadlineExceeded;

  /// No description provided for @orderShipProofImmutable.
  ///
  /// In id, this message translates to:
  /// **'Bukti pengiriman tidak dapat diubah.'**
  String get orderShipProofImmutable;

  /// No description provided for @orderShipForbidden.
  ///
  /// In id, this message translates to:
  /// **'Hanya penjual yang dapat mengirim pesanan.'**
  String get orderShipForbidden;

  /// No description provided for @orderShipFailed.
  ///
  /// In id, this message translates to:
  /// **'Gagal mengirim pesanan. Coba lagi.'**
  String get orderShipFailed;

  /// No description provided for @orderConfirmStatusUnknown.
  ///
  /// In id, this message translates to:
  /// **'Status penerimaan belum dapat dipastikan. Periksa detail pesanan.'**
  String get orderConfirmStatusUnknown;

  /// No description provided for @orderConfirmSuccess.
  ///
  /// In id, this message translates to:
  /// **'Penerimaan pesanan dikonfirmasi'**
  String get orderConfirmSuccess;

  /// No description provided for @orderConfirmInvalidState.
  ///
  /// In id, this message translates to:
  /// **'Pesanan tidak dapat diterima pada status saat ini.'**
  String get orderConfirmInvalidState;

  /// No description provided for @orderConfirmDisputeActive.
  ///
  /// In id, this message translates to:
  /// **'Pesanan tidak dapat diterima karena ada sengketa aktif.'**
  String get orderConfirmDisputeActive;

  /// No description provided for @orderConfirmInvalidEscrow.
  ///
  /// In id, this message translates to:
  /// **'Pesanan tidak dapat diterima karena status dana tidak valid.'**
  String get orderConfirmInvalidEscrow;

  /// No description provided for @orderConfirmForbidden.
  ///
  /// In id, this message translates to:
  /// **'Hanya pembeli yang dapat mengonfirmasi penerimaan.'**
  String get orderConfirmForbidden;

  /// No description provided for @orderConfirmFailed.
  ///
  /// In id, this message translates to:
  /// **'Gagal mengonfirmasi penerimaan. Coba lagi.'**
  String get orderConfirmFailed;

  /// No description provided for @kycRequiredTitle.
  ///
  /// In id, this message translates to:
  /// **'Verifikasi Identitas Diperlukan'**
  String get kycRequiredTitle;

  /// No description provided for @kycRequiredBuyMessage.
  ///
  /// In id, this message translates to:
  /// **'Demi keamanan transaksi di HiShumi, verifikasi identitas diperlukan saat akumulasi pembelian Anda mencapai Rp1.000.000.\n\nSilakan verifikasi identitas Anda. Setelah disetujui, Anda dapat melanjutkan pembelian.'**
  String get kycRequiredBuyMessage;

  /// No description provided for @kycRequiredBidMessage.
  ///
  /// In id, this message translates to:
  /// **'Demi keamanan lelang di HiShumi, verifikasi identitas diperlukan saat akumulasi pembelian Anda mencapai Rp1.000.000.\n\nSilakan verifikasi identitas Anda. Setelah disetujui, Anda dapat kembali mengikuti lelang.'**
  String get kycRequiredBidMessage;

  /// No description provided for @kycRequiredOpenVerification.
  ///
  /// In id, this message translates to:
  /// **'Buka Verifikasi Identitas'**
  String get kycRequiredOpenVerification;

  /// No description provided for @orderExtendStatusUnknown.
  ///
  /// In id, this message translates to:
  /// **'Status perpanjangan belum dapat dipastikan. Periksa detail pesanan.'**
  String get orderExtendStatusUnknown;

  /// No description provided for @orderExtendFailed.
  ///
  /// In id, this message translates to:
  /// **'Gagal memperpanjang konfirmasi. Coba lagi.'**
  String get orderExtendFailed;

  /// No description provided for @orderExtendSuccess.
  ///
  /// In id, this message translates to:
  /// **'Masa konfirmasi berhasil diperpanjang'**
  String get orderExtendSuccess;

  /// No description provided for @orderRatingInvalidRange.
  ///
  /// In id, this message translates to:
  /// **'Rating harus antara 1-5 bintang.'**
  String get orderRatingInvalidRange;

  /// No description provided for @orderRatingEmailVerification.
  ///
  /// In id, this message translates to:
  /// **'Verifikasi email kamu diperlukan sebelum memberi rating.'**
  String get orderRatingEmailVerification;

  /// No description provided for @orderRatingAlreadyRated.
  ///
  /// In id, this message translates to:
  /// **'Pesanan ini sudah pernah diberi rating.'**
  String get orderRatingAlreadyRated;

  /// No description provided for @orderRatingFailed.
  ///
  /// In id, this message translates to:
  /// **'Gagal mengirim rating. Coba lagi.'**
  String get orderRatingFailed;

  /// No description provided for @orderRatingSuccess.
  ///
  /// In id, this message translates to:
  /// **'Rating berhasil dikirim'**
  String get orderRatingSuccess;

  /// No description provided for @orderPayInvalidStatusTitle.
  ///
  /// In id, this message translates to:
  /// **'Status pesanan tidak valid untuk pembayaran'**
  String get orderPayInvalidStatusTitle;

  /// No description provided for @orderPayInvalidStatusBody.
  ///
  /// In id, this message translates to:
  /// **'Pesanan ini sudah diproses atau dibatalkan.'**
  String get orderPayInvalidStatusBody;

  /// No description provided for @orderPayInvalidTotalTitle.
  ///
  /// In id, this message translates to:
  /// **'Total pembayaran tidak valid'**
  String get orderPayInvalidTotalTitle;

  /// No description provided for @orderPayInvalidTotalBody.
  ///
  /// In id, this message translates to:
  /// **'Mohon hubungi customer service untuk bantuan.'**
  String get orderPayInvalidTotalBody;

  /// No description provided for @orderPayMethodsUnavailableTitle.
  ///
  /// In id, this message translates to:
  /// **'Metode pembayaran tidak tersedia'**
  String get orderPayMethodsUnavailableTitle;

  /// No description provided for @orderPayMethodsUnavailableBody.
  ///
  /// In id, this message translates to:
  /// **'Silakan coba lagi nanti atau hubungi customer service.'**
  String get orderPayMethodsUnavailableBody;

  /// No description provided for @orderPayInProgress.
  ///
  /// In id, this message translates to:
  /// **'Pembayaran sedang diproses. Mohon tunggu sebentar.'**
  String get orderPayInProgress;

  /// No description provided for @orderPayCannotStart.
  ///
  /// In id, this message translates to:
  /// **'Tidak dapat memulai pembayaran. Silakan coba lagi.'**
  String get orderPayCannotStart;

  /// No description provided for @orderPayLinkUnavailable.
  ///
  /// In id, this message translates to:
  /// **'Link pembayaran tidak tersedia. Silakan coba lagi atau cek status pembayaran.'**
  String get orderPayLinkUnavailable;

  /// No description provided for @orderPayCheckStatusAction.
  ///
  /// In id, this message translates to:
  /// **'Cek Status'**
  String get orderPayCheckStatusAction;

  /// No description provided for @orderViewMyOrders.
  ///
  /// In id, this message translates to:
  /// **'Lihat Pesanan Saya'**
  String get orderViewMyOrders;

  /// No description provided for @orderNeedHelp.
  ///
  /// In id, this message translates to:
  /// **'Butuh Bantuan?'**
  String get orderNeedHelp;

  /// No description provided for @orderNeedHelpDescription.
  ///
  /// In id, this message translates to:
  /// **'Pilih cara Anda ingin mendapatkan bantuan untuk pesanan ini.'**
  String get orderNeedHelpDescription;

  /// No description provided for @orderListSellerTitle.
  ///
  /// In id, this message translates to:
  /// **'Pesanan Masuk'**
  String get orderListSellerTitle;

  /// No description provided for @orderListBuyerTitle.
  ///
  /// In id, this message translates to:
  /// **'Pesanan Saya'**
  String get orderListBuyerTitle;

  /// No description provided for @orderTabAll.
  ///
  /// In id, this message translates to:
  /// **'All'**
  String get orderTabAll;

  /// No description provided for @orderTabPending.
  ///
  /// In id, this message translates to:
  /// **'Tertunda'**
  String get orderTabPending;

  /// No description provided for @orderTabPaid.
  ///
  /// In id, this message translates to:
  /// **'Dibayar'**
  String get orderTabPaid;

  /// No description provided for @orderTabShipped.
  ///
  /// In id, this message translates to:
  /// **'Dikirim'**
  String get orderTabShipped;

  /// No description provided for @orderTabCompleted.
  ///
  /// In id, this message translates to:
  /// **'Selesai'**
  String get orderTabCompleted;

  /// No description provided for @orderListLoginRequired.
  ///
  /// In id, this message translates to:
  /// **'Silakan masuk terlebih dahulu'**
  String get orderListLoginRequired;

  /// No description provided for @orderListSeeDetail.
  ///
  /// In id, this message translates to:
  /// **'Lihat detail pesanan'**
  String get orderListSeeDetail;

  /// No description provided for @orderListItemCount.
  ///
  /// In id, this message translates to:
  /// **'{count} barang'**
  String orderListItemCount(int count);

  /// No description provided for @orderListItemCountPlural.
  ///
  /// In id, this message translates to:
  /// **'{count} barang'**
  String orderListItemCountPlural(int count);

  /// No description provided for @orderListTotalPayment.
  ///
  /// In id, this message translates to:
  /// **'Total Pembayaran'**
  String get orderListTotalPayment;

  /// No description provided for @orderListViewDetails.
  ///
  /// In id, this message translates to:
  /// **'Lihat Detail'**
  String get orderListViewDetails;

  /// No description provided for @orderRefundRequestTitle.
  ///
  /// In id, this message translates to:
  /// **'Permintaan Pengembalian'**
  String get orderRefundRequestTitle;

  /// No description provided for @orderRefundReasonLabel.
  ///
  /// In id, this message translates to:
  /// **'Alasan'**
  String get orderRefundReasonLabel;

  /// No description provided for @orderRefundDescriptionLabel.
  ///
  /// In id, this message translates to:
  /// **'Deskripsi'**
  String get orderRefundDescriptionLabel;

  /// No description provided for @orderRefundAmountLabel.
  ///
  /// In id, this message translates to:
  /// **'Jumlah'**
  String get orderRefundAmountLabel;

  /// No description provided for @orderRefundMultiple.
  ///
  /// In id, this message translates to:
  /// **'Ada {count} permintaan pengembalian untuk pesanan ini'**
  String orderRefundMultiple(int count);

  /// No description provided for @orderRefundEscalateAction.
  ///
  /// In id, this message translates to:
  /// **'Ajukan ke Admin (Eskalasi)'**
  String get orderRefundEscalateAction;

  /// No description provided for @orderRefundRejectAction.
  ///
  /// In id, this message translates to:
  /// **'Tolak'**
  String get orderRefundRejectAction;

  /// No description provided for @orderRefundNote.
  ///
  /// In id, this message translates to:
  /// **'Catatan {role}:'**
  String orderRefundNote(String role);

  /// No description provided for @orderRoleAdmin.
  ///
  /// In id, this message translates to:
  /// **'Admin'**
  String get orderRoleAdmin;

  /// No description provided for @refundStatusMessagePendingSellerReview.
  ///
  /// In id, this message translates to:
  /// **'Menunggu respon penjual'**
  String get refundStatusMessagePendingSellerReview;

  /// No description provided for @refundStatusMessageSellerApproved.
  ///
  /// In id, this message translates to:
  /// **'Disetujui oleh penjual'**
  String get refundStatusMessageSellerApproved;

  /// No description provided for @refundStatusMessageSellerRejected.
  ///
  /// In id, this message translates to:
  /// **'Ditolak penjual'**
  String get refundStatusMessageSellerRejected;

  /// No description provided for @refundStatusMessageEscalated.
  ///
  /// In id, this message translates to:
  /// **'Diteruskan ke admin'**
  String get refundStatusMessageEscalated;

  /// No description provided for @refundStatusMessageAdminApproved.
  ///
  /// In id, this message translates to:
  /// **'Disetujui oleh admin'**
  String get refundStatusMessageAdminApproved;

  /// No description provided for @refundStatusMessageRejected.
  ///
  /// In id, this message translates to:
  /// **'Permintaan ditolak penjual'**
  String get refundStatusMessageRejected;

  /// No description provided for @refundStatusMessageRefunded.
  ///
  /// In id, this message translates to:
  /// **'Pengembalian diproses'**
  String get refundStatusMessageRefunded;

  /// No description provided for @orderRefundRequestActionTitle.
  ///
  /// In id, this message translates to:
  /// **'Ajukan Refund'**
  String get orderRefundRequestActionTitle;

  /// No description provided for @orderRefundOrderReference.
  ///
  /// In id, this message translates to:
  /// **'Order #{id}...'**
  String orderRefundOrderReference(String id);

  /// No description provided for @orderRefundSubmitAction.
  ///
  /// In id, this message translates to:
  /// **'Ajukan'**
  String get orderRefundSubmitAction;

  /// No description provided for @orderRefundReasonFieldLabel.
  ///
  /// In id, this message translates to:
  /// **'Alasan Refund'**
  String get orderRefundReasonFieldLabel;

  /// No description provided for @orderRefundAdditionalDescription.
  ///
  /// In id, this message translates to:
  /// **'Deskripsi Tambahan'**
  String get orderRefundAdditionalDescription;

  /// No description provided for @orderRefundDescriptionHint.
  ///
  /// In id, this message translates to:
  /// **'Jelaskan detail masalah Anda...'**
  String get orderRefundDescriptionHint;

  /// No description provided for @orderRefundVideoTitle.
  ///
  /// In id, this message translates to:
  /// **'Video Pembukaan Paket'**
  String get orderRefundVideoTitle;

  /// No description provided for @orderRefundVideoRequiredHint.
  ///
  /// In id, this message translates to:
  /// **'Wajib unggah video unboxing untuk bukti'**
  String get orderRefundVideoRequiredHint;

  /// No description provided for @orderRefundPickVideo.
  ///
  /// In id, this message translates to:
  /// **'Pilih Video'**
  String get orderRefundPickVideo;

  /// No description provided for @orderRefundVideoLabel.
  ///
  /// In id, this message translates to:
  /// **'Video pembukaan paket'**
  String get orderRefundVideoLabel;

  /// No description provided for @orderRemoveVideoSemantic.
  ///
  /// In id, this message translates to:
  /// **'Hapus video'**
  String get orderRemoveVideoSemantic;

  /// No description provided for @orderRefundPhotoEvidenceTitle.
  ///
  /// In id, this message translates to:
  /// **'Foto Bukti'**
  String get orderRefundPhotoEvidenceTitle;

  /// No description provided for @orderOptionalLabel.
  ///
  /// In id, this message translates to:
  /// **'(Opsional)'**
  String get orderOptionalLabel;

  /// No description provided for @orderRefundAddPhoto.
  ///
  /// In id, this message translates to:
  /// **'Tambah Foto'**
  String get orderRefundAddPhoto;

  /// No description provided for @orderRefundPickPhoto.
  ///
  /// In id, this message translates to:
  /// **'Pilih Foto'**
  String get orderRefundPickPhoto;

  /// No description provided for @orderRemovePhotoSemantic.
  ///
  /// In id, this message translates to:
  /// **'Hapus foto'**
  String get orderRemovePhotoSemantic;

  /// No description provided for @orderRefundSubmitFailed.
  ///
  /// In id, this message translates to:
  /// **'Gagal mengirim permintaan refund. Coba lagi.'**
  String get orderRefundSubmitFailed;

  /// No description provided for @orderRefundSubmitSuccess.
  ///
  /// In id, this message translates to:
  /// **'Permintaan refund berhasil dikirim'**
  String get orderRefundSubmitSuccess;

  /// No description provided for @orderRefundRejectedSuccess.
  ///
  /// In id, this message translates to:
  /// **'Refund ditolak'**
  String get orderRefundRejectedSuccess;

  /// No description provided for @orderRefundRejectFailed.
  ///
  /// In id, this message translates to:
  /// **'Gagal menolak refund. Coba lagi.'**
  String get orderRefundRejectFailed;

  /// No description provided for @orderRefundRejectTitle.
  ///
  /// In id, this message translates to:
  /// **'Tolak Refund'**
  String get orderRefundRejectTitle;

  /// No description provided for @orderRefundRejectInfo.
  ///
  /// In id, this message translates to:
  /// **'Pembeli dapat mengajukan sengketa ke admin setelah penolakan.'**
  String get orderRefundRejectInfo;

  /// No description provided for @orderRefundRejectReasonLabel.
  ///
  /// In id, this message translates to:
  /// **'Alasan Penolakan'**
  String get orderRefundRejectReasonLabel;

  /// No description provided for @orderRefundNoteHint.
  ///
  /// In id, this message translates to:
  /// **'Tambahkan catatan...'**
  String get orderRefundNoteHint;

  /// No description provided for @orderRefundRejectReasonHint.
  ///
  /// In id, this message translates to:
  /// **'Jelaskan alasan penolakan...'**
  String get orderRefundRejectReasonHint;

  /// No description provided for @orderDisputeSelectReasonRequired.
  ///
  /// In id, this message translates to:
  /// **'Pilih alasan sengketa'**
  String get orderDisputeSelectReasonRequired;

  /// No description provided for @orderDisputeVideoRequiredSnack.
  ///
  /// In id, this message translates to:
  /// **'Bukti video wajib diunggah untuk mengajukan sengketa'**
  String get orderDisputeVideoRequiredSnack;

  /// No description provided for @orderDisputeSuccess.
  ///
  /// In id, this message translates to:
  /// **'Sengketa berhasil diajukan'**
  String get orderDisputeSuccess;

  /// No description provided for @orderDisputeVideoRequiredBody.
  ///
  /// In id, this message translates to:
  /// **'Bukti video diperlukan untuk mengajukan sengketa.'**
  String get orderDisputeVideoRequiredBody;

  /// No description provided for @orderDisputeWindowExpired.
  ///
  /// In id, this message translates to:
  /// **'Batas waktu pengajuan sengketa telah berakhir.'**
  String get orderDisputeWindowExpired;

  /// No description provided for @orderDisputeAlreadyActive.
  ///
  /// In id, this message translates to:
  /// **'Pesanan ini sudah memiliki sengketa aktif.'**
  String get orderDisputeAlreadyActive;

  /// No description provided for @orderDisputeActiveRefund.
  ///
  /// In id, this message translates to:
  /// **'Pesanan ini memiliki permintaan refund aktif. Tunggu keputusan penjual atau ajukan eskalasi setelah ditolak.'**
  String get orderDisputeActiveRefund;

  /// No description provided for @orderDisputeSubmitFailed.
  ///
  /// In id, this message translates to:
  /// **'Gagal mengajukan sengketa: {error}'**
  String orderDisputeSubmitFailed(String error);

  /// No description provided for @orderDisputeInfo.
  ///
  /// In id, this message translates to:
  /// **'Admin akan meninjau kasus ini secara adil berdasarkan bukti dari kedua pihak.'**
  String get orderDisputeInfo;

  /// No description provided for @orderDisputeReasonLabel.
  ///
  /// In id, this message translates to:
  /// **'Alasan Sengketa'**
  String get orderDisputeReasonLabel;

  /// No description provided for @orderDisputeReasonHint.
  ///
  /// In id, this message translates to:
  /// **'Pilih alasan...'**
  String get orderDisputeReasonHint;

  /// No description provided for @orderDisputeDescriptionLabel.
  ///
  /// In id, this message translates to:
  /// **'Jelaskan Masalah'**
  String get orderDisputeDescriptionLabel;

  /// No description provided for @orderDisputeDescriptionHint.
  ///
  /// In id, this message translates to:
  /// **'Jelaskan secara detail masalah yang Anda alami...'**
  String get orderDisputeDescriptionHint;

  /// No description provided for @orderDisputeVideoTitle.
  ///
  /// In id, this message translates to:
  /// **'Bukti Video (Wajib) *'**
  String get orderDisputeVideoTitle;

  /// No description provided for @orderDisputePickVideo.
  ///
  /// In id, this message translates to:
  /// **'Pilih Video Bukti'**
  String get orderDisputePickVideo;

  /// No description provided for @orderDisputeVideoHint.
  ///
  /// In id, this message translates to:
  /// **'Rekam video unboxing atau bukti masalah (maks. 2 menit)'**
  String get orderDisputeVideoHint;

  /// No description provided for @orderDisputePhotoTitle.
  ///
  /// In id, this message translates to:
  /// **'Foto Bukti (Opsional)'**
  String get orderDisputePhotoTitle;

  /// No description provided for @orderAddPhotoSemantic.
  ///
  /// In id, this message translates to:
  /// **'Tambah foto'**
  String get orderAddPhotoSemantic;

  /// No description provided for @orderDisputeEscrowFreezeInfo.
  ///
  /// In id, this message translates to:
  /// **'Dana akan dibekukan selama proses peninjauan admin.'**
  String get orderDisputeEscrowFreezeInfo;

  /// No description provided for @orderDisputeSubmitAction.
  ///
  /// In id, this message translates to:
  /// **'Ajukan Sengketa'**
  String get orderDisputeSubmitAction;

  /// No description provided for @orderDisputeEscalateSuccess.
  ///
  /// In id, this message translates to:
  /// **'Sengketa berhasil diajukan ke admin'**
  String get orderDisputeEscalateSuccess;

  /// No description provided for @orderDisputeEscalateFailed.
  ///
  /// In id, this message translates to:
  /// **'Gagal mengajukan sengketa. Coba lagi.'**
  String get orderDisputeEscalateFailed;

  /// No description provided for @orderDisputeEscalateTitle.
  ///
  /// In id, this message translates to:
  /// **'Ajukan Sengketa ke Admin'**
  String get orderDisputeEscalateTitle;

  /// No description provided for @orderDisputeEscalateInfo.
  ///
  /// In id, this message translates to:
  /// **'Penjual telah menolak refund Anda. Admin akan meninjau kasus ini secara adil.'**
  String get orderDisputeEscalateInfo;

  /// No description provided for @orderRefundRejectedBecause.
  ///
  /// In id, this message translates to:
  /// **'Ditolak Karena'**
  String get orderRefundRejectedBecause;

  /// No description provided for @orderRefundNoSellerNote.
  ///
  /// In id, this message translates to:
  /// **'Tidak ada catatan dari penjual'**
  String get orderRefundNoSellerNote;

  /// No description provided for @orderDisputeEscalateEscrowFreezeInfo.
  ///
  /// In id, this message translates to:
  /// **'Dana akan dibekukan (escrow freeze) selama proses peninjauan admin.'**
  String get orderDisputeEscalateEscrowFreezeInfo;

  /// No description provided for @orderConfirmationShippedTitle.
  ///
  /// In id, this message translates to:
  /// **'Pesanan Dikirim'**
  String get orderConfirmationShippedTitle;

  /// No description provided for @orderConfirmationShippedBody.
  ///
  /// In id, this message translates to:
  /// **'Pesanan Anda sedang dalam perjalanan'**
  String get orderConfirmationShippedBody;

  /// No description provided for @orderShippedAtLabel.
  ///
  /// In id, this message translates to:
  /// **'Tanggal Dikirim'**
  String get orderShippedAtLabel;

  /// No description provided for @orderConfirmationBuyerReminder.
  ///
  /// In id, this message translates to:
  /// **'Jika barang sudah diterima dan sesuai, tap \"Terima Barang\" untuk menyelesaikan pesanan.'**
  String get orderConfirmationBuyerReminder;

  /// No description provided for @orderShippingReferencePhoneShort.
  ///
  /// In id, this message translates to:
  /// **'No. HP / WA'**
  String get orderShippingReferencePhoneShort;

  /// No description provided for @orderShippingReferenceShort.
  ///
  /// In id, this message translates to:
  /// **'Referensi'**
  String get orderShippingReferenceShort;

  /// No description provided for @orderInspectionWindowEndedTitle.
  ///
  /// In id, this message translates to:
  /// **'Waktu Pemeriksaan Barang Berakhir'**
  String get orderInspectionWindowEndedTitle;

  /// No description provided for @orderInspectionWindowTitle.
  ///
  /// In id, this message translates to:
  /// **'Waktu Pemeriksaan Barang'**
  String get orderInspectionWindowTitle;

  /// No description provided for @orderInspectionWindowBuyerBody.
  ///
  /// In id, this message translates to:
  /// **'Selama masa ini Anda masih bisa menghubungi penjual atau mengajukan bantuan'**
  String get orderInspectionWindowBuyerBody;

  /// No description provided for @orderInspectionWindowSellerBody.
  ///
  /// In id, this message translates to:
  /// **'Proses penjualan akan selesai setelah masa ini berakhir'**
  String get orderInspectionWindowSellerBody;

  /// No description provided for @orderInspectionWindowEnded.
  ///
  /// In id, this message translates to:
  /// **'Masa pemeriksaan telah berakhir'**
  String get orderInspectionWindowEnded;

  /// No description provided for @orderInspectionWindowEndsAt.
  ///
  /// In id, this message translates to:
  /// **'Berakhir: {date}'**
  String orderInspectionWindowEndsAt(String date);

  /// No description provided for @orderInspectionDaysLeft.
  ///
  /// In id, this message translates to:
  /// **'{days} hari lagi'**
  String orderInspectionDaysLeft(int days);

  /// No description provided for @orderInspectionLastDay.
  ///
  /// In id, this message translates to:
  /// **'Hari terakhir'**
  String get orderInspectionLastDay;

  /// No description provided for @orderEvidenceMediaTitle.
  ///
  /// In id, this message translates to:
  /// **'Bukti media'**
  String get orderEvidenceMediaTitle;

  /// No description provided for @sellerLoginRequiredTitle.
  ///
  /// In id, this message translates to:
  /// **'Login Diperlukan'**
  String get sellerLoginRequiredTitle;

  /// No description provided for @sellerLoginRequiredBody.
  ///
  /// In id, this message translates to:
  /// **'Silakan login untuk mengakses dashboard penjual'**
  String get sellerLoginRequiredBody;

  /// No description provided for @sellerProfileRequiredAppBar.
  ///
  /// In id, this message translates to:
  /// **'Profil Seller Diperlukan'**
  String get sellerProfileRequiredAppBar;

  /// No description provided for @sellerProfileRequiredTitle.
  ///
  /// In id, this message translates to:
  /// **'Profil Penjual Diperlukan'**
  String get sellerProfileRequiredTitle;

  /// No description provided for @sellerProfileRequiredBody.
  ///
  /// In id, this message translates to:
  /// **'Anda perlu membuat profil penjual untuk mulai berjualan di HiShumi.'**
  String get sellerProfileRequiredBody;

  /// No description provided for @sellerSetupStepsTitle.
  ///
  /// In id, this message translates to:
  /// **'Langkah-langkah:'**
  String get sellerSetupStepsTitle;

  /// No description provided for @sellerSetupStepPackage.
  ///
  /// In id, this message translates to:
  /// **'Pilih paket penjual (Gratis/Berbayar)'**
  String get sellerSetupStepPackage;

  /// No description provided for @sellerSetupStepFarm.
  ///
  /// In id, this message translates to:
  /// **'Lengkapi info farm & alamat'**
  String get sellerSetupStepFarm;

  /// No description provided for @sellerSetupStepVerification.
  ///
  /// In id, this message translates to:
  /// **'Verifikasi KTP (untuk penarikan dana)'**
  String get sellerSetupStepVerification;

  /// No description provided for @sellerStatusLoadingTitle.
  ///
  /// In id, this message translates to:
  /// **'Memuat status seller...'**
  String get sellerStatusLoadingTitle;

  /// No description provided for @sellerStatusLoadingBody.
  ///
  /// In id, this message translates to:
  /// **'Menunggu identitas dan kapabilitas dari backend.'**
  String get sellerStatusLoadingBody;

  /// No description provided for @sellerSubscriptionExpiredTitle.
  ///
  /// In id, this message translates to:
  /// **'Langganan Kedaluwarsa'**
  String get sellerSubscriptionExpiredTitle;

  /// No description provided for @sellerSubscriptionExpiredBody.
  ///
  /// In id, this message translates to:
  /// **'Langganan Anda telah berakhir. Perbarui untuk memulihkan akses pasar.'**
  String get sellerSubscriptionExpiredBody;

  /// No description provided for @sellerBuyerMessagesTitle.
  ///
  /// In id, this message translates to:
  /// **'Pesan Pembeli'**
  String get sellerBuyerMessagesTitle;

  /// No description provided for @sellerChatIdle.
  ///
  /// In id, this message translates to:
  /// **'Balas pesan pembeli untuk tingkatkan penjualan'**
  String get sellerChatIdle;

  /// No description provided for @sellerChatOne.
  ///
  /// In id, this message translates to:
  /// **'1 pesan belum dibaca'**
  String get sellerChatOne;

  /// No description provided for @sellerChatFew.
  ///
  /// In id, this message translates to:
  /// **'{count} pesan belum dibaca'**
  String sellerChatFew(int count);

  /// No description provided for @sellerChatMany.
  ///
  /// In id, this message translates to:
  /// **'{count} pesan menunggu balasan'**
  String sellerChatMany(int count);

  /// No description provided for @sellerOrderStatsTitle.
  ///
  /// In id, this message translates to:
  /// **'Statistik Pesanan'**
  String get sellerOrderStatsTitle;

  /// No description provided for @sellerStatNeedsAction.
  ///
  /// In id, this message translates to:
  /// **'Perlu Tindakan'**
  String get sellerStatNeedsAction;

  /// No description provided for @sellerStatProcessing.
  ///
  /// In id, this message translates to:
  /// **'Diproses'**
  String get sellerStatProcessing;

  /// No description provided for @sellerStatShipped.
  ///
  /// In id, this message translates to:
  /// **'Dikirim'**
  String get sellerStatShipped;

  /// No description provided for @sellerStatCompleted.
  ///
  /// In id, this message translates to:
  /// **'Selesai'**
  String get sellerStatCompleted;

  /// No description provided for @sellerStatsEmptyTitle.
  ///
  /// In id, this message translates to:
  /// **'Belum Ada Pesanan'**
  String get sellerStatsEmptyTitle;

  /// No description provided for @sellerStatsEmptyBody.
  ///
  /// In id, this message translates to:
  /// **'Pesanan masuk akan muncul di sini'**
  String get sellerStatsEmptyBody;

  /// No description provided for @sellerQuickActionsTitle.
  ///
  /// In id, this message translates to:
  /// **'Aksi Cepat'**
  String get sellerQuickActionsTitle;

  /// No description provided for @sellerQuickIncomingOrders.
  ///
  /// In id, this message translates to:
  /// **'Pesanan Masuk'**
  String get sellerQuickIncomingOrders;

  /// No description provided for @sellerQuickForSales.
  ///
  /// In id, this message translates to:
  /// **'For Sale Saya'**
  String get sellerQuickForSales;

  /// No description provided for @sellerQuickShipping.
  ///
  /// In id, this message translates to:
  /// **'Atur Pengiriman'**
  String get sellerQuickShipping;

  /// No description provided for @sellerQuickPromotions.
  ///
  /// In id, this message translates to:
  /// **'Kelola Promosi'**
  String get sellerQuickPromotions;

  /// No description provided for @sellerQuickEarnings.
  ///
  /// In id, this message translates to:
  /// **'Pendapatan'**
  String get sellerQuickEarnings;

  /// No description provided for @sellerQuickAuctions.
  ///
  /// In id, this message translates to:
  /// **'Lelang Saya'**
  String get sellerQuickAuctions;

  /// No description provided for @sellerQuickAnalytics.
  ///
  /// In id, this message translates to:
  /// **'Analitik'**
  String get sellerQuickAnalytics;

  /// No description provided for @sellerQuickPerformance.
  ///
  /// In id, this message translates to:
  /// **'Performa'**
  String get sellerQuickPerformance;

  /// No description provided for @sellerHelpTitle.
  ///
  /// In id, this message translates to:
  /// **'Bantuan & Support Penjual'**
  String get sellerHelpTitle;

  /// No description provided for @sellerHelpBody.
  ///
  /// In id, this message translates to:
  /// **'Pusat bantuan dan kontak tim kami'**
  String get sellerHelpBody;

  /// No description provided for @sellerRecentOrdersTitle.
  ///
  /// In id, this message translates to:
  /// **'Pesanan Terbaru'**
  String get sellerRecentOrdersTitle;

  /// No description provided for @sellerSeeAll.
  ///
  /// In id, this message translates to:
  /// **'Lihat Semua'**
  String get sellerSeeAll;

  /// No description provided for @sellerRecentEmptyTitle.
  ///
  /// In id, this message translates to:
  /// **'Belum ada pesanan'**
  String get sellerRecentEmptyTitle;

  /// No description provided for @sellerRecentEmptyBody.
  ///
  /// In id, this message translates to:
  /// **'Pesanan terbaru akan muncul di sini setelah ada pembelian.'**
  String get sellerRecentEmptyBody;

  /// No description provided for @sellerRecentErrorTitle.
  ///
  /// In id, this message translates to:
  /// **'Gagal memuat pesanan terbaru'**
  String get sellerRecentErrorTitle;

  /// No description provided for @sellerOrderStatusPending.
  ///
  /// In id, this message translates to:
  /// **'Tertunda'**
  String get sellerOrderStatusPending;

  /// No description provided for @sellerOrderStatusCancelled.
  ///
  /// In id, this message translates to:
  /// **'Batal'**
  String get sellerOrderStatusCancelled;

  /// No description provided for @sellerOrderStatusDispute.
  ///
  /// In id, this message translates to:
  /// **'Sengketa'**
  String get sellerOrderStatusDispute;

  /// No description provided for @sellerOrderStatusPartiallyRefunded.
  ///
  /// In id, this message translates to:
  /// **'Refund Sebagian'**
  String get sellerOrderStatusPartiallyRefunded;

  /// No description provided for @sellerQueuePendingOrders.
  ///
  /// In id, this message translates to:
  /// **'{count} pesanan menunggu diproses'**
  String sellerQueuePendingOrders(int count);

  /// No description provided for @sellerQueuePaidOrders.
  ///
  /// In id, this message translates to:
  /// **'{count} pesanan sudah dibayar — siap dikirim'**
  String sellerQueuePaidOrders(int count);

  /// No description provided for @sellerQueueDisputes.
  ///
  /// In id, this message translates to:
  /// **'{count} dispute menunggu penanganan'**
  String sellerQueueDisputes(int count);

  /// No description provided for @sellerQueueVerification.
  ///
  /// In id, this message translates to:
  /// **'Verifikasi seller menunggu tindakan'**
  String get sellerQueueVerification;

  /// No description provided for @sellerQueueCompleteAddress.
  ///
  /// In id, this message translates to:
  /// **'Lengkapi alamat pengirim'**
  String get sellerQueueCompleteAddress;

  /// No description provided for @sellerQueueShippingOption.
  ///
  /// In id, this message translates to:
  /// **'Atur opsi pengiriman toko'**
  String get sellerQueueShippingOption;

  /// No description provided for @sellerQueueSubscriptionExpiringTitle.
  ///
  /// In id, this message translates to:
  /// **'Subscription Segera Berakhir'**
  String get sellerQueueSubscriptionExpiringTitle;

  /// No description provided for @sellerQueueSubscriptionExpiringBody.
  ///
  /// In id, this message translates to:
  /// **'Berakhir dalam {days} hari'**
  String sellerQueueSubscriptionExpiringBody(int days);

  /// No description provided for @sellerQueueEmptyTitle.
  ///
  /// In id, this message translates to:
  /// **'Operasional toko siap'**
  String get sellerQueueEmptyTitle;

  /// No description provided for @sellerQueueEmptyBody.
  ///
  /// In id, this message translates to:
  /// **'Tidak ada tindakan yang menunggu saat ini.'**
  String get sellerQueueEmptyBody;

  /// No description provided for @sellerQueueTitle.
  ///
  /// In id, this message translates to:
  /// **'Antrian Tindakan Operasional'**
  String get sellerQueueTitle;

  /// No description provided for @sellerPendingPaymentTitle.
  ///
  /// In id, this message translates to:
  /// **'Memproses pembayaran'**
  String get sellerPendingPaymentTitle;

  /// No description provided for @sellerPendingPaymentTimedOut.
  ///
  /// In id, this message translates to:
  /// **'Pembayaran masih diproses. Anda bisa menutup dialog ini dan memeriksa lagi nanti.'**
  String get sellerPendingPaymentTimedOut;

  /// No description provided for @sellerPendingPaymentBody.
  ///
  /// In id, this message translates to:
  /// **'Kami menunggu konfirmasi pembayaran dan aktivasi seller Anda.'**
  String get sellerPendingPaymentBody;

  /// No description provided for @sellerEarningsNotAuthenticated.
  ///
  /// In id, this message translates to:
  /// **'Pengguna belum masuk'**
  String get sellerEarningsNotAuthenticated;

  /// No description provided for @sellerEarningsTitle.
  ///
  /// In id, this message translates to:
  /// **'Penghasilan'**
  String get sellerEarningsTitle;

  /// No description provided for @sellerHelpTooltip.
  ///
  /// In id, this message translates to:
  /// **'Bantuan'**
  String get sellerHelpTooltip;

  /// No description provided for @sellerEarningsLoadFailed.
  ///
  /// In id, this message translates to:
  /// **'Gagal memuat penghasilan: {error}'**
  String sellerEarningsLoadFailed(String error);

  /// No description provided for @sellerBalanceAvailableTitle.
  ///
  /// In id, this message translates to:
  /// **'Saldo Tersedia'**
  String get sellerBalanceAvailableTitle;

  /// No description provided for @sellerBalanceAvailableSubtitle.
  ///
  /// In id, this message translates to:
  /// **'Siap ditarik'**
  String get sellerBalanceAvailableSubtitle;

  /// No description provided for @sellerLifetimeEarningsTitle.
  ///
  /// In id, this message translates to:
  /// **'Total Penghasilan'**
  String get sellerLifetimeEarningsTitle;

  /// No description provided for @sellerLifetimeEarningsSubtitle.
  ///
  /// In id, this message translates to:
  /// **'Akumulasi sepanjang waktu'**
  String get sellerLifetimeEarningsSubtitle;

  /// No description provided for @sellerTotalWithdrawnTitle.
  ///
  /// In id, this message translates to:
  /// **'Total Penarikan'**
  String get sellerTotalWithdrawnTitle;

  /// No description provided for @sellerTotalWithdrawnSubtitle.
  ///
  /// In id, this message translates to:
  /// **'Berhasil ditarik'**
  String get sellerTotalWithdrawnSubtitle;

  /// No description provided for @sellerBankAccountCardTitle.
  ///
  /// In id, this message translates to:
  /// **'Rekening Bank untuk Pencairan'**
  String get sellerBankAccountCardTitle;

  /// No description provided for @sellerBankAccountCardBody.
  ///
  /// In id, this message translates to:
  /// **'Tambah atau kelola rekening bank untuk menerima pencairan'**
  String get sellerBankAccountCardBody;

  /// No description provided for @sellerWithdrawAction.
  ///
  /// In id, this message translates to:
  /// **'Tarik Dana'**
  String get sellerWithdrawAction;

  /// No description provided for @sellerMinWithdrawInfo.
  ///
  /// In id, this message translates to:
  /// **'Minimum penarikan {minimum}. Biaya penarikan {fee} dipotong dari jumlah yang diminta.'**
  String sellerMinWithdrawInfo(String minimum, String fee);

  /// No description provided for @sellerEarningsErrorTitle.
  ///
  /// In id, this message translates to:
  /// **'Gagal Memuat Penghasilan'**
  String get sellerEarningsErrorTitle;

  /// No description provided for @sellerWithdrawRequested.
  ///
  /// In id, this message translates to:
  /// **'Permintaan pencairan dikirim. Menunggu verifikasi admin (1-3 hari kerja).'**
  String get sellerWithdrawRequested;

  /// No description provided for @sellerWithdrawalHistoryTitle.
  ///
  /// In id, this message translates to:
  /// **'Riwayat Penarikan'**
  String get sellerWithdrawalHistoryTitle;

  /// No description provided for @refreshAction.
  ///
  /// In id, this message translates to:
  /// **'Muat Ulang'**
  String get refreshAction;

  /// No description provided for @sellerWithdrawalEmpty.
  ///
  /// In id, this message translates to:
  /// **'Belum ada riwayat penarikan'**
  String get sellerWithdrawalEmpty;

  /// No description provided for @sellerWithdrawalHistoryFailed.
  ///
  /// In id, this message translates to:
  /// **'Gagal memuat riwayat penarikan'**
  String get sellerWithdrawalHistoryFailed;

  /// Seller Earnings page section: credited ledger earnings per order
  ///
  /// In id, this message translates to:
  /// **'Riwayat Penghasilan'**
  String get sellerEarningsHistoryTitle;

  /// Empty state for the credited earnings history section
  ///
  /// In id, this message translates to:
  /// **'Belum ada pendapatan yang dikreditkan'**
  String get sellerEarningsHistoryEmpty;

  /// Error state for the credited earnings history section
  ///
  /// In id, this message translates to:
  /// **'Gagal memuat riwayat penghasilan'**
  String get sellerEarningsHistoryLoadFailed;

  /// Loads the next page of credited earnings
  ///
  /// In id, this message translates to:
  /// **'Muat lebih banyak'**
  String get sellerEarningsHistoryLoadMore;

  /// Earnings history: For Sale transaction type
  ///
  /// In id, this message translates to:
  /// **'For Sale'**
  String get sellerEarningSourceForSale;

  /// Earnings history: Auction transaction type
  ///
  /// In id, this message translates to:
  /// **'Lelang'**
  String get sellerEarningSourceAuction;

  /// Financial status: escrow released to seller payable
  ///
  /// In id, this message translates to:
  /// **'Dana diteruskan'**
  String get sellerEarningStatusReleased;

  /// Financial status: earnings include a partial/refund adjustment
  ///
  /// In id, this message translates to:
  /// **'Disesuaikan dengan refund'**
  String get sellerEarningStatusRefundAdjusted;

  /// Financial status: earnings were reversed by refund
  ///
  /// In id, this message translates to:
  /// **'Dana dikembalikan'**
  String get sellerEarningStatusRefunded;

  /// Per-order earning breakdown sheet title
  ///
  /// In id, this message translates to:
  /// **'Rincian Pendapatan'**
  String get sellerEarningDetailTitle;

  /// Partial refund disclaimer on the earning detail sheet
  ///
  /// In id, this message translates to:
  /// **'Pesanan direfund sebagian. Pendapatan mengikuti pencatatan refund yang tercatat di ledger; pendapatan bersih adalah angka yang dilepas ke saldo penjual.'**
  String get sellerEarningDetailRefundAdjustedNote;

  /// Refunded order disclaimer on the earning detail sheet
  ///
  /// In id, this message translates to:
  /// **'Pesanan telah direfund. Pendapatan yang sudah dikreditkan dibalik sehingga tidak lagi menjadi pendapatan.'**
  String get sellerEarningDetailRefundedNote;

  /// No description provided for @withdrawalStatusRequested.
  ///
  /// In id, this message translates to:
  /// **'Diajukan'**
  String get withdrawalStatusRequested;

  /// No description provided for @withdrawalStatusProcessing.
  ///
  /// In id, this message translates to:
  /// **'Diproses'**
  String get withdrawalStatusProcessing;

  /// No description provided for @withdrawalStatusSubmitted.
  ///
  /// In id, this message translates to:
  /// **'Disubmit'**
  String get withdrawalStatusSubmitted;

  /// No description provided for @withdrawalStatusSettling.
  ///
  /// In id, this message translates to:
  /// **'Penyelesaian'**
  String get withdrawalStatusSettling;

  /// No description provided for @withdrawalStatusSettled.
  ///
  /// In id, this message translates to:
  /// **'Selesai'**
  String get withdrawalStatusSettled;

  /// No description provided for @withdrawalStatusFailed.
  ///
  /// In id, this message translates to:
  /// **'Gagal'**
  String get withdrawalStatusFailed;

  /// No description provided for @withdrawalStatusFailedRetryable.
  ///
  /// In id, this message translates to:
  /// **'Gagal (Coba Lagi)'**
  String get withdrawalStatusFailedRetryable;

  /// No description provided for @withdrawalStatusFailedFinal.
  ///
  /// In id, this message translates to:
  /// **'Gagal Permanen'**
  String get withdrawalStatusFailedFinal;

  /// No description provided for @withdrawalStatusPilotBlocked.
  ///
  /// In id, this message translates to:
  /// **'Ditahan'**
  String get withdrawalStatusPilotBlocked;

  /// No description provided for @withdrawalStatusUnknown.
  ///
  /// In id, this message translates to:
  /// **'Tidak diketahui'**
  String get withdrawalStatusUnknown;

  /// No description provided for @sellerEarningsInfoTitle.
  ///
  /// In id, this message translates to:
  /// **'Tentang Penghasilan & Penarikan'**
  String get sellerEarningsInfoTitle;

  /// No description provided for @sellerBalanceAvailableInfo.
  ///
  /// In id, this message translates to:
  /// **'Dana yang sudah jatuh tempo dan siap ditarik.'**
  String get sellerBalanceAvailableInfo;

  /// No description provided for @sellerWithdrawalInfoTitle.
  ///
  /// In id, this message translates to:
  /// **'Penarikan'**
  String get sellerWithdrawalInfoTitle;

  /// No description provided for @sellerWithdrawalInfoBody.
  ///
  /// In id, this message translates to:
  /// **'Minimum penarikan {amount}.{fee}'**
  String sellerWithdrawalInfoBody(String amount, String fee);

  /// No description provided for @sellerWithdrawalFeeCopy.
  ///
  /// In id, this message translates to:
  /// **' Biaya penarikan {fee} dipotong dari jumlah yang diminta.'**
  String sellerWithdrawalFeeCopy(String fee);

  /// No description provided for @sellerWithdrawalHelpTitle.
  ///
  /// In id, this message translates to:
  /// **'Bantuan Penarikan'**
  String get sellerWithdrawalHelpTitle;

  /// No description provided for @sellerWithdrawalHelpBody.
  ///
  /// In id, this message translates to:
  /// **'Cara menarik dana, solusi masalah pencairan, dan info batas minimum.'**
  String get sellerWithdrawalHelpBody;

  /// No description provided for @sellerWithdrawalGuideAction.
  ///
  /// In id, this message translates to:
  /// **'Panduan Penarikan'**
  String get sellerWithdrawalGuideAction;

  /// No description provided for @sellerWithdrawMinimumError.
  ///
  /// In id, this message translates to:
  /// **'Minimum Rp {amount}'**
  String sellerWithdrawMinimumError(String amount);

  /// No description provided for @sellerWithdrawExceedsBalance.
  ///
  /// In id, this message translates to:
  /// **'Melebihi saldo tersedia'**
  String get sellerWithdrawExceedsBalance;

  /// No description provided for @sellerWithdrawMaximumError.
  ///
  /// In id, this message translates to:
  /// **'Maksimum Rp {amount}'**
  String sellerWithdrawMaximumError(String amount);

  /// No description provided for @sellerWithdrawDialogTitle.
  ///
  /// In id, this message translates to:
  /// **'Tarik Dana'**
  String get sellerWithdrawDialogTitle;

  /// No description provided for @sellerWithdrawAvailableLabel.
  ///
  /// In id, this message translates to:
  /// **'Saldo Tersedia'**
  String get sellerWithdrawAvailableLabel;

  /// No description provided for @sellerWithdrawAmountTitle.
  ///
  /// In id, this message translates to:
  /// **'Jumlah Penarikan'**
  String get sellerWithdrawAmountTitle;

  /// No description provided for @sellerWithdrawAmountLabel.
  ///
  /// In id, this message translates to:
  /// **'Amount'**
  String get sellerWithdrawAmountLabel;

  /// No description provided for @sellerClearAmountSemantic.
  ///
  /// In id, this message translates to:
  /// **'Bersihkan'**
  String get sellerClearAmountSemantic;

  /// No description provided for @sellerWithdrawSummaryAmount.
  ///
  /// In id, this message translates to:
  /// **'Jumlah withdrawal'**
  String get sellerWithdrawSummaryAmount;

  /// No description provided for @sellerWithdrawSummaryFee.
  ///
  /// In id, this message translates to:
  /// **'Biaya penarikan'**
  String get sellerWithdrawSummaryFee;

  /// No description provided for @sellerWithdrawSummaryNet.
  ///
  /// In id, this message translates to:
  /// **'Jumlah diterima'**
  String get sellerWithdrawSummaryNet;

  /// No description provided for @sellerWithdrawSummaryDebit.
  ///
  /// In id, this message translates to:
  /// **'Total dipotong dari saldo'**
  String get sellerWithdrawSummaryDebit;

  /// No description provided for @sellerWithdrawFeeNotice.
  ///
  /// In id, this message translates to:
  /// **'Biaya penarikan {fee} dikenakan setiap penarikan.'**
  String sellerWithdrawFeeNotice(String fee);

  /// No description provided for @sellerPayoutInfoTitle.
  ///
  /// In id, this message translates to:
  /// **'Pencairan Dana'**
  String get sellerPayoutInfoTitle;

  /// No description provided for @sellerPayoutInfoBody.
  ///
  /// In id, this message translates to:
  /// **'Permintaan pencairan akan diproses secara manual. Dana akan ditransfer ke rekening terdaftar dalam 1-3 hari kerja setelah disetujui.'**
  String get sellerPayoutInfoBody;

  /// No description provided for @sellerWithdrawMinimumInfo.
  ///
  /// In id, this message translates to:
  /// **'Minimum pencairan: Rp {amount}'**
  String sellerWithdrawMinimumInfo(String amount);

  /// No description provided for @sellerWithdrawProcessing.
  ///
  /// In id, this message translates to:
  /// **'Memproses penarikan...'**
  String get sellerWithdrawProcessing;

  /// No description provided for @sellerWithdrawSuccess.
  ///
  /// In id, this message translates to:
  /// **'Permintaan pencairan berhasil dikirim. Menunggu proses verifikasi.'**
  String get sellerWithdrawSuccess;

  /// No description provided for @sellerWithdrawSubmit.
  ///
  /// In id, this message translates to:
  /// **'Withdraw'**
  String get sellerWithdrawSubmit;

  /// No description provided for @sellerWithdrawAllAmount.
  ///
  /// In id, this message translates to:
  /// **'All'**
  String get sellerWithdrawAllAmount;

  /// No description provided for @verificationTitleApproved.
  ///
  /// In id, this message translates to:
  /// **'Verifikasi Disetujui'**
  String get verificationTitleApproved;

  /// No description provided for @verificationTitleRequired.
  ///
  /// In id, this message translates to:
  /// **'Verifikasi Diperlukan'**
  String get verificationTitleRequired;

  /// No description provided for @verificationTitlePending.
  ///
  /// In id, this message translates to:
  /// **'Verifikasi Sedang Ditinjau'**
  String get verificationTitlePending;

  /// No description provided for @verificationTitleResubmit.
  ///
  /// In id, this message translates to:
  /// **'Perlu Pengajuan Ulang'**
  String get verificationTitleResubmit;

  /// No description provided for @verificationTitleRejected.
  ///
  /// In id, this message translates to:
  /// **'Verifikasi Ditolak'**
  String get verificationTitleRejected;

  /// No description provided for @verificationTitleSuspended.
  ///
  /// In id, this message translates to:
  /// **'Verifikasi Ditangguhkan'**
  String get verificationTitleSuspended;

  /// No description provided for @verificationTitleRevoked.
  ///
  /// In id, this message translates to:
  /// **'Verifikasi Dicabut'**
  String get verificationTitleRevoked;

  /// No description provided for @verificationTitleInvestigation.
  ///
  /// In id, this message translates to:
  /// **'Verifikasi Dalam Investigasi'**
  String get verificationTitleInvestigation;

  /// No description provided for @verificationMessageApproved.
  ///
  /// In id, this message translates to:
  /// **'Identitas Anda telah diverifikasi.'**
  String get verificationMessageApproved;

  /// No description provided for @verificationMessageRequired.
  ///
  /// In id, this message translates to:
  /// **'Verifikasi identitas diperlukan sebelum Anda dapat menarik dana atau melakukan tindakan yang memerlukan verifikasi.'**
  String get verificationMessageRequired;

  /// No description provided for @verificationMessagePending.
  ///
  /// In id, this message translates to:
  /// **'Dokumen verifikasi Anda sedang ditinjau. Penarikan dana akan tersedia setelah status disetujui.'**
  String get verificationMessagePending;

  /// No description provided for @verificationMessageResubmit.
  ///
  /// In id, this message translates to:
  /// **'Admin meminta penyesuaian dokumen. Mohon periksa dan ajukan kembali.'**
  String get verificationMessageResubmit;

  /// No description provided for @verificationMessageRejected.
  ///
  /// In id, this message translates to:
  /// **'Dokumen verifikasi Anda ditolak. Mohon periksa dan ajukan kembali.'**
  String get verificationMessageRejected;

  /// No description provided for @verificationMessageSuspended.
  ///
  /// In id, this message translates to:
  /// **'Verifikasi identitas Anda ditangguhkan oleh admin. Penarikan dana tidak tersedia.'**
  String get verificationMessageSuspended;

  /// No description provided for @verificationMessageRevoked.
  ///
  /// In id, this message translates to:
  /// **'Verifikasi identitas Anda telah dicabut secara permanen. Penarikan dana tidak tersedia.'**
  String get verificationMessageRevoked;

  /// No description provided for @verificationMessageInvestigation.
  ///
  /// In id, this message translates to:
  /// **'Akun Anda sedang dalam proses investigasi.'**
  String get verificationMessageInvestigation;

  /// No description provided for @verificationNoticeApproved.
  ///
  /// In id, this message translates to:
  /// **'Verifikasi identitas Anda sudah aktif. Anda dapat melanjutkan penarikan dana.'**
  String get verificationNoticeApproved;

  /// No description provided for @verificationNoticeRequired.
  ///
  /// In id, this message translates to:
  /// **'Siapkan KTP dan foto selfie untuk verifikasi'**
  String get verificationNoticeRequired;

  /// No description provided for @verificationNoticePending.
  ///
  /// In id, this message translates to:
  /// **'Status saat ini: menunggu review admin.'**
  String get verificationNoticePending;

  /// No description provided for @verificationNoticeResubmit.
  ///
  /// In id, this message translates to:
  /// **'Ajukan ulang dokumen yang diminta admin.'**
  String get verificationNoticeResubmit;

  /// No description provided for @verificationNoticeRejected.
  ///
  /// In id, this message translates to:
  /// **'Periksa dokumen lalu ajukan verifikasi kembali.'**
  String get verificationNoticeRejected;

  /// No description provided for @verificationNoticeContactSupport.
  ///
  /// In id, this message translates to:
  /// **'Hubungi dukungan untuk informasi lebih lanjut.'**
  String get verificationNoticeContactSupport;

  /// No description provided for @verificationNoticeInvestigation.
  ///
  /// In id, this message translates to:
  /// **'Verifikasi sedang ditinjau. Penarikan dana sementara tidak tersedia.'**
  String get verificationNoticeInvestigation;

  /// No description provided for @verificationActionVerify.
  ///
  /// In id, this message translates to:
  /// **'Verifikasi Sekarang'**
  String get verificationActionVerify;

  /// No description provided for @verificationActionResubmit.
  ///
  /// In id, this message translates to:
  /// **'Ajukan Ulang'**
  String get verificationActionResubmit;

  /// No description provided for @verificationActionViewStatus.
  ///
  /// In id, this message translates to:
  /// **'Lihat Status'**
  String get verificationActionViewStatus;

  /// No description provided for @verificationLater.
  ///
  /// In id, this message translates to:
  /// **'Nanti'**
  String get verificationLater;

  /// No description provided for @verificationCheckingTitle.
  ///
  /// In id, this message translates to:
  /// **'Memeriksa Verifikasi'**
  String get verificationCheckingTitle;

  /// No description provided for @verificationCheckingBody.
  ///
  /// In id, this message translates to:
  /// **'Sedang memeriksa status verifikasi Anda. Mohon tunggu.'**
  String get verificationCheckingBody;

  /// No description provided for @verificationCheckFailedTitle.
  ///
  /// In id, this message translates to:
  /// **'Verifikasi Belum Dapat Diperiksa'**
  String get verificationCheckFailedTitle;

  /// No description provided for @verificationCheckFailedBody.
  ///
  /// In id, this message translates to:
  /// **'Status verifikasi belum dapat dimuat. Periksa koneksi Anda lalu coba lagi.'**
  String get verificationCheckFailedBody;

  /// No description provided for @verificationAppBarTitle.
  ///
  /// In id, this message translates to:
  /// **'Verifikasi Identitas'**
  String get verificationAppBarTitle;

  /// No description provided for @verificationLoginRequiredBody.
  ///
  /// In id, this message translates to:
  /// **'Silakan login untuk verifikasi identitas'**
  String get verificationLoginRequiredBody;

  /// No description provided for @verificationBadgeApproved.
  ///
  /// In id, this message translates to:
  /// **'Terverifikasi'**
  String get verificationBadgeApproved;

  /// No description provided for @verificationBannerApproved.
  ///
  /// In id, this message translates to:
  /// **'Identitas Anda telah diverifikasi. Anda dapat melakukan penarikan dana.'**
  String get verificationBannerApproved;

  /// No description provided for @verificationBadgePending.
  ///
  /// In id, this message translates to:
  /// **'Menunggu Verifikasi'**
  String get verificationBadgePending;

  /// No description provided for @verificationBannerPending.
  ///
  /// In id, this message translates to:
  /// **'Dokumen Anda sedang ditinjau oleh tim kami. Proses ini biasanya memakan waktu 1-2 hari kerja.'**
  String get verificationBannerPending;

  /// No description provided for @verificationBannerResubmit.
  ///
  /// In id, this message translates to:
  /// **'Admin meminta penyesuaian dokumen. Periksa catatan dan ajukan kembali.'**
  String get verificationBannerResubmit;

  /// No description provided for @verificationBannerRejected.
  ///
  /// In id, this message translates to:
  /// **'Mohon periksa dokumen Anda dan ajukan kembali. Pastikan dokumen terbaca dengan jelas.'**
  String get verificationBannerRejected;

  /// No description provided for @verificationBadgeInvestigation.
  ///
  /// In id, this message translates to:
  /// **'Dalam Investigasi'**
  String get verificationBadgeInvestigation;

  /// No description provided for @verificationBannerInvestigation.
  ///
  /// In id, this message translates to:
  /// **'Verifikasi identitas Anda sedang dalam proses investigasi. Penarikan dana ditangguhkan sementara.'**
  String get verificationBannerInvestigation;

  /// No description provided for @verificationBannerSuspended.
  ///
  /// In id, this message translates to:
  /// **'Verifikasi identitas Anda ditangguhkan oleh admin. Penarikan dana tidak tersedia. Hubungi dukungan untuk informasi lebih lanjut.'**
  String get verificationBannerSuspended;

  /// No description provided for @verificationBannerRevoked.
  ///
  /// In id, this message translates to:
  /// **'Verifikasi identitas Anda telah dicabut secara permanen. Hubungi dukungan untuk informasi lebih lanjut.'**
  String get verificationBannerRevoked;

  /// No description provided for @verificationBadgeNotSubmitted.
  ///
  /// In id, this message translates to:
  /// **'Belum Diverifikasi'**
  String get verificationBadgeNotSubmitted;

  /// No description provided for @verificationBannerNotSubmitted.
  ///
  /// In id, this message translates to:
  /// **'Verifikasi identitas diperlukan untuk penarikan dana dan tindakan tertentu.'**
  String get verificationBannerNotSubmitted;

  /// No description provided for @verificationRejectionReason.
  ///
  /// In id, this message translates to:
  /// **'Alasan: {reason}'**
  String verificationRejectionReason(String reason);

  /// No description provided for @verificationGetHelp.
  ///
  /// In id, this message translates to:
  /// **'Dapatkan Bantuan'**
  String get verificationGetHelp;

  /// No description provided for @verificationUnavailableTitle.
  ///
  /// In id, this message translates to:
  /// **'Status Verifikasi Belum Tersedia'**
  String get verificationUnavailableTitle;

  /// No description provided for @verificationCheckingStatusTitle.
  ///
  /// In id, this message translates to:
  /// **'Memeriksa Status Verifikasi'**
  String get verificationCheckingStatusTitle;

  /// No description provided for @verificationCheckingStatusBody.
  ///
  /// In id, this message translates to:
  /// **'Sedang memeriksa status verifikasi Anda.'**
  String get verificationCheckingStatusBody;

  /// No description provided for @verificationRequiredDocsTitle.
  ///
  /// In id, this message translates to:
  /// **'Dokumen yang Diperlukan'**
  String get verificationRequiredDocsTitle;

  /// No description provided for @verificationKtpPhoto.
  ///
  /// In id, this message translates to:
  /// **'Foto KTP'**
  String get verificationKtpPhoto;

  /// No description provided for @verificationKtpHint.
  ///
  /// In id, this message translates to:
  /// **'Pastikan semua informasi terbaca jelas'**
  String get verificationKtpHint;

  /// No description provided for @verificationSelfiePhoto.
  ///
  /// In id, this message translates to:
  /// **'Foto Selfie'**
  String get verificationSelfiePhoto;

  /// No description provided for @verificationSelfieHint.
  ///
  /// In id, this message translates to:
  /// **'Selfie memegang KTP di depan wajah'**
  String get verificationSelfieHint;

  /// No description provided for @verificationFullName.
  ///
  /// In id, this message translates to:
  /// **'Nama Lengkap'**
  String get verificationFullName;

  /// No description provided for @verificationAsOnKtp.
  ///
  /// In id, this message translates to:
  /// **'Sesuai dengan KTP'**
  String get verificationAsOnKtp;

  /// No description provided for @verificationNik.
  ///
  /// In id, this message translates to:
  /// **'NIK'**
  String get verificationNik;

  /// No description provided for @verificationNikDesc.
  ///
  /// In id, this message translates to:
  /// **'Nomor identitas 16 digit'**
  String get verificationNikDesc;

  /// No description provided for @verificationPersonalInfoTitle.
  ///
  /// In id, this message translates to:
  /// **'Informasi Pribadi'**
  String get verificationPersonalInfoTitle;

  /// No description provided for @verificationNameRequired.
  ///
  /// In id, this message translates to:
  /// **'Nama lengkap wajib diisi'**
  String get verificationNameRequired;

  /// No description provided for @verificationNameMinLength.
  ///
  /// In id, this message translates to:
  /// **'Nama lengkap minimal 3 karakter'**
  String get verificationNameMinLength;

  /// No description provided for @verificationNikHint.
  ///
  /// In id, this message translates to:
  /// **'16 digit nomor identitas'**
  String get verificationNikHint;

  /// No description provided for @verificationNikRequired.
  ///
  /// In id, this message translates to:
  /// **'NIK wajib diisi'**
  String get verificationNikRequired;

  /// No description provided for @verificationNikInvalid.
  ///
  /// In id, this message translates to:
  /// **'NIK harus 16 digit angka'**
  String get verificationNikInvalid;

  /// No description provided for @verificationKtpCaptureTitle.
  ///
  /// In id, this message translates to:
  /// **'Tap untuk ambil foto KTP'**
  String get verificationKtpCaptureTitle;

  /// No description provided for @verificationKtpCaptureHint.
  ///
  /// In id, this message translates to:
  /// **'Pastikan terbaca dengan jelas'**
  String get verificationKtpCaptureHint;

  /// No description provided for @verificationSelfieSectionTitle.
  ///
  /// In id, this message translates to:
  /// **'Foto Selfie dengan KTP'**
  String get verificationSelfieSectionTitle;

  /// No description provided for @verificationSelfieInstruction.
  ///
  /// In id, this message translates to:
  /// **'Pegang KTP di depan wajah, pastikan wajah dan KTP terlihat jelas'**
  String get verificationSelfieInstruction;

  /// No description provided for @verificationSelfieCaptureTitle.
  ///
  /// In id, this message translates to:
  /// **'Tap untuk ambil foto selfie'**
  String get verificationSelfieCaptureTitle;

  /// No description provided for @verificationProcessing.
  ///
  /// In id, this message translates to:
  /// **'Memproses...'**
  String get verificationProcessing;

  /// No description provided for @verificationSubmitAction.
  ///
  /// In id, this message translates to:
  /// **'Ajukan Verifikasi'**
  String get verificationSubmitAction;

  /// No description provided for @verificationUploadedDocsTitle.
  ///
  /// In id, this message translates to:
  /// **'Dokumen Terupload'**
  String get verificationUploadedDocsTitle;

  /// No description provided for @verificationKtpRequired.
  ///
  /// In id, this message translates to:
  /// **'Silakan ambil foto KTP'**
  String get verificationKtpRequired;

  /// No description provided for @verificationSelfieRequired.
  ///
  /// In id, this message translates to:
  /// **'Silakan ambil foto selfie dengan KTP'**
  String get verificationSelfieRequired;

  /// No description provided for @verificationSubmitSuccess.
  ///
  /// In id, this message translates to:
  /// **'Verifikasi berhasil dikirim'**
  String get verificationSubmitSuccess;

  /// No description provided for @verificationGenericError.
  ///
  /// In id, this message translates to:
  /// **'Terjadi kesalahan. Coba lagi.'**
  String get verificationGenericError;

  /// No description provided for @verificationEmailRequired.
  ///
  /// In id, this message translates to:
  /// **'Verifikasi email kamu diperlukan sebelum mengajukan verifikasi identitas.'**
  String get verificationEmailRequired;

  /// No description provided for @verificationAccountSuspendedTitle.
  ///
  /// In id, this message translates to:
  /// **'Akun Ditangguhkan'**
  String get verificationAccountSuspendedTitle;

  /// No description provided for @verificationAccountSuspendedBody.
  ///
  /// In id, this message translates to:
  /// **'Akun Anda sedang ditangguhkan. Hubungi tim dukungan untuk informasi lebih lanjut.'**
  String get verificationAccountSuspendedBody;

  /// No description provided for @verificationAccountBannedTitle.
  ///
  /// In id, this message translates to:
  /// **'Akun Diblokir'**
  String get verificationAccountBannedTitle;

  /// No description provided for @verificationAccountBannedBody.
  ///
  /// In id, this message translates to:
  /// **'Akun Anda telah diblokir dan tidak dapat mengajukan verifikasi.'**
  String get verificationAccountBannedBody;

  /// No description provided for @verificationSubmitFailed.
  ///
  /// In id, this message translates to:
  /// **'Gagal mengirim verifikasi'**
  String get verificationSubmitFailed;

  /// No description provided for @verificationHelpTitle.
  ///
  /// In id, this message translates to:
  /// **'Bantuan Verifikasi'**
  String get verificationHelpTitle;

  /// No description provided for @verificationHelpBody.
  ///
  /// In id, this message translates to:
  /// **'Verifikasi Anda ditolak. Pilih opsi di bawah:'**
  String get verificationHelpBody;

  /// No description provided for @verificationHelpTipKtp.
  ///
  /// In id, this message translates to:
  /// **'• Pastikan KTP terbaca jelas'**
  String get verificationHelpTipKtp;

  /// No description provided for @verificationHelpTipName.
  ///
  /// In id, this message translates to:
  /// **'• Nama harus sesuai dengan KTP'**
  String get verificationHelpTipName;

  /// No description provided for @verificationHelpTipNik.
  ///
  /// In id, this message translates to:
  /// **'• NIK harus 16 digit'**
  String get verificationHelpTipNik;

  /// No description provided for @verificationSeeGuide.
  ///
  /// In id, this message translates to:
  /// **'Lihat Panduan'**
  String get verificationSeeGuide;

  /// No description provided for @sellerWizardPreviewTitle.
  ///
  /// In id, this message translates to:
  /// **'Pratinjau & Konfirmasi'**
  String get sellerWizardPreviewTitle;

  /// No description provided for @sellerWizardPreviewBody.
  ///
  /// In id, this message translates to:
  /// **'Review the package, account data, and store details before you continue to payment.'**
  String get sellerWizardPreviewBody;

  /// No description provided for @sellerWizardPackageFeeTitle.
  ///
  /// In id, this message translates to:
  /// **'Paket & Biaya'**
  String get sellerWizardPackageFeeTitle;

  /// No description provided for @sellerWizardFeeLabel.
  ///
  /// In id, this message translates to:
  /// **'Biaya'**
  String get sellerWizardFeeLabel;

  /// No description provided for @sellerWizardDurationLabel.
  ///
  /// In id, this message translates to:
  /// **'Duration'**
  String get sellerWizardDurationLabel;

  /// No description provided for @sellerWizardDurationDays.
  ///
  /// In id, this message translates to:
  /// **'{days} hari'**
  String sellerWizardDurationDays(int days);

  /// No description provided for @sellerWizardAccountPrereqTitle.
  ///
  /// In id, this message translates to:
  /// **'Prasyarat Akun'**
  String get sellerWizardAccountPrereqTitle;

  /// No description provided for @sellerWizardUsernameLabel.
  ///
  /// In id, this message translates to:
  /// **'Nama Pengguna'**
  String get sellerWizardUsernameLabel;

  /// No description provided for @sellerWizardEmailStatusLabel.
  ///
  /// In id, this message translates to:
  /// **'Status Email'**
  String get sellerWizardEmailStatusLabel;

  /// No description provided for @sellerWizardVerified.
  ///
  /// In id, this message translates to:
  /// **'Verified'**
  String get sellerWizardVerified;

  /// No description provided for @sellerWizardNotVerified.
  ///
  /// In id, this message translates to:
  /// **'Belum terverifikasi'**
  String get sellerWizardNotVerified;

  /// No description provided for @sellerWizardPhoneLabel.
  ///
  /// In id, this message translates to:
  /// **'Telepon'**
  String get sellerWizardPhoneLabel;

  /// No description provided for @sellerWizardPrimaryAddressLabel.
  ///
  /// In id, this message translates to:
  /// **'Alamat Utama'**
  String get sellerWizardPrimaryAddressLabel;

  /// No description provided for @sellerWizardStoreInfoTitle.
  ///
  /// In id, this message translates to:
  /// **'Informasi Toko'**
  String get sellerWizardStoreInfoTitle;

  /// No description provided for @sellerWizardStoreNameLabel.
  ///
  /// In id, this message translates to:
  /// **'Nama Toko/Kebun'**
  String get sellerWizardStoreNameLabel;

  /// No description provided for @sellerWizardTermsAgreement.
  ///
  /// In id, this message translates to:
  /// **'Saya menyetujui Syarat Seller dan memahami bahwa wewenang seller dimulai setelah pembayaran dikonfirmasi.'**
  String get sellerWizardTermsAgreement;

  /// No description provided for @sellerWizardExitTitle.
  ///
  /// In id, this message translates to:
  /// **'Batalkan Pendaftaran?'**
  String get sellerWizardExitTitle;

  /// No description provided for @sellerWizardExitBody.
  ///
  /// In id, this message translates to:
  /// **'Anda memiliki perubahan yang belum disimpan. Apakah Anda yakin ingin keluar?'**
  String get sellerWizardExitBody;

  /// No description provided for @sellerWizardExitConfirm.
  ///
  /// In id, this message translates to:
  /// **'Exit'**
  String get sellerWizardExitConfirm;

  /// No description provided for @sellerWizardExitCancel.
  ///
  /// In id, this message translates to:
  /// **'Lanjutkan Mengisi'**
  String get sellerWizardExitCancel;

  /// No description provided for @sellerWizardContinueData.
  ///
  /// In id, this message translates to:
  /// **'Lanjut Lengkapi Data'**
  String get sellerWizardContinueData;

  /// No description provided for @sellerWizardPayNow.
  ///
  /// In id, this message translates to:
  /// **'Bayar Sekarang'**
  String get sellerWizardPayNow;

  /// No description provided for @sellerWizardNext.
  ///
  /// In id, this message translates to:
  /// **'Lanjut'**
  String get sellerWizardNext;

  /// No description provided for @sellerWizardStoreStepTitle.
  ///
  /// In id, this message translates to:
  /// **'Informasi Toko/Farm'**
  String get sellerWizardStoreStepTitle;

  /// No description provided for @sellerWizardStoreStepBody.
  ///
  /// In id, this message translates to:
  /// **'Isi nama toko/farm dan unggah logo atau foto opsional jika tersedia.'**
  String get sellerWizardStoreStepBody;

  /// No description provided for @sellerWizardStorePhotoOptional.
  ///
  /// In id, this message translates to:
  /// **'Logo/Foto Opsional'**
  String get sellerWizardStorePhotoOptional;

  /// No description provided for @sellerWizardLoadAddressFailed.
  ///
  /// In id, this message translates to:
  /// **'Tidak bisa memuat alamat utama. Coba lagi.'**
  String get sellerWizardLoadAddressFailed;

  /// No description provided for @sellerWizardAddPrimaryAddressFirst.
  ///
  /// In id, this message translates to:
  /// **'Tambahkan alamat utama dulu untuk melanjutkan.'**
  String get sellerWizardAddPrimaryAddressFirst;

  /// No description provided for @sellerWizardPrimaryAddressLabelRequired.
  ///
  /// In id, this message translates to:
  /// **'Alamat Utama *'**
  String get sellerWizardPrimaryAddressLabelRequired;

  /// No description provided for @sellerWizardAddAddress.
  ///
  /// In id, this message translates to:
  /// **'Tambah alamat'**
  String get sellerWizardAddAddress;

  /// No description provided for @sellerWizardEditAddress.
  ///
  /// In id, this message translates to:
  /// **'Ubah'**
  String get sellerWizardEditAddress;

  /// No description provided for @sellerWizardNoPrimaryAddress.
  ///
  /// In id, this message translates to:
  /// **'Belum ada alamat utama.'**
  String get sellerWizardNoPrimaryAddress;

  /// No description provided for @sellerWizardNoPrimaryAddressBody.
  ///
  /// In id, this message translates to:
  /// **'Tambahkan alamat utama (provinsi, kota, kecamatan, kelurahan, alamat jalan, dan kode pos) untuk melanjutkan.'**
  String get sellerWizardNoPrimaryAddressBody;

  /// No description provided for @sellerWizardPrimaryAddressRequired.
  ///
  /// In id, this message translates to:
  /// **'Alamat utama wajib diisi.'**
  String get sellerWizardPrimaryAddressRequired;

  /// No description provided for @sellerWizardPrimaryAddressRequiredSnack.
  ///
  /// In id, this message translates to:
  /// **'Alamat utama wajib diisi'**
  String get sellerWizardPrimaryAddressRequiredSnack;

  /// No description provided for @sellerWizardTitleRegistration.
  ///
  /// In id, this message translates to:
  /// **'Daftar Seller'**
  String get sellerWizardTitleRegistration;

  /// No description provided for @sellerWizardTitleUpgrade.
  ///
  /// In id, this message translates to:
  /// **'Peningkatan Seller'**
  String get sellerWizardTitleUpgrade;

  /// No description provided for @sellerWizardTitleRestricted.
  ///
  /// In id, this message translates to:
  /// **'Akun Dibatasi'**
  String get sellerWizardTitleRestricted;

  /// No description provided for @sellerWizardTitleUnhydrated.
  ///
  /// In id, this message translates to:
  /// **'Memuat Seller'**
  String get sellerWizardTitleUnhydrated;

  /// No description provided for @sellerWizardStepPackage.
  ///
  /// In id, this message translates to:
  /// **'Paket'**
  String get sellerWizardStepPackage;

  /// No description provided for @sellerWizardStepAccount.
  ///
  /// In id, this message translates to:
  /// **'Akun'**
  String get sellerWizardStepAccount;

  /// No description provided for @sellerWizardStepStore.
  ///
  /// In id, this message translates to:
  /// **'Toko/Farm'**
  String get sellerWizardStepStore;

  /// No description provided for @sellerWizardStepPreview.
  ///
  /// In id, this message translates to:
  /// **'Preview'**
  String get sellerWizardStepPreview;

  /// No description provided for @sellerWizardStepPayment.
  ///
  /// In id, this message translates to:
  /// **'Pembayaran'**
  String get sellerWizardStepPayment;

  /// No description provided for @sellerWizardCheckPaymentStatus.
  ///
  /// In id, this message translates to:
  /// **'Cek status pembayaran'**
  String get sellerWizardCheckPaymentStatus;

  /// No description provided for @sellerWizardGateRestrictedTitle.
  ///
  /// In id, this message translates to:
  /// **'Akun dibatasi'**
  String get sellerWizardGateRestrictedTitle;

  /// No description provided for @sellerWizardGateLoginTitle.
  ///
  /// In id, this message translates to:
  /// **'Login diperlukan'**
  String get sellerWizardGateLoginTitle;

  /// No description provided for @sellerWizardGateLoadingTitle.
  ///
  /// In id, this message translates to:
  /// **'Akun seller sedang dimuat'**
  String get sellerWizardGateLoadingTitle;

  /// No description provided for @sellerWizardGateExistingTitle.
  ///
  /// In id, this message translates to:
  /// **'Sudah Menjadi Seller'**
  String get sellerWizardGateExistingTitle;

  /// No description provided for @sellerWizardGateRegistrationTitle.
  ///
  /// In id, this message translates to:
  /// **'Peningkatan Seller'**
  String get sellerWizardGateRegistrationTitle;

  /// No description provided for @sellerWizardGateRestrictedBody.
  ///
  /// In id, this message translates to:
  /// **'Akun seller ini dibatasi dan tidak dapat melanjutkan di sini.'**
  String get sellerWizardGateRestrictedBody;

  /// No description provided for @sellerWizardGateLoginBody.
  ///
  /// In id, this message translates to:
  /// **'Masuk untuk melanjutkan pendaftaran seller.'**
  String get sellerWizardGateLoginBody;

  /// No description provided for @sellerWizardGateLoadingBody.
  ///
  /// In id, this message translates to:
  /// **'Menunggu data pengguna terautentikasi dimuat sebelum aksi seller diaktifkan.'**
  String get sellerWizardGateLoadingBody;

  /// No description provided for @sellerWizardGateExistingExpiredBody.
  ///
  /// In id, this message translates to:
  /// **'Wizard ini hanya untuk registrasi seller baru. Perpanjangan langganan adalah lifecycle pembayaran terpisah di layar Perpanjang Seller.'**
  String get sellerWizardGateExistingExpiredBody;

  /// No description provided for @sellerWizardGateExistingActiveBody.
  ///
  /// In id, this message translates to:
  /// **'Wizard ini hanya untuk registrasi seller baru. Akun Anda sudah menjadi seller aktif.'**
  String get sellerWizardGateExistingActiveBody;

  /// No description provided for @sellerWizardGateRegistrationBody.
  ///
  /// In id, this message translates to:
  /// **'Konten seller tersedia hanya setelah akun saat ini operasional.'**
  String get sellerWizardGateRegistrationBody;

  /// No description provided for @sellerWizardOpenRenewal.
  ///
  /// In id, this message translates to:
  /// **'Buka Perpanjang Seller'**
  String get sellerWizardOpenRenewal;

  /// No description provided for @sellerWizardAccountStepTitle.
  ///
  /// In id, this message translates to:
  /// **'Lengkapi Akun Seller Baru'**
  String get sellerWizardAccountStepTitle;

  /// No description provided for @sellerWizardEmailLabel.
  ///
  /// In id, this message translates to:
  /// **'Email'**
  String get sellerWizardEmailLabel;

  /// No description provided for @sellerWizardUsernameHint.
  ///
  /// In id, this message translates to:
  /// **'nama_pengguna_anda'**
  String get sellerWizardUsernameHint;

  /// No description provided for @sellerWizardPhoneFieldLabel.
  ///
  /// In id, this message translates to:
  /// **'Nomor Telepon'**
  String get sellerWizardPhoneFieldLabel;

  /// No description provided for @sellerWizardPhoneHint.
  ///
  /// In id, this message translates to:
  /// **'+62...'**
  String get sellerWizardPhoneHint;

  /// No description provided for @sellerWizardPackageTitle.
  ///
  /// In id, this message translates to:
  /// **'Paket & Syarat Seller'**
  String get sellerWizardPackageTitle;

  /// No description provided for @sellerWizardPackageIntro.
  ///
  /// In id, this message translates to:
  /// **'Lihat biaya dan manfaat paket seller sebelum mengisi data akun.'**
  String get sellerWizardPackageIntro;

  /// No description provided for @sellerWizardRegistrationDisabled.
  ///
  /// In id, this message translates to:
  /// **'Pendaftaran seller saat ini dinonaktifkan oleh konfigurasi backend.'**
  String get sellerWizardRegistrationDisabled;

  /// No description provided for @sellerWizardPackageLoading.
  ///
  /// In id, this message translates to:
  /// **'Mengambil fee seller dari backend...'**
  String get sellerWizardPackageLoading;

  /// No description provided for @sellerWizardPackageLoadFailed.
  ///
  /// In id, this message translates to:
  /// **'Gagal memuat konfigurasi seller dari backend.\n{error}'**
  String sellerWizardPackageLoadFailed(String error);

  /// No description provided for @sellerWizardPreviewPackagePending.
  ///
  /// In id, this message translates to:
  /// **'Paket seller harus dimuat sebelum Anda dapat melihat pratinjau ringkasan onboarding.'**
  String get sellerWizardPreviewPackagePending;

  /// No description provided for @sellerWizardPaymentPackagePending.
  ///
  /// In id, this message translates to:
  /// **'Paket seller harus dimuat sebelum pembayaran dapat dilanjutkan.'**
  String get sellerWizardPaymentPackagePending;

  /// No description provided for @sellerWizardActivationBadge.
  ///
  /// In id, this message translates to:
  /// **'AKTIVASI SELLER'**
  String get sellerWizardActivationBadge;

  /// No description provided for @sellerWizardActivationTitle.
  ///
  /// In id, this message translates to:
  /// **'Aktivasi Seller'**
  String get sellerWizardActivationTitle;

  /// No description provided for @sellerWizardPerDuration.
  ///
  /// In id, this message translates to:
  /// **'/{days} hari'**
  String sellerWizardPerDuration(int days);

  /// No description provided for @sellerWizardFeaturesTitle.
  ///
  /// In id, this message translates to:
  /// **'Yang Anda Dapatkan'**
  String get sellerWizardFeaturesTitle;

  /// No description provided for @sellerWizardFeatureForSale.
  ///
  /// In id, this message translates to:
  /// **'Buat For Sale'**
  String get sellerWizardFeatureForSale;

  /// No description provided for @sellerWizardFeatureAuction.
  ///
  /// In id, this message translates to:
  /// **'Buat Auction'**
  String get sellerWizardFeatureAuction;

  /// No description provided for @sellerWizardFeaturePromotion.
  ///
  /// In id, this message translates to:
  /// **'Buat Promotion'**
  String get sellerWizardFeaturePromotion;

  /// No description provided for @sellerWizardFeatureValidity.
  ///
  /// In id, this message translates to:
  /// **'Berlaku selama subscription aktif'**
  String get sellerWizardFeatureValidity;

  /// No description provided for @sellerWizardExpiryNote.
  ///
  /// In id, this message translates to:
  /// **'Jika subscription berakhir, For Sale, Auction, dan Promotion tidak dapat digunakan, tetapi status Seller Anda tetap.'**
  String get sellerWizardExpiryNote;

  /// No description provided for @sellerWizardPaymentSummaryTitle.
  ///
  /// In id, this message translates to:
  /// **'Ringkasan Pembayaran Seller'**
  String get sellerWizardPaymentSummaryTitle;

  /// No description provided for @sellerWizardYearlySubscription.
  ///
  /// In id, this message translates to:
  /// **'Langganan tahunan'**
  String get sellerWizardYearlySubscription;

  /// No description provided for @sellerWizardServiceFee.
  ///
  /// In id, this message translates to:
  /// **'Biaya layanan'**
  String get sellerWizardServiceFee;

  /// No description provided for @sellerWizardTotal.
  ///
  /// In id, this message translates to:
  /// **'Total'**
  String get sellerWizardTotal;

  /// No description provided for @sellerWizardNotSelected.
  ///
  /// In id, this message translates to:
  /// **'Belum dipilih'**
  String get sellerWizardNotSelected;

  /// No description provided for @sellerWizardStoreIdentitySaved.
  ///
  /// In id, this message translates to:
  /// **'Identitas toko tersimpan: {name}'**
  String sellerWizardStoreIdentitySaved(String name);

  /// No description provided for @sellerWizardRedirectNotice.
  ///
  /// In id, this message translates to:
  /// **'Anda akan diarahkan ke penyedia pembayaran di browser.'**
  String get sellerWizardRedirectNotice;

  /// No description provided for @sellerWizardPaymentConfirming.
  ///
  /// In id, this message translates to:
  /// **'Pembayaran sedang dikonfirmasi'**
  String get sellerWizardPaymentConfirming;

  /// No description provided for @sellerWizardPaymentConfirmingBody.
  ///
  /// In id, this message translates to:
  /// **'Pembayaran Anda sudah dikirim ke penyedia. Kami menunggu konfirmasi pembayaran dan aktivasi seller dari backend. Status akan diperbarui otomatis — tidak perlu membayar ulang.'**
  String get sellerWizardPaymentConfirmingBody;

  /// No description provided for @sellerWizardPackageStillLoading.
  ///
  /// In id, this message translates to:
  /// **'Paket seller masih dimuat dari backend.'**
  String get sellerWizardPackageStillLoading;

  /// No description provided for @sellerWizardCompleteAccountData.
  ///
  /// In id, this message translates to:
  /// **'Lengkapi data akun'**
  String get sellerWizardCompleteAccountData;

  /// No description provided for @sellerWizardCompleteStoreInfo.
  ///
  /// In id, this message translates to:
  /// **'Lengkapi informasi toko'**
  String get sellerWizardCompleteStoreInfo;

  /// No description provided for @sellerWizardAcceptTerms.
  ///
  /// In id, this message translates to:
  /// **'Setujui syarat penjual'**
  String get sellerWizardAcceptTerms;

  /// No description provided for @sellerWizardSaveAccountFailed.
  ///
  /// In id, this message translates to:
  /// **'Gagal menyimpan prasyarat akun. Coba lagi.'**
  String get sellerWizardSaveAccountFailed;

  /// No description provided for @sellerWizardUploadStorePhotoFailed.
  ///
  /// In id, this message translates to:
  /// **'Gagal mengunggah logo toko. Coba lagi.'**
  String get sellerWizardUploadStorePhotoFailed;

  /// No description provided for @sellerWizardStoreNotSaved.
  ///
  /// In id, this message translates to:
  /// **'Nama atau foto toko belum tersimpan. Coba lagi.'**
  String get sellerWizardStoreNotSaved;

  /// No description provided for @sellerWizardLoadStoreIdentityFailed.
  ///
  /// In id, this message translates to:
  /// **'Gagal memuat identitas toko. Coba lagi.'**
  String get sellerWizardLoadStoreIdentityFailed;

  /// No description provided for @sellerWizardStoreIdentitySavedSnack.
  ///
  /// In id, this message translates to:
  /// **'Identitas toko tersimpan'**
  String get sellerWizardStoreIdentitySavedSnack;

  /// No description provided for @sellerWizardStorePhotoChanged.
  ///
  /// In id, this message translates to:
  /// **'Foto toko berubah. Coba simpan lagi.'**
  String get sellerWizardStorePhotoChanged;

  /// No description provided for @sellerWizardCompleteSellerPrereqTitle.
  ///
  /// In id, this message translates to:
  /// **'Lengkapi Prasyarat Seller'**
  String get sellerWizardCompleteSellerPrereqTitle;

  /// No description provided for @sellerWizardPrereqStoreBody.
  ///
  /// In id, this message translates to:
  /// **'Selesaikan data berikut sebelum menyimpan identitas toko:\n{items}'**
  String sellerWizardPrereqStoreBody(String items);

  /// No description provided for @sellerWizardPrereqPaymentBody.
  ///
  /// In id, this message translates to:
  /// **'Selesaikan data berikut sebelum pembayaran:\n{items}'**
  String sellerWizardPrereqPaymentBody(String items);

  /// No description provided for @sellerWizardEmailVerificationRequired.
  ///
  /// In id, this message translates to:
  /// **'Verifikasi email kamu diperlukan sebelum menjadi penjual.'**
  String get sellerWizardEmailVerificationRequired;

  /// No description provided for @sellerWizardAccountBannedBody.
  ///
  /// In id, this message translates to:
  /// **'Akun Anda diblokir dan tidak dapat mengakses seller features.'**
  String get sellerWizardAccountBannedBody;

  /// No description provided for @sellerWizardCropStorePhotoTitle.
  ///
  /// In id, this message translates to:
  /// **'Potong Foto Toko'**
  String get sellerWizardCropStorePhotoTitle;

  /// No description provided for @sellerWizardCompleteOnboardingSteps.
  ///
  /// In id, this message translates to:
  /// **'Lengkapi langkah onboarding'**
  String get sellerWizardCompleteOnboardingSteps;

  /// No description provided for @sellerWizardSelectPaymentMethod.
  ///
  /// In id, this message translates to:
  /// **'Pilih metode pembayaran'**
  String get sellerWizardSelectPaymentMethod;

  /// No description provided for @sellerWizardFinishStoreStepFirst.
  ///
  /// In id, this message translates to:
  /// **'Selesaikan dan simpan langkah Toko terlebih dahulu'**
  String get sellerWizardFinishStoreStepFirst;

  /// No description provided for @sellerWizardAccountNotReady.
  ///
  /// In id, this message translates to:
  /// **'Akun seller belum siap'**
  String get sellerWizardAccountNotReady;

  /// No description provided for @sellerWizardSelectPaymentMethodFirst.
  ///
  /// In id, this message translates to:
  /// **'Pilih metode pembayaran terlebih dahulu'**
  String get sellerWizardSelectPaymentMethodFirst;

  /// No description provided for @sellerWizardPaymentUrlFailed.
  ///
  /// In id, this message translates to:
  /// **'Gagal mendapatkan URL pembayaran'**
  String get sellerWizardPaymentUrlFailed;

  /// No description provided for @sellerWizardPaymentProcessFailed.
  ///
  /// In id, this message translates to:
  /// **'Gagal memproses pembayaran. Coba lagi.'**
  String get sellerWizardPaymentProcessFailed;

  /// No description provided for @sellerWizardSubscriptionConfigUnavailable.
  ///
  /// In id, this message translates to:
  /// **'Konfigurasi langganan belum tersedia.'**
  String get sellerWizardSubscriptionConfigUnavailable;

  /// No description provided for @sellerWizardPaymentMethodsLoadFailed.
  ///
  /// In id, this message translates to:
  /// **'Gagal memuat metode pembayaran. Coba lagi.'**
  String get sellerWizardPaymentMethodsLoadFailed;

  /// No description provided for @sellerWizardRegistrationSuccess.
  ///
  /// In id, this message translates to:
  /// **'Selamat! Anda sekarang penjual'**
  String get sellerWizardRegistrationSuccess;

  /// No description provided for @sellerWizardConfigUnavailableContactAdmin.
  ///
  /// In id, this message translates to:
  /// **'Konfigurasi langganan tidak tersedia. Hubungi admin.'**
  String get sellerWizardConfigUnavailableContactAdmin;

  /// No description provided for @sellerWizardDefaultPrereq.
  ///
  /// In id, this message translates to:
  /// **'prasyarat akun'**
  String get sellerWizardDefaultPrereq;

  /// No description provided for @sellerWizardRequirementEmailVerified.
  ///
  /// In id, this message translates to:
  /// **'Email terverifikasi'**
  String get sellerWizardRequirementEmailVerified;

  /// No description provided for @sellerWizardRequirementPhone.
  ///
  /// In id, this message translates to:
  /// **'Nomor telepon'**
  String get sellerWizardRequirementPhone;

  /// No description provided for @sellerWizardRequirementPrimaryAddress.
  ///
  /// In id, this message translates to:
  /// **'Alamat utama'**
  String get sellerWizardRequirementPrimaryAddress;

  /// No description provided for @sellerWizardRequirementSellerProfile.
  ///
  /// In id, this message translates to:
  /// **'Profil seller'**
  String get sellerWizardRequirementSellerProfile;

  /// No description provided for @sellerWizardInfoTitle.
  ///
  /// In id, this message translates to:
  /// **'Tentang Daftar Seller'**
  String get sellerWizardInfoTitle;

  /// No description provided for @sellerWizardInfoRegistrationTitle.
  ///
  /// In id, this message translates to:
  /// **'Pendaftaran Seller'**
  String get sellerWizardInfoRegistrationTitle;

  /// No description provided for @sellerWizardInfoRegistrationBody.
  ///
  /// In id, this message translates to:
  /// **'Wizard ini untuk pendaftaran seller baru. Setelah pembayaran dikonfirmasi, akun Anda aktif sebagai Seller. Perpanjangan langganan dilakukan terpisah dari pendaftaran ini.'**
  String get sellerWizardInfoRegistrationBody;

  /// No description provided for @sellerWizardInfoPackageTitle.
  ///
  /// In id, this message translates to:
  /// **'Paket & Review'**
  String get sellerWizardInfoPackageTitle;

  /// No description provided for @sellerWizardInfoPackageBody.
  ///
  /// In id, this message translates to:
  /// **'Langganan seller berlaku 365 hari sejak pembayaran dikonfirmasi. Verifikasi KYC dan review bank dilakukan setelahnya dan hanya diperlukan untuk pencairan dana (withdrawal), bukan untuk mendaftar sebagai seller.'**
  String get sellerWizardInfoPackageBody;

  /// No description provided for @sellerWizardInfoAccountTitle.
  ///
  /// In id, this message translates to:
  /// **'Akun'**
  String get sellerWizardInfoAccountTitle;

  /// No description provided for @sellerWizardInfoAccountBody.
  ///
  /// In id, this message translates to:
  /// **'Username hanya dapat dibaca jika sudah tersimpan. Nomor telepon dan alamat utama tetap wajib diisi untuk menyelesaikan pendaftaran seller.'**
  String get sellerWizardInfoAccountBody;

  /// No description provided for @sellerWizardInfoPaymentTitle.
  ///
  /// In id, this message translates to:
  /// **'Pembayaran & Aktivasi'**
  String get sellerWizardInfoPaymentTitle;

  /// No description provided for @sellerWizardInfoPaymentBody.
  ///
  /// In id, this message translates to:
  /// **'Kemampuan For Sale, Auction, dan Promotion aktif selama subscription berlaku. Jika subscription berakhir, ketiga kemampuan tersebut tidak dapat digunakan, namun status Seller Anda tetap.'**
  String get sellerWizardInfoPaymentBody;

  /// No description provided for @sellerWizardRetry.
  ///
  /// In id, this message translates to:
  /// **'Coba lagi'**
  String get sellerWizardRetry;

  /// No description provided for @sellerRenewalConfigLoadError.
  ///
  /// In id, this message translates to:
  /// **'Gagal memuat metode pembayaran.'**
  String get sellerRenewalConfigLoadError;

  /// No description provided for @sellerRenewalConfigUnavailable.
  ///
  /// In id, this message translates to:
  /// **'Konfigurasi langganan belum tersedia.'**
  String get sellerRenewalConfigUnavailable;

  /// No description provided for @sellerRenewalSelectPaymentFirst.
  ///
  /// In id, this message translates to:
  /// **'Pilih metode pembayaran terlebih dahulu'**
  String get sellerRenewalSelectPaymentFirst;

  /// No description provided for @sellerRenewalPaymentUrlFailed.
  ///
  /// In id, this message translates to:
  /// **'Gagal mendapatkan URL pembayaran'**
  String get sellerRenewalPaymentUrlFailed;

  /// No description provided for @sellerRenewalPaymentFailed.
  ///
  /// In id, this message translates to:
  /// **'Gagal memproses pembayaran. Coba lagi.'**
  String get sellerRenewalPaymentFailed;

  /// No description provided for @sellerRenewalSuccess.
  ///
  /// In id, this message translates to:
  /// **'Perpanjangan seller berhasil diproses'**
  String get sellerRenewalSuccess;

  /// No description provided for @sellerRenewalAppBarTitle.
  ///
  /// In id, this message translates to:
  /// **'Langganan Seller'**
  String get sellerRenewalAppBarTitle;

  /// No description provided for @sellerRenewalStatusUnavailable.
  ///
  /// In id, this message translates to:
  /// **'Status seller belum tersedia.'**
  String get sellerRenewalStatusUnavailable;

  /// No description provided for @sellerRenewalTitle.
  ///
  /// In id, this message translates to:
  /// **'Perpanjang Seller'**
  String get sellerRenewalTitle;

  /// No description provided for @sellerRenewalModeExpired.
  ///
  /// In id, this message translates to:
  /// **'Mode perpanjang'**
  String get sellerRenewalModeExpired;

  /// No description provided for @sellerRenewalModeEarly.
  ///
  /// In id, this message translates to:
  /// **'Mode perpanjang dini'**
  String get sellerRenewalModeEarly;

  /// No description provided for @sellerRenewalModeExpiredBody.
  ///
  /// In id, this message translates to:
  /// **'Profil seller terdeteksi. Perpanjang untuk memulihkan otoritas jualan tanpa membuat identitas baru.'**
  String get sellerRenewalModeExpiredBody;

  /// No description provided for @sellerRenewalModeEarlyBody.
  ///
  /// In id, this message translates to:
  /// **'Profil seller terdeteksi. Perpanjang dini menjaga identitas seller Anda tetap utuh.'**
  String get sellerRenewalModeEarlyBody;

  /// No description provided for @sellerRenewalPayAction.
  ///
  /// In id, this message translates to:
  /// **'Bayar & Perpanjang'**
  String get sellerRenewalPayAction;

  /// No description provided for @sellerShippingAddOptionShort.
  ///
  /// In id, this message translates to:
  /// **'Tambah Opsi'**
  String get sellerShippingAddOptionShort;

  /// No description provided for @sellerShippingAdded.
  ///
  /// In id, this message translates to:
  /// **'Opsi pengiriman ditambahkan.'**
  String get sellerShippingAdded;

  /// No description provided for @sellerShippingUpdated.
  ///
  /// In id, this message translates to:
  /// **'Opsi pengiriman diperbarui.'**
  String get sellerShippingUpdated;

  /// No description provided for @sellerShippingDeleteTitle.
  ///
  /// In id, this message translates to:
  /// **'Hapus Opsi Pengiriman'**
  String get sellerShippingDeleteTitle;

  /// No description provided for @sellerShippingDeleteBody.
  ///
  /// In id, this message translates to:
  /// **'Hapus \"{name}\" dari daftar opsi pengiriman Anda? Jika opsi ini masih dipakai di For Sale atau Auction, penghapusan akan ditolak.'**
  String sellerShippingDeleteBody(String name);

  /// No description provided for @sellerShippingDelete.
  ///
  /// In id, this message translates to:
  /// **'Hapus'**
  String get sellerShippingDelete;

  /// No description provided for @sellerShippingDeleted.
  ///
  /// In id, this message translates to:
  /// **'Opsi pengiriman dihapus.'**
  String get sellerShippingDeleted;

  /// No description provided for @sellerShippingDeleteLinked.
  ///
  /// In id, this message translates to:
  /// **'Opsi tidak dapat dihapus karena masih ter-link ke For Sale.'**
  String get sellerShippingDeleteLinked;

  /// No description provided for @sellerShippingHonestyBody.
  ///
  /// In id, this message translates to:
  /// **'Tentukan sendiri opsi pengiriman sesuai ekspedisi langganan Anda: pilih minimal satu provinsi tujuan beserta tarifnya. Input biaya pengiriman beserta biaya packing jika ada.'**
  String get sellerShippingHonestyBody;

  /// No description provided for @sellerShippingEmptyTitle.
  ///
  /// In id, this message translates to:
  /// **'Belum Ada Opsi Pengiriman'**
  String get sellerShippingEmptyTitle;

  /// No description provided for @sellerShippingEmptyBody.
  ///
  /// In id, this message translates to:
  /// **'Buat satu paket opsi pengiriman: jenis ekspedisi, nama ekspedisi, tujuan provinsi beserta tarif (termasuk packing), dan catatan pribadi untuk Anda. For Sale baru wajib memilih minimal satu opsi sebelum bisa dipublish.'**
  String get sellerShippingEmptyBody;

  /// No description provided for @sellerShippingEmptyAction.
  ///
  /// In id, this message translates to:
  /// **'Tambah Opsi Pengiriman'**
  String get sellerShippingEmptyAction;

  /// No description provided for @sellerShippingLoadFailed.
  ///
  /// In id, this message translates to:
  /// **'Gagal memuat opsi pengiriman'**
  String get sellerShippingLoadFailed;

  /// No description provided for @sellerShippingNote.
  ///
  /// In id, this message translates to:
  /// **'Catatan: {note}'**
  String sellerShippingNote(String note);

  /// No description provided for @sellerShippingProvinceCount.
  ///
  /// In id, this message translates to:
  /// **'{count} provinsi'**
  String sellerShippingProvinceCount(int count);

  /// No description provided for @sellerShippingEditPackage.
  ///
  /// In id, this message translates to:
  /// **'Edit paket'**
  String get sellerShippingEditPackage;

  /// No description provided for @sellerPerformanceTitle.
  ///
  /// In id, this message translates to:
  /// **'Performa Penjual'**
  String get sellerPerformanceTitle;

  /// No description provided for @sellerPerformanceLoadFailed.
  ///
  /// In id, this message translates to:
  /// **'Gagal memuat performa'**
  String get sellerPerformanceLoadFailed;

  /// No description provided for @sellerPerformanceLoadFailedBody.
  ///
  /// In id, this message translates to:
  /// **'Terjadi kesalahan saat mengambil data performa Anda.'**
  String get sellerPerformanceLoadFailedBody;

  /// No description provided for @sellerPerformanceOverview.
  ///
  /// In id, this message translates to:
  /// **'Ringkasan keandalan dan reputasi Anda sebagai penjual di HiShumi.'**
  String get sellerPerformanceOverview;

  /// No description provided for @sellerPerformanceTierLabel.
  ///
  /// In id, this message translates to:
  /// **'Tingkat Penjual'**
  String get sellerPerformanceTierLabel;

  /// No description provided for @sellerPerformanceTierEliteDesc.
  ///
  /// In id, this message translates to:
  /// **'Performa terbaik berdasarkan penilaian pembeli.'**
  String get sellerPerformanceTierEliteDesc;

  /// No description provided for @sellerPerformanceTierProDesc.
  ///
  /// In id, this message translates to:
  /// **'Penjual terpercaya dengan rekam jejak yang kuat.'**
  String get sellerPerformanceTierProDesc;

  /// No description provided for @sellerPerformanceTierBasic.
  ///
  /// In id, this message translates to:
  /// **'Penjual Dasar'**
  String get sellerPerformanceTierBasic;

  /// No description provided for @sellerPerformanceTierBasicDesc.
  ///
  /// In id, this message translates to:
  /// **'Tingkat awal — tingkatkan dengan pesanan yang selesai.'**
  String get sellerPerformanceTierBasicDesc;

  /// No description provided for @sellerPerformanceTierUnknownDesc.
  ///
  /// In id, this message translates to:
  /// **'Tingkat penjual saat ini.'**
  String get sellerPerformanceTierUnknownDesc;

  /// No description provided for @sellerPerformanceFulfillmentTitle.
  ///
  /// In id, this message translates to:
  /// **'Keandalan Pesanan'**
  String get sellerPerformanceFulfillmentTitle;

  /// No description provided for @sellerPerformanceFulfillmentSubtitle.
  ///
  /// In id, this message translates to:
  /// **'Data 90 hari terakhir'**
  String get sellerPerformanceFulfillmentSubtitle;

  /// No description provided for @sellerPerformanceFulfillmentLabel.
  ///
  /// In id, this message translates to:
  /// **'Tingkat Pemenuhan'**
  String get sellerPerformanceFulfillmentLabel;

  /// No description provided for @sellerPerformanceCompletedOrders.
  ///
  /// In id, this message translates to:
  /// **'Pesanan Selesai'**
  String get sellerPerformanceCompletedOrders;

  /// No description provided for @sellerPerformanceNotShipped.
  ///
  /// In id, this message translates to:
  /// **'Tidak Dikirim'**
  String get sellerPerformanceNotShipped;

  /// No description provided for @sellerPerformanceNotShippedNote.
  ///
  /// In id, this message translates to:
  /// **'Tidak Dikirim = pesanan yang dibatalkan karena melewati batas waktu pengiriman.'**
  String get sellerPerformanceNotShippedNote;

  /// No description provided for @sellerPerformanceRatingTitle.
  ///
  /// In id, this message translates to:
  /// **'Penilaian Pembeli'**
  String get sellerPerformanceRatingTitle;

  /// No description provided for @sellerPerformanceReviewCount.
  ///
  /// In id, this message translates to:
  /// **'{count} ulasan'**
  String sellerPerformanceReviewCount(int count);

  /// No description provided for @sellerPerformanceNoReviews.
  ///
  /// In id, this message translates to:
  /// **'Belum ada ulasan'**
  String get sellerPerformanceNoReviews;

  /// No description provided for @sellerPerformanceNoReviewsBody.
  ///
  /// In id, this message translates to:
  /// **'Belum ada ulasan dari pembeli.'**
  String get sellerPerformanceNoReviewsBody;

  /// No description provided for @sellerPerformanceFromReviews.
  ///
  /// In id, this message translates to:
  /// **'Dari {count} ulasan'**
  String sellerPerformanceFromReviews(int count);

  /// No description provided for @sellerAnalyticsTitle.
  ///
  /// In id, this message translates to:
  /// **'Analitik Penjual'**
  String get sellerAnalyticsTitle;

  /// No description provided for @sellerAnalyticsEmpty.
  ///
  /// In id, this message translates to:
  /// **'Belum ada produk.'**
  String get sellerAnalyticsEmpty;

  /// No description provided for @sellerAnalyticsLoadFailed.
  ///
  /// In id, this message translates to:
  /// **'Gagal memuat analitik: {error}'**
  String sellerAnalyticsLoadFailed(String error);

  /// No description provided for @sellerAnalyticsViews.
  ///
  /// In id, this message translates to:
  /// **'Views'**
  String get sellerAnalyticsViews;

  /// No description provided for @sellerAnalyticsProductsViewed.
  ///
  /// In id, this message translates to:
  /// **'Produk Dilihat'**
  String get sellerAnalyticsProductsViewed;

  /// No description provided for @sellerAnalyticsProductsSold.
  ///
  /// In id, this message translates to:
  /// **'Produk Terjual'**
  String get sellerAnalyticsProductsSold;

  /// No description provided for @sellerAnalyticsAuction.
  ///
  /// In id, this message translates to:
  /// **'Lelang'**
  String get sellerAnalyticsAuction;

  /// No description provided for @sellerAnalyticsForSale.
  ///
  /// In id, this message translates to:
  /// **'For Sale'**
  String get sellerAnalyticsForSale;

  /// No description provided for @sellerAnalyticsStateActive.
  ///
  /// In id, this message translates to:
  /// **'Aktif'**
  String get sellerAnalyticsStateActive;

  /// No description provided for @sellerAnalyticsStateSold.
  ///
  /// In id, this message translates to:
  /// **'Terjual'**
  String get sellerAnalyticsStateSold;

  /// No description provided for @sellerAnalyticsStateWithdrawn.
  ///
  /// In id, this message translates to:
  /// **'Ditarik'**
  String get sellerAnalyticsStateWithdrawn;

  /// No description provided for @sellerAnalyticsStateScheduled.
  ///
  /// In id, this message translates to:
  /// **'Terjadwal'**
  String get sellerAnalyticsStateScheduled;

  /// No description provided for @sellerAnalyticsStateWaitingSettlement.
  ///
  /// In id, this message translates to:
  /// **'Menunggu Penyelesaian'**
  String get sellerAnalyticsStateWaitingSettlement;

  /// No description provided for @sellerAnalyticsStateEnded.
  ///
  /// In id, this message translates to:
  /// **'Selesai'**
  String get sellerAnalyticsStateEnded;

  /// No description provided for @sellerAnalyticsStateCancelled.
  ///
  /// In id, this message translates to:
  /// **'Dibatalkan'**
  String get sellerAnalyticsStateCancelled;

  /// No description provided for @sellerAnalyticsStateLapsed.
  ///
  /// In id, this message translates to:
  /// **'Kedaluwarsa'**
  String get sellerAnalyticsStateLapsed;

  /// No description provided for @sellerAnalyticsNotSold.
  ///
  /// In id, this message translates to:
  /// **'Belum terjual'**
  String get sellerAnalyticsNotSold;

  /// No description provided for @sellerAnalyticsViewsCount.
  ///
  /// In id, this message translates to:
  /// **'{count} views'**
  String sellerAnalyticsViewsCount(int count);

  /// No description provided for @sellerAnalyticsBidCount.
  ///
  /// In id, this message translates to:
  /// **'{count} bid'**
  String sellerAnalyticsBidCount(int count);

  /// No description provided for @sellerPaymentSettledNotActive.
  ///
  /// In id, this message translates to:
  /// **'Pembayaran terkonfirmasi. Menyelesaikan aktivasi seller Anda.'**
  String get sellerPaymentSettledNotActive;

  /// No description provided for @sellerPaymentConfirmationFailed.
  ///
  /// In id, this message translates to:
  /// **'Konfirmasi status gagal. Tetap di sini — polling akan mencoba lagi, atau tutup dialog untuk cek manual.'**
  String get sellerPaymentConfirmationFailed;

  /// No description provided for @catalogCreateForSaleAppBar.
  ///
  /// In id, this message translates to:
  /// **'Buat For Sale Baru'**
  String get catalogCreateForSaleAppBar;

  /// No description provided for @catalogCreateForSalePublish.
  ///
  /// In id, this message translates to:
  /// **'Publikasikan For Sale'**
  String get catalogCreateForSalePublish;

  /// No description provided for @catalogCreateForSaleSuccess.
  ///
  /// In id, this message translates to:
  /// **'For Sale sedang dibuat. Lihat progres di marketplace.'**
  String get catalogCreateForSaleSuccess;

  /// No description provided for @catalogCreateForSaleFailed.
  ///
  /// In id, this message translates to:
  /// **'Gagal membuat For Sale'**
  String get catalogCreateForSaleFailed;

  /// No description provided for @catalogCreateForSaleSellerProfileBody.
  ///
  /// In id, this message translates to:
  /// **'Untuk membuat For Sale, kamu perlu membuat seller profile terlebih dahulu.'**
  String get catalogCreateForSaleSellerProfileBody;

  /// No description provided for @catalogCreateForSaleSubscriptionExpiredBody.
  ///
  /// In id, this message translates to:
  /// **'Aktifkan kembali langganan seller agar bisa membuat For Sale.'**
  String get catalogCreateForSaleSubscriptionExpiredBody;

  /// No description provided for @catalogCreateForSaleSubscriptionInactiveBody.
  ///
  /// In id, this message translates to:
  /// **'Aktifkan langganan seller agar bisa membuat For Sale.'**
  String get catalogCreateForSaleSubscriptionInactiveBody;

  /// No description provided for @catalogCreateForSaleAccessSellerProfile.
  ///
  /// In id, this message translates to:
  /// **'Buat seller profile dulu untuk membuat For Sale.'**
  String get catalogCreateForSaleAccessSellerProfile;

  /// No description provided for @catalogCreateForSaleAccessExpired.
  ///
  /// In id, this message translates to:
  /// **'Langganan seller sudah berakhir. Perpanjang dulu untuk membuat For Sale.'**
  String get catalogCreateForSaleAccessExpired;

  /// No description provided for @catalogCreateForSaleAccessInactive.
  ///
  /// In id, this message translates to:
  /// **'Langganan seller belum aktif. Aktifkan dulu untuk membuat For Sale.'**
  String get catalogCreateForSaleAccessInactive;

  /// No description provided for @catalogCreateForSaleAccessNotReady.
  ///
  /// In id, this message translates to:
  /// **'Sesi autentikasi belum siap untuk membuat For Sale.'**
  String get catalogCreateForSaleAccessNotReady;

  /// No description provided for @catalogCreateForSalePriceRequired.
  ///
  /// In id, this message translates to:
  /// **'Harga wajib diisi untuk For Sale'**
  String get catalogCreateForSalePriceRequired;

  /// No description provided for @catalogCreateForSaleKoiRequired.
  ///
  /// In id, this message translates to:
  /// **'Detail koi wajib diisi untuk For Sale'**
  String get catalogCreateForSaleKoiRequired;

  /// No description provided for @catalogCreateForSaleVisibilitySection.
  ///
  /// In id, this message translates to:
  /// **'Visibilitas'**
  String get catalogCreateForSaleVisibilitySection;

  /// No description provided for @catalogCreateForSaleVisibilityPrivateDescription.
  ///
  /// In id, this message translates to:
  /// **'Hanya kamu dan lawan bicara di chat ini yang dapat melihat penawaran.'**
  String get catalogCreateForSaleVisibilityPrivateDescription;

  /// No description provided for @catalogCreateForSaleVisibilityPublicDescription.
  ///
  /// In id, this message translates to:
  /// **'Penawaran dapat ditemukan oleh pengguna lain di marketplace.'**
  String get catalogCreateForSaleVisibilityPublicDescription;

  /// No description provided for @catalogCreateForSaleChatContextInvalid.
  ///
  /// In id, this message translates to:
  /// **'Tidak dapat membuat penawaran dari percakapan ini. Pastikan percakapan masih aktif, lalu coba lagi.'**
  String get catalogCreateForSaleChatContextInvalid;

  /// No description provided for @chatCreateForSaleRequiresPersistedRoom.
  ///
  /// In id, this message translates to:
  /// **'Penawaran bisa dibuat setelah percakapan terbentuk. Kirim pesan dulu, lalu coba lagi.'**
  String get chatCreateForSaleRequiresPersistedRoom;

  /// No description provided for @catalogCreateAuctionAppBar.
  ///
  /// In id, this message translates to:
  /// **'Buat Lelang'**
  String get catalogCreateAuctionAppBar;

  /// No description provided for @catalogCreateAuctionSubmit.
  ///
  /// In id, this message translates to:
  /// **'Buat Lelang'**
  String get catalogCreateAuctionSubmit;

  /// No description provided for @catalogCreateAuctionSuccess.
  ///
  /// In id, this message translates to:
  /// **'Lelang sedang dibuat. Lihat progres di marketplace.'**
  String get catalogCreateAuctionSuccess;

  /// No description provided for @catalogCreateAuctionSellerProfileBody.
  ///
  /// In id, this message translates to:
  /// **'Untuk membuat lelang, kamu perlu membuat seller profile terlebih dahulu.'**
  String get catalogCreateAuctionSellerProfileBody;

  /// No description provided for @catalogCreateAuctionAccessSellerProfile.
  ///
  /// In id, this message translates to:
  /// **'Buat seller profile dulu untuk membuat lelang.'**
  String get catalogCreateAuctionAccessSellerProfile;

  /// No description provided for @catalogCreateAuctionAccessExpired.
  ///
  /// In id, this message translates to:
  /// **'Langganan seller Anda sudah berakhir. Perpanjang dulu untuk membuat lelang.'**
  String get catalogCreateAuctionAccessExpired;

  /// No description provided for @catalogCreateAuctionAccessInactive.
  ///
  /// In id, this message translates to:
  /// **'Langganan seller belum aktif. Aktifkan dulu untuk membuat lelang.'**
  String get catalogCreateAuctionAccessInactive;

  /// No description provided for @catalogCreateAuctionSubscriptionExpiredBody.
  ///
  /// In id, this message translates to:
  /// **'Aktifkan kembali langganan seller agar bisa membuat lelang di mobile.'**
  String get catalogCreateAuctionSubscriptionExpiredBody;

  /// No description provided for @catalogCreateAuctionSubscriptionInactiveBody.
  ///
  /// In id, this message translates to:
  /// **'Aktifkan langganan seller agar bisa membuat lelang di mobile.'**
  String get catalogCreateAuctionSubscriptionInactiveBody;

  /// No description provided for @catalogCreateAuctionKoiRequired.
  ///
  /// In id, this message translates to:
  /// **'Detail koi wajib diisi untuk lelang'**
  String get catalogCreateAuctionKoiRequired;

  /// No description provided for @catalogCreateAuctionOpeningBidNegative.
  ///
  /// In id, this message translates to:
  /// **'Harga awal tidak boleh negatif.'**
  String get catalogCreateAuctionOpeningBidNegative;

  /// No description provided for @catalogCreateAuctionBidIncrementInvalid.
  ///
  /// In id, this message translates to:
  /// **'Kenaikan bid harus lebih dari 0.'**
  String get catalogCreateAuctionBidIncrementInvalid;

  /// No description provided for @catalogCreateAuctionBuyNowFloor.
  ///
  /// In id, this message translates to:
  /// **'Beli Sekarang minimal harga awal + 1x kenaikan bid.'**
  String get catalogCreateAuctionBuyNowFloor;

  /// No description provided for @catalogCreateAuctionEndMissing.
  ///
  /// In id, this message translates to:
  /// **'Pilih waktu berakhir lelang.'**
  String get catalogCreateAuctionEndMissing;

  /// No description provided for @catalogCreateAuctionResetEndInvalidStart.
  ///
  /// In id, this message translates to:
  /// **'Pilih waktu mulai terjadwal yang valid dulu, lalu atur waktu berakhir.'**
  String get catalogCreateAuctionResetEndInvalidStart;

  /// No description provided for @catalogCreateAuctionResetEndUsePicker.
  ///
  /// In id, this message translates to:
  /// **'Atur waktu berakhir lewat pemilih waktu.'**
  String get catalogCreateAuctionResetEndUsePicker;

  /// No description provided for @catalogCreateAuctionStartTimeTitle.
  ///
  /// In id, this message translates to:
  /// **'Waktu Mulai *'**
  String get catalogCreateAuctionStartTimeTitle;

  /// No description provided for @catalogCreateAuctionStartNow.
  ///
  /// In id, this message translates to:
  /// **'Mulai Sekarang'**
  String get catalogCreateAuctionStartNow;

  /// No description provided for @catalogCreateAuctionSchedule.
  ///
  /// In id, this message translates to:
  /// **'Jadwalkan'**
  String get catalogCreateAuctionSchedule;

  /// No description provided for @catalogCreateAuctionScheduledStartLabel.
  ///
  /// In id, this message translates to:
  /// **'Waktu Mulai Terjadwal (WIB) *'**
  String get catalogCreateAuctionScheduledStartLabel;

  /// No description provided for @catalogCreateAuctionEndTimeTitle.
  ///
  /// In id, this message translates to:
  /// **'Waktu Berakhir *'**
  String get catalogCreateAuctionEndTimeTitle;

  /// No description provided for @catalogCreateAuctionEndTimeLabel.
  ///
  /// In id, this message translates to:
  /// **'Waktu Berakhir (WIB) *'**
  String get catalogCreateAuctionEndTimeLabel;

  /// No description provided for @catalogCreateAuctionEndTimePlaceholder.
  ///
  /// In id, this message translates to:
  /// **'Pilih tanggal dan waktu berakhir'**
  String get catalogCreateAuctionEndTimePlaceholder;

  /// No description provided for @catalogCreateAuctionDateTimePlaceholder.
  ///
  /// In id, this message translates to:
  /// **'Pilih tanggal dan waktu'**
  String get catalogCreateAuctionDateTimePlaceholder;

  /// No description provided for @auctionEndTimeHint.
  ///
  /// In id, this message translates to:
  /// **'Durasi lelang maksimal 4 hari. Kamu dapat memilih waktu berakhir hingga pukul 23:59 pada tanggal terakhir yang tersedia.'**
  String get auctionEndTimeHint;

  /// No description provided for @auctionDurationPreview.
  ///
  /// In id, this message translates to:
  /// **'Durasi: {duration}'**
  String auctionDurationPreview(String duration);

  /// No description provided for @auctionTimingStartMissing.
  ///
  /// In id, this message translates to:
  /// **'Pilih waktu mulai lelang.'**
  String get auctionTimingStartMissing;

  /// No description provided for @auctionTimingStartNotFuture.
  ///
  /// In id, this message translates to:
  /// **'Waktu mulai harus di masa depan.'**
  String get auctionTimingStartNotFuture;

  /// No description provided for @auctionTimingStartBeyondHorizon.
  ///
  /// In id, this message translates to:
  /// **'Waktu mulai tidak boleh lebih dari 30 hari dari sekarang.'**
  String get auctionTimingStartBeyondHorizon;

  /// No description provided for @auctionTimingEndNotAfterStart.
  ///
  /// In id, this message translates to:
  /// **'Waktu berakhir harus setelah waktu mulai.'**
  String get auctionTimingEndNotAfterStart;

  /// No description provided for @auctionTimingDurationTooShort.
  ///
  /// In id, this message translates to:
  /// **'Durasi lelang minimal 1 menit.'**
  String get auctionTimingDurationTooShort;

  /// No description provided for @auctionTimingDurationTooLong.
  ///
  /// In id, this message translates to:
  /// **'Durasi lelang maksimal 4 hari.'**
  String get auctionTimingDurationTooLong;

  /// No description provided for @auctionDurationDaysHours.
  ///
  /// In id, this message translates to:
  /// **'{days} hari {hours} jam'**
  String auctionDurationDaysHours(int days, int hours);

  /// No description provided for @auctionDurationHoursMinutes.
  ///
  /// In id, this message translates to:
  /// **'{hours} jam {minutes} menit'**
  String auctionDurationHoursMinutes(int hours, int minutes);

  /// No description provided for @auctionDurationMinutes.
  ///
  /// In id, this message translates to:
  /// **'{minutes} menit'**
  String auctionDurationMinutes(int minutes);

  /// No description provided for @auctionTimePickerTitle.
  ///
  /// In id, this message translates to:
  /// **'Pilih Waktu (WIB)'**
  String get auctionTimePickerTitle;

  /// No description provided for @auctionRelistAppBar.
  ///
  /// In id, this message translates to:
  /// **'Relist Lelang'**
  String get auctionRelistAppBar;

  /// No description provided for @auctionRelistIntro.
  ///
  /// In id, this message translates to:
  /// **'Relist = publish ulang dengan jadwal dan harga baru. Lelang langsung tayang sesuai mode mulai yang dipilih.'**
  String get auctionRelistIntro;

  /// No description provided for @auctionRelistOpeningBidInvalid.
  ///
  /// In id, this message translates to:
  /// **'Harga awal dan kenaikan bid harus berupa angka.'**
  String get auctionRelistOpeningBidInvalid;

  /// No description provided for @auctionRelistBuyNowInvalid.
  ///
  /// In id, this message translates to:
  /// **'Harga Beli Sekarang harus berupa angka bila diisi.'**
  String get auctionRelistBuyNowInvalid;

  /// No description provided for @auctionRelistFailed.
  ///
  /// In id, this message translates to:
  /// **'Lelang ini tidak bisa direlist.'**
  String get auctionRelistFailed;

  /// No description provided for @auctionRelistOpeningBidNumber.
  ///
  /// In id, this message translates to:
  /// **'Harga awal harus berupa angka'**
  String get auctionRelistOpeningBidNumber;

  /// No description provided for @auctionRelistBidIncrementNumber.
  ///
  /// In id, this message translates to:
  /// **'Kenaikan bid harus berupa angka'**
  String get auctionRelistBidIncrementNumber;

  /// No description provided for @auctionRelistBuyNowNumber.
  ///
  /// In id, this message translates to:
  /// **'Harga Beli Sekarang harus berupa angka'**
  String get auctionRelistBuyNowNumber;

  /// No description provided for @auctionRelistStartPlaceholder.
  ///
  /// In id, this message translates to:
  /// **'Pilih waktu mulai (WIB)'**
  String get auctionRelistStartPlaceholder;

  /// No description provided for @auctionRelistStartSelected.
  ///
  /// In id, this message translates to:
  /// **'Mulai: {time}'**
  String auctionRelistStartSelected(String time);

  /// No description provided for @auctionRelistEndPlaceholder.
  ///
  /// In id, this message translates to:
  /// **'Pilih waktu berakhir (WIB)'**
  String get auctionRelistEndPlaceholder;

  /// No description provided for @auctionRelistEndSelected.
  ///
  /// In id, this message translates to:
  /// **'Berakhir: {time}'**
  String auctionRelistEndSelected(String time);

  /// No description provided for @auctionRelistSubmit.
  ///
  /// In id, this message translates to:
  /// **'Relist & Tayangkan'**
  String get auctionRelistSubmit;

  /// No description provided for @sellerAuctionsTitle.
  ///
  /// In id, this message translates to:
  /// **'Lelang Saya'**
  String get sellerAuctionsTitle;

  /// No description provided for @sellerAuctionsRefreshTooltip.
  ///
  /// In id, this message translates to:
  /// **'Segarkan'**
  String get sellerAuctionsRefreshTooltip;

  /// No description provided for @sellerAuctionsCreateAction.
  ///
  /// In id, this message translates to:
  /// **'Buat Lelang'**
  String get sellerAuctionsCreateAction;

  /// No description provided for @sellerAuctionsCancelDialogTitle.
  ///
  /// In id, this message translates to:
  /// **'Batalkan lelang'**
  String get sellerAuctionsCancelDialogTitle;

  /// No description provided for @sellerAuctionsCancelDialogBody.
  ///
  /// In id, this message translates to:
  /// **'Batalkan lelang ini? Backend akan menentukan apakah tindakan ini diizinkan.'**
  String get sellerAuctionsCancelDialogBody;

  /// No description provided for @sellerAuctionsCancelAction.
  ///
  /// In id, this message translates to:
  /// **'Batalkan'**
  String get sellerAuctionsCancelAction;

  /// No description provided for @sellerAuctionsLoadMore.
  ///
  /// In id, this message translates to:
  /// **'Muat lebih banyak'**
  String get sellerAuctionsLoadMore;

  /// No description provided for @sellerAuctionsChipEditable.
  ///
  /// In id, this message translates to:
  /// **'Bisa diedit'**
  String get sellerAuctionsChipEditable;

  /// No description provided for @sellerAuctionsChipShippingEditable.
  ///
  /// In id, this message translates to:
  /// **'Pengiriman bisa diubah'**
  String get sellerAuctionsChipShippingEditable;

  /// No description provided for @sellerAuctionsChipRelistable.
  ///
  /// In id, this message translates to:
  /// **'Bisa direlist'**
  String get sellerAuctionsChipRelistable;

  /// No description provided for @sellerAuctionsChipNeedsAction.
  ///
  /// In id, this message translates to:
  /// **'Butuh tindakan'**
  String get sellerAuctionsChipNeedsAction;

  /// No description provided for @sellerAuctionsMenuDetail.
  ///
  /// In id, this message translates to:
  /// **'Lihat detail'**
  String get sellerAuctionsMenuDetail;

  /// No description provided for @sellerAuctionsMenuEdit.
  ///
  /// In id, this message translates to:
  /// **'Ubah'**
  String get sellerAuctionsMenuEdit;

  /// No description provided for @sellerAuctionsMenuRelist.
  ///
  /// In id, this message translates to:
  /// **'Relist'**
  String get sellerAuctionsMenuRelist;

  /// No description provided for @sellerAuctionsOpeningBid.
  ///
  /// In id, this message translates to:
  /// **'Harga awal {amount}'**
  String sellerAuctionsOpeningBid(String amount);

  /// No description provided for @sellerAuctionsCurrentBid.
  ///
  /// In id, this message translates to:
  /// **'Terkini {amount}'**
  String sellerAuctionsCurrentBid(String amount);

  /// No description provided for @sellerAuctionsWaitingWinner.
  ///
  /// In id, this message translates to:
  /// **'Menunggu penyelesaian dari pemenang'**
  String get sellerAuctionsWaitingWinner;

  /// No description provided for @sellerAuctionsTimelineLapsed.
  ///
  /// In id, this message translates to:
  /// **'Kadaluarsa — jadwalkan ulang'**
  String get sellerAuctionsTimelineLapsed;

  /// No description provided for @sellerAuctionsTimelineScheduled.
  ///
  /// In id, this message translates to:
  /// **'Dimulai {time}'**
  String sellerAuctionsTimelineScheduled(String time);

  /// No description provided for @sellerAuctionsTimelineEnded.
  ///
  /// In id, this message translates to:
  /// **'Berakhir {time}'**
  String sellerAuctionsTimelineEnded(String time);

  /// No description provided for @sellerAuctionsTimelineSettleBefore.
  ///
  /// In id, this message translates to:
  /// **'Selesaikan sebelum {time}'**
  String sellerAuctionsTimelineSettleBefore(String time);

  /// No description provided for @sellerAuctionsTimelineHistory.
  ///
  /// In id, this message translates to:
  /// **'Riwayat {time}'**
  String sellerAuctionsTimelineHistory(String time);

  /// No description provided for @myBidsTitle.
  ///
  /// In id, this message translates to:
  /// **'Bid Saya'**
  String get myBidsTitle;

  /// No description provided for @myBidsEmptyTitle.
  ///
  /// In id, this message translates to:
  /// **'Belum ada lelang aktif yang kamu bid'**
  String get myBidsEmptyTitle;

  /// No description provided for @myBidsEmptySubtitle.
  ///
  /// In id, this message translates to:
  /// **'Auction yang kamu bid dan masih berjalan akan muncul di sini. Auction yang sudah selesai tidak ditampilkan.'**
  String get myBidsEmptySubtitle;

  /// No description provided for @myBidsRank.
  ///
  /// In id, this message translates to:
  /// **'Peringkat {rank}'**
  String myBidsRank(int rank);

  /// No description provided for @myBidsYourBid.
  ///
  /// In id, this message translates to:
  /// **'Bid saya {amount}'**
  String myBidsYourBid(String amount);

  /// No description provided for @myBidsStatusLeading.
  ///
  /// In id, this message translates to:
  /// **'Kamu memimpin'**
  String get myBidsStatusLeading;

  /// No description provided for @myBidsStatusOutbid.
  ///
  /// In id, this message translates to:
  /// **'Bid terlewati'**
  String get myBidsStatusOutbid;

  /// No description provided for @myBidsStatusLost.
  ///
  /// In id, this message translates to:
  /// **'Kamu tidak menang'**
  String get myBidsStatusLost;

  /// No description provided for @myBidsStatusUnknown.
  ///
  /// In id, this message translates to:
  /// **'Status tidak diketahui'**
  String get myBidsStatusUnknown;

  /// No description provided for @auctionTimeLeft.
  ///
  /// In id, this message translates to:
  /// **'Sisa waktu'**
  String get auctionTimeLeft;

  /// No description provided for @auctionBidHistoryTitle.
  ///
  /// In id, this message translates to:
  /// **'Riwayat Bid ({count})'**
  String auctionBidHistoryTitle(int count);

  /// No description provided for @auctionBidHistoryEmpty.
  ///
  /// In id, this message translates to:
  /// **'Belum ada bid'**
  String get auctionBidHistoryEmpty;

  /// No description provided for @auctionOpenBidLabel.
  ///
  /// In id, this message translates to:
  /// **'Bid Terbuka'**
  String get auctionOpenBidLabel;

  /// No description provided for @auctionBidIncrementLabel.
  ///
  /// In id, this message translates to:
  /// **'Kenaikan Bid'**
  String get auctionBidIncrementLabel;

  /// No description provided for @auctionCurrentBidLabel.
  ///
  /// In id, this message translates to:
  /// **'Bid Saat Ini'**
  String get auctionCurrentBidLabel;

  /// No description provided for @auctionBuyNowLabel.
  ///
  /// In id, this message translates to:
  /// **'Beli Sekarang'**
  String get auctionBuyNowLabel;

  /// No description provided for @auctionBidCountLabel.
  ///
  /// In id, this message translates to:
  /// **'Jumlah Bid'**
  String get auctionBidCountLabel;

  /// No description provided for @auctionClaimNow.
  ///
  /// In id, this message translates to:
  /// **'Klaim Sekarang'**
  String get auctionClaimNow;

  /// No description provided for @auctionMainActionCancelled.
  ///
  /// In id, this message translates to:
  /// **'Lelang Dibatalkan'**
  String get auctionMainActionCancelled;

  /// No description provided for @auctionOutcomeSold.
  ///
  /// In id, this message translates to:
  /// **'Terjual'**
  String get auctionOutcomeSold;

  /// No description provided for @auctionNoWinnerLabel.
  ///
  /// In id, this message translates to:
  /// **'Tidak Ada Pemenang'**
  String get auctionNoWinnerLabel;

  /// No description provided for @auctionMainActionLapsed.
  ///
  /// In id, this message translates to:
  /// **'Lelang Kedaluarsa'**
  String get auctionMainActionLapsed;

  /// No description provided for @auctionPlaceBid.
  ///
  /// In id, this message translates to:
  /// **'Pasang Bid'**
  String get auctionPlaceBid;

  /// No description provided for @auctionBrowseOther.
  ///
  /// In id, this message translates to:
  /// **'Lihat Lelang Lain'**
  String get auctionBrowseOther;

  /// No description provided for @auctionCancelDialogTitle.
  ///
  /// In id, this message translates to:
  /// **'Batalkan Lelang'**
  String get auctionCancelDialogTitle;

  /// No description provided for @auctionCancelDialogBody.
  ///
  /// In id, this message translates to:
  /// **'Apakah Anda yakin ingin membatalkan lelang ini?'**
  String get auctionCancelDialogBody;

  /// No description provided for @commerceProductDetailTitle.
  ///
  /// In id, this message translates to:
  /// **'Detail Produk'**
  String get commerceProductDetailTitle;

  /// No description provided for @auctionOtherFromSeller.
  ///
  /// In id, this message translates to:
  /// **'Lelang Lainnya dari Penjual'**
  String get auctionOtherFromSeller;

  /// No description provided for @auctionSimilar.
  ///
  /// In id, this message translates to:
  /// **'Lelang Serupa'**
  String get auctionSimilar;

  /// No description provided for @commerceDetailVariety.
  ///
  /// In id, this message translates to:
  /// **'Varietas'**
  String get commerceDetailVariety;

  /// No description provided for @commerceDetailSize.
  ///
  /// In id, this message translates to:
  /// **'Ukuran'**
  String get commerceDetailSize;

  /// No description provided for @commerceDetailAge.
  ///
  /// In id, this message translates to:
  /// **'Usia'**
  String get commerceDetailAge;

  /// No description provided for @commerceDetailGender.
  ///
  /// In id, this message translates to:
  /// **'Kelamin'**
  String get commerceDetailGender;

  /// No description provided for @commerceDetailPreparationTime.
  ///
  /// In id, this message translates to:
  /// **'Waktu persiapan'**
  String get commerceDetailPreparationTime;

  /// No description provided for @commerceDetailReadyEstimate.
  ///
  /// In id, this message translates to:
  /// **'Estimasi siap kirim: {duration}'**
  String commerceDetailReadyEstimate(String duration);

  /// No description provided for @commerceDetailReadyNote.
  ///
  /// In id, this message translates to:
  /// **'Estimasi maksimal, penjual bisa kirim lebih cepat'**
  String get commerceDetailReadyNote;

  /// No description provided for @auctionCountdownStartsIn.
  ///
  /// In id, this message translates to:
  /// **'Dimulai dalam'**
  String get auctionCountdownStartsIn;

  /// No description provided for @auctionCountdownEndsIn.
  ///
  /// In id, this message translates to:
  /// **'Berakhir dalam'**
  String get auctionCountdownEndsIn;

  /// No description provided for @auctionCountdownStarted.
  ///
  /// In id, this message translates to:
  /// **'Dimulai'**
  String get auctionCountdownStarted;

  /// No description provided for @auctionTimeLeftShort.
  ///
  /// In id, this message translates to:
  /// **'tersisa'**
  String get auctionTimeLeftShort;

  /// No description provided for @auctionStartingBid.
  ///
  /// In id, this message translates to:
  /// **'Mulai {amount}'**
  String auctionStartingBid(String amount);

  /// No description provided for @auctionWinnerLabel.
  ///
  /// In id, this message translates to:
  /// **'Pemenang'**
  String get auctionWinnerLabel;

  /// No description provided for @auctionSettlementBuyPrice.
  ///
  /// In id, this message translates to:
  /// **'Harga Beli'**
  String get auctionSettlementBuyPrice;

  /// No description provided for @auctionSettlementBid.
  ///
  /// In id, this message translates to:
  /// **'Bid'**
  String get auctionSettlementBid;

  /// No description provided for @auctionWaitingPaymentFromBuyer.
  ///
  /// In id, this message translates to:
  /// **'Menunggu pembayaran dari pembeli'**
  String get auctionWaitingPaymentFromBuyer;

  /// No description provided for @auctionWaitingPaymentFromWinner.
  ///
  /// In id, this message translates to:
  /// **'Menunggu pembayaran dari pemenang'**
  String get auctionWaitingPaymentFromWinner;

  /// No description provided for @auctionSettleBeforeLabel.
  ///
  /// In id, this message translates to:
  /// **'Selesaikan sebelum:'**
  String get auctionSettleBeforeLabel;

  /// No description provided for @auctionPaymentInProgress.
  ///
  /// In id, this message translates to:
  /// **'Pembayaran sedang diproses'**
  String get auctionPaymentInProgress;

  /// No description provided for @auctionPaymentProcessed.
  ///
  /// In id, this message translates to:
  /// **'Pembayaran Diproses'**
  String get auctionPaymentProcessed;

  /// No description provided for @auctionActionModalTitle.
  ///
  /// In id, this message translates to:
  /// **'Tawar Lelang'**
  String get auctionActionModalTitle;

  /// No description provided for @auctionBidAmountIntegerError.
  ///
  /// In id, this message translates to:
  /// **'Nominal bid harus bilangan bulat rupiah (tanpa desimal).'**
  String get auctionBidAmountIntegerError;

  /// No description provided for @auctionBidBelowMinimum.
  ///
  /// In id, this message translates to:
  /// **'Bid di bawah minimum. Masukkan minimal {amount}.'**
  String auctionBidBelowMinimum(String amount);

  /// No description provided for @auctionBidMinimumInfo.
  ///
  /// In id, this message translates to:
  /// **'Bid terendah: {amount}'**
  String auctionBidMinimumInfo(String amount);

  /// No description provided for @auctionBidConfirmTitle.
  ///
  /// In id, this message translates to:
  /// **'Konfirmasi Penawaran'**
  String get auctionBidConfirmTitle;

  /// No description provided for @auctionBidConfirmIntro.
  ///
  /// In id, this message translates to:
  /// **'Kamu akan menawar sebesar'**
  String get auctionBidConfirmIntro;

  /// No description provided for @auctionBidConsequence.
  ///
  /// In id, this message translates to:
  /// **'Jika Anda menang dan tidak membayar, akun Anda dapat dibatasi'**
  String get auctionBidConsequence;

  /// No description provided for @auctionBidConfirmAction.
  ///
  /// In id, this message translates to:
  /// **'Konfirmasi'**
  String get auctionBidConfirmAction;

  /// No description provided for @auctionBidMinimumLabel.
  ///
  /// In id, this message translates to:
  /// **'Bid Terendah'**
  String get auctionBidMinimumLabel;

  /// No description provided for @auctionBidAmountLabel.
  ///
  /// In id, this message translates to:
  /// **'Masukkan Jumlah Bid'**
  String get auctionBidAmountLabel;

  /// No description provided for @auctionBuyNowAction.
  ///
  /// In id, this message translates to:
  /// **'Beli Sekarang - {amount}'**
  String auctionBuyNowAction(String amount);

  /// No description provided for @auctionLeaderLabel.
  ///
  /// In id, this message translates to:
  /// **'Kamu memimpin lelang'**
  String get auctionLeaderLabel;

  /// No description provided for @auctionLeaderRankOneMessage.
  ///
  /// In id, this message translates to:
  /// **'Peringkat 1 — posisi masih bisa berubah sampai lelang berakhir'**
  String get auctionLeaderRankOneMessage;

  /// No description provided for @auctionLeaderMessage.
  ///
  /// In id, this message translates to:
  /// **'Bid kamu saat ini adalah yang tertinggi — posisi masih bisa berubah'**
  String get auctionLeaderMessage;

  /// No description provided for @auctionOutbidRank.
  ///
  /// In id, this message translates to:
  /// **'Kamu berada di peringkat {rank}'**
  String auctionOutbidRank(int rank);

  /// No description provided for @auctionOutbidMessage.
  ///
  /// In id, this message translates to:
  /// **'Bid kamu telah terlewati'**
  String get auctionOutbidMessage;

  /// No description provided for @auctionOutbidHighest.
  ///
  /// In id, this message translates to:
  /// **'Harga tertinggi saat ini {amount} — lelang masih berjalan'**
  String auctionOutbidHighest(String amount);

  /// No description provided for @auctionNoBidLabel.
  ///
  /// In id, this message translates to:
  /// **'Belum Bid'**
  String get auctionNoBidLabel;

  /// No description provided for @auctionNoBidMessage.
  ///
  /// In id, this message translates to:
  /// **'Anda belum memasang bid pada lelang ini'**
  String get auctionNoBidMessage;

  /// No description provided for @auctionYourBidLine.
  ///
  /// In id, this message translates to:
  /// **'Bid: {amount}'**
  String auctionYourBidLine(String amount);

  /// No description provided for @auctionYourBidShort.
  ///
  /// In id, this message translates to:
  /// **'Bid kamu: {amount}'**
  String auctionYourBidShort(String amount);

  /// No description provided for @auctionBidAgain.
  ///
  /// In id, this message translates to:
  /// **'Pasang Bid Lagi'**
  String get auctionBidAgain;

  /// No description provided for @auctionCancelledBody.
  ///
  /// In id, this message translates to:
  /// **'Lelang ini telah dibatalkan oleh penjual'**
  String get auctionCancelledBody;

  /// No description provided for @auctionWinnerTitleTrophy.
  ///
  /// In id, this message translates to:
  /// **'🏆 Anda Menang!'**
  String get auctionWinnerTitleTrophy;

  /// No description provided for @auctionMustSettleWithin.
  ///
  /// In id, this message translates to:
  /// **'Harus diselesaikan dalam'**
  String get auctionMustSettleWithin;

  /// No description provided for @auctionWinnerDetail.
  ///
  /// In id, this message translates to:
  /// **'Bid Menang: {amount} • Selesaikan sebelum: {time}'**
  String auctionWinnerDetail(String amount, String time);

  /// No description provided for @auctionWinnerWarning.
  ///
  /// In id, this message translates to:
  /// **'Jika tidak, Anda dapat dikenai pembatasan akun'**
  String get auctionWinnerWarning;

  /// No description provided for @auctionWinnerPaying.
  ///
  /// In id, this message translates to:
  /// **'Pemenang sedang menyelesaikan pembayaran'**
  String get auctionWinnerPaying;

  /// No description provided for @auctionWinnerTitle.
  ///
  /// In id, this message translates to:
  /// **'Selamat! Anda Menang! 🎉'**
  String get auctionWinnerTitle;

  /// No description provided for @auctionWinnerAmountBody.
  ///
  /// In id, this message translates to:
  /// **'Menang di {amount} - Lanjut ke pembayaran untuk amankan'**
  String auctionWinnerAmountBody(String amount);

  /// No description provided for @auctionEndedLabel.
  ///
  /// In id, this message translates to:
  /// **'Lelang telah berakhir'**
  String get auctionEndedLabel;

  /// No description provided for @auctionFinalPriceLine.
  ///
  /// In id, this message translates to:
  /// **'Harga akhir: {amount}'**
  String auctionFinalPriceLine(String amount);

  /// No description provided for @auctionFinalRankSuffix.
  ///
  /// In id, this message translates to:
  /// **' — Peringkat kamu: {rank}'**
  String auctionFinalRankSuffix(int rank);

  /// No description provided for @auctionEndedSoldTitle.
  ///
  /// In id, this message translates to:
  /// **'Lelang Berakhir - Terjual'**
  String get auctionEndedSoldTitle;

  /// No description provided for @auctionEndedSoldBody.
  ///
  /// In id, this message translates to:
  /// **'Lelang ini telah terjual'**
  String get auctionEndedSoldBody;

  /// No description provided for @auctionEndedNoWinnerTitle.
  ///
  /// In id, this message translates to:
  /// **'Lelang Berakhir - Tidak Ada Pemenang'**
  String get auctionEndedNoWinnerTitle;

  /// No description provided for @auctionEndedNoWinnerBody.
  ///
  /// In id, this message translates to:
  /// **'Lelang ini berakhir tanpa bid yang memenuhi syarat'**
  String get auctionEndedNoWinnerBody;

  /// No description provided for @auctionLapsedTitle.
  ///
  /// In id, this message translates to:
  /// **'Lelang Kedaluwarsa'**
  String get auctionLapsedTitle;

  /// No description provided for @auctionLapsedBody.
  ///
  /// In id, this message translates to:
  /// **'Lelang ini tidak pernah tayang'**
  String get auctionLapsedBody;

  /// No description provided for @auctionEndedTitle.
  ///
  /// In id, this message translates to:
  /// **'Lelang Berakhir'**
  String get auctionEndedTitle;

  /// No description provided for @commerceDetailLoadFailedBody.
  ///
  /// In id, this message translates to:
  /// **'Data belum bisa dimuat. Coba lagi nanti.'**
  String get commerceDetailLoadFailedBody;

  /// No description provided for @savedLabel.
  ///
  /// In id, this message translates to:
  /// **'Tersimpan'**
  String get savedLabel;

  /// No description provided for @forSaleDetailTitle.
  ///
  /// In id, this message translates to:
  /// **'Detail For Sale'**
  String get forSaleDetailTitle;

  /// No description provided for @forSaleLoadFailedTitle.
  ///
  /// In id, this message translates to:
  /// **'Gagal Memuat For Sale'**
  String get forSaleLoadFailedTitle;

  /// No description provided for @forSaleNotFoundTitle.
  ///
  /// In id, this message translates to:
  /// **'For Sale Tidak Ditemukan'**
  String get forSaleNotFoundTitle;

  /// No description provided for @forSaleNotFoundBody.
  ///
  /// In id, this message translates to:
  /// **'For Sale ini mungkin telah dihapus atau ID tidak valid.'**
  String get forSaleNotFoundBody;

  /// No description provided for @forSaleReportOwnError.
  ///
  /// In id, this message translates to:
  /// **'Tidak dapat melaporkan For Sale milik sendiri'**
  String get forSaleReportOwnError;

  /// No description provided for @forSaleOutOfStock.
  ///
  /// In id, this message translates to:
  /// **'Habis'**
  String get forSaleOutOfStock;

  /// No description provided for @forSaleStockAvailable.
  ///
  /// In id, this message translates to:
  /// **'{count} tersedia'**
  String forSaleStockAvailable(int count);

  /// No description provided for @forSaleLastStock.
  ///
  /// In id, this message translates to:
  /// **'Tersisa 1'**
  String get forSaleLastStock;

  /// No description provided for @forSaleOfferSent.
  ///
  /// In id, this message translates to:
  /// **'Penawaran terkirim ke penjual'**
  String get forSaleOfferSent;

  /// No description provided for @forSaleOfferSignInRequired.
  ///
  /// In id, this message translates to:
  /// **'Silakan masuk untuk mengirim penawaran'**
  String get forSaleOfferSignInRequired;

  /// No description provided for @forSaleOfferFailed.
  ///
  /// In id, this message translates to:
  /// **'Gagal mengirim penawaran'**
  String get forSaleOfferFailed;

  /// No description provided for @forSaleOfferFailedRetry.
  ///
  /// In id, this message translates to:
  /// **'Penawaran gagal. Coba lagi.'**
  String get forSaleOfferFailedRetry;

  /// No description provided for @forSaleUnavailable.
  ///
  /// In id, this message translates to:
  /// **'Item sudah tidak tersedia untuk dibeli'**
  String get forSaleUnavailable;

  /// No description provided for @forSaleNegotiateAction.
  ///
  /// In id, this message translates to:
  /// **'Tawar'**
  String get forSaleNegotiateAction;

  /// No description provided for @forSaleBuyNowAction.
  ///
  /// In id, this message translates to:
  /// **'Beli Sekarang'**
  String get forSaleBuyNowAction;

  /// No description provided for @auctionDetailTitle.
  ///
  /// In id, this message translates to:
  /// **'Detail Lelang'**
  String get auctionDetailTitle;

  /// No description provided for @auctionLoadFailedTitle.
  ///
  /// In id, this message translates to:
  /// **'Gagal Memuat Lelang'**
  String get auctionLoadFailedTitle;

  /// No description provided for @auctionConnectionErrorTitle.
  ///
  /// In id, this message translates to:
  /// **'Koneksi Bermasalah'**
  String get auctionConnectionErrorTitle;

  /// No description provided for @auctionConnectionErrorBody.
  ///
  /// In id, this message translates to:
  /// **'Periksa koneksi internet Anda dan coba lagi.'**
  String get auctionConnectionErrorBody;

  /// No description provided for @auctionAccessDeniedTitle.
  ///
  /// In id, this message translates to:
  /// **'Akses Ditolak'**
  String get auctionAccessDeniedTitle;

  /// No description provided for @auctionAccessDeniedBody.
  ///
  /// In id, this message translates to:
  /// **'Anda tidak memiliki akses ke lelang ini.'**
  String get auctionAccessDeniedBody;

  /// No description provided for @auctionEndedAccessTitle.
  ///
  /// In id, this message translates to:
  /// **'Lelang Telah Berakhir'**
  String get auctionEndedAccessTitle;

  /// No description provided for @auctionEndedAccessBody.
  ///
  /// In id, this message translates to:
  /// **'Lelang ini sudah berakhir dan tidak dapat diakses.'**
  String get auctionEndedAccessBody;

  /// No description provided for @auctionNotFoundTitle.
  ///
  /// In id, this message translates to:
  /// **'Lelang Tidak Ditemukan'**
  String get auctionNotFoundTitle;

  /// No description provided for @auctionNotFoundBody.
  ///
  /// In id, this message translates to:
  /// **'Lelang ini mungkin telah dihapus atau ID tidak valid.'**
  String get auctionNotFoundBody;

  /// No description provided for @auctionShareCurrentBid.
  ///
  /// In id, this message translates to:
  /// **'Bid saat ini: {amount}'**
  String auctionShareCurrentBid(String amount);

  /// No description provided for @auctionEmailVerifyBid.
  ///
  /// In id, this message translates to:
  /// **'Verifikasi email Anda untuk menawar atau membeli.'**
  String get auctionEmailVerifyBid;

  /// No description provided for @auctionBidSuccess.
  ///
  /// In id, this message translates to:
  /// **'Bid berhasil! {amount}'**
  String auctionBidSuccess(String amount);

  /// No description provided for @auctionEmailVerifyBidError.
  ///
  /// In id, this message translates to:
  /// **'Verifikasi email kamu diperlukan sebelum menempatkan bid.'**
  String get auctionEmailVerifyBidError;

  /// No description provided for @auctionActionPlaceBidDescription.
  ///
  /// In id, this message translates to:
  /// **'menempatkan bid'**
  String get auctionActionPlaceBidDescription;

  /// No description provided for @auctionBnrPermanentBody.
  ///
  /// In id, this message translates to:
  /// **'Anda tidak dapat mengikuti lelang karena beberapa kali tidak menyelesaikan pembayaran lelang.'**
  String get auctionBnrPermanentBody;

  /// No description provided for @auctionBnrTempUntilBody.
  ///
  /// In id, this message translates to:
  /// **'Anda sementara tidak dapat mengikuti lelang karena pelanggaran BNR. Coba lagi setelah {time}.'**
  String auctionBnrTempUntilBody(String time);

  /// No description provided for @auctionBnrTempBody.
  ///
  /// In id, this message translates to:
  /// **'Anda sementara tidak dapat mengikuti lelang karena pelanggaran BNR.'**
  String get auctionBnrTempBody;

  /// No description provided for @auctionRestrictedTitle.
  ///
  /// In id, this message translates to:
  /// **'Akses Lelang Dibatasi'**
  String get auctionRestrictedTitle;

  /// No description provided for @understoodAction.
  ///
  /// In id, this message translates to:
  /// **'Mengerti'**
  String get understoodAction;

  /// No description provided for @auctionBidFailed.
  ///
  /// In id, this message translates to:
  /// **'Gagal memasang bid. Coba lagi.'**
  String get auctionBidFailed;

  /// No description provided for @auctionLoadFailed.
  ///
  /// In id, this message translates to:
  /// **'Gagal memuat lelang. Coba lagi.'**
  String get auctionLoadFailed;

  /// No description provided for @auctionBidNotStarted.
  ///
  /// In id, this message translates to:
  /// **'Lelang belum dimulai'**
  String get auctionBidNotStarted;

  /// No description provided for @auctionBidOwnAuction.
  ///
  /// In id, this message translates to:
  /// **'Tidak dapat bid pada lelang sendiri'**
  String get auctionBidOwnAuction;

  /// No description provided for @auctionCreateFailed.
  ///
  /// In id, this message translates to:
  /// **'Gagal membuat lelang. Coba lagi.'**
  String get auctionCreateFailed;

  /// No description provided for @auctionUpdateFailed.
  ///
  /// In id, this message translates to:
  /// **'Gagal memperbarui lelang. Coba lagi.'**
  String get auctionUpdateFailed;

  /// No description provided for @auctionCancelFailed.
  ///
  /// In id, this message translates to:
  /// **'Gagal membatalkan lelang. Coba lagi.'**
  String get auctionCancelFailed;

  /// No description provided for @auctionBidPlacedSuccess.
  ///
  /// In id, this message translates to:
  /// **'Bid berhasil ditempatkan'**
  String get auctionBidPlacedSuccess;

  /// No description provided for @auctionCreateSuccess.
  ///
  /// In id, this message translates to:
  /// **'Lelang berhasil dibuat'**
  String get auctionCreateSuccess;

  /// No description provided for @auctionUpdateSuccess.
  ///
  /// In id, this message translates to:
  /// **'Lelang berhasil diperbarui'**
  String get auctionUpdateSuccess;

  /// No description provided for @auctionCancelSuccess.
  ///
  /// In id, this message translates to:
  /// **'Lelang berhasil dibatalkan'**
  String get auctionCancelSuccess;

  /// No description provided for @auctionRelistSuccess.
  ///
  /// In id, this message translates to:
  /// **'Lelang dijadwalkan ulang'**
  String get auctionRelistSuccess;

  /// No description provided for @auctionBuyNowUnavailable.
  ///
  /// In id, this message translates to:
  /// **'Beli Sekarang tidak tersedia'**
  String get auctionBuyNowUnavailable;

  /// No description provided for @auctionSellerInactive.
  ///
  /// In id, this message translates to:
  /// **'Penjual tidak aktif — transaksi tidak dapat dilanjutkan'**
  String get auctionSellerInactive;

  /// No description provided for @auctionCannotBuyOwn.
  ///
  /// In id, this message translates to:
  /// **'Anda tidak dapat membeli lelang Anda sendiri'**
  String get auctionCannotBuyOwn;

  /// No description provided for @auctionAlreadyEnded.
  ///
  /// In id, this message translates to:
  /// **'Lelang sudah berakhir'**
  String get auctionAlreadyEnded;

  /// No description provided for @auctionNotActive.
  ///
  /// In id, this message translates to:
  /// **'Lelang tidak aktif'**
  String get auctionNotActive;

  /// No description provided for @auctionNotWinner.
  ///
  /// In id, this message translates to:
  /// **'Anda bukan pemenang lelang ini'**
  String get auctionNotWinner;

  /// No description provided for @auctionCheckoutNoProduct.
  ///
  /// In id, this message translates to:
  /// **'Tidak dapat melanjutkan checkout. Lelang ini tidak terhubung ke produk.'**
  String get auctionCheckoutNoProduct;

  /// No description provided for @chatListTitle.
  ///
  /// In id, this message translates to:
  /// **'Pesan'**
  String get chatListTitle;

  /// No description provided for @chatListMarkAllRead.
  ///
  /// In id, this message translates to:
  /// **'Tandai semua telah dibaca'**
  String get chatListMarkAllRead;

  /// No description provided for @chatListSearchHint.
  ///
  /// In id, this message translates to:
  /// **'Cari chat...'**
  String get chatListSearchHint;

  /// No description provided for @chatEmailVerifyNewConversation.
  ///
  /// In id, this message translates to:
  /// **'Verifikasi email Anda untuk memulai percakapan baru.'**
  String get chatEmailVerifyNewConversation;

  /// No description provided for @chatListDeleteAction.
  ///
  /// In id, this message translates to:
  /// **'Hapus chat'**
  String get chatListDeleteAction;

  /// No description provided for @chatListMarkAllReadSuccess.
  ///
  /// In id, this message translates to:
  /// **'Semua chat ditandai sudah dibaca'**
  String get chatListMarkAllReadSuccess;

  /// No description provided for @chatListDeleteTitle.
  ///
  /// In id, this message translates to:
  /// **'Hapus chat?'**
  String get chatListDeleteTitle;

  /// No description provided for @chatListDeleteBody.
  ///
  /// In id, this message translates to:
  /// **'Ini akan menghapus chat untuk Anda. Orang lain masih dapat melihatnya.'**
  String get chatListDeleteBody;

  /// No description provided for @chatListDeleteConfirm.
  ///
  /// In id, this message translates to:
  /// **'Hapus'**
  String get chatListDeleteConfirm;

  /// No description provided for @chatDialogCancel.
  ///
  /// In id, this message translates to:
  /// **'Batal'**
  String get chatDialogCancel;

  /// No description provided for @chatListDeleted.
  ///
  /// In id, this message translates to:
  /// **'Chat dihapus'**
  String get chatListDeleted;

  /// No description provided for @chatListDeleteFailed.
  ///
  /// In id, this message translates to:
  /// **'Gagal menghapus chat. Silakan coba lagi.'**
  String get chatListDeleteFailed;

  /// No description provided for @chatListUserIdUnavailable.
  ///
  /// In id, this message translates to:
  /// **'User ID tidak tersedia'**
  String get chatListUserIdUnavailable;

  /// No description provided for @newChatTitle.
  ///
  /// In id, this message translates to:
  /// **'Pilih Kontak'**
  String get newChatTitle;

  /// No description provided for @newChatLoginRequired.
  ///
  /// In id, this message translates to:
  /// **'Silakan masuk terlebih dahulu'**
  String get newChatLoginRequired;

  /// No description provided for @newChatSearchHint.
  ///
  /// In id, this message translates to:
  /// **'Cari nama atau nama pengguna...'**
  String get newChatSearchHint;

  /// No description provided for @newChatSearchClear.
  ///
  /// In id, this message translates to:
  /// **'Bersihkan'**
  String get newChatSearchClear;

  /// No description provided for @newChatEmptyTitle.
  ///
  /// In id, this message translates to:
  /// **'Cari pengguna untuk memulai chat'**
  String get newChatEmptyTitle;

  /// No description provided for @newChatEmptyBody.
  ///
  /// In id, this message translates to:
  /// **'Ketik nama atau nama pengguna'**
  String get newChatEmptyBody;

  /// No description provided for @newChatErrorTitle.
  ///
  /// In id, this message translates to:
  /// **'Gagal mencari pengguna'**
  String get newChatErrorTitle;

  /// No description provided for @newChatNoResultsTitle.
  ///
  /// In id, this message translates to:
  /// **'Pengguna tidak ditemukan'**
  String get newChatNoResultsTitle;

  /// No description provided for @newChatNoResultsBody.
  ///
  /// In id, this message translates to:
  /// **'Coba kata kunci lain'**
  String get newChatNoResultsBody;

  /// No description provided for @chatSupportLabel.
  ///
  /// In id, this message translates to:
  /// **'Support'**
  String get chatSupportLabel;

  /// No description provided for @chatAgentName.
  ///
  /// In id, this message translates to:
  /// **'Agent: {name}'**
  String chatAgentName(String name);

  /// No description provided for @chatNoMessages.
  ///
  /// In id, this message translates to:
  /// **'Belum ada pesan'**
  String get chatNoMessages;

  /// No description provided for @chatYouPreview.
  ///
  /// In id, this message translates to:
  /// **'You: {preview}'**
  String chatYouPreview(String preview);

  /// No description provided for @chatPreviewPhoto.
  ///
  /// In id, this message translates to:
  /// **'📷 Photo'**
  String get chatPreviewPhoto;

  /// No description provided for @chatPreviewVideo.
  ///
  /// In id, this message translates to:
  /// **'🎥 Video'**
  String get chatPreviewVideo;

  /// No description provided for @chatPreviewFile.
  ///
  /// In id, this message translates to:
  /// **'📎 File'**
  String get chatPreviewFile;

  /// No description provided for @chatPreviewNegotiation.
  ///
  /// In id, this message translates to:
  /// **'💰 Nego'**
  String get chatPreviewNegotiation;

  /// No description provided for @chatPreviewShipping.
  ///
  /// In id, this message translates to:
  /// **'🚚 Ongkir'**
  String get chatPreviewShipping;

  /// No description provided for @chatPreviewMedia.
  ///
  /// In id, this message translates to:
  /// **'📎 Media'**
  String get chatPreviewMedia;

  /// No description provided for @chatReplyingTo.
  ///
  /// In id, this message translates to:
  /// **'Membalas...'**
  String get chatReplyingTo;

  /// No description provided for @chatReplyPreviewPlaceholder.
  ///
  /// In id, this message translates to:
  /// **'Pratinjau isi pesan...'**
  String get chatReplyPreviewPlaceholder;

  /// No description provided for @chatComposerHint.
  ///
  /// In id, this message translates to:
  /// **'Ketik pesan...'**
  String get chatComposerHint;

  /// No description provided for @chatProductMenuTooltip.
  ///
  /// In id, this message translates to:
  /// **'Opsi produk'**
  String get chatProductMenuTooltip;

  /// No description provided for @chatAttachmentFallback.
  ///
  /// In id, this message translates to:
  /// **'Attachment'**
  String get chatAttachmentFallback;

  /// No description provided for @chatSendFailed.
  ///
  /// In id, this message translates to:
  /// **'Gagal terkirim'**
  String get chatSendFailed;

  /// No description provided for @chatSendFailedRetry.
  ///
  /// In id, this message translates to:
  /// **'Gagal terkirim · Coba lagi'**
  String get chatSendFailedRetry;

  /// No description provided for @chatUnknownUser.
  ///
  /// In id, this message translates to:
  /// **'User'**
  String get chatUnknownUser;

  /// No description provided for @chatCannotOpenOwnProduct.
  ///
  /// In id, this message translates to:
  /// **'Anda tidak dapat membuka chat untuk produk Anda sendiri'**
  String get chatCannotOpenOwnProduct;

  /// No description provided for @chatDetailTitle.
  ///
  /// In id, this message translates to:
  /// **'Chat'**
  String get chatDetailTitle;

  /// No description provided for @chatLoading.
  ///
  /// In id, this message translates to:
  /// **'Loading...'**
  String get chatLoading;

  /// No description provided for @chatSupportInfoSemantic.
  ///
  /// In id, this message translates to:
  /// **'Info dukungan'**
  String get chatSupportInfoSemantic;

  /// No description provided for @chatInfoSemantic.
  ///
  /// In id, this message translates to:
  /// **'Info Obrolan'**
  String get chatInfoSemantic;

  /// No description provided for @chatOnline.
  ///
  /// In id, this message translates to:
  /// **'Online'**
  String get chatOnline;

  /// No description provided for @chatFailedLoadMessages.
  ///
  /// In id, this message translates to:
  /// **'Gagal memuat pesan'**
  String get chatFailedLoadMessages;

  /// No description provided for @chatRetry.
  ///
  /// In id, this message translates to:
  /// **'Coba Lagi'**
  String get chatRetry;

  /// No description provided for @chatEmptyThreadBody.
  ///
  /// In id, this message translates to:
  /// **'Kirim pesan untuk memulai percakapan'**
  String get chatEmptyThreadBody;

  /// No description provided for @chatEmailVerifySend.
  ///
  /// In id, this message translates to:
  /// **'Verifikasi email kamu diperlukan sebelum mengirim pesan.'**
  String get chatEmailVerifySend;

  /// No description provided for @chatBlockedCannotSend.
  ///
  /// In id, this message translates to:
  /// **'Tidak dapat mengirim pesan. Anda telah diblokir oleh pengguna ini.'**
  String get chatBlockedCannotSend;

  /// No description provided for @chatSendFailedRetryable.
  ///
  /// In id, this message translates to:
  /// **'Gagal mengirim pesan. Silakan coba lagi.'**
  String get chatSendFailedRetryable;

  /// No description provided for @chatSendFailedShort.
  ///
  /// In id, this message translates to:
  /// **'Gagal mengirim pesan. Coba lagi.'**
  String get chatSendFailedShort;

  /// No description provided for @chatRecoveryFailed.
  ///
  /// In id, this message translates to:
  /// **'Gagal menyinkronkan percakapan setelah koneksi pulih.'**
  String get chatRecoveryFailed;

  /// No description provided for @chatRetryLower.
  ///
  /// In id, this message translates to:
  /// **'Coba lagi'**
  String get chatRetryLower;

  /// No description provided for @chatAttachFirstMessageMedia.
  ///
  /// In id, this message translates to:
  /// **'Kirim pesan pembuka terlebih dahulu untuk melampirkan foto atau video.'**
  String get chatAttachFirstMessageMedia;

  /// No description provided for @chatAttachProduct.
  ///
  /// In id, this message translates to:
  /// **'Lampirkan Produk'**
  String get chatAttachProduct;

  /// No description provided for @chatAttachProductSubtitle.
  ///
  /// In id, this message translates to:
  /// **'For Sale atau Lelang'**
  String get chatAttachProductSubtitle;

  /// No description provided for @chatShippingQuoteAction.
  ///
  /// In id, this message translates to:
  /// **'Penawaran Ongkir'**
  String get chatShippingQuoteAction;

  /// No description provided for @chatShippingQuoteSubtitle.
  ///
  /// In id, this message translates to:
  /// **'Ongkir manual untuk pembeli ini'**
  String get chatShippingQuoteSubtitle;

  /// No description provided for @chatAuctionQuoteLabel.
  ///
  /// In id, this message translates to:
  /// **'Penawaran Lelang'**
  String get chatAuctionQuoteLabel;

  /// No description provided for @chatAttachmentOrderCaption.
  ///
  /// In id, this message translates to:
  /// **'Lampiran pesanan'**
  String get chatAttachmentOrderCaption;

  /// No description provided for @chatAttachmentProductCaption.
  ///
  /// In id, this message translates to:
  /// **'Lampiran produk'**
  String get chatAttachmentProductCaption;

  /// No description provided for @chatOpenProductFailed.
  ///
  /// In id, this message translates to:
  /// **'Gagal membuka produk. Coba lagi.'**
  String get chatOpenProductFailed;

  /// No description provided for @chatOpenForSaleFailed.
  ///
  /// In id, this message translates to:
  /// **'Gagal membuka For Sale. Coba lagi.'**
  String get chatOpenForSaleFailed;

  /// No description provided for @chatOpenCheckoutFailed.
  ///
  /// In id, this message translates to:
  /// **'Gagal membuka checkout'**
  String get chatOpenCheckoutFailed;

  /// No description provided for @chatNegotiationOfferSent.
  ///
  /// In id, this message translates to:
  /// **'Tawaran negosiasi terkirim'**
  String get chatNegotiationOfferSent;

  /// No description provided for @chatNegotiationOfferFailed.
  ///
  /// In id, this message translates to:
  /// **'Gagal mengirim tawaran. Coba lagi.'**
  String get chatNegotiationOfferFailed;

  /// No description provided for @chatReportMessage.
  ///
  /// In id, this message translates to:
  /// **'Laporkan Pesan'**
  String get chatReportMessage;

  /// No description provided for @chatCopyAction.
  ///
  /// In id, this message translates to:
  /// **'Salin'**
  String get chatCopyAction;

  /// No description provided for @chatMessageCopied.
  ///
  /// In id, this message translates to:
  /// **'Pesan disalin'**
  String get chatMessageCopied;

  /// No description provided for @chatReportUser.
  ///
  /// In id, this message translates to:
  /// **'Laporkan Pengguna'**
  String get chatReportUser;

  /// No description provided for @chatBlockAction.
  ///
  /// In id, this message translates to:
  /// **'Blokir'**
  String get chatBlockAction;

  /// No description provided for @chatLoadInfoFailed.
  ///
  /// In id, this message translates to:
  /// **'Gagal memuat info chat'**
  String get chatLoadInfoFailed;

  /// No description provided for @chatCannotReportSelf.
  ///
  /// In id, this message translates to:
  /// **'Tidak dapat melaporkan diri sendiri'**
  String get chatCannotReportSelf;

  /// No description provided for @chatSupportInfoCategory.
  ///
  /// In id, this message translates to:
  /// **'Category: {value}'**
  String chatSupportInfoCategory(String value);

  /// No description provided for @chatSupportInfoStatus.
  ///
  /// In id, this message translates to:
  /// **'Status: {value}'**
  String chatSupportInfoStatus(String value);

  /// No description provided for @chatSupportInfoOrderId.
  ///
  /// In id, this message translates to:
  /// **'ID Pesanan: {id}'**
  String chatSupportInfoOrderId(String id);

  /// No description provided for @chatNotAvailable.
  ///
  /// In id, this message translates to:
  /// **'N/A'**
  String get chatNotAvailable;

  /// No description provided for @chatBlockConfirmTitle.
  ///
  /// In id, this message translates to:
  /// **'Block {name}?'**
  String chatBlockConfirmTitle(String name);

  /// No description provided for @chatBlockConsequenceView.
  ///
  /// In id, this message translates to:
  /// **'Anda tidak akan melihat konten dari pengguna ini'**
  String get chatBlockConsequenceView;

  /// No description provided for @chatBlockConsequenceVisibility.
  ///
  /// In id, this message translates to:
  /// **'Pengguna ini tidak akan dapat melihat konten Anda'**
  String get chatBlockConsequenceVisibility;

  /// No description provided for @chatBlockConsequenceChatHidden.
  ///
  /// In id, this message translates to:
  /// **'Chat dengan pengguna ini akan disembunyikan'**
  String get chatBlockConsequenceChatHidden;

  /// No description provided for @chatBlockConsequenceFollowRemoved.
  ///
  /// In id, this message translates to:
  /// **'Hubungan mengikuti akan dihapus'**
  String get chatBlockConsequenceFollowRemoved;

  /// No description provided for @chatBlockedSuccess.
  ///
  /// In id, this message translates to:
  /// **'{name} telah diblokir'**
  String chatBlockedSuccess(String name);

  /// No description provided for @chatBlockFailed.
  ///
  /// In id, this message translates to:
  /// **'Gagal memblokir. Coba lagi.'**
  String get chatBlockFailed;

  /// No description provided for @chatUnknownDisplayName.
  ///
  /// In id, this message translates to:
  /// **'pengguna ini'**
  String get chatUnknownDisplayName;

  /// No description provided for @chatUnblockedSuccess.
  ///
  /// In id, this message translates to:
  /// **'{name} unblocked'**
  String chatUnblockedSuccess(String name);

  /// No description provided for @chatUnblockFailed.
  ///
  /// In id, this message translates to:
  /// **'Gagal membuka blokir. Coba lagi.'**
  String get chatUnblockFailed;

  /// No description provided for @chatDayToday.
  ///
  /// In id, this message translates to:
  /// **'Hari Ini'**
  String get chatDayToday;

  /// No description provided for @chatDayYesterday.
  ///
  /// In id, this message translates to:
  /// **'Kemarin'**
  String get chatDayYesterday;

  /// No description provided for @discussionReload.
  ///
  /// In id, this message translates to:
  /// **'Muat ulang'**
  String get discussionReload;

  /// No description provided for @discussionTitle.
  ///
  /// In id, this message translates to:
  /// **'Komentar'**
  String get discussionTitle;

  /// No description provided for @discussionTitleWithContent.
  ///
  /// In id, this message translates to:
  /// **'Komentar • {title}'**
  String discussionTitleWithContent(String title);

  /// No description provided for @discussionSellerResponseSent.
  ///
  /// In id, this message translates to:
  /// **'Respons Penjual berhasil dikirim'**
  String get discussionSellerResponseSent;

  /// No description provided for @discussionReplySent.
  ///
  /// In id, this message translates to:
  /// **'Balasan berhasil dikirim'**
  String get discussionReplySent;

  /// No description provided for @discussionCommentSent.
  ///
  /// In id, this message translates to:
  /// **'Komentar berhasil dikirim'**
  String get discussionCommentSent;

  /// No description provided for @discussionEmailVerifyRequired.
  ///
  /// In id, this message translates to:
  /// **'Verifikasi email kamu diperlukan sebelum menulis komentar.'**
  String get discussionEmailVerifyRequired;

  /// No description provided for @discussionSendFailed.
  ///
  /// In id, this message translates to:
  /// **'Gagal mengirim komentar'**
  String get discussionSendFailed;

  /// No description provided for @discussionEmptyTitle.
  ///
  /// In id, this message translates to:
  /// **'Belum ada komentar'**
  String get discussionEmptyTitle;

  /// No description provided for @discussionEmptyBody.
  ///
  /// In id, this message translates to:
  /// **'Jadilah yang pertama berkomentar!'**
  String get discussionEmptyBody;

  /// No description provided for @discussionLoadFailed.
  ///
  /// In id, this message translates to:
  /// **'Gagal memuat komentar'**
  String get discussionLoadFailed;

  /// No description provided for @discussionReplyHint.
  ///
  /// In id, this message translates to:
  /// **'Membalas @{username}...'**
  String discussionReplyHint(String username);

  /// No description provided for @discussionComposerHint.
  ///
  /// In id, this message translates to:
  /// **'Tulis komentar...'**
  String get discussionComposerHint;

  /// No description provided for @discussionReplyBanner.
  ///
  /// In id, this message translates to:
  /// **'Membalas @{username}'**
  String discussionReplyBanner(String username);

  /// No description provided for @discussionEditTitle.
  ///
  /// In id, this message translates to:
  /// **'Edit Komentar'**
  String get discussionEditTitle;

  /// No description provided for @discussionPendingRetry.
  ///
  /// In id, this message translates to:
  /// **'Gagal · Coba lagi'**
  String get discussionPendingRetry;

  /// No description provided for @discussionUpdated.
  ///
  /// In id, this message translates to:
  /// **'Komentar diperbarui'**
  String get discussionUpdated;

  /// No description provided for @discussionEditFailed.
  ///
  /// In id, this message translates to:
  /// **'Gagal mengedit'**
  String get discussionEditFailed;

  /// No description provided for @discussionDeleteTitle.
  ///
  /// In id, this message translates to:
  /// **'Hapus Komentar'**
  String get discussionDeleteTitle;

  /// No description provided for @discussionDeleteMessage.
  ///
  /// In id, this message translates to:
  /// **'Yakin ingin menghapus komentar ini?'**
  String get discussionDeleteMessage;

  /// No description provided for @discussionDeleted.
  ///
  /// In id, this message translates to:
  /// **'Komentar dihapus'**
  String get discussionDeleted;

  /// No description provided for @discussionDeleteOwnOnly.
  ///
  /// In id, this message translates to:
  /// **'Komentar hanya bisa dihapus oleh penulisnya'**
  String get discussionDeleteOwnOnly;

  /// No description provided for @discussionCommentNotFound.
  ///
  /// In id, this message translates to:
  /// **'Komentar tidak ditemukan'**
  String get discussionCommentNotFound;

  /// No description provided for @discussionSessionExpired.
  ///
  /// In id, this message translates to:
  /// **'Sesi Anda telah berakhir. Silakan masuk kembali'**
  String get discussionSessionExpired;

  /// No description provided for @discussionNoConnection.
  ///
  /// In id, this message translates to:
  /// **'Tidak ada koneksi. Periksa jaringan Anda lalu coba lagi'**
  String get discussionNoConnection;

  /// No description provided for @discussionServerError.
  ///
  /// In id, this message translates to:
  /// **'Server sedang bermasalah. Coba lagi nanti'**
  String get discussionServerError;

  /// No description provided for @discussionDeleteFailed.
  ///
  /// In id, this message translates to:
  /// **'Gagal menghapus komentar. Coba lagi'**
  String get discussionDeleteFailed;

  /// No description provided for @commentReply.
  ///
  /// In id, this message translates to:
  /// **'Balas'**
  String get commentReply;

  /// No description provided for @commentSellerBadge.
  ///
  /// In id, this message translates to:
  /// **'Respons Penjual'**
  String get commentSellerBadge;

  /// No description provided for @commentEdited.
  ///
  /// In id, this message translates to:
  /// **'Diedit'**
  String get commentEdited;

  /// No description provided for @commentReportSelf.
  ///
  /// In id, this message translates to:
  /// **'Tidak dapat melaporkan komentar Anda sendiri'**
  String get commentReportSelf;

  /// No description provided for @commentFallbackTitle.
  ///
  /// In id, this message translates to:
  /// **'Comment'**
  String get commentFallbackTitle;

  /// No description provided for @commentLikeFailed.
  ///
  /// In id, this message translates to:
  /// **'Gagal menyukai komentar'**
  String get commentLikeFailed;

  /// No description provided for @commentMaxMedia.
  ///
  /// In id, this message translates to:
  /// **'Maksimal {count} foto/video'**
  String commentMaxMedia(int count);

  /// No description provided for @commercePickerTitle.
  ///
  /// In id, this message translates to:
  /// **'Pilih Produk'**
  String get commercePickerTitle;

  /// No description provided for @commercePickerLoadFailed.
  ///
  /// In id, this message translates to:
  /// **'Gagal memuat produk. Coba lagi.'**
  String get commercePickerLoadFailed;

  /// No description provided for @commercePickerEmptyForSale.
  ///
  /// In id, this message translates to:
  /// **'Belum ada For Sale aktif'**
  String get commercePickerEmptyForSale;

  /// No description provided for @commercePickerCreateNew.
  ///
  /// In id, this message translates to:
  /// **'Buat Produk Baru'**
  String get commercePickerCreateNew;

  /// No description provided for @commercePickerEmptyAuction.
  ///
  /// In id, this message translates to:
  /// **'Belum ada Lelang yang bisa dipromosikan'**
  String get commercePickerEmptyAuction;

  /// No description provided for @postDetailTitle.
  ///
  /// In id, this message translates to:
  /// **'Post Detail'**
  String get postDetailTitle;

  /// No description provided for @postLocationUnknown.
  ///
  /// In id, this message translates to:
  /// **'Lokasi tidak diketahui'**
  String get postLocationUnknown;

  /// No description provided for @postDeleteTitle.
  ///
  /// In id, this message translates to:
  /// **'Hapus Post?'**
  String get postDeleteTitle;

  /// No description provided for @postDeleteMessage.
  ///
  /// In id, this message translates to:
  /// **'Post ini akan dihapus.'**
  String get postDeleteMessage;

  /// No description provided for @postDeleteConfirm.
  ///
  /// In id, this message translates to:
  /// **'Hapus Post'**
  String get postDeleteConfirm;

  /// No description provided for @postDeleted.
  ///
  /// In id, this message translates to:
  /// **'Post berhasil dihapus'**
  String get postDeleted;

  /// No description provided for @postDeleteFailed.
  ///
  /// In id, this message translates to:
  /// **'Gagal menghapus post'**
  String get postDeleteFailed;

  /// No description provided for @postReportOwn.
  ///
  /// In id, this message translates to:
  /// **'Tidak dapat melaporkan konten Anda sendiri'**
  String get postReportOwn;

  /// No description provided for @postReportLabel.
  ///
  /// In id, this message translates to:
  /// **'Laporkan Post'**
  String get postReportLabel;

  /// No description provided for @postRemovedTitle.
  ///
  /// In id, this message translates to:
  /// **'Konten dihapus'**
  String get postRemovedTitle;

  /// No description provided for @postRemovedBody.
  ///
  /// In id, this message translates to:
  /// **'Konten ini sudah tidak tersedia.'**
  String get postRemovedBody;

  /// No description provided for @postLoadFailed.
  ///
  /// In id, this message translates to:
  /// **'Gagal memuat postingan'**
  String get postLoadFailed;

  /// No description provided for @postRetry.
  ///
  /// In id, this message translates to:
  /// **'Coba Lagi'**
  String get postRetry;

  /// No description provided for @postTrashLoadMoreFailed.
  ///
  /// In id, this message translates to:
  /// **'Gagal memuat lebih banyak. Coba lagi.'**
  String get postTrashLoadMoreFailed;

  /// No description provided for @postTrashRestored.
  ///
  /// In id, this message translates to:
  /// **'Postingan dipulihkan'**
  String get postTrashRestored;

  /// No description provided for @postTrashDeleteTitle.
  ///
  /// In id, this message translates to:
  /// **'Hapus permanen Post?'**
  String get postTrashDeleteTitle;

  /// No description provided for @postTrashDeleteMessage.
  ///
  /// In id, this message translates to:
  /// **'Post ini akan dihapus selamanya. Tindakan ini tidak dapat dibatalkan.'**
  String get postTrashDeleteMessage;

  /// No description provided for @postTrashDeletePermanent.
  ///
  /// In id, this message translates to:
  /// **'Hapus permanen'**
  String get postTrashDeletePermanent;

  /// No description provided for @postTrashDeletedPermanent.
  ///
  /// In id, this message translates to:
  /// **'Post dihapus permanen'**
  String get postTrashDeletedPermanent;

  /// No description provided for @postTrashTitle.
  ///
  /// In id, this message translates to:
  /// **'Sampah'**
  String get postTrashTitle;

  /// No description provided for @postTrashEmptyTitle.
  ///
  /// In id, this message translates to:
  /// **'Sampah kosong'**
  String get postTrashEmptyTitle;

  /// No description provided for @postTrashEmptyBody.
  ///
  /// In id, this message translates to:
  /// **'Post yang Anda hapus akan muncul di sini selama 30 hari.'**
  String get postTrashEmptyBody;

  /// No description provided for @postTrashNoText.
  ///
  /// In id, this message translates to:
  /// **'Tanpa teks'**
  String get postTrashNoText;

  /// No description provided for @postTrashRestore.
  ///
  /// In id, this message translates to:
  /// **'Pulihkan'**
  String get postTrashRestore;

  /// No description provided for @postTrashDeletedOn.
  ///
  /// In id, this message translates to:
  /// **'Dihapus {date}'**
  String postTrashDeletedOn(String date);

  /// No description provided for @postTrashExpired.
  ///
  /// In id, this message translates to:
  /// **'Kedaluwarsa'**
  String get postTrashExpired;

  /// No description provided for @postTrashExpiresToday.
  ///
  /// In id, this message translates to:
  /// **'Berakhir hari ini'**
  String get postTrashExpiresToday;

  /// No description provided for @postTrashExpiresInDays.
  ///
  /// In id, this message translates to:
  /// **'Berakhir dalam {days} hari'**
  String postTrashExpiresInDays(int days);

  /// No description provided for @postTrashAwaitingCleanup.
  ///
  /// In id, this message translates to:
  /// **'Menunggu pembersihan otomatis'**
  String get postTrashAwaitingCleanup;

  /// No description provided for @postTrashMediaCount.
  ///
  /// In id, this message translates to:
  /// **'{count} media'**
  String postTrashMediaCount(int count);

  /// No description provided for @postCreateAddHashtag.
  ///
  /// In id, this message translates to:
  /// **'Tambah Tagar'**
  String get postCreateAddHashtag;

  /// No description provided for @postCreateHashtagHint.
  ///
  /// In id, this message translates to:
  /// **'Masukkan tagar (tanpa #)...'**
  String get postCreateHashtagHint;

  /// No description provided for @postUploadFailed.
  ///
  /// In id, this message translates to:
  /// **'Gagal mengunggah. Coba lagi.'**
  String get postUploadFailed;

  /// No description provided for @postNewPostDescription.
  ///
  /// In id, this message translates to:
  /// **'Post baru'**
  String get postNewPostDescription;

  /// No description provided for @postQueued.
  ///
  /// In id, this message translates to:
  /// **'Post masuk antrean. Lihat progres di beranda'**
  String get postQueued;

  /// No description provided for @postCreateDiscardTitle.
  ///
  /// In id, this message translates to:
  /// **'Buang Perubahan?'**
  String get postCreateDiscardTitle;

  /// No description provided for @postCreateDiscardMessage.
  ///
  /// In id, this message translates to:
  /// **'Data yang diisi akan hilang. Apakah Anda yakin?'**
  String get postCreateDiscardMessage;

  /// No description provided for @postCreateDiscardConfirm.
  ///
  /// In id, this message translates to:
  /// **'Discard'**
  String get postCreateDiscardConfirm;

  /// No description provided for @postCreateDiscardCancel.
  ///
  /// In id, this message translates to:
  /// **'Batal'**
  String get postCreateDiscardCancel;

  /// No description provided for @postCreateTitle.
  ///
  /// In id, this message translates to:
  /// **'Buat Postingan'**
  String get postCreateTitle;

  /// No description provided for @postCreateSubmit.
  ///
  /// In id, this message translates to:
  /// **'Kirim'**
  String get postCreateSubmit;

  /// No description provided for @postUnlike.
  ///
  /// In id, this message translates to:
  /// **'Batal suka'**
  String get postUnlike;

  /// No description provided for @postLike.
  ///
  /// In id, this message translates to:
  /// **'Suka'**
  String get postLike;

  /// No description provided for @postCommentAction.
  ///
  /// In id, this message translates to:
  /// **'Komentar'**
  String get postCommentAction;

  /// No description provided for @postLocationLabel.
  ///
  /// In id, this message translates to:
  /// **'Location'**
  String get postLocationLabel;

  /// No description provided for @postHashtagsLabel.
  ///
  /// In id, this message translates to:
  /// **'Hashtags'**
  String get postHashtagsLabel;

  /// No description provided for @postToolbarGallery.
  ///
  /// In id, this message translates to:
  /// **'Galeri'**
  String get postToolbarGallery;

  /// No description provided for @postToolbarCamera.
  ///
  /// In id, this message translates to:
  /// **'Kamera'**
  String get postToolbarCamera;

  /// No description provided for @postToolbarTag.
  ///
  /// In id, this message translates to:
  /// **'Tag'**
  String get postToolbarTag;

  /// No description provided for @postTagPeople.
  ///
  /// In id, this message translates to:
  /// **'Tandai Orang'**
  String get postTagPeople;

  /// No description provided for @postTagPeopleLoadFailed.
  ///
  /// In id, this message translates to:
  /// **'Gagal memuat daftar Tag People'**
  String get postTagPeopleLoadFailed;

  /// No description provided for @postTagPeopleEmpty.
  ///
  /// In id, this message translates to:
  /// **'Belum ada pengguna yang ditandai'**
  String get postTagPeopleEmpty;

  /// No description provided for @postTaggedWith.
  ///
  /// In id, this message translates to:
  /// **'Bersama '**
  String get postTaggedWith;

  /// No description provided for @postTaggedAnd.
  ///
  /// In id, this message translates to:
  /// **' dan '**
  String get postTaggedAnd;

  /// No description provided for @postTaggedAndList.
  ///
  /// In id, this message translates to:
  /// **', dan '**
  String get postTaggedAndList;

  /// No description provided for @postTaggedOthers.
  ///
  /// In id, this message translates to:
  /// **', dan {count} orang lainnya'**
  String postTaggedOthers(int count);

  /// No description provided for @postImageLoadFailed.
  ///
  /// In id, this message translates to:
  /// **'Gagal memuat gambar'**
  String get postImageLoadFailed;

  /// No description provided for @postLikeEmailVerify.
  ///
  /// In id, this message translates to:
  /// **'Verifikasi email kamu diperlukan sebelum menyukai konten.'**
  String get postLikeEmailVerify;

  /// No description provided for @postLikeFailed.
  ///
  /// In id, this message translates to:
  /// **'Gagal menyukai konten'**
  String get postLikeFailed;

  /// No description provided for @postVisibilityPublic.
  ///
  /// In id, this message translates to:
  /// **'Public'**
  String get postVisibilityPublic;

  /// No description provided for @postVisibilityFollowers.
  ///
  /// In id, this message translates to:
  /// **'Pengikut'**
  String get postVisibilityFollowers;

  /// No description provided for @postVisibilityPrivate.
  ///
  /// In id, this message translates to:
  /// **'Private'**
  String get postVisibilityPrivate;

  /// No description provided for @shareDestinationWhatsapp.
  ///
  /// In id, this message translates to:
  /// **'WhatsApp'**
  String get shareDestinationWhatsapp;

  /// No description provided for @shareDestinationInstagramStory.
  ///
  /// In id, this message translates to:
  /// **'Instagram Story'**
  String get shareDestinationInstagramStory;

  /// No description provided for @shareDestinationTelegram.
  ///
  /// In id, this message translates to:
  /// **'Telegram'**
  String get shareDestinationTelegram;

  /// No description provided for @shareDestinationCopyLink.
  ///
  /// In id, this message translates to:
  /// **'Salin Tautan'**
  String get shareDestinationCopyLink;

  /// No description provided for @shareDestinationEmail.
  ///
  /// In id, this message translates to:
  /// **'Email'**
  String get shareDestinationEmail;

  /// No description provided for @shareDestinationShareToFeed.
  ///
  /// In id, this message translates to:
  /// **'Bagikan ke Beranda'**
  String get shareDestinationShareToFeed;

  /// No description provided for @shareDestinationSendToChat.
  ///
  /// In id, this message translates to:
  /// **'Kirim ke Chat'**
  String get shareDestinationSendToChat;

  /// No description provided for @shareDestinationMore.
  ///
  /// In id, this message translates to:
  /// **'More'**
  String get shareDestinationMore;

  /// No description provided for @shareSendToChatFailed.
  ///
  /// In id, this message translates to:
  /// **'Gagal mengirim ke chat'**
  String get shareSendToChatFailed;

  /// No description provided for @shareSendToChatSuccess.
  ///
  /// In id, this message translates to:
  /// **'Berhasil dikirim ke chat'**
  String get shareSendToChatSuccess;

  /// No description provided for @shareLinkCopied.
  ///
  /// In id, this message translates to:
  /// **'Tautan disalin'**
  String get shareLinkCopied;

  /// No description provided for @shareExternalSuccess.
  ///
  /// In id, this message translates to:
  /// **'Berhasil dibagikan ke {destination}'**
  String shareExternalSuccess(String destination);

  /// No description provided for @shareFailed.
  ///
  /// In id, this message translates to:
  /// **'Gagal membagikan konten'**
  String get shareFailed;

  /// No description provided for @shareToFeedTitle.
  ///
  /// In id, this message translates to:
  /// **'Bagikan ke Feed'**
  String get shareToFeedTitle;

  /// No description provided for @shareCaptionLabel.
  ///
  /// In id, this message translates to:
  /// **'Caption untuk Feed'**
  String get shareCaptionLabel;

  /// No description provided for @shareCaptionHint.
  ///
  /// In id, this message translates to:
  /// **'Tulis sesuatu tentang konten ini...'**
  String get shareCaptionHint;

  /// No description provided for @shareToFeedSuccess.
  ///
  /// In id, this message translates to:
  /// **'Berhasil dibagikan ke feed'**
  String get shareToFeedSuccess;

  /// No description provided for @shareToFeedFailed.
  ///
  /// In id, this message translates to:
  /// **'Gagal membagikan ke feed'**
  String get shareToFeedFailed;

  /// No description provided for @shareToPostPublicOnlyHint.
  ///
  /// In id, this message translates to:
  /// **'Posting ulang hanya tersedia untuk konten Public.'**
  String get shareToPostPublicOnlyHint;

  /// No description provided for @sharePostPublicOnlyNotice.
  ///
  /// In id, this message translates to:
  /// **'Konten ini hanya dapat dibagikan jika visibilitasnya Public.'**
  String get sharePostPublicOnlyNotice;

  /// No description provided for @shareFailureRepostOriginalNotPublic.
  ///
  /// In id, this message translates to:
  /// **'Posting ulang tidak tersedia karena konten aslinya bukan Public.'**
  String get shareFailureRepostOriginalNotPublic;

  /// No description provided for @shareFailureOriginalNotPublic.
  ///
  /// In id, this message translates to:
  /// **'Konten ini tidak dapat dibagikan karena visibilitasnya bukan Public.'**
  String get shareFailureOriginalNotPublic;

  /// No description provided for @sharePickerSearchHint.
  ///
  /// In id, this message translates to:
  /// **'Cari pengguna...'**
  String get sharePickerSearchHint;

  /// No description provided for @sharePickerSearchFailed.
  ///
  /// In id, this message translates to:
  /// **'Gagal mencari pengguna'**
  String get sharePickerSearchFailed;

  /// No description provided for @sharePickerUserNotFound.
  ///
  /// In id, this message translates to:
  /// **'Pengguna tidak ditemukan'**
  String get sharePickerUserNotFound;

  /// No description provided for @sharePickerLoadRoomsFailed.
  ///
  /// In id, this message translates to:
  /// **'Gagal memuat percakapan'**
  String get sharePickerLoadRoomsFailed;

  /// No description provided for @sharePickerEmptyRooms.
  ///
  /// In id, this message translates to:
  /// **'Belum ada percakapan. Cari pengguna untuk mengirim share.'**
  String get sharePickerEmptyRooms;

  /// No description provided for @sharePickerConversationFallback.
  ///
  /// In id, this message translates to:
  /// **'Percakapan'**
  String get sharePickerConversationFallback;

  /// No description provided for @sharePreviewLoadFailed.
  ///
  /// In id, this message translates to:
  /// **'Gagal memuat pratinjau'**
  String get sharePreviewLoadFailed;

  /// No description provided for @ratingQuestion.
  ///
  /// In id, this message translates to:
  /// **'Seberapa puas kamu dengan pesanan ini?'**
  String get ratingQuestion;

  /// No description provided for @ratingStarsSemantics.
  ///
  /// In id, this message translates to:
  /// **'Pilih nilai bintang 1 sampai 5'**
  String get ratingStarsSemantics;

  /// No description provided for @ratingStarTooltip.
  ///
  /// In id, this message translates to:
  /// **'{value} bintang'**
  String ratingStarTooltip(int value);

  /// No description provided for @ratingCommentHint.
  ///
  /// In id, this message translates to:
  /// **'Ceritakan pengalamanmu...'**
  String get ratingCommentHint;

  /// No description provided for @ratingPermanentNote.
  ///
  /// In id, this message translates to:
  /// **'Penilaian bersifat permanen dan tidak dapat diubah setelah dikirim.'**
  String get ratingPermanentNote;

  /// No description provided for @ratingSubmit.
  ///
  /// In id, this message translates to:
  /// **'Kirim Penilaian'**
  String get ratingSubmit;

  /// No description provided for @followFollowersTitle.
  ///
  /// In id, this message translates to:
  /// **'Pengikut {name}'**
  String followFollowersTitle(String name);

  /// No description provided for @followFollowingTitle.
  ///
  /// In id, this message translates to:
  /// **'Mengikuti {name}'**
  String followFollowingTitle(String name);

  /// No description provided for @followSearchHint.
  ///
  /// In id, this message translates to:
  /// **'Cari pengguna...'**
  String get followSearchHint;

  /// No description provided for @addressEditTitle.
  ///
  /// In id, this message translates to:
  /// **'Ubah Alamat'**
  String get addressEditTitle;

  /// No description provided for @addressAddTitle.
  ///
  /// In id, this message translates to:
  /// **'Tambah Alamat Baru'**
  String get addressAddTitle;

  /// No description provided for @addressNicknameHome.
  ///
  /// In id, this message translates to:
  /// **'Rumah'**
  String get addressNicknameHome;

  /// No description provided for @addressNicknameOffice.
  ///
  /// In id, this message translates to:
  /// **'Kantor'**
  String get addressNicknameOffice;

  /// No description provided for @addressNicknameApartment.
  ///
  /// In id, this message translates to:
  /// **'Apartemen'**
  String get addressNicknameApartment;

  /// No description provided for @addressNicknameWarehouse.
  ///
  /// In id, this message translates to:
  /// **'Gudang'**
  String get addressNicknameWarehouse;

  /// No description provided for @addressNicknameBoardingHouse.
  ///
  /// In id, this message translates to:
  /// **'Kost'**
  String get addressNicknameBoardingHouse;

  /// No description provided for @addressNicknameOther.
  ///
  /// In id, this message translates to:
  /// **'Lainnya'**
  String get addressNicknameOther;

  /// No description provided for @addressFixFormErrors.
  ///
  /// In id, this message translates to:
  /// **'Perbaiki kesalahan pada formulir'**
  String get addressFixFormErrors;

  /// No description provided for @addressCompleteAllFields.
  ///
  /// In id, this message translates to:
  /// **'Lengkapi semua kolom alamat'**
  String get addressCompleteAllFields;

  /// No description provided for @addressUpdated.
  ///
  /// In id, this message translates to:
  /// **'Alamat berhasil diperbarui'**
  String get addressUpdated;

  /// No description provided for @addressAdded.
  ///
  /// In id, this message translates to:
  /// **'Alamat berhasil ditambahkan'**
  String get addressAdded;

  /// No description provided for @addressSaveFailed.
  ///
  /// In id, this message translates to:
  /// **'Gagal menyimpan alamat. Coba lagi.'**
  String get addressSaveFailed;

  /// No description provided for @addressProvinceLabel.
  ///
  /// In id, this message translates to:
  /// **'Provinsi'**
  String get addressProvinceLabel;

  /// No description provided for @addressProvinceHint.
  ///
  /// In id, this message translates to:
  /// **'Pilih provinsi'**
  String get addressProvinceHint;

  /// No description provided for @addressProvinceRequired.
  ///
  /// In id, this message translates to:
  /// **'Provinsi wajib dipilih'**
  String get addressProvinceRequired;

  /// No description provided for @addressCityLabel.
  ///
  /// In id, this message translates to:
  /// **'Kota/Kabupaten'**
  String get addressCityLabel;

  /// No description provided for @addressCityHint.
  ///
  /// In id, this message translates to:
  /// **'Pilih kota/kabupaten'**
  String get addressCityHint;

  /// No description provided for @addressCityRequired.
  ///
  /// In id, this message translates to:
  /// **'Kota/kabupaten wajib dipilih'**
  String get addressCityRequired;

  /// No description provided for @addressDistrictLabel.
  ///
  /// In id, this message translates to:
  /// **'Kecamatan'**
  String get addressDistrictLabel;

  /// No description provided for @addressDistrictHint.
  ///
  /// In id, this message translates to:
  /// **'Pilih kecamatan'**
  String get addressDistrictHint;

  /// No description provided for @addressDistrictRequired.
  ///
  /// In id, this message translates to:
  /// **'Kecamatan wajib dipilih'**
  String get addressDistrictRequired;

  /// No description provided for @addressVillageLabel.
  ///
  /// In id, this message translates to:
  /// **'Desa/Kelurahan'**
  String get addressVillageLabel;

  /// No description provided for @addressVillageHint.
  ///
  /// In id, this message translates to:
  /// **'Pilih desa/kelurahan'**
  String get addressVillageHint;

  /// No description provided for @addressVillageRequired.
  ///
  /// In id, this message translates to:
  /// **'Desa/kelurahan wajib dipilih'**
  String get addressVillageRequired;

  /// No description provided for @addressStreetLabel.
  ///
  /// In id, this message translates to:
  /// **'Alamat Lengkap'**
  String get addressStreetLabel;

  /// No description provided for @addressStreetHint.
  ///
  /// In id, this message translates to:
  /// **'Nama jalan, nomor rumah, RT/RW, dst.'**
  String get addressStreetHint;

  /// No description provided for @addressStreetRequired.
  ///
  /// In id, this message translates to:
  /// **'Alamat lengkap wajib diisi'**
  String get addressStreetRequired;

  /// No description provided for @addressPostalHelper.
  ///
  /// In id, this message translates to:
  /// **'Ditentukan dari desa/kelurahan'**
  String get addressPostalHelper;

  /// No description provided for @addressPostalInvalid.
  ///
  /// In id, this message translates to:
  /// **'Kode pos harus 5 digit'**
  String get addressPostalInvalid;

  /// No description provided for @addressUpdateSubmit.
  ///
  /// In id, this message translates to:
  /// **'Perbarui Alamat'**
  String get addressUpdateSubmit;

  /// No description provided for @addressSaveSubmit.
  ///
  /// In id, this message translates to:
  /// **'Simpan Alamat'**
  String get addressSaveSubmit;

  /// No description provided for @addressLabelField.
  ///
  /// In id, this message translates to:
  /// **'Label Alamat'**
  String get addressLabelField;

  /// No description provided for @addressLabelHint.
  ///
  /// In id, this message translates to:
  /// **'Pilih label'**
  String get addressLabelHint;

  /// No description provided for @addressCustomLabel.
  ///
  /// In id, this message translates to:
  /// **'Label Kustom'**
  String get addressCustomLabel;

  /// No description provided for @addressCustomLabelHint.
  ///
  /// In id, this message translates to:
  /// **'Contoh: Rumah Orang Tua, Rumah Baru'**
  String get addressCustomLabelHint;

  /// No description provided for @addressPinSaved.
  ///
  /// In id, this message translates to:
  /// **'Lokasi Berhasil Ditandai'**
  String get addressPinSaved;

  /// No description provided for @addressPinSelect.
  ///
  /// In id, this message translates to:
  /// **'Pilih Lokasi di Peta'**
  String get addressPinSelect;

  /// No description provided for @addressPinHint.
  ///
  /// In id, this message translates to:
  /// **'Tandai lokasi untuk memudahkan pengiriman'**
  String get addressPinHint;

  /// No description provided for @addressShareMapTitle.
  ///
  /// In id, this message translates to:
  /// **'Bagikan lokasi peta'**
  String get addressShareMapTitle;

  /// No description provided for @addressShareMapSubtitle.
  ///
  /// In id, this message translates to:
  /// **'Pengguna lain dapat membuka titik ini. Alamat teks Anda tidak berubah.'**
  String get addressShareMapSubtitle;

  /// No description provided for @addressListTitle.
  ///
  /// In id, this message translates to:
  /// **'Addresses'**
  String get addressListTitle;

  /// No description provided for @addressLoginRequired.
  ///
  /// In id, this message translates to:
  /// **'Silakan masuk untuk melanjutkan'**
  String get addressLoginRequired;

  /// No description provided for @addressInfoTooltip.
  ///
  /// In id, this message translates to:
  /// **'Info'**
  String get addressInfoTooltip;

  /// No description provided for @addressInfoTitle.
  ///
  /// In id, this message translates to:
  /// **'Informasi Alamat'**
  String get addressInfoTitle;

  /// No description provided for @addressInfoClose.
  ///
  /// In id, this message translates to:
  /// **'Mengerti'**
  String get addressInfoClose;

  /// No description provided for @addressInfoAddressTitle.
  ///
  /// In id, this message translates to:
  /// **'Alamat'**
  String get addressInfoAddressTitle;

  /// No description provided for @addressInfoAddressBody.
  ///
  /// In id, this message translates to:
  /// **'Tempat tersimpan untuk menerima atau mengirim barang'**
  String get addressInfoAddressBody;

  /// No description provided for @addressInfoPrimaryTitle.
  ///
  /// In id, this message translates to:
  /// **'Primary'**
  String get addressInfoPrimaryTitle;

  /// No description provided for @addressInfoPrimaryBody.
  ///
  /// In id, this message translates to:
  /// **'Satu alamat per akun menjadi default di mana-mana'**
  String get addressInfoPrimaryBody;

  /// No description provided for @addressInfoPrimaryNote.
  ///
  /// In id, this message translates to:
  /// **'Alamat utama digunakan sebagai tujuan default dan titik asal untuk setiap produk.\nMinimal 1 alamat, maksimal 10 per akun.'**
  String get addressInfoPrimaryNote;

  /// No description provided for @addressPrimaryBadge.
  ///
  /// In id, this message translates to:
  /// **'Primary'**
  String get addressPrimaryBadge;

  /// No description provided for @addressMenuSetPrimary.
  ///
  /// In id, this message translates to:
  /// **'Jadikan alamat utama'**
  String get addressMenuSetPrimary;

  /// No description provided for @addressDeleteMinOne.
  ///
  /// In id, this message translates to:
  /// **'Tidak dapat menghapus. Anda harus memiliki minimal 1 alamat.'**
  String get addressDeleteMinOne;

  /// No description provided for @addressDeletePrimaryBlocked.
  ///
  /// In id, this message translates to:
  /// **'Tidak dapat menghapus alamat utama. Jadikan alamat lain sebagai utama terlebih dahulu.'**
  String get addressDeletePrimaryBlocked;

  /// No description provided for @addressDeleteTitle.
  ///
  /// In id, this message translates to:
  /// **'Hapus Alamat'**
  String get addressDeleteTitle;

  /// No description provided for @addressDeleteMessage.
  ///
  /// In id, this message translates to:
  /// **'Apakah Anda yakin ingin menghapus alamat ini?\n\n{label}\n{address}'**
  String addressDeleteMessage(String label, String address);

  /// No description provided for @addressDeleted.
  ///
  /// In id, this message translates to:
  /// **'Alamat berhasil dihapus'**
  String get addressDeleted;

  /// No description provided for @addressDeleteFailed.
  ///
  /// In id, this message translates to:
  /// **'Gagal menghapus alamat. Coba lagi.'**
  String get addressDeleteFailed;

  /// No description provided for @addressAlreadyPrimary.
  ///
  /// In id, this message translates to:
  /// **'Alamat ini sudah menjadi utama'**
  String get addressAlreadyPrimary;

  /// No description provided for @addressPrimaryUpdated.
  ///
  /// In id, this message translates to:
  /// **'Alamat utama diperbarui'**
  String get addressPrimaryUpdated;

  /// No description provided for @addressPrimaryFailed.
  ///
  /// In id, this message translates to:
  /// **'Gagal menetapkan alamat utama. Coba lagi.'**
  String get addressPrimaryFailed;

  /// No description provided for @addressPinUpdated.
  ///
  /// In id, this message translates to:
  /// **'Titik lokasi berhasil diperbarui'**
  String get addressPinUpdated;

  /// No description provided for @addressPinUpdateFailed.
  ///
  /// In id, this message translates to:
  /// **'Gagal memperbarui titik lokasi. Coba lagi.'**
  String get addressPinUpdateFailed;

  /// No description provided for @addressPickerTitle.
  ///
  /// In id, this message translates to:
  /// **'Pilih Alamat Pengiriman'**
  String get addressPickerTitle;

  /// No description provided for @addressLoadFailed.
  ///
  /// In id, this message translates to:
  /// **'Gagal memuat alamat: {error}'**
  String addressLoadFailed(String error);

  /// No description provided for @addressSummaryTitle.
  ///
  /// In id, this message translates to:
  /// **'Alamat Pengiriman'**
  String get addressSummaryTitle;

  /// No description provided for @addressChange.
  ///
  /// In id, this message translates to:
  /// **'Ubah alamat'**
  String get addressChange;

  /// No description provided for @profileTabShowcase.
  ///
  /// In id, this message translates to:
  /// **'Koleksi'**
  String get profileTabShowcase;

  /// No description provided for @profileTabFeed.
  ///
  /// In id, this message translates to:
  /// **'Post'**
  String get profileTabFeed;

  /// No description provided for @profileTabReviews.
  ///
  /// In id, this message translates to:
  /// **'Ulasan'**
  String get profileTabReviews;

  /// No description provided for @profileTabAbout.
  ///
  /// In id, this message translates to:
  /// **'Tentang'**
  String get profileTabAbout;

  /// No description provided for @profileTabForSale.
  ///
  /// In id, this message translates to:
  /// **'Dijual'**
  String get profileTabForSale;

  /// No description provided for @profileFallbackTitle.
  ///
  /// In id, this message translates to:
  /// **'Profil Pengguna'**
  String get profileFallbackTitle;

  /// No description provided for @profileUnavailableTitle.
  ///
  /// In id, this message translates to:
  /// **'Pengguna tidak tersedia'**
  String get profileUnavailableTitle;

  /// No description provided for @profileUnavailableBody.
  ///
  /// In id, this message translates to:
  /// **'Akun ini tidak ditemukan atau sudah tidak tersedia.'**
  String get profileUnavailableBody;

  /// No description provided for @profileSettingsTooltip.
  ///
  /// In id, this message translates to:
  /// **'Pengaturan'**
  String get profileSettingsTooltip;

  /// No description provided for @profileReloadFailed.
  ///
  /// In id, this message translates to:
  /// **'Gagal memuat ulang profil. Coba lagi.'**
  String get profileReloadFailed;

  /// No description provided for @profileMessageSelf.
  ///
  /// In id, this message translates to:
  /// **'Tidak dapat mengirim pesan ke diri sendiri'**
  String get profileMessageSelf;

  /// No description provided for @profileLoadFailed.
  ///
  /// In id, this message translates to:
  /// **'Gagal memuat data profil'**
  String get profileLoadFailed;

  /// No description provided for @profileLoadingSnackbar.
  ///
  /// In id, this message translates to:
  /// **'Memuat profil...'**
  String get profileLoadingSnackbar;

  /// No description provided for @profileAboutSectionAbout.
  ///
  /// In id, this message translates to:
  /// **'About'**
  String get profileAboutSectionAbout;

  /// No description provided for @profileAboutFarmInfo.
  ///
  /// In id, this message translates to:
  /// **'Informasi Farm'**
  String get profileAboutFarmInfo;

  /// No description provided for @profileAboutVerification.
  ///
  /// In id, this message translates to:
  /// **'Verifikasi'**
  String get profileAboutVerification;

  /// No description provided for @profileAboutRatingReviews.
  ///
  /// In id, this message translates to:
  /// **'Peringkat & Ulasan'**
  String get profileAboutRatingReviews;

  /// No description provided for @profileAboutContact.
  ///
  /// In id, this message translates to:
  /// **'Informasi Kontak'**
  String get profileAboutContact;

  /// No description provided for @profileCheckingSellerStatus.
  ///
  /// In id, this message translates to:
  /// **'Memeriksa status seller...'**
  String get profileCheckingSellerStatus;

  /// No description provided for @profileFarmNameLabel.
  ///
  /// In id, this message translates to:
  /// **'Nama Kebun'**
  String get profileFarmNameLabel;

  /// No description provided for @profileDescriptionLabel.
  ///
  /// In id, this message translates to:
  /// **'Description'**
  String get profileDescriptionLabel;

  /// No description provided for @profilePhoneVerified.
  ///
  /// In id, this message translates to:
  /// **'✅ Telepon Terverifikasi'**
  String get profilePhoneVerified;

  /// No description provided for @profileEmailVerified.
  ///
  /// In id, this message translates to:
  /// **'✅ Email Terverifikasi'**
  String get profileEmailVerified;

  /// No description provided for @profileFarmVerified.
  ///
  /// In id, this message translates to:
  /// **'🏪 Kebun Terverifikasi'**
  String get profileFarmVerified;

  /// No description provided for @profileRatingLabel.
  ///
  /// In id, this message translates to:
  /// **'Peringkat'**
  String get profileRatingLabel;

  /// No description provided for @profileTotalReviews.
  ///
  /// In id, this message translates to:
  /// **'Total Ulasan'**
  String get profileTotalReviews;

  /// No description provided for @profileSocialMedia.
  ///
  /// In id, this message translates to:
  /// **'Media Sosial'**
  String get profileSocialMedia;

  /// No description provided for @profileOpenLinkFailed.
  ///
  /// In id, this message translates to:
  /// **'Tidak dapat membuka tautan'**
  String get profileOpenLinkFailed;

  /// No description provided for @sellerStatusTitle.
  ///
  /// In id, this message translates to:
  /// **'Status Penjual'**
  String get sellerStatusTitle;

  /// No description provided for @profileShareText.
  ///
  /// In id, this message translates to:
  /// **'Lihat profil {handle} di HiShumi'**
  String profileShareText(String handle);

  /// No description provided for @profileReviewsLoadFailed.
  ///
  /// In id, this message translates to:
  /// **'Data belum bisa dimuat.'**
  String get profileReviewsLoadFailed;

  /// No description provided for @profileReviewsReceived.
  ///
  /// In id, this message translates to:
  /// **'Diterima'**
  String get profileReviewsReceived;

  /// No description provided for @profileReviewsGiven.
  ///
  /// In id, this message translates to:
  /// **'Diberikan'**
  String get profileReviewsGiven;

  /// No description provided for @profileReviewsRetryHint.
  ///
  /// In id, this message translates to:
  /// **'Ulangi untuk memuat daftar penilaian.'**
  String get profileReviewsRetryHint;

  /// No description provided for @profileReviewsFilterAll.
  ///
  /// In id, this message translates to:
  /// **'All'**
  String get profileReviewsFilterAll;

  /// No description provided for @profileReviewsStarFilterOne.
  ///
  /// In id, this message translates to:
  /// **'1 Star'**
  String get profileReviewsStarFilterOne;

  /// No description provided for @profileReviewsStarFilter.
  ///
  /// In id, this message translates to:
  /// **'{count} Stars'**
  String profileReviewsStarFilter(int count);

  /// No description provided for @profileReviewsNoMatch.
  ///
  /// In id, this message translates to:
  /// **'No ratings with filter \"{filter}\"'**
  String profileReviewsNoMatch(String filter);

  /// No description provided for @profileReviewsResetFilter.
  ///
  /// In id, this message translates to:
  /// **'Reset Filter'**
  String get profileReviewsResetFilter;

  /// No description provided for @profileReviewsLoadMoreFailed.
  ///
  /// In id, this message translates to:
  /// **'Gagal memuat review berikutnya.'**
  String get profileReviewsLoadMoreFailed;

  /// No description provided for @profileReviewsLoadMore.
  ///
  /// In id, this message translates to:
  /// **'Muat Lebih Banyak'**
  String get profileReviewsLoadMore;

  /// No description provided for @profileReviewsRatedSeller.
  ///
  /// In id, this message translates to:
  /// **'Memberi peringkat seller ini'**
  String get profileReviewsRatedSeller;

  /// No description provided for @profileReviewsVerifiedPurchase.
  ///
  /// In id, this message translates to:
  /// **'Pembelian Terverifikasi'**
  String get profileReviewsVerifiedPurchase;

  /// No description provided for @profileReviewsEmptyTitle.
  ///
  /// In id, this message translates to:
  /// **'Belum Ada Ulasan'**
  String get profileReviewsEmptyTitle;

  /// No description provided for @profileReviewsEmptyBody.
  ///
  /// In id, this message translates to:
  /// **'Jadilah yang pertama memberi ulasan untuk seller ini'**
  String get profileReviewsEmptyBody;

  /// No description provided for @profileStatFollowers.
  ///
  /// In id, this message translates to:
  /// **'Pengikut'**
  String get profileStatFollowers;

  /// No description provided for @profileStatFollowing.
  ///
  /// In id, this message translates to:
  /// **'Mengikuti'**
  String get profileStatFollowing;

  /// No description provided for @profileStatRatingWithCount.
  ///
  /// In id, this message translates to:
  /// **'Rating ({count})'**
  String profileStatRatingWithCount(int count);

  /// No description provided for @profileActionEdit.
  ///
  /// In id, this message translates to:
  /// **'Ubah'**
  String get profileActionEdit;

  /// No description provided for @profileActionShare.
  ///
  /// In id, this message translates to:
  /// **'Bagikan'**
  String get profileActionShare;

  /// No description provided for @profileActionMessage.
  ///
  /// In id, this message translates to:
  /// **'Pesan'**
  String get profileActionMessage;

  /// No description provided for @profileFeedRetryLater.
  ///
  /// In id, this message translates to:
  /// **'Coba lagi beberapa saat.'**
  String get profileFeedRetryLater;

  /// No description provided for @profilePleaseWait.
  ///
  /// In id, this message translates to:
  /// **'Mohon tunggu...'**
  String get profilePleaseWait;

  /// No description provided for @settingsNotificationTitle.
  ///
  /// In id, this message translates to:
  /// **'Pengaturan Notifikasi'**
  String get settingsNotificationTitle;

  /// No description provided for @settingsNotificationSubtitle.
  ///
  /// In id, this message translates to:
  /// **'Kelola preferensi notifikasi'**
  String get settingsNotificationSubtitle;

  /// No description provided for @settingsMarketingTitle.
  ///
  /// In id, this message translates to:
  /// **'Pemasaran & Promosi'**
  String get settingsMarketingTitle;

  /// No description provided for @settingsDiscountTitle.
  ///
  /// In id, this message translates to:
  /// **'Diskon'**
  String get settingsDiscountTitle;

  /// No description provided for @settingsDiscountSubtitle.
  ///
  /// In id, this message translates to:
  /// **'Buat dan kelola diskon produk'**
  String get settingsDiscountSubtitle;

  /// No description provided for @settingsPromotionTitle.
  ///
  /// In id, this message translates to:
  /// **'Promosi'**
  String get settingsPromotionTitle;

  /// No description provided for @settingsPromotionSubtitle.
  ///
  /// In id, this message translates to:
  /// **'Buat dan kelola promosi & iklan toko'**
  String get settingsPromotionSubtitle;

  /// No description provided for @settingsProfileIdentityTitle.
  ///
  /// In id, this message translates to:
  /// **'Profil & Identitas'**
  String get settingsProfileIdentityTitle;

  /// No description provided for @settingsEditProfileSubtitle.
  ///
  /// In id, this message translates to:
  /// **'Nama tampilan, nama pengguna, bio, dan foto'**
  String get settingsEditProfileSubtitle;

  /// No description provided for @settingsIdentityVerificationTitle.
  ///
  /// In id, this message translates to:
  /// **'Verifikasi Identitas'**
  String get settingsIdentityVerificationTitle;

  /// No description provided for @settingsIdentityVerificationSubtitle.
  ///
  /// In id, this message translates to:
  /// **'Verifikasi identitas menggunakan KTP dan selfie'**
  String get settingsIdentityVerificationSubtitle;

  /// No description provided for @settingsPersonalInfoTitle.
  ///
  /// In id, this message translates to:
  /// **'Informasi Pribadi'**
  String get settingsPersonalInfoTitle;

  /// No description provided for @settingsPersonalInfoSubtitle.
  ///
  /// In id, this message translates to:
  /// **'Email dan pengelolaan nomor telepon'**
  String get settingsPersonalInfoSubtitle;

  /// No description provided for @settingsAddressesSubtitle.
  ///
  /// In id, this message translates to:
  /// **'Kelola alamat Anda'**
  String get settingsAddressesSubtitle;

  /// No description provided for @settingsSecurityPrivacyTitle.
  ///
  /// In id, this message translates to:
  /// **'Keamanan & Privasi'**
  String get settingsSecurityPrivacyTitle;

  /// No description provided for @settingsSecuritySubtitle.
  ///
  /// In id, this message translates to:
  /// **'Kata sandi, sesi, dan pengelolaan akun'**
  String get settingsSecuritySubtitle;

  /// No description provided for @settingsBlockedUsersTitle.
  ///
  /// In id, this message translates to:
  /// **'Pengguna Diblokir'**
  String get settingsBlockedUsersTitle;

  /// No description provided for @settingsBlockedUsersSubtitle.
  ///
  /// In id, this message translates to:
  /// **'Kelola akun yang diblokir'**
  String get settingsBlockedUsersSubtitle;

  /// No description provided for @settingsMyReportsTitle.
  ///
  /// In id, this message translates to:
  /// **'Laporan Saya'**
  String get settingsMyReportsTitle;

  /// No description provided for @settingsMyReportsSubtitle.
  ///
  /// In id, this message translates to:
  /// **'Lihat laporan yang Anda kirim dan statusnya'**
  String get settingsMyReportsSubtitle;

  /// No description provided for @settingsPostTrashSubtitle.
  ///
  /// In id, this message translates to:
  /// **'Post yang Anda hapus (disimpan 30 hari)'**
  String get settingsPostTrashSubtitle;

  /// No description provided for @settingsMyTicketsTitle.
  ///
  /// In id, this message translates to:
  /// **'Tiket Saya'**
  String get settingsMyTicketsTitle;

  /// No description provided for @settingsMyTicketsSubtitle.
  ///
  /// In id, this message translates to:
  /// **'Lihat tiket bantuan Anda'**
  String get settingsMyTicketsSubtitle;

  /// No description provided for @phoneOtpResent.
  ///
  /// In id, this message translates to:
  /// **'Kode OTP berhasil dikirim ulang'**
  String get phoneOtpResent;

  /// No description provided for @phoneProfileRefreshFailed.
  ///
  /// In id, this message translates to:
  /// **'Nomor sudah terverifikasi di server, tetapi profil belum dapat dimuat ulang. Muat ulang profil lalu coba lagi.'**
  String get phoneProfileRefreshFailed;

  /// No description provided for @phoneVerificationTitle.
  ///
  /// In id, this message translates to:
  /// **'Verifikasi Nomor Telepon'**
  String get phoneVerificationTitle;

  /// No description provided for @phoneEnterCode.
  ///
  /// In id, this message translates to:
  /// **'Masukkan 6 digit kode yang dikirim ke Anda'**
  String get phoneEnterCode;

  /// No description provided for @phoneCodeSentHint.
  ///
  /// In id, this message translates to:
  /// **'Kami akan mengirim kode verifikasi via SMS'**
  String get phoneCodeSentHint;

  /// No description provided for @phoneTestMode.
  ///
  /// In id, this message translates to:
  /// **'🧪 Mode uji: kode OTP = 123456'**
  String get phoneTestMode;

  /// No description provided for @phoneSendOtp.
  ///
  /// In id, this message translates to:
  /// **'Kirim OTP'**
  String get phoneSendOtp;

  /// No description provided for @phoneDidntReceive.
  ///
  /// In id, this message translates to:
  /// **'Tidak terima?'**
  String get phoneDidntReceive;

  /// No description provided for @phoneResendCountdown.
  ///
  /// In id, this message translates to:
  /// **'Tunggu {seconds} detik'**
  String phoneResendCountdown(int seconds);

  /// No description provided for @phoneSending.
  ///
  /// In id, this message translates to:
  /// **'Mengirim...'**
  String get phoneSending;

  /// No description provided for @phoneResend.
  ///
  /// In id, this message translates to:
  /// **'Kirim ulang'**
  String get phoneResend;

  /// No description provided for @phoneSendingOtp.
  ///
  /// In id, this message translates to:
  /// **'Mengirim kode OTP...'**
  String get phoneSendingOtp;

  /// No description provided for @phoneInvalidNumber.
  ///
  /// In id, this message translates to:
  /// **'Format nomor telepon tidak valid'**
  String get phoneInvalidNumber;

  /// No description provided for @phoneOtpLength.
  ///
  /// In id, this message translates to:
  /// **'Kode OTP harus 6 digit'**
  String get phoneOtpLength;

  /// No description provided for @phoneOtpInvalid.
  ///
  /// In id, this message translates to:
  /// **'Kode OTP tidak valid'**
  String get phoneOtpInvalid;

  /// No description provided for @phoneOtpExpired.
  ///
  /// In id, this message translates to:
  /// **'Kode OTP sudah kedaluwarsa. Kirim kode baru'**
  String get phoneOtpExpired;

  /// No description provided for @phoneAlreadyRegistered.
  ///
  /// In id, this message translates to:
  /// **'Nomor telepon sudah terdaftar di akun lain'**
  String get phoneAlreadyRegistered;

  /// No description provided for @phoneVerificationFailed.
  ///
  /// In id, this message translates to:
  /// **'Verifikasi gagal. Coba lagi'**
  String get phoneVerificationFailed;

  /// No description provided for @phoneVerificationUnknown.
  ///
  /// In id, this message translates to:
  /// **'Verifikasi gagal. Silakan coba lagi.'**
  String get phoneVerificationUnknown;

  /// No description provided for @blockedLoginRequired.
  ///
  /// In id, this message translates to:
  /// **'Silakan masuk untuk melihat pengguna yang diblokir'**
  String get blockedLoginRequired;

  /// No description provided for @blockedLoadFailed.
  ///
  /// In id, this message translates to:
  /// **'Gagal memuat pengguna yang diblokir'**
  String get blockedLoadFailed;

  /// No description provided for @blockedEmptyTitle.
  ///
  /// In id, this message translates to:
  /// **'Belum Ada Pengguna Diblokir'**
  String get blockedEmptyTitle;

  /// No description provided for @blockedEmptyBody.
  ///
  /// In id, this message translates to:
  /// **'Pengguna yang Anda blokir akan muncul di sini.\nAnda tidak akan melihat postingan atau pesan mereka.'**
  String get blockedEmptyBody;

  /// No description provided for @blockedUnblockTitle.
  ///
  /// In id, this message translates to:
  /// **'Buka Blokir Pengguna'**
  String get blockedUnblockTitle;

  /// No description provided for @blockedUnblockMessage.
  ///
  /// In id, this message translates to:
  /// **'Apakah Anda yakin ingin membuka blokir @{username}? Mereka akan dapat berinteraksi dengan Anda lagi.'**
  String blockedUnblockMessage(String username);

  /// No description provided for @blockedUnblockConfirm.
  ///
  /// In id, this message translates to:
  /// **'Unblock'**
  String get blockedUnblockConfirm;

  /// No description provided for @blockedUnblocked.
  ///
  /// In id, this message translates to:
  /// **'Blokir pengguna dibuka'**
  String get blockedUnblocked;

  /// No description provided for @blockedActionFailed.
  ///
  /// In id, this message translates to:
  /// **'Aksi belum berhasil. Coba lagi.'**
  String get blockedActionFailed;

  /// No description provided for @blockedSince.
  ///
  /// In id, this message translates to:
  /// **'Blocked {time}'**
  String blockedSince(String time);

  /// No description provided for @personalSaveChanges.
  ///
  /// In id, this message translates to:
  /// **'Simpan Perubahan'**
  String get personalSaveChanges;

  /// No description provided for @personalPhoneRequired.
  ///
  /// In id, this message translates to:
  /// **'Nomor telepon wajib diisi'**
  String get personalPhoneRequired;

  /// No description provided for @personalPhoneInvalid.
  ///
  /// In id, this message translates to:
  /// **'Format nomor telepon tidak valid'**
  String get personalPhoneInvalid;

  /// No description provided for @personalSessionInvalid.
  ///
  /// In id, this message translates to:
  /// **'Sesi tidak valid. Silakan masuk ulang.'**
  String get personalSessionInvalid;

  /// No description provided for @personalSaveBeforeVerify.
  ///
  /// In id, this message translates to:
  /// **'Simpan nomor terlebih dahulu sebelum melakukan verifikasi.'**
  String get personalSaveBeforeVerify;

  /// No description provided for @personalPhoneVerifiedAlready.
  ///
  /// In id, this message translates to:
  /// **'Nomor telepon sudah terverifikasi'**
  String get personalPhoneVerifiedAlready;

  /// No description provided for @personalPhoneVerifiedSuccess.
  ///
  /// In id, this message translates to:
  /// **'Nomor telepon berhasil diverifikasi'**
  String get personalPhoneVerifiedSuccess;

  /// No description provided for @personalInfoSaved.
  ///
  /// In id, this message translates to:
  /// **'Informasi pribadi berhasil disimpan'**
  String get personalInfoSaved;

  /// No description provided for @personalInfoSaveFailed.
  ///
  /// In id, this message translates to:
  /// **'Gagal menyimpan: {error}'**
  String personalInfoSaveFailed(String error);

  /// No description provided for @personalContactInfo.
  ///
  /// In id, this message translates to:
  /// **'Informasi Kontak'**
  String get personalContactInfo;

  /// No description provided for @personalVerified.
  ///
  /// In id, this message translates to:
  /// **'Terverifikasi'**
  String get personalVerified;

  /// No description provided for @personalUnverified.
  ///
  /// In id, this message translates to:
  /// **'Belum terverifikasi'**
  String get personalUnverified;

  /// No description provided for @personalPhoneLabel.
  ///
  /// In id, this message translates to:
  /// **'Nomor Telepon'**
  String get personalPhoneLabel;

  /// No description provided for @personalPhoneHint.
  ///
  /// In id, this message translates to:
  /// **'081234567890'**
  String get personalPhoneHint;

  /// No description provided for @personalVerifiedOn.
  ///
  /// In id, this message translates to:
  /// **'Terverifikasi pada {date}'**
  String personalVerifiedOn(String date);

  /// No description provided for @personalVerifyPrompt.
  ///
  /// In id, this message translates to:
  /// **'Verifikasi nomor telepon Anda'**
  String get personalVerifyPrompt;

  /// No description provided for @personalVerifyAction.
  ///
  /// In id, this message translates to:
  /// **'Verifikasi'**
  String get personalVerifyAction;

  /// No description provided for @personalEmailLogin.
  ///
  /// In id, this message translates to:
  /// **'Email Masuk'**
  String get personalEmailLogin;

  /// No description provided for @personalEmailLoginNote.
  ///
  /// In id, this message translates to:
  /// **'Digunakan untuk masuk dan tidak dapat diubah'**
  String get personalEmailLoginNote;

  /// No description provided for @bankPrimaryAccount.
  ///
  /// In id, this message translates to:
  /// **'Rekening Utama'**
  String get bankPrimaryAccount;

  /// No description provided for @bankActive.
  ///
  /// In id, this message translates to:
  /// **'Aktif'**
  String get bankActive;

  /// No description provided for @bankDeleted.
  ///
  /// In id, this message translates to:
  /// **'Dihapus'**
  String get bankDeleted;

  /// No description provided for @bankAccountNumber.
  ///
  /// In id, this message translates to:
  /// **'Nomor Rekening'**
  String get bankAccountNumber;

  /// No description provided for @bankAccountHolder.
  ///
  /// In id, this message translates to:
  /// **'Nama Pemilik Rekening'**
  String get bankAccountHolder;

  /// No description provided for @bankSetPrimary.
  ///
  /// In id, this message translates to:
  /// **'Jadikan Utama'**
  String get bankSetPrimary;

  /// No description provided for @bankEdit.
  ///
  /// In id, this message translates to:
  /// **'Ubah'**
  String get bankEdit;

  /// No description provided for @bankDelete.
  ///
  /// In id, this message translates to:
  /// **'Hapus'**
  String get bankDelete;

  /// No description provided for @bankEmptyTitle.
  ///
  /// In id, this message translates to:
  /// **'Belum Ada Rekening Bank'**
  String get bankEmptyTitle;

  /// No description provided for @bankEmptyBody.
  ///
  /// In id, this message translates to:
  /// **'Tambahkan rekening bank Anda untuk menerima pembayaran dari penjualan.'**
  String get bankEmptyBody;

  /// No description provided for @bankAdd.
  ///
  /// In id, this message translates to:
  /// **'Tambah Rekening Bank'**
  String get bankAdd;

  /// No description provided for @bankSecureNote.
  ///
  /// In id, this message translates to:
  /// **'Informasi rekening bank Anda terenkripsi dan aman.'**
  String get bankSecureNote;

  /// No description provided for @bankAccountsTitle.
  ///
  /// In id, this message translates to:
  /// **'Rekening Bank'**
  String get bankAccountsTitle;

  /// No description provided for @bankLoginRequired.
  ///
  /// In id, this message translates to:
  /// **'Silakan masuk untuk melanjutkan'**
  String get bankLoginRequired;

  /// No description provided for @bankLoadFailed.
  ///
  /// In id, this message translates to:
  /// **'Gagal memuat rekening bank'**
  String get bankLoadFailed;

  /// No description provided for @bankSectionTitle.
  ///
  /// In id, this message translates to:
  /// **'Rekening Bank Anda'**
  String get bankSectionTitle;

  /// No description provided for @bankAddAnother.
  ///
  /// In id, this message translates to:
  /// **'Tambah Rekening Lain'**
  String get bankAddAnother;

  /// No description provided for @bankDeleteTitle.
  ///
  /// In id, this message translates to:
  /// **'Hapus Rekening Bank'**
  String get bankDeleteTitle;

  /// No description provided for @bankDeleteMessage.
  ///
  /// In id, this message translates to:
  /// **'Apakah Anda yakin ingin menghapus rekening bank ini?\n\n{bankName} - {accountNumber}'**
  String bankDeleteMessage(String bankName, String accountNumber);

  /// No description provided for @bankDeletedSuccess.
  ///
  /// In id, this message translates to:
  /// **'Rekening bank berhasil dihapus'**
  String get bankDeletedSuccess;

  /// No description provided for @bankDeleteFailed.
  ///
  /// In id, this message translates to:
  /// **'Gagal menghapus rekening'**
  String get bankDeleteFailed;

  /// No description provided for @bankAlreadyPrimary.
  ///
  /// In id, this message translates to:
  /// **'Rekening ini sudah menjadi utama'**
  String get bankAlreadyPrimary;

  /// No description provided for @bankPrimaryUpdated.
  ///
  /// In id, this message translates to:
  /// **'Rekening utama diperbarui'**
  String get bankPrimaryUpdated;

  /// No description provided for @bankPrimaryFailed.
  ///
  /// In id, this message translates to:
  /// **'Gagal menetapkan rekening utama'**
  String get bankPrimaryFailed;

  /// No description provided for @bankEditTitle.
  ///
  /// In id, this message translates to:
  /// **'Ubah Rekening Bank'**
  String get bankEditTitle;

  /// No description provided for @bankAccountNumberHint.
  ///
  /// In id, this message translates to:
  /// **'Masukkan nomor rekening'**
  String get bankAccountNumberHint;

  /// No description provided for @bankAccountNumberRequired.
  ///
  /// In id, this message translates to:
  /// **'Nomor rekening wajib diisi'**
  String get bankAccountNumberRequired;

  /// No description provided for @bankAccountNumberMin.
  ///
  /// In id, this message translates to:
  /// **'Nomor rekening minimal 8 digit'**
  String get bankAccountNumberMin;

  /// No description provided for @bankAccountHolderLabel.
  ///
  /// In id, this message translates to:
  /// **'Nama Pemilik Rekening'**
  String get bankAccountHolderLabel;

  /// No description provided for @bankAccountHolderHint.
  ///
  /// In id, this message translates to:
  /// **'Masukkan nama pemilik rekening'**
  String get bankAccountHolderHint;

  /// No description provided for @bankAccountHolderRequired.
  ///
  /// In id, this message translates to:
  /// **'Nama pemilik rekening wajib diisi'**
  String get bankAccountHolderRequired;

  /// No description provided for @bankAccountHolderMin.
  ///
  /// In id, this message translates to:
  /// **'Nama minimal 3 karakter'**
  String get bankAccountHolderMin;

  /// No description provided for @bankUpdateAction.
  ///
  /// In id, this message translates to:
  /// **'Perbarui'**
  String get bankUpdateAction;

  /// No description provided for @bankAddConfirm.
  ///
  /// In id, this message translates to:
  /// **'Tambah Rekening'**
  String get bankAddConfirm;

  /// No description provided for @bankLabel.
  ///
  /// In id, this message translates to:
  /// **'Bank'**
  String get bankLabel;

  /// No description provided for @bankSelectHint.
  ///
  /// In id, this message translates to:
  /// **'Pilih bank'**
  String get bankSelectHint;

  /// No description provided for @bankRequired.
  ///
  /// In id, this message translates to:
  /// **'Bank wajib dipilih'**
  String get bankRequired;

  /// No description provided for @bankAddedSuccess.
  ///
  /// In id, this message translates to:
  /// **'Rekening bank berhasil ditambahkan'**
  String get bankAddedSuccess;

  /// No description provided for @bankUpdatedSuccess.
  ///
  /// In id, this message translates to:
  /// **'Rekening bank berhasil diperbarui'**
  String get bankUpdatedSuccess;

  /// No description provided for @bankSaveFailed.
  ///
  /// In id, this message translates to:
  /// **'Gagal menyimpan rekening'**
  String get bankSaveFailed;

  /// No description provided for @catalogCreateAuctionResetEndAction.
  ///
  /// In id, this message translates to:
  /// **'Atur ulang waktu akhir'**
  String get catalogCreateAuctionResetEndAction;

  /// No description provided for @catalogCreateAuctionOpeningBidLabel.
  ///
  /// In id, this message translates to:
  /// **'Harga Awal'**
  String get catalogCreateAuctionOpeningBidLabel;

  /// No description provided for @catalogCreateAuctionOpeningBidRequired.
  ///
  /// In id, this message translates to:
  /// **'Harga awal wajib diisi'**
  String get catalogCreateAuctionOpeningBidRequired;

  /// No description provided for @catalogCreateAuctionBidIncrementLabel.
  ///
  /// In id, this message translates to:
  /// **'Kenaikan Bid'**
  String get catalogCreateAuctionBidIncrementLabel;

  /// No description provided for @catalogCreateAuctionBidIncrementRequired.
  ///
  /// In id, this message translates to:
  /// **'Kenaikan bid wajib diisi'**
  String get catalogCreateAuctionBidIncrementRequired;

  /// No description provided for @catalogCreateAuctionNumberInvalid.
  ///
  /// In id, this message translates to:
  /// **'Format angka tidak valid'**
  String get catalogCreateAuctionNumberInvalid;

  /// No description provided for @catalogCreateAuctionBuyNowLabel.
  ///
  /// In id, this message translates to:
  /// **'Harga Beli Sekarang (opsional)'**
  String get catalogCreateAuctionBuyNowLabel;

  /// No description provided for @catalogCreateAuctionShippingOptionsTitle.
  ///
  /// In id, this message translates to:
  /// **'Opsi Pengiriman (Opsional)'**
  String get catalogCreateAuctionShippingOptionsTitle;

  /// No description provided for @catalogCreateAuctionShippingOptionsHelper.
  ///
  /// In id, this message translates to:
  /// **'Opsional: pilih opsi pengiriman yang berlaku untuk lelang ini. Boleh dikosongkan — ongkir dapat disepakati lewat penawaran ongkir (shipping quote) di chat.'**
  String get catalogCreateAuctionShippingOptionsHelper;

  /// No description provided for @catalogCreateMediaSection.
  ///
  /// In id, this message translates to:
  /// **'Media Produk'**
  String get catalogCreateMediaSection;

  /// No description provided for @catalogCreateProductInfoSection.
  ///
  /// In id, this message translates to:
  /// **'Informasi Produk'**
  String get catalogCreateProductInfoSection;

  /// No description provided for @catalogCreatePriceSection.
  ///
  /// In id, this message translates to:
  /// **'Harga'**
  String get catalogCreatePriceSection;

  /// No description provided for @catalogCreateShippingSection.
  ///
  /// In id, this message translates to:
  /// **'Pengiriman'**
  String get catalogCreateShippingSection;

  /// No description provided for @catalogCreateVarietiesLoadFailed.
  ///
  /// In id, this message translates to:
  /// **'Gagal memuat daftar varietas. Periksa koneksi lalu coba lagi.'**
  String get catalogCreateVarietiesLoadFailed;

  /// No description provided for @catalogCreateMediaRequired.
  ///
  /// In id, this message translates to:
  /// **'Minimal 1 media wajib diupload'**
  String get catalogCreateMediaRequired;

  /// No description provided for @catalogCreateLoginHeadline.
  ///
  /// In id, this message translates to:
  /// **'Login Diperlukan'**
  String get catalogCreateLoginHeadline;

  /// No description provided for @catalogCreateLoginBody.
  ///
  /// In id, this message translates to:
  /// **'Silakan login untuk melanjutkan.'**
  String get catalogCreateLoginBody;

  /// No description provided for @catalogCreateSignIn.
  ///
  /// In id, this message translates to:
  /// **'Masuk'**
  String get catalogCreateSignIn;

  /// No description provided for @catalogCreateSellerFirstHeadline.
  ///
  /// In id, this message translates to:
  /// **'Jadi Seller Dulu'**
  String get catalogCreateSellerFirstHeadline;

  /// No description provided for @catalogCreateStartSelling.
  ///
  /// In id, this message translates to:
  /// **'Mulai Jualan'**
  String get catalogCreateStartSelling;

  /// No description provided for @catalogCreateSubscriptionExpiredHeadline.
  ///
  /// In id, this message translates to:
  /// **'Langganan Seller Habis'**
  String get catalogCreateSubscriptionExpiredHeadline;

  /// No description provided for @catalogCreateSubscriptionInactiveHeadline.
  ///
  /// In id, this message translates to:
  /// **'Langganan Belum Aktif'**
  String get catalogCreateSubscriptionInactiveHeadline;

  /// No description provided for @catalogCreateRenewSubscription.
  ///
  /// In id, this message translates to:
  /// **'Perpanjang Langganan'**
  String get catalogCreateRenewSubscription;

  /// No description provided for @catalogCreateActivateSubscription.
  ///
  /// In id, this message translates to:
  /// **'Aktifkan Langganan'**
  String get catalogCreateActivateSubscription;

  /// No description provided for @catalogCreateBackSemantic.
  ///
  /// In id, this message translates to:
  /// **'Kembali'**
  String get catalogCreateBackSemantic;

  /// No description provided for @catalogCreateTitleLabel.
  ///
  /// In id, this message translates to:
  /// **'Judul'**
  String get catalogCreateTitleLabel;

  /// No description provided for @catalogCreateTitleHint.
  ///
  /// In id, this message translates to:
  /// **'Contoh: Kohaku 50cm Grade A'**
  String get catalogCreateTitleHint;

  /// No description provided for @catalogCreateTitleRequired.
  ///
  /// In id, this message translates to:
  /// **'Judul wajib diisi'**
  String get catalogCreateTitleRequired;

  /// No description provided for @catalogCreateTitleMaxLength.
  ///
  /// In id, this message translates to:
  /// **'Judul maksimal 200 karakter'**
  String get catalogCreateTitleMaxLength;

  /// No description provided for @catalogCreateDescriptionLabel.
  ///
  /// In id, this message translates to:
  /// **'Deskripsi'**
  String get catalogCreateDescriptionLabel;

  /// No description provided for @catalogCreateDescriptionHint.
  ///
  /// In id, this message translates to:
  /// **'Ceritakan tentang koi Anda...'**
  String get catalogCreateDescriptionHint;

  /// No description provided for @catalogCreateDescriptionMaxLength.
  ///
  /// In id, this message translates to:
  /// **'Deskripsi maksimal 5000 karakter'**
  String get catalogCreateDescriptionMaxLength;

  /// No description provided for @catalogCreateNegotiableTitle.
  ///
  /// In id, this message translates to:
  /// **'Bisa Nego'**
  String get catalogCreateNegotiableTitle;

  /// No description provided for @catalogCreateNegotiableSubtitle.
  ///
  /// In id, this message translates to:
  /// **'Pembeli dapat melakukan negosiasi harga'**
  String get catalogCreateNegotiableSubtitle;

  /// No description provided for @catalogCreateStockTitle.
  ///
  /// In id, this message translates to:
  /// **'Produk punya stock'**
  String get catalogCreateStockTitle;

  /// No description provided for @catalogCreateStockLabel.
  ///
  /// In id, this message translates to:
  /// **'Stok'**
  String get catalogCreateStockLabel;

  /// No description provided for @catalogCreateStockHint.
  ///
  /// In id, this message translates to:
  /// **'Jumlah tersedia'**
  String get catalogCreateStockHint;

  /// No description provided for @catalogCreateStockHelper.
  ///
  /// In id, this message translates to:
  /// **'Untuk koi unik, biarkan 1. Untuk produk stok, sesuaikan jumlahnya.'**
  String get catalogCreateStockHelper;

  /// No description provided for @catalogCreateStockRequired.
  ///
  /// In id, this message translates to:
  /// **'Stok wajib diisi'**
  String get catalogCreateStockRequired;

  /// No description provided for @catalogCreateStockMinimum.
  ///
  /// In id, this message translates to:
  /// **'Stok minimal 1'**
  String get catalogCreateStockMinimum;

  /// No description provided for @catalogCreatePriceLabel.
  ///
  /// In id, this message translates to:
  /// **'Harga (Rp)'**
  String get catalogCreatePriceLabel;

  /// No description provided for @catalogCreatePriceHint.
  ///
  /// In id, this message translates to:
  /// **'Contoh: 500000'**
  String get catalogCreatePriceHint;

  /// No description provided for @catalogCreatePriceRequired.
  ///
  /// In id, this message translates to:
  /// **'Harga wajib diisi'**
  String get catalogCreatePriceRequired;

  /// No description provided for @catalogCreatePriceMinimum.
  ///
  /// In id, this message translates to:
  /// **'Minimal harga {amount}'**
  String catalogCreatePriceMinimum(String amount);

  /// No description provided for @catalogCreateShippingReadinessBody.
  ///
  /// In id, this message translates to:
  /// **'Informasikan kepada pembeli berapa lama waktu yang Anda butuhkan untuk menyiapkan ikan sebelum dikirim.'**
  String get catalogCreateShippingReadinessBody;

  /// No description provided for @catalogCreateForSaleShippingOptionsTitle.
  ///
  /// In id, this message translates to:
  /// **'Opsi Pengiriman untuk For Sale Ini (Opsional)'**
  String get catalogCreateForSaleShippingOptionsTitle;

  /// No description provided for @catalogCreateForSaleShippingOptionsHelper.
  ///
  /// In id, this message translates to:
  /// **'Opsional: pilih opsi pengiriman dari katalog Anda yang berlaku untuk For Sale ini. Boleh dikosongkan — pembeli dan Anda dapat menyepakati ongkir lewat penawaran ongkir (shipping quote) di chat.'**
  String get catalogCreateForSaleShippingOptionsHelper;

  /// No description provided for @commerceKoiVarietyLabel.
  ///
  /// In id, this message translates to:
  /// **'Varietas'**
  String get commerceKoiVarietyLabel;

  /// No description provided for @commerceKoiVarietyHint.
  ///
  /// In id, this message translates to:
  /// **'Pilih varietas'**
  String get commerceKoiVarietyHint;

  /// No description provided for @commerceKoiVarietyCustomOption.
  ///
  /// In id, this message translates to:
  /// **'Custom'**
  String get commerceKoiVarietyCustomOption;

  /// No description provided for @commerceKoiVarietyRequired.
  ///
  /// In id, this message translates to:
  /// **'Varietas wajib diisi'**
  String get commerceKoiVarietyRequired;

  /// No description provided for @commerceKoiVarietyCustomNameRequired.
  ///
  /// In id, this message translates to:
  /// **'Nama varietas custom wajib diisi'**
  String get commerceKoiVarietyCustomNameRequired;

  /// No description provided for @commerceKoiVarietyCustomLabel.
  ///
  /// In id, this message translates to:
  /// **'Nama Varietas'**
  String get commerceKoiVarietyCustomLabel;

  /// No description provided for @commerceKoiVarietyCustomHint.
  ///
  /// In id, this message translates to:
  /// **'Contoh: Kohaku Red, Arwana, Louhan'**
  String get commerceKoiVarietyCustomHint;

  /// No description provided for @commerceKoiGenderLabel.
  ///
  /// In id, this message translates to:
  /// **'Jenis Kelamin'**
  String get commerceKoiGenderLabel;

  /// No description provided for @commerceKoiGenderHint.
  ///
  /// In id, this message translates to:
  /// **'Pilih jenis kelamin'**
  String get commerceKoiGenderHint;

  /// No description provided for @commerceKoiGenderRequired.
  ///
  /// In id, this message translates to:
  /// **'Jenis kelamin wajib dipilih'**
  String get commerceKoiGenderRequired;

  /// No description provided for @commerceKoiSizeLabel.
  ///
  /// In id, this message translates to:
  /// **'Ukuran (cm)'**
  String get commerceKoiSizeLabel;

  /// No description provided for @commerceKoiSizeHint.
  ///
  /// In id, this message translates to:
  /// **'Contoh: 50'**
  String get commerceKoiSizeHint;

  /// No description provided for @commerceKoiSizeRequired.
  ///
  /// In id, this message translates to:
  /// **'Ukuran wajib diisi'**
  String get commerceKoiSizeRequired;

  /// No description provided for @commerceKoiSizeWholeNumber.
  ///
  /// In id, this message translates to:
  /// **'Ukuran diisi angka bulat cm (contoh: 50)'**
  String get commerceKoiSizeWholeNumber;

  /// No description provided for @commerceKoiSizePositive.
  ///
  /// In id, this message translates to:
  /// **'Ukuran harus lebih dari 0'**
  String get commerceKoiSizePositive;

  /// No description provided for @commerceKoiAdditionalTitle.
  ///
  /// In id, this message translates to:
  /// **'Informasi tambahan'**
  String get commerceKoiAdditionalTitle;

  /// No description provided for @commerceKoiAdditionalSubtitle.
  ///
  /// In id, this message translates to:
  /// **'Usia, breeder, bloodline, dan sertifikat'**
  String get commerceKoiAdditionalSubtitle;

  /// No description provided for @commerceKoiAgeLabel.
  ///
  /// In id, this message translates to:
  /// **'Usia (bulan)'**
  String get commerceKoiAgeLabel;

  /// No description provided for @commerceKoiAgeHint.
  ///
  /// In id, this message translates to:
  /// **'Contoh: 24'**
  String get commerceKoiAgeHint;

  /// No description provided for @commerceKoiAgeSuffix.
  ///
  /// In id, this message translates to:
  /// **'bulan'**
  String get commerceKoiAgeSuffix;

  /// No description provided for @commerceKoiAgeInvalid.
  ///
  /// In id, this message translates to:
  /// **'Usia diisi angka 0 atau lebih'**
  String get commerceKoiAgeInvalid;

  /// No description provided for @commerceKoiBreederLabel.
  ///
  /// In id, this message translates to:
  /// **'Breeder'**
  String get commerceKoiBreederLabel;

  /// No description provided for @commerceKoiBreederHint.
  ///
  /// In id, this message translates to:
  /// **'Nama breeder'**
  String get commerceKoiBreederHint;

  /// No description provided for @commerceKoiBloodlineLabel.
  ///
  /// In id, this message translates to:
  /// **'Bloodline'**
  String get commerceKoiBloodlineLabel;

  /// No description provided for @commerceKoiBloodlineHint.
  ///
  /// In id, this message translates to:
  /// **'Keturunan/bloodline'**
  String get commerceKoiBloodlineHint;

  /// No description provided for @commerceKoiCertificateHelper.
  ///
  /// In id, this message translates to:
  /// **'Pilih jenis sertifikat yang ikan ini miliki. Sertifikat adalah keterangan dari seller, bukan unggahan dokumen.'**
  String get commerceKoiCertificateHelper;

  /// No description provided for @commerceKoiCertificateTitle.
  ///
  /// In id, this message translates to:
  /// **'Sertifikat'**
  String get commerceKoiCertificateTitle;

  /// No description provided for @commerceKoiCertificateDisclaimer.
  ///
  /// In id, this message translates to:
  /// **'Berdasarkan pernyataan seller'**
  String get commerceKoiCertificateDisclaimer;

  /// No description provided for @commerceKoiCertificateBreeder.
  ///
  /// In id, this message translates to:
  /// **'Breeder'**
  String get commerceKoiCertificateBreeder;

  /// No description provided for @commerceKoiCertificateContest.
  ///
  /// In id, this message translates to:
  /// **'Kontes'**
  String get commerceKoiCertificateContest;

  /// No description provided for @commerceKoiCertificateImport.
  ///
  /// In id, this message translates to:
  /// **'Import'**
  String get commerceKoiCertificateImport;

  /// No description provided for @commerceKoiCertificateHealth.
  ///
  /// In id, this message translates to:
  /// **'Kesehatan'**
  String get commerceKoiCertificateHealth;

  /// No description provided for @commerceKoiPreparationTitle.
  ///
  /// In id, this message translates to:
  /// **'Waktu Persiapan *'**
  String get commerceKoiPreparationTitle;

  /// No description provided for @editProfilePersonalSection.
  ///
  /// In id, this message translates to:
  /// **'Informasi Profile'**
  String get editProfilePersonalSection;

  /// No description provided for @editProfileFarmSection.
  ///
  /// In id, this message translates to:
  /// **'Informasi Kebun'**
  String get editProfileFarmSection;

  /// No description provided for @editProfileContactSection.
  ///
  /// In id, this message translates to:
  /// **'Kontak & Media Sosial'**
  String get editProfileContactSection;

  /// No description provided for @editProfileUsernameImmutable.
  ///
  /// In id, this message translates to:
  /// **'Nama pengguna bersifat permanen dan tidak dapat diubah'**
  String get editProfileUsernameImmutable;

  /// No description provided for @editProfileBioLabel.
  ///
  /// In id, this message translates to:
  /// **'Bio'**
  String get editProfileBioLabel;

  /// No description provided for @editProfileBioHint.
  ///
  /// In id, this message translates to:
  /// **'Ceritakan tentang diri Anda'**
  String get editProfileBioHint;

  /// No description provided for @editProfileSocialSection.
  ///
  /// In id, this message translates to:
  /// **'Social Media (opsional)'**
  String get editProfileSocialSection;

  /// No description provided for @editProfileSocialSectionBody.
  ///
  /// In id, this message translates to:
  /// **'Akun yang diisi akan tampil publik di profile. Kosongkan untuk menyembunyikan.'**
  String get editProfileSocialSectionBody;

  /// No description provided for @editProfileSocialHandleHint.
  ///
  /// In id, this message translates to:
  /// **'@username atau username'**
  String get editProfileSocialHandleHint;

  /// No description provided for @editProfileSocialPageHint.
  ///
  /// In id, this message translates to:
  /// **'Page Name atau username'**
  String get editProfileSocialPageHint;

  /// No description provided for @editProfileCoverPhoto.
  ///
  /// In id, this message translates to:
  /// **'Foto Sampul'**
  String get editProfileCoverPhoto;

  /// No description provided for @editProfileRemoveCover.
  ///
  /// In id, this message translates to:
  /// **'Hapus Sampul'**
  String get editProfileRemoveCover;

  /// No description provided for @editProfilePersonalAvatar.
  ///
  /// In id, this message translates to:
  /// **'Avatar Pribadi'**
  String get editProfilePersonalAvatar;

  /// No description provided for @editProfileFarmPhoto.
  ///
  /// In id, this message translates to:
  /// **'Foto Kebun'**
  String get editProfileFarmPhoto;

  /// No description provided for @editProfileProfilePhoto.
  ///
  /// In id, this message translates to:
  /// **'Foto Profil'**
  String get editProfileProfilePhoto;

  /// No description provided for @editProfileRemove.
  ///
  /// In id, this message translates to:
  /// **'Hapus'**
  String get editProfileRemove;

  /// No description provided for @editProfileCropCover.
  ///
  /// In id, this message translates to:
  /// **'Potong Foto Sampul'**
  String get editProfileCropCover;

  /// No description provided for @editProfileCropStore.
  ///
  /// In id, this message translates to:
  /// **'Potong Foto Toko'**
  String get editProfileCropStore;

  /// No description provided for @storeNameLabel.
  ///
  /// In id, this message translates to:
  /// **'Nama Toko/Farm'**
  String get storeNameLabel;

  /// No description provided for @storeNameHint.
  ///
  /// In id, this message translates to:
  /// **'Contoh: Mutiara Koi Farm'**
  String get storeNameHint;

  /// No description provided for @storeNameRequired.
  ///
  /// In id, this message translates to:
  /// **'Nama toko/farm wajib diisi'**
  String get storeNameRequired;

  /// No description provided for @editProfileAvatarUploadFailed.
  ///
  /// In id, this message translates to:
  /// **'Foto profil gagal diunggah. Coba lagi.'**
  String get editProfileAvatarUploadFailed;

  /// No description provided for @editProfileCoverUploadFailed.
  ///
  /// In id, this message translates to:
  /// **'Foto sampul gagal diunggah. Coba lagi.'**
  String get editProfileCoverUploadFailed;

  /// No description provided for @editProfileStorePhotoSaveFailed.
  ///
  /// In id, this message translates to:
  /// **'Foto toko gagal disimpan. Coba lagi.'**
  String get editProfileStorePhotoSaveFailed;

  /// No description provided for @editProfileStorePhotoUploadFailed.
  ///
  /// In id, this message translates to:
  /// **'Foto toko gagal diunggah. Coba lagi.'**
  String get editProfileStorePhotoUploadFailed;

  /// No description provided for @editProfileStorePhotoConflict.
  ///
  /// In id, this message translates to:
  /// **'Foto toko sudah berubah di perangkat lain. Simpan ulang untuk mengganti, atau batal.'**
  String get editProfileStorePhotoConflict;

  /// No description provided for @editProfileStoreSaveFailed.
  ///
  /// In id, this message translates to:
  /// **'Nama atau foto toko belum bisa disimpan. Coba lagi.'**
  String get editProfileStoreSaveFailed;

  /// No description provided for @editProfileSaved.
  ///
  /// In id, this message translates to:
  /// **'Profile berhasil diperbarui'**
  String get editProfileSaved;

  /// No description provided for @editProfileSaveFailed.
  ///
  /// In id, this message translates to:
  /// **'Perubahan profile belum bisa disimpan. Periksa isian lalu coba lagi.'**
  String get editProfileSaveFailed;

  /// No description provided for @negotiationSheetTitle.
  ///
  /// In id, this message translates to:
  /// **'Negosiasi Harga'**
  String get negotiationSheetTitle;

  /// No description provided for @negotiationOfferRequired.
  ///
  /// In id, this message translates to:
  /// **'Masukkan harga tawaran'**
  String get negotiationOfferRequired;

  /// No description provided for @negotiationForSalePriceUnavailable.
  ///
  /// In id, this message translates to:
  /// **'Harga For Sale belum tersedia'**
  String get negotiationForSalePriceUnavailable;

  /// No description provided for @negotiationOfferInvalid.
  ///
  /// In id, this message translates to:
  /// **'Harga tidak valid'**
  String get negotiationOfferInvalid;

  /// No description provided for @negotiationOfferMustBePositive.
  ///
  /// In id, this message translates to:
  /// **'Harga harus lebih dari 0'**
  String get negotiationOfferMustBePositive;

  /// No description provided for @negotiationOfferExceedsListing.
  ///
  /// In id, this message translates to:
  /// **'Tawaran tidak boleh melebihi harga For Sale saat ini'**
  String get negotiationOfferExceedsListing;

  /// No description provided for @negotiationCurrentListPrice.
  ///
  /// In id, this message translates to:
  /// **'Harga For Sale saat ini'**
  String get negotiationCurrentListPrice;

  /// No description provided for @negotiationOfferPrompt.
  ///
  /// In id, this message translates to:
  /// **'Masukkan harga tawaran Anda'**
  String get negotiationOfferPrompt;

  /// No description provided for @negotiationOfferAmountLabel.
  ///
  /// In id, this message translates to:
  /// **'Tawaran harga Anda'**
  String get negotiationOfferAmountLabel;

  /// No description provided for @negotiationSendOffer.
  ///
  /// In id, this message translates to:
  /// **'Kirim Penawaran'**
  String get negotiationSendOffer;

  /// No description provided for @negotiationInitialRound.
  ///
  /// In id, this message translates to:
  /// **'Penawaran Awal'**
  String get negotiationInitialRound;

  /// No description provided for @negotiationCounterRound.
  ///
  /// In id, this message translates to:
  /// **'Penawaran Balasan • Ronde {round}'**
  String negotiationCounterRound(int round);

  /// No description provided for @negotiationListPriceLabel.
  ///
  /// In id, this message translates to:
  /// **'Harga For Sale'**
  String get negotiationListPriceLabel;

  /// No description provided for @negotiationOfferPriceLabel.
  ///
  /// In id, this message translates to:
  /// **'Harga Penawaran'**
  String get negotiationOfferPriceLabel;

  /// No description provided for @negotiationAcceptAction.
  ///
  /// In id, this message translates to:
  /// **'Terima'**
  String get negotiationAcceptAction;

  /// No description provided for @negotiationCounterAction.
  ///
  /// In id, this message translates to:
  /// **'Counter'**
  String get negotiationCounterAction;

  /// No description provided for @negotiationRejectAction.
  ///
  /// In id, this message translates to:
  /// **'Tolak'**
  String get negotiationRejectAction;

  /// No description provided for @negotiationWaitingBuyer.
  ///
  /// In id, this message translates to:
  /// **'Menunggu respons pembeli…'**
  String get negotiationWaitingBuyer;

  /// No description provided for @negotiationWaitingSeller.
  ///
  /// In id, this message translates to:
  /// **'Menunggu respons penjual…'**
  String get negotiationWaitingSeller;

  /// No description provided for @negotiationStatusExpired.
  ///
  /// In id, this message translates to:
  /// **'Penawaran Kedaluwarsa'**
  String get negotiationStatusExpired;

  /// No description provided for @negotiationStatusRejected.
  ///
  /// In id, this message translates to:
  /// **'Penawaran Ditolak'**
  String get negotiationStatusRejected;

  /// No description provided for @negotiationStatusApproved.
  ///
  /// In id, this message translates to:
  /// **'Disetujui'**
  String get negotiationStatusApproved;

  /// No description provided for @negotiationAccepted.
  ///
  /// In id, this message translates to:
  /// **'Penawaran diterima — harga disepakati'**
  String get negotiationAccepted;

  /// No description provided for @negotiationAcceptFailed.
  ///
  /// In id, this message translates to:
  /// **'Gagal menerima penawaran'**
  String get negotiationAcceptFailed;

  /// No description provided for @negotiationRejected.
  ///
  /// In id, this message translates to:
  /// **'Penawaran ditolak'**
  String get negotiationRejected;

  /// No description provided for @negotiationRejectFailed.
  ///
  /// In id, this message translates to:
  /// **'Gagal menolak penawaran'**
  String get negotiationRejectFailed;

  /// No description provided for @negotiationCounterSendFailed.
  ///
  /// In id, this message translates to:
  /// **'Gagal mengirim counter. Coba lagi.'**
  String get negotiationCounterSendFailed;

  /// No description provided for @negotiationCounterSent.
  ///
  /// In id, this message translates to:
  /// **'Counter terkirim'**
  String get negotiationCounterSent;

  /// No description provided for @negotiationValidityExpired.
  ///
  /// In id, this message translates to:
  /// **'Berlaku sudah habis'**
  String get negotiationValidityExpired;

  /// No description provided for @negotiationValidityRemaining.
  ///
  /// In id, this message translates to:
  /// **'Berlaku sisa {hours}j {minutes}m'**
  String negotiationValidityRemaining(int hours, int minutes);

  /// No description provided for @negotiationAvailable.
  ///
  /// In id, this message translates to:
  /// **'Tersedia'**
  String get negotiationAvailable;

  /// No description provided for @negotiationUnavailable.
  ///
  /// In id, this message translates to:
  /// **'Tidak tersedia'**
  String get negotiationUnavailable;

  /// No description provided for @negotiationDealApproved.
  ///
  /// In id, this message translates to:
  /// **'Harga Disetujui!'**
  String get negotiationDealApproved;

  /// No description provided for @negotiationDealPrice.
  ///
  /// In id, this message translates to:
  /// **'Harga Deal: {amount}'**
  String negotiationDealPrice(String amount);

  /// No description provided for @negotiationBuyAtDeal.
  ///
  /// In id, this message translates to:
  /// **'Beli dengan Harga Deal'**
  String get negotiationBuyAtDeal;

  /// No description provided for @negotiationWaitingCheckout.
  ///
  /// In id, this message translates to:
  /// **'Menunggu pembeli checkout…'**
  String get negotiationWaitingCheckout;

  /// No description provided for @auctionEditTitle.
  ///
  /// In id, this message translates to:
  /// **'Edit Lelang'**
  String get auctionEditTitle;

  /// No description provided for @auctionEditNoPermission.
  ///
  /// In id, this message translates to:
  /// **'Anda tidak memiliki izin untuk mengedit lelang ini.'**
  String get auctionEditNoPermission;

  /// No description provided for @auctionEditStatusLocked.
  ///
  /// In id, this message translates to:
  /// **'Lelang pada status ini tidak dapat diubah.'**
  String get auctionEditStatusLocked;

  /// No description provided for @auctionEditScheduledOnly.
  ///
  /// In id, this message translates to:
  /// **'Hanya lelang terjadwal yang bisa diedit.'**
  String get auctionEditScheduledOnly;

  /// No description provided for @auctionEditContentScheduledOnly.
  ///
  /// In id, this message translates to:
  /// **'Konten lelang hanya dapat diedit pada status terjadwal.'**
  String get auctionEditContentScheduledOnly;

  /// No description provided for @auctionEditSaveAction.
  ///
  /// In id, this message translates to:
  /// **'Simpan Perubahan'**
  String get auctionEditSaveAction;

  /// No description provided for @auctionEditImmutableNote.
  ///
  /// In id, this message translates to:
  /// **'Konten, harga, dan hasil lelang tidak dapat diubah pada status ini. Pengaturan pengiriman masih dapat diperbarui selama belum ada order.'**
  String get auctionEditImmutableNote;

  /// No description provided for @auctionEditProductUnavailable.
  ///
  /// In id, this message translates to:
  /// **'Produk untuk lelang ini tidak tersedia.'**
  String get auctionEditProductUnavailable;

  /// No description provided for @auctionEditShippingHelper.
  ///
  /// In id, this message translates to:
  /// **'Pilih opsi pengiriman yang berlaku untuk lelang ini. Kosongkan untuk menghapus semua pilihan.'**
  String get auctionEditShippingHelper;

  /// No description provided for @shippingSettingsTitle.
  ///
  /// In id, this message translates to:
  /// **'Pengaturan Pengiriman'**
  String get shippingSettingsTitle;

  /// No description provided for @myForSalesScreenTitle.
  ///
  /// In id, this message translates to:
  /// **'For Sale Saya'**
  String get myForSalesScreenTitle;

  /// No description provided for @myForSalesLoginTitle.
  ///
  /// In id, this message translates to:
  /// **'Login Diperlukan'**
  String get myForSalesLoginTitle;

  /// No description provided for @myForSalesLoginBody.
  ///
  /// In id, this message translates to:
  /// **'Silakan login untuk mengelola For Sale Anda'**
  String get myForSalesLoginBody;

  /// No description provided for @myForSaleDeleteTitle.
  ///
  /// In id, this message translates to:
  /// **'Hapus For Sale'**
  String get myForSaleDeleteTitle;

  /// No description provided for @myForSaleDeleteMessage.
  ///
  /// In id, this message translates to:
  /// **'Apakah Anda yakin ingin menghapus \"{title}\"? Tindakan ini tidak dapat dibatalkan.'**
  String myForSaleDeleteMessage(String title);

  /// No description provided for @myForSaleDeleteConfirm.
  ///
  /// In id, this message translates to:
  /// **'Ya, Hapus'**
  String get myForSaleDeleteConfirm;

  /// No description provided for @myForSaleDeleteFailed.
  ///
  /// In id, this message translates to:
  /// **'Gagal menghapus For Sale. Coba lagi.'**
  String get myForSaleDeleteFailed;

  /// No description provided for @myForSaleDeleted.
  ///
  /// In id, this message translates to:
  /// **'For Sale berhasil dihapus'**
  String get myForSaleDeleted;

  /// No description provided for @forSaleCreatedAt.
  ///
  /// In id, this message translates to:
  /// **'Dibuat {time}'**
  String forSaleCreatedAt(String time);

  /// No description provided for @forSaleStockRemaining.
  ///
  /// In id, this message translates to:
  /// **'Sisa stok: {stock}'**
  String forSaleStockRemaining(int stock);

  /// No description provided for @forSaleInventoryModelUnique.
  ///
  /// In id, this message translates to:
  /// **'Unique'**
  String get forSaleInventoryModelUnique;

  /// No description provided for @forSaleInventoryModelInventory.
  ///
  /// In id, this message translates to:
  /// **'Inventory'**
  String get forSaleInventoryModelInventory;

  /// No description provided for @forSaleShippingNotFound.
  ///
  /// In id, this message translates to:
  /// **'For Sale tidak ditemukan atau bukan milik Anda.'**
  String get forSaleShippingNotFound;

  /// No description provided for @forSaleShippingProductUnavailable.
  ///
  /// In id, this message translates to:
  /// **'Produk untuk For Sale ini tidak tersedia.'**
  String get forSaleShippingProductUnavailable;

  /// No description provided for @forSaleShippingOnlyNote.
  ///
  /// In id, this message translates to:
  /// **'Hanya pengaturan pengiriman yang dapat diubah di sini.'**
  String get forSaleShippingOnlyNote;

  /// No description provided for @forSaleShippingOptionsTitle.
  ///
  /// In id, this message translates to:
  /// **'Opsi Pengiriman Produk'**
  String get forSaleShippingOptionsTitle;

  /// No description provided for @forSaleNegotiableBadge.
  ///
  /// In id, this message translates to:
  /// **'Nego'**
  String get forSaleNegotiableBadge;

  /// No description provided for @checkoutTitle.
  ///
  /// In id, this message translates to:
  /// **'Checkout'**
  String get checkoutTitle;

  /// No description provided for @checkoutDecreaseQuantity.
  ///
  /// In id, this message translates to:
  /// **'Kurangi jumlah'**
  String get checkoutDecreaseQuantity;

  /// No description provided for @checkoutIncreaseQuantity.
  ///
  /// In id, this message translates to:
  /// **'Tambah jumlah'**
  String get checkoutIncreaseQuantity;

  /// No description provided for @checkoutEmailVerificationRequired.
  ///
  /// In id, this message translates to:
  /// **'Verifikasi email kamu diperlukan sebelum melakukan checkout.'**
  String get checkoutEmailVerificationRequired;

  /// No description provided for @checkoutProductIdMissing.
  ///
  /// In id, this message translates to:
  /// **'Product ID belum tersedia.'**
  String get checkoutProductIdMissing;

  /// No description provided for @checkoutProductIdMissingShipping.
  ///
  /// In id, this message translates to:
  /// **'Product ID belum tersedia untuk memuat opsi pengiriman.'**
  String get checkoutProductIdMissingShipping;

  /// No description provided for @checkoutSelectedPaymentMethodUnavailable.
  ///
  /// In id, this message translates to:
  /// **'Metode pembayaran yang dipilih tidak lagi tersedia. Silakan pilih metode lain.'**
  String get checkoutSelectedPaymentMethodUnavailable;

  /// No description provided for @checkoutSelectedPaymentMethodUnavailableShort.
  ///
  /// In id, this message translates to:
  /// **'Metode pembayaran yang dipilih tidak lagi tersedia. Pilih metode lain.'**
  String get checkoutSelectedPaymentMethodUnavailableShort;

  /// No description provided for @checkoutRecipientNameLabel.
  ///
  /// In id, this message translates to:
  /// **'Nama Penerima'**
  String get checkoutRecipientNameLabel;

  /// No description provided for @checkoutRecipientNameHint.
  ///
  /// In id, this message translates to:
  /// **'Nama orang yang menerima paket'**
  String get checkoutRecipientNameHint;

  /// No description provided for @checkoutRecipientNameRequired.
  ///
  /// In id, this message translates to:
  /// **'Nama penerima wajib diisi'**
  String get checkoutRecipientNameRequired;

  /// No description provided for @checkoutRecipientPhoneLabel.
  ///
  /// In id, this message translates to:
  /// **'Nomor HP Penerima'**
  String get checkoutRecipientPhoneLabel;

  /// No description provided for @checkoutRecipientPhoneHint.
  ///
  /// In id, this message translates to:
  /// **'08xxxxxxxxxx'**
  String get checkoutRecipientPhoneHint;

  /// No description provided for @checkoutRecipientPhoneRequired.
  ///
  /// In id, this message translates to:
  /// **'Nomor HP penerima wajib diisi'**
  String get checkoutRecipientPhoneRequired;

  /// No description provided for @checkoutRecipientPhoneInvalid.
  ///
  /// In id, this message translates to:
  /// **'Format nomor HP penerima tidak valid'**
  String get checkoutRecipientPhoneInvalid;

  /// No description provided for @checkoutPaymentMethodLabel.
  ///
  /// In id, this message translates to:
  /// **'Metode Pembayaran'**
  String get checkoutPaymentMethodLabel;

  /// No description provided for @checkoutPaymentFeeChangedTitle.
  ///
  /// In id, this message translates to:
  /// **'Biaya pembayaran berubah'**
  String get checkoutPaymentFeeChangedTitle;

  /// No description provided for @checkoutPaymentFeeChangedBody.
  ///
  /// In id, this message translates to:
  /// **'Biaya layanan untuk metode pembayaran yang dipilih sudah berubah. Kami memuat ulang pilihan dan nominal terbaru. Tinjau total sebelum membuat pesanan.'**
  String get checkoutPaymentFeeChangedBody;

  /// No description provided for @checkoutReloadAction.
  ///
  /// In id, this message translates to:
  /// **'Muat ulang'**
  String get checkoutReloadAction;

  /// No description provided for @checkoutPaymentMethodsReloadFailed.
  ///
  /// In id, this message translates to:
  /// **'Gagal memuat metode pembayaran terbaru. Coba lagi.'**
  String get checkoutPaymentMethodsReloadFailed;

  /// No description provided for @checkoutQuoteAddressMismatchTitle.
  ///
  /// In id, this message translates to:
  /// **'Alamat Tidak Sesuai Penawaran Ongkir'**
  String get checkoutQuoteAddressMismatchTitle;

  /// No description provided for @checkoutQuoteAddressMismatchBody.
  ///
  /// In id, this message translates to:
  /// **'Alamat pengiriman tidak sesuai dengan kota/kabupaten tujuan penawaran. Pilih alamat yang sesuai, atau minta penawaran baru ke penjual.'**
  String get checkoutQuoteAddressMismatchBody;

  /// No description provided for @checkoutQuoteExpiredTitle.
  ///
  /// In id, this message translates to:
  /// **'Penawaran Ongkir Kedaluwarsa'**
  String get checkoutQuoteExpiredTitle;

  /// No description provided for @checkoutQuoteExpiredBody.
  ///
  /// In id, this message translates to:
  /// **'Penawaran ongkir sudah kedaluwarsa. Kembali ke Chat dan minta penawaran ongkir baru ke penjual.'**
  String get checkoutQuoteExpiredBody;

  /// No description provided for @checkoutQuoteNotFoundTitle.
  ///
  /// In id, this message translates to:
  /// **'Penawaran Ongkir Tidak Ditemukan'**
  String get checkoutQuoteNotFoundTitle;

  /// No description provided for @checkoutQuoteNotFoundBody.
  ///
  /// In id, this message translates to:
  /// **'Penawaran ongkir tidak ditemukan. Kembali ke Chat dan minta penawaran ongkir baru ke penjual.'**
  String get checkoutQuoteNotFoundBody;

  /// No description provided for @checkoutQuoteMismatchTitle.
  ///
  /// In id, this message translates to:
  /// **'Penawaran Ongkir Tidak Sesuai'**
  String get checkoutQuoteMismatchTitle;

  /// No description provided for @checkoutQuoteMismatchBody.
  ///
  /// In id, this message translates to:
  /// **'Penawaran ongkir ini tidak cocok dengan checkout. Kembali ke Chat dan gunakan penawaran untuk produk serta percakapan yang benar.'**
  String get checkoutQuoteMismatchBody;

  /// No description provided for @checkoutQuoteInvalidTitle.
  ///
  /// In id, this message translates to:
  /// **'Penawaran Ongkir Tidak Berlaku'**
  String get checkoutQuoteInvalidTitle;

  /// No description provided for @checkoutQuoteInvalidBody.
  ///
  /// In id, this message translates to:
  /// **'Penawaran ongkir sudah tidak berlaku. Kembali ke Chat dan minta penawaran ongkir baru ke penjual.'**
  String get checkoutQuoteInvalidBody;

  /// No description provided for @checkoutUnderstandAction.
  ///
  /// In id, this message translates to:
  /// **'Mengerti'**
  String get checkoutUnderstandAction;

  /// No description provided for @checkoutStayInCheckout.
  ///
  /// In id, this message translates to:
  /// **'Tetap di Checkout'**
  String get checkoutStayInCheckout;

  /// No description provided for @checkoutBackToChat.
  ///
  /// In id, this message translates to:
  /// **'Kembali ke Chat'**
  String get checkoutBackToChat;

  /// No description provided for @checkoutTryAgainPrompt.
  ///
  /// In id, this message translates to:
  /// **'Apakah Anda ingin mencoba lagi?'**
  String get checkoutTryAgainPrompt;

  /// No description provided for @checkoutRefreshPrice.
  ///
  /// In id, this message translates to:
  /// **'Refresh Harga'**
  String get checkoutRefreshPrice;

  /// No description provided for @checkoutBackToForSale.
  ///
  /// In id, this message translates to:
  /// **'Kembali ke For Sale'**
  String get checkoutBackToForSale;

  /// No description provided for @checkoutContactSeller.
  ///
  /// In id, this message translates to:
  /// **'Hubungi Penjual'**
  String get checkoutContactSeller;

  /// No description provided for @checkoutChatOpenFailed.
  ///
  /// In id, this message translates to:
  /// **'Tidak dapat membuka chat penjual.'**
  String get checkoutChatOpenFailed;

  /// No description provided for @checkoutTokenExpiredTitle.
  ///
  /// In id, this message translates to:
  /// **'Waktu Harga Habis'**
  String get checkoutTokenExpiredTitle;

  /// No description provided for @checkoutTokenExpiredBody.
  ///
  /// In id, this message translates to:
  /// **'Harga yang ditampilkan sudah kadaluarsa. Silakan refresh untuk mendapatkan harga terbaru sebelum melanjutkan pembayaran.'**
  String get checkoutTokenExpiredBody;

  /// No description provided for @checkoutPromoInvalidTitle.
  ///
  /// In id, this message translates to:
  /// **'Kode promo tidak dapat digunakan'**
  String get checkoutPromoInvalidTitle;

  /// No description provided for @checkoutPromoInvalidBody.
  ///
  /// In id, this message translates to:
  /// **'Kode promo sudah tidak berlaku. Hapus atau ganti kode promo, lalu buat pesanan kembali.'**
  String get checkoutPromoInvalidBody;

  /// No description provided for @checkoutUncoveredShippingDraft.
  ///
  /// In id, this message translates to:
  /// **'Halo, apakah bisa dibantu ongkir untuk produk ini ke alamat saya?'**
  String get checkoutUncoveredShippingDraft;

  /// No description provided for @checkoutHonestyForSaleUnavailableTitle.
  ///
  /// In id, this message translates to:
  /// **'Produk Tidak Tersedia'**
  String get checkoutHonestyForSaleUnavailableTitle;

  /// No description provided for @checkoutHonestyForSaleUnavailableBody.
  ///
  /// In id, this message translates to:
  /// **'Maaf, produk yang ingin Anda beli sudah tidak tersedia. Produk mungkin telah terjual atau dihapus oleh penjual.'**
  String get checkoutHonestyForSaleUnavailableBody;

  /// No description provided for @checkoutHonestyOutOfStockTitle.
  ///
  /// In id, this message translates to:
  /// **'Stok Habis'**
  String get checkoutHonestyOutOfStockTitle;

  /// No description provided for @checkoutHonestyOutOfStockBody.
  ///
  /// In id, this message translates to:
  /// **'Maaf, stok produk sudah habis. Stok dapat berubah sewaktu-waktu karena prinsip siapa cepat dia dapat.'**
  String get checkoutHonestyOutOfStockBody;

  /// No description provided for @checkoutHonestyNegotiationUnavailableTitle.
  ///
  /// In id, this message translates to:
  /// **'Negosiasi Tidak Valid'**
  String get checkoutHonestyNegotiationUnavailableTitle;

  /// No description provided for @checkoutHonestyNegotiationUnavailableBody.
  ///
  /// In id, this message translates to:
  /// **'Harga negosiasi masih valid, namun produk terkait sudah tidak tersedia. Silakan cari produk lain atau hubungi penjual.'**
  String get checkoutHonestyNegotiationUnavailableBody;

  /// No description provided for @checkoutHonestyAuctionUnavailableTitle.
  ///
  /// In id, this message translates to:
  /// **'Lelang Tidak Valid'**
  String get checkoutHonestyAuctionUnavailableTitle;

  /// No description provided for @checkoutHonestyAuctionUnavailableBody.
  ///
  /// In id, this message translates to:
  /// **'Lelang ini sudah tidak tersedia untuk checkout. Mungkin sudah berakhir atau produk terjual.'**
  String get checkoutHonestyAuctionUnavailableBody;

  /// No description provided for @checkoutHonestyTokenInvalidTitle.
  ///
  /// In id, this message translates to:
  /// **'Token Tidak Valid'**
  String get checkoutHonestyTokenInvalidTitle;

  /// No description provided for @checkoutHonestyTokenInvalidBody.
  ///
  /// In id, this message translates to:
  /// **'Token harga tidak valid. Silakan muat ulang halaman checkout.'**
  String get checkoutHonestyTokenInvalidBody;

  /// No description provided for @checkoutHonestyFirstComeFirstServed.
  ///
  /// In id, this message translates to:
  /// **'Sistem kami menggunakan prinsip siapa cepat dia dapat. Barang tetap tersedia untuk semua pembeli sampai pesanan berhasil dibuat. Ini berarti ada kemungkinan barang sudah terjual saat Anda melakukan checkout.'**
  String get checkoutHonestyFirstComeFirstServed;

  /// No description provided for @checkoutHonestyBrowseProducts.
  ///
  /// In id, this message translates to:
  /// **'Silakan cari produk lain di marketplace.'**
  String get checkoutHonestyBrowseProducts;

  /// No description provided for @checkoutHonestyShippingAddressInvalidTitle.
  ///
  /// In id, this message translates to:
  /// **'Alamat Tidak Valid'**
  String get checkoutHonestyShippingAddressInvalidTitle;

  /// No description provided for @checkoutHonestyShippingAddressInvalidBody.
  ///
  /// In id, this message translates to:
  /// **'Mohon periksa kembali alamat pengiriman Anda.'**
  String get checkoutHonestyShippingAddressInvalidBody;

  /// No description provided for @checkoutShippingNotConfiguredTitle.
  ///
  /// In id, this message translates to:
  /// **'Pengiriman Belum Diatur Penjual'**
  String get checkoutShippingNotConfiguredTitle;

  /// No description provided for @checkoutShippingNotConfiguredBody.
  ///
  /// In id, this message translates to:
  /// **'Penjual belum mengatur pengiriman untuk For Sale ini. Hubungi penjual untuk meminta opsi pengiriman.'**
  String get checkoutShippingNotConfiguredBody;

  /// No description provided for @checkoutShippingOutOfCoverageTitle.
  ///
  /// In id, this message translates to:
  /// **'Di Luar Area Pengiriman'**
  String get checkoutShippingOutOfCoverageTitle;

  /// No description provided for @checkoutShippingOutOfCoverageBody.
  ///
  /// In id, this message translates to:
  /// **'Produk ini di luar area pengiriman. Jika Anda berminat, hubungi seller.'**
  String get checkoutShippingOutOfCoverageBody;

  /// No description provided for @checkoutReadinessMissingProductTitle.
  ///
  /// In id, this message translates to:
  /// **'Lengkapi Data Checkout'**
  String get checkoutReadinessMissingProductTitle;

  /// No description provided for @checkoutReadinessMissingProductMessage.
  ///
  /// In id, this message translates to:
  /// **'Lengkapi data checkout untuk memuat harga dari server.'**
  String get checkoutReadinessMissingProductMessage;

  /// No description provided for @checkoutReadinessMissingAddressTitle.
  ///
  /// In id, this message translates to:
  /// **'Pilih Alamat Pengiriman'**
  String get checkoutReadinessMissingAddressTitle;

  /// No description provided for @checkoutReadinessMissingRecipientNameTitle.
  ///
  /// In id, this message translates to:
  /// **'Lengkapi Nama Penerima'**
  String get checkoutReadinessMissingRecipientNameTitle;

  /// No description provided for @checkoutReadinessMissingRecipientNameMessage.
  ///
  /// In id, this message translates to:
  /// **'Isi nama penerima untuk melanjutkan checkout.'**
  String get checkoutReadinessMissingRecipientNameMessage;

  /// No description provided for @checkoutReadinessMissingRecipientPhoneTitle.
  ///
  /// In id, this message translates to:
  /// **'Lengkapi Nomor HP Penerima'**
  String get checkoutReadinessMissingRecipientPhoneTitle;

  /// No description provided for @checkoutReadinessMissingRecipientPhoneMessage.
  ///
  /// In id, this message translates to:
  /// **'Isi nomor HP penerima untuk melanjutkan checkout.'**
  String get checkoutReadinessMissingRecipientPhoneMessage;

  /// No description provided for @checkoutReadinessInvalidRecipientPhoneTitle.
  ///
  /// In id, this message translates to:
  /// **'Periksa Nomor HP Penerima'**
  String get checkoutReadinessInvalidRecipientPhoneTitle;

  /// No description provided for @checkoutReadinessInvalidRecipientPhoneMessage.
  ///
  /// In id, this message translates to:
  /// **'Format nomor HP penerima tidak valid.'**
  String get checkoutReadinessInvalidRecipientPhoneMessage;

  /// No description provided for @checkoutReadinessMissingShippingTitle.
  ///
  /// In id, this message translates to:
  /// **'Pilih Opsi Pengiriman'**
  String get checkoutReadinessMissingShippingTitle;

  /// No description provided for @checkoutReadinessMissingShippingMessage.
  ///
  /// In id, this message translates to:
  /// **'Pilih opsi pengiriman untuk memuat harga dari server.'**
  String get checkoutReadinessMissingShippingMessage;

  /// No description provided for @checkoutReadinessLoadingTitle.
  ///
  /// In id, this message translates to:
  /// **'Memuat Harga'**
  String get checkoutReadinessLoadingTitle;

  /// No description provided for @checkoutReadinessLoadingMessage.
  ///
  /// In id, this message translates to:
  /// **'Memuat harga dari server...'**
  String get checkoutReadinessLoadingMessage;

  /// No description provided for @checkoutReadinessErrorTitle.
  ///
  /// In id, this message translates to:
  /// **'Gagal Memuat Harga'**
  String get checkoutReadinessErrorTitle;

  /// No description provided for @checkoutReadinessRetryMessage.
  ///
  /// In id, this message translates to:
  /// **'Tap refresh untuk mencoba lagi'**
  String get checkoutReadinessRetryMessage;

  /// No description provided for @checkoutReadinessStaleTitle.
  ///
  /// In id, this message translates to:
  /// **'Harga Perlu Diperbarui'**
  String get checkoutReadinessStaleTitle;

  /// No description provided for @checkoutReadinessStaleMessage.
  ///
  /// In id, this message translates to:
  /// **'Harga perlu diperbarui karena detail checkout berubah.'**
  String get checkoutReadinessStaleMessage;

  /// No description provided for @checkoutReadinessExpiredTitle.
  ///
  /// In id, this message translates to:
  /// **'Harga Kadaluarsa'**
  String get checkoutReadinessExpiredTitle;

  /// No description provided for @checkoutReadinessExpiredMessage.
  ///
  /// In id, this message translates to:
  /// **'Silakan refresh harga terbaru'**
  String get checkoutReadinessExpiredMessage;

  /// No description provided for @checkoutReadinessLoadingPaymentMethodsTitle.
  ///
  /// In id, this message translates to:
  /// **'Memuat Metode Pembayaran'**
  String get checkoutReadinessLoadingPaymentMethodsTitle;

  /// No description provided for @checkoutReadinessLoadingPaymentMethodsMessage.
  ///
  /// In id, this message translates to:
  /// **'Memuat metode pembayaran dari server...'**
  String get checkoutReadinessLoadingPaymentMethodsMessage;

  /// No description provided for @checkoutReadinessPaymentMethodsErrorTitle.
  ///
  /// In id, this message translates to:
  /// **'Gagal Memuat Metode Pembayaran'**
  String get checkoutReadinessPaymentMethodsErrorTitle;

  /// No description provided for @checkoutReadinessPaymentMethodsUnavailableTitle.
  ///
  /// In id, this message translates to:
  /// **'Metode Pembayaran Tidak Tersedia'**
  String get checkoutReadinessPaymentMethodsUnavailableTitle;

  /// No description provided for @checkoutReadinessPaymentMethodsUnavailableMessage.
  ///
  /// In id, this message translates to:
  /// **'Belum ada metode pembayaran yang tersedia saat ini.'**
  String get checkoutReadinessPaymentMethodsUnavailableMessage;

  /// No description provided for @checkoutReadinessMissingPaymentMethodTitle.
  ///
  /// In id, this message translates to:
  /// **'Pilih Metode Pembayaran'**
  String get checkoutReadinessMissingPaymentMethodTitle;

  /// No description provided for @checkoutReadinessMissingPaymentMethodMessage.
  ///
  /// In id, this message translates to:
  /// **'Pilih metode pembayaran untuk melihat total final.'**
  String get checkoutReadinessMissingPaymentMethodMessage;

  /// No description provided for @checkoutReadinessQuoteAddressMismatchTitle.
  ///
  /// In id, this message translates to:
  /// **'Alamat Tidak Sesuai Penawaran'**
  String get checkoutReadinessQuoteAddressMismatchTitle;

  /// No description provided for @checkoutReadinessQuoteAddressMismatchMessage.
  ///
  /// In id, this message translates to:
  /// **'Pilih alamat di kota/kabupaten tujuan penawaran, atau minta penawaran baru ke penjual.'**
  String get checkoutReadinessQuoteAddressMismatchMessage;

  /// No description provided for @checkoutReadinessQuoteUnavailableMessage.
  ///
  /// In id, this message translates to:
  /// **'Penawaran ongkir sudah tidak berlaku. Minta penawaran baru ke penjual.'**
  String get checkoutReadinessQuoteUnavailableMessage;

  /// No description provided for @checkoutReadinessReadyTitle.
  ///
  /// In id, this message translates to:
  /// **'Harga Terkunci'**
  String get checkoutReadinessReadyTitle;

  /// No description provided for @discountManageTitle.
  ///
  /// In id, this message translates to:
  /// **'Kelola Diskon'**
  String get discountManageTitle;

  /// No description provided for @discountLoginRequired.
  ///
  /// In id, this message translates to:
  /// **'Silakan masuk terlebih dahulu'**
  String get discountLoginRequired;

  /// No description provided for @discountManageGuideTooltip.
  ///
  /// In id, this message translates to:
  /// **'Panduan Kelola Diskon'**
  String get discountManageGuideTooltip;

  /// No description provided for @discountTabActive.
  ///
  /// In id, this message translates to:
  /// **'Aktif'**
  String get discountTabActive;

  /// No description provided for @discountTabExpired.
  ///
  /// In id, this message translates to:
  /// **'Kedaluwarsa'**
  String get discountTabExpired;

  /// No description provided for @discountTabInactive.
  ///
  /// In id, this message translates to:
  /// **'Nonaktif'**
  String get discountTabInactive;

  /// No description provided for @discountEmptyActive.
  ///
  /// In id, this message translates to:
  /// **'Tidak ada diskon aktif'**
  String get discountEmptyActive;

  /// No description provided for @discountEmptyExpired.
  ///
  /// In id, this message translates to:
  /// **'Tidak ada diskon kedaluwarsa'**
  String get discountEmptyExpired;

  /// No description provided for @discountEmptyInactive.
  ///
  /// In id, this message translates to:
  /// **'Tidak ada diskon nonaktif'**
  String get discountEmptyInactive;

  /// No description provided for @discountEmptyBody.
  ///
  /// In id, this message translates to:
  /// **'Diskon akan muncul di sini.'**
  String get discountEmptyBody;

  /// No description provided for @discountCreateAction.
  ///
  /// In id, this message translates to:
  /// **'Buat Diskon'**
  String get discountCreateAction;

  /// No description provided for @discountDeactivateTitle.
  ///
  /// In id, this message translates to:
  /// **'Nonaktifkan Diskon'**
  String get discountDeactivateTitle;

  /// No description provided for @discountDeactivateUsedBody.
  ///
  /// In id, this message translates to:
  /// **'Diskon ini sudah digunakan {count} kali. Buyer yang sedang checkout dengan diskon ini tidak akan bisa submit order. Lanjutkan?'**
  String discountDeactivateUsedBody(int count);

  /// No description provided for @discountDeactivateAction.
  ///
  /// In id, this message translates to:
  /// **'Deactivate'**
  String get discountDeactivateAction;

  /// No description provided for @discountActivateAction.
  ///
  /// In id, this message translates to:
  /// **'Activate'**
  String get discountActivateAction;

  /// No description provided for @discountActivated.
  ///
  /// In id, this message translates to:
  /// **'Diskon diaktifkan'**
  String get discountActivated;

  /// No description provided for @discountDeactivated.
  ///
  /// In id, this message translates to:
  /// **'Diskon dinonaktifkan'**
  String get discountDeactivated;

  /// No description provided for @discountDeleteTitle.
  ///
  /// In id, this message translates to:
  /// **'Hapus Diskon'**
  String get discountDeleteTitle;

  /// No description provided for @discountDeleteUsedBody.
  ///
  /// In id, this message translates to:
  /// **'Diskon ini telah digunakan {count} kali dan tidak dapat dihapus.'**
  String discountDeleteUsedBody(int count);

  /// No description provided for @discountDeleteConfirmBody.
  ///
  /// In id, this message translates to:
  /// **'Apakah Anda yakin ingin menghapus diskon \"{code}\"? Tindakan ini tidak dapat dibatalkan.'**
  String discountDeleteConfirmBody(String code);

  /// No description provided for @discountDeleted.
  ///
  /// In id, this message translates to:
  /// **'Diskon dihapus'**
  String get discountDeleted;

  /// No description provided for @discountGuideTitle.
  ///
  /// In id, this message translates to:
  /// **'Panduan Pengelolaan Diskon'**
  String get discountGuideTitle;

  /// No description provided for @discountGuideClose.
  ///
  /// In id, this message translates to:
  /// **'Mengerti'**
  String get discountGuideClose;

  /// No description provided for @discountGuideEditTitle.
  ///
  /// In id, this message translates to:
  /// **'Ubah'**
  String get discountGuideEditTitle;

  /// No description provided for @discountGuideEditBody.
  ///
  /// In id, this message translates to:
  /// **'Ubah informasi diskon yang telah dibuat.'**
  String get discountGuideEditBody;

  /// No description provided for @discountGuideEditRuleUnused.
  ///
  /// In id, this message translates to:
  /// **'• Diskon belum pernah digunakan: Semua kolom dapat diubah'**
  String get discountGuideEditRuleUnused;

  /// No description provided for @discountGuideEditRuleUsed.
  ///
  /// In id, this message translates to:
  /// **'• Diskon sudah digunakan: Hanya beberapa kolom yang dapat diubah (status, deskripsi, perpanjang periode, tambah batas)'**
  String get discountGuideEditRuleUsed;

  /// No description provided for @discountGuideToggleTitle.
  ///
  /// In id, this message translates to:
  /// **'Nonaktifkan / Aktifkan'**
  String get discountGuideToggleTitle;

  /// No description provided for @discountGuideToggleBody.
  ///
  /// In id, this message translates to:
  /// **'Ubah status aktif/nonaktif diskon.'**
  String get discountGuideToggleBody;

  /// No description provided for @discountGuideToggleRule1.
  ///
  /// In id, this message translates to:
  /// **'• Aktifkan: Diskon dapat digunakan oleh pembeli'**
  String get discountGuideToggleRule1;

  /// No description provided for @discountGuideToggleRule2.
  ///
  /// In id, this message translates to:
  /// **'• Nonaktifkan: Pembeli tidak dapat menggunakan diskon ini'**
  String get discountGuideToggleRule2;

  /// No description provided for @discountGuideToggleRule3.
  ///
  /// In id, this message translates to:
  /// **'• Jika diskon sudah digunakan, peringatan akan muncul saat menonaktifkan'**
  String get discountGuideToggleRule3;

  /// No description provided for @discountGuideDeleteBody.
  ///
  /// In id, this message translates to:
  /// **'Hapus diskon secara permanen dari sistem.'**
  String get discountGuideDeleteBody;

  /// No description provided for @discountGuideDeleteRule1.
  ///
  /// In id, this message translates to:
  /// **'• Hanya diskon yang belum pernah digunakan yang dapat dihapus'**
  String get discountGuideDeleteRule1;

  /// No description provided for @discountGuideDeleteRule2.
  ///
  /// In id, this message translates to:
  /// **'• Diskon yang sudah digunakan tidak dapat dihapus (untuk jejak audit)'**
  String get discountGuideDeleteRule2;

  /// No description provided for @discountGuideDeleteRule3.
  ///
  /// In id, this message translates to:
  /// **'• Tindakan ini tidak dapat dibatalkan'**
  String get discountGuideDeleteRule3;

  /// No description provided for @discountGuideTip.
  ///
  /// In id, this message translates to:
  /// **'Tips: Gunakan \"Nonaktifkan\" untuk menghentikan diskon sementara, dan \"Hapus\" untuk membersihkan diskon yang salah input atau untuk pengujian.'**
  String get discountGuideTip;

  /// No description provided for @discountExpiresOn.
  ///
  /// In id, this message translates to:
  /// **'Expires: {date}'**
  String discountExpiresOn(String date);

  /// No description provided for @discountUsed.
  ///
  /// In id, this message translates to:
  /// **'Used: {count}'**
  String discountUsed(int count);

  /// No description provided for @discountUsedOfLimit.
  ///
  /// In id, this message translates to:
  /// **'Used: {used}/{limit}'**
  String discountUsedOfLimit(int used, int limit);

  /// No description provided for @discountAppliesForSale.
  ///
  /// In id, this message translates to:
  /// **'For Sale'**
  String get discountAppliesForSale;

  /// No description provided for @discountAppliesAuction.
  ///
  /// In id, this message translates to:
  /// **'Auction'**
  String get discountAppliesAuction;

  /// No description provided for @discountAppliesBoth.
  ///
  /// In id, this message translates to:
  /// **'Both'**
  String get discountAppliesBoth;

  /// No description provided for @discountStatusExpired.
  ///
  /// In id, this message translates to:
  /// **'Kedaluwarsa'**
  String get discountStatusExpired;

  /// No description provided for @discountStatusInactive.
  ///
  /// In id, this message translates to:
  /// **'Nonaktif'**
  String get discountStatusInactive;

  /// No description provided for @discountStatusActive.
  ///
  /// In id, this message translates to:
  /// **'Aktif'**
  String get discountStatusActive;

  /// No description provided for @discountValuePercentOff.
  ///
  /// In id, this message translates to:
  /// **'{percent}% OFF'**
  String discountValuePercentOff(int percent);

  /// No description provided for @discountValueAmountOff.
  ///
  /// In id, this message translates to:
  /// **'{amount} OFF'**
  String discountValueAmountOff(String amount);

  /// No description provided for @discountEditAction.
  ///
  /// In id, this message translates to:
  /// **'Ubah'**
  String get discountEditAction;

  /// No description provided for @discountCodeHint.
  ///
  /// In id, this message translates to:
  /// **'Masukkan kode promo'**
  String get discountCodeHint;

  /// No description provided for @discountCodeClear.
  ///
  /// In id, this message translates to:
  /// **'Bersihkan'**
  String get discountCodeClear;

  /// No description provided for @discountApplyAction.
  ///
  /// In id, this message translates to:
  /// **'Terapkan'**
  String get discountApplyAction;

  /// No description provided for @discountChecking.
  ///
  /// In id, this message translates to:
  /// **'Memeriksa kode promo...'**
  String get discountChecking;

  /// No description provided for @discountCheckFailed.
  ///
  /// In id, this message translates to:
  /// **'Gagal memeriksa kode promo. Periksa koneksi lalu coba lagi.'**
  String get discountCheckFailed;

  /// No description provided for @discountCodeRequired.
  ///
  /// In id, this message translates to:
  /// **'Kode promo wajib diisi'**
  String get discountCodeRequired;

  /// No description provided for @discountCodeInvalidChars.
  ///
  /// In id, this message translates to:
  /// **'Kode promo hanya boleh berisi huruf A-Z dan angka 0-9'**
  String get discountCodeInvalidChars;

  /// No description provided for @discountCodeTooShort.
  ///
  /// In id, this message translates to:
  /// **'Kode promo minimal 3 karakter'**
  String get discountCodeTooShort;

  /// No description provided for @discountCodeTooLong.
  ///
  /// In id, this message translates to:
  /// **'Kode promo maksimal 20 karakter'**
  String get discountCodeTooLong;

  /// No description provided for @discountInvalidCode.
  ///
  /// In id, this message translates to:
  /// **'Kode promo tidak valid.'**
  String get discountInvalidCode;

  /// No description provided for @discountInactive.
  ///
  /// In id, this message translates to:
  /// **'Kode promo sedang tidak aktif.'**
  String get discountInactive;

  /// No description provided for @discountExpired.
  ///
  /// In id, this message translates to:
  /// **'Kode promo sudah kedaluwarsa.'**
  String get discountExpired;

  /// No description provided for @discountUsageLimitExceeded.
  ///
  /// In id, this message translates to:
  /// **'Kuota kode promo sudah habis.'**
  String get discountUsageLimitExceeded;

  /// No description provided for @discountMinPurchaseNotMet.
  ///
  /// In id, this message translates to:
  /// **'Belum memenuhi minimum pembelian untuk kode promo ini.'**
  String get discountMinPurchaseNotMet;

  /// No description provided for @discountNotApplicableForOrder.
  ///
  /// In id, this message translates to:
  /// **'Kode promo tidak dapat digunakan untuk pesanan ini.'**
  String get discountNotApplicableForOrder;

  /// No description provided for @discountContextUnavailable.
  ///
  /// In id, this message translates to:
  /// **'Produk tidak dapat dibeli untuk checkout ini.'**
  String get discountContextUnavailable;

  /// No description provided for @discountSystemError.
  ///
  /// In id, this message translates to:
  /// **'Kode promo tidak dapat diperiksa saat ini. Silakan coba lagi.'**
  String get discountSystemError;

  /// No description provided for @discountUpdateDescriptionRequired.
  ///
  /// In id, this message translates to:
  /// **'Deskripsi tidak boleh kosong'**
  String get discountUpdateDescriptionRequired;

  /// No description provided for @discountUpdateCannotShortenValidity.
  ///
  /// In id, this message translates to:
  /// **'Tidak dapat memperpendek masa berlaku diskon yang sudah digunakan.'**
  String get discountUpdateCannotShortenValidity;

  /// No description provided for @discountUpdateUsageLimitBelowCurrent.
  ///
  /// In id, this message translates to:
  /// **'Batas penggunaan tidak boleh kurang dari penggunaan saat ini.'**
  String get discountUpdateUsageLimitBelowCurrent;

  /// No description provided for @discountUserNotFound.
  ///
  /// In id, this message translates to:
  /// **'Pengguna tidak ditemukan'**
  String get discountUserNotFound;

  /// No description provided for @discountCreateSuccess.
  ///
  /// In id, this message translates to:
  /// **'Diskon berhasil dibuat!'**
  String get discountCreateSuccess;

  /// No description provided for @discountGenericError.
  ///
  /// In id, this message translates to:
  /// **'Terjadi kesalahan. Coba lagi.'**
  String get discountGenericError;

  /// No description provided for @discountDiscardTitle.
  ///
  /// In id, this message translates to:
  /// **'Buang Perubahan?'**
  String get discountDiscardTitle;

  /// No description provided for @discountDiscardBody.
  ///
  /// In id, this message translates to:
  /// **'Anda memiliki perubahan yang belum disimpan. Yakin ingin keluar?'**
  String get discountDiscardBody;

  /// No description provided for @discountDiscardAction.
  ///
  /// In id, this message translates to:
  /// **'Discard'**
  String get discountDiscardAction;

  /// No description provided for @discountCreateTitle.
  ///
  /// In id, this message translates to:
  /// **'Buat Diskon Baru'**
  String get discountCreateTitle;

  /// No description provided for @discountUpdateValidationFailed.
  ///
  /// In id, this message translates to:
  /// **'Validasi gagal'**
  String get discountUpdateValidationFailed;

  /// No description provided for @discountUpdateSuccess.
  ///
  /// In id, this message translates to:
  /// **'Diskon berhasil diperbarui!'**
  String get discountUpdateSuccess;

  /// No description provided for @discountUsedBannerTitle.
  ///
  /// In id, this message translates to:
  /// **'Diskon Sudah Digunakan'**
  String get discountUsedBannerTitle;

  /// No description provided for @discountUsedBannerBody.
  ///
  /// In id, this message translates to:
  /// **'Diskon ini telah digunakan {count} kali. Beberapa kolom tidak dapat diubah untuk menjaga konsistensi data.'**
  String discountUsedBannerBody(int count);

  /// No description provided for @discountUsedBannerWhatChanges.
  ///
  /// In id, this message translates to:
  /// **'Yang dapat diubah:'**
  String get discountUsedBannerWhatChanges;

  /// No description provided for @discountUsedBannerRuleDescription.
  ///
  /// In id, this message translates to:
  /// **'• Description'**
  String get discountUsedBannerRuleDescription;

  /// No description provided for @discountUsedBannerRuleExtend.
  ///
  /// In id, this message translates to:
  /// **'• Perpanjang tanggal kedaluwarsa'**
  String get discountUsedBannerRuleExtend;

  /// No description provided for @discountUsedBannerRuleAddLimit.
  ///
  /// In id, this message translates to:
  /// **'• Tambah batas penggunaan'**
  String get discountUsedBannerRuleAddLimit;

  /// No description provided for @discountEditTitle.
  ///
  /// In id, this message translates to:
  /// **'Edit Diskon'**
  String get discountEditTitle;

  /// No description provided for @discountSaveChanges.
  ///
  /// In id, this message translates to:
  /// **'Simpan Perubahan'**
  String get discountSaveChanges;

  /// No description provided for @discountBasicInfoTitle.
  ///
  /// In id, this message translates to:
  /// **'Informasi Dasar'**
  String get discountBasicInfoTitle;

  /// No description provided for @discountCodeLabel.
  ///
  /// In id, this message translates to:
  /// **'Kode Diskon'**
  String get discountCodeLabel;

  /// No description provided for @discountCodeHintExample.
  ///
  /// In id, this message translates to:
  /// **'Contoh: KOHAKU50'**
  String get discountCodeHintExample;

  /// No description provided for @discountDescriptionLabel.
  ///
  /// In id, this message translates to:
  /// **'Deskripsi (Opsional)'**
  String get discountDescriptionLabel;

  /// No description provided for @discountDescriptionHintExample.
  ///
  /// In id, this message translates to:
  /// **'Contoh: diskon 50% untuk semua Kohaku'**
  String get discountDescriptionHintExample;

  /// No description provided for @discountCodeImmutableNote.
  ///
  /// In id, this message translates to:
  /// **'Kode diskon tidak dapat diubah setelah dibuat'**
  String get discountCodeImmutableNote;

  /// No description provided for @discountAppliesToTitle.
  ///
  /// In id, this message translates to:
  /// **'Diskon Berlaku Untuk'**
  String get discountAppliesToTitle;

  /// No description provided for @discountSalesTypeLabel.
  ///
  /// In id, this message translates to:
  /// **'Tipe Penjualan'**
  String get discountSalesTypeLabel;

  /// No description provided for @discountSalesTypeHint.
  ///
  /// In id, this message translates to:
  /// **'Pilih tipe penjualan'**
  String get discountSalesTypeHint;

  /// No description provided for @discountSalesTypeForSale.
  ///
  /// In id, this message translates to:
  /// **'For Sale'**
  String get discountSalesTypeForSale;

  /// No description provided for @discountSalesTypeAuction.
  ///
  /// In id, this message translates to:
  /// **'Lelang'**
  String get discountSalesTypeAuction;

  /// No description provided for @discountSalesTypeBoth.
  ///
  /// In id, this message translates to:
  /// **'Keduanya'**
  String get discountSalesTypeBoth;

  /// No description provided for @discountAppliesToBody.
  ///
  /// In id, this message translates to:
  /// **'Diskon berlaku untuk semua item pada tipe penjualan yang dipilih.'**
  String get discountAppliesToBody;

  /// No description provided for @discountTypeValueTitle.
  ///
  /// In id, this message translates to:
  /// **'Jenis & Nilai'**
  String get discountTypeValueTitle;

  /// No description provided for @discountTypeLabel.
  ///
  /// In id, this message translates to:
  /// **'Jenis Diskon *'**
  String get discountTypeLabel;

  /// No description provided for @discountTypePercentage.
  ///
  /// In id, this message translates to:
  /// **'Percentage (%)'**
  String get discountTypePercentage;

  /// No description provided for @discountTypeFlatAmount.
  ///
  /// In id, this message translates to:
  /// **'Diskon Harga (Rp)'**
  String get discountTypeFlatAmount;

  /// No description provided for @discountPercentageValueLabel.
  ///
  /// In id, this message translates to:
  /// **'Nilai Persentase (%) *'**
  String get discountPercentageValueLabel;

  /// No description provided for @discountAmountValueLabel.
  ///
  /// In id, this message translates to:
  /// **'Jumlah Diskon (Rp) *'**
  String get discountAmountValueLabel;

  /// No description provided for @discountPercentageHint.
  ///
  /// In id, this message translates to:
  /// **'Example: 50'**
  String get discountPercentageHint;

  /// No description provided for @discountAmountHint.
  ///
  /// In id, this message translates to:
  /// **'Example: 100000'**
  String get discountAmountHint;

  /// No description provided for @discountValueRequired.
  ///
  /// In id, this message translates to:
  /// **'Nilai diskon wajib diisi'**
  String get discountValueRequired;

  /// No description provided for @discountValuePositive.
  ///
  /// In id, this message translates to:
  /// **'Nilai harus lebih besar dari 0'**
  String get discountValuePositive;

  /// No description provided for @discountPercentageMax.
  ///
  /// In id, this message translates to:
  /// **'Persentase maksimum 100%'**
  String get discountPercentageMax;

  /// No description provided for @discountLimitsTitle.
  ///
  /// In id, this message translates to:
  /// **'Limits'**
  String get discountLimitsTitle;

  /// No description provided for @discountMinPurchaseLabel.
  ///
  /// In id, this message translates to:
  /// **'Jumlah Pembelian Minimum (Opsional)'**
  String get discountMinPurchaseLabel;

  /// No description provided for @discountMinPurchaseBody.
  ///
  /// In id, this message translates to:
  /// **'Pembeli harus membeli minimal sejumlah ini untuk menggunakan kode diskon.'**
  String get discountMinPurchaseBody;

  /// No description provided for @discountMinPurchaseInvalid.
  ///
  /// In id, this message translates to:
  /// **'Minimum purchase tidak valid'**
  String get discountMinPurchaseInvalid;

  /// No description provided for @discountUsageLimitLabel.
  ///
  /// In id, this message translates to:
  /// **'Batas Total Penggunaan (Opsional)'**
  String get discountUsageLimitLabel;

  /// No description provided for @discountUsageLimitHint.
  ///
  /// In id, this message translates to:
  /// **'Example: 100'**
  String get discountUsageLimitHint;

  /// No description provided for @discountUsageLimitBody.
  ///
  /// In id, this message translates to:
  /// **'Batasi total penggunaan kode ini oleh semua pembeli. Biarkan kosong untuk tanpa batas.'**
  String get discountUsageLimitBody;

  /// No description provided for @discountUsageLimitInvalid.
  ///
  /// In id, this message translates to:
  /// **'Usage limit tidak valid'**
  String get discountUsageLimitInvalid;

  /// No description provided for @discountCreateCodeAlreadyUsed.
  ///
  /// In id, this message translates to:
  /// **'Kode diskon ini sudah digunakan'**
  String get discountCreateCodeAlreadyUsed;

  /// No description provided for @discountCreateExpiryNotFuture.
  ///
  /// In id, this message translates to:
  /// **'Tanggal kedaluwarsa harus di masa depan'**
  String get discountCreateExpiryNotFuture;

  /// No description provided for @discountCreatePercentageOutOfRange.
  ///
  /// In id, this message translates to:
  /// **'Nilai diskon persentase harus antara 1-100'**
  String get discountCreatePercentageOutOfRange;

  /// No description provided for @discountCreateAmountNotPositive.
  ///
  /// In id, this message translates to:
  /// **'Nilai diskon harus lebih dari 0'**
  String get discountCreateAmountNotPositive;

  /// No description provided for @discountCreateSellerRequired.
  ///
  /// In id, this message translates to:
  /// **'Seller ID harus diisi untuk diskon'**
  String get discountCreateSellerRequired;

  /// No description provided for @discountCreateFailed.
  ///
  /// In id, this message translates to:
  /// **'Gagal membuat diskon. Silakan coba lagi.'**
  String get discountCreateFailed;

  /// No description provided for @discountExpiryTitle.
  ///
  /// In id, this message translates to:
  /// **'Tanggal Kedaluwarsa'**
  String get discountExpiryTitle;

  /// No description provided for @discountExpiresOnLabel.
  ///
  /// In id, this message translates to:
  /// **'Berlaku Sampai *'**
  String get discountExpiresOnLabel;

  /// No description provided for @discountValidityBody.
  ///
  /// In id, this message translates to:
  /// **'Diskon aktif segera dan kedaluwarsa pada tanggal yang dipilih.'**
  String get discountValidityBody;

  /// No description provided for @promotionCreateTitle.
  ///
  /// In id, this message translates to:
  /// **'Buat Promosi'**
  String get promotionCreateTitle;

  /// No description provided for @promotionKindLabel.
  ///
  /// In id, this message translates to:
  /// **'Jenis Promosi'**
  String get promotionKindLabel;

  /// No description provided for @promotionKindHint.
  ///
  /// In id, this message translates to:
  /// **'Pilih jenis promosi'**
  String get promotionKindHint;

  /// No description provided for @promotionKindInternal.
  ///
  /// In id, this message translates to:
  /// **'Internal (For Sale/Lelang)'**
  String get promotionKindInternal;

  /// No description provided for @promotionKindExternal.
  ///
  /// In id, this message translates to:
  /// **'Eksternal (Event/Bisnis)'**
  String get promotionKindExternal;

  /// No description provided for @promotionProductsLabel.
  ///
  /// In id, this message translates to:
  /// **'Produk yang dipromosikan'**
  String get promotionProductsLabel;

  /// No description provided for @promotionProductsEmptyHint.
  ///
  /// In id, this message translates to:
  /// **'Pilih minimal 1 produk. Urutan pilihan menjadi urutan promosi (maksimal {max}).'**
  String promotionProductsEmptyHint(int max);

  /// No description provided for @promotionAddProduct.
  ///
  /// In id, this message translates to:
  /// **'Tambah Produk'**
  String get promotionAddProduct;

  /// No description provided for @promotionDurationLabel.
  ///
  /// In id, this message translates to:
  /// **'Durasi (hari)'**
  String get promotionDurationLabel;

  /// No description provided for @promotionDurationHint.
  ///
  /// In id, this message translates to:
  /// **'3'**
  String get promotionDurationHint;

  /// No description provided for @promotionDurationPositive.
  ///
  /// In id, this message translates to:
  /// **'Durasi harus >0'**
  String get promotionDurationPositive;

  /// No description provided for @promotionBudgetLabel.
  ///
  /// In id, this message translates to:
  /// **'Total Anggaran Promosi (Rupiah)'**
  String get promotionBudgetLabel;

  /// No description provided for @promotionBudgetHint.
  ///
  /// In id, this message translates to:
  /// **'30000'**
  String get promotionBudgetHint;

  /// No description provided for @promotionBudgetHelper.
  ///
  /// In id, this message translates to:
  /// **'Total anggaran promosi sebelum penggunaan Kredit Promosi. Kredit Promosi dipakai otomatis sebagai sumber dana pertama.'**
  String get promotionBudgetHelper;

  /// No description provided for @promotionBudgetPositive.
  ///
  /// In id, this message translates to:
  /// **'Total budget harus >0'**
  String get promotionBudgetPositive;

  /// No description provided for @promotionRegionTargetLabel.
  ///
  /// In id, this message translates to:
  /// **'Target Wilayah'**
  String get promotionRegionTargetLabel;

  /// No description provided for @promotionNationwide.
  ///
  /// In id, this message translates to:
  /// **'Seluruh Indonesia'**
  String get promotionNationwide;

  /// No description provided for @promotionNationwideSubtitle.
  ///
  /// In id, this message translates to:
  /// **'Distribusi ke seluruh wilayah'**
  String get promotionNationwideSubtitle;

  /// No description provided for @promotionNationwideBody.
  ///
  /// In id, this message translates to:
  /// **'Promosi akan didistribusikan ke seluruh Indonesia.'**
  String get promotionNationwideBody;

  /// No description provided for @promotionRegionRequiredBody.
  ///
  /// In id, this message translates to:
  /// **'Pilih minimal satu kota/kabupaten, atau pilih Seluruh Indonesia.'**
  String get promotionRegionRequiredBody;

  /// No description provided for @promotionPickRegion.
  ///
  /// In id, this message translates to:
  /// **'Pilih Wilayah'**
  String get promotionPickRegion;

  /// No description provided for @promotionPickRegionCount.
  ///
  /// In id, this message translates to:
  /// **'Pilih Wilayah ({count})'**
  String promotionPickRegionCount(int count);

  /// No description provided for @promotionRegionSelectedCount.
  ///
  /// In id, this message translates to:
  /// **'{count} kota/kabupaten dipilih'**
  String promotionRegionSelectedCount(int count);

  /// No description provided for @promotionRegionLoadFailed.
  ///
  /// In id, this message translates to:
  /// **'Gagal memuat wilayah'**
  String get promotionRegionLoadFailed;

  /// No description provided for @promotionRegionEmpty.
  ///
  /// In id, this message translates to:
  /// **'Tidak ada kota/kabupaten'**
  String get promotionRegionEmpty;

  /// No description provided for @promotionCityLoadFailed.
  ///
  /// In id, this message translates to:
  /// **'Gagal memuat kota/kabupaten'**
  String get promotionCityLoadFailed;

  /// No description provided for @promotionFundingTitle.
  ///
  /// In id, this message translates to:
  /// **'Rincian Pembayaran'**
  String get promotionFundingTitle;

  /// No description provided for @promotionFundingBaselineHint.
  ///
  /// In id, this message translates to:
  /// **'Lengkapi produk, durasi, dan total budget promosi untuk melihat rincian pembayaran.'**
  String get promotionFundingBaselineHint;

  /// No description provided for @promotionFundingGeographyHint.
  ///
  /// In id, this message translates to:
  /// **'Pilih target wilayah untuk menghitung rincian pembayaran.'**
  String get promotionFundingGeographyHint;

  /// No description provided for @promotionFundingUnavailable.
  ///
  /// In id, this message translates to:
  /// **'Rincian pembayaran belum tersedia.'**
  String get promotionFundingUnavailable;

  /// No description provided for @promotionFundingPreviewFailed.
  ///
  /// In id, this message translates to:
  /// **'Gagal menghitung rincian pembayaran promosi'**
  String get promotionFundingPreviewFailed;

  /// No description provided for @promotionFundingCostFailed.
  ///
  /// In id, this message translates to:
  /// **'Gagal menghitung biaya promosi'**
  String get promotionFundingCostFailed;

  /// No description provided for @promotionTotalBudget.
  ///
  /// In id, this message translates to:
  /// **'Total anggaran'**
  String get promotionTotalBudget;

  /// No description provided for @promotionCreditAvailable.
  ///
  /// In id, this message translates to:
  /// **'Kredit Promosi tersedia'**
  String get promotionCreditAvailable;

  /// No description provided for @promotionCreditApplied.
  ///
  /// In id, this message translates to:
  /// **'Kredit Promosi digunakan'**
  String get promotionCreditApplied;

  /// No description provided for @promotionDirectPayment.
  ///
  /// In id, this message translates to:
  /// **'Pembayaran langsung'**
  String get promotionDirectPayment;

  /// No description provided for @promotionFundingCoveredByCredit.
  ///
  /// In id, this message translates to:
  /// **'Kredit Promosi menutup seluruh total budget. Tidak ada pembayaran langsung.'**
  String get promotionFundingCoveredByCredit;

  /// No description provided for @promotionFundingDirectPaymentBody.
  ///
  /// In id, this message translates to:
  /// **'Pembayaran langsung adalah jumlah yang harus dibayar setelah Kredit Promosi digunakan otomatis.'**
  String get promotionFundingDirectPaymentBody;

  /// No description provided for @promotionDurationRow.
  ///
  /// In id, this message translates to:
  /// **'Durasi'**
  String get promotionDurationRow;

  /// No description provided for @promotionDurationDays.
  ///
  /// In id, this message translates to:
  /// **'{days} hari'**
  String promotionDurationDays(int days);

  /// No description provided for @promotionCreditUsed.
  ///
  /// In id, this message translates to:
  /// **'Kredit digunakan'**
  String get promotionCreditUsed;

  /// No description provided for @promotionAmountDue.
  ///
  /// In id, this message translates to:
  /// **'Jumlah harus dibayar'**
  String get promotionAmountDue;

  /// No description provided for @promotionEstimatedImpressions.
  ///
  /// In id, this message translates to:
  /// **'Perkiraan tayangan'**
  String get promotionEstimatedImpressions;

  /// No description provided for @promotionEstimatedImpressionsValue.
  ///
  /// In id, this message translates to:
  /// **'± {count}'**
  String promotionEstimatedImpressionsValue(String count);

  /// No description provided for @promotionReviewTitle.
  ///
  /// In id, this message translates to:
  /// **'Ringkasan Biaya Promosi'**
  String get promotionReviewTitle;

  /// No description provided for @promotionReviewActiveNote.
  ///
  /// In id, this message translates to:
  /// **'Kredit Promosi menutup seluruh budget. Promosi langsung aktif.'**
  String get promotionReviewActiveNote;

  /// No description provided for @promotionReviewPreparedNote.
  ///
  /// In id, this message translates to:
  /// **'Promosi dibuat sebagai persiapan dan aktif setelah pembayaran kekurangan dikonfirmasi backend.'**
  String get promotionReviewPreparedNote;

  /// No description provided for @promotionCreateFailed.
  ///
  /// In id, this message translates to:
  /// **'Gagal membuat promosi'**
  String get promotionCreateFailed;

  /// No description provided for @promotionActivated.
  ///
  /// In id, this message translates to:
  /// **'Promosi aktif'**
  String get promotionActivated;

  /// No description provided for @promotionSavedPreparedListBody.
  ///
  /// In id, this message translates to:
  /// **'Promosi disimpan sebagai persiapan. Buka daftar promosi untuk menyelesaikan pembayaran.'**
  String get promotionSavedPreparedListBody;

  /// No description provided for @promotionPaymentSuccess.
  ///
  /// In id, this message translates to:
  /// **'Pembayaran berhasil. Promosi aktif.'**
  String get promotionPaymentSuccess;

  /// No description provided for @promotionPaymentConfirming.
  ///
  /// In id, this message translates to:
  /// **'Pembayaran sedang dikonfirmasi backend. Status promosi akan diperbarui di daftar.'**
  String get promotionPaymentConfirming;

  /// No description provided for @promotionSavedPreparedListFinish.
  ///
  /// In id, this message translates to:
  /// **'Promosi disimpan sebagai persiapan. Selesaikan pembayaran dari daftar.'**
  String get promotionSavedPreparedListFinish;

  /// No description provided for @promotionSelectProductRequired.
  ///
  /// In id, this message translates to:
  /// **'Pilih minimal satu produk untuk dipromosikan'**
  String get promotionSelectProductRequired;

  /// No description provided for @promotionSelectRegionRequired.
  ///
  /// In id, this message translates to:
  /// **'Pilih minimal satu kota/kabupaten atau Seluruh Indonesia'**
  String get promotionSelectRegionRequired;

  /// No description provided for @promotionTargetTypeExternal.
  ///
  /// In id, this message translates to:
  /// **'Eksternal'**
  String get promotionTargetTypeExternal;

  /// No description provided for @promotionListTitle.
  ///
  /// In id, this message translates to:
  /// **'Kelola Promosi'**
  String get promotionListTitle;

  /// No description provided for @promotionListLoadFailedShort.
  ///
  /// In id, this message translates to:
  /// **'Gagal memuat promosi'**
  String get promotionListLoadFailedShort;

  /// No description provided for @promotionListLoading.
  ///
  /// In id, this message translates to:
  /// **'Memuat promosi...'**
  String get promotionListLoading;

  /// No description provided for @promotionListEmptyTitle.
  ///
  /// In id, this message translates to:
  /// **'Belum ada promosi'**
  String get promotionListEmptyTitle;

  /// No description provided for @promotionListEmptyBody.
  ///
  /// In id, this message translates to:
  /// **'Promosi canonical Anda akan muncul di sini.'**
  String get promotionListEmptyBody;

  /// No description provided for @promotionListLoadFailedTitle.
  ///
  /// In id, this message translates to:
  /// **'Gagal Memuat Promosi'**
  String get promotionListLoadFailedTitle;

  /// No description provided for @promotionActionFailed.
  ///
  /// In id, this message translates to:
  /// **'Aksi gagal'**
  String get promotionActionFailed;

  /// No description provided for @promotionFundingLoadFailed.
  ///
  /// In id, this message translates to:
  /// **'Gagal memuat kewajiban pembayaran'**
  String get promotionFundingLoadFailed;

  /// No description provided for @promotionNotificationOpenFallback.
  ///
  /// In id, this message translates to:
  /// **'Tidak dapat membuka promosi dari notifikasi. Menampilkan daftar terbaru.'**
  String get promotionNotificationOpenFallback;

  /// No description provided for @promotionStopConfirmTitle.
  ///
  /// In id, this message translates to:
  /// **'Hentikan promosi?'**
  String get promotionStopConfirmTitle;

  /// No description provided for @promotionStopConfirmBody.
  ///
  /// In id, this message translates to:
  /// **'Promosi berhenti sekarang. Sisa Kredit Promosi yang belum terpakai dikembalikan ke akun Kredit Promosi; sisa pembayaran langsung direkonsiliasi sesuai kebijakan refund.'**
  String get promotionStopConfirmBody;

  /// No description provided for @promotionStopAction.
  ///
  /// In id, this message translates to:
  /// **'Hentikan'**
  String get promotionStopAction;

  /// No description provided for @promotionStopped.
  ///
  /// In id, this message translates to:
  /// **'Promosi dihentikan'**
  String get promotionStopped;

  /// No description provided for @promotionCancelAction.
  ///
  /// In id, this message translates to:
  /// **'Batalkan'**
  String get promotionCancelAction;

  /// No description provided for @promotionCancelConfirmTitle.
  ///
  /// In id, this message translates to:
  /// **'Batalkan promosi?'**
  String get promotionCancelConfirmTitle;

  /// No description provided for @promotionCancelConfirmBody.
  ///
  /// In id, this message translates to:
  /// **'Kampanye berakhir dan slot promosi dibebaskan. Tindakan ini tidak dapat dibatalkan.'**
  String get promotionCancelConfirmBody;

  /// No description provided for @promotionCancelled.
  ///
  /// In id, this message translates to:
  /// **'Promosi dibatalkan'**
  String get promotionCancelled;

  /// No description provided for @promotionKindInternalShort.
  ///
  /// In id, this message translates to:
  /// **'Internal'**
  String get promotionKindInternalShort;

  /// No description provided for @promotionKindExternalShort.
  ///
  /// In id, this message translates to:
  /// **'Eksternal'**
  String get promotionKindExternalShort;

  /// No description provided for @promotionListBudget.
  ///
  /// In id, this message translates to:
  /// **'Budget: {amount}'**
  String promotionListBudget(String amount);

  /// No description provided for @promotionListCpm.
  ///
  /// In id, this message translates to:
  /// **'CPM: {amount}'**
  String promotionListCpm(String amount);

  /// No description provided for @promotionListCreditUsed.
  ///
  /// In id, this message translates to:
  /// **'Kredit Promosi digunakan: {amount}'**
  String promotionListCreditUsed(String amount);

  /// No description provided for @promotionListAmountDue.
  ///
  /// In id, this message translates to:
  /// **'Jumlah harus dibayar: {amount}'**
  String promotionListAmountDue(String amount);

  /// No description provided for @promotionPaymentDeadline.
  ///
  /// In id, this message translates to:
  /// **'Batas pembayaran: {date}'**
  String promotionPaymentDeadline(String date);

  /// No description provided for @promotionListPeriod.
  ///
  /// In id, this message translates to:
  /// **'Periode: {start} - {finish}'**
  String promotionListPeriod(String start, String finish);

  /// No description provided for @promotionListGeography.
  ///
  /// In id, this message translates to:
  /// **'Geografi: {geo}'**
  String promotionListGeography(String geo);

  /// No description provided for @promotionNationwideShort.
  ///
  /// In id, this message translates to:
  /// **'Nasional'**
  String get promotionNationwideShort;

  /// No description provided for @promotionListCreated.
  ///
  /// In id, this message translates to:
  /// **'Dibuat: {date}'**
  String promotionListCreated(String date);

  /// No description provided for @promotionManageProducts.
  ///
  /// In id, this message translates to:
  /// **'Kelola Produk'**
  String get promotionManageProducts;

  /// No description provided for @promotionViewAnalytics.
  ///
  /// In id, this message translates to:
  /// **'Lihat Analitik'**
  String get promotionViewAnalytics;

  /// No description provided for @promotionPay.
  ///
  /// In id, this message translates to:
  /// **'Bayar'**
  String get promotionPay;

  /// No description provided for @promotionStatusPrepared.
  ///
  /// In id, this message translates to:
  /// **'Menunggu Pembayaran'**
  String get promotionStatusPrepared;

  /// No description provided for @promotionStatusActive.
  ///
  /// In id, this message translates to:
  /// **'Aktif'**
  String get promotionStatusActive;

  /// No description provided for @promotionStatusPaused.
  ///
  /// In id, this message translates to:
  /// **'Dijeda'**
  String get promotionStatusPaused;

  /// No description provided for @promotionStatusFinalizing.
  ///
  /// In id, this message translates to:
  /// **'Finalisasi'**
  String get promotionStatusFinalizing;

  /// No description provided for @promotionStatusFinalized.
  ///
  /// In id, this message translates to:
  /// **'Selesai'**
  String get promotionStatusFinalized;

  /// No description provided for @promotionStatusPendingReview.
  ///
  /// In id, this message translates to:
  /// **'Menunggu Ditinjau'**
  String get promotionStatusPendingReview;

  /// No description provided for @promotionStatusRejected.
  ///
  /// In id, this message translates to:
  /// **'Ditolak'**
  String get promotionStatusRejected;

  /// No description provided for @promotionPendingReviewBody.
  ///
  /// In id, this message translates to:
  /// **'Kampanye Anda sedang ditinjau oleh Admin. Tidak ada pembayaran yang diperlukan atau dapat dilakukan saat ini.'**
  String get promotionPendingReviewBody;

  /// No description provided for @promotionRejectionReasonTitle.
  ///
  /// In id, this message translates to:
  /// **'Alasan penolakan'**
  String get promotionRejectionReasonTitle;

  /// No description provided for @promotionRejectionReasonUnknown.
  ///
  /// In id, this message translates to:
  /// **'Promosi ditolak. Alasan penolakan belum tersedia.'**
  String get promotionRejectionReasonUnknown;

  /// No description provided for @promotionSubmittedForReview.
  ///
  /// In id, this message translates to:
  /// **'Promosi berhasil dikirim. Kampanye Anda sedang menunggu review Admin.'**
  String get promotionSubmittedForReview;

  /// No description provided for @promotionPausedBody.
  ///
  /// In id, this message translates to:
  /// **'Promosi tidak tayang dan tidak menghasilkan tagihan selama dijeda. Durasi promosi yang sudah Anda bayar tidak berkurang. Lanjutkan promosi jika sudah siap tayang kembali.'**
  String get promotionPausedBody;

  /// No description provided for @promotionPausedExternalBody.
  ///
  /// In id, this message translates to:
  /// **'Promosi tidak tayang dan tidak menghasilkan tagihan selama dijeda. Durasi promosi yang sudah Anda bayar tidak berkurang. Promosi tidak aktif kembali dengan sendirinya; periksa produk eksternal Anda, lalu lanjutkan promosi secara manual.'**
  String get promotionPausedExternalBody;

  /// No description provided for @promotionPausedSince.
  ///
  /// In id, this message translates to:
  /// **'Dijeda sejak: {date}'**
  String promotionPausedSince(String date);

  /// No description provided for @promotionPauseReasonSellerRequestedLabel.
  ///
  /// In id, this message translates to:
  /// **'Dijeda manual'**
  String get promotionPauseReasonSellerRequestedLabel;

  /// No description provided for @promotionPauseReasonSellerRequestBody.
  ///
  /// In id, this message translates to:
  /// **'Campaign dijeda atas permintaan Anda. Gunakan Lanjutkan jika ingin mengaktifkan promosi kembali.'**
  String get promotionPauseReasonSellerRequestBody;

  /// No description provided for @promotionPauseReasonTargetIneligibleLabel.
  ///
  /// In id, this message translates to:
  /// **'Target tidak memenuhi syarat'**
  String get promotionPauseReasonTargetIneligibleLabel;

  /// No description provided for @promotionPauseReasonTargetIneligibleBody.
  ///
  /// In id, this message translates to:
  /// **'Promosi dijeda otomatis karena produk yang dipromosikan tidak lagi memenuhi persyaratan. Campaign tidak akan aktif kembali secara otomatis setelah masalah diperbaiki. Gunakan Lanjutkan secara manual setelah target kembali memenuhi syarat.'**
  String get promotionPauseReasonTargetIneligibleBody;

  /// No description provided for @promotionPauseReasonNotRecordedLabel.
  ///
  /// In id, this message translates to:
  /// **'Alasan jeda tidak tercatat'**
  String get promotionPauseReasonNotRecordedLabel;

  /// No description provided for @promotionPauseReasonUnknownLabel.
  ///
  /// In id, this message translates to:
  /// **'Informasi jeda tidak tersedia'**
  String get promotionPauseReasonUnknownLabel;

  /// No description provided for @promotionResumed.
  ///
  /// In id, this message translates to:
  /// **'Promosi berhasil dilanjutkan'**
  String get promotionResumed;

  /// No description provided for @promotionResumeAction.
  ///
  /// In id, this message translates to:
  /// **'Lanjutkan'**
  String get promotionResumeAction;

  /// No description provided for @promotionResumeConfirmTitle.
  ///
  /// In id, this message translates to:
  /// **'Lanjutkan promosi?'**
  String get promotionResumeConfirmTitle;

  /// No description provided for @promotionResumeConfirmBody.
  ///
  /// In id, this message translates to:
  /// **'Promosi akan tayang kembali dan sisa durasi yang Anda bayar tetap utuh. Sisa durasi saat jeda ditambahkan ke tanggal selesai.'**
  String get promotionResumeConfirmBody;

  /// No description provided for @promotionResumeIneligible.
  ///
  /// In id, this message translates to:
  /// **'Promosi belum dapat dilanjutkan karena syarat tayangnya belum terpenuhi. Periksa produk yang dipromosikan, atau hentikan promosi ini.'**
  String get promotionResumeIneligible;

  /// No description provided for @promotionNotResumable.
  ///
  /// In id, this message translates to:
  /// **'Promosi ini tidak sedang dijeda sehingga tidak dapat dilanjutkan.'**
  String get promotionNotResumable;

  /// No description provided for @promotionPauseAction.
  ///
  /// In id, this message translates to:
  /// **'Jeda'**
  String get promotionPauseAction;

  /// No description provided for @promotionPauseConfirmTitle.
  ///
  /// In id, this message translates to:
  /// **'Jeda promosi sekarang?'**
  String get promotionPauseConfirmTitle;

  /// No description provided for @promotionPauseConfirmBody.
  ///
  /// In id, this message translates to:
  /// **'Promosi berhenti tayang dan tidak menghasilkan tagihan selama dijeda. Durasi yang sudah Anda bayar tidak berkurang; sisa durasi saat jeda ditambahkan ke tanggal selesai ketika dilanjutkan.'**
  String get promotionPauseConfirmBody;

  /// No description provided for @promotionPaused.
  ///
  /// In id, this message translates to:
  /// **'Promosi berhasil dijeda'**
  String get promotionPaused;

  /// No description provided for @promotionNotPausable.
  ///
  /// In id, this message translates to:
  /// **'Hanya promosi yang sedang aktif yang dapat dijeda.'**
  String get promotionNotPausable;

  /// No description provided for @promotionTerminalReasonTitle.
  ///
  /// In id, this message translates to:
  /// **'Alasan promosi berakhir'**
  String get promotionTerminalReasonTitle;

  /// No description provided for @promotionTerminalPaymentExpired.
  ///
  /// In id, this message translates to:
  /// **'Promosi berakhir karena pembayaran tidak diselesaikan sebelum batas waktu.'**
  String get promotionTerminalPaymentExpired;

  /// No description provided for @promotionTerminalFundingFailed.
  ///
  /// In id, this message translates to:
  /// **'Promosi tidak dapat dimulai setelah pembayaran karena syarat promosi tidak lagi terpenuhi.'**
  String get promotionTerminalFundingFailed;

  /// No description provided for @promotionTerminalScheduleCompleted.
  ///
  /// In id, this message translates to:
  /// **'Promosi selesai karena seluruh durasi yang Anda beli sudah terpakai.'**
  String get promotionTerminalScheduleCompleted;

  /// No description provided for @promotionTerminalSellerStopped.
  ///
  /// In id, this message translates to:
  /// **'Promosi dihentikan oleh Anda.'**
  String get promotionTerminalSellerStopped;

  /// No description provided for @promotionTerminalAdminStopped.
  ///
  /// In id, this message translates to:
  /// **'Promosi dihentikan oleh HiShumi.'**
  String get promotionTerminalAdminStopped;

  /// No description provided for @promotionTerminalTargetIneligible.
  ///
  /// In id, this message translates to:
  /// **'Promosi berakhir karena seluruh produk yang dipromosikan sudah tidak dapat ditampilkan.'**
  String get promotionTerminalTargetIneligible;

  /// No description provided for @promotionTerminalUnknown.
  ///
  /// In id, this message translates to:
  /// **'Promosi berakhir. Alasan rincinya belum tersedia di aplikasi.'**
  String get promotionTerminalUnknown;

  /// No description provided for @promotionQueueFullBadge.
  ///
  /// In id, this message translates to:
  /// **'Antrian penuh'**
  String get promotionQueueFullBadge;

  /// No description provided for @promotionQueueFullError.
  ///
  /// In id, this message translates to:
  /// **'Antrian penuh (maksimal {count} produk).'**
  String promotionQueueFullError(int count);

  /// No description provided for @promotionQueueDuplicateError.
  ///
  /// In id, this message translates to:
  /// **'Produk sudah ada di antrian.'**
  String get promotionQueueDuplicateError;

  /// No description provided for @promotionQueueKindMismatch.
  ///
  /// In id, this message translates to:
  /// **'Jenis produk tidak sesuai dengan promosi ini.'**
  String get promotionQueueKindMismatch;

  /// No description provided for @promotionQueueFinalized.
  ///
  /// In id, this message translates to:
  /// **'Promosi sudah selesai; antrian tidak dapat diubah.'**
  String get promotionQueueFinalized;

  /// No description provided for @promotionQueueNotOwned.
  ///
  /// In id, this message translates to:
  /// **'Anda tidak memiliki promosi ini.'**
  String get promotionQueueNotOwned;

  /// No description provided for @promotionQueueNotFound.
  ///
  /// In id, this message translates to:
  /// **'Promosi tidak ditemukan.'**
  String get promotionQueueNotFound;

  /// No description provided for @promotionQueueDuplicateWarning.
  ///
  /// In id, this message translates to:
  /// **'Produk sudah ada di antrian'**
  String get promotionQueueDuplicateWarning;

  /// No description provided for @promotionQueueProductAdded.
  ///
  /// In id, this message translates to:
  /// **'Produk ditambahkan ke antrian'**
  String get promotionQueueProductAdded;

  /// No description provided for @promotionQueueAddFailed.
  ///
  /// In id, this message translates to:
  /// **'Gagal menambah produk'**
  String get promotionQueueAddFailed;

  /// No description provided for @promotionQueueRemoveConfirmTitle.
  ///
  /// In id, this message translates to:
  /// **'Hapus produk dari antrian?'**
  String get promotionQueueRemoveConfirmTitle;

  /// No description provided for @promotionQueueRemoveConfirmBody.
  ///
  /// In id, this message translates to:
  /// **'Produk akan dikeluarkan dari antrian promosi ini.'**
  String get promotionQueueRemoveConfirmBody;

  /// No description provided for @promotionQueueProductRemoved.
  ///
  /// In id, this message translates to:
  /// **'Produk dihapus dari antrian'**
  String get promotionQueueProductRemoved;

  /// No description provided for @promotionQueueRemoveFailed.
  ///
  /// In id, this message translates to:
  /// **'Gagal menghapus produk'**
  String get promotionQueueRemoveFailed;

  /// No description provided for @promotionCreativeAddPhoto.
  ///
  /// In id, this message translates to:
  /// **'Tambah Foto'**
  String get promotionCreativeAddPhoto;

  /// No description provided for @promotionCreativeAddVideo.
  ///
  /// In id, this message translates to:
  /// **'Tambah Video'**
  String get promotionCreativeAddVideo;

  /// No description provided for @promotionCreativeMediaTitle.
  ///
  /// In id, this message translates to:
  /// **'Media promosi'**
  String get promotionCreativeMediaTitle;

  /// No description provided for @promotionCreativeUnsupportedType.
  ///
  /// In id, this message translates to:
  /// **'Format file tidak didukung. Gunakan JPG, PNG, WEBP, GIF, atau MP4.'**
  String get promotionCreativeUnsupportedType;

  /// No description provided for @promotionCreativeTooLarge.
  ///
  /// In id, this message translates to:
  /// **'Ukuran file melebihi batas maksimal.'**
  String get promotionCreativeTooLarge;

  /// No description provided for @promotionCreativeUploadFailed.
  ///
  /// In id, this message translates to:
  /// **'Unggah gagal. Coba lagi.'**
  String get promotionCreativeUploadFailed;

  /// No description provided for @promotionCreativeRetryUpload.
  ///
  /// In id, this message translates to:
  /// **'Unggah Ulang'**
  String get promotionCreativeRetryUpload;

  /// No description provided for @promotionCreativeUploadWaiting.
  ///
  /// In id, this message translates to:
  /// **'Tunggu unggahan selesai sebelum mengirim.'**
  String get promotionCreativeUploadWaiting;

  /// No description provided for @promotionExternalObjectNameLabel.
  ///
  /// In id, this message translates to:
  /// **'Nama objek'**
  String get promotionExternalObjectNameLabel;

  /// No description provided for @promotionExternalHeadlineLabel.
  ///
  /// In id, this message translates to:
  /// **'Judul'**
  String get promotionExternalHeadlineLabel;

  /// No description provided for @promotionExternalDescriptionLabel.
  ///
  /// In id, this message translates to:
  /// **'Deskripsi (opsional)'**
  String get promotionExternalDescriptionLabel;

  /// No description provided for @promotionExternalCtaLabel.
  ///
  /// In id, this message translates to:
  /// **'Ajakan bertindak'**
  String get promotionExternalCtaLabel;

  /// No description provided for @promotionExternalDestinationUrlLabel.
  ///
  /// In id, this message translates to:
  /// **'URL tujuan'**
  String get promotionExternalDestinationUrlLabel;

  /// No description provided for @promotionCtaLearnMore.
  ///
  /// In id, this message translates to:
  /// **'Selengkapnya'**
  String get promotionCtaLearnMore;

  /// No description provided for @promotionCtaVisitWebsite.
  ///
  /// In id, this message translates to:
  /// **'Kunjungi situs'**
  String get promotionCtaVisitWebsite;

  /// No description provided for @promotionCtaShopNow.
  ///
  /// In id, this message translates to:
  /// **'Beli sekarang'**
  String get promotionCtaShopNow;

  /// No description provided for @promotionCtaRegister.
  ///
  /// In id, this message translates to:
  /// **'Daftar'**
  String get promotionCtaRegister;

  /// No description provided for @promotionQueueRequiresActive.
  ///
  /// In id, this message translates to:
  /// **'Perubahan produk hanya tersedia setelah promosi aktif. Daftar di bawah ini ditampilkan sebagai informasi.'**
  String get promotionQueueRequiresActive;

  /// No description provided for @promotionQueueLoadFailedTitle.
  ///
  /// In id, this message translates to:
  /// **'Gagal Memuat Antrian'**
  String get promotionQueueLoadFailedTitle;

  /// No description provided for @promotionQueueLoadFailed.
  ///
  /// In id, this message translates to:
  /// **'Gagal memuat antrian'**
  String get promotionQueueLoadFailed;

  /// No description provided for @promotionQueueEmptyTitle.
  ///
  /// In id, this message translates to:
  /// **'Antrian kosong'**
  String get promotionQueueEmptyTitle;

  /// No description provided for @promotionQueueEmptyBody.
  ///
  /// In id, this message translates to:
  /// **'Tambahkan minimal satu produk untuk promosi ini.'**
  String get promotionQueueEmptyBody;

  /// No description provided for @promotionAnalyticsTitle.
  ///
  /// In id, this message translates to:
  /// **'Analitik Promosi'**
  String get promotionAnalyticsTitle;

  /// No description provided for @promotionAnalyticsLoadFailed.
  ///
  /// In id, this message translates to:
  /// **'Gagal memuat analitik'**
  String get promotionAnalyticsLoadFailed;

  /// No description provided for @promotionAnalyticsLoading.
  ///
  /// In id, this message translates to:
  /// **'Memuat analitik...'**
  String get promotionAnalyticsLoading;

  /// No description provided for @promotionAnalyticsLoadFailedTitle.
  ///
  /// In id, this message translates to:
  /// **'Gagal Memuat Analitik'**
  String get promotionAnalyticsLoadFailedTitle;

  /// No description provided for @promotionAnalyticsRetry.
  ///
  /// In id, this message translates to:
  /// **'Coba Lagi'**
  String get promotionAnalyticsRetry;

  /// No description provided for @promotionAnalyticsDeliveryTitle.
  ///
  /// In id, this message translates to:
  /// **'Metrik Pengiriman'**
  String get promotionAnalyticsDeliveryTitle;

  /// No description provided for @promotionAnalyticsDeliveryBody.
  ///
  /// In id, this message translates to:
  /// **'Pengukuran kanonik yang jujur dari peristiwa pengiriman'**
  String get promotionAnalyticsDeliveryBody;

  /// No description provided for @promotionAnalyticsIncludedTitle.
  ///
  /// In id, this message translates to:
  /// **'Included'**
  String get promotionAnalyticsIncludedTitle;

  /// No description provided for @promotionAnalyticsIncludedBody.
  ///
  /// In id, this message translates to:
  /// **'Kartu ditempatkan dalam respons feed'**
  String get promotionAnalyticsIncludedBody;

  /// No description provided for @promotionAnalyticsImpressionsTitle.
  ///
  /// In id, this message translates to:
  /// **'Impressions'**
  String get promotionAnalyticsImpressionsTitle;

  /// No description provided for @promotionAnalyticsImpressionsBody.
  ///
  /// In id, this message translates to:
  /// **'Klien mengonfirmasi paparan kartu'**
  String get promotionAnalyticsImpressionsBody;

  /// No description provided for @promotionAnalyticsClicksTitle.
  ///
  /// In id, this message translates to:
  /// **'Clicks'**
  String get promotionAnalyticsClicksTitle;

  /// No description provided for @promotionAnalyticsClicksBody.
  ///
  /// In id, this message translates to:
  /// **'Klien mengetuk kartu yang dipromosikan'**
  String get promotionAnalyticsClicksBody;

  /// No description provided for @promotionAnalyticsAboutTitle.
  ///
  /// In id, this message translates to:
  /// **'Tentang Metrik Ini'**
  String get promotionAnalyticsAboutTitle;

  /// No description provided for @promotionAnalyticsAboutBody.
  ///
  /// In id, this message translates to:
  /// **'Metrik ini diproyeksikan langsung dari peristiwa pengiriman kanonik. Metrik ini mewakili pengukuran yang jujur atas performa pengiriman promosi Anda.'**
  String get promotionAnalyticsAboutBody;

  /// No description provided for @promotionNoPendingPayment.
  ///
  /// In id, this message translates to:
  /// **'Tidak ada pembayaran yang tertunda.'**
  String get promotionNoPendingPayment;

  /// No description provided for @promotionPaymentTitle.
  ///
  /// In id, this message translates to:
  /// **'Pembayaran Promosi'**
  String get promotionPaymentTitle;

  /// No description provided for @promotionPaymentProcessFailed.
  ///
  /// In id, this message translates to:
  /// **'Gagal memproses pembayaran. Coba lagi.'**
  String get promotionPaymentProcessFailed;

  /// No description provided for @promotionPaymentMethodLabel.
  ///
  /// In id, this message translates to:
  /// **'Metode pembayaran'**
  String get promotionPaymentMethodLabel;

  /// No description provided for @promotionNoPaymentMethods.
  ///
  /// In id, this message translates to:
  /// **'Tidak ada metode pembayaran yang tersedia.'**
  String get promotionNoPaymentMethods;

  /// No description provided for @promotionServiceFee.
  ///
  /// In id, this message translates to:
  /// **'Biaya layanan'**
  String get promotionServiceFee;

  /// No description provided for @promotionTotalPayable.
  ///
  /// In id, this message translates to:
  /// **'Total bayar'**
  String get promotionTotalPayable;

  /// No description provided for @promotionSelectPaymentMethod.
  ///
  /// In id, this message translates to:
  /// **'Pilih metode pembayaran'**
  String get promotionSelectPaymentMethod;

  /// No description provided for @promotionPayNow.
  ///
  /// In id, this message translates to:
  /// **'Bayar Sekarang'**
  String get promotionPayNow;

  /// No description provided for @promotionPaymentActiveNote.
  ///
  /// In id, this message translates to:
  /// **'Promosi aktif setelah pembayaran dikonfirmasi backend. Pembayaran tidak menambah Kredit Promosi.'**
  String get promotionPaymentActiveNote;

  /// No description provided for @promotionPickProduct.
  ///
  /// In id, this message translates to:
  /// **'Pilih Produk'**
  String get promotionPickProduct;

  /// No description provided for @promotionPickProductExternal.
  ///
  /// In id, this message translates to:
  /// **'Pilih Produk Eksternal'**
  String get promotionPickProductExternal;

  /// No description provided for @promotionMaxProductsWarning.
  ///
  /// In id, this message translates to:
  /// **'Maksimal {count} produk per promosi'**
  String promotionMaxProductsWarning(int count);

  /// No description provided for @promotionSelectAtLeastOne.
  ///
  /// In id, this message translates to:
  /// **'Pilih minimal satu produk'**
  String get promotionSelectAtLeastOne;

  /// No description provided for @promotionSelectedCount.
  ///
  /// In id, this message translates to:
  /// **'{selected}/{max} produk dipilih'**
  String promotionSelectedCount(int selected, int max);

  /// No description provided for @promotionExternalLoadFailed.
  ///
  /// In id, this message translates to:
  /// **'Gagal memuat produk eksternal'**
  String get promotionExternalLoadFailed;

  /// No description provided for @promotionProductLoadFailed.
  ///
  /// In id, this message translates to:
  /// **'Gagal memuat produk'**
  String get promotionProductLoadFailed;

  /// No description provided for @promotionExternalEmpty.
  ///
  /// In id, this message translates to:
  /// **'Belum ada produk eksternal yang disetujui'**
  String get promotionExternalEmpty;

  /// No description provided for @promotionExternalSingleHint.
  ///
  /// In id, this message translates to:
  /// **'Pilih satu produk eksternal yang sudah disetujui. Promosi eksternal hanya mempromosikan satu produk.'**
  String get promotionExternalSingleHint;

  /// No description provided for @promotionExternalSingleSelected.
  ///
  /// In id, this message translates to:
  /// **'1 produk eksternal dipilih'**
  String get promotionExternalSingleSelected;

  /// No description provided for @promotionExternalObjectTitle.
  ///
  /// In id, this message translates to:
  /// **'Produk Eksternal yang Dipromosikan'**
  String get promotionExternalObjectTitle;

  /// No description provided for @promotionExternalObjectBody.
  ///
  /// In id, this message translates to:
  /// **'Promosi eksternal hanya mempromosikan satu produk dan tidak memiliki antrian. Produk ini tetap sama selama promosi berjalan; untuk menggantinya, buat promosi baru.'**
  String get promotionExternalObjectBody;

  /// No description provided for @promotionForSaleEmpty.
  ///
  /// In id, this message translates to:
  /// **'Belum ada For Sale aktif'**
  String get promotionForSaleEmpty;

  /// No description provided for @promotionAuctionEmpty.
  ///
  /// In id, this message translates to:
  /// **'Belum ada Lelang yang bisa dipromosikan'**
  String get promotionAuctionEmpty;

  /// No description provided for @promotionNoProducts.
  ///
  /// In id, this message translates to:
  /// **'Tidak ada produk'**
  String get promotionNoProducts;

  /// No description provided for @supportTicketsTitle.
  ///
  /// In id, this message translates to:
  /// **'Tiket Support Saya'**
  String get supportTicketsTitle;

  /// No description provided for @supportTicketsLoginRequired.
  ///
  /// In id, this message translates to:
  /// **'Silakan masuk untuk melihat tiket support Anda'**
  String get supportTicketsLoginRequired;

  /// No description provided for @supportNewTicket.
  ///
  /// In id, this message translates to:
  /// **'Tiket Baru'**
  String get supportNewTicket;

  /// No description provided for @supportViewTicket.
  ///
  /// In id, this message translates to:
  /// **'Lihat Tiket'**
  String get supportViewTicket;

  /// No description provided for @supportTicketThreadTitle.
  ///
  /// In id, this message translates to:
  /// **'Tiket Support'**
  String get supportTicketThreadTitle;

  /// No description provided for @supportOrderReference.
  ///
  /// In id, this message translates to:
  /// **'Order #{id}...'**
  String supportOrderReference(String id);

  /// No description provided for @supportTicketCreatedAt.
  ///
  /// In id, this message translates to:
  /// **'Created {time}'**
  String supportTicketCreatedAt(String time);

  /// No description provided for @supportTicketLoadMessagesFailed.
  ///
  /// In id, this message translates to:
  /// **'Gagal memuat pesan'**
  String get supportTicketLoadMessagesFailed;

  /// No description provided for @supportTicketSendFailed.
  ///
  /// In id, this message translates to:
  /// **'Gagal mengirim pesan'**
  String get supportTicketSendFailed;

  /// No description provided for @supportTicketCreatedTitle.
  ///
  /// In id, this message translates to:
  /// **'Ticket berhasil dibuat'**
  String get supportTicketCreatedTitle;

  /// No description provided for @supportTicketCreatedBody.
  ///
  /// In id, this message translates to:
  /// **'Tim support kami akan segera merespon'**
  String get supportTicketCreatedBody;

  /// No description provided for @supportReplyHint.
  ///
  /// In id, this message translates to:
  /// **'Tulis balasan...'**
  String get supportReplyHint;

  /// No description provided for @supportSenderYou.
  ///
  /// In id, this message translates to:
  /// **'You'**
  String get supportSenderYou;

  /// No description provided for @supportSenderTeam.
  ///
  /// In id, this message translates to:
  /// **'Tim Support'**
  String get supportSenderTeam;

  /// No description provided for @supportSenderCustomer.
  ///
  /// In id, this message translates to:
  /// **'Customer'**
  String get supportSenderCustomer;

  /// No description provided for @supportSenderAgent.
  ///
  /// In id, this message translates to:
  /// **'Agen Support'**
  String get supportSenderAgent;

  /// No description provided for @supportSenderSystem.
  ///
  /// In id, this message translates to:
  /// **'System'**
  String get supportSenderSystem;

  /// No description provided for @supportCreateTicketTitle.
  ///
  /// In id, this message translates to:
  /// **'Buat Tiket Bantuan'**
  String get supportCreateTicketTitle;

  /// No description provided for @supportPreChatIntro.
  ///
  /// In id, this message translates to:
  /// **'Jelaskan masalah Anda dan kami akan menghubungi Anda lewat email.'**
  String get supportPreChatIntro;

  /// No description provided for @supportFormCategoryLabel.
  ///
  /// In id, this message translates to:
  /// **'Kategori'**
  String get supportFormCategoryLabel;

  /// No description provided for @supportDescriptionLabel.
  ///
  /// In id, this message translates to:
  /// **'Deskripsi'**
  String get supportDescriptionLabel;

  /// No description provided for @supportDescriptionHint.
  ///
  /// In id, this message translates to:
  /// **'Jelaskan masalah Anda secara singkat...'**
  String get supportDescriptionHint;

  /// No description provided for @supportLinkedOrder.
  ///
  /// In id, this message translates to:
  /// **'Tertaut ke Pesanan #{id}...'**
  String supportLinkedOrder(String id);

  /// No description provided for @supportCreateTicketAction.
  ///
  /// In id, this message translates to:
  /// **'Buat Tiket'**
  String get supportCreateTicketAction;

  /// No description provided for @supportTicketCreateSuccess.
  ///
  /// In id, this message translates to:
  /// **'Tiket dukungan dibuat. Kami akan segera merespons!'**
  String get supportTicketCreateSuccess;

  /// No description provided for @supportTicketCreateFailed.
  ///
  /// In id, this message translates to:
  /// **'Gagal membuat chat dukungan'**
  String get supportTicketCreateFailed;

  /// No description provided for @supportOpenChatFailed.
  ///
  /// In id, this message translates to:
  /// **'Gagal membuka chat. Coba lagi.'**
  String get supportOpenChatFailed;

  /// No description provided for @reportTitle.
  ///
  /// In id, this message translates to:
  /// **'Laporkan'**
  String get reportTitle;

  /// No description provided for @reportInvalidTarget.
  ///
  /// In id, this message translates to:
  /// **'Tidak dapat memuat informasi laporan. Silakan gunakan tombol laporan dari menu konten.'**
  String get reportInvalidTarget;

  /// No description provided for @reportSubmitAction.
  ///
  /// In id, this message translates to:
  /// **'Kirim Laporan'**
  String get reportSubmitAction;

  /// No description provided for @reportWarningManualReview.
  ///
  /// In id, this message translates to:
  /// **'Laporan ini akan ditinjau oleh tim kami. Penindakan memerlukan peninjauan manual.'**
  String get reportWarningManualReview;

  /// No description provided for @reportWarningV1.
  ///
  /// In id, this message translates to:
  /// **'Laporan ini akan ditinjau dan dapat mengakibatkan penghapusan konten.'**
  String get reportWarningV1;

  /// No description provided for @reportSubmittedTitle.
  ///
  /// In id, this message translates to:
  /// **'Laporan Terkirim'**
  String get reportSubmittedTitle;

  /// No description provided for @reportSubmittedThanks.
  ///
  /// In id, this message translates to:
  /// **'Terima kasih telah membantu menjaga komunitas kami tetap aman.'**
  String get reportSubmittedThanks;

  /// No description provided for @reportSubmittedNextTitle.
  ///
  /// In id, this message translates to:
  /// **'Apa yang terjadi selanjutnya:'**
  String get reportSubmittedNextTitle;

  /// No description provided for @reportSubmittedEta.
  ///
  /// In id, this message translates to:
  /// **'Biasanya membutuhkan 24-48 jam'**
  String get reportSubmittedEta;

  /// No description provided for @reportSubmittedEnforcement.
  ///
  /// In id, this message translates to:
  /// **'Kami akan mengambil tindakan jika melanggar pedoman kami'**
  String get reportSubmittedEnforcement;

  /// No description provided for @reportSubmittedBlockSuggestion.
  ///
  /// In id, this message translates to:
  /// **'Ingin memblokir pengguna ini untuk mencegah kontak lebih lanjut?'**
  String get reportSubmittedBlockSuggestion;

  /// No description provided for @reportGotIt.
  ///
  /// In id, this message translates to:
  /// **'Mengerti'**
  String get reportGotIt;

  /// No description provided for @reportSubmitFailed.
  ///
  /// In id, this message translates to:
  /// **'Gagal mengirim laporan. Coba lagi.'**
  String get reportSubmitFailed;

  /// No description provided for @reportAlreadyReported.
  ///
  /// In id, this message translates to:
  /// **'Anda sudah melaporkan konten ini.'**
  String get reportAlreadyReported;

  /// No description provided for @reportTargetNotFound.
  ///
  /// In id, this message translates to:
  /// **'Target laporan tidak ditemukan.'**
  String get reportTargetNotFound;

  /// No description provided for @reportReasonHeader.
  ///
  /// In id, this message translates to:
  /// **'Mengapa Anda melaporkan ini?'**
  String get reportReasonHeader;

  /// No description provided for @reportAdditionalDetails.
  ///
  /// In id, this message translates to:
  /// **'Detail tambahan (opsional)'**
  String get reportAdditionalDetails;

  /// No description provided for @reportDescriptionHint.
  ///
  /// In id, this message translates to:
  /// **'Berikan konteks lebih lanjut agar kami memahami masalahnya...'**
  String get reportDescriptionHint;

  /// No description provided for @reportDescriptionPrivacy.
  ///
  /// In id, this message translates to:
  /// **'Jangan sertakan informasi pribadi seperti nomor telepon atau alamat.'**
  String get reportDescriptionPrivacy;

  /// No description provided for @reportFollowUpMessage.
  ///
  /// In id, this message translates to:
  /// **'Terima kasih atas laporan Anda. Apakah Anda juga ingin memblokir {name} untuk mencegah kontak lebih lanjut?'**
  String reportFollowUpMessage(String name);

  /// No description provided for @reportBlockUser.
  ///
  /// In id, this message translates to:
  /// **'Blokir Pengguna'**
  String get reportBlockUser;

  /// No description provided for @reportNoThanks.
  ///
  /// In id, this message translates to:
  /// **'Tidak, Terima Kasih'**
  String get reportNoThanks;

  /// No description provided for @reportFilterTooltip.
  ///
  /// In id, this message translates to:
  /// **'Filter by status'**
  String get reportFilterTooltip;

  /// No description provided for @reportFilterAll.
  ///
  /// In id, this message translates to:
  /// **'Semua Laporan'**
  String get reportFilterAll;

  /// No description provided for @notificationActionView.
  ///
  /// In id, this message translates to:
  /// **'Lihat'**
  String get notificationActionView;

  /// No description provided for @notificationActionViewPost.
  ///
  /// In id, this message translates to:
  /// **'Lihat Post'**
  String get notificationActionViewPost;

  /// No description provided for @notificationActionReply.
  ///
  /// In id, this message translates to:
  /// **'Balas'**
  String get notificationActionReply;

  /// No description provided for @notificationActionViewAuction.
  ///
  /// In id, this message translates to:
  /// **'Lihat Lelang'**
  String get notificationActionViewAuction;

  /// No description provided for @notificationActionPayNow.
  ///
  /// In id, this message translates to:
  /// **'Bayar Sekarang'**
  String get notificationActionPayNow;

  /// No description provided for @notificationActionViewOrder.
  ///
  /// In id, this message translates to:
  /// **'Lihat Order'**
  String get notificationActionViewOrder;

  /// No description provided for @notificationActionTrackPackage.
  ///
  /// In id, this message translates to:
  /// **'Lacak Paket'**
  String get notificationActionTrackPackage;

  /// No description provided for @notificationActionConfirmReceipt.
  ///
  /// In id, this message translates to:
  /// **'Konfirmasi Terima'**
  String get notificationActionConfirmReceipt;

  /// No description provided for @notificationActionViewDetail.
  ///
  /// In id, this message translates to:
  /// **'Lihat Detail'**
  String get notificationActionViewDetail;

  /// No description provided for @notificationMaintenanceTitle.
  ///
  /// In id, this message translates to:
  /// **'Sistem Pemeliharaan'**
  String get notificationMaintenanceTitle;

  /// No description provided for @notificationMaintenanceStart.
  ///
  /// In id, this message translates to:
  /// **'Mulai: {time}'**
  String notificationMaintenanceStart(String time);

  /// No description provided for @notificationMaintenanceEnd.
  ///
  /// In id, this message translates to:
  /// **'Ends: {time}'**
  String notificationMaintenanceEnd(String time);

  /// No description provided for @notificationSupportTicketNotFound.
  ///
  /// In id, this message translates to:
  /// **'Support ticket data tidak ditemukan'**
  String get notificationSupportTicketNotFound;

  /// No description provided for @notificationUnderstood.
  ///
  /// In id, this message translates to:
  /// **'Mengerti'**
  String get notificationUnderstood;

  /// No description provided for @notificationDateToday.
  ///
  /// In id, this message translates to:
  /// **'Hari ini'**
  String get notificationDateToday;

  /// No description provided for @notificationDateYesterday.
  ///
  /// In id, this message translates to:
  /// **'Kemarin'**
  String get notificationDateYesterday;

  /// No description provided for @notificationDefaultTitle.
  ///
  /// In id, this message translates to:
  /// **'Notifikasi'**
  String get notificationDefaultTitle;

  /// No description provided for @notificationChannelName.
  ///
  /// In id, this message translates to:
  /// **'Notifikasi Umum'**
  String get notificationChannelName;

  /// No description provided for @notificationChannelDescription.
  ///
  /// In id, this message translates to:
  /// **'Notifikasi untuk aktivitas umum di HiShumi'**
  String get notificationChannelDescription;

  /// No description provided for @mediaCameraUnavailable.
  ///
  /// In id, this message translates to:
  /// **'Tidak ada kamera yang tersedia'**
  String get mediaCameraUnavailable;

  /// No description provided for @mediaCameraOpenFailed.
  ///
  /// In id, this message translates to:
  /// **'Gagal membuka kamera. Coba lagi.'**
  String get mediaCameraOpenFailed;

  /// No description provided for @mediaPickFailed.
  ///
  /// In id, this message translates to:
  /// **'Gagal memilih media. Coba lagi.'**
  String get mediaPickFailed;

  /// No description provided for @mediaUploadFileNotFound.
  ///
  /// In id, this message translates to:
  /// **'File tidak ditemukan.'**
  String get mediaUploadFileNotFound;

  /// No description provided for @mediaUploadPresignFailed.
  ///
  /// In id, this message translates to:
  /// **'Gagal menyiapkan unggahan. Coba lagi.'**
  String get mediaUploadPresignFailed;

  /// No description provided for @mediaUploadInvalidResponse.
  ///
  /// In id, this message translates to:
  /// **'Respons server untuk unggahan tidak valid.'**
  String get mediaUploadInvalidResponse;

  /// No description provided for @mediaUploadRegisterFailed.
  ///
  /// In id, this message translates to:
  /// **'Gagal mendaftarkan media. Coba lagi.'**
  String get mediaUploadRegisterFailed;

  /// No description provided for @mediaUploadUnsupportedType.
  ///
  /// In id, this message translates to:
  /// **'Tipe media tidak didukung.'**
  String get mediaUploadUnsupportedType;

  /// No description provided for @mediaUploadWebDisabled.
  ///
  /// In id, this message translates to:
  /// **'Unggahan lewat web belum tersedia. Gunakan aplikasi mobile.'**
  String get mediaUploadWebDisabled;

  /// No description provided for @mediaUploadFailed.
  ///
  /// In id, this message translates to:
  /// **'Unggahan gagal. Coba lagi.'**
  String get mediaUploadFailed;

  /// No description provided for @mediaUploadConflict.
  ///
  /// In id, this message translates to:
  /// **'Berkas ini sudah pernah diunggah. Silakan coba lagi.'**
  String get mediaUploadConflict;

  /// No description provided for @mediaUploadNetworkError.
  ///
  /// In id, this message translates to:
  /// **'Gagal terhubung. Periksa koneksi lalu coba lagi.'**
  String get mediaUploadNetworkError;

  /// No description provided for @mediaUploadUnknown.
  ///
  /// In id, this message translates to:
  /// **'Terjadi kesalahan saat mengunggah. Coba lagi.'**
  String get mediaUploadUnknown;

  /// No description provided for @mediaSheetGalleryTitle.
  ///
  /// In id, this message translates to:
  /// **'Galeri'**
  String get mediaSheetGalleryTitle;

  /// No description provided for @mediaSheetCameraTitle.
  ///
  /// In id, this message translates to:
  /// **'Kamera'**
  String get mediaSheetCameraTitle;

  /// No description provided for @mediaSheetPhotosAndVideos.
  ///
  /// In id, this message translates to:
  /// **'Foto & video'**
  String get mediaSheetPhotosAndVideos;

  /// No description provided for @mediaSheetPhotosOnly.
  ///
  /// In id, this message translates to:
  /// **'Foto'**
  String get mediaSheetPhotosOnly;

  /// No description provided for @mediaSheetCameraPhotosAndVideos.
  ///
  /// In id, this message translates to:
  /// **'Ambil foto atau video baru'**
  String get mediaSheetCameraPhotosAndVideos;

  /// No description provided for @mediaSheetCameraPhoto.
  ///
  /// In id, this message translates to:
  /// **'Ambil foto baru'**
  String get mediaSheetCameraPhoto;

  /// No description provided for @mediaPickVideoFailed.
  ///
  /// In id, this message translates to:
  /// **'Gagal memilih video. Coba lagi.'**
  String get mediaPickVideoFailed;

  /// No description provided for @mediaPickPhotoFailed.
  ///
  /// In id, this message translates to:
  /// **'Gagal memilih foto. Coba lagi.'**
  String get mediaPickPhotoFailed;

  /// No description provided for @mediaLimitPhotos.
  ///
  /// In id, this message translates to:
  /// **'Maksimal {count} foto'**
  String mediaLimitPhotos(int count);

  /// No description provided for @mediaLimitPhotosVideos.
  ///
  /// In id, this message translates to:
  /// **'Maksimal {photos} foto & {videos} video'**
  String mediaLimitPhotosVideos(int photos, int videos);

  /// No description provided for @mediaVideoMaxSize.
  ///
  /// In id, this message translates to:
  /// **'Ukuran video maksimal {max}MB'**
  String mediaVideoMaxSize(int max);

  /// No description provided for @mediaUploadFailedOne.
  ///
  /// In id, this message translates to:
  /// **'1 media gagal diunggah. Ketuk Coba lagi.'**
  String get mediaUploadFailedOne;

  /// No description provided for @mediaUploadFailedMany.
  ///
  /// In id, this message translates to:
  /// **'{count} media gagal diunggah. Ketuk Coba lagi.'**
  String mediaUploadFailedMany(int count);

  /// No description provided for @mediaPhotoMaxSize.
  ///
  /// In id, this message translates to:
  /// **'Ukuran foto maksimal {max}MB'**
  String mediaPhotoMaxSize(int max);

  /// No description provided for @mediaCameraCaptureFailed.
  ///
  /// In id, this message translates to:
  /// **'Gagal mengambil foto. Coba lagi.'**
  String get mediaCameraCaptureFailed;

  /// No description provided for @mediaRecordStartFailed.
  ///
  /// In id, this message translates to:
  /// **'Gagal memulai rekaman. Coba lagi.'**
  String get mediaRecordStartFailed;

  /// No description provided for @mediaRecordStopFailed.
  ///
  /// In id, this message translates to:
  /// **'Gagal menghentikan rekaman. Coba lagi.'**
  String get mediaRecordStopFailed;

  /// No description provided for @mediaCameraNotReady.
  ///
  /// In id, this message translates to:
  /// **'Kamera tidak tersedia'**
  String get mediaCameraNotReady;

  /// No description provided for @mediaFlipCameraSemantic.
  ///
  /// In id, this message translates to:
  /// **'Balik kamera'**
  String get mediaFlipCameraSemantic;

  /// No description provided for @mediaModePhoto.
  ///
  /// In id, this message translates to:
  /// **'PHOTO'**
  String get mediaModePhoto;

  /// No description provided for @mediaModeVideo.
  ///
  /// In id, this message translates to:
  /// **'VIDEO'**
  String get mediaModeVideo;

  /// No description provided for @mediaRecording.
  ///
  /// In id, this message translates to:
  /// **'Recording...'**
  String get mediaRecording;

  /// No description provided for @mediaRetake.
  ///
  /// In id, this message translates to:
  /// **'Retake'**
  String get mediaRetake;

  /// No description provided for @mediaUse.
  ///
  /// In id, this message translates to:
  /// **'Use'**
  String get mediaUse;

  /// No description provided for @mediaCropAvatarTitle.
  ///
  /// In id, this message translates to:
  /// **'Pangkas Avatar'**
  String get mediaCropAvatarTitle;

  /// No description provided for @mediaCropFailed.
  ///
  /// In id, this message translates to:
  /// **'Gagal memotong gambar. Coba lagi.'**
  String get mediaCropFailed;

  /// No description provided for @mediaCropInvalidResult.
  ///
  /// In id, this message translates to:
  /// **'Hasil potongan gambar tidak valid'**
  String get mediaCropInvalidResult;

  /// No description provided for @mediaCropInvalidFormat.
  ///
  /// In id, this message translates to:
  /// **'Format gambar hasil potongan tidak valid'**
  String get mediaCropInvalidFormat;

  /// No description provided for @mediaCropSaveFailed.
  ///
  /// In id, this message translates to:
  /// **'Gagal menyimpan gambar. Coba lagi.'**
  String get mediaCropSaveFailed;

  /// No description provided for @mediaCropAction.
  ///
  /// In id, this message translates to:
  /// **'Crop'**
  String get mediaCropAction;

  /// No description provided for @mediaCropZoomHint.
  ///
  /// In id, this message translates to:
  /// **'Cubit untuk memperbesar • Seret untuk menggeser'**
  String get mediaCropZoomHint;

  /// No description provided for @mediaSaveSemantic.
  ///
  /// In id, this message translates to:
  /// **'Simpan'**
  String get mediaSaveSemantic;

  /// No description provided for @mediaVideoError.
  ///
  /// In id, this message translates to:
  /// **'Kesalahan Video'**
  String get mediaVideoError;

  /// No description provided for @mediaVideoLoadFailed.
  ///
  /// In id, this message translates to:
  /// **'Gagal Memuat Video'**
  String get mediaVideoLoadFailed;

  /// No description provided for @mediaVideoUnplayable.
  ///
  /// In id, this message translates to:
  /// **'Tidak dapat memutar video ini'**
  String get mediaVideoUnplayable;

  /// No description provided for @mediaRetry.
  ///
  /// In id, this message translates to:
  /// **'Coba Lagi'**
  String get mediaRetry;

  /// No description provided for @mediaPauseSemantic.
  ///
  /// In id, this message translates to:
  /// **'Jeda'**
  String get mediaPauseSemantic;

  /// No description provided for @mediaPlaySemantic.
  ///
  /// In id, this message translates to:
  /// **'Putar'**
  String get mediaPlaySemantic;

  /// No description provided for @mediaMuteSemantic.
  ///
  /// In id, this message translates to:
  /// **'Bisukan'**
  String get mediaMuteSemantic;

  /// No description provided for @mediaUnmuteSemantic.
  ///
  /// In id, this message translates to:
  /// **'Nyalakan suara'**
  String get mediaUnmuteSemantic;

  /// No description provided for @mediaSpeedSemantic.
  ///
  /// In id, this message translates to:
  /// **'Kecepatan putar'**
  String get mediaSpeedSemantic;

  /// No description provided for @mediaFullscreenSemantic.
  ///
  /// In id, this message translates to:
  /// **'Layar penuh'**
  String get mediaFullscreenSemantic;

  /// No description provided for @mediaCoverBadge.
  ///
  /// In id, this message translates to:
  /// **'Cover'**
  String get mediaCoverBadge;

  /// No description provided for @mediaRemoveSemantic.
  ///
  /// In id, this message translates to:
  /// **'Hapus media'**
  String get mediaRemoveSemantic;

  /// No description provided for @mediaAddSemantic.
  ///
  /// In id, this message translates to:
  /// **'Tambah media'**
  String get mediaAddSemantic;

  /// No description provided for @mediaAddTileLabel.
  ///
  /// In id, this message translates to:
  /// **'Tambah'**
  String get mediaAddTileLabel;

  /// No description provided for @mediaPickHint.
  ///
  /// In id, this message translates to:
  /// **'Tap untuk memilih foto/video'**
  String get mediaPickHint;

  /// No description provided for @mediaMinimumOne.
  ///
  /// In id, this message translates to:
  /// **'(Minimal 1 media)'**
  String get mediaMinimumOne;

  /// No description provided for @mediaPlaybackSpeedTitle.
  ///
  /// In id, this message translates to:
  /// **'Kecepatan Pemutaran'**
  String get mediaPlaybackSpeedTitle;

  /// No description provided for @createSheetTitle.
  ///
  /// In id, this message translates to:
  /// **'Buat'**
  String get createSheetTitle;

  /// No description provided for @createSheetCreatePost.
  ///
  /// In id, this message translates to:
  /// **'Buat Post'**
  String get createSheetCreatePost;

  /// No description provided for @createSheetCreatePostSubtitle.
  ///
  /// In id, this message translates to:
  /// **'Cerita, showcase, atau update'**
  String get createSheetCreatePostSubtitle;

  /// No description provided for @createSheetCheckingSeller.
  ///
  /// In id, this message translates to:
  /// **'Memeriksa status seller'**
  String get createSheetCheckingSeller;

  /// No description provided for @createSheetCheckingSellerSubtitle.
  ///
  /// In id, this message translates to:
  /// **'Alat seller akan muncul setelah data akun Anda siap.'**
  String get createSheetCheckingSellerSubtitle;

  /// No description provided for @createSheetStartSellingSubtitle.
  ///
  /// In id, this message translates to:
  /// **'Mulai jualan koi di HiShumi'**
  String get createSheetStartSellingSubtitle;

  /// No description provided for @createSheetForSale.
  ///
  /// In id, this message translates to:
  /// **'Jual Koi (For Sale)'**
  String get createSheetForSale;

  /// No description provided for @createSheetForSaleSubtitle.
  ///
  /// In id, this message translates to:
  /// **'Jual koi langsung atau tawar harga'**
  String get createSheetForSaleSubtitle;

  /// No description provided for @createSheetAuction.
  ///
  /// In id, this message translates to:
  /// **'Lelang (Auction)'**
  String get createSheetAuction;

  /// No description provided for @createSheetAuctionSubtitle.
  ///
  /// In id, this message translates to:
  /// **'Buat lelang dari mobile'**
  String get createSheetAuctionSubtitle;

  /// No description provided for @createSheetExpiredForSale.
  ///
  /// In id, this message translates to:
  /// **'Langganan berakhir - perpanjang untuk menjual'**
  String get createSheetExpiredForSale;

  /// No description provided for @createSheetInactiveForSale.
  ///
  /// In id, this message translates to:
  /// **'Langganan belum aktif - aktifkan untuk menjual'**
  String get createSheetInactiveForSale;

  /// No description provided for @createSheetExpiredAuction.
  ///
  /// In id, this message translates to:
  /// **'Langganan berakhir - perpanjang untuk lelang'**
  String get createSheetExpiredAuction;

  /// No description provided for @createSheetInactiveAuction.
  ///
  /// In id, this message translates to:
  /// **'Langganan belum aktif - aktifkan untuk lelang'**
  String get createSheetInactiveAuction;

  /// No description provided for @createSheetRenewSubscription.
  ///
  /// In id, this message translates to:
  /// **'Perpanjang Langganan'**
  String get createSheetRenewSubscription;

  /// No description provided for @createSheetActivateSubscription.
  ///
  /// In id, this message translates to:
  /// **'Aktifkan Langganan'**
  String get createSheetActivateSubscription;

  /// No description provided for @createSheetRenewSubtitle.
  ///
  /// In id, this message translates to:
  /// **'Perbarui langganan untuk jual dan lelang koi'**
  String get createSheetRenewSubtitle;

  /// No description provided for @createSheetActivateSubtitle.
  ///
  /// In id, this message translates to:
  /// **'Berlangganan untuk mulai jual dan lelang koi'**
  String get createSheetActivateSubtitle;

  /// No description provided for @userSearchSheetTitle.
  ///
  /// In id, this message translates to:
  /// **'Tandai Orang'**
  String get userSearchSheetTitle;

  /// No description provided for @userSearchHint.
  ///
  /// In id, this message translates to:
  /// **'Cari nama pengguna...'**
  String get userSearchHint;

  /// No description provided for @userSearchSelectedCount.
  ///
  /// In id, this message translates to:
  /// **'{selected} / {max} selected'**
  String userSearchSelectedCount(int selected, int max);

  /// No description provided for @userSearchClearAll.
  ///
  /// In id, this message translates to:
  /// **'Hapus semua'**
  String get userSearchClearAll;

  /// No description provided for @userSearchDone.
  ///
  /// In id, this message translates to:
  /// **'Selesai'**
  String get userSearchDone;

  /// No description provided for @userSearchPrompt.
  ///
  /// In id, this message translates to:
  /// **'Cari pengguna untuk ditandai'**
  String get userSearchPrompt;

  /// No description provided for @userSearchEmpty.
  ///
  /// In id, this message translates to:
  /// **'Tidak ada pengguna ditemukan'**
  String get userSearchEmpty;

  /// No description provided for @userSearchMaxWarning.
  ///
  /// In id, this message translates to:
  /// **'Maksimal {count} user yang bisa di-tag'**
  String userSearchMaxWarning(int count);

  /// No description provided for @mentionTypeUsername.
  ///
  /// In id, this message translates to:
  /// **'Ketik nama pengguna untuk mencari'**
  String get mentionTypeUsername;

  /// No description provided for @mentionSearching.
  ///
  /// In id, this message translates to:
  /// **'Mencari pengguna...'**
  String get mentionSearching;

  /// No description provided for @mentionLoadFailed.
  ///
  /// In id, this message translates to:
  /// **'Tidak dapat memuat pengguna'**
  String get mentionLoadFailed;

  /// No description provided for @mentionNoUsers.
  ///
  /// In id, this message translates to:
  /// **'Tidak ada pengguna ditemukan'**
  String get mentionNoUsers;

  /// No description provided for @mentionRetry.
  ///
  /// In id, this message translates to:
  /// **'Coba Lagi'**
  String get mentionRetry;

  /// No description provided for @mentionNotifyAll.
  ///
  /// In id, this message translates to:
  /// **'Beri tahu semua {count} anggota'**
  String mentionNotifyAll(int count);

  /// No description provided for @popupShareProfile.
  ///
  /// In id, this message translates to:
  /// **'Bagikan Profil'**
  String get popupShareProfile;

  /// No description provided for @popupReportLabel.
  ///
  /// In id, this message translates to:
  /// **'Laporkan'**
  String get popupReportLabel;

  /// No description provided for @popupEditLabel.
  ///
  /// In id, this message translates to:
  /// **'Ubah'**
  String get popupEditLabel;

  /// No description provided for @popupDeleting.
  ///
  /// In id, this message translates to:
  /// **'Deleting...'**
  String get popupDeleting;

  /// No description provided for @popupCancelAuction.
  ///
  /// In id, this message translates to:
  /// **'Batalkan Lelang'**
  String get popupCancelAuction;

  /// No description provided for @creationTaskKindPost.
  ///
  /// In id, this message translates to:
  /// **'Post'**
  String get creationTaskKindPost;

  /// No description provided for @creationTaskKindForSale.
  ///
  /// In id, this message translates to:
  /// **'For Sale'**
  String get creationTaskKindForSale;

  /// No description provided for @creationTaskKindAuction.
  ///
  /// In id, this message translates to:
  /// **'Lelang'**
  String get creationTaskKindAuction;

  /// No description provided for @creationTaskUploading.
  ///
  /// In id, this message translates to:
  /// **'Mengunggah media {uploaded}/{total}...'**
  String creationTaskUploading(int uploaded, int total);

  /// No description provided for @creationTaskCreating.
  ///
  /// In id, this message translates to:
  /// **'Menyelesaikan pembuatan di server...'**
  String get creationTaskCreating;

  /// No description provided for @creationTaskSucceeded.
  ///
  /// In id, this message translates to:
  /// **'Berhasil dibuat'**
  String get creationTaskSucceeded;

  /// No description provided for @creationTaskOutcomeUnknown.
  ///
  /// In id, this message translates to:
  /// **'Belum pasti tersimpan: {error}. Coba lagi memakai kunci yang sama, atau hapus tugas ini.'**
  String creationTaskOutcomeUnknown(String error);

  /// No description provided for @creationTaskOutcomeUnknownFallback.
  ///
  /// In id, this message translates to:
  /// **'respons server tidak lengkap'**
  String get creationTaskOutcomeUnknownFallback;

  /// No description provided for @creationTaskFailed.
  ///
  /// In id, this message translates to:
  /// **'Gagal membuat'**
  String get creationTaskFailed;

  /// No description provided for @creationFailureEmptyContent.
  ///
  /// In id, this message translates to:
  /// **'Post harus berisi teks atau media.'**
  String get creationFailureEmptyContent;

  /// No description provided for @creationFailureUploadPhoto.
  ///
  /// In id, this message translates to:
  /// **'Upload foto gagal.'**
  String get creationFailureUploadPhoto;

  /// No description provided for @creationFailureUploadVideo.
  ///
  /// In id, this message translates to:
  /// **'Upload video gagal.'**
  String get creationFailureUploadVideo;

  /// No description provided for @creationFailureCreatePost.
  ///
  /// In id, this message translates to:
  /// **'Gagal membuat post.'**
  String get creationFailureCreatePost;

  /// No description provided for @creationFailureCreateForSale.
  ///
  /// In id, this message translates to:
  /// **'Gagal membuat For Sale.'**
  String get creationFailureCreateForSale;

  /// No description provided for @creationFailureCreateAuction.
  ///
  /// In id, this message translates to:
  /// **'Gagal membuat lelang.'**
  String get creationFailureCreateAuction;

  /// No description provided for @creationFailureMediaStagingExpired.
  ///
  /// In id, this message translates to:
  /// **'Media kedaluwarsa. Coba lagi.'**
  String get creationFailureMediaStagingExpired;

  /// No description provided for @creationFailureUnexpected.
  ///
  /// In id, this message translates to:
  /// **'Terjadi kesalahan. Coba lagi.'**
  String get creationFailureUnexpected;

  /// No description provided for @creationTaskRetry.
  ///
  /// In id, this message translates to:
  /// **'Coba lagi'**
  String get creationTaskRetry;

  /// No description provided for @creationTaskDismissSemantic.
  ///
  /// In id, this message translates to:
  /// **'Hapus tugas'**
  String get creationTaskDismissSemantic;

  /// No description provided for @creationTaskDismissTitle.
  ///
  /// In id, this message translates to:
  /// **'Hapus tugas {kind}?'**
  String creationTaskDismissTitle(String kind);

  /// No description provided for @creationTaskDismissUnknownBody.
  ///
  /// In id, this message translates to:
  /// **'Status {kind} ini belum pasti: server mungkin sudah menyimpannya. Menghapus hanya menghilangkan tugas ini dari daftar — bukan membatalkan di server. Lanjutkan?'**
  String creationTaskDismissUnknownBody(String kind);

  /// No description provided for @creationTaskDismissBody.
  ///
  /// In id, this message translates to:
  /// **'Tugas {kind} yang gagal ini akan dihapus dari daftar. Lanjutkan?'**
  String creationTaskDismissBody(String kind);

  /// No description provided for @paymentFeeService.
  ///
  /// In id, this message translates to:
  /// **'Biaya layanan {amount}'**
  String paymentFeeService(String amount);

  /// No description provided for @paymentFeeNone.
  ///
  /// In id, this message translates to:
  /// **'Tanpa biaya layanan'**
  String get paymentFeeNone;

  /// No description provided for @paymentMethodLoading.
  ///
  /// In id, this message translates to:
  /// **'Memuat metode pembayaran...'**
  String get paymentMethodLoading;

  /// No description provided for @paymentMethodUnavailable.
  ///
  /// In id, this message translates to:
  /// **'Tidak ada metode pembayaran tersedia'**
  String get paymentMethodUnavailable;

  /// No description provided for @paymentMethodLabelDefault.
  ///
  /// In id, this message translates to:
  /// **'Metode pembayaran'**
  String get paymentMethodLabelDefault;

  /// No description provided for @externalLinkInvalid.
  ///
  /// In id, this message translates to:
  /// **'Tautan tidak valid'**
  String get externalLinkInvalid;

  /// No description provided for @externalLinkOpenFailed.
  ///
  /// In id, this message translates to:
  /// **'Gagal membuka tautan'**
  String get externalLinkOpenFailed;

  /// No description provided for @externalLinkDialogTitle.
  ///
  /// In id, this message translates to:
  /// **'Buka tautan eksternal?'**
  String get externalLinkDialogTitle;

  /// No description provided for @externalLinkDialogBody.
  ///
  /// In id, this message translates to:
  /// **'Anda akan meninggalkan HiShumi dan membuka situs eksternal.'**
  String get externalLinkDialogBody;

  /// No description provided for @externalLinkDialogWarning.
  ///
  /// In id, this message translates to:
  /// **'HiShumi tidak bertanggung jawab atas konten di situs eksternal.'**
  String get externalLinkDialogWarning;

  /// No description provided for @externalLinkOpen.
  ///
  /// In id, this message translates to:
  /// **'Buka'**
  String get externalLinkOpen;

  /// No description provided for @pinpointLocationTitle.
  ///
  /// In id, this message translates to:
  /// **'Tandai Lokasi'**
  String get pinpointLocationTitle;

  /// No description provided for @pinpointCoordinates.
  ///
  /// In id, this message translates to:
  /// **'Coordinates'**
  String get pinpointCoordinates;

  /// No description provided for @pinpointCoordinatesUnavailable.
  ///
  /// In id, this message translates to:
  /// **'Pratinjau tidak tersedia'**
  String get pinpointCoordinatesUnavailable;

  /// No description provided for @pinpointViewMaps.
  ///
  /// In id, this message translates to:
  /// **'Lihat Peta'**
  String get pinpointViewMaps;

  /// No description provided for @pinpointEdit.
  ///
  /// In id, this message translates to:
  /// **'Ubah'**
  String get pinpointEdit;

  /// No description provided for @pinpointMapsOpenFailed.
  ///
  /// In id, this message translates to:
  /// **'Tidak dapat membuka Google Maps'**
  String get pinpointMapsOpenFailed;

  /// No description provided for @mapPickerTitle.
  ///
  /// In id, this message translates to:
  /// **'Pilih Lokasi'**
  String get mapPickerTitle;

  /// No description provided for @mapSearchHint.
  ///
  /// In id, this message translates to:
  /// **'Cari lokasi...'**
  String get mapSearchHint;

  /// No description provided for @mapLoadingLocation.
  ///
  /// In id, this message translates to:
  /// **'Mendapatkan lokasi...'**
  String get mapLoadingLocation;

  /// No description provided for @mapNoGpsTitle.
  ///
  /// In id, this message translates to:
  /// **'GPS Tidak Terdeteksi'**
  String get mapNoGpsTitle;

  /// No description provided for @mapNoGpsBody.
  ///
  /// In id, this message translates to:
  /// **'Menggunakan lokasi default (Jakarta)'**
  String get mapNoGpsBody;

  /// No description provided for @mapSelectedLocation.
  ///
  /// In id, this message translates to:
  /// **'Lokasi yang Dipilih'**
  String get mapSelectedLocation;

  /// No description provided for @mapDefaultLocationBadge.
  ///
  /// In id, this message translates to:
  /// **'Lokasi Default'**
  String get mapDefaultLocationBadge;

  /// No description provided for @mapLoadingAddress.
  ///
  /// In id, this message translates to:
  /// **'Mendapatkan alamat...'**
  String get mapLoadingAddress;

  /// No description provided for @mapPickLocationPlaceholder.
  ///
  /// In id, this message translates to:
  /// **'Pilih lokasi di peta'**
  String get mapPickLocationPlaceholder;

  /// No description provided for @mapConfirmAction.
  ///
  /// In id, this message translates to:
  /// **'Pilih Lokasi Ini'**
  String get mapConfirmAction;

  /// No description provided for @mapCurrentLocationFailed.
  ///
  /// In id, this message translates to:
  /// **'Gagal mendapatkan lokasi'**
  String get mapCurrentLocationFailed;

  /// No description provided for @mapCurrentLocationFailedDetail.
  ///
  /// In id, this message translates to:
  /// **'Gagal mendapatkan lokasi saat ini'**
  String get mapCurrentLocationFailedDetail;

  /// No description provided for @mapGpsFallbackWarning.
  ///
  /// In id, this message translates to:
  /// **'GPS tidak terdeteksi. Menggunakan lokasi default.'**
  String get mapGpsFallbackWarning;

  /// No description provided for @mapApproximateLocationHint.
  ///
  /// In id, this message translates to:
  /// **'Perkiraan lokasi, bukan posisi Anda saat ini. Geser peta untuk menyesuaikan.'**
  String get mapApproximateLocationHint;

  /// No description provided for @locationViewerTitle.
  ///
  /// In id, this message translates to:
  /// **'Lokasi Dibagikan'**
  String get locationViewerTitle;

  /// No description provided for @locationOpenInMaps.
  ///
  /// In id, this message translates to:
  /// **'Buka di Maps'**
  String get locationOpenInMaps;

  /// No description provided for @wilayahSelectProvinceFirst.
  ///
  /// In id, this message translates to:
  /// **'Pilih provinsi dulu'**
  String get wilayahSelectProvinceFirst;

  /// No description provided for @wilayahSelectCityFirst.
  ///
  /// In id, this message translates to:
  /// **'Pilih kota dulu'**
  String get wilayahSelectCityFirst;

  /// No description provided for @wilayahSelectDistrictFirst.
  ///
  /// In id, this message translates to:
  /// **'Pilih kecamatan dulu'**
  String get wilayahSelectDistrictFirst;

  /// No description provided for @wilayahNoCity.
  ///
  /// In id, this message translates to:
  /// **'Tidak ada kota tersedia'**
  String get wilayahNoCity;

  /// No description provided for @wilayahNoDistrict.
  ///
  /// In id, this message translates to:
  /// **'Tidak ada kecamatan tersedia'**
  String get wilayahNoDistrict;

  /// No description provided for @wilayahNoVillage.
  ///
  /// In id, this message translates to:
  /// **'Tidak ada desa tersedia'**
  String get wilayahNoVillage;

  /// No description provided for @wilayahLoadingProvince.
  ///
  /// In id, this message translates to:
  /// **'Memuat provinsi...'**
  String get wilayahLoadingProvince;

  /// No description provided for @wilayahLoadingCity.
  ///
  /// In id, this message translates to:
  /// **'Memuat kota...'**
  String get wilayahLoadingCity;

  /// No description provided for @wilayahLoadingDistrict.
  ///
  /// In id, this message translates to:
  /// **'Memuat kecamatan...'**
  String get wilayahLoadingDistrict;

  /// No description provided for @wilayahLoadingVillage.
  ///
  /// In id, this message translates to:
  /// **'Memuat desa...'**
  String get wilayahLoadingVillage;

  /// No description provided for @wilayahLoadProvinceFailed.
  ///
  /// In id, this message translates to:
  /// **'Gagal memuat provinsi'**
  String get wilayahLoadProvinceFailed;

  /// No description provided for @wilayahLoadCityFailed.
  ///
  /// In id, this message translates to:
  /// **'Gagal memuat kota'**
  String get wilayahLoadCityFailed;

  /// No description provided for @wilayahLoadDistrictFailed.
  ///
  /// In id, this message translates to:
  /// **'Gagal memuat kecamatan'**
  String get wilayahLoadDistrictFailed;

  /// No description provided for @wilayahLoadVillageFailed.
  ///
  /// In id, this message translates to:
  /// **'Gagal memuat desa'**
  String get wilayahLoadVillageFailed;

  /// No description provided for @wilayahSelectProvince.
  ///
  /// In id, this message translates to:
  /// **'Pilih Provinsi'**
  String get wilayahSelectProvince;

  /// No description provided for @wilayahSelectCity.
  ///
  /// In id, this message translates to:
  /// **'Pilih Kota/Kabupaten'**
  String get wilayahSelectCity;

  /// No description provided for @wilayahSelectDistrict.
  ///
  /// In id, this message translates to:
  /// **'Pilih Kecamatan'**
  String get wilayahSelectDistrict;

  /// No description provided for @wilayahSelectVillage.
  ///
  /// In id, this message translates to:
  /// **'Pilih Desa/Kelurahan'**
  String get wilayahSelectVillage;

  /// No description provided for @shippingAddressEmptyTitle.
  ///
  /// In id, this message translates to:
  /// **'Belum ada alamat pengiriman'**
  String get shippingAddressEmptyTitle;

  /// No description provided for @shippingAddressEmptyBody.
  ///
  /// In id, this message translates to:
  /// **'Tambahkan alamat pengiriman terlebih dahulu'**
  String get shippingAddressEmptyBody;

  /// No description provided for @shippingAddressAddAction.
  ///
  /// In id, this message translates to:
  /// **'Tambah Alamat'**
  String get shippingAddressAddAction;

  /// No description provided for @shippingAddressPrimaryBadge.
  ///
  /// In id, this message translates to:
  /// **'Utama'**
  String get shippingAddressPrimaryBadge;

  /// No description provided for @shippingAddressSelectHint.
  ///
  /// In id, this message translates to:
  /// **'pilih alamat pengiriman ini'**
  String get shippingAddressSelectHint;

  /// No description provided for @followAction.
  ///
  /// In id, this message translates to:
  /// **'Ikuti'**
  String get followAction;

  /// No description provided for @followingAction.
  ///
  /// In id, this message translates to:
  /// **'Mengikuti'**
  String get followingAction;

  /// No description provided for @followSuccess.
  ///
  /// In id, this message translates to:
  /// **'Mulai mengikuti'**
  String get followSuccess;

  /// No description provided for @unfollowSuccess.
  ///
  /// In id, this message translates to:
  /// **'Berhenti mengikuti'**
  String get unfollowSuccess;

  /// No description provided for @followFailed.
  ///
  /// In id, this message translates to:
  /// **'Gagal mengikuti pengguna'**
  String get followFailed;

  /// No description provided for @followCannotFollowSelf.
  ///
  /// In id, this message translates to:
  /// **'Tidak dapat follow diri sendiri.'**
  String get followCannotFollowSelf;

  /// No description provided for @followCannotUnfollowSelf.
  ///
  /// In id, this message translates to:
  /// **'Tidak dapat unfollow diri sendiri.'**
  String get followCannotUnfollowSelf;

  /// No description provided for @unfollowFailed.
  ///
  /// In id, this message translates to:
  /// **'Gagal berhenti mengikuti pengguna'**
  String get unfollowFailed;

  /// No description provided for @blockedUserBannerWithName.
  ///
  /// In id, this message translates to:
  /// **'Kamu telah memblokir {name}'**
  String blockedUserBannerWithName(String name);

  /// No description provided for @blockedUserBanner.
  ///
  /// In id, this message translates to:
  /// **'Kamu telah memblokir user ini'**
  String get blockedUserBanner;

  /// No description provided for @blockedUserUnblock.
  ///
  /// In id, this message translates to:
  /// **'Unblock'**
  String get blockedUserUnblock;

  /// No description provided for @sellerInactiveBadge.
  ///
  /// In id, this message translates to:
  /// **'Penjual tidak aktif'**
  String get sellerInactiveBadge;

  /// No description provided for @promotedBadge.
  ///
  /// In id, this message translates to:
  /// **'Dipromosikan'**
  String get promotedBadge;

  /// No description provided for @feedPostByAuthor.
  ///
  /// In id, this message translates to:
  /// **'Postingan oleh {author}'**
  String feedPostByAuthor(String author);

  /// No description provided for @feedAuctionCurrentBid.
  ///
  /// In id, this message translates to:
  /// **'Bid saat ini'**
  String get feedAuctionCurrentBid;

  /// No description provided for @feedAuctionStartPrice.
  ///
  /// In id, this message translates to:
  /// **'Mulai dari'**
  String get feedAuctionStartPrice;

  /// No description provided for @feedAuctionBidCount.
  ///
  /// In id, this message translates to:
  /// **'{count} bid'**
  String feedAuctionBidCount(int count);

  /// No description provided for @searchFilterTitle.
  ///
  /// In id, this message translates to:
  /// **'Filter'**
  String get searchFilterTitle;

  /// No description provided for @searchLoadMore.
  ///
  /// In id, this message translates to:
  /// **'Muat lebih banyak'**
  String get searchLoadMore;

  /// No description provided for @commerceSortLabel.
  ///
  /// In id, this message translates to:
  /// **'Urutkan'**
  String get commerceSortLabel;

  /// No description provided for @commerceSortRelevance.
  ///
  /// In id, this message translates to:
  /// **'Paling relevan'**
  String get commerceSortRelevance;

  /// No description provided for @commerceSortNewest.
  ///
  /// In id, this message translates to:
  /// **'Terbaru'**
  String get commerceSortNewest;

  /// No description provided for @commerceSortEndingSoon.
  ///
  /// In id, this message translates to:
  /// **'Segera berakhir'**
  String get commerceSortEndingSoon;

  /// No description provided for @homeSearchHint.
  ///
  /// In id, this message translates to:
  /// **'Cari apa saja di HiShumi...'**
  String get homeSearchHint;

  /// No description provided for @marketplaceSearchHint.
  ///
  /// In id, this message translates to:
  /// **'Cari produk atau lelang...'**
  String get marketplaceSearchHint;

  /// No description provided for @searchFilterApply.
  ///
  /// In id, this message translates to:
  /// **'Terapkan'**
  String get searchFilterApply;

  /// No description provided for @searchFilterPrice.
  ///
  /// In id, this message translates to:
  /// **'Filter harga'**
  String get searchFilterPrice;

  /// No description provided for @searchFilterMinPriceLabel.
  ///
  /// In id, this message translates to:
  /// **'Harga Minimum'**
  String get searchFilterMinPriceLabel;

  /// No description provided for @searchFilterMaxPriceLabel.
  ///
  /// In id, this message translates to:
  /// **'Harga Maksimum'**
  String get searchFilterMaxPriceLabel;

  /// No description provided for @searchFilterPriceInvalid.
  ///
  /// In id, this message translates to:
  /// **'Harga tidak valid (angka ≥ 0)'**
  String get searchFilterPriceInvalid;

  /// No description provided for @searchFilterPriceRangeInvalid.
  ///
  /// In id, this message translates to:
  /// **'Harga minimum ≤ maksimum'**
  String get searchFilterPriceRangeInvalid;

  /// No description provided for @searchFilterVariety.
  ///
  /// In id, this message translates to:
  /// **'Filter varietas'**
  String get searchFilterVariety;

  /// No description provided for @searchFilterVarietyLabel.
  ///
  /// In id, this message translates to:
  /// **'Varietas'**
  String get searchFilterVarietyLabel;

  /// No description provided for @searchFilterVarietyLoadFailed.
  ///
  /// In id, this message translates to:
  /// **'Gagal memuat daftar varietas.'**
  String get searchFilterVarietyLoadFailed;

  /// No description provided for @searchFilterLocation.
  ///
  /// In id, this message translates to:
  /// **'Filter lokasi'**
  String get searchFilterLocation;

  /// No description provided for @searchFilterProvinceLabel.
  ///
  /// In id, this message translates to:
  /// **'Provinsi'**
  String get searchFilterProvinceLabel;

  /// No description provided for @searchFilterCityLabel.
  ///
  /// In id, this message translates to:
  /// **'Kota'**
  String get searchFilterCityLabel;

  /// No description provided for @searchFilterSize.
  ///
  /// In id, this message translates to:
  /// **'Ukuran (cm)'**
  String get searchFilterSize;

  /// No description provided for @searchFilterMinSizeLabel.
  ///
  /// In id, this message translates to:
  /// **'Ukuran Minimum'**
  String get searchFilterMinSizeLabel;

  /// No description provided for @searchFilterMaxSizeLabel.
  ///
  /// In id, this message translates to:
  /// **'Ukuran Maksimum'**
  String get searchFilterMaxSizeLabel;

  /// No description provided for @searchFilterAge.
  ///
  /// In id, this message translates to:
  /// **'Umur (bulan)'**
  String get searchFilterAge;

  /// No description provided for @searchFilterMinAgeLabel.
  ///
  /// In id, this message translates to:
  /// **'Umur Minimum'**
  String get searchFilterMinAgeLabel;

  /// No description provided for @searchFilterMaxAgeLabel.
  ///
  /// In id, this message translates to:
  /// **'Umur Maksimum'**
  String get searchFilterMaxAgeLabel;

  /// No description provided for @searchFilterGender.
  ///
  /// In id, this message translates to:
  /// **'Jenis Kelamin'**
  String get searchFilterGender;

  /// No description provided for @searchFilterBreeder.
  ///
  /// In id, this message translates to:
  /// **'Breeder'**
  String get searchFilterBreeder;

  /// No description provided for @searchFilterBloodline.
  ///
  /// In id, this message translates to:
  /// **'Bloodline'**
  String get searchFilterBloodline;

  /// No description provided for @searchFilterHasCertificates.
  ///
  /// In id, this message translates to:
  /// **'Memiliki sertifikat'**
  String get searchFilterHasCertificates;

  /// No description provided for @searchFilterNegotiable.
  ///
  /// In id, this message translates to:
  /// **'Bisa nego'**
  String get searchFilterNegotiable;

  /// No description provided for @searchFilterHasBuyNow.
  ///
  /// In id, this message translates to:
  /// **'Ada Buy Now'**
  String get searchFilterHasBuyNow;

  /// No description provided for @searchFilterEndingWindow.
  ///
  /// In id, this message translates to:
  /// **'Batas waktu lelang'**
  String get searchFilterEndingWindow;

  /// No description provided for @searchFilterEnding24h.
  ///
  /// In id, this message translates to:
  /// **'Berakhir dalam 24 jam'**
  String get searchFilterEnding24h;

  /// No description provided for @searchFilterEnding3d.
  ///
  /// In id, this message translates to:
  /// **'Berakhir dalam 3 hari'**
  String get searchFilterEnding3d;

  /// No description provided for @searchFilterEnding7d.
  ///
  /// In id, this message translates to:
  /// **'Berakhir dalam 7 hari'**
  String get searchFilterEnding7d;

  /// No description provided for @searchFilterReset.
  ///
  /// In id, this message translates to:
  /// **'Reset'**
  String get searchFilterReset;

  /// No description provided for @searchFilterExactValueHint.
  ///
  /// In id, this message translates to:
  /// **'Ketik nilai persis'**
  String get searchFilterExactValueHint;

  /// No description provided for @searchFilterAddValue.
  ///
  /// In id, this message translates to:
  /// **'Tambah'**
  String get searchFilterAddValue;

  /// No description provided for @searchFilterValueInvalid.
  ///
  /// In id, this message translates to:
  /// **'Nilai tidak valid (angka 0 atau lebih)'**
  String get searchFilterValueInvalid;

  /// No description provided for @searchFilterRangeInvalid.
  ///
  /// In id, this message translates to:
  /// **'Nilai minimum harus kurang dari atau sama dengan maksimum'**
  String get searchFilterRangeInvalid;

  /// No description provided for @searchHistoryTitle.
  ///
  /// In id, this message translates to:
  /// **'Pencarian Terbaru'**
  String get searchHistoryTitle;

  /// No description provided for @searchHistoryClearAll.
  ///
  /// In id, this message translates to:
  /// **'Hapus Semua'**
  String get searchHistoryClearAll;

  /// No description provided for @searchSuggestionsTitle.
  ///
  /// In id, this message translates to:
  /// **'Suggestions'**
  String get searchSuggestionsTitle;

  /// No description provided for @searchPopularTitle.
  ///
  /// In id, this message translates to:
  /// **'Popular'**
  String get searchPopularTitle;

  /// No description provided for @searchBarHint.
  ///
  /// In id, this message translates to:
  /// **'Cari koleksi, lelang, kontes...'**
  String get searchBarHint;

  /// No description provided for @appBarMenuTooltip.
  ///
  /// In id, this message translates to:
  /// **'Menu'**
  String get appBarMenuTooltip;

  /// No description provided for @appBarSavedTooltip.
  ///
  /// In id, this message translates to:
  /// **'Disimpan (For Sale & Lelang)'**
  String get appBarSavedTooltip;

  /// No description provided for @appBarMyBidsTooltip.
  ///
  /// In id, this message translates to:
  /// **'My Bids / Bid Saya'**
  String get appBarMyBidsTooltip;

  /// No description provided for @appBarMessagesTooltip.
  ///
  /// In id, this message translates to:
  /// **'Pesan'**
  String get appBarMessagesTooltip;

  /// No description provided for @appBarNotificationsTooltip.
  ///
  /// In id, this message translates to:
  /// **'Notifikasi'**
  String get appBarNotificationsTooltip;

  /// No description provided for @expandableSeeMore.
  ///
  /// In id, this message translates to:
  /// **'Lihat selengkapnya'**
  String get expandableSeeMore;

  /// No description provided for @expandableSeeLess.
  ///
  /// In id, this message translates to:
  /// **'Lihat lebih sedikit'**
  String get expandableSeeLess;

  /// No description provided for @repostFrom.
  ///
  /// In id, this message translates to:
  /// **'Repost dari {name}'**
  String repostFrom(String name);

  /// No description provided for @repostLabel.
  ///
  /// In id, this message translates to:
  /// **'Repost'**
  String get repostLabel;

  /// No description provided for @composerAttachTooltip.
  ///
  /// In id, this message translates to:
  /// **'Tambah lampiran'**
  String get composerAttachTooltip;

  /// No description provided for @composerSendTooltip.
  ///
  /// In id, this message translates to:
  /// **'Kirim'**
  String get composerSendTooltip;

  /// No description provided for @pendingChipRemoveTooltip.
  ///
  /// In id, this message translates to:
  /// **'Hapus lampiran'**
  String get pendingChipRemoveTooltip;

  /// No description provided for @commerceDetailBackAction.
  ///
  /// In id, this message translates to:
  /// **'Kembali'**
  String get commerceDetailBackAction;

  /// No description provided for @commerceDetailRetryAction.
  ///
  /// In id, this message translates to:
  /// **'Coba Lagi'**
  String get commerceDetailRetryAction;

  /// No description provided for @termsTitle.
  ///
  /// In id, this message translates to:
  /// **'Syarat & Ketentuan'**
  String get termsTitle;

  /// No description provided for @termsLastUpdated.
  ///
  /// In id, this message translates to:
  /// **'Versi 2026-12-16 — Terakhir diperbarui: 16 Desember 2026'**
  String get termsLastUpdated;

  /// No description provided for @termsIntro.
  ///
  /// In id, this message translates to:
  /// **'Harap baca Syarat & Ketentuan ini dengan saksama sebelum menggunakan HiShumi. HiShumi adalah platform jual beli ikan hias, khususnya ikan koi, yang dioperasikan oleh PT LABUDA. Dengan membuat akun atau menggunakan layanan, Anda menyetujui Syarat versi ini.'**
  String get termsIntro;

  /// No description provided for @termsAcceptanceTitle.
  ///
  /// In id, this message translates to:
  /// **'1. Penerimaan & Pencatatan Persetujuan'**
  String get termsAcceptanceTitle;

  /// No description provided for @termsAcceptanceBody.
  ///
  /// In id, this message translates to:
  /// **'Dengan membuat akun atau menggunakan HiShumi, Anda menyatakan setuju dan terikat pada Syarat versi ini. Saat mendaftar, Anda diminta menyetujui Syarat yang ditampilkan; persetujuan tersebut dicatat beserta versi dokumennya. Anda dapat membaca dokumen ini kapan saja sebelum menyetujui.'**
  String get termsAcceptanceBody;

  /// No description provided for @termsLicenseTitle.
  ///
  /// In id, this message translates to:
  /// **'2. Penggunaan Layanan'**
  String get termsLicenseTitle;

  /// No description provided for @termsLicenseBody.
  ///
  /// In id, this message translates to:
  /// **'HiShumi memberi Anda hak pribadi, terbatas, dan dapat dicabut untuk menggunakan layanan sesuai Syarat ini. Dilarang menyalin massal, mengikis (scraping), atau mereproduksi konten platform di luar penggunaan wajar, serta dilarang memindahtangankan akun kepada pihak lain.'**
  String get termsLicenseBody;

  /// No description provided for @termsAccountTitle.
  ///
  /// In id, this message translates to:
  /// **'3. Akun Pengguna'**
  String get termsAccountTitle;

  /// No description provided for @termsAccountBody.
  ///
  /// In id, this message translates to:
  /// **'Anda wajib menjaga kerahasiaan kredensial akun dan segera memberitahu kami bila menduga ada akses tanpa izin. Anda bertanggung jawab atas aktivitas yang terjadi pada akun Anda, kecuali terbukti terjadi di luar kendali wajar Anda.'**
  String get termsAccountBody;

  /// No description provided for @termsPostTitle.
  ///
  /// In id, this message translates to:
  /// **'4. Konten Pengguna'**
  String get termsPostTitle;

  /// No description provided for @termsPostBody.
  ///
  /// In id, this message translates to:
  /// **'Anda tetap pemilik konten yang Anda unggah. Dengan mengunggah konten, Anda memberi HiShumi lisensi non-eksklusif untuk menampilkan, menyimpan, dan memoderasi konten tersebut di platform selama konten tersedia. Lisensi ini berakhir bila konten dihapus, tunduk pada ketentuan penyimpanan data kami.'**
  String get termsPostBody;

  /// No description provided for @termsProhibitedTitle.
  ///
  /// In id, this message translates to:
  /// **'5. Aktivitas yang Dilarang'**
  String get termsProhibitedTitle;

  /// No description provided for @termsProhibitedBody.
  ///
  /// In id, this message translates to:
  /// **'Anda tidak boleh menggunakan HiShumi untuk:\n• Memposting konten ilegal, berbahaya, atau menyinggung\n• Meniru orang lain atau memberikan informasi palsu\n• Melakukan transaksi penipuan\n• Melanggar hak kekayaan intelektual\n• Melecehkan atau merugikan pengguna lain\nPelanggaran dapat ditindak melalui laporan pengguna, moderasi, pembatasan layanan, penangguhan, atau pemblokiran akun.'**
  String get termsProhibitedBody;

  /// No description provided for @termsTransactionsTitle.
  ///
  /// In id, this message translates to:
  /// **'6. Transaksi'**
  String get termsTransactionsTitle;

  /// No description provided for @termsTransactionsBody.
  ///
  /// In id, this message translates to:
  /// **'Jual beli di HiShumi terjadi antara pembeli dan penjual; HiShumi menyediakan platform. Penjual bertanggung jawab atas kebenaran deskripsi, harga, dan ketersediaan, serta pengiriman tepat waktu dengan bukti pengiriman yang valid. Pembeli wajib memberikan data yang benar, menyelesaikan pembayaran, dan mengonfirmasi penerimaan. Perselisihan diselesaikan melalui mekanisme resolusi dan pelaporan di aplikasi.'**
  String get termsTransactionsBody;

  /// No description provided for @termsPaymentTitle.
  ///
  /// In id, this message translates to:
  /// **'7. Syarat Pembayaran'**
  String get termsPaymentTitle;

  /// No description provided for @termsPaymentBody.
  ///
  /// In id, this message translates to:
  /// **'Pembayaran diproses oleh penyedia pihak ketiga (Midtrans). HiShumi tidak meminta atau menyimpan data kartu pembayaran pada sistem akun.'**
  String get termsPaymentBody;

  /// No description provided for @termsSellerObligationsTitle.
  ///
  /// In id, this message translates to:
  /// **'8. Kewajiban Penjual'**
  String get termsSellerObligationsTitle;

  /// No description provided for @termsSellerObligationsBody.
  ///
  /// In id, this message translates to:
  /// **'Penjual wajib:\n• Memberikan deskripsi produk yang jujur\n• Mematuhi harga dan ketersediaan yang tercantum\n• Mengirim barang tepat waktu dengan bukti pengiriman yang valid\n• Mematuhi hukum dan peraturan yang berlaku\nPelanggaran dapat berujung pada peringatan, pembatasan, penangguhan, atau pemblokiran setelah peninjauan.'**
  String get termsSellerObligationsBody;

  /// No description provided for @termsBuyerObligationsTitle.
  ///
  /// In id, this message translates to:
  /// **'9. Kewajiban Pembeli'**
  String get termsBuyerObligationsTitle;

  /// No description provided for @termsBuyerObligationsBody.
  ///
  /// In id, this message translates to:
  /// **'Pembeli wajib:\n• Memberikan informasi pengiriman yang benar\n• Menyelesaikan pembayaran atas barang yang dibeli\n• Mengonfirmasi penerimaan barang\n• Menyampaikan kendala melalui mekanisme resolusi di aplikasi\n• Memberikan penilaian sesuai pengalaman bertransaksi'**
  String get termsBuyerObligationsBody;

  /// No description provided for @termsIntellectualPropertyTitle.
  ///
  /// In id, this message translates to:
  /// **'10. Kekayaan Intelektual'**
  String get termsIntellectualPropertyTitle;

  /// No description provided for @termsIntellectualPropertyBody.
  ///
  /// In id, this message translates to:
  /// **'Platform HiShumi (nama, logo, desain, dan tampilan) dilindungi dan tetap milik HiShumi atau pemberi lisensinya. Konten yang Anda unggah tetap milik Anda sesuai pasal 4.'**
  String get termsIntellectualPropertyBody;

  /// No description provided for @termsLiabilityTitle.
  ///
  /// In id, this message translates to:
  /// **'11. Batasan Tanggung Jawab'**
  String get termsLiabilityTitle;

  /// No description provided for @termsLiabilityBody.
  ///
  /// In id, this message translates to:
  /// **'Sejauh diizinkan oleh hukum yang berlaku, HiShumi tidak bertanggung jawab atas kerugian tidak langsung yang timbul dari penggunaan layanan. Tidak ada ketentuan ini yang mengesampingkan hak konsumen yang dijamin peraturan perundang-undangan.'**
  String get termsLiabilityBody;

  /// No description provided for @termsChangesTitle.
  ///
  /// In id, this message translates to:
  /// **'12. Perubahan Syarat'**
  String get termsChangesTitle;

  /// No description provided for @termsChangesBody.
  ///
  /// In id, this message translates to:
  /// **'Syarat ini berversi. Perubahan material diumumkan secara wajar beserta versi dan tanggal berlakunya; penggunaan lanjutan setelah tanggal berlaku merupakan persetujuan atas versi baru.'**
  String get termsChangesBody;

  /// No description provided for @termsTerminationTitle.
  ///
  /// In id, this message translates to:
  /// **'13. Penangguhan, Pemblokiran, dan Banding'**
  String get termsTerminationTitle;

  /// No description provided for @termsTerminationBody.
  ///
  /// In id, this message translates to:
  /// **'HiShumi dapat membatasi, menangguhkan, atau memblokir akun yang melanggar Syarat ini atau merugikan pengguna lain. Keputusan penindakan moderasi dapat diajukan banding melalui mekanisme banding yang tersedia.'**
  String get termsTerminationBody;

  /// No description provided for @termsGoverningLawTitle.
  ///
  /// In id, this message translates to:
  /// **'14. Hukum yang Berlaku'**
  String get termsGoverningLawTitle;

  /// No description provided for @termsGoverningLawBody.
  ///
  /// In id, this message translates to:
  /// **'Syarat ini diatur dan ditafsirkan menurut hukum Indonesia. Perselisihan diselesaikan terlebih dahulu secara musyawarah; bila tidak tercapai, mengikuti ketentuan peraturan perundang-undangan yang berlaku.'**
  String get termsGoverningLawBody;

  /// No description provided for @termsContactTitle.
  ///
  /// In id, this message translates to:
  /// **'15. Informasi Kontak'**
  String get termsContactTitle;

  /// No description provided for @termsContactBody.
  ///
  /// In id, this message translates to:
  /// **'PT LABUDA CIPTA ABADI — Bojonegoro, Kedu, Temanggung, Jawa Tengah. Bantuan dan pengaduan: support@hishumi.com. Privasi dan data pribadi: privacy@hishumi.com. Anda juga dapat menghubungi kami melalui Bantuan & Dukungan di aplikasi.'**
  String get termsContactBody;

  /// No description provided for @termsFooterTitle.
  ///
  /// In id, this message translates to:
  /// **'Persetujuan'**
  String get termsFooterTitle;

  /// No description provided for @termsFooterBody.
  ///
  /// In id, this message translates to:
  /// **'Dengan membuat akun atau menggunakan HiShumi, Anda mengakui telah membaca dan menyetujui Syarat & Ketentuan versi ini.'**
  String get termsFooterBody;

  /// No description provided for @privacyTitle.
  ///
  /// In id, this message translates to:
  /// **'Kebijakan Privasi'**
  String get privacyTitle;

  /// No description provided for @privacyLastUpdated.
  ///
  /// In id, this message translates to:
  /// **'Versi 2026-12-16 — Terakhir diperbarui: 16 Desember 2026'**
  String get privacyLastUpdated;

  /// No description provided for @privacyIntro.
  ///
  /// In id, this message translates to:
  /// **'Kebijakan ini menjelaskan data apa yang dikumpulkan HiShumi (PT LABUDA), untuk apa digunakan, dan hak Anda. Hanya praktik yang benar-benar kami lakukan yang dicantumkan di sini.'**
  String get privacyIntro;

  /// No description provided for @privacyCollectTitle.
  ///
  /// In id, this message translates to:
  /// **'1. Data yang Kami Kumpulkan'**
  String get privacyCollectTitle;

  /// No description provided for @privacyCollectBody.
  ///
  /// In id, this message translates to:
  /// **'Data yang kami kumpulkan meliputi:\n• Identitas akun (nama, surel, nomor telepon, status verifikasi)\n• Profil (avatar, bio, lokasi)\n• Verifikasi identitas bila diperlukan (foto KTP dan swafoto; NIK disimpan terenkripsi)\n• Rekening pembayaran (nama bank, nomor rekening, nama pemilik)\n• Alamat dan koordinat\n• Transaksi, pesan, dan ulasan\n• Perangkat dan notifikasi (token perangkat, info aplikasi)\n• Log sesi (jejak IP dan info agen-pengguna untuk keamanan)'**
  String get privacyCollectBody;

  /// No description provided for @privacyUseTitle.
  ///
  /// In id, this message translates to:
  /// **'2. Tujuan Penggunaan Data'**
  String get privacyUseTitle;

  /// No description provided for @privacyUseBody.
  ///
  /// In id, this message translates to:
  /// **'Kami menggunakan data untuk:\n• Mengoperasikan dan memelihara layanan\n• Memproses transaksi dan menyampaikan informasi terkait\n• Mengirim pemberitahuan teknis dan pesan dukungan\n• Menanggapi pertanyaan dan pengaduan Anda\n• Keamanan serta pencegahan penyalahgunaan\n• Menjaga stabilitas aplikasi (termasuk pelaporan crash pada perangkat)'**
  String get privacyUseBody;

  /// No description provided for @privacySharingTitle.
  ///
  /// In id, this message translates to:
  /// **'3. Pembagian Data'**
  String get privacySharingTitle;

  /// No description provided for @privacySharingBody.
  ///
  /// In id, this message translates to:
  /// **'Data tampil kepada pengguna lain sesuai pengaturan publik (profil, produk, ulasan). Data diproses oleh kategori penyedia: penyimpanan cloud, notifikasi push, pembayaran, dan peta. Data dapat diungkap kepada penegak hukum bila diwajibkan peraturan perundang-undangan.'**
  String get privacySharingBody;

  /// No description provided for @privacySecurityTitle.
  ///
  /// In id, this message translates to:
  /// **'4. Keamanan Data'**
  String get privacySecurityTitle;

  /// No description provided for @privacySecurityBody.
  ///
  /// In id, this message translates to:
  /// **'NIK disimpan terenkripsi; dokumen verifikasi disimpan di penyimpanan privat dengan akses terbatas; sesi akun yang dihapus dicabut. Namun, tidak ada sistem yang 100% aman.'**
  String get privacySecurityBody;

  /// No description provided for @privacyRetentionTitle.
  ///
  /// In id, this message translates to:
  /// **'5. Penyimpanan Data'**
  String get privacyRetentionTitle;

  /// No description provided for @privacyRetentionBody.
  ///
  /// In id, this message translates to:
  /// **'Data disimpan selama akun aktif dan selama diperlukan untuk layanan, transaksi, keuangan, hukum, atau keamanan. Kami tidak menetapkan batas waktu umum; bila ketentuan retensi spesifik ditetapkan, akan dicantumkan di sini.'**
  String get privacyRetentionBody;

  /// No description provided for @privacyRightsTitle.
  ///
  /// In id, this message translates to:
  /// **'6. Hak Anda'**
  String get privacyRightsTitle;

  /// No description provided for @privacyRightsBody.
  ///
  /// In id, this message translates to:
  /// **'Melalui aplikasi Anda dapat melihat dan mengoreksi profil serta menghapus akun. Permintaan terkait data pribadi dapat disampaikan ke privacy@hishumi.com. Layanan ekspor portabel, penarikan persetujuan, dan keberatan pemrosesan otomatis belum tersedia.'**
  String get privacyRightsBody;

  /// No description provided for @privacyCookiesTitle.
  ///
  /// In id, this message translates to:
  /// **'7. Cookie & Pelacakan'**
  String get privacyCookiesTitle;

  /// No description provided for @privacyCookiesBody.
  ///
  /// In id, this message translates to:
  /// **'Website publik HiShumi tidak memakai cookie pelacakan dan tidak menyimpan sesi login; hanya preferensi tampilan yang tersimpan di perangkat Anda. Aplikasi memakai analitik dan pelaporan crash pada perangkat untuk stabilitas layanan.'**
  String get privacyCookiesBody;

  /// No description provided for @privacyThirdPartyTitle.
  ///
  /// In id, this message translates to:
  /// **'8. Layanan Pihak Ketiga'**
  String get privacyThirdPartyTitle;

  /// No description provided for @privacyThirdPartyBody.
  ///
  /// In id, this message translates to:
  /// **'Tautan atau layanan pihak ketiga tunduk pada kebijakan masing-masing. Kategori penyedia yang memproses data tercantum pada pasal 3.'**
  String get privacyThirdPartyBody;

  /// No description provided for @privacyChildrenTitle.
  ///
  /// In id, this message translates to:
  /// **'9. Layanan & Anak'**
  String get privacyChildrenTitle;

  /// No description provided for @privacyChildrenBody.
  ///
  /// In id, this message translates to:
  /// **'HiShumi ditujukan untuk pengguna umum dan tidak menyediakan verifikasi usia. Bila Anda mengetahui data anak diberikan tanpa dasar yang sah, hubungi privacy@hishumi.com.'**
  String get privacyChildrenBody;

  /// No description provided for @privacyTransfersTitle.
  ///
  /// In id, this message translates to:
  /// **'10. Transfer Lintas Negara'**
  String get privacyTransfersTitle;

  /// No description provided for @privacyTransfersBody.
  ///
  /// In id, this message translates to:
  /// **'Data dapat diproses di luar Indonesia, termasuk region penyimpanan ap-southeast-1 (Singapura). Mekanisme pengamanan transfer tambahan belum ditetapkan; bagian ini diperbarui setelah peninjauan hukum.'**
  String get privacyTransfersBody;

  /// No description provided for @privacyChangesTitle.
  ///
  /// In id, this message translates to:
  /// **'11. Perubahan Kebijakan'**
  String get privacyChangesTitle;

  /// No description provided for @privacyChangesBody.
  ///
  /// In id, this message translates to:
  /// **'Perubahan dipublikasikan di halaman ini beserta versi dan tanggalnya.'**
  String get privacyChangesBody;

  /// No description provided for @privacyContactTitle.
  ///
  /// In id, this message translates to:
  /// **'12. Hubungi Kami'**
  String get privacyContactTitle;

  /// No description provided for @privacyContactBody.
  ///
  /// In id, this message translates to:
  /// **'Pengendali data: PT LABUDA CIPTA ABADI, Bojonegoro, Kedu, Temanggung, Jawa Tengah. Privasi: privacy@hishumi.com. Bantuan umum: support@hishumi.com.'**
  String get privacyContactBody;

  /// No description provided for @privacyFooterTitle.
  ///
  /// In id, this message translates to:
  /// **'Komitmen Kami'**
  String get privacyFooterTitle;

  /// No description provided for @privacyFooterBody.
  ///
  /// In id, this message translates to:
  /// **'Kami hanya mencantumkan praktik data yang benar-benar kami lakukan. Bila ragu, hubungi privacy@hishumi.com.'**
  String get privacyFooterBody;

  /// No description provided for @qrTitle.
  ///
  /// In id, this message translates to:
  /// **'Kode QR Saya'**
  String get qrTitle;

  /// No description provided for @qrLoginRequired.
  ///
  /// In id, this message translates to:
  /// **'Silakan masuk untuk membuat kode QR'**
  String get qrLoginRequired;

  /// No description provided for @qrScanHint.
  ///
  /// In id, this message translates to:
  /// **'Pindai untuk mengunjungi profil saya'**
  String get qrScanHint;

  /// No description provided for @qrSaving.
  ///
  /// In id, this message translates to:
  /// **'Saving...'**
  String get qrSaving;

  /// No description provided for @qrSaveToGallery.
  ///
  /// In id, this message translates to:
  /// **'Simpan ke Galeri'**
  String get qrSaveToGallery;

  /// No description provided for @qrShare.
  ///
  /// In id, this message translates to:
  /// **'Bagikan'**
  String get qrShare;

  /// No description provided for @qrTipsTitle.
  ///
  /// In id, this message translates to:
  /// **'Tips'**
  String get qrTipsTitle;

  /// No description provided for @qrTipBusinessCard.
  ///
  /// In id, this message translates to:
  /// **'Cetak di kartu nama'**
  String get qrTipBusinessCard;

  /// No description provided for @qrTipBooth.
  ///
  /// In id, this message translates to:
  /// **'Tampilkan di stan atau kebun Anda'**
  String get qrTipBooth;

  /// No description provided for @qrTipSocialMedia.
  ///
  /// In id, this message translates to:
  /// **'Bagikan di media sosial'**
  String get qrTipSocialMedia;

  /// No description provided for @qrStoragePermissionRequired.
  ///
  /// In id, this message translates to:
  /// **'Izin penyimpanan diperlukan'**
  String get qrStoragePermissionRequired;

  /// No description provided for @qrSavedTo.
  ///
  /// In id, this message translates to:
  /// **'Kode QR disimpan ke {location}'**
  String qrSavedTo(String location);

  /// No description provided for @qrSaveFailed.
  ///
  /// In id, this message translates to:
  /// **'Gagal menyimpan. Coba lagi.'**
  String get qrSaveFailed;

  /// No description provided for @qrShareFailed.
  ///
  /// In id, this message translates to:
  /// **'Gagal membagikan kode QR'**
  String get qrShareFailed;

  /// No description provided for @qrShareText.
  ///
  /// In id, this message translates to:
  /// **'Kunjungi profil saya di HiShumi: {url}'**
  String qrShareText(String url);

  /// No description provided for @identityCameraAccessDenied.
  ///
  /// In id, this message translates to:
  /// **'Akses kamera ditolak. Izinkan akses kamera di pengaturan.'**
  String get identityCameraAccessDenied;

  /// No description provided for @identityCameraUnavailable.
  ///
  /// In id, this message translates to:
  /// **'Kamera tidak tersedia'**
  String get identityCameraUnavailable;

  /// No description provided for @identityCameraInitFailed.
  ///
  /// In id, this message translates to:
  /// **'Gagal menginisialisasi kamera: {error}'**
  String identityCameraInitFailed(String error);

  /// No description provided for @identityCameraCaptureFailed.
  ///
  /// In id, this message translates to:
  /// **'Gagal mengambil foto. Coba lagi.'**
  String get identityCameraCaptureFailed;

  /// No description provided for @identityFlashOffSemantic.
  ///
  /// In id, this message translates to:
  /// **'Matikan senter'**
  String get identityFlashOffSemantic;

  /// No description provided for @identityFlashOnSemantic.
  ///
  /// In id, this message translates to:
  /// **'Nyalakan senter'**
  String get identityFlashOnSemantic;

  /// No description provided for @ktpCameraInstruction.
  ///
  /// In id, this message translates to:
  /// **'Posisikan KTP di dalam frame'**
  String get ktpCameraInstruction;

  /// No description provided for @ktpCameraInstructionDetail.
  ///
  /// In id, this message translates to:
  /// **'Pastikan semua bagian KTP terlihat jelas'**
  String get ktpCameraInstructionDetail;

  /// No description provided for @selfieHoldKtp.
  ///
  /// In id, this message translates to:
  /// **'Pegang KTP'**
  String get selfieHoldKtp;

  /// No description provided for @selfieCameraInstruction.
  ///
  /// In id, this message translates to:
  /// **'Posisikan wajah di dalam lingkaran'**
  String get selfieCameraInstruction;

  /// No description provided for @selfieCameraInstructionDetail.
  ///
  /// In id, this message translates to:
  /// **'Pegang KTP di samping wajah Anda'**
  String get selfieCameraInstructionDetail;

  /// No description provided for @paymentWebviewTitle.
  ///
  /// In id, this message translates to:
  /// **'Pembayaran'**
  String get paymentWebviewTitle;

  /// No description provided for @paymentWebviewGuidance.
  ///
  /// In id, this message translates to:
  /// **'Aplikasi {label} akan dibuka untuk menyelesaikan pembayaran. Setelah selesai, kembali ke HiShumi.'**
  String paymentWebviewGuidance(String label);

  /// No description provided for @paymentWebviewGenericApp.
  ///
  /// In id, this message translates to:
  /// **'aplikasi pembayaran'**
  String get paymentWebviewGenericApp;

  /// No description provided for @paymentMethodPickerTitle.
  ///
  /// In id, this message translates to:
  /// **'Pilih Metode Pembayaran'**
  String get paymentMethodPickerTitle;

  /// No description provided for @profilePhotoChangeSemantic.
  ///
  /// In id, this message translates to:
  /// **'Ubah foto profil'**
  String get profilePhotoChangeSemantic;

  /// No description provided for @signingOut.
  ///
  /// In id, this message translates to:
  /// **'Keluar...'**
  String get signingOut;

  /// No description provided for @signOutFailed.
  ///
  /// In id, this message translates to:
  /// **'Gagal keluar. Coba lagi.'**
  String get signOutFailed;

  /// No description provided for @accountDeleteFailed.
  ///
  /// In id, this message translates to:
  /// **'Gagal menghapus akun. Coba lagi.'**
  String get accountDeleteFailed;

  /// No description provided for @savedItemsTitle.
  ///
  /// In id, this message translates to:
  /// **'Disimpan'**
  String get savedItemsTitle;

  /// No description provided for @savedItemDeleteTitle.
  ///
  /// In id, this message translates to:
  /// **'Hapus dari Tersimpan?'**
  String get savedItemDeleteTitle;

  /// No description provided for @savedItemDeleteBody.
  ///
  /// In id, this message translates to:
  /// **'Item ini akan dihapus dari daftar Tersimpan Anda.'**
  String get savedItemDeleteBody;

  /// No description provided for @savedItemUntitled.
  ///
  /// In id, this message translates to:
  /// **'Untitled'**
  String get savedItemUntitled;

  /// No description provided for @savedItemRemoveSemantic.
  ///
  /// In id, this message translates to:
  /// **'Hapus dari simpanan'**
  String get savedItemRemoveSemantic;

  /// No description provided for @searchResultsTitle.
  ///
  /// In id, this message translates to:
  /// **'Hasil Pencarian'**
  String get searchResultsTitle;

  /// No description provided for @searchPopularVarieties.
  ///
  /// In id, this message translates to:
  /// **'Varietas Koi Populer'**
  String get searchPopularVarieties;

  /// No description provided for @seeAllAction.
  ///
  /// In id, this message translates to:
  /// **'Lihat Semua'**
  String get seeAllAction;

  /// No description provided for @searchAuctionBadgeLive.
  ///
  /// In id, this message translates to:
  /// **'Live'**
  String get searchAuctionBadgeLive;

  /// No description provided for @searchAuctionBadgeSoon.
  ///
  /// In id, this message translates to:
  /// **'Soon'**
  String get searchAuctionBadgeSoon;

  /// No description provided for @searchAuctionBadgeEnded.
  ///
  /// In id, this message translates to:
  /// **'Ended'**
  String get searchAuctionBadgeEnded;

  /// No description provided for @searchAuctionBidPrice.
  ///
  /// In id, this message translates to:
  /// **'Bid {amount}'**
  String searchAuctionBidPrice(String amount);

  /// No description provided for @searchAuctionStartPrice.
  ///
  /// In id, this message translates to:
  /// **'Start {amount}'**
  String searchAuctionStartPrice(String amount);

  /// No description provided for @attachmentStatusActive.
  ///
  /// In id, this message translates to:
  /// **'Penawaran Aktif'**
  String get attachmentStatusActive;

  /// No description provided for @attachmentStatusUsed.
  ///
  /// In id, this message translates to:
  /// **'Sudah digunakan'**
  String get attachmentStatusUsed;

  /// No description provided for @attachmentStatusSuperseded.
  ///
  /// In id, this message translates to:
  /// **'Digantikan'**
  String get attachmentStatusSuperseded;

  /// No description provided for @attachmentStatusItemUnavailable.
  ///
  /// In id, this message translates to:
  /// **'Item tidak tersedia'**
  String get attachmentStatusItemUnavailable;

  /// No description provided for @attachmentStatusUnavailable.
  ///
  /// In id, this message translates to:
  /// **'Tidak Tersedia'**
  String get attachmentStatusUnavailable;

  /// No description provided for @attachmentStatusUnknown.
  ///
  /// In id, this message translates to:
  /// **'Status Tidak Diketahui'**
  String get attachmentStatusUnknown;

  /// No description provided for @attachmentUseShipping.
  ///
  /// In id, this message translates to:
  /// **'Gunakan Ongkir'**
  String get attachmentUseShipping;

  /// No description provided for @attachmentCourierLabel.
  ///
  /// In id, this message translates to:
  /// **'Kurir/Ekspedisi'**
  String get attachmentCourierLabel;

  /// No description provided for @attachmentComingSoonBody.
  ///
  /// In id, this message translates to:
  /// **'Segera hadir...'**
  String get attachmentComingSoonBody;

  /// No description provided for @attachmentLocationLabel.
  ///
  /// In id, this message translates to:
  /// **'Lampiran Lokasi'**
  String get attachmentLocationLabel;

  /// No description provided for @attachmentValidUntil.
  ///
  /// In id, this message translates to:
  /// **'Berlaku sampai {date}'**
  String attachmentValidUntil(String date);

  /// No description provided for @attachmentUnsupported.
  ///
  /// In id, this message translates to:
  /// **'Lampiran tidak didukung: {type}'**
  String attachmentUnsupported(String type);

  /// No description provided for @commerceRestrictionTitle.
  ///
  /// In id, this message translates to:
  /// **'Aktivitas Commerce Dibatasi'**
  String get commerceRestrictionTitle;

  /// No description provided for @commerceRestrictionBodyActive.
  ///
  /// In id, this message translates to:
  /// **'Anda tidak dapat membuat For Sale, memasang bid, atau melakukan checkout selama pembatasan aktif.'**
  String get commerceRestrictionBodyActive;

  /// No description provided for @commerceRestrictionBodyUntil.
  ///
  /// In id, this message translates to:
  /// **'Anda tidak dapat membuat For Sale, memasang bid, atau melakukan checkout sampai {date}.'**
  String commerceRestrictionBodyUntil(String date);

  /// No description provided for @commerceRestrictionSupportHint.
  ///
  /// In id, this message translates to:
  /// **'Hubungi dukungan jika Anda merasa ini keliru.'**
  String get commerceRestrictionSupportHint;

  /// No description provided for @backTooltip.
  ///
  /// In id, this message translates to:
  /// **'Kembali'**
  String get backTooltip;

  /// No description provided for @bottomSheetCancel.
  ///
  /// In id, this message translates to:
  /// **'Batal'**
  String get bottomSheetCancel;

  /// No description provided for @bottomSheetSave.
  ///
  /// In id, this message translates to:
  /// **'Simpan'**
  String get bottomSheetSave;

  /// No description provided for @bottomSheetSearchHint.
  ///
  /// In id, this message translates to:
  /// **'Search...'**
  String get bottomSheetSearchHint;

  /// No description provided for @bottomSheetNoItems.
  ///
  /// In id, this message translates to:
  /// **'Tidak ada item ditemukan'**
  String get bottomSheetNoItems;

  /// No description provided for @imageErrorLabel.
  ///
  /// In id, this message translates to:
  /// **'Kesalahan Gambar'**
  String get imageErrorLabel;

  /// No description provided for @commerceRestrictionActionCheckout.
  ///
  /// In id, this message translates to:
  /// **'melakukan checkout'**
  String get commerceRestrictionActionCheckout;

  /// No description provided for @savedItemRemoveFailed.
  ///
  /// In id, this message translates to:
  /// **'Gagal menghapus dari disimpan'**
  String get savedItemRemoveFailed;

  /// No description provided for @savedItemSaveFailed.
  ///
  /// In id, this message translates to:
  /// **'Gagal menyimpan item'**
  String get savedItemSaveFailed;

  /// No description provided for @commerceLoading.
  ///
  /// In id, this message translates to:
  /// **'Memuat...'**
  String get commerceLoading;

  /// No description provided for @securityDeactivateAccountSubtitle.
  ///
  /// In id, this message translates to:
  /// **'Nonaktifkan atau hapus akun Anda'**
  String get securityDeactivateAccountSubtitle;

  /// No description provided for @drawerSignIn.
  ///
  /// In id, this message translates to:
  /// **'Masuk'**
  String get drawerSignIn;

  /// No description provided for @drawerSignUp.
  ///
  /// In id, this message translates to:
  /// **'Daftar'**
  String get drawerSignUp;

  /// No description provided for @drawerSignOut.
  ///
  /// In id, this message translates to:
  /// **'Keluar'**
  String get drawerSignOut;

  /// No description provided for @drawerSellerDashboard.
  ///
  /// In id, this message translates to:
  /// **'Dasbor Seller'**
  String get drawerSellerDashboard;

  /// No description provided for @searchTabAll.
  ///
  /// In id, this message translates to:
  /// **'Semua'**
  String get searchTabAll;

  /// Search results tab for products listed for sale
  ///
  /// In id, this message translates to:
  /// **'Dijual'**
  String get searchTabForSale;

  /// No description provided for @searchTabAuctions.
  ///
  /// In id, this message translates to:
  /// **'Lelang'**
  String get searchTabAuctions;

  /// No description provided for @searchTabUser.
  ///
  /// In id, this message translates to:
  /// **'Pengguna'**
  String get searchTabUser;

  /// No description provided for @searchTabPost.
  ///
  /// In id, this message translates to:
  /// **'Postingan'**
  String get searchTabPost;

  /// No description provided for @searchTooBroadTitle.
  ///
  /// In id, this message translates to:
  /// **'Pencarian terlalu luas'**
  String get searchTooBroadTitle;

  /// No description provided for @searchQueryTooShort.
  ///
  /// In id, this message translates to:
  /// **'Ketik minimal 2 karakter untuk mencari.'**
  String get searchQueryTooShort;

  /// No description provided for @searchTooBroadBody.
  ///
  /// In id, this message translates to:
  /// **'Pencarian ini cocok dengan terlalu banyak hasil. Coba gunakan kata kunci yang lebih spesifik.'**
  String get searchTooBroadBody;

  /// No description provided for @postAddAction.
  ///
  /// In id, this message translates to:
  /// **'Tambah'**
  String get postAddAction;

  /// No description provided for @postComposerHint.
  ///
  /// In id, this message translates to:
  /// **'Apa yang Anda pikirkan?\n\nBagikan cerita dan tips koi Anda... Gunakan @ untuk menyebut pengguna!'**
  String get postComposerHint;

  /// No description provided for @mediaTypeVideo.
  ///
  /// In id, this message translates to:
  /// **'Video'**
  String get mediaTypeVideo;

  /// No description provided for @emailLabel.
  ///
  /// In id, this message translates to:
  /// **'Email'**
  String get emailLabel;

  /// No description provided for @themeFollowSystemHint.
  ///
  /// In id, this message translates to:
  /// **'Ikuti pengaturan sistem'**
  String get themeFollowSystemHint;

  /// No description provided for @marketplaceTabAuction.
  ///
  /// In id, this message translates to:
  /// **'Auction'**
  String get marketplaceTabAuction;

  /// No description provided for @shippingHonestySellerManaged.
  ///
  /// In id, this message translates to:
  /// **'Pengiriman dikelola langsung oleh penjual.'**
  String get shippingHonestySellerManaged;

  /// No description provided for @commerceRestrictionSnackbar.
  ///
  /// In id, this message translates to:
  /// **'Aktivitas commerce Anda saat ini dibatasi. Tidak dapat {action}. Hubungi dukungan untuk informasi lebih lanjut.'**
  String commerceRestrictionSnackbar(String action);

  /// No description provided for @themeChangedTo.
  ///
  /// In id, this message translates to:
  /// **'Tema diubah ke {name}'**
  String themeChangedTo(String name);

  /// No description provided for @sellerWithdrawRequestFailed.
  ///
  /// In id, this message translates to:
  /// **'Gagal mengajukan penarikan. Coba lagi.'**
  String get sellerWithdrawRequestFailed;

  /// No description provided for @sellerWithdrawInvalidAmount.
  ///
  /// In id, this message translates to:
  /// **'Jumlah penarikan tidak valid.'**
  String get sellerWithdrawInvalidAmount;

  /// No description provided for @sellerWithdrawInsufficientBalance.
  ///
  /// In id, this message translates to:
  /// **'Saldo tersedia tidak mencukupi.'**
  String get sellerWithdrawInsufficientBalance;

  /// No description provided for @sellerWithdrawNotVerified.
  ///
  /// In id, this message translates to:
  /// **'Anda harus terverifikasi untuk menarik dana.'**
  String get sellerWithdrawNotVerified;

  /// No description provided for @sellerWithdrawBankNotReviewed.
  ///
  /// In id, this message translates to:
  /// **'Rekening bank Anda belum ditinjau admin. Hubungi admin atau gunakan rekening yang sudah terdaftar.'**
  String get sellerWithdrawBankNotReviewed;

  /// No description provided for @sellerWithdrawBankMissing.
  ///
  /// In id, this message translates to:
  /// **'Tambahkan rekening bank utama terlebih dahulu.'**
  String get sellerWithdrawBankMissing;

  /// No description provided for @blockActionLoginRequired.
  ///
  /// In id, this message translates to:
  /// **'Anda harus login untuk memblokir user'**
  String get blockActionLoginRequired;

  /// No description provided for @blockActionUnblockLoginRequired.
  ///
  /// In id, this message translates to:
  /// **'Anda harus login'**
  String get blockActionUnblockLoginRequired;

  /// No description provided for @blockActionCannotBlockSelf.
  ///
  /// In id, this message translates to:
  /// **'Tidak bisa memblokir diri sendiri'**
  String get blockActionCannotBlockSelf;

  /// No description provided for @paymentInitiationCooldown.
  ///
  /// In id, this message translates to:
  /// **'Mohon tunggu {seconds} detik sebelum mencoba lagi'**
  String paymentInitiationCooldown(int seconds);

  /// No description provided for @paymentInitiationOrderIdRequired.
  ///
  /// In id, this message translates to:
  /// **'ID Pesanan wajib diisi'**
  String get paymentInitiationOrderIdRequired;

  /// No description provided for @paymentInitiationPaymentMethodRequired.
  ///
  /// In id, this message translates to:
  /// **'Metode pembayaran belum dipilih'**
  String get paymentInitiationPaymentMethodRequired;

  /// No description provided for @paymentInitiationWindowClosed.
  ///
  /// In id, this message translates to:
  /// **'Batas waktu pembayaran pesanan ini telah berakhir. Silakan buat pesanan baru.'**
  String get paymentInitiationWindowClosed;

  /// No description provided for @paymentInitiationInvalidStatus.
  ///
  /// In id, this message translates to:
  /// **'Pembayaran tidak bisa diproses pada status saat ini. Silakan muat ulang status pembayaran.'**
  String get paymentInitiationInvalidStatus;

  /// No description provided for @paymentInitiationReferenceRequired.
  ///
  /// In id, this message translates to:
  /// **'Referensi pembayaran wajib diisi. Silakan muat ulang pesanan.'**
  String get paymentInitiationReferenceRequired;

  /// No description provided for @paymentInitiationTransportFailure.
  ///
  /// In id, this message translates to:
  /// **'Koneksi bermasalah. Periksa koneksi internet Anda lalu coba lagi.'**
  String get paymentInitiationTransportFailure;

  /// No description provided for @paymentInitiationUnknown.
  ///
  /// In id, this message translates to:
  /// **'Terjadi kesalahan. Silakan coba lagi.'**
  String get paymentInitiationUnknown;

  /// No description provided for @discussionBodyEmpty.
  ///
  /// In id, this message translates to:
  /// **'Komentar tidak boleh kosong'**
  String get discussionBodyEmpty;

  /// No description provided for @discussionBodyTooLong.
  ///
  /// In id, this message translates to:
  /// **'Komentar terlalu panjang'**
  String get discussionBodyTooLong;

  /// No description provided for @discussionNothingToRetry.
  ///
  /// In id, this message translates to:
  /// **'Tidak ada komentar untuk dikirim ulang'**
  String get discussionNothingToRetry;

  /// No description provided for @reportUnsupportedType.
  ///
  /// In id, this message translates to:
  /// **'Fitur laporan ini belum tersedia.'**
  String get reportUnsupportedType;

  /// No description provided for @reportLoginRequired.
  ///
  /// In id, this message translates to:
  /// **'Anda harus login untuk melaporkan'**
  String get reportLoginRequired;

  /// No description provided for @routerPageNotFoundTitle.
  ///
  /// In id, this message translates to:
  /// **'Halaman Tidak Ditemukan'**
  String get routerPageNotFoundTitle;

  /// No description provided for @routerPageNotFoundBody.
  ///
  /// In id, this message translates to:
  /// **'Halaman \"{path}\" tidak dapat ditemukan.'**
  String routerPageNotFoundBody(String path);

  /// No description provided for @routerFullUri.
  ///
  /// In id, this message translates to:
  /// **'URI lengkap: {uri}'**
  String routerFullUri(String uri);

  /// No description provided for @routerGoHomeAction.
  ///
  /// In id, this message translates to:
  /// **'Kembali ke Beranda'**
  String get routerGoHomeAction;

  /// No description provided for @routerGoBackAction.
  ///
  /// In id, this message translates to:
  /// **'Kembali'**
  String get routerGoBackAction;

  /// No description provided for @validationEmailRequired.
  ///
  /// In id, this message translates to:
  /// **'Email wajib diisi'**
  String get validationEmailRequired;

  /// No description provided for @validationEmailInvalid.
  ///
  /// In id, this message translates to:
  /// **'Format email tidak valid'**
  String get validationEmailInvalid;

  /// No description provided for @validationPasswordRequired.
  ///
  /// In id, this message translates to:
  /// **'Kata sandi tidak boleh kosong'**
  String get validationPasswordRequired;

  /// No description provided for @validationPasswordTooShort.
  ///
  /// In id, this message translates to:
  /// **'Kata sandi minimal {min} karakter'**
  String validationPasswordTooShort(int min);

  /// No description provided for @validationPasswordUppercase.
  ///
  /// In id, this message translates to:
  /// **'Kata sandi harus mengandung setidaknya satu huruf besar'**
  String get validationPasswordUppercase;

  /// No description provided for @validationPasswordLowercase.
  ///
  /// In id, this message translates to:
  /// **'Kata sandi harus mengandung setidaknya satu huruf kecil'**
  String get validationPasswordLowercase;

  /// No description provided for @validationPasswordDigit.
  ///
  /// In id, this message translates to:
  /// **'Kata sandi harus mengandung setidaknya satu angka'**
  String get validationPasswordDigit;

  /// No description provided for @validationPasswordConfirm.
  ///
  /// In id, this message translates to:
  /// **'Silakan konfirmasi kata sandi Anda'**
  String get validationPasswordConfirm;

  /// No description provided for @validationPasswordMismatch.
  ///
  /// In id, this message translates to:
  /// **'Kata sandi tidak cocok'**
  String get validationPasswordMismatch;

  /// No description provided for @validationPhoneRequired.
  ///
  /// In id, this message translates to:
  /// **'Nomor telepon wajib diisi'**
  String get validationPhoneRequired;

  /// No description provided for @validationPhoneInvalid.
  ///
  /// In id, this message translates to:
  /// **'Format nomor telepon tidak valid'**
  String get validationPhoneInvalid;

  /// No description provided for @apiFailureUnknown.
  ///
  /// In id, this message translates to:
  /// **'Terjadi kesalahan. Silakan coba lagi.'**
  String get apiFailureUnknown;

  /// No description provided for @apiFailureNoResponse.
  ///
  /// In id, this message translates to:
  /// **'Tidak ada respons dari server.'**
  String get apiFailureNoResponse;

  /// No description provided for @apiFailureEmptyResponse.
  ///
  /// In id, this message translates to:
  /// **'Server tidak mengirim data yang dibutuhkan.'**
  String get apiFailureEmptyResponse;

  /// No description provided for @apiFailureInvalidResponse.
  ///
  /// In id, this message translates to:
  /// **'Respons server tidak valid.'**
  String get apiFailureInvalidResponse;

  /// No description provided for @apiFailureUnexpected.
  ///
  /// In id, this message translates to:
  /// **'Terjadi kesalahan tak terduga.'**
  String get apiFailureUnexpected;

  /// No description provided for @apiFailureTimeout.
  ///
  /// In id, this message translates to:
  /// **'Koneksi ke server habis waktu. Silakan coba lagi.'**
  String get apiFailureTimeout;

  /// No description provided for @apiFailureCancelled.
  ///
  /// In id, this message translates to:
  /// **'Permintaan dibatalkan.'**
  String get apiFailureCancelled;

  /// No description provided for @apiFailureNetwork.
  ///
  /// In id, this message translates to:
  /// **'Kesalahan jaringan. Periksa koneksi Anda.'**
  String get apiFailureNetwork;

  /// No description provided for @apiFailureBackendUnreachable.
  ///
  /// In id, this message translates to:
  /// **'Tidak dapat menjangkau server HiShumi. Periksa koneksi Anda.'**
  String get apiFailureBackendUnreachable;

  /// No description provided for @apiFailureSsl.
  ///
  /// In id, this message translates to:
  /// **'Kesalahan sertifikat SSL. Silakan coba lagi nanti.'**
  String get apiFailureSsl;

  /// No description provided for @apiFailureValidation.
  ///
  /// In id, this message translates to:
  /// **'Data yang dikirim tidak valid.'**
  String get apiFailureValidation;

  /// No description provided for @apiFailureUnauthorized.
  ///
  /// In id, this message translates to:
  /// **'Sesi Anda telah berakhir. Silakan masuk kembali.'**
  String get apiFailureUnauthorized;

  /// No description provided for @apiFailureForbidden.
  ///
  /// In id, this message translates to:
  /// **'Anda tidak memiliki izin untuk tindakan ini.'**
  String get apiFailureForbidden;

  /// No description provided for @apiFailureNotFound.
  ///
  /// In id, this message translates to:
  /// **'Data tidak ditemukan.'**
  String get apiFailureNotFound;

  /// No description provided for @apiFailureConflict.
  ///
  /// In id, this message translates to:
  /// **'Data telah berubah. Muat ulang lalu coba lagi.'**
  String get apiFailureConflict;

  /// No description provided for @apiFailureServer.
  ///
  /// In id, this message translates to:
  /// **'Server sedang bermasalah. Silakan coba lagi.'**
  String get apiFailureServer;

  /// No description provided for @apiFailureRateLimited.
  ///
  /// In id, this message translates to:
  /// **'Terlalu banyak permintaan. Coba lagi nanti.'**
  String get apiFailureRateLimited;

  /// No description provided for @shareFailureUnknown.
  ///
  /// In id, this message translates to:
  /// **'Terjadi kesalahan saat membagikan. Silakan coba lagi.'**
  String get shareFailureUnknown;

  /// No description provided for @shareFailureGeneric.
  ///
  /// In id, this message translates to:
  /// **'Gagal membagikan. Silakan coba lagi.'**
  String get shareFailureGeneric;

  /// No description provided for @shareFailureWhatsAppNotInstalled.
  ///
  /// In id, this message translates to:
  /// **'WhatsApp tidak terpasang di perangkat ini.'**
  String get shareFailureWhatsAppNotInstalled;

  /// No description provided for @shareFailureInstagramUnavailable.
  ///
  /// In id, this message translates to:
  /// **'Berbagi ke Instagram Story belum tersedia.'**
  String get shareFailureInstagramUnavailable;

  /// No description provided for @shareFailureImageRequired.
  ///
  /// In id, this message translates to:
  /// **'Gambar diperlukan untuk berbagi ke Instagram.'**
  String get shareFailureImageRequired;

  /// No description provided for @shareFailureCaptionEmpty.
  ///
  /// In id, this message translates to:
  /// **'Keterangan tidak boleh kosong.'**
  String get shareFailureCaptionEmpty;

  /// No description provided for @shareFailureCaptionTooLong.
  ///
  /// In id, this message translates to:
  /// **'Keterangan terlalu panjang (maksimal 5000 karakter).'**
  String get shareFailureCaptionTooLong;

  /// No description provided for @shareFailurePostIdMissing.
  ///
  /// In id, this message translates to:
  /// **'Gagal membuat postingan. Silakan coba lagi.'**
  String get shareFailurePostIdMissing;

  /// No description provided for @shareFailureInvalidTarget.
  ///
  /// In id, this message translates to:
  /// **'Target berbagi tidak valid.'**
  String get shareFailureInvalidTarget;

  /// No description provided for @shareFailureInternalDestination.
  ///
  /// In id, this message translates to:
  /// **'Gunakan metode berbagi internal untuk tujuan ini.'**
  String get shareFailureInternalDestination;

  /// No description provided for @supportFailureUnknown.
  ///
  /// In id, this message translates to:
  /// **'Terjadi kesalahan. Silakan coba lagi.'**
  String get supportFailureUnknown;

  /// No description provided for @supportFailureCreateFailed.
  ///
  /// In id, this message translates to:
  /// **'Gagal membuat tiket dukungan. Silakan coba lagi.'**
  String get supportFailureCreateFailed;

  /// No description provided for @supportFailureEmptyMessage.
  ///
  /// In id, this message translates to:
  /// **'Pesan tidak boleh kosong.'**
  String get supportFailureEmptyMessage;

  /// No description provided for @supportFailureTicketNotFound.
  ///
  /// In id, this message translates to:
  /// **'Tiket dukungan tidak ditemukan.'**
  String get supportFailureTicketNotFound;

  /// No description provided for @supportFailureRequestFailed.
  ///
  /// In id, this message translates to:
  /// **'Permintaan gagal. Silakan coba lagi.'**
  String get supportFailureRequestFailed;

  /// No description provided for @chatInvalidConversationId.
  ///
  /// In id, this message translates to:
  /// **'ID percakapan tidak valid.'**
  String get chatInvalidConversationId;

  /// No description provided for @chatInvalidUserId.
  ///
  /// In id, this message translates to:
  /// **'ID pengguna tidak valid.'**
  String get chatInvalidUserId;
}

class _AppLocalizationsDelegate
    extends LocalizationsDelegate<AppLocalizations> {
  const _AppLocalizationsDelegate();

  @override
  Future<AppLocalizations> load(Locale locale) {
    return SynchronousFuture<AppLocalizations>(lookupAppLocalizations(locale));
  }

  @override
  bool isSupported(Locale locale) =>
      <String>['en', 'id'].contains(locale.languageCode);

  @override
  bool shouldReload(_AppLocalizationsDelegate old) => false;
}

AppLocalizations lookupAppLocalizations(Locale locale) {
  // Lookup logic when only language code is specified.
  switch (locale.languageCode) {
    case 'en':
      return AppLocalizationsEn();
    case 'id':
      return AppLocalizationsId();
  }

  throw FlutterError(
    'AppLocalizations.delegate failed to load unsupported locale "$locale". This is likely '
    'an issue with the localizations generation tool. Please file an issue '
    'on GitHub with a reproducible sample app and the gen-l10n configuration '
    'that was used.',
  );
}
