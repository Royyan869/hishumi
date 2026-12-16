import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:hishumi/generated/app_localizations.dart';
import 'package:go_router/go_router.dart';
import 'package:hishumi/core/core.dart';
import 'package:hishumi/domains/social/rating/presentation/providers/rating_provider.dart'
    show getUserRatingSummaryProvider;
import 'package:hishumi/shared/domain/entities/resource_projection.dart';
import 'package:hishumi/domains/chat/chat/presentation/widgets/chat_resource_projection_card.dart';
import 'package:hishumi/shared/widgets/profile_source_card.dart';

void main() {
  testWidgets(
    'ChatResourceProjectionCard renders the canonical profile-source card',
    (tester) async {
      final projection = LiveResourceProjection(
        state: ResourceProjectionState.live,
        resourceType: ResourceProjectionType.profile,
        viewerCapabilities: const ResourceViewerCapabilities.live(
          canInteract: false,
        ),
        resourceId: 'user-widget-1',
        payload: const ProfileLivePayload(
          username: 'alice',
          avatarUrl: null,
          storeName: 'Toko Alice',
          isSeller: true,
          lifecycle: 'active',
        ),
      );

      final router = GoRouter(
        initialLocation: '/',
        routes: [
          GoRoute(
            path: '/',
            builder: (context, state) => Scaffold(
              body: SingleChildScrollView(
                child: ChatResourceProjectionCard(
                  resourceProjection: projection,
                ),
              ),
            ),
          ),
          GoRoute(
            path: '/user/user-widget-1',
            builder: (context, state) =>
                const Scaffold(body: Text('profile destination')),
          ),
        ],
      );

      await tester.pumpWidget(
        ProviderScope(
          overrides: [
            // NOTE 4E-4: legacy profileStreamProvider seal removed — unread
            // in production (canonical reads use profileViewDataProvider).
            getUserRatingSummaryProvider.overrideWith(
              (ref, String userId) async => Result.error('no rating here'),
            ),
          ],
          child: MaterialApp.router(
            localizationsDelegates: AppLocalizations.localizationsDelegates,
            supportedLocales: AppLocalizations.supportedLocales,
            locale: const Locale('id'),
            routerConfig: router,
          ),
        ),
      );
      await tester.pumpAndSettle();

      // Owner design: store name primary, @handle secondary — no envelope
      // badges or metadata on the profile card.
      expect(find.byType(ProfileSourceCard), findsOneWidget);
      expect(find.text('Toko Alice'), findsOneWidget);
      expect(find.text('@alice'), findsOneWidget);
      expect(find.text('Profil'), findsNothing);
      expect(find.text('LIVE'), findsNothing);

      await tester.tap(find.byType(ProfileSourceCard));
      await tester.pumpAndSettle();

      expect(find.text('profile destination'), findsOneWidget);
    },
  );
}
