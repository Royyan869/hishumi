import 'package:flutter/material.dart';
import 'package:video_player/video_player.dart';
import 'package:visibility_detector/visibility_detector.dart';
import 'package:hishumi/core/src/localization/l10n_extension.dart';
import 'package:hishumi/core/src/theme/app_theme.dart';
import 'package:hishumi/shared/widgets/app_image.dart';
import 'package:hishumi/shared/widgets/playback_speed_menu.dart';

/// Video Player Widget untuk Media Carousel
///
/// Features:
/// - Play/pause, seek, mute controls
/// - Duration display
/// - Custom fullscreen button (opens MediaViewerWidget, NOT an in-place
///   fullscreen — the viewer keeps the source aspect ratio)
/// - Error handling dan retry
/// - Static loading mat (shimmer is banned on media surfaces)
/// - Visibility-aware: only initializes when [isActive] (the carousel's
///   current page) and pauses when scrolled off-screen — adjacent/off-screen
///   pages render the poster mat without ever calling `initialize()`.
/// - Auto-dispose resources
///
/// PREVIEW MEDIA LAW: the frame is 4:5 and the PLAYING video fills it —
/// portrait crops top/bottom, landscape crops left/right, never letterboxed.
/// The crop belongs to the video layer only: the texture is composed
/// separately from [_CustomMaterialControls] so no transform can enlarge or
/// clip the playback controls.
class CarouselVideoPlayer extends StatefulWidget {
  final String videoUrl;
  final double width;
  final double height;
  final VoidCallback? onFullscreenTap;
  final String? posterUrl;

  /// True when this player is the carousel's current page. Inactive pages
  /// stay on the poster mat — no controller, no buffering, no battery drain.
  final bool isActive;

  const CarouselVideoPlayer({
    super.key,
    required this.videoUrl,
    required this.width,
    required this.height,
    this.onFullscreenTap,
    this.posterUrl,
    this.isActive = true,
  });

  @override
  State<CarouselVideoPlayer> createState() => _CarouselVideoPlayerState();
}

class _CarouselVideoPlayerState extends State<CarouselVideoPlayer> {
  VideoPlayerController? _videoPlayerController;
  bool _isInitialized = false;
  bool _hasError = false;
  int _loadGeneration = 0;

  @override
  void initState() {
    super.initState();
    // Lazy init: only the active page pays for a controller. Inactive pages
    // render the poster mat until swiped to (see didUpdateWidget).
    if (widget.isActive) {
      _initializeVideo();
    }
  }

  @override
  void didUpdateWidget(CarouselVideoPlayer oldWidget) {
    super.didUpdateWidget(oldWidget);
    // Re-initialize if video URL changed
    if (oldWidget.videoUrl != widget.videoUrl) {
      _disposeControllers();
      if (widget.isActive) {
        _initializeVideo();
      }
      return;
    }
    // Page became current → initialize now (was poster mat before).
    if (widget.isActive && !oldWidget.isActive) {
      if (!_isInitialized && !_hasError) {
        _initializeVideo();
      }
    }
    // Page left the viewport → stop playback immediately; the controller is
    // kept so swiping back resumes without re-buffering.
    if (!widget.isActive && oldWidget.isActive) {
      _videoPlayerController?.pause();
    }
  }

  void _onVisibilityChanged(VisibilityInfo info) {
    if (info.visibleFraction == 0) {
      _videoPlayerController?.pause();
    }
  }

  Future<void> _initializeVideo() async {
    final generation = ++_loadGeneration;
    try {
      // Validate URL before initializing
      if (widget.videoUrl.isEmpty) {
        throw Exception('Empty video URL');
      }

      // Initialize video controller
      _videoPlayerController = VideoPlayerController.networkUrl(
        Uri.parse(widget.videoUrl),
      );
      await _videoPlayerController!.initialize();

      if (!mounted || generation != _loadGeneration) {
        _videoPlayerController?.dispose();
        return;
      }

      if (mounted) {
        setState(() {
          _isInitialized = true;
          _hasError = false;
        });
      }
    } catch (e) {
      // Log error for debugging
      debugPrint('CarouselVideoPlayer Error: $e');
      debugPrint('Video URL: ${widget.videoUrl}');
      if (mounted) {
        setState(() {
          _isInitialized = false;
          _hasError = true;
        });
      }
    }
  }

  void _disposeControllers() {
    _loadGeneration++;
    _videoPlayerController?.dispose();
    _videoPlayerController = null;
    _isInitialized = false;
    _hasError = false;
  }

  @override
  void dispose() {
    _disposeControllers();
    super.dispose();
  }

