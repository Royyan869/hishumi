import 'package:flutter/gestures.dart';
import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:go_router/go_router.dart';
import 'package:hishumi/core/core.dart';
import 'package:hishumi/shared/shared.dart';
import 'package:hishumi/shared/helpers/canonical_email_validator.dart';
import 'package:hishumi/shared/helpers/canonical_password_policy.dart';
import 'package:hishumi/shared/helpers/canonical_password_match.dart';
import 'package:hishumi/shared/presentation/labels/validation_failure_labels.dart';
import 'package:hishumi/domains/user/identity/authentication/presentation/shared/shared.dart';
import 'package:hishumi/domains/user/profile/data/datasources/user_api_datasource.dart';
import '../widgets/username_field.dart';
import '../utils/auth_failure_labels.dart';

/// Sign Up Screen - State-Driven Refactor
///
/// Features:
/// - Uses AuthFormController for state management (no local booleans)
/// - Uses shared widgets (AppTextField, AuthPasswordField, etc.)
/// - Async validation stays at widget level (UsernameField)
/// - Password strength indicator as inline widget
/// - Clean separation: UI state in controller, field validation in widgets
///
/// ## State Flow
/// 1. User fills form → fields validate at widget level
/// 2. Form validated via Form.validate()
/// 3. Loading state during API call
/// 4. Success → navigate to home
/// 5. Error → show inline error via AuthStateView
class SignUpScreen extends ConsumerStatefulWidget {
  const SignUpScreen({super.key});

  @override
  ConsumerState<SignUpScreen> createState() => _SignUpScreenState();
}

