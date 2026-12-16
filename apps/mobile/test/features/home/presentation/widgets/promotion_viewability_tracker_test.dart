import 'dart:convert';

import 'package:dio/dio.dart';
import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:hishumi/core/core.dart';
import 'package:hishumi/shared/promotion/promotion_viewability_tracker.dart';
import 'package:visibility_detector/visibility_detector.dart';

const _ticketId = '11111111-1111-4111-8111-111111111111';

late _TestStopwatch _stopwatch;

class _TestStopwatch implements Stopwatch {
  int _elapsedMicroseconds = 0;
  bool _running = false;

  void advance(Duration duration) {
    if (_running) {
      _elapsedMicroseconds += duration.inMicroseconds;
    }
  }

  @override
  void start() {
    _elapsedMicroseconds = 0;
    _running = true;
  }

  @override
  void stop() => _running = false;

  @override
  void reset() => _elapsedMicroseconds = 0;

  @override
  bool get isRunning => _running;

  @override
  int get elapsedMicroseconds => _elapsedMicroseconds;

  @override
  int get elapsedMilliseconds => _elapsedMicroseconds ~/ 1000;

  @override
  int get elapsedTicks => _elapsedMicroseconds;

  @override
  Duration get elapsed => Duration(microseconds: _elapsedMicroseconds);

  @override
  int get frequency => 1000000;
}

class _CapturedPost {
  const _CapturedPost(this.path, this.body);
  final String path;
  final Map<String, dynamic> body;
}

class _CaptureAdapter implements HttpClientAdapter {
  _CaptureAdapter({this.failFirst = 0});

  final int failFirst;
  final List<_CapturedPost> posts = <_CapturedPost>[];
  int _failures = 0;

  @override
  Future<ResponseBody> fetch(
    RequestOptions options,
    Stream<List<int>>? requestStream,
    Future<void>? cancelFuture,
  ) async {
    if (options.method == 'POST' && options.data != null) {
      final body = options.data is Map<String, dynamic>
          ? Map<String, dynamic>.from(options.data as Map<String, dynamic>)
          : <String, dynamic>{};
      posts.add(_CapturedPost(options.path, body));
    }

    final shouldFail = _failures < failFirst;
    if (shouldFail) {
      _failures++;
      return ResponseBody.fromString(
        jsonEncode(<String, dynamic>{
          'success': false,
          'error': <String, dynamic>{
            'code': 'TRANSIENT',
            'message': 'temporary failure',
          },
        }),
        500,
        headers: {
          'content-type': ['application/json'],
        },
      );
    }

    return ResponseBody.fromString(
      jsonEncode(<String, dynamic>{
        'success': true,
        'data': <String, dynamic>{},
      }),
      200,
      headers: {
        'content-type': ['application/json'],
      },
    );
  }

  @override
  void close({bool force = false}) {}
}

ApiClient _apiClient(_CaptureAdapter adapter) {
  final client = ApiClient(logger: null);
  client.dio.httpClientAdapter = adapter;
  return client;
}

class _OffsetHost extends StatefulWidget {
  const _OffsetHost({super.key, required this.child});

  final Widget child;

  @override
  State<_OffsetHost> createState() => _OffsetHostState();
}

class _OffsetHostState extends State<_OffsetHost> {
  double top = 880; // 60% of a 200px card in a 1000px viewport

  void setTop(double value) => setState(() => top = value);

  @override
  Widget build(BuildContext context) {
    return Stack(
      children: [
        Positioned(
          top: top,
          left: 0,
          right: 0,
          height: 200,
          child: widget.child,
        ),
      ],
    );
  }
}

