import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:hishumi/generated/app_localizations.dart';
import 'package:hishumi/domains/commerce/catalog/shared/presentation/widgets/commerce_marketplace_primitives.dart';
import 'package:hishumi/shared/domain/entities/resource_projection.dart';
import 'package:hishumi/domains/social/post/presentation/widgets/post_resource_projection_card.dart';

Map<String, dynamic> _postProjectionJson({
  String resourceId = 'content-b',
  String nestedResourceType = 'profile',
  String nestedResourceId = 'profile-c',
}) {
  return <String, dynamic>{
    'state': 'LIVE',
    'resource_type': 'post',
    'resource_id': resourceId,
    'viewer_capabilities': <String, dynamic>{
      'can_view': true,
      'can_interact': false,
      'blocked_by_tombstone': false,
    },
    'post': <String, dynamic>{
      'caption': 'Post B',
      'media': <Map<String, dynamic>>[],
      'lifecycle': 'active',
      'created_at': '2026-07-23T00:00:00.000Z',
      'author': <String, dynamic>{
        'id': 'author-1',
        'username': 'alice',
        'avatar_url': 'https://example.com/alice.png',
        'lifecycle': 'active',
      },
      'nested_resource': <String, dynamic>{
        'resource_type': nestedResourceType,
        'resource_id': nestedResourceId,
      },
    },
  };
}

Widget _wrap(
  ResourceProjection projection, {
  required ValueChanged<String> onRouteBuilt,
}) {
  return MaterialApp(
    localizationsDelegates: AppLocalizations.localizationsDelegates,
    supportedLocales: AppLocalizations.supportedLocales,
    locale: const Locale('id'),
    home: Scaffold(
      body: SingleChildScrollView(
        child: Center(
          child: PostResourceProjectionCard(
            resourceProjection: projection,
            onTap: () => onRouteBuilt(projection.canonicalPath),
          ),
        ),
      ),
    ),
  );
}

void main() {
  testWidgets(
    'nested_resource renders one nested badge and routes only the primary content path',
    (tester) async {
      final projection = ResourceProjection.fromJson(_postProjectionJson());
      String? navigatedPath;

      await tester.pumpWidget(
        _wrap(projection, onRouteBuilt: (path) => navigatedPath = path),
      );
      await tester.pumpAndSettle();

      final payload = projection.payload! as PostLivePayload;
      expect(payload.nestedResource, isNotNull);
      expect(
        payload.nestedResource!.resourceType,
        ResourceProjectionType.profile,
      );
      expect(payload.nestedResource!.resourceId, 'profile-c');

      expect(find.byType(PostResourceProjectionCard), findsOneWidget);

      final badges = tester
          .widgetList<CommerceMarketplaceCardBadge>(
            find.byType(CommerceMarketplaceCardBadge),
          )
          .toList();
      expect(badges.where((badge) => badge.label == 'Profil'), hasLength(1));
      // Canonical law (Owner 2026-10-17, locked by the consumer matrix): a
      // shared Post card is NEVER re-badged as Konten/LIVE.
      expect(badges.where((badge) => badge.label == 'LIVE'), isEmpty);

      await tester.tap(find.byType(PostResourceProjectionCard));
      await tester.pumpAndSettle();

      expect(navigatedPath, projection.canonicalPath);
      expect(find.byType(PostResourceProjectionCard), findsOneWidget);
    },
  );
}