  @override
  Widget build(BuildContext context) {
    return VisibilityDetector(
      key: Key('carousel_video_${widget.videoUrl}'),
      onVisibilityChanged: _onVisibilityChanged,
      child: SizedBox(
        width: widget.width,
        height: widget.height,
        child: _isInitialized && _videoPlayerController != null && !_hasError
            ? Stack(
                fit: StackFit.expand,
                children: [
                  _buildVideoLayer(_videoPlayerController!),
                  // Controls live OUTSIDE the crop transform: laid out at the
                  // frame's own size, never scaled or clipped by it.
                  _CustomMaterialControls(
                    controller: _videoPlayerController!,
                    onFullscreenTap: widget.onFullscreenTap,
                  ),
                ],
              )
            : _hasError
            ? _buildErrorState()
            : _buildLoadingMat(),
      ),
    );
  }

  /// Preview video layer: the source-ratio texture is `cover`-cropped to fill
  /// the preview frame. Portrait crops top/bottom, landscape crops left/right
  /// — no letterbox, no distortion (scale is uniform).
  Widget _buildVideoLayer(VideoPlayerController controller) {
    final size = controller.value.size;
    return ClipRect(
      child: FittedBox(
        fit: BoxFit.cover,
        child: SizedBox(
          width: size.width,
          height: size.height,
          child: VideoPlayer(controller),
        ),
      ),
    );
  }

  Widget _buildLoadingMat() {
    final scheme = Theme.of(context).colorScheme;
    if (widget.posterUrl != null && widget.posterUrl!.isNotEmpty) {
      return Stack(
        fit: StackFit.expand,
        children: [
          AppImage(
            imageUrl: widget.posterUrl,
            // Preview poster fills the frame like every other preview tile —
            // letterboxing is the fullscreen viewer's law, not the preview's.
            fit: BoxFit.cover,
            backgroundColor: scheme.surfaceContainerHighest,
            errorWidget: const SizedBox.shrink(),
          ),
          Center(
            child: Icon(
              Icons.play_circle_fill,
              size: AppIconSize.display,
              color: scheme.onSurfaceVariant,
            ),
          ),
        ],
      );
    }
    return Container(
      width: widget.width,
      height: widget.height,
      color: scheme.surfaceContainerHighest,
      child: Center(
        child: Icon(
          Icons.video_file_outlined,
          size: AppIconSize.display,
          color: scheme.onSurfaceVariant.withValues(alpha: 0.5),
        ),
      ),
    );
  }

  Widget _buildErrorState() {
    final scheme = Theme.of(context).colorScheme;
    return Container(
      width: widget.width,
      height: widget.height,
      color: scheme.scrim,
      child: Center(
        child: Column(
          mainAxisAlignment: MainAxisAlignment.center,
          children: [
            Icon(
              Icons.error_outline,
              size: AppIconSize.display,
              color: scheme.onPrimary.withValues(alpha: 0.7),
            ),
            const SizedBox(height: 8),
            Text(
              context.l10n.mediaVideoError,
              style: context.typeRoles.bodyDense.copyWith(
                color: scheme.onPrimary,
              ),
            ),
            const SizedBox(height: 16),
            ElevatedButton.icon(
              onPressed: () {
                setState(() {
                  _hasError = false;
                  _isInitialized = false;
                });
                _initializeVideo();
              },
              icon: const Icon(Icons.refresh, size: AppIconSize.inlineGlyph),
              label: Text(context.l10n.mediaRetry),
              style: ElevatedButton.styleFrom(
                padding: const EdgeInsets.symmetric(
                  horizontal: AppMetrics.p16,
                  vertical: AppMetrics.p8,
                ),
              ),
            ),
          ],
        ),
      ),
    );
  }
}

/// Playback controls for the preview player.
///
/// Takes the [VideoPlayerController] directly — the controls are a SIBLING of
/// the cropped video layer, so they must not read their controller out of a
/// player package's widget context.
class _CustomMaterialControls extends StatefulWidget {
  final VideoPlayerController controller;
  final VoidCallback? onFullscreenTap;

  const _CustomMaterialControls({
    required this.controller,
    this.onFullscreenTap,
  });

  @override
  State<_CustomMaterialControls> createState() =>
      _CustomMaterialControlsState();
}

class _CustomMaterialControlsState extends State<_CustomMaterialControls> {
  VideoPlayerController get _controller => widget.controller;

  @override
  Widget build(BuildContext context) {
    return Stack(
      children: [
        // Base controls layer - tap to toggle play/pause
        GestureDetector(
          onTap: _togglePlayPause,
          child: Container(color: Colors.transparent),
        ),

        // Controls overlay
        Container(
          decoration: BoxDecoration(
            gradient: LinearGradient(
              begin: Alignment.topCenter,
              end: Alignment.bottomCenter,
              colors: [
                Theme.of(context).colorScheme.scrim.withValues(alpha: 0.0),
                Theme.of(context).colorScheme.scrim.withValues(alpha: 0.7),
              ],
              stops: const [0.5, 1.0],
            ),
          ),
          child: Column(
            mainAxisAlignment: MainAxisAlignment.end,
            children: [
              // Progress bar
              _buildProgressBar(),

              // Bottom controls row: duration, volume, fullscreen
              _buildBottomControls(),
            ],
          ),
        ),

        // Center play/pause button
        Center(child: _buildCenterPlayButton()),
      ],
    );
  }