Future<void> _pump(WidgetTester tester, int milliseconds) async {
  // Let the tracker mount and receive REAL visibility samples before
  // advancing the dwell duration. Canonical QVI needs at least two samples;
  // the tracker must never synthesize the second one from its timer.
  await tester.pump();
  VisibilityDetectorController.instance.notifyNow();
  await tester.pump(const Duration(milliseconds: 20));
  VisibilityDetectorController.instance.notifyNow();
  await tester.pump(const Duration(milliseconds: 20));
  _stopwatch.advance(Duration(milliseconds: milliseconds));
  await tester.pump(Duration(milliseconds: milliseconds));
  await tester.pump(const Duration(milliseconds: 50));
}

Widget _harness({
  required _CaptureAdapter adapter,
  required GlobalKey<_OffsetHostState> hostKey,
  required GlobalKey<NavigatorState> navigatorKey,
}) {
  return ProviderScope(
    overrides: [apiClientProvider.overrideWithValue(_apiClient(adapter))],
    child: MaterialApp(
      navigatorKey: navigatorKey,
      home: Scaffold(
        body: _OffsetHost(
          key: hostKey,
          child: PromotionViewabilityTracker(
            ticketId: _ticketId,
            detectorKey: const Key('qvi_test_card'),
            stopwatchFactory: () => _stopwatch,
            onAnalyticsImpression: () {},
            child: Container(color: Colors.blue),
          ),
        ),
      ),
    ),
  );
}

