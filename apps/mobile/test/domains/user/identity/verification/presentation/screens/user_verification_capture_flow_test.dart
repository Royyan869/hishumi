// IDENTITY VERIFICATION — CAPTURE FLOW CONTRACT (order + geometry + wiring).
//
// The screen is rendered for real (fake auth + fake verification notifier), so
// order/ratio/centring assertions come from the built tree. Camera wiring and
// guide geometry are locked as a SOURCE contract because the camera screens
// acquire a platform camera and cannot be pumped in a widget test.
//
// What this file protects:
//   * photos (KTP → selfie) come BEFORE name/NIK, CTA stays last;
//   * the submit gate still requires name + NIK + BOTH photos;
//   * KTP frame = 85.6/53.98 landscape, selfie frame = 3/4 portrait bounded at
//     320 and centred — never one shared geometry;
//   * placeholder sits at the exact centre of the frame it belongs to;
//   * the captured thumbnail never crops the uploaded bytes (`BoxFit.contain`)
//     and does not resize the frame;
//   * selfie opens `SelfieCameraScreen` (front camera/portrait), KTP opens
//     `KtpCameraScreen` (back camera/landscape guide);
//   * both guides read the ONE capture-geometry authority, the preview is not
//     stretched by a tight box, and no crop/resize/rotate was introduced;
//   * iOS declares the camera usage string + permission_handler macro.
import 'dart:convert';
import 'dart:io';

import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:hishumi/core/core.dart';
import 'package:hishumi/core/media/identity_capture_spec.dart';
import 'package:hishumi/domains/user/identity/authentication/domain/entities/account_status.dart';
import 'package:hishumi/domains/user/identity/authentication/domain/entities/seller_tier.dart';
import 'package:hishumi/domains/user/identity/verification/domain/entities/user_verification_status.dart';
import 'package:hishumi/domains/user/identity/verification/presentation/providers/user_verification_provider.dart';
import 'package:hishumi/domains/user/identity/verification/presentation/widgets/identity_capture_frame.dart';
import 'package:hishumi/domains/user/identity/verification/presentation/screens/user_verification_screen.dart';
import 'package:hishumi/generated/app_localizations.dart';
import 'package:hishumi/shared/governance/content_lifecycle.dart';
import 'package:hishumi/shared/widgets/app_text_field.dart';

const String _ctaLabel = 'Ajukan Verifikasi';

/// The two canonical ratios the frame/guide must both derive from.
const double _ktpRatio = 85.6 / 53.98;
const double _selfieRatio = 3 / 4;

/// 1x1 PNG — a real decodable image so `Image.file` never reports an error.
const String _onePixelPng =
    'iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAQAAAC1HAwCAAAAC0lEQVR42mNkYAAAAAYAA'
    'jCB0C8AAAAASUVORK5CYII=';

class _FakeAuthController extends AuthController {
  _FakeAuthController(this._state);

  final AuthState _state;

  @override
  AuthState build() => _state;
}

AuthUser _authUser() {
  final now = DateTime.utc(2026, 1, 1);
  return AuthUser(
    id: 'user-1',
    createdAt: now,
    updatedAt: now,
    email: 'user@example.com',
    username: 'user',
    bio: 'Bio',
    phoneNumber: null,
    isEmailVerified: true,
    accountStatus: AccountStatus.active,
    roles: const [UserRole.user],
    provider: AuthProvider.email,
    hasSellerProfile: false,
    sellerSubscriptionStatus: 'none',
    hasMarketAuthority: false,
    sellerTier: SellerTier.sellerBasic,
    lifecycle: ContentLifecycle.active,
  );
}

class _FakeVerificationNotifier extends UserVerificationNotifier {
  @override
  UserVerificationState build() => const UserVerificationState.success(
    status: UserVerificationStatus.notSubmitted,
  );

  @override
  Future<void> loadStatus({bool force = false}) async {}
}

