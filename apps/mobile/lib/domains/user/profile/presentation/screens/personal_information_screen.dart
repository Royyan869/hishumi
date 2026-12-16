import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:hishumi/core/core.dart';
import 'package:hishumi/shared/shared.dart';
import 'package:hishumi/shared/helpers/canonical_phone_validator.dart';
import 'package:hishumi/domains/user/profile/presentation/widgets/personal_information_section.dart';
import 'package:hishumi/domains/user/profile/presentation/widgets/phone_verification_dialog.dart';
import 'package:hishumi/domains/user/profile/presentation/shared/shared.dart';
import 'package:hishumi/domains/user/profile/profile.dart'
    show phoneVerificationServiceProvider;

/// Personal Information Screen (Refactored)
///
/// Demonstrates applying Auth Form Pattern to non-auth screens.
///
/// ## Architecture Principles:
/// - Screen-level UI state managed by ProfileFormController
/// - Async verification state managed at widget level (not controller)
/// - Form validation handled by Flutter Form + widget validators
///
/// @see REFACTOR_UI.md section 11 for non-auth form guidelines
class PersonalInformationScreen extends ConsumerStatefulWidget {
  const PersonalInformationScreen({super.key});

  @override
  ConsumerState<PersonalInformationScreen> createState() =>
      _PersonalInformationScreenState();
}

