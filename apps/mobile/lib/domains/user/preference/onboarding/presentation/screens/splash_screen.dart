import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:hishumi/core/core.dart';

/// Splash screen - Visual Only (No Auth Logic)
///
/// Features:
/// - Elegant HISHUMI branding
/// - Smooth loading animation
/// - Theme adaptive
///
/// **IMPORTANT:**
/// - NO polling - AuthController handles auth state
/// - NO manual navigation - Router redirect handles routing
/// - NO Firebase checks - AuthController authStateChanges() handles this
///
/// Router redirect logic based on AuthState:
/// - AuthStateInitial → /splash
/// - AuthStateAuthenticated → /home
/// - AuthStateUnauthenticated → /welcome
class SplashScreen extends ConsumerStatefulWidget {
  const SplashScreen({super.key});

  @override
  ConsumerState<SplashScreen> createState() => _SplashScreenState();
}

class _SplashScreenState extends ConsumerState<SplashScreen>
    with TickerProviderStateMixin {
  late AnimationController _logoController;
  late AnimationController _textController;
  late AnimationController _buttonController;

  late Animation<double> _logoFadeAnimation;
  late Animation<double> _logoScaleAnimation;
  late Animation<double> _textFadeAnimation;
  late Animation<double> _buttonFadeAnimation;

  @override
  void initState() {
    super.initState();

    _setupAnimations();
    _startAnimationSequence();
  }

  void _setupAnimations() {
    // Logo animations
    _logoController = AnimationController(
      duration: AppMotion.longest,
      vsync: this,
    );

    _logoFadeAnimation = Tween<double>(begin: 0.0, end: 1.0).animate(
      CurvedAnimation(
        parent: _logoController,
        curve: const Interval(0.0, 0.6, curve: Curves.easeOut),
      ),
    );

    // Subtle entrance: the native splash already shows the logo at full
    // size, so start near resting scale and let the fade + elastic settle
    // read as a continuation rather than a shrink-and-regrow.
    _logoScaleAnimation = Tween<double>(begin: 0.85, end: 1.0).animate(
      CurvedAnimation(
        parent: _logoController,
        curve: const Interval(0.0, 0.8, curve: Curves.elasticOut),
      ),
    );

    // Tagline animation
    _textController = AnimationController(
      duration: AppMotion.deliberate,
      vsync: this,
    );

    _textFadeAnimation = Tween<double>(begin: 0.0, end: 1.0).animate(
      CurvedAnimation(parent: _textController, curve: Curves.easeInOut),
    );

    // Loading animation
    _buttonController = AnimationController(
      duration: AppMotion.deliberate,
      vsync: this,
    );

    _buttonFadeAnimation = Tween<double>(begin: 0.0, end: 1.0).animate(
      CurvedAnimation(parent: _buttonController, curve: Curves.easeInOut),
    );
  }

  void _startAnimationSequence() async {
    // Start logo animation
    _logoController.forward();

    // Start text animation after logo
    await Future.delayed(AppMotion.deliberate);
    if (mounted) {
      _textController.forward();
    }

    // Start loading animation
    await Future.delayed(AppMotion.relaxed);
    if (mounted) {
      _buttonController.forward();
    }

    // Navigation is handled by Router redirect based on AuthState
    // - AuthController emits state changes via authStateChanges()
    // - goRouterProvider watches authControllerProvider
    // - Router redirects automatically to /home or /welcome
  }

  @override
  void dispose() {
    _logoController.dispose();
    _textController.dispose();
    _buttonController.dispose();
    super.dispose();
  }

  @override
  Widget build(BuildContext context) {
    final authState = ref.watch(authControllerProvider);
    final scheme = Theme.of(context).colorScheme;

    // Degraded states are terminal — recovery is explicit via Coba Lagi
    // (retryBackendSync) using the current Firebase identity.
    // There is no automatic timer retry.
    if (authState is AuthStateBackendUnavailable) {
      return _buildDegradedScaffold(context, authState);
    }
    if (authState is AuthStateBackendFailure) {
      return _buildDegradedScaffold(context, authState);
    }

    return Scaffold(
      body: Container(
        decoration: BoxDecoration(
          // Both modes keep the same shallow vignette: lowest → surface →
          // lowest, mirroring the previous light/dark gradients without a
          // local brightness fork.
          gradient: LinearGradient(
            begin: Alignment.topLeft,
            end: Alignment.bottomRight,
            colors: [
              scheme.surfaceContainerLowest,
              scheme.surface,
              scheme.surfaceContainerLowest,
            ],
            stops: const [0.0, 0.5, 1.0],
          ),
        ),
        child: Center(
          child: Column(
            mainAxisAlignment: MainAxisAlignment.center,
            children: [
              // Logo dengan animations
              AnimatedBuilder(
                animation: _logoController,
                builder: (context, child) {
                  return Transform.scale(
                    scale: _logoScaleAnimation.value,
                    child: Opacity(
                      opacity: _logoFadeAnimation.value,
                      child: _buildLogo(),
                    ),
                  );
                },
              ),

              const SizedBox(height: 32),

              // Tagline fades in after the full wordmark.
              FadeTransition(
                opacity: _textFadeAnimation,
                child: _buildBrandText(),
              ),

              const SizedBox(height: 48),

              // Loading indicator
              FadeTransition(
                opacity: _buttonFadeAnimation,
                child: _buildLoadingIndicator(),
              ),
            ],
          ),
        ),
      ),
    );
  }

  /// Degraded UI for AuthStateBackendUnavailable / AuthStateBackendFailure.
  /// Explains that the SERVER cannot be reached / the backend rejected the
  /// request, offers manual retry via AuthController.retryBackendSync()
  /// (current Firebase identity → _syncWithBackend) and a logout escape hatch.
  /// There is no automatic retry. Safe to call signOut() here: this state
  /// is reached only during the pre-authenticated sync flow, so
  /// AuthController.signOut()'s AuthStateAuthenticated-only branches
  /// (backend logout call, FCM cleanup) are simply skipped.
  Widget _buildDegradedScaffold(BuildContext context, AuthState authState) {
    final scheme = Theme.of(context).colorScheme;
    final isUnavailable = authState is AuthStateBackendUnavailable;
    final message = isUnavailable
        ? context.l10n.splashServerUnreachableBody
        : context.l10n.authLoginFailed;

    return Scaffold(
      body: SafeArea(
        child: Center(
          child: Padding(
            padding: const EdgeInsets.all(AppMetrics.p32),
            child: Column(
              mainAxisAlignment: MainAxisAlignment.center,
              children: [
                Container(
                  width: 64,
                  height: 64,
                  decoration: BoxDecoration(
                    color: scheme.primary.withValues(alpha: 0.1),
                    shape: BoxShape.circle,
                  ),
                  child: Icon(
                    isUnavailable ? Icons.cloud_off : Icons.error_outline,
                    size: AppIconSize.emphasis,
                    color: scheme.primary,
                  ),
                ),
                const SizedBox(height: 24),
                Text(
                  isUnavailable
                      ? context.l10n.splashServerUnreachableTitle
                      : context.l10n.splashBackendFailureTitle,
                  style: Theme.of(context).textTheme.titleLarge?.copyWith(
                    fontWeight: FontWeight.bold,
                    color: scheme.onSurface,
                  ),
                  textAlign: TextAlign.center,
                ),
                const SizedBox(height: 12),
                Text(
                  message,
                  style: Theme.of(context).textTheme.bodyMedium?.copyWith(
                    color: scheme.onSurfaceVariant,
                    height: 1.5,
                  ),
                  textAlign: TextAlign.center,
                ),
                const SizedBox(height: 32),
                SizedBox(
                  width: double.infinity,
                  height: 48,
                  child: ElevatedButton.icon(
                    onPressed: () {
                      ref
                          .read(authControllerProvider.notifier)
                          .retryBackendSync();
                    },
                    icon: const Icon(Icons.refresh),
                    label: Text(context.l10n.tryAgain),
                  ),
                ),
                const SizedBox(height: 12),
                TextButton(
                  onPressed: () {
                    ref.read(authControllerProvider.notifier).signOut();
                  },
                  child: Text(
                    context.l10n.signOut,
                    style: TextStyle(color: scheme.onSurfaceVariant),
                  ),
                ),
              ],
            ),
          ),
        ),
      ),
    );
  }

  Widget _buildLogo() {
    return Image.asset(
      'assets/images/app_logo_text.png',
      width: 280,
      height: 92,
      fit: BoxFit.contain,
    );
  }

  Widget _buildBrandText() {
    final scheme = Theme.of(context).colorScheme;
    return Column(
      children: [
        Text(
          context.l10n.splashTagline,
          style: Theme.of(context).textTheme.bodyMedium?.copyWith(
            letterSpacing: 1.0,
            color: scheme.onSurfaceVariant,
          ),
        ),
      ],
    );
  }

  Widget _buildLoadingIndicator() {
    final scheme = Theme.of(context).colorScheme;
    return Column(
      children: [
        SizedBox(
          width: 32,
          height: 32,
          child: CircularProgressIndicator(
            strokeWidth: 3,
            valueColor: AlwaysStoppedAnimation<Color>(scheme.primary),
            backgroundColor: scheme.surfaceContainerHighest,
          ),
        ),
        const SizedBox(height: 16),
        Text(
          context.l10n.splashLoading,
          style: Theme.of(
            context,
          ).textTheme.bodySmall?.copyWith(color: scheme.onSurfaceVariant),
        ),
      ],
    );
  }
}
