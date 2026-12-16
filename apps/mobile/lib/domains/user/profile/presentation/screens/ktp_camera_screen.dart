import 'package:camera/camera.dart';
import 'package:flutter/material.dart';
import 'package:flutter/services.dart';
import 'package:permission_handler/permission_handler.dart';
import 'package:hishumi/shared/widgets/app_snackbar.dart';
import 'package:hishumi/core/media/identity_capture_spec.dart';
import 'package:hishumi/core/src/localization/l10n_extension.dart';
import 'package:hishumi/core/src/theme/app_theme.dart';

/// KTP Camera Screen - Capture KTP with landscape orientation and frame overlay
///
/// Features:
/// - Forces landscape orientation
/// - KTP frame overlay (canonical e-KTP ratio from `IdentityCaptureSpec`)
/// - Back camera by default
/// - Flash toggle
/// - Capture and return image path
class KtpCameraScreen extends StatefulWidget {
  const KtpCameraScreen({super.key});

  @override
  State<KtpCameraScreen> createState() => _KtpCameraScreenState();
}

class _KtpCameraScreenState extends State<KtpCameraScreen>
    with WidgetsBindingObserver {
  CameraController? _controller;
  bool _isCameraInitialized = false;
  bool _isFlashOn = false;
  String? _errorMessage;

  @override
  void initState() {
    super.initState();
    WidgetsBinding.instance.addObserver(this);
    _initializeCamera();
    _setLandscapeOrientation();
  }

  @override
  void dispose() {
    WidgetsBinding.instance.removeObserver(this);
    _controller?.dispose();
    _resetOrientation();
    super.dispose();
  }

  @override
  void didChangeAppLifecycleState(AppLifecycleState state) {
    final CameraController? cameraController = _controller;
    if (cameraController == null || !cameraController.value.isInitialized) {
      return;
    }

    if (state == AppLifecycleState.inactive) {
      cameraController.dispose();
    } else if (state == AppLifecycleState.resumed) {
      _initializeCamera();
    }
  }

  /// Force landscape orientation for KTP capture
  Future<void> _setLandscapeOrientation() async {
    await SystemChrome.setPreferredOrientations([
      DeviceOrientation.landscapeRight,
      DeviceOrientation.landscapeLeft,
    ]);
  }

  /// Reset orientation when leaving screen
  Future<void> _resetOrientation() async {
    await SystemChrome.setPreferredOrientations([
      DeviceOrientation.portraitUp,
      DeviceOrientation.portraitDown,
      DeviceOrientation.landscapeRight,
      DeviceOrientation.landscapeLeft,
    ]);
  }

  /// Initialize camera with back camera
  Future<void> _initializeCamera() async {
    try {
      // Request camera permission
      final status = await Permission.camera.request();
      if (!status.isGranted) {
        setState(() {
          _errorMessage = context.l10n.identityCameraAccessDenied;
        });
        return;
      }

      final cameras = await availableCameras();
      if (cameras.isEmpty) {
        setState(() {
          _errorMessage = context.l10n.identityCameraUnavailable;
        });
        return;
      }

      // Find back camera
      final backCamera = cameras.firstWhere(
        (camera) => camera.lensDirection == CameraLensDirection.back,
        orElse: () => cameras.first,
      );

      _controller = CameraController(
        backCamera,
        ResolutionPreset.high,
        enableAudio: false,
        imageFormatGroup: ImageFormatGroup.jpeg,
      );

      await _controller!.initialize();

      if (mounted) {
        setState(() {
          _isCameraInitialized = true;
        });
      }
    } catch (e) {
      setState(() {
        _errorMessage = context.l10n.identityCameraInitFailed('$e');
      });
    }
  }

  /// Toggle flash
  Future<void> _toggleFlash() async {
    if (_controller == null) return;

    try {
      if (_isFlashOn) {
        await _controller!.setFlashMode(FlashMode.off);
      } else {
        await _controller!.setFlashMode(FlashMode.torch);
      }
      setState(() {
        _isFlashOn = !_isFlashOn;
      });
    } catch (e) {
      // Flash not supported, ignore
    }
  }

  /// Capture photo
  Future<void> _capturePhoto() async {
    if (_controller == null || !_controller!.value.isInitialized) {
      return;
    }

    try {
      final image = await _controller!.takePicture();
      if (mounted) {
        // Return image path (simplified - no OCR)
        Navigator.of(context).pop(image.path);
      }
    } catch (e) {
      if (mounted) {
        AppSnackBar.showError(
          context,
          context.l10n.identityCameraCaptureFailed,
        );
      }
    }
  }

  @override
  Widget build(BuildContext context) {
    // Immersive camera room: fixed dark in both modes via the scheme scrim
    // role; overlay ink uses onPrimary (photo-bound, identical pixels).
    final scheme = Theme.of(context).colorScheme;
    return Scaffold(
      backgroundColor: scheme.scrim,
      body: SafeArea(
        child: Stack(
          children: [
            // Camera Preview
            // `Center` keeps the preview at the sensor's own aspect ratio
            // (the widget owns an AspectRatio); a tight box would stretch it,
            // so the guide would no longer match what is being captured.
            if (_isCameraInitialized && _controller != null)
              Center(child: CameraPreview(_controller!)),

            // Error Message
            if (_errorMessage != null)
              Center(
                child: Padding(
                  padding: const EdgeInsets.all(AppMetrics.p16),
                  child: Text(
                    _errorMessage!,
                    style: context.typeRoles.titleCompact.copyWith(
                      color: scheme.onPrimary,
                    ),
                    textAlign: TextAlign.center,
                  ),
                ),
              ),

            // Loading
            if (!_isCameraInitialized && _errorMessage == null)
              Center(child: CircularProgressIndicator(color: scheme.onPrimary)),

            // KTP Frame Overlay
            // Padding sits OUTSIDE the AspectRatio: a margin inside it would
            // shrink the visible border to a ratio that no longer matches the
            // e-KTP (85.6 x 53.98) it claims to frame.
            if (_isCameraInitialized)
              Center(
                child: Padding(
                  padding: const EdgeInsets.symmetric(
                    horizontal: AppMetrics.p24,
                  ),
                  child: AspectRatio(
                    aspectRatio: IdentityCaptureSpec.ktp.aspectRatio,
                    child: Container(
                      decoration: BoxDecoration(
                        border: Border.all(color: scheme.onPrimary, width: 2),
                        borderRadius: BorderRadius.circular(AppShape.r12),
                      ),
                      child: Stack(
                        children: [
                          // Corner guides
                          ...List.generate(4, (index) {
                            final isTop = index < 2;
                            final isLeft = index % 2 == 0;
                            return Positioned(
                              top: isTop ? 8 : null,
                              bottom: isTop ? null : 8,
                              left: isLeft ? 8 : null,
                              right: isLeft ? null : 8,
                              child: Container(
                                width: 24,
                                height: 24,
                                decoration: BoxDecoration(
                                  border: Border(
                                    top: isTop
                                        ? BorderSide(
                                            color: scheme.primary,
                                            width: 3,
                                          )
                                        : BorderSide.none,
                                    bottom: isTop
                                        ? BorderSide.none
                                        : BorderSide(
                                            color: scheme.primary,
                                            width: 3,
                                          ),
                                    left: isLeft
                                        ? BorderSide(
                                            color: scheme.primary,
                                            width: 3,
                                          )
                                        : BorderSide.none,
                                    right: isLeft
                                        ? BorderSide.none
                                        : BorderSide(
                                            color: scheme.primary,
                                            width: 3,
                                          ),
                                  ),
                                ),
                              ),
                            );
                          }),
                        ],
                      ),
                    ),
                  ),
                ),
              ),

            // Top Bar - Close & Flash
            Positioned(
              top: 0,
              left: 0,
              right: 0,
              child: Container(
                padding: const EdgeInsets.all(AppMetrics.p16),
                decoration: BoxDecoration(
                  gradient: LinearGradient(
                    begin: Alignment.topCenter,
                    end: Alignment.bottomCenter,
                    colors: [
                      scheme.scrim.withValues(alpha: 0.6),
                      Colors.transparent,
                    ],
                  ),
                ),
                child: Row(
                  mainAxisAlignment: MainAxisAlignment.spaceBetween,
                  children: [
                    // Close Button
                    IconButton(
                      onPressed: () => Navigator.of(context).pop(),
                      icon: Icon(
                        Icons.close,
                        semanticLabel: context.l10n.close,
                      ),
                      color: scheme.onPrimary,
                      iconSize: AppIconSize.emphasis,
                    ),

                    // Flash Toggle
                    IconButton(
                      onPressed: _toggleFlash,
                      icon: Icon(
                        _isFlashOn ? Icons.flash_on : Icons.flash_off,
                        semanticLabel: _isFlashOn
                            ? context.l10n.identityFlashOffSemantic
                            : context.l10n.identityFlashOnSemantic,
                      ),
                      color: scheme.onPrimary,
                      iconSize: AppIconSize.emphasis,
                    ),
                  ],
                ),
              ),
            ),

            // Bottom Bar - Instructions & Capture
            Positioned(
              bottom: 0,
              left: 0,
              right: 0,
              child: Container(
                padding: const EdgeInsets.all(AppMetrics.p24),
                decoration: BoxDecoration(
                  gradient: LinearGradient(
                    begin: Alignment.bottomCenter,
                    end: Alignment.topCenter,
                    colors: [
                      scheme.scrim.withValues(alpha: 0.8),
                      Colors.transparent,
                    ],
                  ),
                ),
                child: Column(
                  mainAxisSize: MainAxisSize.min,
                  children: [
                    // Instructions
                    Text(
                      context.l10n.ktpCameraInstruction,
                      style: context.typeRoles.titleCompact.copyWith(
                        color: scheme.onPrimary,
                        fontWeight: FontWeight.w500,
                      ),
                    ),
                    const SizedBox(height: 4),
                    Text(
                      context.l10n.ktpCameraInstructionDetail,
                      style: context.typeRoles.bodyDense.copyWith(
                        color: scheme.onPrimary.withValues(alpha: 0.7),
                      ),
                    ),
                    const SizedBox(height: 24),

                    // Capture Button
                    GestureDetector(
                      onTap: _capturePhoto,
                      child: Container(
                        width: 72,
                        height: 72,
                        decoration: BoxDecoration(
                          shape: BoxShape.circle,
                          border: Border.all(color: scheme.onPrimary, width: 4),
                        ),
                        child: Center(
                          child: Container(
                            width: 56,
                            height: 56,
                            decoration: BoxDecoration(
                              color: scheme.onPrimary,
                              shape: BoxShape.circle,
                            ),
                          ),
                        ),
                      ),
                    ),
                  ],
                ),
              ),
            ),
          ],
        ),
      ),
    );
  }
}
