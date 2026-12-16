/// Global Identity Verification (KYC) Screen
///
/// One user-scoped submission and lifecycle surface for buyers and sellers.
/// Backend authority: user_verifications.status.
library;

import 'dart:io';
import 'package:flutter/material.dart';
import 'package:flutter/services.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:go_router/go_router.dart';
import 'package:hishumi/core/core.dart';
import 'package:hishumi/core/media/media_upload_failure.dart';
import 'package:hishumi/core/media/media_upload_failure_labels.dart';
import 'package:hishumi/core/media/identity_capture_spec.dart';
import 'package:hishumi/shared/helpers/canonical_nik_validator.dart';
import 'package:hishumi/shared/widgets/app_dialog.dart';
import 'package:hishumi/shared/widgets/app_snackbar.dart';
import 'package:hishumi/shared/widgets/app_text_field.dart';
import 'package:hishumi/domains/user/identity/verification/verification.dart';
import 'package:hishumi/domains/user/identity/verification/presentation/widgets/identity_capture_frame.dart';
import 'package:hishumi/domains/user/profile/presentation/screens/ktp_camera_screen.dart';
import 'package:hishumi/domains/user/profile/presentation/screens/selfie_camera_screen.dart';
import 'package:hishumi/domains/system/support/presentation/widgets/pre_chat_form_sheet.dart';

/// Global Identity Verification (KYC) Screen
///
/// Allows any user (buyer or seller) to submit KYC documents: KTP + selfie.
class UserVerificationScreen extends ConsumerStatefulWidget {
  const UserVerificationScreen({super.key});

  @override
  ConsumerState<UserVerificationScreen> createState() =>
      _UserVerificationScreenState();
}

