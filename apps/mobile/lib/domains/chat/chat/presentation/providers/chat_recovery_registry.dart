/// Registry of currently mounted Chat Thread authorities.
///
/// The app-root realtime coordinator owns the ONE reconnect recovery signal,
/// but Riverpod has no public enumeration of mounted autoDispose family
/// instances. This ambient registry lets the chat recovery path reach every
/// OPEN thread without manufacturing one (a `ref.read` on an unmounted family
/// key would create a provider that was never on screen).
///
/// It is NOT a second event bus and owns no business state: entries are added
/// by `ChatDetail.build` and removed by the same provider's `onDispose`.
library;

import 'package:flutter_riverpod/flutter_riverpod.dart';

class ChatOpenThreadRegistry {
  final Set<String> _keys = <String>{};

  void register(String key) => _keys.add(key);

  void unregister(String key) => _keys.remove(key);

  /// Snapshot so a reconcile loop is not affected by a provider disposing
  /// itself while recovery is being dispatched.
  List<String> get keys => List<String>.unmodifiable(_keys);

  void clear() => _keys.clear();
}

final chatOpenThreadRegistryProvider = Provider<ChatOpenThreadRegistry>((ref) {
  final registry = ChatOpenThreadRegistry();
  ref.onDispose(registry.clear);
  return registry;
});
