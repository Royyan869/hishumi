import 'package:flutter/material.dart';
import 'package:hishumi/core/src/localization/l10n_extension.dart';
import 'package:hishumi/core/src/theme/app_theme.dart';

/// Global search bar widget for unified search.
///
/// ONE capsule authority (Owner contract): the search field itself, styled
/// by [AppTheme.searchDecoration]. Category navigation belongs to the
/// SearchResultsScreen tabs — this widget never renders category chips
/// (a duplicate chip row here was purged; tabs are the sole authority).
class GlobalSearchBar extends StatefulWidget {
  final String? initialQuery;
  final ValueChanged<String>? onSearch;
  final ValueChanged<String>? onQueryChanged;
  final VoidCallback? onTap;
  final ValueChanged<bool>? onFocusChanged;
  final VoidCallback? onTapOutside;
  final bool autofocus;

  /// Optional hint override. Defaults to the canonical global search hint;
  /// Commerce surfaces pass their own marketplace hint.
  final String? hintText;

  const GlobalSearchBar({
    super.key,
    this.initialQuery,
    this.onSearch,
    this.onQueryChanged,
    this.onTap,
    this.onFocusChanged,
    this.onTapOutside,
    this.autofocus = false,
    this.hintText,
  });

  @override
  State<GlobalSearchBar> createState() => _GlobalSearchBarState();
}

class _GlobalSearchBarState extends State<GlobalSearchBar> {
  late TextEditingController _controller;
  late FocusNode _focusNode;

  @override
  void initState() {
    super.initState();
    _controller = TextEditingController(text: widget.initialQuery);
    _focusNode = FocusNode();

    _controller.addListener(_onTextChanged);
    _focusNode.addListener(_onFocusChanged);
  }

  @override
  void didUpdateWidget(covariant GlobalSearchBar oldWidget) {
    super.didUpdateWidget(oldWidget);
    if (oldWidget.initialQuery != widget.initialQuery &&
        widget.initialQuery != _controller.text) {
      _controller.value = TextEditingValue(
        text: widget.initialQuery ?? '',
        selection: TextSelection.collapsed(
          offset: (widget.initialQuery ?? '').length,
        ),
      );
    }
  }

  @override
  void dispose() {
    _controller.removeListener(_onTextChanged);
    _focusNode.removeListener(_onFocusChanged);
    _controller.dispose();
    _focusNode.dispose();
    super.dispose();
  }

  void _onTextChanged() {
    widget.onQueryChanged?.call(_controller.text);
  }

  void _onFocusChanged() {
    widget.onFocusChanged?.call(_focusNode.hasFocus);
  }

  void _onSubmit() {
    if (_controller.text.trim().isNotEmpty) {
      widget.onSearch?.call(_controller.text.trim());
    }
  }

  void _onClear() {
    _controller.clear();
    widget.onQueryChanged?.call('');
  }

  @override
  Widget build(BuildContext context) {
    final scheme = Theme.of(context).colorScheme;

    return TextField(
      controller: _controller,
      focusNode: _focusNode,
      autofocus: widget.autofocus,
      onTap: widget.onTap,
      onTapOutside: (_) => widget.onTapOutside?.call(),
      onSubmitted: (_) => _onSubmit(),
      textInputAction: TextInputAction.search,
      decoration:
          AppTheme.searchDecoration(
            scheme,
            hintText: widget.hintText ?? context.l10n.searchBarHint,
          ).copyWith(
            prefixIcon: Icon(Icons.search, color: scheme.onSurfaceVariant),
            suffixIcon: _controller.text.isNotEmpty
                ? IconButton(
                    icon: Icon(
                      Icons.clear,
                      color: scheme.onSurfaceVariant,
                      semanticLabel: context.l10n.discountCodeClear,
                    ),
                    onPressed: _onClear,
                  )
                : null,
          ),
    );
  }
}