class _UserVerificationScreenState
    extends ConsumerState<UserVerificationScreen> {
  final _formKey = GlobalKey<FormState>();
  final _fullNameController = TextEditingController();
  final _nikController = TextEditingController();

  File? _ktpImage;
  String? _ktpStorageKey;

  File? _selfieImage;
  String? _selfieStorageKey;

  bool _isUploading = false;

  /// Controllers feeding the pre-submit completeness gate — the CTA must
  /// re-evaluate on every keystroke (a gate reading only setState-driven state
  /// would never enable while the user types). Twin of the create-listing
  /// screens.
  Iterable<TextEditingController> get _gatedControllers => [
    _fullNameController,
    _nikController,
  ];

  void _onFormFieldsChanged() {
    // Re-evaluates the submit-CTA completeness gate after each keystroke.
    setState(() {});
  }

  @override
  void initState() {
    super.initState();
    for (final controller in _gatedControllers) {
      controller.addListener(_onFormFieldsChanged);
    }
    // Refresh verification status on entry. The status response already
    // carries the evidence documents, so there is no second GET.
    Future.microtask(() {
      if (!mounted) return;
      ref
          .read(userVerificationNotifierProvider.notifier)
          .loadStatus(force: true);
    });
  }

  @override
  void dispose() {
    for (final controller in _gatedControllers) {
      controller.removeListener(_onFormFieldsChanged);
    }
    _fullNameController.dispose();
    _nikController.dispose();
    super.dispose();
  }

  /// PRE-SUBMIT COMPLETENESS GATE (twin of the create-listing screens): the
  /// submit CTA stays disabled until the name is present AND the NIK is a
  /// well-formed WNI NIK. NIK validity delegates to
  /// [CanonicalNikValidator] — the same authority the field validator uses —
  /// so one digit can never enable the CTA. Name length stays with the Form
  /// validator, and the guard inside _submitVerification re-validates the whole
  /// form. Form.validate() runs ONLY on the submit path, never during build,
  /// so untouched fields never enter the error state prematurely.
  bool get _isFormComplete {
    return _fullNameController.text.trim().isNotEmpty &&
        CanonicalNikValidator.isValid(_nikController.text);
  }

  @override
  Widget build(BuildContext context) {
    final authState = ref.watch(authControllerProvider);

    if (authState is! AuthStateAuthenticated) {
      return _buildAuthRequired();
    }

    final verificationState = ref.watch(userVerificationNotifierProvider);
    final user = authState.user;

    return Scaffold(
      appBar: AppBar(
        // Chrome colour is theme data: this bar used to paint the BRAND
        // colour edge-to-edge with white ink — no other screen does that.
        title: Text(context.l10n.verificationAppBarTitle),
      ),
      // Canonical body-level bottom-inset authority (SAFE-AREA-20): the ONE
      // `SafeArea` consumes the live system bottom inset for the whole body.
      // The scroll view's explicit `p16` padding below is DESIGN spacing only
      // — an explicit `ScrollView.padding` never inherits MediaQuery padding.
      body: SafeArea(
        child: SingleChildScrollView(
          padding: const EdgeInsets.all(AppMetrics.p16),
          child: Form(
            key: _formKey,
            child: Column(
              crossAxisAlignment: CrossAxisAlignment.start,
              children: [
                // Verification Status Banner
                _buildVerificationStatusBanner(verificationState, user),

                // Stale-data honesty: a resolved status kept after a failed
                // refresh carries errorMessage/errorCode. Surface an explicit
                // retry instead of presenting the retained status as fresh.
                if (verificationState.errorMessage != null &&
                    verificationState.isResolved) ...[
                  const SizedBox(height: 16),
                  _buildStaleRefreshNotice(verificationState),
                ],

                const SizedBox(height: 24),

                // Instructions
                _buildInstructionsSection(),

                const SizedBox(height: 24),

                // Form: only show for states where the user can (re)submit.
                // suspended / revoked / under_investigation / pending_review /
                // approved = no form.
                if (const {
                  UserVerificationStatus.notSubmitted,
                  UserVerificationStatus.rejected,
                  UserVerificationStatus.needsResubmission,
                }.contains(verificationState.status)) ...[
                  _buildKtpUploadSection(),
                  const SizedBox(height: 24),
                  _buildSelfieUploadSection(),
                  const SizedBox(height: 24),
                  _buildPersonalInfoSection(),
                  const SizedBox(height: 32),
                  _buildSubmitButton(verificationState, user),
                ],

                // Documents List
                if (verificationState.documents.isNotEmpty) ...[
                  const SizedBox(height: 24),
                  _buildDocumentsSection(verificationState),
                ],
              ],
            ),
          ),
        ),
      ),
    );
  }

  Widget _buildAuthRequired() {
    return Scaffold(
      appBar: AppBar(title: Text(context.l10n.verificationAppBarTitle)),
      body: Center(
        child: Column(
          mainAxisAlignment: MainAxisAlignment.center,
          children: [
            Icon(
              Icons.lock_outline,
              size: AppIconSize.display,
              color: Theme.of(context).colorScheme.primary,
            ),
            const SizedBox(height: 16),
            Text(
              context.l10n.sellerLoginRequiredTitle,
              style: context.typeRoles.titleSection.copyWith(
                fontWeight: FontWeight.bold,
              ),
            ),
            const SizedBox(height: 8),
            Text(context.l10n.verificationLoginRequiredBody),
          ],
        ),
      ),
    );
  }

  Widget _buildVerificationStatusBanner(
    UserVerificationState state,
    AuthUser user,
  ) {
    if (!state.isResolved || state.status == null) {
      return _buildUnresolvedVerificationBanner(state);
    }

    final l10n = context.l10n;
    Color bgColor;
    Color textColor;
    IconData icon;
    String title;
    String message;

    switch (state.status!) {
      case UserVerificationStatus.approved:
        bgColor = context.statusColors.success.withValues(alpha: 0.1);
        textColor = context.statusColors.success;
        icon = Icons.verified;
        title = l10n.verificationBadgeApproved;
        message = l10n.verificationBannerApproved;
        break;
      case UserVerificationStatus.pendingReview:
        bgColor = context.statusColors.warning.withValues(alpha: 0.1);
        textColor = context.statusColors.warning;
        icon = Icons.pending;
        title = l10n.verificationBadgePending;
        message = l10n.verificationBannerPending;
        break;
      case UserVerificationStatus.needsResubmission:
        bgColor = context.statusColors.warning.withValues(alpha: 0.1);
        textColor = context.statusColors.warning;
        icon = Icons.edit_document;
        title = l10n.verificationTitleResubmit;
        message = l10n.verificationBannerResubmit;
        break;
      case UserVerificationStatus.rejected:
        bgColor = context.statusColors.error.withValues(alpha: 0.1);
        textColor = context.statusColors.error;
        icon = Icons.cancel;
        title = l10n.verificationTitleRejected;
        message = l10n.verificationBannerRejected;
        break;
      case UserVerificationStatus.underInvestigation:
        // Status tone lives in ONE palette (context.statusColors); the raw
        // brand yellow was a second, off-palette amber.
        bgColor = context.statusColors.warning.withValues(alpha: 0.1);
        textColor = context.statusColors.warning;
        icon = Icons.manage_search;
        title = l10n.verificationBadgeInvestigation;
        message = l10n.verificationBannerInvestigation;
        break;
      case UserVerificationStatus.suspended:
        bgColor = context.statusColors.error.withValues(alpha: 0.1);
        textColor = context.statusColors.error;
        icon = Icons.block;
        title = l10n.verificationTitleSuspended;
        message = l10n.verificationBannerSuspended;
        break;
      case UserVerificationStatus.revoked:
        bgColor = context.statusColors.error.withValues(alpha: 0.1);
        textColor = context.statusColors.error;
        icon = Icons.gpp_bad;
        title = l10n.verificationTitleRevoked;
        message = l10n.verificationBannerRevoked;
        break;
      case UserVerificationStatus.notSubmitted:
        bgColor = Theme.of(context).colorScheme.surfaceContainer;
        textColor = Theme.of(context).colorScheme.onSurfaceVariant;
        icon = Icons.info_outline;
        title = l10n.verificationBadgeNotSubmitted;
        message = l10n.verificationBannerNotSubmitted;
    }

    // Show help button for states where contacting support is actionable.
    final showHelpButton =
        state.status == UserVerificationStatus.rejected ||
        state.status == UserVerificationStatus.needsResubmission ||
        state.status == UserVerificationStatus.suspended ||
        state.status == UserVerificationStatus.revoked;

    return Container(
      padding: const EdgeInsets.all(AppMetrics.p16),
      decoration: BoxDecoration(
        color: bgColor,
        borderRadius: BorderRadius.circular(AppShape.r12),
        border: Border.all(color: textColor.withValues(alpha: 0.3)),
      ),
      child: Row(
        children: [
          Icon(icon, color: textColor, size: AppIconSize.emphasis),
          const SizedBox(width: 16),
          Expanded(
            child: Column(
              crossAxisAlignment: CrossAxisAlignment.start,
              children: [
                Text(
                  title,
                  style: context.typeRoles.titleCompact.copyWith(
                    fontWeight: FontWeight.bold,
                    color: textColor,
                  ),
                ),
                const SizedBox(height: 4),
                Text(
                  message,
                  // Body copy reads primary ink: an 80%-opacity status tone on
                  // a 10% tint of the same tone fails AA at 13px.
                  style: context.typeRoles.bodyDense.copyWith(
                    color: Theme.of(context).colorScheme.onSurface,
                  ),
                ),
                if ((state.status == UserVerificationStatus.rejected ||
                        state.status ==
                            UserVerificationStatus.needsResubmission) &&
                    (state.rejectionReason?.trim().isNotEmpty ?? false)) ...[
                  const SizedBox(height: 8),
                  Text(
                    context.l10n.verificationRejectionReason(
                      state.rejectionReason!,
                    ),
                    style: context.typeRoles.labelMicro.copyWith(
                      color: Theme.of(context).colorScheme.onSurfaceVariant,
                      fontStyle: FontStyle.italic,
                    ),
                  ),
                ],
                if (showHelpButton) ...[
                  const SizedBox(height: 12),
                  TextButton.icon(
                    onPressed: () => _openVerificationHelp(),
                    icon: const Icon(
                      Icons.support_agent,
                      size: AppIconSize.inlineGlyph,
                    ),
                    label: Text(context.l10n.verificationGetHelp),
                    style: TextButton.styleFrom(
                      foregroundColor: textColor,
                      padding: const EdgeInsets.symmetric(
                        horizontal: AppMetrics.p8,
                        vertical: AppMetrics.p4,
                      ),
                      minimumSize: const Size(60, 32),
                    ),
                  ),
                ],
              ],
            ),
          ),
        ],
      ),
    );
  }

  Widget _buildStaleRefreshNotice(UserVerificationState state) {
    final scheme = Theme.of(context).colorScheme;
    return Container(
      padding: const EdgeInsets.all(AppMetrics.p16),
      decoration: BoxDecoration(
        color: scheme.error.withValues(alpha: 0.1),
        borderRadius: BorderRadius.circular(AppShape.r12),
        border: Border.all(color: scheme.error.withValues(alpha: 0.3)),
      ),
      child: Row(
        children: [
          Icon(
            Icons.cloud_off,
            color: scheme.error,
            size: AppIconSize.emphasis,
          ),
          const SizedBox(width: 16),
          Expanded(
            child: Column(
              crossAxisAlignment: CrossAxisAlignment.start,
              children: [
                Text(
                  context.l10n.verificationUnavailableTitle,
                  style: context.typeRoles.titleCompact.copyWith(
                    fontWeight: FontWeight.bold,
                    color: scheme.error,
                  ),
                ),
                const SizedBox(height: 4),
                Text(
                  context.l10n.verificationCheckFailedBody,
                  style: context.typeRoles.bodyDense.copyWith(
                    color: scheme.onSurface,
                  ),
                ),
                const SizedBox(height: 8),
                TextButton.icon(
                  onPressed: () => ref
                      .read(userVerificationNotifierProvider.notifier)
                      .retry(),
                  icon: const Icon(Icons.refresh, size: AppIconSize.action),
                  label: Text(context.l10n.retryAction),
                ),
              ],
            ),
          ),
        ],
      ),
    );
  }

  Widget _buildUnresolvedVerificationBanner(UserVerificationState state) {
    final scheme = Theme.of(context).colorScheme;
    final isFailure = state.isFailure;
    final tone = isFailure ? scheme.error : scheme.primary;
    return Container(
      padding: const EdgeInsets.all(AppMetrics.p16),
      decoration: BoxDecoration(
        color: tone.withValues(alpha: 0.1),
        borderRadius: BorderRadius.circular(AppShape.r12),
        border: Border.all(color: tone.withValues(alpha: 0.3)),
      ),
      child: Row(
        children: [
          Icon(
            isFailure ? Icons.cloud_off : Icons.hourglass_top,
            color: tone,
            size: AppIconSize.emphasis,
          ),
          const SizedBox(width: 16),
          Expanded(
            child: Column(
              crossAxisAlignment: CrossAxisAlignment.start,
              children: [
                Text(
                  isFailure
                      ? context.l10n.verificationUnavailableTitle
                      : context.l10n.verificationCheckingStatusTitle,
                  style: context.typeRoles.titleCompact.copyWith(
                    fontWeight: FontWeight.bold,
                    color: tone,
                  ),
                ),
                const SizedBox(height: 4),
                Text(
                  isFailure
                      ? context.l10n.verificationCheckFailedBody
                      : context.l10n.verificationCheckingStatusBody,
                  style: context.typeRoles.bodyDense.copyWith(
                    color: scheme.onSurface,
                  ),
                ),
                if (isFailure) ...[
                  const SizedBox(height: 8),
                  TextButton.icon(
                    onPressed: () => ref
                        .read(userVerificationNotifierProvider.notifier)
                        .retry(),
                    icon: const Icon(Icons.refresh, size: AppIconSize.action),
                    label: Text(context.l10n.retryAction),
                  ),
                ],
              ],
            ),
          ),
        ],
      ),
    );
  }

  Widget _buildInstructionsSection() {
    return Card(
      child: Padding(
        padding: const EdgeInsets.all(AppMetrics.p16),
        child: Column(
          crossAxisAlignment: CrossAxisAlignment.start,
          children: [
            Row(
              children: [
                Icon(
                  Icons.description_outlined,
                  color: Theme.of(context).colorScheme.primary,
                ),
                const SizedBox(width: 8),
                Expanded(
                  child: Text(
                    context.l10n.verificationRequiredDocsTitle,
                    // Section header role (canonical map: section → titleMedium).
                    // This used to be s16 here and s18 two sections below.
                    style: Theme.of(context).textTheme.titleMedium,
                  ),
                ),
              ],
            ),
            const SizedBox(height: 16),
            _buildInstructionItem(
              Icons.credit_card,
              context.l10n.verificationKtpPhoto,
              context.l10n.verificationKtpHint,
            ),
            const SizedBox(height: 12),
            _buildInstructionItem(
              Icons.face,
              context.l10n.verificationSelfiePhoto,
              context.l10n.verificationSelfieHint,
            ),
            const SizedBox(height: 12),
            _buildInstructionItem(
              Icons.badge,
              context.l10n.verificationFullName,
              context.l10n.verificationAsOnKtp,
            ),
            const SizedBox(height: 12),
            _buildInstructionItem(
              Icons.numbers,
              context.l10n.verificationNik,
              context.l10n.verificationNikDesc,
            ),
          ],
        ),
      ),
    );
  }

  Widget _buildInstructionItem(
    IconData icon,
    String title,
    String description,
  ) {
    return Row(
      children: [
        Container(
          padding: const EdgeInsets.all(AppMetrics.p8),
          decoration: BoxDecoration(
            color: Theme.of(context).colorScheme.primary.withValues(alpha: 0.1),
            shape: BoxShape.circle,
          ),
          child: Icon(
            icon,
            size: AppIconSize.action,
            color: Theme.of(context).colorScheme.primary,
          ),
        ),
        const SizedBox(width: 12),
        Expanded(
          child: Column(
            crossAxisAlignment: CrossAxisAlignment.start,
            children: [
              Text(
                title,
                style: TextStyle(
                  fontWeight: FontWeight.w600,
                  color: Theme.of(context).colorScheme.onSurface,
                ),
              ),
              Text(
                description,
                style: context.typeRoles.labelMicro.copyWith(
                  color: Theme.of(context).colorScheme.onSurfaceVariant,
                ),
              ),
            ],
          ),
        ),
      ],
    );
  }

  Widget _buildPersonalInfoSection() {
    return Column(
      crossAxisAlignment: CrossAxisAlignment.start,
      children: [
        Text(
          context.l10n.verificationPersonalInfoTitle,
          style: Theme.of(context).textTheme.titleMedium,
        ),
        const SizedBox(height: 16),
        AppTextField(
          controller: _fullNameController,
          labelText: context.l10n.verificationFullName,
          hintText: context.l10n.verificationAsOnKtp,
          prefixIcon: Icons.person,
          validator: (value) {
            if (value == null || value.isEmpty) {
              return context.l10n.verificationNameRequired;
            }
            if (value.length < 3) {
              return context.l10n.verificationNameMinLength;
            }
            return null;
          },
        ),
        const SizedBox(height: 16),
        AppTextField(
          controller: _nikController,
          labelText: context.l10n.verificationNik,
          hintText: context.l10n.verificationNikHint,
          prefixIcon: Icons.badge,
          keyboardType: TextInputType.number,
          maxLength: CanonicalNikValidator.length,
          // A numeric keyboard is not enforcement: paste/automation can still
          // deliver letters and separators. Strip them at the input edge; the
          // Form validator below rejects anything that is still not exactly
          // 16 digits.
          inputFormatters: [FilteringTextInputFormatter.digitsOnly],
          validator: (value) {
            if (value == null || value.trim().isEmpty) {
              return context.l10n.verificationNikRequired;
            }
            if (!CanonicalNikValidator.isValid(value)) {
              return context.l10n.verificationNikInvalid;
            }
            return null;
          },
        ),
      ],
    );
  }

  Widget _buildKtpUploadSection() {
    return Column(
      crossAxisAlignment: CrossAxisAlignment.start,
      children: [
        Text(
          context.l10n.verificationKtpPhoto,
          style: Theme.of(context).textTheme.titleMedium,
        ),
        const SizedBox(height: 8),
        IdentityCaptureFrame(
          kind: IdentityCaptureKind.ktp,
          icon: Icons.camera_alt,
          title: context.l10n.verificationKtpCaptureTitle,
          hint: context.l10n.verificationKtpCaptureHint,
          image: _ktpImage,
          onTap: _captureKtp,
          onClear: () {
            setState(() {
              _ktpImage = null;
              _ktpStorageKey = null;
            });
          },
        ),
      ],
    );
  }

  Widget _buildSelfieUploadSection() {
    return Column(
      crossAxisAlignment: CrossAxisAlignment.start,
      children: [
        Text(
          context.l10n.verificationSelfieSectionTitle,
          style: Theme.of(context).textTheme.titleMedium,
        ),
        const SizedBox(height: 4),
        Text(
          context.l10n.verificationSelfieInstruction,
          style: context.typeRoles.labelMicro.copyWith(
            color: Theme.of(context).colorScheme.onSurfaceVariant,
          ),
        ),
        const SizedBox(height: 8),
        IdentityCaptureFrame(
          kind: IdentityCaptureKind.selfie,
          icon: Icons.face,
          title: context.l10n.verificationSelfieCaptureTitle,
          hint: context.l10n.verificationSelfieHint,
          image: _selfieImage,
          onTap: _captureSelfie,
          onClear: () {
            setState(() {
              _selfieImage = null;
              _selfieStorageKey = null;
            });
          },
        ),
      ],
    );
  }

  Widget _buildSubmitButton(UserVerificationState state, AuthUser user) {
    // Completeness gate reads controller values only — never Form.validate(),
    // which would push untouched fields into the error state on every build.
    // Formal validation (name length, NIK digits) runs in _submitVerification.
    final hasKtp = _ktpImage != null;
    final hasSelfie = _selfieImage != null;
    // `!_isUploading` is essential: without it the button stays enabled during
    // the KTP/selfie upload phase and a second tap would re-enter the flow.
    final canSubmit =
        _isFormComplete &&
        hasKtp &&
        hasSelfie &&
        !state.isLoading &&
        !_isUploading;
    final scheme = Theme.of(context).colorScheme;

    return SizedBox(
      width: double.infinity,
      child: ElevatedButton(
        onPressed: canSubmit ? () => _submitVerification(user) : null,
        // Enabled/disabled fill and the label ink come from the button theme —
        // the screen must not re-decide them (same rule as the auction CTA).
        style: ElevatedButton.styleFrom(
          padding: const EdgeInsets.symmetric(vertical: AppMetrics.p16),
        ),
        child: _isUploading || state.isLoading
            ? Row(
                mainAxisAlignment: MainAxisAlignment.center,
                children: [
                  SizedBox(
                    width: 20,
                    height: 20,
                    child: CircularProgressIndicator(
                      strokeWidth: 2,
                      color: scheme.onPrimary,
                    ),
                  ),
                  const SizedBox(width: 12),
                  Text(context.l10n.verificationProcessing),
                ],
              )
            : Text(context.l10n.verificationSubmitAction),
      ),
    );
  }

  Widget _buildDocumentsSection(UserVerificationState state) {
    return Column(
      crossAxisAlignment: CrossAxisAlignment.start,
      children: [
        Text(
          context.l10n.verificationUploadedDocsTitle,
          style: Theme.of(context).textTheme.titleMedium,
        ),
        const SizedBox(height: 12),
        ...state.documents.map((doc) {
          final status = (doc['status'] as String?) ?? '';
          return Card(
            child: ListTile(
              leading: Icon(
                Icons.description,
                color: _documentStatusColor(status),
              ),
              title: Text(
                _getDocumentTypeLabel((doc['document_type'] as String?) ?? ''),
              ),
              subtitle: Text(_getDocumentStatusLabel(status)),
              trailing: null,
            ),
          );
        }),
      ],
    );
  }

  String _getDocumentTypeLabel(String type) {
    switch (type.toLowerCase()) {
      case 'identity_ktp':
        return context.l10n.verificationDocumentKtp;
      case 'identity_selfie':
        return context.l10n.verificationDocumentSelfieKtp;
      default:
        return type;
    }
  }

  /// Document status is derived by the backend from the user verification
  /// lifecycle (single review authority) and therefore uses the same 8-state
  /// vocabulary as the account banner.
  String _getDocumentStatusLabel(String status) {
    final l10n = context.l10n;
    switch (status.toLowerCase()) {
      case 'approved':
        return l10n.verificationStatusApproved;
      case 'rejected':
        return l10n.verificationStatusRejected;
      case 'pending_review':
        return l10n.verificationStatusPendingReview;
      case 'needs_resubmission':
        return l10n.verificationStatusNeedsResubmission;
      case 'suspended':
        return l10n.verificationStatusSuspended;
      case 'revoked':
        return l10n.verificationStatusRevoked;
      case 'under_investigation':
        return l10n.verificationStatusUnderInvestigation;
      case 'not_submitted':
        return l10n.verificationStatusNotSubmitted;
      default:
        return status;
    }
  }

  Color _documentStatusColor(String status) {
    switch (status.toLowerCase()) {
      case 'approved':
        return context.statusColors.success;
      case 'rejected':
      case 'suspended':
      case 'revoked':
        return context.statusColors.error;
      default:
        return context.statusColors.warning;
    }
  }

  Future<void> _captureKtp() async {
    final result = await Navigator.push<String?>(
      context,
      MaterialPageRoute(builder: (context) => const KtpCameraScreen()),
    );

    if (result != null) {
      setState(() {
        _ktpImage = File(result);
        _ktpStorageKey = null;
      });
    }
  }

  Future<void> _captureSelfie() async {
    final result = await Navigator.push<String?>(
      context,
      MaterialPageRoute(builder: (context) => const SelfieCameraScreen()),
    );

    if (result != null) {
      setState(() {
        _selfieImage = File(result);
        _selfieStorageKey = null;
      });
    }
  }

  Future<void> _submitVerification(AuthUser user) async {
    if (!_formKey.currentState!.validate()) return;
    if (_ktpImage == null) {
      AppSnackBar.showError(
        context,
        context.l10n.verificationKtpRequired,
      );
      return;
    }
    if (_selfieImage == null) {
      AppSnackBar.showError(
        context,
        context.l10n.verificationSelfieRequired,
      );
      return;
    }

    // RE-ENTRY GUARD: an upload is already in flight — never start a second.
    if (_isUploading) return;

    // SUBMISSION SNAPSHOT: capture name/NIK BEFORE the document uploads so an
    // edit during upload cannot change the KYC that is actually submitted.
    final fullNameSnapshot = _fullNameController.text.trim();
    final nationalIdSnapshot = _nikController.text.trim();

    setState(() => _isUploading = true);

    try {
      final s3Service = ref.read(s3ServiceProvider);

      // Upload KTP via backend-issued presigned PUT URL — returns storage_key only.
      final ktpResult = await s3Service.uploadKYCDocument(
        _ktpImage!,
        'identity_ktp',
      );
      if (ktpResult.isError || ktpResult.data == null) {
        if (mounted) {
          AppSnackBar.showError(
            context,
            mediaUploadFailureMessage(
              context.l10n,
              mediaUploadFailureFromCode(ktpResult.error),
            ),
          );
        }
        return;
      }
      _ktpStorageKey = ktpResult.data!;

      // Upload selfie via backend-issued presigned PUT URL — returns storage_key only.
      final selfieResult = await s3Service.uploadKYCDocument(
        _selfieImage!,
        'identity_selfie',
      );
      if (selfieResult.isError || selfieResult.data == null) {
        if (mounted) {
          AppSnackBar.showError(
            context,
            mediaUploadFailureMessage(
              context.l10n,
              mediaUploadFailureFromCode(selfieResult.error),
            ),
          );
        }
        return;
      }
      _selfieStorageKey = selfieResult.data!;

      // Submit KYC (both documents atomic)
      final success = await ref
          .read(userVerificationNotifierProvider.notifier)
          .submitKYC(
            fullName: fullNameSnapshot,
            nationalId: nationalIdSnapshot,
            ktpStorageKey: _ktpStorageKey!,
            selfieStorageKey: _selfieStorageKey!,
          );

      if (!mounted) return;

      if (success) {
        AppSnackBar.showSuccess(
          context,
          context.l10n.verificationSubmitSuccess,
        );
        setState(() {
          _ktpImage = null;
          _ktpStorageKey = null;
          _selfieImage = null;
          _selfieStorageKey = null;
        });
      } else {
        await _handleVerificationFailure();
      }
    } on ApiException catch (e) {
      if (mounted) {
        await _handleApiException(e);
      }
    } catch (e) {
      if (mounted) {
        AppSnackBar.showError(
          context,
          context.l10n.verificationGenericError,
        );
      }
    } finally {
      if (mounted) {
        setState(() => _isUploading = false);
      }
    }
  }

  /// Honors the structured error code propagated from the notifier/repository.
  Future<void> _handleVerificationFailure() async {
    final state = ref.read(userVerificationNotifierProvider);
    switch (state.errorCode) {
      case 'EMAIL_VERIFICATION_REQUIRED':
        // Backend-rejection handler (defense-in-depth): the backend stays
        // the single authority for EMAIL_VERIFICATION_REQUIRED.
        if (!mounted) return;
        AppSnackBar.showError(
          context,
          context.l10n.verificationEmailRequired,
        );
        return;
      case 'ACCOUNT_SUSPENDED':
        await AppDialog.info(
          context: context,
          title: context.l10n.verificationAccountSuspendedTitle,
          message: context.l10n.verificationAccountSuspendedBody,
          closeLabel: context.l10n.close,
        );
        return;
      case 'ACCOUNT_BANNED':
        await AppDialog.info(
          context: context,
          title: context.l10n.verificationAccountBannedTitle,
          message: context.l10n.verificationAccountBannedBody,
          closeLabel: context.l10n.close,
        );
        return;
    }
    if (!mounted) return;
    AppSnackBar.showError(
      context,
      state.errorMessage ?? context.l10n.verificationSubmitFailed,
    );
  }

  Future<void> _handleApiException(ApiException e) async {
    switch (e.code) {
      case 'EMAIL_VERIFICATION_REQUIRED':
        // Backend-rejection handler (defense-in-depth): the backend stays
        // the single authority for EMAIL_VERIFICATION_REQUIRED.
        if (!mounted) return;
        AppSnackBar.showError(
          context,
          context.l10n.verificationEmailRequired,
        );
        return;
      case 'ACCOUNT_SUSPENDED':
        await AppDialog.info(
          context: context,
          title: context.l10n.verificationAccountSuspendedTitle,
          message: context.l10n.verificationAccountSuspendedBody,
          closeLabel: context.l10n.close,
        );
        return;
      case 'ACCOUNT_BANNED':
        await AppDialog.info(
          context: context,
          title: context.l10n.verificationAccountBannedTitle,
          message: context.l10n.verificationAccountBannedBody,
          closeLabel: context.l10n.close,
        );
        return;
    }
    if (!mounted) return;
    AppSnackBar.showError(context, context.l10n.verificationGenericError);
  }

  // CONTEXTUAL SUPPORT BRIDGE (Phase 2 Hardening)
  // Shows help options when verification is rejected.
  //
  // The SURFACE is the canonical [AppDialog.info]; the two navigation actions
  // (Lihat Panduan / Hubungi Support) are rendered as content actions and keep
  // their business behavior. No local dialog authority is introduced.
  void _openVerificationHelp() {
    final authState = ref.read(authControllerProvider);
    if (authState is! AuthStateAuthenticated) return;

    AppDialog.info(
      context: context,
      title: context.l10n.verificationHelpTitle,
      closeLabel: context.l10n.close,
      content: Column(
        mainAxisSize: MainAxisSize.min,
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          Text(
            context.l10n.verificationHelpBody,
            style: context.typeRoles.bodyDense,
          ),
          const SizedBox(height: 16),
          Text(
            context.l10n.verificationHelpTipKtp,
            style: context.typeRoles.bodyDense,
          ),
          Text(
            context.l10n.verificationHelpTipName,
            style: context.typeRoles.bodyDense,
          ),
          Text(
            context.l10n.verificationHelpTipNik,
            style: context.typeRoles.bodyDense,
          ),
          const SizedBox(height: 16),
          Builder(
            builder: (dialogContext) => Column(
              crossAxisAlignment: CrossAxisAlignment.stretch,
              children: [
                ElevatedButton(
                  onPressed: () {
                    Navigator.of(dialogContext).pop();
                    // Navigate to Help Center with verification category
                    context.push(RoutePaths.helpCategoryPath('verification'));
                  },
                  child: Text(context.l10n.verificationSeeGuide),
                ),
                TextButton(
                  onPressed: () {
                    Navigator.of(dialogContext).pop();
                    // Open support chat with verification category
                    showPreChatFormRefactored(
                      context,
                      userId: authState.user.id,
                      userName: authState.user.username,
                      userAvatar: authState.user.avatarUrl,
                    );
                  },
                  child: Text(context.l10n.orderContactSupport),
                ),
              ],
            ),
          ),
        ],
      ),
    );
  }
}