void main() {
  setUp(() {
    VisibilityDetectorController.instance.updateInterval = Duration.zero;
    resetPromotionViewabilityState();
    _stopwatch = _TestStopwatch();
  });

  testWidgets('49% visibility never submits QVI', (tester) async {
    tester.view.physicalSize = const Size(1000, 1000);
    tester.view.devicePixelRatio = 1.0;
    addTearDown(() {
      tester.view.resetPhysicalSize();
      tester.view.resetDevicePixelRatio();
    });

    final adapter = _CaptureAdapter();
    final hostKey = GlobalKey<_OffsetHostState>();
    final navKey = GlobalKey<NavigatorState>();
    await tester.pumpWidget(
      _harness(adapter: adapter, hostKey: hostKey, navigatorKey: navKey),
    );
    hostKey.currentState!.setTop(902); // 98/200 = 49%
    await _pump(tester, 1200);

    expect(adapter.posts, isEmpty);
  });

  testWidgets('50% for less than one second never submits', (tester) async {
    tester.view.physicalSize = const Size(1000, 1000);
    tester.view.devicePixelRatio = 1.0;
    addTearDown(() {
      tester.view.resetPhysicalSize();
      tester.view.resetDevicePixelRatio();
    });

    final adapter = _CaptureAdapter();
    final hostKey = GlobalKey<_OffsetHostState>();
    final navKey = GlobalKey<NavigatorState>();
    await tester.pumpWidget(
      _harness(adapter: adapter, hostKey: hostKey, navigatorKey: navKey),
    );
    await _pump(tester, 700);
    hostKey.currentState!.setTop(902); // drop below 50% before 1s
    await _pump(tester, 800);

    expect(adapter.posts, isEmpty);
  });

  testWidgets('separate visible intervals are not summed', (tester) async {
    tester.view.physicalSize = const Size(1000, 1000);
    tester.view.devicePixelRatio = 1.0;
    addTearDown(() {
      tester.view.resetPhysicalSize();
      tester.view.resetDevicePixelRatio();
    });

    final adapter = _CaptureAdapter();
    final hostKey = GlobalKey<_OffsetHostState>();
    final navKey = GlobalKey<NavigatorState>();
    await tester.pumpWidget(
      _harness(adapter: adapter, hostKey: hostKey, navigatorKey: navKey),
    );

    for (var i = 0; i < 3; i++) {
      await _pump(tester, 600);
      hostKey.currentState!.setTop(902);
      await _pump(tester, 300);
      hostKey.currentState!.setTop(880);
    }
    await _pump(tester, 700);
    expect(adapter.posts, isEmpty);

    await _pump(tester, 500);
    expect(adapter.posts, hasLength(1));
  });

  testWidgets('50% sustained for one second submits exactly once', (
    tester,
  ) async {
    tester.view.physicalSize = const Size(1000, 1000);
    tester.view.devicePixelRatio = 1.0;
    addTearDown(() {
      tester.view.resetPhysicalSize();
      tester.view.resetDevicePixelRatio();
    });

    final adapter = _CaptureAdapter();
    final hostKey = GlobalKey<_OffsetHostState>();
    final navKey = GlobalKey<NavigatorState>();
    await tester.pumpWidget(
      _harness(adapter: adapter, hostKey: hostKey, navigatorKey: navKey),
    );
    await _pump(tester, 1100);

    expect(adapter.posts, hasLength(1));
    final body = adapter.posts.single.body;
    expect(body['ticket_id'], _ticketId);
    expect(body['evidence_id'], isNotEmpty);
    expect(body['min_visible_fraction'], greaterThanOrEqualTo(0.5));
    expect(body['continuous_ms'], greaterThanOrEqualTo(1000));
    expect(body['sample_count'], greaterThanOrEqualTo(2));
  });

  testWidgets('route change cancels the interval', (tester) async {
    tester.view.physicalSize = const Size(1000, 1000);
    tester.view.devicePixelRatio = 1.0;
    addTearDown(() {
      tester.view.resetPhysicalSize();
      tester.view.resetDevicePixelRatio();
    });

    final adapter = _CaptureAdapter();
    final hostKey = GlobalKey<_OffsetHostState>();
    final navKey = GlobalKey<NavigatorState>();
    await tester.pumpWidget(
      _harness(adapter: adapter, hostKey: hostKey, navigatorKey: navKey),
    );
    await _pump(tester, 500);
    navKey.currentState!.push(
      MaterialPageRoute<void>(
        builder: (_) => const Scaffold(body: Text('cover')),
      ),
    );
    await _pump(tester, 1200);

    expect(adapter.posts, isEmpty);
  });

  testWidgets(
    'leaving and returning before one second does not resume the old interval',
    (tester) async {
      tester.view.physicalSize = const Size(1000, 1000);
      tester.view.devicePixelRatio = 1.0;
      addTearDown(() {
        tester.view.resetPhysicalSize();
        tester.view.resetDevicePixelRatio();
      });

      final adapter = _CaptureAdapter();
      final hostKey = GlobalKey<_OffsetHostState>();
      final navKey = GlobalKey<NavigatorState>();
      await tester.pumpWidget(
        _harness(adapter: adapter, hostKey: hostKey, navigatorKey: navKey),
      );

      // Establish a visible interval, but leave the route before 1 second.
      await _pump(tester, 500);
      expect(adapter.posts, isEmpty);

      navKey.currentState!.push(
        MaterialPageRoute<void>(
          builder: (_) => const Scaffold(body: Text('cover')),
        ),
      );
      await tester.pump();
      await tester.pump(const Duration(milliseconds: 50));

      // Return before the original interval can complete.
      navKey.currentState!.pop();
      await tester.pump();
      await tester.pump(const Duration(milliseconds: 50));

      // If the old interval survived the route excursion, advancing the
      // monotonic clock past 1 second and pumping would let it submit now.
      _stopwatch.advance(const Duration(milliseconds: 500));
      await tester.pump(const Duration(milliseconds: 500));
      expect(
        adapter.posts,
        isEmpty,
        reason: 'the pre-route interval must not be resumed or completed',
      );

      // A new interval may start only after returning and must run its own
      // full 1 second before submitting. Force a fresh visibility observation
      // after the route transition; the old interval must not be reused.
      hostKey.currentState!.setTop(870);
      await _pump(tester, 100);
      expect(adapter.posts, isEmpty);

      await _pump(tester, 1000);
      expect(adapter.posts, hasLength(1));
      expect(
        adapter.posts.single.body['continuous_ms'],
        greaterThanOrEqualTo(1000),
      );
    },
  );

  testWidgets('app background cancels the interval', (tester) async {
    tester.view.physicalSize = const Size(1000, 1000);
    tester.view.devicePixelRatio = 1.0;
    addTearDown(() {
      tester.view.resetPhysicalSize();
      tester.binding.handleAppLifecycleStateChanged(AppLifecycleState.resumed);
    });

    final adapter = _CaptureAdapter();
    final hostKey = GlobalKey<_OffsetHostState>();
    final navKey = GlobalKey<NavigatorState>();
    await tester.pumpWidget(
      _harness(adapter: adapter, hostKey: hostKey, navigatorKey: navKey),
    );
    await _pump(tester, 500);
    tester.binding.handleAppLifecycleStateChanged(AppLifecycleState.paused);
    await _pump(tester, 1200);

    expect(adapter.posts, isEmpty);
  });

  testWidgets('dispose cancels the pending interval timer', (tester) async {
    tester.view.physicalSize = const Size(1000, 1000);
    tester.view.devicePixelRatio = 1.0;
    addTearDown(() {
      tester.view.resetPhysicalSize();
      tester.view.resetDevicePixelRatio();
    });

    final adapter = _CaptureAdapter();
    final hostKey = GlobalKey<_OffsetHostState>();
    final navKey = GlobalKey<NavigatorState>();
    await tester.pumpWidget(
      _harness(adapter: adapter, hostKey: hostKey, navigatorKey: navKey),
    );
    await _pump(tester, 500);
    await tester.pumpWidget(const SizedBox());
    await tester.pump(const Duration(seconds: 2));

    expect(adapter.posts, isEmpty);
  });

  testWidgets('retry reuses the same ticket and evidence id', (tester) async {
    tester.view.physicalSize = const Size(1000, 1000);
    tester.view.devicePixelRatio = 1.0;
    addTearDown(() {
      tester.view.resetPhysicalSize();
      tester.view.resetDevicePixelRatio();
    });

    final adapter = _CaptureAdapter(failFirst: 2);
    final hostKey = GlobalKey<_OffsetHostState>();
    final navKey = GlobalKey<NavigatorState>();
    await tester.pumpWidget(
      _harness(adapter: adapter, hostKey: hostKey, navigatorKey: navKey),
    );
    await _pump(tester, 1100);
    await tester.pump(const Duration(seconds: 2));
    await tester.pump(const Duration(seconds: 4));

    expect(adapter.posts, hasLength(3));
    final evidenceIds = adapter.posts.map((p) => p.body['evidence_id']).toSet();
    expect(evidenceIds, hasLength(1));
    expect(
      adapter.posts.every((p) => p.body['ticket_id'] == _ticketId),
      isTrue,
    );
  });

  testWidgets('successful ticket never submits a second time', (tester) async {
    tester.view.physicalSize = const Size(1000, 1000);
    tester.view.devicePixelRatio = 1.0;
    addTearDown(() {
      tester.view.resetPhysicalSize();
      tester.view.resetDevicePixelRatio();
    });

    final adapter = _CaptureAdapter();
    final hostKey = GlobalKey<_OffsetHostState>();
    final navKey = GlobalKey<NavigatorState>();
    await tester.pumpWidget(
      _harness(adapter: adapter, hostKey: hostKey, navigatorKey: navKey),
    );
    await _pump(tester, 1100);
    expect(adapter.posts, hasLength(1));

    // Recreate the tracker with the SAME ticket. The client-side settlement
    // memo must prevent a second QVI submission; the backend is idempotent
    // regardless.
    await tester.pumpWidget(
      _harness(
        adapter: adapter,
        hostKey: GlobalKey<_OffsetHostState>(),
        navigatorKey: GlobalKey<NavigatorState>(),
      ),
    );
    await _pump(tester, 1200);

    expect(adapter.posts, hasLength(1));
  });
}
