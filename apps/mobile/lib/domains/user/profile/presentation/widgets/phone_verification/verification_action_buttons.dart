import 'package:flutter/material.dart';
import 'package:hishumi/core/core.dart';
import 'package:hishumi/domains/user/profile/profile.dart';
import 'package:hishumi/core/src/theme/app_theme.dart';

/// Action buttons for verification dialog
class VerificationActionButtons extends StatelessWidget {
  final PhoneVerificationState state;
  final VoidCallback onSendOTP;

  const VerificationActionButtons({
    super.key,
    required this.state,
    required this.onSendOTP,
  });

  @override
  Widget build(BuildContext context) {
    final scheme = Theme.of(context).colorScheme;
    return Row(
      children: [
        Expanded(
          child: OutlinedButton(
            onPressed: state.isLoading || state.isVerifying
                ? null
                : () => Navigator.of(context).pop(false),
            style: OutlinedButton.styleFrom(
              padding: const EdgeInsets.symmetric(
                horizontal: AppMetrics.p12,
                vertical: AppMetrics.p12,
              ),
            ),
            child: Text(
              context.l10n.cancel,
              style: Theme.of(
                context,
              ).textTheme.labelLarge?.copyWith(fontWeight: FontWeight.w600),
              overflow: TextOverflow.ellipsis,
            ),
          ),
        ),
        // Auto-submit owns OTP verification once six digits are complete.
        // There is deliberately no second "Verify" action: it cannot know
        // digit completeness and used to be a no-op.
        if (!state.codeSent) ...[
          const SizedBox(width: 8),
          Expanded(
            child: ElevatedButton(
              onPressed: state.isLoading || state.isVerifying
                  ? null
                  : onSendOTP,
              style: ElevatedButton.styleFrom(
                padding: const EdgeInsets.symmetric(
                  horizontal: AppMetrics.p12,
                  vertical: AppMetrics.p12,
                ),
              ),
              child: state.isLoading || state.isVerifying
                  ? SizedBox(
                      width: 16,
                      height: 16,
                      child: CircularProgressIndicator(
                        strokeWidth: 2,
                        valueColor: AlwaysStoppedAnimation<Color>(
                          scheme.onSurfaceVariant,
                        ),
                      ),
                    )
                  : Text(
                      context.l10n.phoneSendOtp,
                      style: Theme.of(context).textTheme.labelLarge?.copyWith(
                        fontWeight: FontWeight.w600,
                      ),
                      overflow: TextOverflow.ellipsis,
                    ),
            ),
          ),
        ],
      ],
    );
  }
}
