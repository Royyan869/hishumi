import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:hishumi/core/core.dart';
import 'package:hishumi/domains/user/profile/data/services/phone_verification_service.dart';
import 'package:hishumi/domains/user/profile/presentation/providers/phone_verification_provider.dart';
import 'package:hishumi/domains/user/profile/presentation/screens/personal_information_screen.dart';
import 'package:hishumi/generated/app_localizations.dart';

class _SaveFirstAuthController extends AuthController {
  _SaveFirstAuthController({required this.storedPhone, this.verified = false});

  final String? storedPhone;
  final bool verified;

  @override
  AuthState build() => AuthState.authenticated(
    AuthUser(
      id: 'user-save-first',
      createdAt: DateTime.utc(2026, 1, 1),
      updatedAt: DateTime.utc(2026, 1, 1),
      email: 'user@example.com',
      username: 'user1',
      isEmailVerified: true,
      phoneNumber: storedPhone,
      isPhoneVerified: verified,
      roles: const [UserRole.user],
      provider: AuthProvider.email,
    ),
    emailVerified: true,
  );
}

class _RecordingPhoneVerificationService implements PhoneVerificationService {
  int sendCalls = 0;

  @override
  String formatPhoneNumber(String phoneNumber) {
    final cleaned = phoneNumber.replaceAll(RegExp(r'[\s-]'), '').trim();
    if (cleaned.startsWith('+62')) return cleaned;
    if (cleaned.startsWith('62')) return '+$cleaned';
    if (cleaned.startsWith('0')) return '+62${cleaned.substring(1)}';
    return cleaned;
  }

  @override
  bool isValidPhoneNumber(String phoneNumber) => true;

  @override
  bool isTestPhoneNumber(String phoneNumber) => false;

  @override
  Future<void> sendOTP({
    required String phoneNumber,
    Function(String verificationId)? onCodeSent,
    Function(String error)? onVerificationFailed,
    Function()? onVerificationCompleted,
    int? resendToken,
  }) async {
    sendCalls++;
    // Deliberately no callback: the gate test only proves whether the dialog
    // was opened and Firebase send was requested.
  }

  @override
  Future<bool> verifyOTP(String otp) async => false;

  @override
  Future<String?> confirmBackendVerification() async => null;

  @override
  void clearSession() {}

  @override
  dynamic noSuchMethod(Invocation invocation) => super.noSuchMethod(invocation);
}

Future<_RecordingPhoneVerificationService> _pumpScreen(
  WidgetTester tester, {
  required String? storedPhone,
  bool verified = false,
}) async {
  final service = _RecordingPhoneVerificationService();
  await tester.pumpWidget(
    ProviderScope(
      overrides: [
        authControllerProvider.overrideWith(
          () => _SaveFirstAuthController(
            storedPhone: storedPhone,
            verified: verified,
          ),
        ),
        phoneVerificationServiceProvider.overrideWithValue(service),
      ],
      child: MaterialApp(
        theme: AppTheme.lightTheme,
        localizationsDelegates: AppLocalizations.localizationsDelegates,
        supportedLocales: AppLocalizations.supportedLocales,
        locale: const Locale('id'),
        home: const PersonalInformationScreen(),
      ),
    ),
  );
  await tester.pump();
  return service;
}

Future<void> _tapVerify(WidgetTester tester) async {
  final verify = find.text('Verifikasi');
  await tester.ensureVisible(verify);
  await tester.tap(verify);
  await tester.pump();
}

void main() {
  testWidgets('different number is blocked before any OTP request', (
    tester,
  ) async {
    final service = await _pumpScreen(tester, storedPhone: '+6281234567890');

    await tester.enterText(find.byType(TextFormField).first, '0812987654321');
    await tester.pump();
    await _tapVerify(tester);

    expect(
      find.text('Simpan nomor terlebih dahulu sebelum melakukan verifikasi.'),
      findsOneWidget,
    );
    expect(find.text('Verifikasi Nomor Telepon'), findsNothing);
    expect(service.sendCalls, 0);
  });

  testWidgets('number not saved yet is blocked before any OTP request', (
    tester,
  ) async {
    final service = await _pumpScreen(tester, storedPhone: null);

    await tester.enterText(find.byType(TextFormField).first, '081234567890');
    await tester.pump();
    await _tapVerify(tester);

    expect(
      find.text('Simpan nomor terlebih dahulu sebelum melakukan verifikasi.'),
      findsOneWidget,
    );
    expect(find.text('Verifikasi Nomor Telepon'), findsNothing);
    expect(service.sendCalls, 0);
  });

  testWidgets('empty number is blocked before any OTP request', (tester) async {
    final service = await _pumpScreen(tester, storedPhone: '+6281234567890');

    await tester.enterText(find.byType(TextFormField).first, '');
    await tester.pump();
    await _tapVerify(tester);

    expect(find.text('Nomor telepon wajib diisi'), findsOneWidget);
    expect(find.text('Verifikasi Nomor Telepon'), findsNothing);
    expect(service.sendCalls, 0);
  });

  testWidgets('canonically identical stored number opens OTP', (tester) async {
    final service = await _pumpScreen(tester, storedPhone: '+6281234567890');

    await tester.enterText(find.byType(TextFormField).first, '081234567890');
    await tester.pump();
    await _tapVerify(tester);
    await tester.pump();

    expect(find.text('Verifikasi Nomor Telepon'), findsOneWidget);
    expect(service.sendCalls, 1);
  });

  testWidgets('gate reads the latest edited value on every tap', (
    tester,
  ) async {
    final service = await _pumpScreen(tester, storedPhone: '+6281234567890');

    await tester.enterText(find.byType(TextFormField).first, '0812987654321');
    await tester.pump();
    await _tapVerify(tester);
    expect(service.sendCalls, 0);
    expect(find.text('Verifikasi Nomor Telepon'), findsNothing);

    // Correct the field to the stored number; the same screen must now allow
    // the dialog without using any cached "previous" value.
    await tester.enterText(find.byType(TextFormField).first, '081234567890');
    await tester.pump();
    await _tapVerify(tester);
    await tester.pump();

    expect(find.text('Verifikasi Nomor Telepon'), findsOneWidget);
    expect(service.sendCalls, 1);
  });
}
