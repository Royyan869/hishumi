import 'package:flutter/material.dart';
import 'package:hishumi/core/core.dart';

/// Custom AppBar for create post screen
class PostAppBar extends StatelessWidget implements PreferredSizeWidget {
  final bool isSubmitting;
  final bool canSubmit;
  final VoidCallback onClose;
  final VoidCallback? onSubmit;

  const PostAppBar({
    super.key,
    required this.isSubmitting,
    required this.canSubmit,
    required this.onClose,
    this.onSubmit,
  });

  @override
  Size get preferredSize => const Size.fromHeight(kToolbarHeight);

  @override
  Widget build(BuildContext context) {
    final scheme = Theme.of(context).colorScheme;
    return AppBar(
      title: Text(context.l10n.postCreateTitle),
      leading: IconButton(
        onPressed: onClose,
        icon: Icon(Icons.close, semanticLabel: context.l10n.close),
      ),
      actions: [
        TextButton(
          onPressed: canSubmit && !isSubmitting ? onSubmit : null,
          child: isSubmitting
              ? SizedBox(
                  width: 16,
                  height: 16,
                  child: CircularProgressIndicator(
                    strokeWidth: 2,
                    valueColor: AlwaysStoppedAnimation(scheme.primary),
                  ),
                )
              : Text(
                  context.l10n.postCreateSubmit,
                  style: TextStyle(
                    fontWeight: FontWeight.w600,
                    color: canSubmit ? scheme.primary : scheme.onSurfaceVariant,
                  ),
                ),
        ),
      ],
    );
  }
}
