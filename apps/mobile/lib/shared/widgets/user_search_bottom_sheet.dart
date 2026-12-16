import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:hishumi/features/search/search/search.dart'; // R3.1: Full import for providers and extensions
import 'package:hishumi/features/search/search/data/dto/search_dto.dart'; // R3.1: Import for UserSearchResultDto.toUserSearch() extension
import 'package:hishumi/shared/shared.dart';
import 'package:hishumi/core/src/localization/l10n_extension.dart';
import 'package:hishumi/core/src/theme/app_theme.dart';

/// Bottom sheet untuk search dan select users (Instagram style)
/// Digunakan untuk Tag People di create post.
///
/// Tag People adalah konsep independen dari Mention. Hasil pemilihan adalah
/// urutan [UserSearch] penuh, bukan ID Mention dan bukan state caption.
class UserSearchBottomSheet extends ConsumerStatefulWidget {
  final List<UserSearch> alreadyTaggedUsers;
  final int maxSelections;

  const UserSearchBottomSheet({
    super.key,
    this.alreadyTaggedUsers = const [],
    this.maxSelections = 50,
  });

  /// Show bottom sheet dan return the ordered Tag People selection.
  ///
  /// An empty list is a valid result: it clears the previous selection.
  static Future<List<UserSearch>?> show({
    required BuildContext context,
    List<UserSearch> alreadyTaggedUsers = const [],
    int maxSelections = 50,
  }) async {
    return AppBottomSheetBase.show<List<UserSearch>>(
      context: context,
      title: context.l10n.userSearchSheetTitle,
      padding: EdgeInsets.zero,
      content: UserSearchBottomSheet(
        alreadyTaggedUsers: alreadyTaggedUsers,
        maxSelections: maxSelections,
      ),
    );
  }

  @override
  ConsumerState<UserSearchBottomSheet> createState() =>
      _UserSearchBottomSheetState();
}

class _UserSearchBottomSheetState extends ConsumerState<UserSearchBottomSheet> {
  final TextEditingController _searchController = TextEditingController();
  // One-shot init: `didChangeDependencies` re-fires on ANY inherited
  // dependency change (keyboard, insets, theme) — assigning a `late final`
  // there threw a LateInitializationError mid-rebuild and froze/broke the
  // body (BOTTOMSHEET-04, geometry-proven). The lazy field initializer
  // runs exactly once, on first use.
  late final SearchApiService _searchService = ref.read(
    searchApiServiceProvider,
  );
  final List<UserSearch> _selectedUsers = [];

  List<UserSearch> _searchResults = [];
  bool _isSearching = false;
  String _searchQuery = '';

  /// Share of the sheet's available height this body asks for: a tall sheet
  /// that still leaves room for the sheet's own chrome (handle + title) and
  /// never exceeds the sheet's ceiling.
  static const double _bodyShare = 0.75;

  @override
  void initState() {
    super.initState();
    _selectedUsers.addAll(widget.alreadyTaggedUsers);
    _searchController.addListener(_onSearchChanged);
  }

  @override
  void dispose() {
    _searchController.dispose();
    super.dispose();
  }

  void _onSearchChanged() {
    final query = _searchController.text.trim();
    if (query == _searchQuery) return;

    setState(() {
      _searchQuery = query;
    });

    if (query.isEmpty) {
      setState(() {
        _searchResults = [];
        _isSearching = false;
      });
      return;
    }

    _performSearch(query);
  }

  Future<void> _performSearch(String query) async {
    setState(() {
      _isSearching = true;
    });

    try {
      final response = await _searchService.searchUsers(
        query: query,
        limit: 20,
      );

      // Map DTOs to UserSearch entities
      final results = response.users.map((dto) => dto.toUserSearch()).toList();

      // Only update if query hasn't changed
      if (query == _searchQuery && mounted) {
        setState(() {
          _searchResults = results;
          _isSearching = false;
        });
      }
    } catch (e) {
      if (mounted) {
        setState(() {
          _searchResults = [];
          _isSearching = false;
        });
      }
    }
  }

  bool _isSelected(String userId) =>
      _selectedUsers.any((user) => user.userId == userId);

