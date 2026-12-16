// Dart
// Flutter
import 'package:flutter/material.dart';
import 'package:hishumi/shared/helpers/user_identity_formatter.dart';

// External
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:go_router/go_router.dart';

// Internal
import 'package:hishumi/core/core.dart';
import 'package:hishumi/domains/social/follow/follow.dart';
import 'package:hishumi/domains/user/profile/domain/entities/profile_entity.dart'
    show ProfileEntity;
import 'package:hishumi/domains/user/profile/presentation/providers/profile_about_provider.dart'
    show normalizeProfileLocation;
import 'package:hishumi/domains/user/profile/presentation/providers/profile_view_provider.dart';
import 'package:hishumi/domains/user/profile/presentation/screens/unified_edit_profile_screen.dart';
import 'package:hishumi/domains/user/profile/presentation/utils/profile_lifecycle_redaction.dart';
import 'package:hishumi/domains/user/profile/presentation/widgets/profile_actions.dart';
import 'package:hishumi/shared/governance/content_lifecycle.dart';
import 'package:hishumi/shared/presentation/labels/content_lifecycle_labels.dart';
import 'package:hishumi/generated/app_localizations.dart';
import 'package:hishumi/shared/models/seller_identity_data.dart';
import 'package:hishumi/domains/user/profile/presentation/widgets/profile_cover.dart';
import 'package:hishumi/domains/user/profile/presentation/widgets/profile_feed_tab.dart';
import 'package:hishumi/domains/user/profile/presentation/widgets/profile_reviews_tab.dart';
import 'package:hishumi/domains/user/profile/presentation/widgets/profile_stats.dart';
import 'package:hishumi/domains/user/profile/presentation/widgets/commerce_restriction_banner.dart';
import 'package:hishumi/domains/user/profile/presentation/screens/profile_screen/profile_about_tab.dart';
import 'package:hishumi/domains/system/report/domain/entities/entities.dart';
import 'package:hishumi/domains/system/report/presentation/widgets/report_follow_up_dialog.dart';
import 'package:hishumi/domains/user/preference/seller/seller.dart';
import 'package:hishumi/domains/social/share/share.dart';
import 'package:hishumi/domains/user/profile/presentation/screens/profile_screen/profile_share_builder.dart';
import 'package:hishumi/domains/user/identity/verification/verification.dart';
import 'package:hishumi/shared/shared.dart';
import 'package:hishumi/shared/governance/seller_tier_badge.dart';
import 'package:hishumi/shared/presentation/labels/block_action_labels.dart';
import 'package:hishumi/shared/providers/block_state_provider.dart';

/// Profile Screen dengan Facebook-style collapsing header
///
/// Features:
/// - Cover photo sebagai background (FB style)
/// - Avatar overlap di bawah cover
/// - Collapsing animation: avatar + nama pindah ke AppBar saat scroll
/// - Action button icons di AppBar saat collapsed
class ProfileScreen extends ConsumerStatefulWidget {
  final String userId;
  final String? username;

  const ProfileScreen({super.key, required this.userId, this.username});

  @override
  ConsumerState<ProfileScreen> createState() => _ProfileScreenState();
}

