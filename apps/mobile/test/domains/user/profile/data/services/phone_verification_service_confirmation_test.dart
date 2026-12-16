import 'package:firebase_auth/firebase_auth.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:hishumi/domains/user/profile/data/services/phone_verification_service.dart';

class _FakeUser extends Fake implements User {
  _FakeUser(this.phoneNumberValue);

  final String? phoneNumberValue;

  @override
  String? get phoneNumber => phoneNumberValue;
}

class _FakeFirebaseAuth extends Fake implements FirebaseAuth {
  _FakeFirebaseAuth(this.userValue);

  final User? userValue;

  @override
  User? get currentUser => userValue;
}

class _FakeUserCredential extends Fake implements UserCredential {}

class _AutoVerificationUser extends Fake implements User {
  _AutoVerificationUser(this.phoneNumberValue);

  final String? phoneNumberValue;
  int linkCalls = 0;

  @override
  String? get phoneNumber => phoneNumberValue;

  @override
  Future<UserCredential> linkWithCredential(AuthCredential credential) async {
    linkCalls++;
    return _FakeUserCredential();
  }
}

class _AutoVerificationFirebaseAuth extends Fake implements FirebaseAuth {
  _AutoVerificationFirebaseAuth(this.userValue);

  final User userValue;

  @override
  User? get currentUser => userValue;

  @override
  Future<void> verifyPhoneNumber({
    String? phoneNumber,
    PhoneMultiFactorInfo? multiFactorInfo,
    required PhoneVerificationCompleted verificationCompleted,
    required PhoneVerificationFailed verificationFailed,
    required PhoneCodeSent codeSent,
    required PhoneCodeAutoRetrievalTimeout codeAutoRetrievalTimeout,
    String? autoRetrievedSmsCodeForTesting,
    Duration timeout = const Duration(seconds: 30),
    int? forceResendingToken,
    MultiFactorSession? multiFactorSession,
  }) async {
    final credential = PhoneAuthProvider.credential(
      verificationId: 'verification-id-auto',
      smsCode: '123456',
    );
    verificationCompleted(credential);
    // The callback is async by contract but its typedef returns void; yield the
    // event loop so link + backend confirmation can complete before assertions.
    await Future<void>.delayed(Duration.zero);
    await Future<void>.delayed(Duration.zero);
  }
}

PhoneVerificationService _service({
  String? firebasePhone,
  required Future<Map<String, dynamic>?> Function() refresh,
}) {
  return PhoneVerificationService(
    firebaseAuth: _FakeFirebaseAuth(_FakeUser(firebasePhone)),
    refreshVerification: refresh,
  );
}

Map<String, dynamic> _envelope({required bool verified, String? phone}) {
  return {
    'success': true,
    'data': {'phone_verified': verified, 'phone_number': phone},
  };
}

void main() {
  test('confirmed same number in equivalent representation succeeds', () async {
    final service = _service(
      firebasePhone: '+628123456789',
      refresh: () async => _envelope(verified: true, phone: '08123456789'),
    );

    expect(await service.confirmBackendVerification(), isNull);
  });

  test('backend verified=false is never accepted as success', () async {
    final service = _service(
      firebasePhone: '+628123456789',
      refresh: () async => _envelope(verified: false, phone: '08123456789'),
    );

    final error = await service.confirmBackendVerification();
    expect(error, isNotNull);
    expect(error, equals('verification_phone_not_saved'));
  });

  test(
    'backend phone different from Firebase phone is never accepted',
    () async {
      final service = _service(
        firebasePhone: '+628123456789',
        refresh: () async => _envelope(verified: true, phone: '081298765432'),
      );

      final error = await service.confirmBackendVerification();
      expect(error, isNotNull);
      expect(error, equals('verification_phone_mismatch'));
    },
  );

  test('malformed or unsuccessful envelope is not accepted', () async {
    for (final envelope in <Map<String, dynamic>?>[
      null,
      {'success': false, 'data': <String, dynamic>{}},
      {'success': true, 'data': null},
      {
        'success': true,
        'data': <String, dynamic>{'phone_verified': true},
      },
    ]) {
      final service = _service(
        firebasePhone: '+628123456789',
        refresh: () async => envelope,
      );
      final error = await service.confirmBackendVerification();
      expect(error, isNotNull);
      expect(error, equals('verification_not_confirmed'));
    }
  });

  test('refresh transport failure is not accepted', () async {
    final service = _service(
      firebasePhone: '+628123456789',
      refresh: () async => throw Exception('network down'),
    );

    final error = await service.confirmBackendVerification();
    expect(error, isNotNull);
    expect(error, equals('verification_not_confirmed'));
  });

  test('missing Firebase phone cannot be confirmed', () async {
    final service = _service(
      firebasePhone: null,
      refresh: () async => _envelope(verified: true, phone: '08123456789'),
    );

    final error = await service.confirmBackendVerification();
    expect(error, isNotNull);
    expect(error, equals('verification_phone_missing'));
  });

  test(
    'Firebase automatic verification waits for backend confirmation',
    () async {
      final user = _AutoVerificationUser('+628123456789');
      final auth = _AutoVerificationFirebaseAuth(user);
      var refreshCalls = 0;
      var completed = 0;
      var failed = 0;

      final service = PhoneVerificationService(
        firebaseAuth: auth,
        refreshVerification: () async {
          refreshCalls++;
          return _envelope(verified: true, phone: '+628123456789');
        },
      );

      await service.sendOTP(
        phoneNumber: '+628123456789',
        onVerificationCompleted: () => completed++,
        onVerificationFailed: (_) => failed++,
      );

      expect(user.linkCalls, 1);
      expect(refreshCalls, 1);
      expect(completed, 1, reason: 'success only after backend confirmation');
      expect(failed, 0);
    },
  );

  test(
    'Firebase automatic verification with unconfirmed backend never reports success',
    () async {
      final user = _AutoVerificationUser('+628123456789');
      final auth = _AutoVerificationFirebaseAuth(user);
      var refreshCalls = 0;
      var completed = 0;
      var failed = 0;

      final service = PhoneVerificationService(
        firebaseAuth: auth,
        refreshVerification: () async {
          refreshCalls++;
          return _envelope(verified: false, phone: '+628123456789');
        },
      );

      await service.sendOTP(
        phoneNumber: '+628123456789',
        onVerificationCompleted: () => completed++,
        onVerificationFailed: (_) => failed++,
      );

      expect(refreshCalls, 1);
      expect(completed, 0);
      expect(failed, 1, reason: 'backend rejection must surface as failure');
    },
  );
}
