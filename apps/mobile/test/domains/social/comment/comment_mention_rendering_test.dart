// C4 — Comment body Mention rendering.
//
// All Comment bodies (top-level, reply, commerce-reference) render through the
// same canonical MentionOccurrenceText used by Post. Stored occurrence offsets
// are the only Mention source; active links navigate with stored user_id and
// unavailable/removed users stay visible but muted/non-clickable.

import 'dart:io';

import 'package:flutter/gestures.dart';
import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:hishumi/generated/app_localizations.dart';
import 'package:hishumi/core/core.dart';
import 'package:hishumi/domains/social/comment/domain/entities/comment.dart';
import 'package:hishumi/domains/social/comment/presentation/widgets/comment_card.dart';
import 'package:hishumi/shared/entities/mention_occurrence.dart';

class _FakeNavigationHandler extends Fake implements NavigationHandler {
  String? lastUserId;

  @override
  void navigateToUserProfile(String userId) {
    lastUserId = userId;
  }
}

const _body = '😀 @alice @gone @removed @alice @x';
const _mentions = [
  MentionOccurrence(
    userId: 'user-alice',
    startOffset: 2,
    endOffset: 8,
    username: 'alice',
    lifecycle: 'active',
  ),
  MentionOccurrence(
    userId: 'user-gone',
    startOffset: 9,
    endOffset: 14,
    username: 'gone',
    lifecycle: 'unavailable',
  ),
  MentionOccurrence(
    userId: 'user-removed',
    startOffset: 15,
    endOffset: 23,
    username: 'removed',
    lifecycle: 'removed',
  ),
  MentionOccurrence(
    userId: 'user-alice',
    startOffset: 24,
    endOffset: 30,
    username: 'alice',
    lifecycle: 'active',
  ),
  MentionOccurrence(
    userId: 'user-invalid',
    startOffset: 31,
    endOffset: 999,
    username: 'invalid',
    lifecycle: 'active',
  ),
];

Comment _comment({
  String body = _body,
  List<MentionOccurrence> mentions = _mentions,
  String type = 'normal',
}) {
  return Comment(
    id: 'comment-1',
    authorId: 'author-1',
    postId: 'post-1',
    authorUsername: 'author',
    body: body,
    type: type,
    mentions: mentions,
    createdAt: DateTime.utc(2026, 1, 1),
  );
}

Future<_FakeNavigationHandler> _pumpComment(
  WidgetTester tester, {
  required Comment comment,
  bool isReply = false,
}) async {
  final navigation = _FakeNavigationHandler();
  await tester.pumpWidget(
    ProviderScope(
      overrides: [navigationHandlerProvider.overrideWithValue(navigation)],
      child: MaterialApp(
        locale: const Locale('id'),
        localizationsDelegates: AppLocalizations.localizationsDelegates,
        supportedLocales: AppLocalizations.supportedLocales,
        theme: AppTheme.lightTheme,
        home: Scaffold(
          body: CommentCard(
            comment: comment,
            userName: 'author',
            isReply: isReply,
          ),
        ),
      ),
    ),
  );
  await tester.pump();
  return navigation;
}

List<TextSpan> _flatten(InlineSpan span) {
  final spans = <TextSpan>[];
  if (span is TextSpan) {
    spans.add(span);
    for (final child in span.children ?? const <InlineSpan>[]) {
      spans.addAll(_flatten(child));
    }
  }
  return spans;
}

Text _richBody(WidgetTester tester, String text) {
  return tester
      .widgetList<Text>(find.byType(Text))
      .firstWhere(
        (widget) =>
            widget.textSpan?.toPlainText() == text || widget.data == text,
      );
}

void main() {
  testWidgets('top-level Comment renders canonical mentions with user_id', (
    tester,
  ) async {
    final navigation = await _pumpComment(tester, comment: _comment());
    final rich = _richBody(tester, _body);
    final spans = _flatten(rich.textSpan!);

    expect(
      rich.textSpan!.toPlainText(),
      _body,
      reason: 'original caption must be preserved byte-for-code-point',
    );

    final active = spans
        .where((span) => span.text == '@alice')
        .toList(growable: false);
    expect(active, hasLength(2), reason: 'repeated occurrences stay separate');
    for (final span in active) {
      expect(span.recognizer, isA<TapGestureRecognizer>());
    }
    (active.first.recognizer as TapGestureRecognizer).onTap!.call();
    expect(navigation.lastUserId, 'user-alice');

    final gone = spans.firstWhere((span) => span.text == '@gone');
    final removed = spans.firstWhere((span) => span.text == '@removed');
    expect(gone.recognizer, isNull);
    expect(removed.recognizer, isNull);

    // Invalid occurrence (end beyond the body) never becomes a Mention: the
    // original text remains a plain, non-clickable span.
    final plainSpans = spans.where((span) => span.recognizer == null);
    expect(
      plainSpans.any((span) => span.text?.contains('@x') ?? false),
      isTrue,
    );
    expect(spans.where((span) => span.recognizer != null).map((s) => s.text), [
      '@alice',
      '@alice',
    ]);
  });

  testWidgets('reply Comment uses the same canonical Mention renderer', (
    tester,
  ) async {
    const body = '@alice balasan';
    const mentions = [
      MentionOccurrence(
        userId: 'user-alice',
        startOffset: 0,
        endOffset: 6,
        username: 'alice',
        lifecycle: 'active',
      ),
    ];
    final navigation = await _pumpComment(
      tester,
      comment: _comment(body: body, mentions: mentions),
      isReply: true,
    );
    final rich = _richBody(tester, body);
    final active = _flatten(
      rich.textSpan!,
    ).firstWhere((span) => span.text == '@alice');

    expect(active.recognizer, isA<TapGestureRecognizer>());
    (active.recognizer as TapGestureRecognizer).onTap!.call();
    expect(navigation.lastUserId, 'user-alice');
  });

  testWidgets('commerce-reference Comment body uses the same renderer', (
    tester,
  ) async {
    const body = '@alice cek produk ini';
    const mentions = [
      MentionOccurrence(
        userId: 'user-alice',
        startOffset: 0,
        endOffset: 6,
        username: 'alice',
        lifecycle: 'active',
      ),
    ];
    final navigation = await _pumpComment(
      tester,
      comment: _comment(
        body: body,
        mentions: mentions,
        type: 'commerce_reference',
      ),
    );
    final rich = _richBody(tester, body);
    final active = _flatten(
      rich.textSpan!,
    ).firstWhere((span) => span.text == '@alice');

    expect(active.recognizer, isA<TapGestureRecognizer>());
    (active.recognizer as TapGestureRecognizer).onTap!.call();
    expect(navigation.lastUserId, 'user-alice');
  });

  test('CommentCard uses the one canonical Mention renderer', () {
    final source = File(
      'lib/domains/social/comment/presentation/widgets/comment_card.dart',
    ).readAsStringSync();

    expect(source, contains('MentionOccurrenceText'));
    expect(source, contains('mentions: comment.mentions'));
    expect(source, isNot(contains('MentionParser')));
    expect(source, isNot(contains('MentionRichText')));
  });
}