class _ProfileScreenState extends ConsumerState<ProfileScreen>
    with TickerProviderStateMixin {
  late TabController _tabController;
  late TabController _subTabController;
  late TabController _reviewsSubTabController;
  late ScrollController _scrollController;

  int _currentTabLength = 3;
  int _selectedMainTab = 0;

  /// Last authenticated account id observed by this screen instance.
  ///
  /// The `/profile` route uses the `current_user` intent, but a screen that was
  /// built for a concrete own-profile id (direct construction / legacy caller)
  /// must still drop to the guest surface when that session ends. Remembering
  /// the verified id lets the gate recognise it without inventing an identity.
  String? _selfUserId;

  // Scroll tracking for collapsing header
  double _scrollOffset = 0;
  static const double _headerCollapsedHeight = 60.0;
  static const double _coverPhotoHeight = 160.0;
  static const double _avatarSize = 96.0;

  // Avatar sizes for flying animation
  static const double _avatarCollapsedSize = 40.0;

  // DECODE IDENTITY for the flying avatar: computed ONCE from the expanded
  // (largest) visual size — never from the per-frame animated size.
  //
  // While the header collapses the avatar scales 96 → 40. If the decode
  // target followed that scale, every frame would produce a new ResizeImage
  // cache key, re-instate the `Image` state (frame == null) and flash the
  // placeholder over a photo that is already on disk — the observed
  // foto → placeholder → foto loop. Layout keeps animating; the image
  // provider stays the SAME object for the whole animation.
  static final int _avatarDecodeWidth = (_avatarSize * 2).round();

  @override
  void initState() {
    super.initState();
    _tabController = TabController(length: 3, vsync: this);
    _tabController.addListener(_onMainTabChanged);
    _subTabController = TabController(length: 2, vsync: this);
    _reviewsSubTabController = TabController(length: 2, vsync: this);
    _scrollController = ScrollController();
    _scrollController.addListener(_onScroll);
    // LOOP CLOSURE PASS V1: Pre-load follow status when entering profile
    _preloadFollowStatus();
    // The profile header's Verified badge is the canonical global KYC status
    // (user_verifications.status == approved via GET /verification/status).
    // The legacy users.* KYC boolean columns were removed backend-side.
    _preloadUserVerificationStatus();
  }

  /// Load the authenticated user's own canonical KYC status so the own-profile
  /// Verified badge can render from `status == approved`.
  void _preloadUserVerificationStatus() {
    WidgetsBinding.instance.addPostFrameCallback((_) {
      if (!mounted) return;
      final authState = ref.read(authControllerProvider);
      if (authState is! AuthStateAuthenticated) return;
      ref.read(userVerificationNotifierProvider.notifier).ensureLoaded();
    });
  }

  /// Pre-load follow status for smoother UX
  /// Prevents flickering of follow button when navigating between profiles
  void _preloadFollowStatus() {
    WidgetsBinding.instance.addPostFrameCallback((_) {
      final authState = ref.read(authControllerProvider);
      if (authState is! AuthStateAuthenticated) return;

      final currentUserId = authState.user.id;
      final actualUserId = _getActualUserId(authState);

      // Don't check follow status for own profile
      if (actualUserId == currentUserId) return;

      // Check if status is already loaded
      final followState = ref.read(followStatusProvider);
      if (!followState.followStatusMap.containsKey(actualUserId)) {
        // Pre-load follow status to prevent UI flicker
        ref
            .read(followStatusProvider.notifier)
            .checkFollowStatus(
              followerId: currentUserId,
              followingId: actualUserId,
            );
      }
    });
  }

  void _onScroll() {
    setState(() {
      _scrollOffset = _scrollController.offset;
    });
  }

  void _onMainTabChanged() {
    if (_tabController.indexIsChanging) return;
    setState(() {
      _selectedMainTab = _tabController.index;
    });
  }

  @override
  void dispose() {
    _tabController.removeListener(_onMainTabChanged);
    _tabController.dispose();
    _subTabController.dispose();
    _reviewsSubTabController.dispose();
    _scrollController.removeListener(_onScroll);
    _scrollController.dispose();
    super.dispose();
  }

  /// Adopts [newLength] as the main-tab controller length IMMEDIATELY.
  ///
  /// Must run during build, BEFORE the TabBar/TabBarView of this frame are
  /// created: Flutter's tab debug assertions validate the controller length
  /// against the rendered tabs on every frame. A post-frame resize builds
  /// the first seller frame with a 3-length controller against 4 tabs,
  /// which asserts ("length 3 does not match 4 tabs") and cascades into
  /// subtree teardown errors (deactivated Focus scopes, RenderErrorBox).
  ///
  /// The superseded controller is disposed AFTER the current frame so the
  /// previous frame's TabBar (still attached to it during the element
  /// update) can detach cleanly in didUpdateWidget.
  void _adoptTabLength(int newLength) {
    if (_currentTabLength == newLength || !mounted) return;
    final oldController = _tabController;
    final newIndex = oldController.index < newLength ? oldController.index : 0;

    oldController.removeListener(_onMainTabChanged);
    _currentTabLength = newLength;
    _tabController = TabController(
      length: newLength,
      vsync: this,
      initialIndex: newIndex,
    );
    _tabController.addListener(_onMainTabChanged);
    _selectedMainTab = newIndex;

    WidgetsBinding.instance.addPostFrameCallback((_) {
      oldController.dispose();
    });
  }

  // Calculate collapse progress (0.0 = expanded, 1.0 = collapsed)
  double get _collapseProgress {
    // Extend range to slow down avatar animation (+60px more scroll)
    const collapseStart = (_coverPhotoHeight - _headerCollapsedHeight) + 60;
    if (_scrollOffset <= 0) return 0.0;
    if (_scrollOffset >= collapseStart) return 1.0;
    return _scrollOffset / collapseStart;
  }

  bool _isShowcaseTabSelected(bool isSeller) =>
      isSeller && _selectedMainTab == 0;

  // Reviews tab index within the main tab row: sellers get Showcase first,
  // buyers do not.
  int _reviewsTabIndex(bool isSeller) => isSeller ? 2 : 1;

  // Only seller profiles carry received/given reviews sub-tabs; the pinned
  // sub-tab header renders only while that main tab is selected (mirrors the
  // Showcase sub-tab behavior).
  bool _isReviewsSubTabVisible(bool isSeller) =>
      isSeller && _selectedMainTab == _reviewsTabIndex(isSeller);

  int _getTabCount(bool isSeller) => isSeller ? 4 : 3;

  List<Widget> _getTabs(bool isSeller) {
    if (isSeller) {
      return [
        Tab(text: context.l10n.profileTabShowcase),
        Tab(text: context.l10n.profileTabFeed),
        Tab(text: context.l10n.profileTabReviews),
        Tab(text: context.l10n.profileTabAbout),
      ];
    }
    return [
      Tab(text: context.l10n.profileTabFeed),
      Tab(text: context.l10n.profileTabReviews),
      Tab(text: context.l10n.profileTabAbout),
    ];
  }

  List<Widget> _getTabViews(bool isSeller, String userId, AuthState authState) {
    final isOwnProfile = _isOwnProfile(authState);
    if (isSeller) {
      return [
        ProfileStoreTab(userId: userId, subTabController: _subTabController),
        ProfileFeedTab(userId: userId),
        ProfileReviewsTab(
          userId: userId,
          isSeller: true,
          subTabController: _reviewsSubTabController,
        ),
        ProfileAboutTab(userId: userId, isOwnProfile: isOwnProfile),
      ];
    }
    return [
      ProfileFeedTab(userId: userId),
      ProfileReviewsTab(userId: userId, isSeller: false),
      ProfileAboutTab(userId: userId, isOwnProfile: isOwnProfile),
    ];
  }

  String _getUserDisplayName(AuthState authState) {
    if (_isOwnProfile(authState) && authState is AuthStateAuthenticated) {
      return '@${authState.user.username}';
    }
    // Canonical viewed source — shares the gate's cache, never a second GET.
    final profileViewAsync = ref.watch(
      profileViewDataProvider(_getActualUserId(authState)),
    );
    final user = profileViewAsync.value?.user;
    if (user != null) {
      return '@${user.username}';
    }
    return profileViewAsync.isLoading
        ? context.l10n.chatLoading
        : context.l10n.profileFallbackTitle;
  }

  String _getActualUserId(AuthState authState) {
    if (widget.userId == 'current_user' &&
        authState is AuthStateAuthenticated) {
      return authState.user.id;
    }
    return widget.userId;
  }

  bool _isOwnProfile(AuthState authState) {
    if (authState is AuthStateAuthenticated) {
      return _getActualUserId(authState) == authState.user.id;
    }
    return false;
  }

  @override
  Widget build(BuildContext context) {
    final scheme = Theme.of(context).colorScheme;
    final authState = ref.watch(authControllerProvider);
    if (authState is AuthStateAuthenticated) {
      _selfUserId = authState.user.id;
    }

    // SELF-PROFILE STATE GATE (single source: auth state).
    //
    // `/profile` is the canonical own-profile intent (`current_user`). When the
    // session is not authenticated there is no profile identity to resolve:
    // the screen renders the guest/loading/error outcome instead of asking the
    // public profile provider for an id that does not exist. A screen instance
    // originally built for its own concrete id drops to the same guest surface
    // once that authenticated session ends. A concrete `/user/:id` target with
    // no self history remains a public viewed profile and is handled below.
    final isSelfProfile =
        _isSelfProfileIntent(widget.userId) ||
        (authState is! AuthStateAuthenticated &&
            _selfUserId != null &&
            _selfUserId == widget.userId);
    if (isSelfProfile && authState is! AuthStateAuthenticated) {
      return _buildNonAuthenticatedSelfProfile(authState);
    }

    final actualUserId = _getActualUserId(authState);
    final isOwnProfile = _isOwnProfile(authState);

    if (!isOwnProfile) {
      // CANONICAL VIEWED SOURCE: one GET supplies identity + extension.
      // userDataProvider is legacy and must not be consulted for viewed
      // profiles (it fetched the same backend object a second time).
      final profileViewAsync = ref.watch(profileViewDataProvider(actualUserId));
      return profileViewAsync.when(
        loading: () => _buildViewedProfileLoadingState(),
        error: (error, _) =>
            _buildViewedProfileErrorState(userId: actualUserId, error: error),
        data: (view) {
          if (view == null) {
            return _buildViewedProfileUnavailableState();
          }

          final isSeller = view.user.hasCreatedSellerProfile;
          final profileData = _getProfileData(
            context.l10n,
            authState,
            actualUserId,
            viewedView: view,
          );
          final lifecycle =
              (profileData['lifecycle'] as ContentLifecycle?) ??
              ContentLifecycle.active;

          return _buildProfileScaffold(
            context: context,
            scheme: scheme,
            authState: authState,
            actualUserId: actualUserId,
            isOwnProfile: false,
            isSeller: isSeller,
            profileData: profileData,
            lifecycle: lifecycle,
          );
        },
      );
    }

    // The authenticated account snapshot IS the hydrated profile authority.
    // `unknown` seller axes here mean the wire omitted a field — it is not an
    // in-flight load, so it must never park a fully authenticated profile on a
    // permanent skeleton. Fail closed to the non-seller presentation instead.
    final isSeller =
        ref.watch(sellerIdentityStatusProvider) == SellerIdentityStatus.seller;
    final profileData = _getProfileData(context.l10n, authState, actualUserId);
    // E5.2 — Lifecycle drives action-button gating + sensitive-section
    // suppression. Sourced from response.identity.lifecycle (never from raw
    // accountStatus). Defaults to active for own-profile and for any
    // surface that does not (yet) emit the canonical identity card.
    final lifecycle =
        (profileData['lifecycle'] as ContentLifecycle?) ??
        ContentLifecycle.active;

    return _buildProfileScaffold(
      context: context,
      scheme: scheme,
      authState: authState,
      actualUserId: actualUserId,
      isOwnProfile: true,
      isSeller: isSeller,
      profileData: profileData,
      lifecycle: lifecycle,
    );
  }

  Widget _buildProfileScaffold({
    required BuildContext context,
    required ColorScheme scheme,
    required AuthState authState,
    required String actualUserId,
    required bool isOwnProfile,
    required bool isSeller,
    required Map<String, dynamic> profileData,
    required ContentLifecycle lifecycle,
  }) {
    final newTabLength = _getTabCount(isSeller);
    // Synchronous adopt during build: the TabBar/TabBarView created below
    // must see a controller whose length already matches this frame's tab
    // count (see _adoptTabLength for the assertion cascade this prevents).
    _adoptTabLength(newTabLength);

    // Persistent commerce restriction status is shown ONLY on the user's own
    // profile, sourced from the authenticated self snapshot — never from the
    // public profile provider (which must not carry restriction data).
    final commerceRestriction = isOwnProfile
        ? ref.watch(authenticatedUserProvider)?.commerceRestriction
        : null;

    // Header height is now fixed - cover photo + avatar overlap space
    // Avatar overlaps into content area, give it some breathing room
    final statusBarHeight = MediaQuery.of(context).padding.top;
    const avatarOverlapSpace = 32.0; // Reduced for tighter spacing
    final headerExpandedHeight =
        _coverPhotoHeight + statusBarHeight + avatarOverlapSpace;

    return Scaffold(
      body: NestedScrollView(
        controller: _scrollController,
        headerSliverBuilder: (context, innerBoxIsScrolled) {
          // Block membership is tri-state: show the banner only on confirmed
          // `blocked`. While loading or on error the status is UNKNOWN — the
          // banner stays hidden rather than claiming either state.
          final blockMembership =
              !isOwnProfile
                  ? blockMembershipOf(
                    ref.watch(blockedUserIdsProvider),
                    actualUserId,
                  )
                  : BlockMembership.unblocked;

          return [
            // Custom collapsing AppBar with cover photo
            SliverAppBar(
              expandedHeight: headerExpandedHeight,
              pinned: true,
              leading: _buildBackButton(scheme),
              // Title removed - using FlexibleSpaceBar.title for smooth walk animation
              actions: _buildAppBarActions(
                scheme,
                isOwnProfile,
                authState,
                lifecycle,
              ),
              flexibleSpace: _buildExpandedHeader(
                context,
                scheme,
                actualUserId,
                isSeller,
                profileData,
              ),
            ),

            // Blocked banner
            if (blockMembership == BlockMembership.blocked)
              SliverToBoxAdapter(
                child: BlockedUserBanner(
                  displayName: _getUserDisplayName(authState),
                  onUnblock: () => _handleUnblockUser(actualUserId),
                  isLoading: ref.watch(
                    blockActionsProvider.select(
                      (s) => s.pendingTargetIds.contains(actualUserId),
                    ),
                  ),
                ),
              ),

            // Own-profile persistent commerce restriction status. Only a
            // confirmed `active` status renders; `inactive` and `unknown` do
            // not produce an active banner.
            if (commerceRestriction != null && commerceRestriction.isActive)
              SliverToBoxAdapter(
                child: CommerceRestrictionBanner(
                  restriction: commerceRestriction,
                ),
              ),

            // Profile info (farm/location/bio) + Stats section
            SliverToBoxAdapter(
              child: _buildProfileInfoAndStats(
                scheme: scheme,
                userId: actualUserId,
                isSeller: isSeller,
                profileData: profileData,
                lifecycle: lifecycle,
              ),
            ),

            // Main TabBar (sticky)
            SliverPersistentHeader(
              pinned: true,
              delegate: _SliverTabBarDelegate(
                TabBar(controller: _tabController, tabs: _getTabs(isSeller)),
                scheme: scheme,
              ),
            ),

            // Sub-tabs for Showcase
            if (_isShowcaseTabSelected(isSeller))
              SliverPersistentHeader(
                pinned: true,
                delegate: _SliverSubTabBarDelegate(
                  TabBar(
                    controller: _subTabController,
                    labelPadding: const EdgeInsets.symmetric(
                      horizontal: AppMetrics.p16,
                    ),
                    tabs: [
                      Tab(text: context.l10n.profileTabForSale, height: 40),
                      Tab(text: context.l10n.resourceTypeAuction, height: 40),
                    ],
                  ),
                  scheme: scheme,
                ),
              ),

            // Sub-tabs for Reviews (Received vs Given) — same pinned-header
            // pattern as Showcase, only for seller profiles while the Reviews
            // main tab is selected. The panels swipe via the shared controller.
            if (_isReviewsSubTabVisible(isSeller))
              SliverPersistentHeader(
                pinned: true,
                delegate: _SliverSubTabBarDelegate(
                  TabBar(
                    controller: _reviewsSubTabController,
                    labelPadding: const EdgeInsets.symmetric(
                      horizontal: AppMetrics.p16,
                    ),
                    tabs: [
                      Tab(
                        text: context.l10n.profileReviewsReceived,
                        height: 40,
                      ),
                      Tab(text: context.l10n.profileReviewsGiven, height: 40),
                    ],
                  ),
                  scheme: scheme,
                ),
              ),
          ];
        },
        body: SafeArea(
          top: false,
          child: TabBarView(
            controller: _tabController,
            children: _getTabViews(isSeller, actualUserId, authState),
          ),
        ),
      ),
    );
  }

  Widget _buildViewedProfileLoadingState() {
    // CANONICAL loading presentation: LoadingIndicator. Loading is its own
    // semantic state — it never borrows the empty-state surface.
    return Scaffold(
      body: SafeArea(
        child: const Center(child: LoadingIndicator(size: LoadingSize.large)),
      ),
    );
  }

  /// Whether [userId] denotes "this account's own profile" rather than a
  /// concrete viewed user. Both the explicit `current_user` intent and the
  /// legacy empty sentinel are self intents.
  bool _isSelfProfileIntent(String userId) =>
      userId.isEmpty || userId == 'current_user';

  /// Own-profile outcome for a session that is NOT authenticated.
  ///
  /// - restoring/establishing → real loading (bounded by the auth state machine)
  /// - backend unreachable/rejected → page error + retry (network/server honesty)
  /// - guest/unauthenticated/auth error → guest profile with Sign In / Sign Up
  ///
  /// It never asks the public profile provider for an identity: a guest has
  /// none, and no fallback user id may be invented.
  Widget _buildNonAuthenticatedSelfProfile(AuthState authState) {
    if (isAuthResolvingState(authState)) {
      return _buildViewedProfileLoadingState();
    }
    if (authState is AuthStateBackendUnavailable ||
        authState is AuthStateBackendFailure) {
      return Scaffold(
        body: SafeArea(
          child: PageErrorState(
            onRetry: () =>
                ref.read(authControllerProvider.notifier).retryBackendSync(),
          ),
        ),
      );
    }
    return _buildGuestProfileState();
  }

  /// Guest profile surface: reachable without a session, never a dead skeleton.
  Widget _buildGuestProfileState() {
    final scheme = Theme.of(context).colorScheme;
    final l10n = context.l10n;

    return Scaffold(
      appBar: AppBar(title: Text(l10n.profile)),
      body: SafeArea(
        child: Center(
          child: SingleChildScrollView(
            padding: const EdgeInsets.all(AppMetrics.p24),
            child: Column(
              mainAxisSize: MainAxisSize.min,
              children: [
                Container(
                  width: 80,
                  height: 80,
                  decoration: BoxDecoration(
                    color: scheme.surfaceContainerHighest,
                    shape: BoxShape.circle,
                  ),
                  child: Icon(
                    Icons.person_outline,
                    size: AppIconSize.display,
                    color: scheme.onSurfaceVariant,
                  ),
                ),
                const SizedBox(height: 24),
                Text(
                  l10n.guest,
                  style: context.typeRoles.titleProminent.copyWith(
                    fontWeight: FontWeight.w600,
                    color: scheme.onSurface,
                  ),
                  textAlign: TextAlign.center,
                ),
                const SizedBox(height: 12),
                Text(
                  l10n.signInSubtitle,
                  style: context.typeRoles.bodyDense.copyWith(
                    color: scheme.onSurfaceVariant,
                  ),
                  textAlign: TextAlign.center,
                ),
                const SizedBox(height: 32),
                SizedBox(
                  width: double.infinity,
                  child: FilledButton(
                    onPressed: () =>
                        ref.read(navigationHandlerProvider).navigateToSignIn(),
                    child: Text(l10n.drawerSignIn),
                  ),
                ),
                const SizedBox(height: 12),
                SizedBox(
                  width: double.infinity,
                  child: OutlinedButton(
                    onPressed: () =>
                        ref.read(navigationHandlerProvider).navigateToSignUp(),
                    child: Text(l10n.drawerSignUp),
                  ),
                ),
              ],
            ),
          ),
        ),
      ),
    );
  }

  Widget _buildViewedProfileErrorState({
    required String userId,
    required Object error,
  }) {
    // Technical detail is logged, never rendered: PageErrorState takes no
    // copy input, so `error` cannot reach the screen.
    _logProfileLoadError(error, userId: userId);
    return Scaffold(
      body: SafeArea(
        child: PageErrorState(
          onRetry: () => ref.invalidate(profileViewDataProvider(userId)),
        ),
      ),
    );
  }

  Widget _buildViewedProfileUnavailableState() {
    return Scaffold(
      body: SafeArea(
        child: EmptyState(
          title: context.l10n.profileUnavailableTitle,
          subtitle: context.l10n.profileUnavailableBody,
          icon: Icons.person_off_outlined,
          type: EmptyStateType.noData,
        ),
      ),
    );
  }

  /// Full error detail belongs to logging only: the page-level error
  /// surface ([PageErrorState]) renders localized copy and takes no
  /// technical input, so raw `error.toString()` (which can embed
  /// provider/stack dumps hundreds of thousands of characters long) can
  /// never reach a `Text`.
  void _logProfileLoadError(Object error, {String? userId}) {
    LoggerService.instance.error(
      'ProfileScreen: load error${userId != null ? ' for userId=$userId' : ''}',
      extra: {'error': error.toString().trim()},
    );
  }

  Widget _buildBackButton(ColorScheme scheme) {
    return IconButton(
      icon: Container(
        padding: const EdgeInsets.all(AppMetrics.p8),
        decoration: BoxDecoration(
          color: _collapseProgress < 0.5
              ? scheme.shadow.withValues(alpha: 0.3)
              : Colors.transparent,
          shape: BoxShape.circle,
        ),
        child: Icon(
          Icons.arrow_back,
          color: _collapseProgress < 0.5
              ? scheme.onPrimary
              : (scheme.onSurface),
          size: AppIconSize.action,
          semanticLabel: context.l10n.back,
        ),
      ),
      onPressed: () {
        if (Navigator.of(context).canPop()) Navigator.of(context).pop();
      },
    );
  }

  List<Widget> _buildAppBarActions(
    ColorScheme scheme,
    bool isOwnProfile,
    AuthState authState,
    ContentLifecycle lifecycle,
  ) {
    final iconColor = _collapseProgress < 0.5
        ? scheme.onPrimary
        : (scheme.onSurface);

    final bgColor = _collapseProgress < 0.5
        ? scheme.shadow.withValues(alpha: 0.3)
        : Colors.transparent;

    // E5.2 — Share is target-user action; suppress on degraded. Block/report
    // remain active — degraded identities must still be reportable/blockable.
    final actionsDisabled = profileLifecycleDisablesTargetActions(lifecycle);

    // CANONICAL: AppBar is navigation/overflow only. Primary CTAs
    // (Edit/Share/Follow/Message) live exclusively in ProfileActions
    // below the header (single authority, no duplication).
    //
    if (isOwnProfile) {
      return [
        IconButton(
          icon: Container(
            padding: const EdgeInsets.all(AppMetrics.p8),
            decoration: BoxDecoration(color: bgColor, shape: BoxShape.circle),
            child: Icon(
              Icons.settings_outlined,
              color: iconColor,
              size: AppIconSize.action,
            ),
          ),
          onPressed: () => _navigateToSettings(context),
          tooltip: context.l10n.profileSettingsTooltip,
        ),
      ];
    } else {
      return [
        PopupMoreOptionsButton(
          contentType: PopupMoreOptionsPostType.profile,
          isCreator: false,
          isDeleting: false,
          onShare: actionsDisabled ? null : _handleShareProfile,
          onBlock: _handleBlockUser,
          onReport: _handleReportUser,
          iconColor: iconColor,
        ),
      ];
    }
  }

  Widget _buildExpandedHeader(
    BuildContext context,
    ColorScheme scheme,
    String userId,
    bool isSeller,
    Map<String, dynamic> profileData,
  ) {
    final statusBarHeight = MediaQuery.of(context).padding.top;
    final coverHeight = _coverPhotoHeight + statusBarHeight;

    return Stack(
      fit: StackFit.expand,
      clipBehavior: Clip.hardEdge, // Clip overflow during collapse animation
      children: [
        // Cover photo background
        Positioned(
          top: 0,
          left: 0,
          right: 0,
          height: coverHeight,
          child: ProfileCover(
            coverPhotoUrl: profileData['coverPhotoUrl'] as String?,
            coverState: profileData['coverState'] as ProfileCoverState,
            height: coverHeight,
            collapseProgress:
                _collapseProgress, // Pass collapse state for smooth fade
          ),
        ),

        // Flying avatar with name & username - animates from expanded to AppBar
        _buildFlyingAvatarWithInfo(
          context,
          scheme,
          profileData,
          isSeller,
          userId,
          coverHeight,
        ),
      ],
    );
  }

  /// Avatar, nama, dan username yang terbang bersama dari expanded ke AppBar
  Widget _buildFlyingAvatarWithInfo(
    BuildContext context,
    ColorScheme scheme,
    Map<String, dynamic> profileData,
    bool isSeller,
    String userId,
    double coverHeight,
  ) {
    final statusBarHeight = MediaQuery.of(context).padding.top;

    // === Avatar Animation ===
    // Start position (expanded): overlapping cover at bottom
    final avatarStartTop = coverHeight - (_avatarSize / 2);
    final avatarStartLeft = 16.0;
    final avatarStartSize = _avatarSize;

    // End position (collapsed): in AppBar after back button
    final avatarEndTop =
        statusBarHeight + (kToolbarHeight - _avatarCollapsedSize) / 2;
    final avatarEndLeft = 56.0;
    final avatarEndSize = _avatarCollapsedSize;

    // Interpolate avatar
    final currentAvatarTop = _lerp(
      avatarStartTop,
      avatarEndTop,
      _collapseProgress,
    );
    final currentAvatarLeft = _lerp(
      avatarStartLeft,
      avatarEndLeft,
      _collapseProgress,
    );
    final currentAvatarSize = _lerp(
      avatarStartSize,
      avatarEndSize,
      _collapseProgress,
    );

    // === Identity Animation ===
    // Start position: beside avatar, vertically centered with avatar
    // Text height (handle + optional farm line) ~36px
    final textHeight = 36.0;
    final textStartTop = avatarStartTop + ((_avatarSize - textHeight) / 2);
    final textStartLeft = 16 + _avatarSize + 12.0; // beside avatar
    final nameStartSize = 18.0;
    final usernameStartSize = 13.0;

    // End position: beside avatar in AppBar
    final textEndTop =
        statusBarHeight +
        (kToolbarHeight - 36) /
            2; // center vertically (name + username height ~36)
    final textEndLeft =
        56.0 + _avatarCollapsedSize + 8.0; // after avatar + spacing
    final nameEndSize = 14.0;
    final usernameEndSize = 11.0;

    // Right constraint: minimal when expanded, space for 3 action buttons when collapsed
    const textStartRight = 16.0; // just padding when expanded
    const textEndRight =
        150.0; // space for 3 action buttons (~48px each + padding)

    // Interpolate text positions
    final currentTextTop = _lerp(textStartTop, textEndTop, _collapseProgress);
    final currentTextLeft = _lerp(
      textStartLeft,
      textEndLeft,
      _collapseProgress,
    );
    final currentTextRight = _lerp(
      textStartRight,
      textEndRight,
      _collapseProgress,
    );
    final currentNameSize = _lerp(
      nameStartSize,
      nameEndSize,
      _collapseProgress,
    );
    final currentUsernameSize = _lerp(
      usernameStartSize,
      usernameEndSize,
      _collapseProgress,
    );

    // The pairing rule lives in ONE place — the identity model. This screen
    // only renders the labels it was handed; it never composes the order.
    final primaryIdentityLine =
        (profileData['identityPrimary'] ?? profileData['name']) as String;
    final secondaryIdentityLine = profileData['identitySecondary'] as String?;

    // Color interpolation for better visibility when collapsed
    // Name: stays high contrast
    // Username: gets darker/more visible when collapsed
    final nameColor = scheme.onSurface;

    // Username color transitions to same as name when collapsed for better visibility
    final secondaryExpandedColor = scheme.onSurfaceVariant;
    final secondaryCollapsedColor = secondaryExpandedColor;
    final secondaryColor = Color.lerp(
      secondaryExpandedColor,
      secondaryCollapsedColor,
      _collapseProgress,
    )!;

    return Stack(
      children: [
        // Flying Avatar
        Positioned(
          top: currentAvatarTop,
          left: currentAvatarLeft,
          child: OnlineBadge(
            userId: userId,
            // hide online indicator when collapsed
            enabled: _collapseProgress < 0.5,
            child: SellerAvatar(
              userId: userId,
              avatarUrl: profileData['avatar'] as String?,
              storeImageUrl: profileData['farmPhotoUrl'] as String?,
              isSeller: isSeller,
              size: currentAvatarSize,
              // Visual size animates; decode/cache identity is pinned.
              cacheWidth: _avatarDecodeWidth,
              onTap: () {},
            ),
          ),
        ),

        // Flying identity lines
        Positioned(
          top: currentTextTop,
          left: currentTextLeft,
          right: currentTextRight,
          child: Column(
            crossAxisAlignment: CrossAxisAlignment.start,
            mainAxisSize: MainAxisSize.min,
            children: [
              // Primary identity line — store name when the user has a store,
              // otherwise the handle. The Verified badge is the canonical KYC
              // projection: the owner's self-scoped status, or the public
              // `is_kyc_verified` boolean for a viewed profile. No legacy flag
              // can fabricate it.
              Row(
                mainAxisSize: MainAxisSize.min,
                children: [
                  Flexible(
                    child: Text(
                      primaryIdentityLine,
                      style: TextStyle(
                        fontSize: currentNameSize,
                        fontWeight: FontWeight.bold,
                        color: nameColor,
                      ),
                      maxLines: 1,
                      overflow: TextOverflow.ellipsis,
                    ),
                  ),
                  if (profileData['isVerified'] == true) ...[
                    const SizedBox(width: 4),
                    Icon(
                      Icons.verified,
                      size: AppIconSize.inlineGlyph,
                      color: context.statusColors.info,
                    ),
                  ],
                ],
              ),
              if (secondaryIdentityLine != null) ...[
                Text(
                  secondaryIdentityLine,
                  style: TextStyle(
                    fontSize: currentUsernameSize,
                    color: secondaryColor,
                  ),
                  maxLines: 1,
                  overflow: TextOverflow.ellipsis,
                ),
              ],
            ],
          ),
        ),
      ],
    );
  }

  double _lerp(double start, double end, double progress) {
    return start + (end - start) * progress;
  }

  /// Profile info (farm/location/bio) + Stats section
  /// Semua konten ini ikut scroll, tidak collapse
  Widget _buildProfileInfoAndStats({
    required ColorScheme scheme,
    required String userId,
    required bool isSeller,
    required Map<String, dynamic> profileData,
    required ContentLifecycle lifecycle,
  }) {
    final authState = ref.watch(authControllerProvider);
    final isOwnProfile = _isOwnProfile(authState);

    return Container(
      color: scheme.surface,
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.start,
        mainAxisSize: MainAxisSize.min,
        children: [
          // Action buttons (Edit/Share for own profile, Follow/Message for others)
          // E5.2 — lifecycle gates target-user actions for non-own profiles.
          Padding(
            padding: const EdgeInsets.fromLTRB(
              AppMetrics.p16,
              AppMetrics.p12,
              AppMetrics.p16,
              AppMetrics.p12,
            ),
            child: ProfileActions(
              userId: userId,
              isOwnProfile: isOwnProfile,
              onEditProfile: () => _navigateToEditProfile(),
              onShare: () => _handleShareProfile(),
              onMessage: () => _handleMessageAction(userId),
              lifecycle: lifecycle,
            ),
          ),

          // Seller reputation tier badge (pro/elite only; null/basic hides
          // inside the widget itself). Ported from the purged duplicate
          // header builder — profile header is a documented SellerTierBadge
          // surface and the data was already prepared but never rendered.
          if (profileData['sellerTier'] != null) ...[
            Padding(
              padding: const EdgeInsets.fromLTRB(
                AppMetrics.p16,
                AppMetrics.p0,
                AppMetrics.p16,
                AppMetrics.p12,
              ),
              child: Align(
                alignment: Alignment.centerLeft,
                child: SellerTierBadge(
                  tier: profileData['sellerTier'] as String?,
                ),
              ),
            ),
          ],

          // Profile info section (location, bio)
          if (_hasProfileInfo(profileData, isSeller))
            Padding(
              padding: const EdgeInsets.fromLTRB(
                AppMetrics.p16,
                AppMetrics.p0,
                AppMetrics.p16,
                AppMetrics.p12,
              ), // Reduce top padding to minimize gap
              child: Column(
                crossAxisAlignment: CrossAxisAlignment.start,
                mainAxisSize: MainAxisSize.min,
                children: [
                  // Location — the ADDRESS TEXT always comes from the user's
                  // own address (never a map result). It is clickable ONLY when
                  // this user explicitly shared a map location.
                  if (profileData['location'] != null &&
                      profileData['location'].toString().isNotEmpty) ...[
                    LocationMapLink(
                      location: profileData['mapLocation'] as MapLocation?,
                      text: profileData['location'].toString(),
                      mode: AddressLocationMode.compact,
                      style: context.typeRoles.labelMicro.copyWith(
                        color: scheme.onSurfaceVariant,
                      ),
                    ),
                    const SizedBox(height: 8),
                  ],

                  // Bio
                  if (profileData['bio'] != null &&
                      profileData['bio'].toString().trim().isNotEmpty)
                    Text(
                      profileData['bio'],
                      style: context.typeRoles.bodyDense.copyWith(
                        color: scheme.onSurfaceVariant,
                        height: 1.3,
                      ),
                    ),
                ],
              ),
            ),

          // Stats section
          ProfileStats(userId: userId, isSeller: isSeller),
        ],
      ),
    );
  }

  /// Check if profile has any info to display (farm/location/bio)
  bool _hasProfileInfo(Map<String, dynamic> profileData, bool isSeller) {
    final hasFarm =
        isSeller &&
        profileData['farmName'] != null &&
        profileData['farmName'].toString().isNotEmpty;
    final hasLocation =
        profileData['location'] != null &&
        profileData['location'].toString().isNotEmpty;
    final hasBio =
        profileData['bio'] != null &&
        profileData['bio'].toString().trim().isNotEmpty;

    return hasFarm || hasLocation || hasBio;
  }

  void _navigateToEditProfile() {
    // Use centralized provider (TANGGUNG_JAWAB_MODUL compliance)
    final currentUser = ref.read(authenticatedUserProvider);
    if (currentUser == null) return;

    context.push(
      RoutePaths.editProfile,
      extra: UnifiedEditProfileSection.personal,
    );
  }

  // === Data & Navigation Methods ===

  Map<String, dynamic> _getProfileData(
    AppLocalizations l10n,
    AuthState authState,
    String userId, {
    ProfileViewData? viewedView,
  }) {
    final isOwnProfile = _isOwnProfile(authState);

    // ONE AUTHORITY FOR THIS PAGE: a single GET supplies cover + location for
    // both own and viewed profiles. Viewed snapshots arrive from the caller
    // (already gated on profileViewDataProvider); own profiles read the same
    // provider here for cover/map only — never for identity.
    //
    // The profile stream (30s polling) and the client-side address
    // composition are gone — the backend owns the public origin line.
    //
    // Cover existence is an explicit state, not a nullable URL: while the GET
    // is in flight `.value` is null, but that is UNKNOWN, not MISSING. The
    // cover widget must never paint the official default for unknown/error.
    final profileViewAsync = viewedView != null
        ? AsyncData<ProfileViewData?>(viewedView)
        : ref.watch(profileViewDataProvider(userId));
    final profileView = profileViewAsync.value;
    final coverPhotoUrl = profileView?.profile.coverPhotoUrl;
    final coverState = _coverStateFor(profileViewAsync);
    final location = _publicLocation(profileView?.profile);

    // OWN PROFILE: identity comes EXCLUSIVELY from the hydrated session
    // snapshot. The public viewed projection is never consulted for self.
    if (isOwnProfile && authState is AuthStateAuthenticated) {
      final user = authState.user;
      // ONE identity rule: the pairing order (store name primary, handle
      // secondary) is implemented once, in the identity model.
      final identity = SellerIdentityData(
        userId: user.id,
        username: user.username,
        storeName: user.storeName,
      );
      // E5.2 — Own profile is never degraded from the viewer's own POV;
      // the canonical lifecycle source is the public profile fetch
      // (/users/:id), not /users/me. Force active here so the header
      // renders normally even if /users/me happens to surface a lifecycle
      // hint in the future.
      return {
        'name': '@${user.username}',
        // Store identity travels with the identity payload itself: the
        // hydrated session snapshot for own profile, the public projection
        // for a viewed user. The profile stream is not an identity source.
        'farmName': user.storeName,
        'identityPrimary': identity.primaryLabel ?? '@${user.username}',
        'identitySecondary': identity.secondaryLabel,
        'username': '@${user.username}',
        'avatar': user.avatarUrl,
        'bio': user.bio,
        'location': location,
        // Own profile: only a shared map location is clickable.
        'mapLocation': profileView?.profile.publicMapLocation,
        'farmPhotoUrl': user.storeImageUrl,
        'coverPhotoUrl': coverPhotoUrl,
        'coverState': coverState,
        // Canonical KYC badge: only an authoritative approved status earns
        // the badge. Unknown/loading never renders as verified.
        'isVerified': ref.watch(userVerificationNotifierProvider).isVerified,
        'lifecycle': ContentLifecycle.active,
        'sellerTier': null, // Own profile: tier not exposed via /users/me
      };
    }

    // VIEWED PROFILE: the public snapshot IS the identity authority. It is
    // independent of the viewer's auth state — a guest, an error/degraded
    // viewer, and an authenticated viewer all render the same public identity
    // when the canonical public GET succeeded.
    if (viewedView?.user != null) {
      final user = viewedView!.user;
      // E5.2 — Canonical lifecycle from response.identity.lifecycle.
      // Degraded identities receive a redacted placeholder name, neutral
      // avatar (null), and have bio/location/farm suppressed so the
      // profile-detail surface renders an honest tombstone instead of
      // a stale active-looking card.
      final lifecycle = user.lifecycle;
      final degraded = lifecycle.isDegraded;
      final renderedName = degraded
          ? contentLifecycleRedactionLabel(l10n, lifecycle)
          : '@${user.username}';
      final renderedUsername = degraded ? '' : '@${user.username}';
      final renderedAvatar = degraded ? null : user.avatarUrl;
      final renderedBio = degraded ? null : (user.bio ?? '');
      // ONE identity rule — the same model getters every other surface uses.
      final identity = SellerIdentityData(
        userId: user.id,
        username: user.username,
        storeName: degraded ? null : user.storeName,
      );
      final renderedIdentityPrimary = degraded
          ? renderedName
          : (identity.primaryLabel ?? renderedUsername);
      final renderedIdentitySecondary = degraded
          ? null
          : identity.secondaryLabel;
      final renderedFarmName = degraded ? null : user.storeName;
      final renderedFarmPhoto = degraded ? null : user.storeImageUrl;
      final renderedLocation = degraded ? null : location;

      return {
        'name': renderedName,
        'farmName': renderedFarmName,
        'identityPrimary': renderedIdentityPrimary,
        'identitySecondary': renderedIdentitySecondary,
        'username': renderedUsername,
        'avatar': renderedAvatar,
        'bio': renderedBio,
        'location': renderedLocation,
        // A degraded identity exposes no map affordance either.
        'mapLocation': degraded ? null : profileView?.profile.publicMapLocation,
        'farmPhotoUrl': renderedFarmPhoto,
        // A degraded identity is a redaction, not a confirmed absence: the
        // backend suppresses cover media for any non-active lifecycle. Keep
        // that state explicit; the official default is the public
        // placeholder for the unavailable (redacted) cover.
        'coverPhotoUrl': degraded ? null : coverPhotoUrl,
        'coverState': degraded ? ProfileCoverState.redacted : coverState,
        // Canonical PUBLIC KYC projection for viewed profiles. The backend
        // emits `is_kyc_verified` on PublicUserResponse/identity from
        // user_verifications.status == approved. Degraded identities never
        // affirm trust. (Legacy users.* KYC boolean columns removed
        // backend-side; nothing else feeds this badge.)
        'isVerified': degraded ? false : user.isKycVerified,
        'lifecycle': lifecycle,
        'sellerTier': degraded ? null : user.sellerTier?.apiValue,
      };
    }

    throw StateError('Profile identity unresolved');
  }

  /// Maps the async profile-view state to the canonical cover state.
  ///
  /// A retained previous value (refresh) wins over the transient loading/error
  /// state, so an already-known uploaded cover is never replaced by the
  /// default while the profile is refreshed.
  ProfileCoverState _coverStateFor(AsyncValue<ProfileViewData?> asyncView) {
    final view = asyncView.value;
    if (view != null) {
      final url = view.profile.coverPhotoUrl;
      return url != null && url.trim().isNotEmpty
          ? ProfileCoverState.present
          : ProfileCoverState.missing;
    }
    if (asyncView.isLoading) {
      return ProfileCoverState.loading;
    }
    // No value and not loading: either the read failed, or the provider
    // resolved to null because the profile was not found. Neither is a
    // confirmed "this user has no cover", so neither may show the default.
    return ProfileCoverState.error;
  }

  /// The ONE location value for this page: the backend's public origin line
  /// (city, province of the user's primary address). There is no free-text
  /// profile-location fallback. The client NEVER composes a location from raw
  /// address records — that rule lives server-side.
  String? _publicLocation(ProfileEntity? profile) {
    if (profile == null) return null;
    // ONE authority: the backend derives the public origin from the primary
    // address. There is no free-text fallback.
    return normalizeProfileLocation(profile.publicOriginLine);
  }

  void _navigateToSettings(BuildContext context) {
    context.push(RoutePaths.settings);
  }

  void _handleMessageAction(String userId) {
    final authState = ref.read(authControllerProvider);

    if (authState is! AuthStateAuthenticated) {
      if (mounted) {
        ref.read(navigationHandlerProvider).navigateToSignIn();
      }
      return;
    }

    final currentUserId = authState.user.id;
    final targetUserId = userId;

    // Don't allow messaging yourself
    if (currentUserId == targetUserId) {
      if (mounted) {
        AppSnackBar.showError(context, context.l10n.profileMessageSelf);
      }
      return;
    }

    // LIFECYCLE CONTRACT: navigation only — opening a conversation from a
    // profile must NEVER create it. The pending-direct thread resolves an
    // existing room read-only; the first accepted message creates one
    // atomically server-side, so returning without sending leaves no phantom
    // row in Messages.
    context.push(RoutePaths.chatDirectWith(targetUserId));
  }

  void _handleShareProfile() {
    final authState = ref.read(authControllerProvider);
    if (_isOwnProfile(authState) && authState is AuthStateAuthenticated) {
      // Own profile: identity comes from the session snapshot, never from a
      // public fetch of ourselves.
      _shareUser(authState.user);
      return;
    }
    // Viewed profile: read the canonical snapshot already held by the gate —
    // ref.read on a watched provider performs no additional fetch.
    final actualUserId = _getActualUserId(authState);
    final profileView = ref.read(profileViewDataProvider(actualUserId));

    profileView.whenOrNull(
      data: (view) {
        if (view == null) return;
        _shareUser(view.user);
      },
      error: (error, _) {
        AppSnackBar.showError(context, context.l10n.profileLoadFailed);
      },
      loading: () {
        AppSnackBar.showInfo(context, context.l10n.profileLoadingSnackbar);
      },
    );
  }

  void _shareUser(AuthUser user) {
    // CANONICAL: payload built through the tested share-target builder
    // (@handle title, default description for empty bio, lifecycle
    // guard). Previously this screen duplicated that logic with raw
    // username and no degraded-identity guard.
    final handle = UserIdentityFormatter.formatHandle(user.username);
    final shareTarget = buildProfileShareTarget(
      defaultDescription: handle != null
          ? context.l10n.profileShareText(handle)
          : null,
      userId: user.id,
      username: user.username,
      bio: user.bio,
      avatarUrl: user.avatarUrl,
      lifecycle: user.lifecycle,
    );
    if (shareTarget == null) return;

    // Show share bottom sheet
    ShareBottomSheet.show(context: context, target: shareTarget);
  }

  Future<void> _handleUnblockUser(String userId) async {
    final authState = ref.read(authControllerProvider);
    final displayName = _getUserDisplayName(authState);

    final success = await ref
        .read(blockActionsProvider.notifier)
        .unblockUser(targetUserId: userId, targetDisplayName: displayName);

    if (!mounted) return;

    if (success) {
      AppSnackBar.showSuccess(
        context,
        context.l10n.chatUnblockedSuccess(displayName),
      );
    } else {
      final failure = ref.read(blockActionsProvider).failure;
      AppSnackBar.showError(
        context,
        blockActionFailureMessage(
          context.l10n,
          failure ?? BlockActionFailure.unblockFailed,
        ),
      );
    }
  }

  Future<void> _handleBlockUser() async {
    final authState = ref.read(authControllerProvider);
    final actualUserId = _getActualUserId(authState);
    final displayName = _getUserDisplayName(authState);

    final profileViewAsync = ref.read(profileViewDataProvider(actualUserId));
    final avatarUrl = profileViewAsync.hasValue
        ? profileViewAsync.value?.user.avatarUrl
        : null;

    final confirmed = await AppDialog.confirm(
      context: context,
      title: context.l10n.chatBlockConfirmTitle(displayName),
      content: Column(
        mainAxisSize: MainAxisSize.min,
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          Row(
            crossAxisAlignment: CrossAxisAlignment.start,
            children: [
              Icon(
                Icons.visibility_off_outlined,
                size: AppIconSize.action,
                color: Theme.of(context).colorScheme.onSurfaceVariant,
              ),
              const SizedBox(width: 10),
              Expanded(
                child: Text(
                  context.l10n.chatBlockConsequenceView,
                  style: context.typeRoles.bodyDense.copyWith(
                    color: Theme.of(context).colorScheme.onSurface,
                    height: 1.3,
                  ),
                ),
              ),
            ],
          ),
          const SizedBox(height: 8),
          Row(
            crossAxisAlignment: CrossAxisAlignment.start,
            children: [
              Icon(
                Icons.person_off_outlined,
                size: AppIconSize.action,
                color: Theme.of(context).colorScheme.onSurfaceVariant,
              ),
              const SizedBox(width: 10),
              Expanded(
                child: Text(
                  context.l10n.chatBlockConsequenceVisibility,
                  style: context.typeRoles.bodyDense.copyWith(
                    color: Theme.of(context).colorScheme.onSurface,
                    height: 1.3,
                  ),
                ),
              ),
            ],
          ),
          const SizedBox(height: 8),
          Row(
            crossAxisAlignment: CrossAxisAlignment.start,
            children: [
              Icon(
                Icons.chat_bubble_outline,
                size: AppIconSize.action,
                color: Theme.of(context).colorScheme.onSurfaceVariant,
              ),
              const SizedBox(width: 10),
              Expanded(
                child: Text(
                  context.l10n.chatBlockConsequenceChatHidden,
                  style: context.typeRoles.bodyDense.copyWith(
                    color: Theme.of(context).colorScheme.onSurface,
                    height: 1.3,
                  ),
                ),
              ),
            ],
          ),
          const SizedBox(height: 8),
          Row(
            crossAxisAlignment: CrossAxisAlignment.start,
            children: [
              Icon(
                Icons.people_outline,
                size: AppIconSize.action,
                color: Theme.of(context).colorScheme.onSurfaceVariant,
              ),
              const SizedBox(width: 10),
              Expanded(
                child: Text(
                  context.l10n.chatBlockConsequenceFollowRemoved,
                  style: context.typeRoles.bodyDense.copyWith(
                    color: Theme.of(context).colorScheme.onSurface,
                    height: 1.3,
                  ),
                ),
              ),
            ],
          ),
        ],
      ),
      confirmLabel: context.l10n.chatBlockAction,
      cancelLabel: context.l10n.cancel,
      intent: AppDialogIntent.destructive,
    );

    if (!confirmed || !mounted) return;

    final success = await ref
        .read(blockActionsProvider.notifier)
        .blockUser(
          targetUserId: actualUserId,
          targetDisplayName: displayName,
          targetAvatarUrl: avatarUrl,
        );

    if (!mounted) return;

    if (success) {
      AppSnackBar.showSuccess(
        context,
        context.l10n.chatBlockedSuccess(displayName),
      );
      if (Navigator.of(context).canPop()) Navigator.of(context).pop();
    } else {
      final failure = ref.read(blockActionsProvider).failure;
      AppSnackBar.showError(
        context,
        blockActionFailureMessage(
          context.l10n,
          failure ?? BlockActionFailure.blockFailed,
        ),
      );
    }
  }

  /// Handle report user from profile
  ///
  /// PHASE 2: User reporting is now enabled with proper context capture.
  /// Reports are stored with user context for moderation review.
  Future<void> _handleReportUser() async {
    final authState = ref.read(authControllerProvider);
    if (authState is! AuthStateAuthenticated) {
      if (mounted) {
        ref.read(navigationHandlerProvider).navigateToSignIn();
      }
      return;
    }

    final actualUserId = _getActualUserId(authState);

    // Don't allow reporting yourself
    if (actualUserId == authState.user.id) {
      if (mounted) {
        AppSnackBar.showError(context, context.l10n.chatCannotReportSelf);
      }
      return;
    }

    final displayName = _getUserDisplayName(authState);

    // Open the canonical report destination with user context.
    final result = await context.push<bool>(
      RoutePaths.reportLocation(
        targetType: ReportTargetType.user.name,
        targetId: actualUserId,
      ),
    );

    // After reporting, offer to block the user for immediate protection
    if (result == true && mounted) {
      final shouldBlock = await showReportFollowUpDialog(
        context: context,
        displayName: displayName,
      );
      if (shouldBlock && mounted) {
        _handleBlockUser();
      }
    }
  }
}

