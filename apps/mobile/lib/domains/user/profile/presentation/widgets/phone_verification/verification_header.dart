import 'package:flutter/material.dart';
import 'package:hishumi/core/core.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:hishumi/domains/user/profile/profile.dart'
    show phoneVerificationProvider, phoneVerificationServiceProvider;
import 'package:hishumi/core/src/theme/app_theme.dart';

/// Contextual illustration + state copy INSIDE the phone-verification form.
///
/// The dialog title belongs to the canonical `AppDialog.form` header; this
/// widget owns only the icon, the state-dependent instruction, and the
/// test-number hint. It is not a second header or title authority.
class VerificationHeader extends ConsumerWidget {
  final String phoneNumber;

  const VerificationHeader({super.key, required this.phoneNumber});

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final scheme = Theme.of(context).colorScheme;
    final state = ref.watch(phoneVerificationProvider);
    final service = ref.read(phoneVerificationServiceProvider);
    final isTestNumber = service.isTestPhoneNumber(phoneNumber);

    return Column(
      children: [
        Container(
          width: 56,
          height: 56,
          decoration: BoxDecoration(
            color: scheme.primary.withValues(alpha: 0.1),
            shape: BoxShape.circle,
          ),
          child: Icon(
            Icons.phone_android,
            color: scheme.primary,
            size: AppIconSize.emphasis,
          ),
        ),
        const SizedBox(height: 8),
        // The dialog title lives in the canonical `AppDialog.form` header —
        // this widget is the body's contextual illustration, not a second
        // title authority.
        Text(
          state.codeSent
              ? context.l10n.phoneEnterCode
              : context.l10n.phoneCodeSentHint,
          textAlign: TextAlign.center,
          style: context.typeRoles.bodyDense.copyWith(
            color: scheme.onSurfaceVariant,
          ),
        ),
        if (isTestNumber && !state.codeSent) ...[
          const SizedBox(height: 4),
          Text(
            context.l10n.phoneTestMode,
            textAlign: TextAlign.center,
            style: context.typeRoles.labelMicro.copyWith(
              fontWeight: FontWeight.w600,
              color: scheme.primary,
            ),
          ),
        ],
      ],
    );
  }
}