  void _togglePlayPause() {
    setState(() {
      if (_controller.value.isPlaying) {
        _controller.pause();
      } else {
        _controller.play();
      }
    });
  }

  Widget _buildCenterPlayButton() {
    return AnimatedBuilder(
      animation: _controller,
      builder: (context, child) {
        return AnimatedOpacity(
          opacity: _controller.value.isPlaying ? 0.0 : 1.0,
          duration: AppMotion.settled,
          child: Container(
            decoration: BoxDecoration(
              color: Theme.of(context).colorScheme.scrim.withValues(alpha: 0.5),
              shape: BoxShape.circle,
            ),
            child: IconButton(
              iconSize: AppIconSize.display,
              icon: Icon(
                _controller.value.isPlaying ? Icons.pause : Icons.play_arrow,
                color: Theme.of(context).colorScheme.onPrimary,
                semanticLabel: _controller.value.isPlaying
                    ? context.l10n.mediaPauseSemantic
                    : context.l10n.mediaPlaySemantic,
              ),
              onPressed: _togglePlayPause,
            ),
          ),
        );
      },
    );
  }

  Widget _buildProgressBar() {
    return AnimatedBuilder(
      animation: _controller,
      builder: (context, child) {
        // final duration = _controller.value.duration; // Unused
        // final position = _controller.value.position; // Unused

        return VideoProgressIndicator(
          _controller,
          allowScrubbing: true,
          colors: VideoProgressColors(
            playedColor: Theme.of(context).colorScheme.primary,
            bufferedColor: Theme.of(
              context,
            ).colorScheme.onSurfaceVariant.withValues(alpha: 0.5),
            backgroundColor: Theme.of(
              context,
            ).colorScheme.onSurfaceVariant.withValues(alpha: 0.3),
          ),
          padding: const EdgeInsets.symmetric(
            horizontal: AppMetrics.p8,
            vertical: AppMetrics.p8,
          ),
        );
      },
    );
  }

  Widget _buildBottomControls() {
    return AnimatedBuilder(
      animation: _controller,
      builder: (context, child) {
        final duration = _controller.value.duration;
        final position = _controller.value.position;

        return Padding(
          padding: const EdgeInsets.symmetric(
            horizontal: AppMetrics.p8,
            vertical: AppMetrics.p8,
          ),
          child: Row(
            children: [
              // Time display
              Text(
                '${_formatDuration(position)} / ${_formatDuration(duration)}',
                style: context.typeRoles.labelMicro.copyWith(
                  color: Theme.of(context).colorScheme.onPrimary,
                ),
              ),
              const Spacer(),

              // Volume/Mute button
              IconButton(
                icon: Icon(
                  _controller.value.volume > 0
                      ? Icons.volume_up
                      : Icons.volume_off,
                  color: Theme.of(context).colorScheme.onPrimary,
                  size: AppIconSize.action,
                  semanticLabel: _controller.value.volume > 0
                      ? context.l10n.mediaMuteSemantic
                      : context.l10n.mediaUnmuteSemantic,
                ),
                onPressed: () {
                  setState(() {
                    _controller.setVolume(
                      _controller.value.volume > 0 ? 0.0 : 1.0,
                    );
                  });
                },
                padding: EdgeInsets.zero,
                constraints: const BoxConstraints(),
              ),

              const SizedBox(width: 8),

              // Playback speed button
              IconButton(
                icon: Icon(
                  Icons.speed,
                  color: Theme.of(context).colorScheme.onPrimary,
                  size: AppIconSize.action,
                  semanticLabel: context.l10n.mediaSpeedSemantic,
                ),
                onPressed: _showPlaybackSpeedMenu,
                padding: EdgeInsets.zero,
                constraints: const BoxConstraints(),
              ),

              const SizedBox(width: 8),

              // Fullscreen button
              if (widget.onFullscreenTap != null)
                IconButton(
                  icon: Icon(
                    Icons.fullscreen,
                    color: Theme.of(context).colorScheme.onPrimary,
                    size: AppIconSize.action,
                    semanticLabel: context.l10n.mediaFullscreenSemantic,
                  ),
                  onPressed: widget.onFullscreenTap,
                  padding: EdgeInsets.zero,
                  constraints: const BoxConstraints(),
                ),
            ],
          ),
        );
      },
    );
  }

  void _showPlaybackSpeedMenu() {
    final controller = widget.controller;
    PlaybackSpeedMenu.show(context: context, controller: controller);
  }

  String _formatDuration(Duration duration) {
    String twoDigits(int n) => n.toString().padLeft(2, '0');
    final minutes = twoDigits(duration.inMinutes.remainder(60));
    final seconds = twoDigits(duration.inSeconds.remainder(60));
    return '$minutes:$seconds';
  }
}
