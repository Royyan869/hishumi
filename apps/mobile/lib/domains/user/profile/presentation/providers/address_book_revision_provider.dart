import 'package:flutter_riverpod/flutter_riverpod.dart';

/// Monotonic revision of the canonical address book.
///
/// The address domain OWNS this counter; profile consumers DEPEND on it.
/// Every successful address mutation (add, edit, delete, set-primary) bumps
/// the revision exactly once. Any provider whose output is derived from the
/// address book watches this revision, so its cache is invalidated
/// structurally instead of relying on a call site to remember every consumer.
///
/// Dependency direction is profile -> address. The address domain never
/// imports a profile provider, so no reverse dependency is introduced.
class AddressBookRevision extends Notifier<int> {
  @override
  int build() => 0;

  void bump() {
    state = state + 1;
  }
}

final addressBookRevisionProvider = NotifierProvider<AddressBookRevision, int>(
  AddressBookRevision.new,
);