Widget _app() => ProviderScope(
  overrides: [
    authControllerProvider.overrideWith(
      () => _FakeAuthController(
        AuthState.authenticated(_authUser(), emailVerified: true),
      ),
    ),
    userVerificationNotifierProvider.overrideWith(
      () => _FakeVerificationNotifier(),
    ),
  ],
  child: MaterialApp(
    theme: AppTheme.lightTheme,
    localizationsDelegates: AppLocalizations.localizationsDelegates,
    supportedLocales: AppLocalizations.supportedLocales,
    locale: const Locale('id'),
    home: const UserVerificationScreen(),
  ),
);

Future<void> _pumpScreen(WidgetTester tester) async {
  await tester.pumpWidget(_app());
  await tester.pumpAndSettle();
}

Finder _frame(IdentityCaptureKind kind) =>
    find.byKey(IdentityCaptureFrame.frameKey(kind));

Finder _placeholder(IdentityCaptureKind kind) =>
    find.byKey(IdentityCaptureFrame.placeholderKey(kind));

/// Body of one method, bounded by the next method declaration.
String _methodBody(String source, String signature) {
  final int start = source.indexOf(signature);
  expect(start, greaterThanOrEqualTo(0), reason: '$signature not found');
  final int next = source.indexOf('\n  Future<', start + signature.length);
  return source.substring(start, next == -1 ? source.length : next);
}