  void _toggleUser(UserSearch user) {
    setState(() {
      final index = _selectedUsers.indexWhere(
        (selected) => selected.userId == user.userId,
      );
      if (index >= 0) {
        _selectedUsers.removeAt(index);
        return;
      }
      if (_selectedUsers.length >= widget.maxSelections) {
        AppSnackBar.showWarning(
          context,
          context.l10n.userSearchMaxWarning(widget.maxSelections),
        );
        return;
      }
      _selectedUsers.add(user);
    });
  }

  void _removeUser(String userId) {
    setState(() {
      _selectedUsers.removeWhere((user) => user.userId == userId);
    });
  }

  void _clearAll() {
    setState(_selectedUsers.clear);
  }

  void _done() {
    Navigator.pop(context, List<UserSearch>.of(_selectedUsers));
  }

  @override
  Widget build(BuildContext context) {
    final scheme = Theme.of(context).colorScheme;

    // Body height — a share of the space the sheet ACTUALLY has, asked of
    // the sheet authority itself ([AppBottomSheetBase.contentAllocationOf]:
    // the live content region, with the sheet chrome and the system spacer
    // already spent). Denominating the share on the raw CEILING
    // (`availableHeight × share`) re-derived the sheet fit from the wrong
    // budget: the chrome sharing the ceiling pushed this slot past the
    // content region at larger insets (BOTTOMSHEET-04, geometry-proven).
    final modalHeight =
        AppBottomSheetBase.contentAllocationOf(context) * _bodyShare;

    // Surface, shape, handle and scroll come from the base.
    return SizedBox(
      height: modalHeight,
      child: Column(
        children: [
          // Search bar
          _buildSearchBar(context),
          _buildSelectionHeader(context),

          // Selected users — removable chips, ordered by selection.
          if (_selectedUsers.isNotEmpty) _buildSelectedChips(context),

          // Divider
          Divider(height: 1, color: scheme.outlineVariant),

          // Results
          Expanded(child: _buildResults(context)),
        ],
      ),
    );
  }

  Widget _buildSelectionHeader(BuildContext context) {
    final scheme = Theme.of(context).colorScheme;
    return Padding(
      padding: const EdgeInsets.symmetric(horizontal: AppMetrics.p8),
      child: Row(
        children: [
          Flexible(
            child: Text(
              context.l10n.userSearchSelectedCount(
                _selectedUsers.length,
                widget.maxSelections,
              ),
              style: context.typeRoles.labelMicro.copyWith(
                color: scheme.onSurfaceVariant,
              ),
            ),
          ),
          const Spacer(),
          if (_selectedUsers.isNotEmpty)
            TextButton(
              onPressed: _clearAll,
              child: Text(context.l10n.userSearchClearAll),
            ),
          TextButton(
            onPressed: _done,
            child: Text(
              context.l10n.userSearchDone,
              style: Theme.of(
                context,
              ).textTheme.labelLarge?.copyWith(fontWeight: FontWeight.w600),
            ),
          ),
        ],
      ),
    );
  }

  Widget _buildSelectedChips(BuildContext context) {
    final scheme = Theme.of(context).colorScheme;
    return SizedBox(
      height: 48,
      child: ListView.separated(
        padding: const EdgeInsets.symmetric(horizontal: AppMetrics.p16),
        scrollDirection: Axis.horizontal,
        itemCount: _selectedUsers.length,
        separatorBuilder: (_, _) => const SizedBox(width: AppMetrics.p8),
        itemBuilder: (context, index) {
          final user = _selectedUsers[index];
          return InputChip(
            avatar: ProfileAvatar(
              userId: user.userId,
              size: 20,
              imageUrl: user.avatarUrl,
            ),
            label: Text('@${user.username}'),
            labelStyle: context.typeRoles.labelMicro.copyWith(
              color: scheme.onSurface,
            ),
            backgroundColor: scheme.surfaceContainerLow,
            side: BorderSide(color: scheme.outlineVariant),
            onDeleted: () => _removeUser(user.userId),
            deleteIconColor: scheme.onSurfaceVariant,
            materialTapTargetSize: MaterialTapTargetSize.shrinkWrap,
          );
        },
      ),
    );
  }

