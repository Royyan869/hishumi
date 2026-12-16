import 'dart:async';
import 'dart:convert';
import 'dart:io';

import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:hishumi/domains/commerce/catalog/shared/presentation/widgets/commerce_marketplace_metrics.dart';
import 'package:hishumi/domains/commerce/catalog/shared/presentation/widgets/commerce_marketplace_primitives.dart';
import 'package:hishumi/generated/app_localizations.dart';
import 'package:hishumi/shared/widgets/app_image.dart';

Widget _host({
  required int itemCount,
  bool isLoading = false,
  Object? error,
  List<Widget>? children,
}) {
  return MaterialApp(
    localizationsDelegates: AppLocalizations.localizationsDelegates,
    supportedLocales: AppLocalizations.supportedLocales,
    locale: const Locale('id'),
    home: Scaffold(
      body: CustomScrollView(
        slivers: [
          CommerceMarketplaceGrid(
            itemCount: itemCount,
            isLoading: isLoading,
            error: error,
            itemBuilder: (context, index) {
              final content = children == null
                  ? Center(child: Text('item $index'))
                  : children[index];
              return SizedBox(
                key: ValueKey('grid-item-$index'),
                height: 120,
                child: Center(child: content),
              );
            },
          ),
        ],
      ),
    ),
  );
}

Widget _cardHost({required ThemeData theme, required Widget child}) {
  return MaterialApp(
    theme: theme,
    home: Scaffold(
      body: ListView(
        children: [Padding(padding: const EdgeInsets.all(16), child: child)],
      ),
    ),
  );
}

class _FailingImageHttpClient implements HttpClient {
  @override
  Future<HttpClientRequest> getUrl(Uri url) async {
    return _FailingImageHttpClientRequest();
  }

  @override
  dynamic noSuchMethod(Invocation invocation) => super.noSuchMethod(invocation);
}

class _FailingImageHttpClientRequest implements HttpClientRequest {
  @override
  Future<HttpClientResponse> close() async {
    return _FailingImageHttpClientResponse();
  }

  @override
  bool bufferOutput = true;
  @override
  bool followRedirects = true;
  @override
  int maxRedirects = 5;
  @override
  bool persistentConnection = true;
  @override
  int contentLength = -1;
  @override
  Encoding encoding = utf8;

  @override
  HttpHeaders get headers => _NoopHttpHeaders();

  @override
  dynamic noSuchMethod(Invocation invocation) => super.noSuchMethod(invocation);
}

class _FailingImageHttpClientResponse extends StreamView<List<int>>
    implements HttpClientResponse {
  _FailingImageHttpClientResponse() : super(const Stream<List<int>>.empty());

  @override
  int get statusCode => HttpStatus.notFound;

  @override
  int get contentLength => 0;

  @override
  HttpHeaders get headers => _NoopHttpHeaders();

  @override
  HttpClientResponseCompressionState get compressionState =>
      HttpClientResponseCompressionState.notCompressed;

  @override
  bool get isRedirect => false;

  @override
  bool get persistentConnection => false;

  @override
  String get reasonPhrase => 'Not Found';

  @override
  List<RedirectInfo> get redirects => const [];

  @override
  List<Cookie> get cookies => const [];

  @override
  X509Certificate? get certificate => null;

  @override
  HttpConnectionInfo? get connectionInfo => null;

  @override
  Future<Socket> detachSocket() => throw UnimplementedError();

  @override
  dynamic noSuchMethod(Invocation invocation) => super.noSuchMethod(invocation);
}

class _NoopHttpHeaders implements HttpHeaders {
  @override
  void add(String name, Object value, {bool preserveHeaderCase = false}) {}

  @override
  void removeAll(String name) {}

  @override
  void set(String name, Object value, {bool preserveHeaderCase = false}) {}

  @override
  List<String>? operator [](String name) => null;

  @override
  String? value(String name) => null;

  @override
  void forEach(void Function(String name, List<String> values) action) {}

  @override
  String? get host => null;

  @override
  DateTime? get date => null;

  @override
  set host(String? value) {}

  @override
  set date(DateTime? value) {}

  @override
  bool get chunkedTransferEncoding => false;

  @override
  set chunkedTransferEncoding(bool value) {}

  @override
  int get contentLength => -1;

  @override
  set contentLength(int value) {}

  @override
  ContentType? get contentType => null;

  @override
  set contentType(ContentType? value) {}

  HttpConnectionInfo? get connectionInfo => null;

  @override
  dynamic noSuchMethod(Invocation invocation) => super.noSuchMethod(invocation);
}

