import 'dart:async';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:hishumi/core/core.dart';
import 'package:hishumi/domains/user/profile/data/services/phone_verification_service.dart'
    show PhoneVerificationService;

/// Typed failure vocabulary for phone verification.
///
/// Display copy lives in the ARB catalog and is resolved by the presentation
/// layer; the state and notifier carry no sentences.
enum PhoneVerificationFailure {
  invalidPhoneNumber,
  resendCooldown,
  invalidOtpLength,
  invalidOtpCode,
  otpExpired,
  phoneAlreadyRegistered,
  verificationFailed,
  unknown,
}

/// Unified state untuk phone verification (send + verify)
class PhoneVerificationState {
  final bool isLoading;
  final bool isResending;
  final bool codeSent;
  final bool isVerifying;
  final bool isVerified;
  final String? verificationId;
  final PhoneVerificationFailure? failure;
  final int? cooldownSeconds;
  final int resendCountdown;
  final String? verifiedPhoneNumber;

  const PhoneVerificationState({
    this.isLoading = false,
    this.isResending = false,
    this.codeSent = false,
    this.isVerifying = false,
    this.isVerified = false,
    this.verificationId,
    this.failure,
    this.cooldownSeconds,
    this.resendCountdown = 0,
    this.verifiedPhoneNumber,
  });

  PhoneVerificationState copyWith({
    bool? isLoading,
    bool? isResending,
    bool? codeSent,
    bool? isVerifying,
    bool? isVerified,
    String? verificationId,
    PhoneVerificationFailure? failure,
    int? cooldownSeconds,
    int? resendCountdown,
    String? verifiedPhoneNumber,
  }) {
    return PhoneVerificationState(
      isLoading: isLoading ?? this.isLoading,
      isResending: isResending ?? this.isResending,
      codeSent: codeSent ?? this.codeSent,
      isVerifying: isVerifying ?? this.isVerifying,
      isVerified: isVerified ?? this.isVerified,
      verificationId: verificationId ?? this.verificationId,
      failure: failure,
      cooldownSeconds: cooldownSeconds,
      resendCountdown: resendCountdown ?? this.resendCountdown,
      verifiedPhoneNumber: verifiedPhoneNumber ?? this.verifiedPhoneNumber,
    );
  }
}

Result<T> _failureResult<T>(PhoneVerificationFailure failure) =>
    Result.error(failure.name, code: failure.name);

/// Firebase surfaces a free-text code; string matching is the documented
/// exception. It only classifies — it never becomes display copy.
PhoneVerificationFailure _classifyVerificationError(String raw) {
  final text = raw.toLowerCase();
  if (text.contains('invalid_otp_code') ||
      text.contains('invalid-verification-code')) {
    return PhoneVerificationFailure.invalidOtpCode;
  }
  if (text.contains('otp_expired') || text.contains('session-expired')) {
    return PhoneVerificationFailure.otpExpired;
  }
  if (text.contains('phone_already_registered') ||
      text.contains('credential-already-in-use')) {
    return PhoneVerificationFailure.phoneAlreadyRegistered;
  }
  if (text.contains('invalid_phone_number')) {
    return PhoneVerificationFailure.invalidPhoneNumber;
  }
  return PhoneVerificationFailure.unknown;
}

/// Provider untuk phone verification service instance
final phoneVerificationServiceProvider = Provider<PhoneVerificationService>((
  ref,
) {
  return PhoneVerificationService();
});

/// Unified Notifier untuk managing phone verification (send + verify)
class PhoneVerificationNotifier extends Notifier<PhoneVerificationState> {
  late PhoneVerificationService _service;
  Timer? _countdownTimer;

  @override
  PhoneVerificationState build() {
    _service = ref.read(phoneVerificationServiceProvider);
    return const PhoneVerificationState();
  }

  void dispose() {
    _countdownTimer?.cancel();
    _service.clearSession();
  }