  Widget _buildSearchBar(BuildContext context) {
    final scheme = Theme.of(context).colorScheme;
    return Padding(
      padding: const EdgeInsets.symmetric(horizontal: AppMetrics.p16),
      child: TextField(
        controller: _searchController,
        autofocus: true,
        decoration:
            AppTheme.searchDecoration(
              scheme,
              hintText: context.l10n.userSearchHint,
            ).copyWith(
              prefixIcon: Icon(Icons.search, color: scheme.onSurfaceVariant),
              suffixIcon: _searchController.text.isNotEmpty
                  ? IconButton(
                      icon: Icon(
                        Icons.clear,
                        color: scheme.onSurfaceVariant,
                        semanticLabel: context.l10n.discountCodeClear,
                      ),
                      onPressed: () {
                        _searchController.clear();
                      },
                    )
                  : null,
            ),
      ),
    );
  }

  Widget _buildResults(BuildContext context) {
    final scheme = Theme.of(context).colorScheme;
    // Constrained width for empty state text so it never overflows the sheet.
    // The bottom sheet's content region has its own width budget; we clip the
    // empty-state column to a reasonable max so the description never meets
    // the sheet edges and wrapping behaves predictably.
    final maxWidth = AppBottomSheetBase.contentAllocationOf(context) * 0.6;

    // Empty state - no search
    if (_searchQuery.isEmpty) {
      return ConstrainedBox(
        constraints: BoxConstraints(maxWidth: maxWidth),
        child: Padding(
          padding: const EdgeInsets.symmetric(horizontal: AppMetrics.p16),
          child: Center(
            child: Column(
              mainAxisAlignment: MainAxisAlignment.center,
              children: [
                Icon(
                  Icons.person_search,
                  size: AppIconSize.display,
                  color: scheme.outline,
                ),
                const SizedBox(height: 24),
                Text(
                  context.l10n.userSearchPrompt,
                  style: context.typeRoles.titleProminent.copyWith(
                    color: scheme.onSurfaceVariant,
                  ),
                  textAlign: TextAlign.center,
                ),
              ],
            ),
          ),
        ),
      );
    }

    // Loading
    if (_isSearching) {
      return const Center(child: CircularProgressIndicator());
    }

    // No results
    if (_searchResults.isEmpty) {
      return ConstrainedBox(
        constraints: BoxConstraints(maxWidth: maxWidth),
        child: Padding(
          padding: const EdgeInsets.symmetric(horizontal: AppMetrics.p16),
          child: Center(
            child: Column(
              mainAxisAlignment: MainAxisAlignment.center,
              children: [
                Icon(
                  Icons.person_off_outlined,
                  size: AppIconSize.display,
                  color: scheme.outline,
                ),
                const SizedBox(height: 24),
                Text(
                  context.l10n.userSearchEmpty,
                  style: context.typeRoles.titleProminent.copyWith(
                    color: scheme.onSurfaceVariant,
                  ),
                  textAlign: TextAlign.center,
                ),
              ],
            ),
          ),
        ),
      );
    }

    // Results list
    return ListView.builder(
      itemCount: _searchResults.length,
      itemBuilder: (context, index) {
        final user = _searchResults[index];
        final isSelected = _isSelected(user.userId);

        return _buildUserTile(context, user, isSelected);
      },
    );
  }

  Widget _buildUserTile(
    BuildContext context,
    UserSearch user,
    bool isSelected,
  ) {
    final scheme = Theme.of(context).colorScheme;
    return ListTile(
      leading: ProfileAvatar(
        userId: user.userId,
        size: 48,
        imageUrl: user.avatarUrl,
      ),
      title: Text(
        user.username,
        style: TextStyle(fontWeight: FontWeight.w600, color: scheme.onSurface),
        overflow: TextOverflow.ellipsis,
      ),
      subtitle: Text(
        '@${user.username}',
        style: TextStyle(color: scheme.onSurfaceVariant),
      ),
      trailing: isSelected
          ? Icon(Icons.check_circle, color: scheme.secondary)
          : Icon(Icons.circle_outlined, color: scheme.outlineVariant),
      onTap: () => _toggleUser(user),
    );
  }
}