/// Delegate for sticky TabBar
class _SliverTabBarDelegate extends SliverPersistentHeaderDelegate {
  final TabBar tabBar;
  final ColorScheme scheme;

  _SliverTabBarDelegate(this.tabBar, {required this.scheme});

  @override
  double get minExtent => tabBar.preferredSize.height;

  @override
  double get maxExtent => tabBar.preferredSize.height;

  @override
  Widget build(BuildContext context, double shrinkOffset, bool overlapsPost) {
    return Container(
      decoration: BoxDecoration(
        color: scheme.surface,
        border: Border(
          bottom: BorderSide(color: scheme.outlineVariant, width: 1),
        ),
      ),
      child: tabBar,
    );
  }

  @override
  bool shouldRebuild(_SliverTabBarDelegate oldDelegate) {
    return tabBar != oldDelegate.tabBar || scheme != oldDelegate.scheme;
  }
}

/// Delegate for sticky Sub-TabBar
class _SliverSubTabBarDelegate extends SliverPersistentHeaderDelegate {
  final TabBar tabBar;
  final ColorScheme scheme;

  _SliverSubTabBarDelegate(this.tabBar, {required this.scheme});

  @override
  double get minExtent => 40;

  @override
  double get maxExtent => 40;

  @override
  Widget build(BuildContext context, double shrinkOffset, bool overlapsPost) {
    return Container(color: scheme.surface, child: tabBar);
  }

  @override
  bool shouldRebuild(_SliverSubTabBarDelegate oldDelegate) {
    return tabBar != oldDelegate.tabBar || scheme != oldDelegate.scheme;
  }
}
