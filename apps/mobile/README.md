# HiShumi Mobile App

Flutter-based super app untuk komunitas Koi Indonesia dengan social commerce platform.

## 🚀 Quick Start

### Prerequisites
- Flutter SDK: 3.9.2 or higher
- Dart SDK: 3.9.2 or higher
- Android Studio / Xcode (for platform-specific builds)

### Setup

1. **Install dependencies**:
   ```bash
   cd apps/mobile
   flutter pub get
   ```

2. **Configure build-time values** (the mobile app has no `.env` file):
   - Backend base URL / WS URL are passed via `--dart-define`
     (see [Backend Base URL](#backend-base-url-dev)).
   - The Android Maps key goes in `android/local.properties` as
     `MAPS_API_KEY` (see [Google Maps API Key](#google-maps-api-key-android)).

3. **Run the app**:
   ```bash
   # Android
   flutter run

   # iOS (macOS only)
   flutter run -d ios

   # Web
   flutter run -d chrome

   # Specific device
   flutter devices  # List available devices
   flutter run -d <device-id>
   ```

## 🏗️ Build

### Android
```bash
# Debug APK
flutter build apk --debug

# Release APK
flutter build apk --release

# App Bundle (for Play Store)
flutter build appbundle --release
```

### iOS
```bash
# Debug build (no code signing)
flutter build ios --debug --no-codesign

# Release build
flutter build ios --release
```

### Web
```bash
flutter build web --release
```

## 🔄 Realtime Synchronization Architecture

**Status: PHASE 2C — single app-root coordinator**

```text
AuthController
      │ owns connection lifecycle
      ▼
WebSocketService (ONE connection)
      │ ONE message stream + ONE connection-state stream
      ▼
RealtimeCoordinator (lib/core/realtime/realtime_coordinator.dart)
  • envelope validation
  • bounded event-ID deduplication
  • reconnect / app-resume recovery signal
  • account/session cleanup
      │
      ├── notification.created / notification.updated
      │        → reconcileNotificationState (canonical REST re-read)
      ├── chat.room.created / chat.room.updated
      │        → ChatRealtimeGateway (typed room events)
      ├── order.updated
      │        → order provider invalidation (canonical REST re-read)
      ├── post.engagement.changed
      │        → open post detail / comment thread invalidation (REST re-read)
      ├── user.graph.changed
      │        → follow stats/lists invalidation (REST re-read)
      ├── auction.bid.updated / auction.ended /
      │   auction.waiting_settlement
      │        → auction provider invalidation (My Bids, detail, bids,
      │          seller inventory; canonical REST re-read)
      └── presence.changed
               → PresenceNotifier (version-ordered apply)

All domain state remains in canonical REST/provider authorities.
WebSocket frames are invalidation/wake-up signals, never business truth.
```

Rules that must remain true:

- Exactly ONE production subscriber to `WebSocketService.messages` and
  `connectionState`: `RealtimeCoordinator`.
- No screen, repository, or domain provider subscribes to the raw socket.
- `order.updated` is the SINGLE order realtime type. Every backend lifecycle
  transition (created/paid/shipped/completed/cancelled/cancelled_timeout/
  expired/refunded/partially_refunded/confirmation_extended) arrives
  as this one frame; its `status` is a hint only and never mutates order state.
  Order providers re-read REST.
- Order reads are one-shot; there is no order polling loop. Realtime
  invalidation, reconnect/resume recovery, and explicit refresh are the only
  order refresh triggers.
- Social follow stats/lists are ONE-SHOT streams. `user.graph.changed`
  invalidation re-subscribes them; there is no 15s/30s polling timer.
  `post.engagement.changed` only re-reads the OPEN post detail/comment thread;
  there is no viewer fanout and no polling for engagement counts.
- Bounded payment-confirmation polling, auth verification, and local
  countdowns are intentional and unrelated to order/notification synchronization.
- A realtime reconnect (or app resume with a dead socket) reconciles **both**
  the Chat List and every OPEN Chat Thread from REST. The backend has no event
  replay buffer, so recovery never assumes missed `chat.room.updated` frames
  were delivered: the thread re-reads canonical pages until it overlaps history
  it already holds (bounded), merges by message identity, keeps already-loaded
  older history and re-sorts newest first. Live events that arrive during a
  recovery are queued and reconciled afterwards, never interleaved.
- Recovery failure keeps the last known good thread visible but sets
  `ChatDetailState.recoveryError`; the screen shows an honest sync-failure
  banner. Recovery never marks messages read before the canonical page has
  loaded and merged.
- Read acknowledgement is still acknowledged only after the room resolves and
  the latest message page has loaded and rendered. The client sends **no** read
  timestamp; the server owns `last_read_at` and returns
  `{room_id, unread_count, last_read_at, last_read_message_id}`. That receipt
  updates the Chat List immediately, so read convergence does not depend on the
  `chat.room.updated` echo. The optional `last_message_id` is the latest rendered
  message; the server uses its stored `(created_at, id)` identity as the read
  boundary so a message arriving after the render stays unread.
- The read boundary is `(timestamp, messageId)` — the same order the thread
  uses. A receipt is applied only when it does not regress a newer boundary,
  and a receipt whose boundary predates an already-known newer message can never
  erase that message's unread.
- `chat.room.updated` read-state frames carry the server `read_at` cursor and
  `last_read_message_id` for other sessions/devices. A late frame for content at
  or before that cursor must not resurrect unread.
- Background invalidation must not display a foreground page progress bar.
  Explicit pull-to-refresh owns its own indicator.

### Realtime event contract

| Event | Domain handler | Action |
|---|---|---|
| `notification.created` | Notification | Invalidate unread count + list; re-read REST |
| `notification.updated` | Notification | Invalidate unread count + list; re-read REST |
| `chat.room.created` | Chat | Typed room-summary event → list merge |
| `chat.room.updated` | Chat | Typed room-summary event → list merge / open-thread REST refresh |
| `order.updated` | Order | Single contract for every order lifecycle transition. Invalidate target order detail + active buyer/seller lists; re-read REST. `status` is a hint only. |
| `post.engagement.changed` | Social | Single contract for like/unlike/comment/reply. Invalidate the OPEN post detail and comment thread for `post_id`; re-read REST. Feed rows refresh on open/pull — no viewer fanout. |
| `user.graph.changed` | Social | Single contract for follow/unfollow/block, delivered to BOTH users. Invalidate follow stats/followers/following for both ids; re-read REST. No polling. |
| `auction.bid.updated` | Auction | Invalidate My Bids, target auction detail/bids, seller inventory; re-read REST. Anti-snipe end time arrives through this same REST reread. |
| `auction.ended` | Auction | Invalidate My Bids, target detail/bids, seller inventory; REST provides terminal status |
| `auction.waiting_settlement` | Auction | Invalidate My Bids, target detail/bids, seller inventory; REST provides settlement state |
| `presence.changed` | Presence | Version-ordered in-memory presence apply (REST snapshot remains authority) |

`chat.message.sent`, `heartbeat`, `ack`, `pong`, and unknown event names have no
domain consumer and are ignored safely. `auction.extended` is audit-only on the
backend; anti-snipe end-time changes reach the client through the same bid's
`auction.bid.updated` REST reread, not a second WebSocket frame.

## 🧪 Testing

```bash
# Run all tests
flutter test

# Run with coverage
flutter test --coverage

# Run specific test file
flutter test test/features/auth/auth_test.dart
```

## 🛠️ Development

### Code Generation
```bash
# Generate Riverpod code
dart run build_runner build --delete-conflicting-outputs

# Watch mode (auto-generate on file changes)
dart run build_runner watch
```

### Code Analysis
```bash
# Analyze code
flutter analyze

# Format code
dart format lib/ test/
```

### Clean Build
```bash
flutter clean
flutter pub get
flutter run
```

## 📁 Project Structure

```
apps/mobile/
├── lib/                    # Dart source code
│   ├── core/               # Core utilities & services
│   ├── features/           # Feature modules
│   ├── app.dart            # Main app widget
│   └── main.dart           # Entry point
├── test/                   # Unit & widget tests
├── android/                # Android platform code
├── ios/                    # iOS platform code
├── web/                    # Web platform code
├── assets/                 # Images, fonts, data files
└── pubspec.yaml            # Dependencies
```

## 🔧 Configuration

### Firebase Setup

#### Android
1. Download `google-services.json` from Firebase Console
2. Place it in `android/app/google-services.json`

#### iOS
1. Download `GoogleService-Info.plist` from Firebase Console
2. Place it in `ios/Runner/GoogleService-Info.plist`

### Environment Variables

The mobile app has **no `.env` file**. Configuration is supplied through the
canonical build-time mechanisms only:

- **Backend base URL / WS URL** — `--dart-define=API_BASE_URL` and
  `--dart-define=API_WS_URL` (see [Backend Base URL](#backend-base-url-dev)).
- **Android Maps API key** — `android/local.properties` (`MAPS_API_KEY`),
  see [Google Maps API Key](#google-maps-api-key-android).
- **Dart-side Maps/Places key** — `lib/core/src/config/google_config.dart`.

Never add a Midtrans server key to the mobile app. Midtrans client/merchant
values are not client env keys — they flow through the backend-issued Snap
token, not a mobile env file.

### Google Maps API Key (Android)

The Android Maps API key is **not** committed. Provide it at build time via
`android/local.properties` (untracked):

```properties
MAPS_API_KEY=AIza...
```

The manifest reads `${MAPS_API_KEY}` through Gradle; without it the build
uses a placeholder and map surfaces fail at runtime. The Dart-side
`lib/core/src/config/google_config.dart` keys are placeholders too — set them
locally if you use the Places/static-map surfaces.

### Backend Base URL (dev)

Dev default is `localhost:8080` for all platforms.  Physical Android devices
require port forwarding so localhost on the device reaches the host machine:

```bash
# Required for physical Android devices (run once per USB session):
adb reverse tcp:8080 tcp:8080

# Then run normally:
flutter run

# If you need a custom host instead of localhost:
flutter run --dart-define=API_BASE_URL=http://192.168.1.50:8080/api/v1 \
            --dart-define=API_WS_URL=ws://192.168.1.50:8080/api/v1/ws
```

### Backend Base URL (staging)

Staging targets the canonical public backend `https://api-staging.hishumi.com`.
No local backend and no `adb reverse` are involved — a physical device reaches
it directly over the internet:

```bash
# Explicit override (any build mode; recommended on physical devices):
flutter run \
  --dart-define=API_BASE_URL=https://api-staging.hishumi.com/api/v1 \
  --dart-define=API_WS_URL=wss://api-staging.hishumi.com/api/v1/ws
```

Profile-mode builds auto-detect the staging environment (`flutter run
--profile` without dart-define also targets `api-staging.hishumi.com`). Prefer
the explicit `--dart-define` form when verifying connectivity: in debug mode
the app logs `[CONFIG] API override active: …` at boot, so the effective base
URL is unambiguous in the run output.

## 🐛 Troubleshooting

### Build Issues

**Problem**: Gradle build fails
```bash
cd android
./gradlew clean
cd ..
flutter clean
flutter pub get
```

**Problem**: CocoaPods issues (iOS)
```bash
cd ios
pod deintegrate
pod install
cd ..
flutter clean
flutter pub get
```

**Problem**: Assets not loading
```bash
flutter clean
flutter pub get
# Verify assets paths in pubspec.yaml
```

### Hot Reload Not Working
1. Stop the app
2. Run `flutter clean`
3. Restart the app with `flutter run`

## 📱 Supported Platforms

- ✅ Android (5.0+)
- ✅ iOS (12.0+)
- ✅ Web
- ⚠️ Windows (experimental)
- ⚠️ macOS (experimental)
- ⚠️ Linux (experimental)

## 📄 License

Copyright © 2024 HiShumi. All rights reserved.
