import 'package:flutter/material.dart';
import 'package:hishumi/core/core.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:hishumi/shared/shared.dart';
import 'package:hishumi/domains/user/identity/authentication/authentication.dart'
    show authControllerProvider, AuthStateAuthenticated;
import 'package:hishumi/domains/user/profile/profile.dart'
    show
        phoneVerificationProvider,
        phoneVerificationServiceProvider,
        PhoneVerificationFailure,
        PhoneVerificationState;
import 'package:hishumi/domains/user/profile/presentation/utils/phone_verification_labels.dart';
import 'package:hishumi/domains/user/profile/presentation/widgets/phone_verification/verification_header.dart';
import 'package:hishumi/domains/user/profile/presentation/widgets/phone_verification/phone_display.dart';
import 'package:hishumi/domains/user/profile/presentation/widgets/phone_verification/otp_loading_state.dart';
import 'package:hishumi/domains/user/profile/presentation/widgets/phone_verification/otp_input_field.dart';
import 'package:hishumi/domains/user/profile/presentation/widgets/phone_verification/verification_error_message.dart';
import 'package:hishumi/domains/user/profile/presentation/widgets/phone_verification/verification_action_buttons.dart';

/// Dialog untuk verifikasi nomor telepon dengan OTP
class PhoneVerificationDialog extends ConsumerStatefulWidget {
  final String phoneNumber;
  final Function() onVerificationSuccess;
  final Function(String error)? onVerificationFailed;

  const PhoneVerificationDialog({
    super.key,
    required this.phoneNumber,
    required this.onVerificationSuccess,
    this.onVerificationFailed,
  });

  /// Show phone verification dialog
  static Future<bool> show({
    required BuildContext context,
    required String phoneNumber,
    Function()? onSuccess,
  }) async {
    final result = await AppDialog.showForm<bool>(
      context: context,
      barrierDismissible: false,
      builder: (_) => PhoneVerificationDialog(
        phoneNumber: phoneNumber,
        onVerificationSuccess: () {
          Navigator.of(context).pop(true);
          onSuccess?.call();
        },
        onVerificationFailed: (error) {
          AppSnackBar.showError(context, error);
        },
      ),
    );
    return result ?? false;
  }

  @override
  ConsumerState<PhoneVerificationDialog> createState() =>
      _PhoneVerificationDialogState();
}

class _PhoneVerificationDialogState
    extends ConsumerState<PhoneVerificationDialog> {
  /// The backend snapshot refresh is the verification confirmation, so success
  /// is reported exactly once after it has run.
  bool _verificationNotified = false;

  late final ProviderSubscription<PhoneVerificationState> _verificationListener;

  @override
  void initState() {
    super.initState();
    // Covers auto-verification (Firebase `verificationCompleted`) as well as
    // the manual six-digit path: any provider transition to isVerified goes
    // through the same backend-confirmation + auth-refresh sequence.
    _verificationListener = ref.listenManual<PhoneVerificationState>(
      phoneVerificationProvider,
      (previous, next) {
        if (next.isVerified) {
          _handleVerified();
        }
      },
    );
    WidgetsBinding.instance.addPostFrameCallback((_) {
      _sendOTP();
    });
  }

  @override
  void dispose() {
    _verificationListener.close();
    super.dispose();
  }

  void _sendOTP() async {
    final result = await ref
        .read(phoneVerificationProvider.notifier)
        .sendOTP(widget.phoneNumber);

    result.fold(
      (_) {
        if (!mounted) return;
        final failure =
            ref.read(phoneVerificationProvider).failure ??
            PhoneVerificationFailure.unknown;
        widget.onVerificationFailed?.call(
          phoneVerificationFailureMessage(context.l10n, failure),
        );
      },
      (_) {
        final state = ref.read(phoneVerificationProvider);
        if (state.isVerified) {
          _handleVerified();
        }
      },
    );
  }

  void _resendOTP() async {
    final state = ref.read(phoneVerificationProvider);
    if (state.resendCountdown > 0) return;

    final result = await ref
        .read(phoneVerificationProvider.notifier)
        .resendOTP(widget.phoneNumber);

    result.fold(
      (_) {
        if (!mounted) return;
        final failure =
            phoneVerificationFailureFromCode(result.errorCode) ??
            PhoneVerificationFailure.unknown;
        AppSnackBar.showError(
          context,
          phoneVerificationFailureMessage(
            context.l10n,
            failure,
            cooldownSeconds: ref
                .read(phoneVerificationProvider)
                .resendCountdown,
          ),
        );
      },
      (_) {
        if (mounted) {
          AppSnackBar.showSuccess(context, context.l10n.phoneOtpResent);
        }
      },
    );
  }

  /// Backend confirmation already happened inside the service (the refresh
  /// endpoint returned verified=true for this phone). Re-read the canonical
  /// auth/profile snapshot immediately so the UI never waits for the 5-minute
  /// periodic validation, then report success once.
  Future<void> _handleVerified() async {
    if (_verificationNotified || !mounted) return;
    _verificationNotified = true;

    var refreshed = false;
    try {
      refreshed = await ref
          .read(authControllerProvider.notifier)
          .forceRefreshAuthStateWithResult();
    } catch (e) {
      debugPrint('phone verification auth refresh failed: $e');
      refreshed = false;
    }
    if (!mounted) return;

    // The backend refresh confirmed the stored number; the auth snapshot must
    // now expose that truth BEFORE the UI may claim success. The boolean also
    // distinguishes a successful fresh read from a swallowed failure that
    // merely left a stale verified snapshot in place.
    final authState = ref.read(authControllerProvider);
    final user = authState is AuthStateAuthenticated ? authState.user : null;
    if (!refreshed || user?.isPhoneVerified != true) {
      _verificationNotified = false;
      widget.onVerificationFailed?.call(context.l10n.phoneProfileRefreshFailed);
      return;
    }

    widget.onVerificationSuccess();
  }

  @override
  Widget build(BuildContext context) {
    return Consumer(
      builder: (context, ref, child) {
        final state = ref.watch(phoneVerificationProvider);
        final service = ref.read(phoneVerificationServiceProvider);
        final formattedPhone = service.formatPhoneNumber(widget.phoneNumber);

        // Shell, surface tone, width, header, scroll and action placement are
        // `AppDialog.form`; this consumer owns only the verification body and
        // its action semantics.
        return AppDialog.form(
          title: context.l10n.phoneVerificationTitle,
          body: Column(
            mainAxisSize: MainAxisSize.min,
            children: [
              VerificationHeader(phoneNumber: widget.phoneNumber),
              const SizedBox(height: 16),
              PhoneDisplay(phoneNumber: formattedPhone),
              const SizedBox(height: 20),
              if (state.isLoading && !state.codeSent)
                const OTPLoadingState()
              else if (state.codeSent)
                OTPInputField(
                  phoneNumber: widget.phoneNumber,
                  onVerificationSuccess: _handleVerified,
                  onResend: _resendOTP,
                ),
              if (state.failure != null) ...[
                const SizedBox(height: 12),
                VerificationErrorMessage(
                  errorMessage: phoneVerificationFailureMessage(
                    context.l10n,
                    state.failure!,
                    cooldownSeconds: state.cooldownSeconds,
                  ),
                ),
              ],
              const SizedBox(height: 16),
            ],
          ),
          actions: VerificationActionButtons(state: state, onSendOTP: _sendOTP),
        );
      },
    );
  }
}
