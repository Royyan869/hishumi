import 'package:flutter_test/flutter_test.dart';
import 'package:hishumi/shared/entities/mention_occurrence.dart';
import 'package:hishumi/shared/utils/mention_occurrence_segmenter.dart';

MentionOccurrence _m(
  String userId,
  int start,
  int end, {
  String username = 'alice',
  String? lifecycle = 'active',
}) => MentionOccurrence(
  userId: userId,
  startOffset: start,
  endOffset: end,
  username: username,
  lifecycle: lifecycle,
);

void main() {
  test('empty caption and empty occurrence list are safe', () {
    expect(MentionTextSegmenter.build('', const []), isEmpty);
    final segments = MentionTextSegmenter.build('', [_m('u1', 0, 1)]);
    expect(segments, isEmpty);
  });

  test('plain text without mentions stays one plain segment', () {
    final segments = MentionTextSegmenter.build('hello\nworld', const []);
    expect(segments, hasLength(1));
    expect(segments.single.isMention, isFalse);
    expect(segments.single.text, 'hello\nworld');
  });

  test('mention at beginning, middle, end preserves every character', () {
    const text = '@alice says @bob';
    final segments = MentionTextSegmenter.build(text, [
      _m('u-alice', 0, 6, username: 'alice'),
      _m('u-bob', 12, 16, username: 'bob'),
    ]);

    expect(segments.map((s) => s.text), ['@alice', ' says ', '@bob']);
    expect(segments.map((s) => s.isMention), [true, false, true]);
    expect(segments.map((s) => s.userId), ['u-alice', null, 'u-bob']);
  });

  test('repeated mentions remain independent segments', () {
    const text = '@alice and @alice';
    final segments = MentionTextSegmenter.build(text, [
      _m('u-alice', 0, 6),
      _m('u-alice', 11, 17),
    ]);

    final mentions = segments.where((s) => s.isMention).toList();
    expect(mentions, hasLength(2));
    expect(mentions[0].userId, 'u-alice');
    expect(mentions[1].userId, 'u-alice');
    expect(mentions[0].text, '@alice');
    expect(mentions[1].text, '@alice');
  });

  test('adjacent occurrences are both rendered', () {
    const text = '@a@b';
    final segments = MentionTextSegmenter.build(text, [
      _m('u-a', 0, 2, username: 'a'),
      _m('u-b', 2, 4, username: 'b'),
    ]);

    expect(segments.map((s) => s.text), ['@a', '@b']);
    expect(segments.every((s) => s.isMention), isTrue);
  });

  test(
    'emoji/supplementary plane before mention converts to UTF-16 safely',
    () {
      const text = '😀 @alice hi';
      final segments = MentionTextSegmenter.build(text, [_m('u-alice', 2, 8)]);

      expect(segments.map((s) => s.text), ['😀 ', '@alice', ' hi']);
      expect(segments[1].isMention, isTrue);
      expect(segments[1].userId, 'u-alice');
    },
  );

  test('emoji/line breaks outside mentions are preserved byte-for-text', () {
    const text = 'line1😀\n@bob line2';
    final segments = MentionTextSegmenter.build(text, [
      _m('u-bob', 7, 11, username: 'bob'),
    ]);

    expect(segments.map((s) => s.text), ['line1😀\n', '@bob', ' line2']);
  });

  test('invalid ranges are ignored and never become mentions', () {
    const text = '@alice';
    final segments = MentionTextSegmenter.build(text, [
      _m('neg', -1, 3),
      _m('empty', 2, 2),
      _m('reverse', 5, 2),
      _m('out-of-range', 0, 99),
    ]);

    expect(segments, hasLength(1));
    expect(segments.single.isMention, isFalse);
    expect(segments.single.text, text);
  });

  test('overlapping ranges are deterministically dropped', () {
    const text = '@alice';
    final segments = MentionTextSegmenter.build(text, [
      _m('u1', 0, 4),
      _m('u2', 2, 6),
    ]);

    expect(segments, hasLength(1));
    expect(segments.single.isMention, isFalse);
    expect(segments.single.text, text);
  });

  test('duplicate identical ranges are dropped, not assigned to one user', () {
    const text = '@alice';
    final segments = MentionTextSegmenter.build(text, [
      _m('u1', 0, 6),
      _m('u2', 0, 6),
    ]);

    expect(segments, hasLength(1));
    expect(segments.single.isMention, isFalse);
    expect(segments.single.text, text);
  });

  test('lifecycle is carried through exactly', () {
    const text = '@active @unavailable @removed';
    final segments = MentionTextSegmenter.build(text, [
      _m('u1', 0, 7, lifecycle: 'active'),
      _m('u2', 8, 20, lifecycle: 'unavailable'),
      _m('u3', 21, 29, lifecycle: 'removed'),
    ]);

    expect(segments.where((s) => s.isMention).map((s) => s.lifecycle), [
      'active',
      'unavailable',
      'removed',
    ]);
  });
}
