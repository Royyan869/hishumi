import 'package:flutter/material.dart';

import 'package:hishumi/core/core.dart';

enum LoadingSize { small, medium, large }

class LoadingIndicator extends StatelessWidget {
  final LoadingSize size;
  final Color? color;
  final String? message;

  const LoadingIndicator({
    super.key,
    this.size = LoadingSize.medium,
    this.color,
    this.message,
  });

  const LoadingIndicator.small({super.key, this.color, this.message})
    : size = LoadingSize.small;

  const LoadingIndicator.large({super.key, this.color, this.message})
    : size = LoadingSize.large;

  @override
  Widget build(BuildContext context) {
    final indicatorColor = color ?? context.colorScheme.primary;

    return Column(
      mainAxisSize: MainAxisSize.min,
      children: [
        SizedBox(
          width: _getSize(),
          height: _getSize(),
          child: CircularProgressIndicator(
            valueColor: AlwaysStoppedAnimation<Color>(indicatorColor),
            strokeWidth: _getStrokeWidth(),
          ),
        ),
        if (message != null) ...[
          const SizedBox(height: 16),
          Text(
            message!,
            style: Theme.of(context).textTheme.bodyMedium?.copyWith(
              color: context.colorScheme.onSurface.withValues(alpha: 0.7),
            ),
            textAlign: TextAlign.center,
          ),
        ],
      ],
    );
  }

  double _getSize() {
    return switch (size) {
      LoadingSize.small => 20,
      LoadingSize.medium => 32,
      LoadingSize.large => 48,
    };
  }

  double _getStrokeWidth() {
    return switch (size) {
      LoadingSize.small => 2,
      LoadingSize.medium => 3,
      LoadingSize.large => 4,
    };
  }
}
