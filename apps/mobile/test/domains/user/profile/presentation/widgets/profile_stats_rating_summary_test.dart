import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:hishumi/generated/app_localizations.dart';
import 'package:hishumi/core/common/result.dart';
import 'package:hishumi/core/src/theme/app_theme.dart';
import 'package:hishumi/domains/social/follow/follow.dart';
import 'package:hishumi/domains/social/rating/rating.dart';
import 'package:hishumi/domains/user/profile/presentation/widgets/profile_stats.dart';

// REGRESSION GUARD — the profile HEADER rating summary (ProfileStats) is the
// canonical home of the average score + review count. The Reviews tab's
// distribution overview was removed; this header summary must stay.
void main() {
  const userId = 'seller-stats-1';

  const summary = RatingSummary(
    totalRatings: 3,
    averageRating: 4.5,
    oneStarCount: 0,
    twoStarCount: 0,
    threeStarCount: 0,
    fourStarCount: 1,
    fiveStarCount: 2,
  );

  Future<void> pumpStats(WidgetTester tester) async {
    await tester.pumpWidget(
      ProviderScope(
        overrides: [
          followStatsStreamProvider(userId).overrideWith(
            (ref) => Stream.value(
              FollowStats(
                userId: userId,
                followersCount: 10,
                followingCount: 5,
                lastUpdated: DateTime(2026, 1, 1),
              ),
            ),
          ),
          getUserRatingSummaryProvider(
            userId: userId,
          ).overrideWith((ref) async => Result.success(summary)),
        ],
        child: MaterialApp(
          localizationsDelegates: AppLocalizations.localizationsDelegates,
          supportedLocales: AppLocalizations.supportedLocales,
          locale: const Locale('id'),
          theme: AppTheme.lightTheme,
          home: const Scaffold(
            body: ProfileStats(userId: userId, isSeller: true),
          ),
        ),
      ),
    );
    await tester.pumpAndSettle();
  }

  testWidgets('the profile header keeps the rating summary', (tester) async {
    await pumpStats(tester);

    expect(find.text('4.5'), findsOneWidget);
    expect(find.text('Rating (3)'), findsOneWidget);
  });
}