  /// Send OTP to phone number
  Future<Result<void>> sendOTP(String phoneNumber) async {
    state = state.copyWith(isLoading: true, failure: null);

    // Format phone number
    final formattedNumber = _service.formatPhoneNumber(phoneNumber);

    if (!_service.isValidPhoneNumber(formattedNumber)) {
      const failure = PhoneVerificationFailure.invalidPhoneNumber;
      state = state.copyWith(isLoading: false, failure: failure);
      return _failureResult(failure);
    }

    return await _sendOTPInternal(formattedNumber);
  }

  /// Resend OTP
  Future<Result<void>> resendOTP(String phoneNumber) async {
    if (state.resendCountdown > 0) {
      return _failureResult(PhoneVerificationFailure.resendCooldown);
    }

    state = state.copyWith(isResending: true, failure: null);
    final result = await _sendOTPInternal(phoneNumber, isResend: true);
    return result;
  }

  /// Internal method for sending OTP
  Future<Result<void>> _sendOTPInternal(
    String phoneNumber, {
    bool isResend = false,
  }) async {
    try {
      await _service.sendOTP(
        phoneNumber: phoneNumber,
        onCodeSent: (verificationId) {
          state = state.copyWith(
            verificationId: verificationId,
            codeSent: true,
            isLoading: false,
            isResending: false,
            resendCountdown: 60,
            failure: null,
          );
          _startResendCountdown();
        },
        onVerificationFailed: (error) {
          state = state.copyWith(
            failure: _classifyVerificationError(error),
            isLoading: false,
            isResending: false,
          );
        },
        onVerificationCompleted: () {
          // Auto-verification completed (rare, mostly on iOS)
          state = state.copyWith(
            isLoading: false,
            isResending: false,
            isVerified: true,
            verifiedPhoneNumber: phoneNumber,
            failure: null,
          );
        },
      );

      return Result.success(null);
    } catch (_) {
      const failure = PhoneVerificationFailure.unknown;
      state = state.copyWith(
        failure: failure,
        isLoading: false,
        isResending: false,
      );
      return _failureResult(failure);
    }
  }

  /// Verify OTP code
  Future<Result<String>> verifyOTP(String otpCode, String phoneNumber) async {
    if (otpCode.length != 6) {
      const failure = PhoneVerificationFailure.invalidOtpLength;
      state = state.copyWith(failure: failure);
      return _failureResult(failure);
    }

    state = state.copyWith(isVerifying: true, failure: null);

    try {
      final success = await _service.verifyOTP(otpCode);

      if (success) {
        state = state.copyWith(
          isVerifying: false,
          isVerified: true,
          verifiedPhoneNumber: phoneNumber,
          failure: null,
        );
        return Result.success(phoneNumber);
      }

      const failure = PhoneVerificationFailure.verificationFailed;
      state = state.copyWith(isVerifying: false, failure: failure);
      return _failureResult(failure);
    } catch (e) {
      final failure = _classifyVerificationError(e.toString());
      state = state.copyWith(isVerifying: false, failure: failure);
      return _failureResult(failure);
    }
  }

  /// Start countdown timer for resend button
  void _startResendCountdown() {
    _countdownTimer?.cancel();
    _countdownTimer = Timer.periodic(const Duration(seconds: 1), (timer) {
      if (state.resendCountdown <= 0) {
        timer.cancel();
        return;
      }
      state = state.copyWith(resendCountdown: state.resendCountdown - 1);
    });
  }

  /// Clear the current failure.
  void clearError() {
    state = state.copyWith(failure: null);
  }

  /// Reset to initial state
  void reset() {
    _countdownTimer?.cancel();
    _service.clearSession();
    state = const PhoneVerificationState();
  }
}

/// Provider instance
final phoneVerificationProvider =
    NotifierProvider<PhoneVerificationNotifier, PhoneVerificationState>(() {
      return PhoneVerificationNotifier();
    });