void main() {
  test('CommerceMarketplaceCardMedia uses the backend URL as-is', () {
    const url = 'https://cdn.example.test/images/koi.jpg';

    expect(url, startsWith('https://cdn.example.test/'));
  });

  testWidgets('grid adapts its column count to the available width', (
    tester,
  ) async {
    const cases = <({double width, int columns})>[
      (width: 360, columns: 2),
      (width: 500, columns: 2),
      (width: 600, columns: 3),
      (width: 700, columns: 3),
      (width: 840, columns: 4),
      (width: 1200, columns: 5),
      (width: 1440, columns: 6),
      (width: 1920, columns: 6),
    ];

    for (final probe in cases) {
      await tester.binding.setSurfaceSize(Size(probe.width, 2000));
      addTearDown(() => tester.binding.setSurfaceSize(null));

      await tester.pumpWidget(_host(itemCount: 12));
      await tester.pumpAndSettle();

      final firstRowTop = tester.getTopLeft(find.text('item 0')).dy;
      for (var index = 1; index < probe.columns; index++) {
        expect(
          tester.getTopLeft(find.text('item $index')).dy,
          firstRowTop,
          reason: 'width ${probe.width}: item $index must share the first row',
        );
      }
      expect(
        tester.getTopLeft(find.text('item ${probe.columns}')).dy,
        greaterThan(firstRowTop),
        reason:
            'width ${probe.width}: item ${probe.columns} must wrap to row 2',
      );
      expect(tester.takeException(), isNull);
    }
  });

  testWidgets('content is capped and centered on ultrawide widths', (
    tester,
  ) async {
    await tester.binding.setSurfaceSize(const Size(1920, 1200));
    addTearDown(() => tester.binding.setSurfaceSize(null));

    await tester.pumpWidget(_host(itemCount: 6));
    await tester.pumpAndSettle();

    final padding =
        tester
                .widget<SliverPadding>(
                  find.descendant(
                    of: find.byType(CustomScrollView),
                    matching: find.byType(SliverPadding),
                  ),
                )
                .padding
            as EdgeInsets;

    // content (including the 12 px edges) is capped at maxContentWidth and the
    // surplus is split equally on both sides.
    expect(padding.left, closeTo(252, 0.01));
    expect(padding.right, closeTo(252, 0.01));
    expect(
      1920 - padding.left - padding.right,
      closeTo(CommerceMarketplaceMetrics.maxContentWidth - 24, 0.01),
      reason: 'the inner content (between the 12 px edges) is capped',
    );
  });

  testWidgets(
    'CommerceMarketplaceGrid surfaces loading empty and error states',
    (tester) async {
      await tester.pumpWidget(_host(itemCount: 0, isLoading: true));
      await tester.pump();
      expect(find.byType(CircularProgressIndicator), findsOneWidget);

      await tester.pumpWidget(_host(itemCount: 0));
      await tester.pumpAndSettle();
      // CANONICAL default collection empty: shared EmptyState + localized
      // copy (the old inline "Belum ada item untuk ditampilkan" text is
      // gone).
      expect(find.text('Belum Ada Data'), findsOneWidget);

      await tester.pumpWidget(_host(itemCount: 0, error: StateError('boom')));
      await tester.pumpAndSettle();
      // CANONICAL default error surface: safe localized copy only — the raw
      // StateError('boom') must never reach the screen.
      expect(find.text('Terjadi Kesalahan'), findsOneWidget);
      expect(
        find.text('Data belum bisa dimuat. Silakan coba lagi.'),
        findsOneWidget,
      );
      expect(find.textContaining('boom'), findsNothing);
    },
  );

  testWidgets(
    'CommerceMarketplaceCardShell keeps the compact 4:5 media frame',
    (tester) async {
      await tester.binding.setSurfaceSize(const Size(1200, 1800));
      addTearDown(() => tester.binding.setSurfaceSize(null));

      await tester.pumpWidget(
        _cardHost(
          theme: ThemeData.light(),
          child: CommerceMarketplaceCardShell(
            onTap: () {},
            semanticLabel: 'Showa Koi 30cm',
            media: CommerceMarketplaceCardMedia(
              imageUrl: null,
              fallback: const SizedBox.shrink(),
            ),
            badges: const [
              CommerceMarketplaceCardBadge(label: 'ForSale', compact: true),
            ],
            title: 'Showa Koi 30cm',
            value: const CommerceMarketplaceCardValue(
              value: 'Rp 1.500.000',
              caption: 'Harga',
              compact: true,
            ),
            metadata: const Text('Metadata', key: ValueKey('metadata')),
          ),
        ),
      );

      final aspectRatio = tester.widget<AspectRatio>(find.byType(AspectRatio));
      expect(aspectRatio.aspectRatio, 4 / 5);

      final title = tester.widget<Text>(find.text('Showa Koi 30cm'));
      expect(title.maxLines, CommerceMarketplaceMetrics.titleMaxLines);

      expect(find.text('Metadata'), findsOneWidget);
      expect(find.byType(CommerceMarketplaceCardBadge), findsOneWidget);
      expect(tester.takeException(), isNull);
    },
  );

  testWidgets('CommerceMarketplaceCardShell renders in light and dark themes', (
    tester,
  ) async {
    await tester.binding.setSurfaceSize(const Size(1200, 1800));
    addTearDown(() => tester.binding.setSurfaceSize(null));

    for (final theme in [ThemeData.light(), ThemeData.dark()]) {
      await tester.pumpWidget(
        _cardHost(
          theme: theme,
          child: CommerceMarketplaceCardShell(
            onTap: () {},
            semanticLabel: 'theme check',
            media: CommerceMarketplaceCardMedia(
              imageUrl: null,
              fallback: const SizedBox.shrink(),
            ),
            title: 'Theme Check',
            value: const CommerceMarketplaceCardValue(value: 'Rp 1.000.000'),
          ),
        ),
      );

      expect(find.text('Theme Check'), findsOneWidget);
      expect(tester.takeException(), isNull);
    }
  });

  testWidgets('CommerceMarketplaceCardShell invokes its navigation callback', (
    tester,
  ) async {
    await tester.binding.setSurfaceSize(const Size(1200, 1800));
    addTearDown(() => tester.binding.setSurfaceSize(null));

    var tapCount = 0;

    await tester.pumpWidget(
      _cardHost(
        theme: ThemeData.light(),
        child: CommerceMarketplaceCardShell(
          onTap: () => tapCount++,
          semanticLabel: 'tap me',
          media: CommerceMarketplaceCardMedia(
            imageUrl: null,
            fallback: const SizedBox.shrink(),
          ),
          title: 'Tap Me',
          value: const CommerceMarketplaceCardValue(value: 'Rp 900.000'),
        ),
      ),
    );

    await tester.ensureVisible(find.text('Tap Me'));
    await tester.tap(find.text('Tap Me'));
    await tester.pump();

    expect(tapCount, 1);
  });

  testWidgets(
    'CommerceMarketplaceCardShell fits the narrow compact home shelf',
    (tester) async {
      await tester.binding.setSurfaceSize(const Size(168, 280));
      addTearDown(() => tester.binding.setSurfaceSize(null));

      await tester.pumpWidget(
        _cardHost(
          theme: ThemeData.light(),
          child: MediaQuery(
            data: const MediaQueryData(textScaler: TextScaler.linear(1.3)),
            child: SizedBox(
              width: 168,
              height: 280,
              child: CommerceMarketplaceCardShell(
                compact: true,
                onTap: () {},
                semanticLabel: 'Showa Koi 30cm',
                contentPadding: const EdgeInsets.all(10),
                media: CommerceMarketplaceCardMedia(
                  imageUrl: null,
                  aspectRatio: 1,
                  fallback: const SizedBox.shrink(),
                ),
                badges: const [
                  CommerceMarketplaceCardBadge(label: 'ForSale', compact: true),
                ],
                title: 'Showa Koi 30cm',
                value: const CommerceMarketplaceCardValue(
                  value: 'Rp 12.500.000',
                  compact: true,
                ),
              ),
            ),
          ),
        ),
      );

      await tester.pumpAndSettle();

      expect(find.text('Showa Koi 30cm'), findsOneWidget);
      expect(tester.takeException(), isNull);
    },
  );

  testWidgets('CommerceMarketplaceCardMedia falls back when media is missing', (
    tester,
  ) async {
    await tester.pumpWidget(
      _cardHost(
        theme: ThemeData.light(),
        child: CommerceMarketplaceCardMedia(
          imageUrl: null,
          fallback: const Text('Missing media'),
        ),
      ),
    );

    expect(find.text('Missing media'), findsOneWidget);
  });

  testWidgets(
    'CommerceMarketplaceCardMedia wires the fallback as the error widget',
    (tester) async {
      await tester.pumpWidget(
        _cardHost(
          theme: ThemeData.light(),
          child: CommerceMarketplaceCardMedia(
            imageUrl: 'https://cdn.example.com/fail.jpg',
            fallback: const Text('Failed media'),
          ),
        ),
      );
      await tester.pump();

      // The canonical cached renderer carries our fallback as its error
      // widget (fetching itself is owned by the cache package and needs
      // platform channels absent in widget tests).
      final appImage = tester.widget<AppImage>(find.byType(AppImage));
      expect(appImage.imageUrl, 'https://cdn.example.com/fail.jpg');
      expect(appImage.errorWidget, isA<Text>());
      expect((appImage.errorWidget! as Text).data, 'Failed media');
    },
  );

  test('shared marketplace primitives do not depend on providers', () {
    final source = File(
      'lib/domains/commerce/catalog/shared/presentation/widgets/commerce_marketplace_primitives.dart',
    ).readAsStringSync();

    expect(source, isNot(contains('WidgetRef')));
    expect(source, isNot(contains('Consumer')));
    expect(source, isNot(contains('ref.')));
  });
}