void main() {
  group('page order', () {
    testWidgets('KTP → selfie → nama/NIK → CTA', (tester) async {
      await _pumpScreen(tester);

      final Rect ktp = tester.getRect(_frame(IdentityCaptureKind.ktp));
      final Rect selfie = tester.getRect(_frame(IdentityCaptureKind.selfie));

      final Finder fields = find.byType(AppTextField);
      expect(fields, findsNWidgets(2), reason: 'name + NIK fields expected');
      final Rect name = tester.getRect(fields.at(0));
      final Rect nik = tester.getRect(fields.at(1));
      final Rect cta = tester.getRect(
        find.widgetWithText(ElevatedButton, _ctaLabel),
      );

      expect(
        ktp.bottom,
        lessThanOrEqualTo(selfie.top),
        reason: 'KTP photo must come first, selfie below it',
      );
      expect(
        selfie.bottom,
        lessThanOrEqualTo(name.top),
        reason: 'photos must come BEFORE the name field',
      );
      expect(
        name.bottom,
        lessThanOrEqualTo(nik.top),
        reason: 'name stays above NIK',
      );
      expect(
        cta.top,
        greaterThanOrEqualTo(nik.bottom),
        reason: 'the submit CTA stays the last section',
      );
    });

    testWidgets('CTA stays disabled until name + NIK AND both photos exist', (
      tester,
    ) async {
      await _pumpScreen(tester);

      ElevatedButton cta() => tester.widget<ElevatedButton>(
        find.widgetWithText(ElevatedButton, _ctaLabel),
      );

      expect(cta().onPressed, isNull, reason: 'empty form cannot submit');

      final Finder fields = find.byType(AppTextField);
      await tester.enterText(fields.at(0), 'Budi Santoso');
      await tester.enterText(fields.at(1), '3201012345670001');
      await tester.pump();

      expect(
        cta().onPressed,
        isNull,
        reason:
            'name + NIK alone must not submit: both photos are still required '
            'even though the fields now sit BELOW the photo steps',
      );
    });
  });

  group('capture geometry', () {
    testWidgets('KTP is landscape-document, selfie is portrait-face', (
      tester,
    ) async {
      await _pumpScreen(tester);

      final Size ktp = tester.getSize(_frame(IdentityCaptureKind.ktp));
      final Size selfie = tester.getSize(_frame(IdentityCaptureKind.selfie));

      expect(ktp.aspectRatio, closeTo(_ktpRatio, 0.01));
      expect(ktp.width, greaterThan(ktp.height));
      expect(selfie.aspectRatio, closeTo(_selfieRatio, 0.01));
      expect(selfie.height, greaterThan(selfie.width));
      expect(
        ktp.aspectRatio,
        isNot(closeTo(selfie.aspectRatio, 0.01)),
        reason: 'one shared aspect ratio for both photos is the defect',
      );
      expect(
        IdentityCaptureSpec.ktp.aspectRatio,
        isNot(IdentityCaptureSpec.selfie.aspectRatio),
      );
    });

    testWidgets('placeholder sits at the exact centre of its frame', (
      tester,
    ) async {
      await _pumpScreen(tester);

      for (final IdentityCaptureKind kind in IdentityCaptureKind.values) {
        final Rect frame = tester.getRect(_frame(kind));
        final Rect placeholder = tester.getRect(_placeholder(kind));
        expect(placeholder.center.dx, closeTo(frame.center.dx, 0.01));
        expect(placeholder.center.dy, closeTo(frame.center.dy, 0.01));
      }
    });

    testWidgets('selfie frame is horizontally centred in the content column', (
      tester,
    ) async {
      await _pumpScreen(tester);

      final Rect selfie = tester.getRect(_frame(IdentityCaptureKind.selfie));
      final Rect surface = tester.getRect(find.byType(Scaffold));
      expect(selfie.center.dx, closeTo(surface.center.dx, 0.01));
    });

    testWidgets('320 dp and 390 dp: no overflow and the ratios hold', (
      tester,
    ) async {
      addTearDown(tester.view.reset);

      for (final double width in <double>[320, 390]) {
        tester.view.devicePixelRatio = 1.0;
        tester.view.physicalSize = Size(width, 900);

        await _pumpScreen(tester);

        expect(
          tester.takeException(),
          isNull,
          reason: 'layout overflowed at $width dp',
        );

        final Rect ktp = tester.getRect(_frame(IdentityCaptureKind.ktp));
        final Rect selfie = tester.getRect(_frame(IdentityCaptureKind.selfie));
        for (final Rect frame in <Rect>[ktp, selfie]) {
          expect(frame.left, greaterThanOrEqualTo(0));
          expect(frame.right, lessThanOrEqualTo(width + 0.01));
        }
        expect(ktp.width / ktp.height, closeTo(_ktpRatio, 0.01));
        expect(selfie.width / selfie.height, closeTo(_selfieRatio, 0.01));
        if (width == 390) {
          expect(
            selfie.width,
            closeTo(320, 0.01),
            reason:
                'the selfie frame is bounded at 320 dp when the column allows; '
                'without the bound it would fill the whole content width',
          );
        }
      }
    });
  });

  group('thumbnail', () {
    testWidgets('contains (never crops) and does not resize the frame', (
      tester,
    ) async {
      final Directory dir = Directory.systemTemp.createTempSync(
        'hishumi_capture_',
      );
      addTearDown(() => dir.deleteSync(recursive: true));
      final File image = File('${dir.path}/ktp.png')
        ..writeAsBytesSync(base64Decode(_onePixelPng));

      Widget host(File? file) => MaterialApp(
        localizationsDelegates: AppLocalizations.localizationsDelegates,
        supportedLocales: AppLocalizations.supportedLocales,
        locale: const Locale('id'),
        home: Scaffold(
          body: Center(
            child: SizedBox(
              width: 360,
              child: IdentityCaptureFrame(
                kind: IdentityCaptureKind.ktp,
                icon: Icons.camera_alt,
                title: 'Tap untuk ambil foto KTP',
                hint: 'Pastikan terbaca dengan jelas',
                onTap: () {},
                image: file,
                onClear: () {},
              ),
            ),
          ),
        ),
      );

      await tester.pumpWidget(host(null));
      final Size emptySize = tester.getSize(_frame(IdentityCaptureKind.ktp));

      await tester.pumpWidget(host(image));
      await tester.pumpAndSettle();

      final Size capturedSize = tester.getSize(_frame(IdentityCaptureKind.ktp));
      expect(capturedSize, emptySize, reason: 'the frame must not resize');

      final Image thumbnail = tester.widget<Image>(find.byType(Image));
      expect(
        thumbnail.fit,
        BoxFit.contain,
        reason:
            'guide-only capture uploads the full camera frame — the thumbnail '
            'must not hide the bytes it claims to show',
      );
      expect(find.byIcon(Icons.close), findsOneWidget);
    });
  });

  group('camera wiring (source contract)', () {
    final String screen = File(
      'lib/domains/user/identity/verification/presentation/screens/'
      'user_verification_screen.dart',
    ).readAsStringSync();
    final String ktp = File(
      'lib/domains/user/profile/presentation/screens/ktp_camera_screen.dart',
    ).readAsStringSync();
    final String selfie = File(
      'lib/domains/user/profile/presentation/screens/selfie_camera_screen.dart',
    ).readAsStringSync();

    test('KTP and selfie open their own camera screens', () {
      final String ktpBody = _methodBody(screen, 'Future<void> _captureKtp()');
      final String selfieBody = _methodBody(
        screen,
        'Future<void> _captureSelfie()',
      );

      expect(ktpBody, contains('KtpCameraScreen'));
      expect(ktpBody, isNot(contains('SelfieCameraScreen')));

      expect(selfieBody, contains('SelfieCameraScreen'));
      expect(
        selfieBody,
        isNot(contains('KtpCameraScreen')),
        reason: 'the selfie must never be captured on the KTP screen again',
      );
    });

    test('KTP: back camera, landscape guide on the KTP ratio', () {
      expect(ktp, contains('CameraLensDirection.back'));
      expect(ktp, contains('IdentityCaptureSpec.ktp.aspectRatio'));
      expect(ktp, contains('ResolutionPreset.high'));
      expect(ktp, contains('ImageFormatGroup.jpeg'));
      expect(ktp, contains('enableAudio: false'));
      expect(
        ktp,
        isNot(contains('1.585')),
        reason: 'the ratio must come from the spec, not a second literal',
      );
      expect(
        ktp,
        isNot(contains('SizedBox.expand')),
        reason: 'a tight box stretches CameraPreview off the sensor ratio',
      );
    });

    test('selfie: front camera, portrait guide on the selfie ratio', () {
      expect(selfie, contains('CameraLensDirection.front'));
      expect(selfie, contains('DeviceOrientation.portraitUp'));
      expect(selfie, contains('IdentityCaptureSpec.selfie.aspectRatio'));
      expect(selfie, contains('maxWidth: IdentityCaptureSpec.selfie.maxWidth'));
      expect(selfie, contains('ResolutionPreset.high'));
      expect(selfie, contains('ImageFormatGroup.jpeg'));
      expect(selfie, contains('enableAudio: false'));
      expect(selfie, isNot(contains('SizedBox.expand')));
      // `AspectRatio` lays its child out with TIGHT constraints, so a width
      // bound nested inside it is a no-op — the guide silently ran full-width.
      expect(
        selfie.indexOf('maxWidth: IdentityCaptureSpec.selfie.maxWidth'),
        lessThan(
          selfie.indexOf('aspectRatio: IdentityCaptureSpec.selfie.aspectRatio'),
        ),
        reason: 'the 320 dp bound must WRAP the ratio, not sit inside it',
      );
    });

    test('no crop/resize/rotate was introduced in the capture path', () {
      for (final String source in <String>[ktp, selfie, screen]) {
        expect(source, isNot(contains('copyCrop')));
        expect(source, isNot(contains('copyResize')));
        expect(source, isNot(contains('image_cropper')));
      }
    });

    test('upload stays gradient-free raw-bytes (no transform added)', () {
      final String s3 = File(
        'lib/core/services/s3_service.dart',
      ).readAsStringSync();
      final String upload = _methodBody(
        s3,
        'Future<Result<String>> uploadKYCDocument(',
      );
      expect(upload, contains('readAsBytes()'));
      expect(upload, isNot(contains('copyCrop')));
      expect(upload, isNot(contains('copyResize')));
    });
  });

  group('iOS camera permission', () {
    test('usage string and permission_handler macro are declared', () {
      final String plist = File('ios/Runner/Info.plist').readAsStringSync();
      final String podfile = File('ios/Podfile').readAsStringSync();

      expect(
        plist,
        contains('<key>NSCameraUsageDescription</key>'),
        reason: 'iOS terminates the app on camera access without this string',
      );
      expect(
        podfile,
        contains('PERMISSION_CAMERA=1'),
        reason:
            'permission_handler only compiles the camera handler when the '
            'macro is defined',
      );
    });
  });
}