class _PersonalInformationScreenState
    extends ConsumerState<PersonalInformationScreen> {
  final _formKey = GlobalKey<FormState>();
  late final ProfileFormController _controller;

  final _phoneController = TextEditingController();

  // Widget-level async verification state (per architecture pattern)
  // These are NOT in controller because they represent async operation results
  bool _isEmailVerified = false;
  bool _isPhoneVerified = false;
  DateTime? _phoneVerifiedAt;

  @override
  void initState() {
    super.initState();
    _controller = ProfileFormController.personalInformation();
    _setupRealtimeListeners();
    _loadUserData();
  }

  void _setupRealtimeListeners() {
    ref.listenManual(authControllerProvider, (previous, next) {
      if (next is AuthStateAuthenticated) {
        if (mounted) {
          setState(() {
            _isEmailVerified = next.emailVerified;
            _isPhoneVerified = next.user.isPhoneVerified ?? false;
          });
        }
      }
    });
  }

  @override
  void dispose() {
    _phoneController.dispose();
    _controller.dispose();
    super.dispose();
  }

  Future<void> _loadUserData() async {
    final authState = ref.read(authControllerProvider);

    if (authState is AuthStateAuthenticated) {
      final user = authState.user;

      // Load existing data (data state, not UI state)
      setState(() {
        _phoneController.text = user.phoneNumber ?? '';
        _isEmailVerified = authState.emailVerified;
        _isPhoneVerified = user.isPhoneVerified ?? false;
      });
    }
  }

  Future<void> _verifyPhone() async {
    final phoneNumber = _phoneController.text.trim();

    if (phoneNumber.isEmpty) {
      if (mounted) {
        AppSnackBar.showError(context, context.l10n.personalPhoneRequired);
      }
      return;
    }

    final cleanedPhone = phoneNumber.replaceAll(RegExp(r'[\s-]'), '');
    if (!CanonicalPhoneValidator.isValid(cleanedPhone)) {
      if (mounted) {
        AppSnackBar.showError(context, context.l10n.personalPhoneInvalid);
      }
      return;
    }

    final authState = ref.read(authControllerProvider);
    if (authState is! AuthStateAuthenticated) {
      if (mounted) {
        AppSnackBar.showError(context, context.l10n.personalSessionInvalid);
      }
      return;
    }

    // SAVE-FIRST GATE (Owner canonical): OTP may only verify the number that is
    // already stored. The latest controller value and the latest auth snapshot
    // are read on every tap — never a cached dialog value.
    final storedPhone = authState.user.phoneNumber;
    if (storedPhone == null ||
        storedPhone.trim().isEmpty ||
        !_samePhoneNumber(phoneNumber, storedPhone)) {
      if (mounted) {
        AppSnackBar.showInfo(context, context.l10n.personalSaveBeforeVerify);
      }
      return;
    }

    if (_isPhoneVerified) {
      if (mounted) {
        AppSnackBar.showSuccess(
          context,
          context.l10n.personalPhoneVerifiedAlready,
        );
      }
      return;
    }

    if (!mounted) return;
    final success = await PhoneVerificationDialog.show(
      context: context,
      phoneNumber: phoneNumber,
      onSuccess: () {
        setState(() {
          _isPhoneVerified = true;
          _phoneVerifiedAt = DateTime.now();
        });
        if (mounted) {
          AppSnackBar.showSuccess(
            context,
            context.l10n.personalPhoneVerifiedSuccess,
          );
        }
      },
    );

    if (success && mounted) {
      setState(() {
        _isPhoneVerified = true;
        _phoneVerifiedAt = DateTime.now();
      });
    }
  }

  /// Uses the existing E.164 normalizer owned by the phone verification
  /// service. No second phone-format authority is introduced.
  bool _samePhoneNumber(String input, String stored) {
    final service = ref.read(phoneVerificationServiceProvider);
    return service.formatPhoneNumber(input) ==
        service.formatPhoneNumber(stored);
  }

  Future<void> _savePersonalInformation() async {
    if (!_formKey.currentState!.validate()) {
      return;
    }

    _controller.setLoading(true);

    try {
      final authState = ref.read(authControllerProvider);
      if (authState is! AuthStateAuthenticated) {
        throw Exception('User not authenticated');
      }

      // SUBMISSION SNAPSHOT: read the phone value BEFORE the save await so
      // editing the phone field mid-flow cannot change the phone that is sent.
      final phoneValue = _phoneController.text.trim();

      // Save Phone (if changed)
      if (phoneValue.isNotEmpty && phoneValue != authState.user.phoneNumber) {
        // Stage 4D: the save path must respect the canonical phone format
        // authority just like the verify path does. Reject invalid formats
        // before they reach the backend instead of persisting garbage.
        if (!CanonicalPhoneValidator.isValid(phoneValue)) {
          if (mounted) {
            AppSnackBar.showError(context, context.l10n.personalPhoneInvalid);
          }
          return;
        }
        final authController = ref.read(authControllerProvider.notifier);
        final success = await authController.updateProfile(
          phoneNumber: phoneValue,
        );

        if (!success) {
          throw Exception('Failed to save phone number');
        }
      }

      if (!mounted) return;

      _controller.showSuccess(context.l10n.personalInfoSaved);

      // Wait for animation then navigate back
      await Future.delayed(AppMotion.slow);
      if (mounted) {
        Navigator.of(context).pop();
      }
    } catch (e) {
      if (!mounted) return;
      _controller.showError(
        context.l10n.personalInfoSaveFailed('${e.toString()}'),
      );
    } finally {
      if (mounted) {
        _controller.setLoading(false);
      }
    }
  }

  @override
  Widget build(BuildContext context) {
    final authState = ref.watch(authControllerProvider);

    return Scaffold(
      appBar: AppBarCustom(title: context.l10n.settingsPersonalInfoTitle),
      // Bottom-inset authority: the persistent Save CTA lives in
      // [BottomActionBar] (Scaffold.bottomNavigationBar), which owns the
      // system + keyboard insets exactly once — so the body carries no
      // SafeArea and no bottom clearance of its own.
      body: ProfileStateView(
        isLoading: _controller.isLoading,
        error: _controller.errorMessage,
        success: _controller.successMessage,
        onErrorDismiss: _controller.clearError,
        onSuccessDismiss: _controller.clearSuccess,
        content: Form(
          key: _formKey,
          child: ListView(
            padding: const EdgeInsets.all(AppMetrics.p16),
            children: [
              // Contact Information Section
              PersonalInformationSection(
                email: authState is AuthStateAuthenticated
                    ? authState.user.email
                    : '',
                emailVerified: _isEmailVerified,
                phoneController: _phoneController,
                phoneVerified: _isPhoneVerified,
                phoneVerifiedAt: _phoneVerifiedAt,
                onVerifyPhone: _verifyPhone,
              ),
            ],
          ),
        ),
      ),
      bottomNavigationBar: BottomActionBar(
        primary: BottomBarAction(
          label: context.l10n.personalSaveChanges,
          onPressed: _controller.isLoading ? null : _savePersonalInformation,
          isLoading: _controller.isLoading,
        ),
      ),
    );
  }
}
