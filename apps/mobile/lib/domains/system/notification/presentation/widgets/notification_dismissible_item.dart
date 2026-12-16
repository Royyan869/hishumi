import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:hishumi/core/src/localization/l10n_extension.dart';
import 'package:hishumi/core/src/theme/app_theme.dart';
import 'package:hishumi/domains/system/notification/domain/entities/notification_entity.dart';
import 'package:hishumi/domains/system/notification/presentation/providers/notification_list_provider.dart';
import 'package:hishumi/shared/shared.dart';
import 'notification_item_widget.dart';

class NotificationDismissibleItem extends ConsumerStatefulWidget {
  final NotificationEntity notification;
  final String userId;
  final VoidCallback onTap;
  final bool isLast;
  final bool isOpen;
  final VoidCallback onOpen;
  final VoidCallback onClose;

  const NotificationDismissibleItem({
    super.key,
    required this.notification,
    required this.userId,
    required this.onTap,
    required this.isOpen,
    required this.onOpen,
    required this.onClose,
    this.isLast = false,
  });

  @override
  ConsumerState<NotificationDismissibleItem> createState() =>
      _NotificationDismissibleItemState();
}

class _NotificationDismissibleItemState
    extends ConsumerState<NotificationDismissibleItem> {
  static const _actionWidth = 96.0;
  double _offset = 0;
  bool _deleting = false;
  double _dragDelta = 0;

  void _update(double value) {
    setState(() => _offset = value.clamp(0, _actionWidth));
  }

  void _finishGesture() {
    if (_dragDelta > 0) {
      widget.onClose();
      setState(() => _offset = 0);
    } else if (_offset > _actionWidth / 2) {
      setState(() => _offset = _actionWidth);
      widget.onOpen();
    } else {
      widget.onClose();
      setState(() => _offset = 0);
    }
  }

  @override
  void didUpdateWidget(covariant NotificationDismissibleItem oldWidget) {
    super.didUpdateWidget(oldWidget);
    if (widget.isOpen && !oldWidget.isOpen && _offset != _actionWidth) {
      setState(() => _offset = _actionWidth);
    } else if (!widget.isOpen && oldWidget.isOpen) {
      setState(() => _offset = 0);
    }
  }

  Future<void> _delete() async {
    if (_deleting) return;
    setState(() => _deleting = true);
    try {
      await ref.read(deleteNotificationProvider)(
        widget.notification.id,
        widget.userId,
      );
    } catch (_) {
      if (mounted) {
        setState(() {
          _deleting = false;
          _offset = 0;
        });
        widget.onClose();
        AppSnackBar.showError(context, context.l10n.failedToDeleteTryAgain);
      }
    }
  }

  @override
  Widget build(BuildContext context) {
    final scheme = Theme.of(context).colorScheme;
    // Proportional reveal: the delete background is clipped to exactly the
    // swiped offset, so a partial swipe exposes only a partial action and
    // never the full button at once. The background is always in the tree
    // (zero-width at rest) so no pop-in frame occurs mid-gesture.
    final revealed = _offset;
    return GestureDetector(
      onHorizontalDragStart: (_) => _dragDelta = 0,
      onHorizontalDragUpdate: (details) {
        _dragDelta += details.delta.dx;
        _update(_offset - details.delta.dx);
      },
      onHorizontalDragEnd: (_) => _finishGesture(),
      child: Stack(
        alignment: Alignment.centerRight,
        children: [
          Positioned.fill(
            child: Align(
              alignment: Alignment.centerRight,
              child: SizedBox(
                width: _actionWidth,
                child: Align(
                  alignment: Alignment.centerRight,
                  // Clip the action to the revealed strip: the icon stays
                  // right-anchored and is uncovered progressively as the
                  // foreground slides left.
                  child: ClipRect(
                    child: Align(
                      alignment: Alignment.centerRight,
                      widthFactor: _actionWidth == 0
                          ? 0
                          : (revealed / _actionWidth).clamp(0.0, 1.0),
                      child: Container(
                        width: _actionWidth,
                        color: scheme.error,
                        child: Semantics(
                          button: true,
                          label: context.l10n.delete,
                          child: IconButton(
                            onPressed: _deleting ? null : _delete,
                            color: scheme.onError,
                            icon: _deleting
                                ? const SizedBox.square(
                                    dimension: 20,
                                    child: CircularProgressIndicator(
                                      strokeWidth: 2,
                                    ),
                                  )
                                : const Icon(Icons.delete_outline),
                          ),
                        ),
                      ),
                    ),
                  ),
                ),
              ),
            ),
          ),
          AnimatedContainer(
            duration: AppMotion.fast,
            curve: AppMotion.curve,
            transform: Matrix4.translationValues(-_offset, 0, 0),
            // Opaque slide cover: the unread foreground is translucent by
            // design (alpha 0.4 tint), so without a solid backing the red
            // delete background would show through it instead of being
            // progressively uncovered by the slide.
            child: ColoredBox(
              color: scheme.surface,
              child: Column(
                mainAxisSize: MainAxisSize.min,
                children: [
                  NotificationItemWidget(
                    notification: widget.notification,
                    onTap: widget.onTap,
                  ),
                  if (!widget.isLast)
                    const Padding(
                      padding: EdgeInsets.symmetric(horizontal: AppMetrics.p16),
                      child: Divider(height: 1),
                    ),
                ],
              ),
            ),
          ),
        ],
      ),
    );
  }
}