class _SignUpScreenState extends ConsumerState<SignUpScreen>
    with TickerProviderStateMixin {
  final _formKey = GlobalKey<FormState>();
  final _usernameController = TextEditingController();
  final _emailController = TextEditingController();
  final _passwordController = TextEditingController();
  final _confirmPasswordController = TextEditingController();

  late final AuthFormController _controller;
  late final TapGestureRecognizer _termsRecognizer;
  late AnimationController _animationController;
  late Animation<double> _fadeAnimation;
  late Animation<Offset> _slideAnimation;

  // Username validation state (widget-level, not in controller).
  // Availability (taken/reserved) is backend authority and is surfaced at
  // submission; the form only gates on LOCAL format validity.
  bool _isUsernameValid = false;

  // Backend's canonical username rejection (USERNAME_TAKEN / RESERVED /
  // INVALID_FORMAT) from the LATEST exchange — rendered INLINE under the
  // username field with the SAME message mapping the complete-profile screen
  // uses. One language, one authority. Cleared as soon as the user edits.
  String? _backendUsernameError;

  // Firebase duplicate-email error (email-already-in-use) — the canonical
  // Firebase signal for "email ini sudah terdaftar dengan Google". Rendered
  // INLINE under the email field so the user stays on /auth/sign-up (router
  // allows /auth for unauthenticated: app_router.dart:230) and never gets a
  // fake "Account created" snackbar + bounce to /welcome.
  String? _backendEmailError;

  @override
  void initState() {
    super.initState();

    // Initialize controller for sign up form
    _controller = AuthFormController.signUp();
    // 3A: the Terms label opens the readable document before agreement.
    // The route is allowlisted for unauthenticated visitors (app_router),
    // so this works from the signup form; no login required to read.
    _termsRecognizer = TapGestureRecognizer()..onTap = _openTerms;

    // Readiness is parent-level: every field that participates in _isFormValid
    // must rebuild the parent when it changes. Password already listens via the
    // strength indicator; email and confirm-password need their own listeners
    // or the CTA can stay disabled after the last field is completed.
    _emailController.addListener(_onEmailChanged);
    _confirmPasswordController.addListener(_onConfirmPasswordChanged);

    // Add listener to password controller for strength indicator updates
    _passwordController.addListener(_onPasswordChanged);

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
    _passwordController.removeListener(_onPasswordChanged);
    _emailController.removeListener(_onEmailChanged);
    _confirmPasswordController.removeListener(_onConfirmPasswordChanged);
    _animationController.dispose();
    _usernameController.dispose();
    _emailController.dispose();
    _passwordController.dispose();
    _confirmPasswordController.dispose();
    _controller.dispose();
    _termsRecognizer.dispose();
    super.dispose();
  }

  /// Open the readable Terms document (no agreement implied by reading).
  void _openTerms() {
    if (mounted) context.push(RoutePaths.termsOfService);
  }

  /// Password changed callback - updates strength indicator
  void _onPasswordChanged() {
    setState(() {});
  }

  /// Username validation callback from UsernameField (widget-level)
  void _onUsernameValidationChanged(bool isValid, bool isAvailable) {
    setState(() {
      _isUsernameValid = isValid;
      // The user is correcting the choice — clear the stale rejection.
      if (_backendUsernameError != null) _backendUsernameError = null;
    });
  }

  void _onEmailChanged() {
    if (!mounted) return;
    setState(() {
      // A backend duplicate-email rejection belongs to the previous value.
      _backendEmailError = null;
    });
    _controller.clearError();
  }

  /// Confirm-password participates in [_isFormValid]; notify the parent so the
  /// CTA readiness is recomputed on every edit (the field's own match indicator
  /// rebuilds only its subtree).
  void _onConfirmPasswordChanged() {
    if (mounted) setState(() {});
  }

  /// Check if form is valid for enabling submit button
  ///
  /// Local validation establishes only username FORMAT validity. Availability
  /// (reserved / taken / final acceptance) is backend authority and is
  /// surfaced when the authenticated exchange responds — so the submit is
  /// enabled on valid format, never gated by a locally-fabricated "available".
  bool get _isFormValid {
    final hasValidUsername = _isUsernameValid;
    final hasEmail = CanonicalEmailValidator.isValid(
      _emailController.text.trim(),
    );
    final hasPassword = CanonicalPasswordPolicy.isValid(
      _passwordController.text.trim(),
    );
    final passwordsMatch = CanonicalPasswordMatch.matches(
      _confirmPasswordController.text,
      _passwordController.text,
    );
    final agreedToTerms = _controller.agreeToTerms;

    return hasValidUsername &&
        hasEmail &&
        hasPassword &&
        passwordsMatch &&
        agreedToTerms;
  }

  /// Email/Password Sign-Up - Deterministic Flow
  ///
  /// UI hanya memanggil signUpWithEmail() dan menunggu.
  /// Router akan menangani redirect secara otomatis ketika state berubah.
  /// Tidak ada check authState manual, tidak ada navigasi manual.
  Future<void> _handleSignUp() async {
    // Validate form at widget level
    if (!_formKey.currentState!.validate()) return;

    try {
      final controller = ref.read(authControllerProvider.notifier);
      final username = _usernameController.text.trim();

      // Clear stale inline errors before the attempt.
      setState(() {
        _backendUsernameError = null;
        _backendEmailError = null;
      });
      _controller.clearError();

      // Stage 1C recovery: if the Firebase account already exists and the
      // backend rejected the first username (USERNAME_TAKEN / RESERVED /
      // INVALID_FORMAT), retry ONLY the authenticated exchange with the
      // corrected username. Re-calling signUpWithEmail would recreate the
      // account and hit EMAIL_ALREADY_IN_USE.
      if (controller.hasPendingRegistration) {
        await controller.retryRegistrationUsername(username);
      } else {
        await controller.signUpWithEmail(
          email: _emailController.text.trim(),
          password: _passwordController.text.trim(),
          username: username,
        );
      }

      if (!mounted) return;

      // 1) Firebase duplicate-email is surfaced via AuthState.error
      // ("Email ini sudah terdaftar..."). This is the canonical signal that
      // Firebase already rejected `createUserWithEmailAndPassword` — the
      // email belongs to a Google identity. Stay on this form, render INLINE,
      // never show the fake success snackbar and never let the router drift
      // to /welcome (app_router.dart:230 keeps /auth for unauthenticated).
      final authState = ref.read(authControllerProvider);
      if (authState is AuthStateError) {
        final msg = authFailureMessage(context.l10n, authState.failure);
        setState(() => _backendEmailError = msg);
        _controller.showError(msg);
        return;
      }

      // 2) Canonical username rejection: the exchange was refused and the session
      // returned to this form with the pending registration intact. Surface
      // the backend's message INLINE (same wording as complete-profile) —
      // never a silent bounce, never a fake success snackbar.
      final rejection = controller.lastRegistrationUsernameError;
      setState(
        () => _backendUsernameError = rejection == null
            ? null
            : registrationUsernameFailureMessage(context.l10n, rejection),
      );
      if (rejection != null) return;

      // 3) Pending verification → router will move to /auth/verify-email.
      // Only show the success snackbar when we actually parked there.
      final parkedState = ref.read(authControllerProvider);
      if (parkedState is AuthStatePendingEmailVerification) {
        AppSnackBar.showSuccess(
          context,
          context.l10n.accountCreatedVerifyEmailSent,
        );
        return;
      }
      // Any other state (degraded/backendFailure) is already surfaced by
      // AuthStateView / the banner below — don't fake success.
      if (parkedState is AuthStateBackendFailure ||
          parkedState is AuthStateBackendUnavailable) {
        return;
      }
      // Fallback: if we somehow landed in authenticated (re-provisioned
      // verified identity), let the router handle the redirect silently.
    } catch (e) {
      if (mounted) {
        _controller.showError(context.l10n.registrationFailedTryAgain);
      }
    }
    // _controller.setLoading(false) dihapus - UI loading berdasarkan AuthState
  }

  /// Google Sign-Up - Deterministic Flow
  ///
  /// UI hanya memanggil signUpWithGoogle() dan menunggu.
  /// Router akan menangani redirect secara otomatis ketika state berubah.
  /// Tidak ada check authState manual, tidak ada navigasi manual.
  ///
  /// NO SUCCESS CELEBRATION (Owner decision): `signUpWithGoogle` is the same
  /// canonical flow as the Login screen's Google button, and the OUTCOME is
  /// not a proof of registration:
  ///   - Authenticated may be an EXISTING account logging in (not a signup);
  ///   - RequiresProfileCompletion is a registration still in progress.
  /// A "registration successful" claim cannot be proven from this surface,
  /// so none is shown. The router alone moves the user to the correct
  /// destination (Home or Complete Profile); failures keep their inline
  /// error feedback below.
  Future<void> _handleGoogleSignUp() async {
    // 3A defense-in-depth: the button is already gated on the checkbox,
    // but a programmatic call must not bypass agreement either. Surface
    // the same message the checkbox validator shows.
    if (!_controller.agreeToTerms) {
      _controller.showError(context.l10n.mustAgreeTerms);
      return;
    }
    try {
      await ref
          .read(authControllerProvider.notifier)
          .signUpWithGoogle(termsAcceptedVersion: kTermsDocumentVersion);
      // Router menangani redirect berdasarkan AuthState hasil flow kanonis.
    } catch (e) {
      if (mounted) {
        _controller.showError(context.l10n.googleSignUpFailedTryAgain);
      }
    }
    // _controller.setLoading(false) dihapus - UI loading berdasarkan AuthState
  }

  void _navigateToSignIn() {
    ref.navigation.navigateToSignIn();
  }

  @override
  Widget build(BuildContext context) {
    final scheme = Theme.of(context).colorScheme;

    // 🔒 DETERMINISTIC: Watch auth state untuk loading, bukan local controller
    // Ini memastikan UI sinkron dengan actual auth flow
    final authState = ref.watch(authControllerProvider);
    final isAuthLoading =
        authState is AuthStateLoading ||
        authState is AuthStateSyncingWithBackend;

    // Surface backend-rejected registration username errors (USERNAME_TAKEN,
    // USERNAME_RESERVED, USERNAME_INVALID_FORMAT, USERNAME_IMMUTABLE) inline on
    // the form so the user can correct the username. AppAuthStatus for these
    // resolves to degraded (no redirect), keeping the user on this screen.
    String? authBackendError;
    if (authState is AuthStateBackendFailure) {
      authBackendError = context.l10n.authLoginFailed;
    } else if (authState is AuthStateBackendUnavailable) {
      // Transport/5xx: the registration could not reach the backend. This is
      // NOT an identity or validation failure — show the connectivity copy.
      authBackendError = context.l10n.authServerUnavailable;
    } else if (authState is AuthStateError) {
      // Firebase duplicate-email lands here (sign_up_repository → AuthState.error).
      // Render it in the same banner so a headless error never looks like a
      // silent bounce to /welcome; the inline email field below also shows it.
      authBackendError = authFailureMessage(context.l10n, authState.failure);
    }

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
                child: Form(
                  key: _formKey,
                  child: Column(
                    crossAxisAlignment: CrossAxisAlignment.stretch,
                    children: [
                      // Header - uses shared widget
                      AuthHeader.animated(
                        title: context.l10n.createAccount,
                        subtitle: context.l10n.joinCommunityToday,
                        fadeAnimation: _fadeAnimation,
                        slideAnimation: _slideAnimation,
                      ),

                      // Inline banner for backend-rejected registration username
                      // (USERNAME_TAKEN / USERNAME_RESERVED / USERNAME_INVALID_FORMAT /
                      // USERNAME_IMMUTABLE). Keeps the form visible so the user can
                      // correct the username and resubmit.
                      if (authBackendError != null) ...[
                        const SizedBox(height: AppMetrics.heroToContent),
                        AuthStateBanner(error: authBackendError),
                      ],

                      // State-driven view for error/loading
                      AuthStateView(
                        isLoading: isAuthLoading || _controller.isLoading,
                        error: _controller.errorMessage,
                        content: _buildForm(),
                      ),

                      const SizedBox(height: AppMetrics.contentToFooter),

                      // Navigation to sign in
                      _buildNavigation(),
                    ],
                  ),
                ),
              );
            },
          ),
        ),
      ),
    );
  }

  /// Form content - shown when not loading/error
  Widget _buildForm() {
    return Column(
      children: [
        // Username field - has async validation at widget level.
        // A backend rejection (USERNAME_TAKEN / RESERVED) is a FIELD error and
        // rides the canonical error slot (owner decision 2026-10-05).
        UsernameField(
          controller: _usernameController,
          onValidationChanged: _onUsernameValidationChanged,
          errorText: _backendUsernameError,
          enabled: !_controller.isLoading,
        ),

        const SizedBox(height: AppMetrics.fieldGap),

        // Email field — clears stale duplicate-email rejection on edit.
        // A backend "email already registered" rejection is a FIELD error
        // (owner decision 2026-10-05) and rides the canonical error slot.
        AppTextField.email(
          controller: _emailController,
          errorText: _backendEmailError,
          enabled: !_controller.isLoading,
          validator: (value) {
            final failure = CanonicalEmailValidator.failure(value);
            if (failure == null) return null;
            return validationFailureMessage(context.l10n, failure);
          },
        ),

        const SizedBox(height: AppMetrics.fieldGap),

        // Password field with strength indicator
        AuthPasswordField(
          controller: _passwordController,
          labelText: context.l10n.authPasswordLabel,
          hintText: context.l10n.createStrongPassword,
          enabled: !_controller.isLoading,
          isPasswordVisible: _controller.isPasswordVisible,
          onToggleVisibility: _controller.togglePasswordVisibility,
          strengthIndicator: PasswordStrengthIndicator(
            password: _passwordController.text,
          ),
          textInputAction: TextInputAction.next,
          validator: (value) {
            if (value == null || value.isEmpty) {
              return context.l10n.passwordRequired;
            }
            // Canonical HiShumi password policy (min 8 + upper + lower + digit).
            final failure = CanonicalPasswordPolicy.failure(value);
            if (failure == null) return null;
            return validationFailureMessage(context.l10n, failure);
          },
        ),

        const SizedBox(height: AppMetrics.fieldGap),

        // Confirm password field with match indicator
        AuthConfirmPasswordField(
          controller: _confirmPasswordController,
          passwordController: _passwordController,
          enabled: !_controller.isLoading,
          isVisible: _controller.isConfirmPasswordVisible,
          onToggleVisibility: _controller.toggleConfirmPasswordVisibility,
          validator: (value) {
            final failure = CanonicalPasswordMatch.failure(
              value,
              _passwordController.text,
            );
            if (failure == null) return null;
            return validationFailureMessage(context.l10n, failure);
          },
        ),

        const SizedBox(height: AppMetrics.fieldGap),

        // Terms checkbox
        _buildTermsCheckbox(),

        const SizedBox(height: AppMetrics.formToCta),

        // Sign up button
        AuthButton.primary(
          text: context.l10n.createAccount,
          isLoading: _controller.isLoading,
          isEnabled: _isFormValid,
          onPressed: _handleSignUp,
        ),

        // Divider
        const AuthDivider(),

        // Google sign up button — 3A: the same agreement gate as email
        // signup. A new Google user cannot be created without the
        // in-session acceptance the backend enforces, so the button stays
        // disabled until the checkbox is on (never a silent bypass).
        AuthButton.social(
          icon: Icons.account_circle,
          text: context.l10n.signUpWithGoogle,
          isEnabled: _controller.agreeToTerms,
          onPressed: _handleGoogleSignUp,
        ),
      ],
    );
  }

  /// Terms and conditions checkbox
  Widget _buildTermsCheckbox() {
    final scheme = Theme.of(context).colorScheme;
    return FormField<bool>(
      initialValue: _controller.agreeToTerms,
      validator: (value) {
        if (!_controller.agreeToTerms) {
          return context.l10n.mustAgreeTerms;
        }
        return null;
      },
      builder: (formFieldState) {
        return Column(
          crossAxisAlignment: CrossAxisAlignment.start,
          children: [
            MergeSemantics(
              child: Row(
                crossAxisAlignment: CrossAxisAlignment.start,
                children: [
                  Checkbox(
                    value: _controller.agreeToTerms,
                    onChanged: _controller.isLoading
                        ? null
                        : (value) {
                            // Rebuild the parent so both CTAs recompute
                            // their agreement gate immediately.
                            setState(() {
                              _controller.setAgreeToTerms(value ?? false);
                            });
                            formFieldState.didChange(value);
                          },
                  ),
                  Expanded(
                    child: Padding(
                      padding: const EdgeInsets.only(top: AppMetrics.p12),
                      child: Text.rich(
                        TextSpan(
                          text: context.l10n.iAgreeWith,
                          style: context.typeRoles.bodyDense.copyWith(
                            color: scheme.onSurface,
                          ),
                          children: [
                            // 3A: the document is readable before agreement —
                            // tapping opens the Terms screen (no login needed
                            // to read; reading implies no acceptance).
                            TextSpan(
                              text: context.l10n.termsAndConditions,
                              style: TextStyle(
                                color: scheme.primary,
                                fontWeight: FontWeight.w600,
                                decoration: TextDecoration.underline,
                              ),
                              recognizer: _termsRecognizer,
                            ),
                          ],
                        ),
                      ),
                    ),
                  ),
                ],
              ),
            ),
            if (formFieldState.hasError)
              Padding(
                padding: const EdgeInsets.only(
                  left: AppMetrics.p12,
                  top: AppMetrics.p8,
                ),
                child: Text(
                  formFieldState.errorText!,
                  style: context.typeRoles.labelMicro.copyWith(
                    color: context.statusColors.error,
                  ),
                ),
              ),
          ],
        );
      },
    );
  }

  /// Navigation to sign in link
  Widget _buildNavigation() {
    final scheme = Theme.of(context).colorScheme;
    return Row(
      mainAxisAlignment: MainAxisAlignment.center,
      children: [
        Text(
          context.l10n.alreadyHaveAccount,
          style: Theme.of(
            context,
          ).textTheme.bodyMedium?.copyWith(color: scheme.onSurfaceVariant),
        ),
        TextButton(
          onPressed: _navigateToSignIn,
          child: Text(
            context.l10n.signInAction,
            style: TextStyle(
              color: scheme.primary,
              fontWeight: FontWeight.w600,
            ),
          ),
        ),
      ],
    );
  }
}
