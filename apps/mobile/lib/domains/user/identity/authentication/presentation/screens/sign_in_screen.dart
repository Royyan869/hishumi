import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:hishumi/core/core.dart';
import 'package:hishumi/shared/shared.dart';
import 'package:hishumi/shared/helpers/canonical_email_validator.dart';
import 'package:hishumi/shared/presentation/labels/validation_failure_labels.dart';
import 'package:firebase_auth/firebase_auth.dart';
import '../shared/shared.dart';
import '../utils/auth_failure_labels.dart';

/// Sign In Screen - Golden Sample Refactor
///
/// Uses AuthFormController for UI state + shared widgets for consistency.
/// Screen only handles: controller init, submit logic, layout orchestration.
///
/// ## Architecture
/// - UI state → AuthFormController (no local booleans)
/// - Fields → AppTextField, AuthPasswordField (shared)
/// - Buttons → AuthButton (shared)
/// - Validation → Widget/Form level (controller only knows valid/invalid)
class SignInScreen extends ConsumerStatefulWidget {
  const SignInScreen({super.key});

  @override
  ConsumerState<SignInScreen> createState() => _SignInScreenState();
}

class _SignInScreenState extends ConsumerState<SignInScreen>
    with TickerProviderStateMixin {
  final _formKey = GlobalKey<FormState>();
  final _emailController = TextEditingController();
  final _passwordController = TextEditingController();

  late AnimationController _animationController;
  late Animation<double> _fadeAnimation;
  late Animation<Offset> _slideAnimation;

  // ✅ UI state via controller (no local booleans)
  late final AuthFormController _controller;

  @override
  void initState() {
    super.initState();
    _controller = AuthFormController.signIn();

    // Add listeners for form validation
    _emailController.addListener(_validateForm);
    _passwordController.addListener(_validateForm);

    _loadRememberMeState();
    _setupAnimations();
  }

  @override
  void dispose() {
    _emailController.removeListener(_validateForm);
    _passwordController.removeListener(_validateForm);
    _animationController.dispose();
    _emailController.dispose();
    _passwordController.dispose();
    _controller.dispose();
    super.dispose();
  }

  /// Validate form and update controller state
  ///
  /// Login does NOT apply the registration password policy: the user is
  /// entering an existing credential, which may legitimately predate the
  /// min-8 policy. The gate is only "canonically valid email" + "password
  /// non-empty"; Firebase is the acceptance authority for existing
  /// credentials. The email gate delegates to the canonical email authority
  /// (Stage 4D), not a weak `contains('@')` check.
  void _validateForm() {
    final hasEmail = CanonicalEmailValidator.isValid(
      _emailController.text.trim(),
    );
    final hasPassword = _passwordController.text.trim().isNotEmpty;
    _controller.setFormValid(hasEmail && hasPassword);
  }

  void _setupAnimations() {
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

  Future<void> _loadRememberMeState() async {
    // Remember-me persistence removed (AuthPersistenceService purged, Slice 1).
    // Email field starts empty; canonical session persistence is via
    // HiShumi credential (ILocalStorageService). Keep method for lifecycle
    // symmetry but as no-op.
  }

  /// Email/Password Sign-In - Deterministic Flow
  ///
  /// UI hanya memanggil signInWithEmail() dan menunggu.
  /// Router akan menangani redirect secara otomatis ketika state berubah.
  /// Tidak ada check authState manual, tidak ada navigasi manual.
  Future<void> _handleSignIn() async {
    if (!_formKey.currentState!.validate()) return;

    try {
      await ref
          .read(authControllerProvider.notifier)
          .signInWithEmail(
            email: _emailController.text.trim(),
            password: _passwordController.text.trim(),
          );

      // Jangan baca authState di sini - race condition!
      // Router akan menangani redirect ketika AuthStateAuthenticated tercapai
    } on FirebaseAuthException catch (e) {
      _showFirebaseError(e);
    }
    // _controller.setLoading(false) dihapus - UI loading berdasarkan AuthState
  }

  /// Google Sign-In - Deterministic Flow
  ///
  /// UI hanya memanggil signInWithGoogle() dan menunggu.
  /// Router akan menangani redirect secara otomatis ketika state berubah.
  /// Tidak ada check authState manual, tidak ada navigasi manual.
  Future<void> _handleGoogleSignIn() async {
    try {
      await ref.read(authControllerProvider.notifier).signInWithGoogle();

      // Jangan baca authState di sini - race condition!
      // Router akan menangani redirect ketika AuthStateAuthenticated tercapai
    } catch (e) {
      // Error sudah ditangani di repository dan controller
      // Ini hanya fallback untuk unexpected errors
      if (mounted) {
        AppSnackBar.showError(context, context.l10n.anErrorOccurred);
      }
    }
    // _controller.setLoading(false) dihapus - UI loading berdasarkan AuthState
  }

  void _showFirebaseError(FirebaseAuthException e) {
    if (!mounted) return;
    final l10n = context.l10n;
    String message = l10n.authInvalidCredentials;
    switch (e.code) {
      case 'user-not-found':
        message = l10n.authUserNotFound;
        break;
      case 'wrong-password':
        message = l10n.authWrongPassword;
        break;
      case 'invalid-email':
        message = l10n.authInvalidEmailFormat;
        break;
      case 'user-disabled':
        message = l10n.authUserDisabled;
        break;
      case 'too-many-requests':
        message = l10n.authTooManyRequests;
        break;
      case 'invalid-credential':
        message = l10n.authInvalidCredentials;
        break;
    }
    AppSnackBar.showError(context, message);
  }

  /// AUTH-2 (FAILURE VISIBILITY): Map backend terminal auth states to a
  /// user-visible message.
  ///
  /// Terminal failures after an explicit login (email OR Google) arrive as
  /// explicit AuthStates: the Google path sets [AuthStateError] directly
  /// (cancelled picker, invalid credential, account-exists guidance) and the
  /// email path maps Firebase rejections into it as well. Without this the
  /// UI showed a stopped loading spinner and no error — the "tapped Sign In
  /// but nothing happens" symptom — while the Sign-up screen (same flows,
  /// other entry point) already rendered the same state inline. One
  /// language, both entry points.
  String? _backendFailureMessage(AuthState authState) {
    if (authState is AuthStateError) {
      return authFailureMessage(context.l10n, authState.failure);
    }
    if (authState is AuthStateBackendFailure) {
      return context.l10n.authLoginFailed;
    }
    if (authState is AuthStateBackendUnavailable) {
      return context.l10n.authServerUnavailable;
    }
    return null;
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

    // AUTH-2 (FAILURE VISIBILITY): Backend terminal failures must NEVER be a
    // silent "login succeeded but nothing happens" state. Derive a visible
    // message from the explicit backend states and surface it inline with a
    // working retry (the login button stays enabled). This is state-driven —
    // no manual navigation to /home.
    final backendErrorMessage = _backendFailureMessage(authState);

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
                    // Header (shared widget)
                    AuthHeader.animated(
                      title: context.l10n.welcomeBack,
                      subtitle: context.l10n.signInSubtitle,
                      fadeAnimation: _fadeAnimation,
                      slideAnimation: _slideAnimation,
                    ),

                    // Form
                    Form(
                      key: _formKey,
                      child: Column(
                        children: [
                          // Email field (canonical generic producer)
                          AppTextField.email(
                            controller: _emailController,
                            enabled: !isAuthLoading,
                            validator: (value) {
                              final failure = CanonicalEmailValidator.failure(
                                value,
                              );
                              if (failure == null) return null;
                              return validationFailureMessage(
                                context.l10n,
                                failure,
                              );
                            },
                          ),

                          const SizedBox(height: AppMetrics.fieldGap),

                          // Password field (shared widget)
                          AuthPasswordField(
                            controller: _passwordController,
                            enabled: !isAuthLoading,
                            isPasswordVisible: _controller.isPasswordVisible,
                            onToggleVisibility:
                                _controller.togglePasswordVisibility,
                            validator: (value) {
                              if (value == null || value.isEmpty) {
                                return context.l10n.passwordRequired;
                              }
                              return null;
                            },
                          ),

                          const SizedBox(height: AppMetrics.controlGap),

                          // Remember me + Forgot password
                          Row(
                            mainAxisAlignment: MainAxisAlignment.spaceBetween,
                            children: [
                              MergeSemantics(
                                child: Row(
                                  mainAxisSize: MainAxisSize.min,
                                  children: [
                                    Checkbox(
                                      value: _controller.rememberMe,
                                      onChanged: isAuthLoading
                                          ? null
                                          : (value) {
                                              _controller.setRememberMe(
                                                value ?? false,
                                              );
                                            },
                                    ),
                                    Text(
                                      context.l10n.rememberMe,
                                      style: Theme.of(context)
                                          .textTheme
                                          .bodySmall
                                          ?.copyWith(
                                            color: scheme.onSurfaceVariant,
                                          ),
                                    ),
                                  ],
                                ),
                              ),
                              TextButton(
                                onPressed: () => ref
                                    .read(navigationHandlerProvider)
                                    .navigateToForgotPassword(),
                                child: Text(
                                  context.l10n.forgotPassword,
                                  style: TextStyle(
                                    color: scheme.primary,
                                    fontWeight: FontWeight.w500,
                                  ),
                                ),
                              ),
                            ],
                          ),
                        ],
                      ),
                    ),

                    const SizedBox(height: AppMetrics.formToCta),

                    // AUTH-2 (FAILURE VISIBILITY): Render backend errors inline
                    // so a failed login is never a silent "stuck on Login".
                    // Retry stays available: the Sign In button remains enabled.
                    if (backendErrorMessage != null) ...[
                      Container(
                        width: double.infinity,
                        padding: const EdgeInsets.all(AppMetrics.p12),
                        decoration: BoxDecoration(
                          color: scheme.error.withValues(alpha: 0.08),
                          borderRadius: BorderRadius.circular(AppShape.r12),
                          border: Border.all(color: scheme.error, width: 1),
                        ),
                        child: Row(
                          children: [
                            Icon(Icons.error_outline, color: scheme.error),
                            const SizedBox(width: AppMetrics.p12),
                            Expanded(
                              child: Text(
                                backendErrorMessage,
                                style: Theme.of(context).textTheme.bodyMedium
                                    ?.copyWith(color: scheme.onSurface),
                              ),
                            ),
                          ],
                        ),
                      ),
                      const SizedBox(height: AppMetrics.formToCta),
                    ],

                    // Sign in button (shared widget)
                    AuthButton.primary(
                      text: context.l10n.signInAction,
                      isLoading: isAuthLoading || _controller.isLoading,
                      isEnabled: _controller.isFormValid,
                      onPressed: _handleSignIn,
                    ),

                    // Divider (shared widget)
                    AuthDivider(text: context.l10n.authOrDivider),

                    // Google button (shared widget)
                    AuthButton.social(
                      icon: Icons.account_circle,
                      text: context.l10n.signInWithGoogle,
                      isEnabled: !isAuthLoading,
                      onPressed: _handleGoogleSignIn,
                    ),

                    const SizedBox(height: AppMetrics.contentToFooter),

                    // Navigation to sign up
                    Row(
                      mainAxisAlignment: MainAxisAlignment.center,
                      children: [
                        Text(
                          context.l10n.dontHaveAccount,
                          style: Theme.of(context).textTheme.bodyMedium
                              ?.copyWith(color: scheme.onSurfaceVariant),
                        ),
                        TextButton(
                          onPressed: () => ref
                              .read(navigationHandlerProvider)
                              .navigateToSignUp(),
                          child: Text(
                            context.l10n.signUpAction,
                            style: TextStyle(
                              color: scheme.primary,
                              fontWeight: FontWeight.w600,
                            ),
                          ),
                        ),
                      ],
                    ),
                  ],
                ),
              );
            },
          ),
        ),
      ),
    );
  }
}
