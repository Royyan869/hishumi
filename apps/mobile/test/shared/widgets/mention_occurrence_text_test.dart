import 'package:flutter/gestures.dart';
import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:hishumi/core/core.dart';
import 'package:hishumi/shared/entities/mention_occurrence.dart';
import 'package:hishumi/shared/widgets/mentions/mention_occurrence_text.dart';

class _FakeNavigationHandler extends Fake implements NavigationHandler {
  String? lastUserId;

  @override
  void navigateToUserProfile(String userId) {
    lastUserId = userId;
  }
}

MentionOccurrence _m(
  String userId,
  int start,
  int end, {
  String? lifecycle = 'active',
}) => MentionOccurrence(
  userId: userId,
  startOffset: start,
  endOffset: end,
  lifecycle: lifecycle,
);

Future<Text> _pump(
  WidgetTester tester,
  String text,
  List<MentionOccurrence> mentions, {
  _FakeNavigationHandler? navigation,
}) async {
  await tester.pumpWidget(
    ProviderScope(
      overrides: [
        navigationHandlerProvider.overrideWithValue(
          navigation ?? _FakeNavigationHandler(),
        ),
      ],
      child: MaterialApp(
        home: Scaffold(
          body: MentionOccurrenceText(text: text, mentions: mentions),
        ),
      ),
    ),
  );
  return tester
      .widgetList<Text>(find.byType(Text))
      .firstWhere(
        (widget) =>
            widget.textSpan?.toPlainText() == text || widget.data == text,
      );
}

List<TextSpan> _flatten(InlineSpan span) {
  final spans = <TextSpan>[];
  if (span is TextSpan) {
    spans.add(span);
    final children = span.children;
    if (children != null) {
      for (final child in children) {
        spans.addAll(_flatten(child));
      }
    }
  }
  return spans;
}

void main() {
  testWidgets('active mention navigates with stored user_id', (tester) async {
    final navigation = _FakeNavigationHandler();
    final rich = await _pump(tester, 'Hi @alice', [
      _m('user-alice', 3, 9),
    ], navigation: navigation);

    final mentionSpan = _flatten(
      rich.textSpan!,
    ).firstWhere((span) => span.text == '@alice');
    final recognizer = mentionSpan.recognizer;
    expect(recognizer, isA<TapGestureRecognizer>());
    (recognizer as TapGestureRecognizer).onTap!.call();
    expect(navigation.lastUserId, 'user-alice');
  });

  testWidgets('unavailable and removed mentions remain visible but muted', (
    tester,
  ) async {
    final rich = await _pump(tester, '@gone @removed', [
      _m('user-gone', 0, 5, lifecycle: 'unavailable'),
      _m('user-removed', 6, 14, lifecycle: 'removed'),
    ]);

    final spans = _flatten(rich.textSpan!);
    expect(spans.firstWhere((s) => s.text == '@gone').recognizer, isNull);
    expect(spans.firstWhere((s) => s.text == '@removed').recognizer, isNull);
    expect(rich.textSpan!.toPlainText(), '@gone @removed');
  });

  testWidgets('repeated occurrences render as independent clickable spans', (
    tester,
  ) async {
    final rich = await _pump(tester, '@alice and @alice', [
      _m('user-alice', 0, 6),
      _m('user-alice', 11, 17),
    ]);

    final mentionSpans = _flatten(
      rich.textSpan!,
    ).where((span) => span.text == '@alice').toList();
    expect(mentionSpans, hasLength(2));
    expect(mentionSpans.every((s) => s.recognizer != null), isTrue);
  });

  testWidgets('emoji before mention keeps exact caption and identity', (
    tester,
  ) async {
    final rich = await _pump(tester, '😀 @alice', [_m('user-alice', 2, 8)]);

    expect(rich.textSpan!.toPlainText(), '😀 @alice');
    expect(
      _flatten(rich.textSpan!).firstWhere((s) => s.text == '@alice').recognizer,
      isNotNull,
    );
    expect(
      _flatten(rich.textSpan!).firstWhere((s) => s.text == '😀 ').recognizer,
      isNull,
    );
  });

  testWidgets('adjacent mentions both render', (tester) async {
    final rich = await _pump(tester, '@a@b', [
      _m('u-a', 0, 2),
      _m('u-b', 2, 4),
    ]);

    final spans = _flatten(rich.textSpan!);
    expect(spans.where((s) => s.text == '@a').single.recognizer, isNotNull);
    expect(spans.where((s) => s.text == '@b').single.recognizer, isNotNull);
  });

  testWidgets('invalid and overlapping ranges never create a mention', (
    tester,
  ) async {
    final rich = await _pump(tester, '@alice', [
      _m('u1', 0, 4),
      _m('u2', 2, 6),
      _m('bad', -1, 3),
    ]);

    expect(rich.textSpan!.toPlainText(), '@alice');
    expect(
      _flatten(rich.textSpan!).where((s) => s.recognizer != null),
      isEmpty,
    );
  });

  testWidgets('empty caption is safe', (tester) async {
    final rich = await _pump(tester, '', const []);
    expect(rich.textSpan!.toPlainText(), '');
  });
}
