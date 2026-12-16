import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:hishumi/core/core.dart';
import 'package:hishumi/domains/user/identity/authentication/presentation/shared/shared.dart';
import 'package:hishumi/shared/helpers/canonical_email_validator.dart';
import 'package:hishumi/shared/presentation/labels/validation_failure_labels.dart';
import 'package:hishumi/shared/widgets/app_text_field.dart';

/// Forgot Password Screen - State-Driven Refactor
///
/// Features:
/// - Uses AuthFormController for state management (no local booleans)
/// - Uses AuthStateView for conditional rendering (no if/else blocks)
/// - Uses shared widgets (AppTextField, AuthButton, AuthHeader)
/// - Clean async state handling with controller
///
/// ## State Flow
/// 1. Initial: Show email input form
/// 2. Loading: Show loading spinner during API call
/// 3. Success: Show success view with resend option
/// 4. Error: Show error message inline
class ForgotPasswordScreen extends ConsumerStatefulWidget {
  const ForgotPasswordScreen({super.key});

  @override
  ConsumerState<ForgotPasswordScreen> createState() =>
      _ForgotPasswordScreenState();
}

class _ForgotPasswordScreenState extends ConsumerState<ForgotPasswordScreen>
    with TickerProviderStateMixin {
  final _formKey = GlobalKey<FormState>();
  final _emailController = TextEditingController();

  late final AuthFormController _controller;
  late AnimationController _animationController;
  late Animation<double> _fadeAnimation;
  late Animation<Offset> _slideAnimation;

  @override
  void initState() {
    super.initState();

    // Initialize controller for forgot password form
    _controller = AuthFormController.forgotPassword();

    // Live readiness: the CTA follows the canonical email format, matching the
    // Sign In/Sign Up forms. Form.validate() remains the submit-time guard.
    _emailController.addListener(_validateEmail);

    // Setup animations
    _animationController = AnimationController(
      duration: AppMotion.ambient,
      vsync: this,
    );

    _fadeAnimation = Tween<double>(begin: 0.0, end: 1.0).animate(
      CurvedAnimation(parent: _animationController, curve: Curves.easeInOut),
    );

    _slideAnimation =
        Tween<Offset>(begin: const Offset(0, 0.1), end: Offset.zero).animate(
          CurvedAnimation(
            parent: _animationController,
            curve: Curves.easeOutCubic,
          ),
        );

    _animationController.forward();
  }

  @override
  void dispose() {
    _animationController.dispose();
    _emailController.removeListener(_validateEmail);
    _emailController.dispose();
    _controller.dispose();
    super.dispose();
  }

  void _validateEmail() {
    _controller.setFormValid(
      CanonicalEmailValidator.isValid(_emailController.text),
    );
  }

  Future<void> _handleForgotPassword() async {
    // Validate form at widget level
    if (!_formKey.currentState!.validate()) return;

    // Update loading state via controller
    _controller.setLoading(true);

    try {
      final success = await ref
          .read(authControllerProvider.notifier)
          .resetPassword(email: _emailController.text.trim());

      if (mounted) {
        if (success) {
          // Show success - this switches AuthStateView to success state
          _controller.showSuccess(context.l10n.passwordResetEmailSent);
        } else {
          _controller.showError(context.l10n.passwordResetEmailFailed);
        }
      }
    } catch (e) {
      if (mounted) {
        _controller.showError(context.l10n.anErrorOccurred);
      }
    } finally {
      if (mounted) {
        _controller.setLoading(false);
      }
    }
  }

  void _handleResend() {
    // Clear success to go back to form
    _controller.clearSuccess();
  }

  void _navigateToSignIn() {
    ref.navigation.navigateToSignIn();
  }

  @override
  Widget build(BuildContext context) {
    final scheme = Theme.of(context).colorScheme;

    return Scaffold(
      body: Container(
        decoration: BoxDecoration(
          gradient: LinearGradient(
            begin: Alignment.topCenter,
            end: Alignment.bottomCenter,
            colors: [scheme.surfaceContainerLow, scheme.surface],
          ),
        ),
        child: SafeArea(
          child: ListenableBuilder(
            listenable: _controller,
            builder: (context, child) {
              return SingleChildScrollView(
                padding: const EdgeInsets.fromLTRB(
                  AppMetrics.p24,
                  AppMetrics.pageTop,
                  AppMetrics.p24,
                  AppMetrics.pageBottom,
                ),
                child: Column(
                  crossAxisAlignment: CrossAxisAlignment.stretch,
                  children: [
                    // Header - uses shared widget
                    AuthHeader.animated(
                      title: _controller.state.hasSuccess
                          ? context.l10n.emailSentTitle
                          : context.l10n.forgotPasswordTitle,
                      subtitle: _controller.state.hasSuccess
                          ? context.l10n.resetEmailSentSubtitle
                          : context.l10n.forgotPasswordSubtitle,
                      fadeAnimation: _fadeAnimation,
                      slideAnimation: _slideAnimation,
                      showLogo: true,
                    ),

                    // State-driven view - replaces if/else blocks
                    AuthStateView(
                      isLoading: _controller.isLoading,
                      error: _controller.errorMessage,
                      success: _controller.successMessage,
                      onErrorDismiss: _controller.clearError,
                      content: _buildForm(),
                      successWidget: _buildSuccessView(),
                    ),

                    const SizedBox(height: AppMetrics.contentToFooter),

                    // Back to sign in link
                    _buildNavigation(),
                  ],
                ),
              );
            },
          ),
        ),
      ),
    );
  }

  /// Form content - shown when not loading/success/error
  Widget _buildForm() {
    return Form(
      key: _formKey,
      child: Column(
        children: [
          // Email field - canonical generic producer
          AppTextField.email(
            controller: _emailController,
            validator: (value) {
              final failure = CanonicalEmailValidator.failure(value);
              if (failure == null) return null;
              return validationFailureMessage(context.l10n, failure);
            },
          ),

          const SizedBox(height: AppMetrics.formToCta),

          // Submit button - uses shared widget
          AuthButton.primary(
            text: context.l10n.sendResetEmail,
            isLoading: _controller.isLoading,
            isEnabled: _controller.isFormValid,
            onPressed: _handleForgotPassword,
          ),
        ],
      ),
    );
  }

  /// Success view - shown after email sent
  Widget _buildSuccessView() {
    return Column(
      children: [
        Icon(
          Icons.mark_email_read,
          size: AppIconSize.display,
          color: context.statusColors.success,
        ),
        const SizedBox(height: AppMetrics.formToCta),
        AuthButton.secondary(
          text: context.l10n.resendEmail,
          onPressed: _handleResend,
        ),
      ],
    );
  }

  /// Navigation link - always shown
  Widget _buildNavigation() {
    final scheme = Theme.of(context).colorScheme;
    return Row(
      mainAxisAlignment: MainAxisAlignment.center,
      children: [
        Text(
          context.l10n.backToPrefix,
          style: Theme.of(
            context,
          ).textTheme.bodyMedium?.copyWith(color: scheme.onSurfaceVariant),
        ),
        TextButton(
          onPressed: _navigateToSignIn,
          child: Text(
            context.l10n.signInAction,
            style: TextStyle(
              color: scheme.secondary,
              fontWeight: FontWeight.w600,
            ),
          ),
        ),
      ],
    );
  }
}
