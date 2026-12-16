import 'package:flutter/material.dart';
import 'package:flutter/services.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:hishumi/core/core.dart';
import 'package:hishumi/domains/user/profile/profile.dart'
    show phoneVerificationProvider;

/// OTP Input Field - Handles OTP entry and verification
class OTPInputField extends ConsumerStatefulWidget {
  final String phoneNumber;
  final Function() onVerificationSuccess;
  final Function() onResend;

  const OTPInputField({
    super.key,
    required this.phoneNumber,
    required this.onVerificationSuccess,
    required this.onResend,
  });

  @override
  ConsumerState<OTPInputField> createState() => _OTPInputFieldState();
}

class _OTPInputFieldState extends ConsumerState<OTPInputField> {
  final List<TextEditingController> _otpControllers = List.generate(
    6,
    (_) => TextEditingController(),
  );

  final List<FocusNode> _otpFocusNodes = List.generate(6, (_) => FocusNode());

  @override
  void dispose() {
    for (var controller in _otpControllers) {
      controller.dispose();
    }
    for (var node in _otpFocusNodes) {
      node.dispose();
    }
    super.dispose();
  }

  Future<void> _verifyOTP() async {
    // RE-ENTRY GUARD: the auto-submit fires on every edit while all six boxes
    // hold a digit. `isVerifying` is set synchronously by the provider before
    // its own await, so a verification already in flight cannot be joined by a
    // second concurrent request.
    if (ref.read(phoneVerificationProvider).isVerifying) return;

    final otp = _otpControllers.map((c) => c.text).join();

    if (otp.length != 6) {
      return;
    }

    final result = await ref
        .read(phoneVerificationProvider.notifier)
        .verifyOTP(otp, widget.phoneNumber);

    result.fold(
      (error) {
        // Error is already set in provider state
      },
      (_) {
        widget.onVerificationSuccess();
      },
    );
  }

  @override
  Widget build(BuildContext context) {
    final scheme = Theme.of(context).colorScheme;
    final state = ref.watch(phoneVerificationProvider);

    return Column(
      children: [
        // OTP Input boxes
        LayoutBuilder(
          builder: (context, constraints) {
            final availableWidth = constraints.maxWidth;
            final spacing = 4.0;
            final totalSpacing = spacing * 5;
            final boxWidth = ((availableWidth - totalSpacing) / 6).clamp(
              32.0,
              40.0,
            );
            final boxHeight = boxWidth + 2;

            return Row(
              mainAxisAlignment: MainAxisAlignment.center,
              children: List.generate(6, (index) {
                return Container(
                  width: boxWidth,
                  height: boxHeight,
                  margin: index < 5
                      ? EdgeInsets.only(right: spacing)
                      : EdgeInsets.zero,
                  child: TextFormField(
                    controller: _otpControllers[index],
                    focusNode: _otpFocusNodes[index],
                    // SUBMISSION LOCK: the boxes are locked while a verification
                    // is in flight so a digit edit cannot start a concurrent one.
                    enabled: !state.isVerifying,
                    keyboardType: TextInputType.number,
                    textAlign: TextAlign.center,
                    style: Theme.of(context).textTheme.bodyLarge?.copyWith(
                      fontWeight: FontWeight.bold,
                      color: scheme.onSurface,
                    ),
                    inputFormatters: [
                      LengthLimitingTextInputFormatter(1),
                      FilteringTextInputFormatter.digitsOnly,
                    ],
                    // DECORATION AUTHORITY: fill, every border state, the
                    // disabled treatment and error styles are inherited from
                    // `inputDecorationTheme` (AppTheme) — the one form-field
                    // authority. The only local parameter is contentPadding:
                    // the canonical inputPadding (16h/12v) cannot fit a
                    // 32–40px single-digit box.
                    decoration: const InputDecoration(
                      contentPadding: EdgeInsets.zero,
                    ),
                    onChanged: (value) {
                      if (value.isNotEmpty && index < 5) {
                        _otpFocusNodes[index + 1].requestFocus();
                      } else if (value.isEmpty && index > 0) {
                        _otpFocusNodes[index - 1].requestFocus();
                      }

                      if (_otpControllers.every((c) => c.text.isNotEmpty)) {
                        _verifyOTP();
                      }
                    },
                  ),
                );
              }),
            );
          },
        ),

        const SizedBox(height: 14),

        // Resend OTP link
        Wrap(
          alignment: WrapAlignment.center,
          crossAxisAlignment: WrapCrossAlignment.center,
          spacing: 4,
          children: [
            Text(
              context.l10n.phoneDidntReceive,
              style: context.typeRoles.labelMicro.copyWith(
                color: scheme.onSurfaceVariant,
              ),
            ),
            if (state.resendCountdown > 0)
              Text(
                context.l10n.phoneResendCountdown(state.resendCountdown),
                style: context.typeRoles.labelMicro.copyWith(
                  color: scheme.onSurfaceVariant,
                ),
              )
            else
              GestureDetector(
                onTap: state.isResending
                    ? null
                    : () {
                        for (var controller in _otpControllers) {
                          controller.clear();
                        }
                        widget.onResend();
                        _otpFocusNodes[0].requestFocus();
                      },
                child: Text(
                  state.isResending
                      ? context.l10n.phoneSending
                      : context.l10n.phoneResend,
                  style: context.typeRoles.labelMicro.copyWith(
                    color: scheme.primary,
                    fontWeight: FontWeight.w600,
                  ),
                ),
              ),
          ],
        ),
      ],
    );
  }
}
