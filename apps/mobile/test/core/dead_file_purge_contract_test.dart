// Dead-file contract: purged dead code stays purged AND stays unreferenced.
//
// Three files shipped as if they were live capability, with ZERO consumers in the
// whole app:
//
//  * `lib/core/dependencies/provider_scope_reader.dart` (27 lines) — a private
//    `_ProviderScopeHolder extends InheritedWidget` never constructed, imported
//    or barrel-exported, plus an unused `core.dart` import and a doc claiming it
//    was the "canonical service-locator authority" while pointing elsewhere.
//
//  * `lib/core/utils/retry_helper.dart` (284 lines) — `RetryConfig`,
//    `RetryHelper`, `RetryFutureExtension`. It advertised exponential backoff
//    with jitter, and its `_isRetryableError` decided retryability by
//    substring-matching the error TEXT ('network'/'connection'/'timeout'/
//    '500'/…). Nothing imported it, `core.dart` never exported it, and no test
//    named it: a retry policy the app never ran, classifying failures the way
//    the transport convergence explicitly outlawed.
//
//  * `lib/domains/finance/finance_gateway.dart` — `abstract class FinanceGateway`
//    plus its own `FinanceResult<T>` (`dataOrThrow`, `isSuccessful`) and
//    `FinanceException`. No implementor, no consumer, no barrel. Its doc
//    declared "commerce MUST go through FinanceGateway"; the app had already
//    overruled that boundary in BOTH directions (commerce imports
//    `domains/finance/...`, finance imports `domains/commerce/...`).
//
// A dead file is not neutral. It is a capability claim a future reader adopts,
// and `FinanceResult` was a sixth result vocabulary waiting to be revived.
//
// A second purge wave killed the old FAILURE-side wrapper vocabulary:
// `core/errors/failure.dart` (a `Failure` base plus seven typed subclasses),
// the duplicate `SupportResult<T>` wrapper, and the dartz `Either`-based
// share failure. The root names `SupportFailure`/`ShareFailure` are NOT dead
// today: they are live typed enums resolved by presentation. Only the old
// wrapper/subclass vocabulary stays banned.
//
// A third purge wave killed the finance payment zombie — residue kept visible by
// a barrel export and a generated freezed state that nobody read:
//
//  * `lib/domains/finance/transaction/payment/domain/entities/payment_result.dart`
//    — `PaymentResult` + `PaymentResultStatus`, four factories and four
//    predicates, constructed NOWHERE in `lib` or `test`.
//  * `.../payment/presentation/providers/payment_state.dart` (freezed) —
//    `PaymentState` with `paymentCreated`/`paymentLoaded`/`paymentsLoaded`/
//    `paymentSuccess` variants and zero readers. The live flow is
//    `PaymentInitiationNotifier` plus the canonical `PaymentWebviewScreen`.
//  * `.../payment/presentation/providers/payment_notifier.dart` —
//    `PaymentNotifier`, zero references outside itself; it existed only to
//    consume the dead state.
//
// Their `.freezed.dart` / `.g.dart` artefacts died with the sources, and the
// domain barrel stopped exporting the dead entity.
//
// A fourth wave opened the ZERO-CONSUMER SWEEP: files that no `import`/`export`/
// `part` anywhere in `lib`+`test` names, and whose declared types are referenced
// nowhere outside themselves. Slice 1 purged the shared-layer ghost widgets —
// including the whole `ui/atomic/**` tree (every file dead, directories removed)
// and the `widgets/list_item/` island (its three members were reachable only
// through the dead barrel). Names are locked by PATH, not identifier:
// `StatusBadge`, `CardHeader` and friends are generic UI vocabulary, and the
// revival route for a widget is the import path.
//
// This
// gate locks four things:
//  1. The purged files stay deleted.
//  2. No CODE names them again — not by identifier, and not by path (an
//     `import`/`export` of the path is how they would actually come back).
//     Docs are deliberately out of scope: the convergence ledger records these
//     purges BY NAME, and prose cannot resurrect compiled code.
//  3. The sweep surface is real (file-count floor) and the purge was scoped —
//     the deleted files' live neighbours are still present, so this lock cannot
//     be satisfied by wiping a directory.
//  4. Negative proof: both detectors fire on a planted resurrection.
import 'dart:io';

import 'package:flutter_test/flutter_test.dart';

/// This gate states the forbidden names in order to detect them, so it is the
/// one file allowed to name them.
const _selfPath = 'test/core/dead_file_purge_contract_test.dart';

/// Purged. They must never exist again.
const _purgedFiles = <String>[
  'lib/core/utils/retry_helper.dart',
  'lib/domains/finance/finance_gateway.dart',
  'lib/core/dependencies/provider_scope_reader.dart',
  'lib/core/errors/failure.dart',
  'lib/domains/finance/transaction/payment/domain/entities/payment_result.dart',
  'lib/domains/finance/transaction/payment/presentation/providers/'
      'payment_state.dart',
  'lib/domains/finance/transaction/payment/presentation/providers/'
      'payment_state.freezed.dart',
  'lib/domains/finance/transaction/payment/presentation/providers/'
      'payment_notifier.dart',
  'lib/domains/finance/transaction/payment/presentation/providers/'
      'payment_notifier.g.dart',
  // Slice 1 of the zero-consumer sweep: the shared-layer ghost widgets. Every
  // declared type in these files had ZERO references outside its own file, and
  // no `import`/`export`/`part` in `lib` or `test` named the file.
  'lib/shared/ui/atomic/input/description_input_component.dart',
  'lib/shared/ui/atomic/input/price_input_component.dart',
  'lib/shared/ui/atomic/input/title_input_component.dart',
  'lib/shared/ui/atomic/location/location_picker_component.dart',
  'lib/shared/ui/atomic/settings/visibility_settings_component.dart',
  'lib/shared/ui/atomic/tagging/user_tagging_component.dart',
  'lib/shared/ui/src/widgets/text_input_reply_preview.dart',
  'lib/shared/widgets/address_display_section.dart',
  'lib/shared/widgets/base_metric_card.dart',
  'lib/shared/widgets/card_header.dart',
  'lib/shared/widgets/hashtag_input_widget.dart',
  'lib/shared/widgets/map_picker/map_accuracy_indicator.dart',
  'lib/shared/widgets/media_carousel_widget_container.dart',
  'lib/shared/widgets/media_carousel_widget_post.dart',
  'lib/shared/widgets/media_viewer_navigation.dart',
  'lib/shared/widgets/payment_method_card.dart',
  'lib/shared/widgets/polling_status_indicator.dart',
  'lib/shared/widgets/status_badge.dart',
  'lib/shared/widgets/list_item/list_item.dart',
  'lib/shared/widgets/list_item/list_item_types.dart',
  'lib/shared/widgets/list_item/list_item_trailing.dart',
  'lib/shared/widgets/list_item/list_item_decorations.dart',
  // Slice 2 of the zero-consumer sweep: the two files that survived slice 1
  // with ZERO consumers outside themselves.
  //
  // `MainTabEntity` duplicated the live tab model
  // (`features/home/presentation/models/main_tab.dart`) as a "pure domain" copy
  // that no widget ever read — the abstraction existed only to be exhibited.
  // `feature_skeleton_template.dart` was 8 KB of pure COMMENT (zero
  // declarations) claiming to teach the feature structure; the real authority
  // is the repo-root guides, so the in-`lib` copy was a second, ageing truth.
  'lib/features/home/domain/entities/main_tab.dart',
  'lib/docs/feature_skeleton_template.dart',
  // Page-level error foundation closure: the shared error widget had ZERO
  // consumers outside itself (only the barrel export named it), so it was a
  // fake capability claim. The canonical authority is
  // `lib/shared/widgets/page_error_state.dart` with real call sites.
  'lib/shared/widgets/error_widget.dart',
];

/// Slice 3 of the zero-consumer sweep (2026-09-30): 48 files that NO
/// `import`/`export`/`part` in `lib`+`test` named and whose declared types
/// were referenced nowhere outside themselves — dead data barrels,
/// unreachable widgets/services, and ghost section widgets. The tests that
/// existed only to READ these files' source were converged in the same batch
/// (edit-profile store section, mention service, base_component). Three further
/// candidates were PROVEN dead too but are DIRTY in another session's working
/// tree — image_with_badge — PARKED, not purged: do not delete them here.
/// `phone_verification_field` was PURGED in the field-foundation convergence
/// (2026-10-24); a duplicate phone field with no `lib` consumer. (`share_to_chat_dialog` was the
/// fourth; it has since been PURGED by the bottom-sheet closure pass.
/// `date_of_birth_picker` was PURGED by the date-of-birth removal pass —
/// owner decision: no birth dates in the app.)
const _slice3PurgedFiles = <String>[
  'lib/domains/chat/chat/presentation/widgets/'
      'shipping_quote_creation_modal.dart',
  'lib/domains/commerce/catalog/auction/data/data.dart',
  'lib/domains/commerce/catalog/auction/presentation/utils/'
      'auction_form_validator.dart',
  'lib/domains/commerce/catalog/auction/usecases/auction_usecases.dart',
  'lib/domains/commerce/catalog/domain/entities/attachment.dart',
  'lib/domains/commerce/catalog/shared/commerce_validation_service.dart',
  'lib/domains/commerce/catalog/shared/domain/entities/'
      'commerce_shipping_option_summary.dart',
  'lib/domains/commerce/catalog/shared/shared.dart',
  'lib/domains/commerce/catalog/usecases/'
      'get_for_sale_share_reference_usecase.dart',
  'lib/domains/commerce/negotiation/negotiation/negotiation.dart',
  'lib/domains/commerce/pricing/discount/data/dto/dto.dart',
  'lib/domains/commerce/pricing/pricing_preview/presentation/widgets/'
      'pricing_breakdown.dart',
  'lib/domains/commerce/pricing/pricing_preview/presentation/widgets/'
      'pricing_error_states.dart',
  'lib/domains/commerce/pricing/promotion/domain/entities/target_type.dart',
  'lib/domains/commerce/transaction/order/data/data.dart',
  'lib/domains/commerce/transaction/order/domain/usecases/'
      'order_usecase_providers.dart',
  'lib/domains/commerce/transaction/shipping/shipping.dart',
  'lib/domains/finance/transaction/payment/data/data.dart',
  'lib/domains/social/comment/domain/comment_domain.dart',
  'lib/domains/social/follow/data/services/follow_error_handler.dart',
  'lib/domains/social/like/like.dart',
  'lib/domains/social/share/presentation/providers/share_composer_state.dart',
  'lib/domains/system/analytics/analytics.dart',
  'lib/domains/system/notification/data/models/notification_model.dart',
  'lib/domains/system/notification/data/models/'
      'notification_preference_model.dart',
  'lib/domains/system/notification/presentation/widgets/preference_groups/'
      'communication_preferences_group.dart',
  'lib/domains/system/notification/presentation/widgets/preference_groups/'
      'general_preferences_group.dart',
  'lib/domains/system/notification/presentation/widgets/preference_groups/'
      'marketing_preferences_group.dart',
  'lib/domains/system/notification/presentation/widgets/preference_groups/'
      'security_preferences_group.dart',
  'lib/domains/system/notification/presentation/widgets/preference_groups/'
      'transaction_preferences_group.dart',
  'lib/domains/system/support/data/data.dart',
  'lib/domains/user/profile/data/data.dart',
  'lib/domains/user/profile/models/models.dart',
  'lib/domains/user/profile/presentation/helpers/'
      'profile_rating_summary_state.dart',
  'lib/domains/user/profile/presentation/screens/edit_profile/'
      'edit_profile_store_section.dart',
  'lib/domains/user/profile/presentation/screens/profile_screen/'
      'about_sections/about_section_about.dart',
  'lib/domains/user/profile/presentation/screens/profile_screen/'
      'about_sections/about_section_contact.dart',
  'lib/domains/user/profile/presentation/screens/profile_screen/'
      'about_sections/about_section_farm.dart',
  'lib/domains/user/profile/presentation/widgets/profile_reviews_tab/'
      'review_card_widget.dart',
  'lib/domains/user/profile/presentation/widgets/profile_reviews_tab/'
      'review_filter_section.dart',
  'lib/domains/user/profile/presentation/widgets/profile_section_card.dart',
  'lib/domains/user/profile/presentation/widgets/profile_stat_card.dart',
  'lib/features/search/search/presentation/utils/promotion_filter_helper.dart',
  'lib/shared/domain/entities/attachment.dart',
  'lib/shared/services/mention_notification_service.dart',
  'lib/shared/ui/base/base_component.dart',
  'lib/shared/widgets/media_viewer_indicators.dart',
  'lib/shared/widgets/tagged_users_chips.dart',
];

/// The public vocabulary each purged file owned. Naming it again in code means
/// the dead abstraction is coming back — or a new result type is being built on
/// its corpse.
const _purgedIdentifiers = <String>[
  'RetryHelper',
  'RetryConfig',
  'RetryFutureExtension',
  'FinanceGateway',
  'FinanceResult',
  'FinanceException',
  '_ProviderScopeHolder',
  'SupportResult',
  'ShareFailureType',
  'UnknownFailure',
  'NetworkFailure',
  'ServerFailure',
  'CacheFailure',
  'AuthenticationFailure',
  'AuthorizationFailure',
  'FailureFactory',
  // Third wave: the finance payment zombie (zero consumers, zero constructors).
  // `PaymentResult` is locked as a STANDALONE identifier, not as a name family:
  // commerce's live `PaymentResultState` / `PaymentResultNotifier` legitimately
  // keep their names, so a prefix ban would break canonical code.
  'PaymentResult',
  'PaymentResultStatus',
  'PaymentNotifier',
  'PaymentState',
  'PaymentInitial',
  'PaymentLoading',
  'PaymentCreated',
  'PaymentLoaded',
  'PaymentsLoaded',
  'PaymentSuccess',
  'PaymentError',
  // Slice 2. The live model is `MainTab` — only the dead domain twin is banned.
  'MainTabEntity',
  // Page-level error foundation closure: the dead shared error widget's
  // class name. The canonical page-level error widget is `PageErrorState`.
  'ErrorDisplayWidget',
];

/// Vocabulary families whose suffixed variants must stay dead too —
/// word-boundary prefix, so `UnknownFailureNetwork` / `NetworkFailureType`
/// are caught while names that merely start the same are not.
const _purgedNameFamilies = <String>[
  'UnknownFailure',
  'NetworkFailure',
  'ServerFailure',
  'CacheFailure',
  'AuthenticationFailure',
  'AuthorizationFailure',
];

RegExp _family(String prefix) => RegExp('\\b$prefix\\w*');

/// Path fragments, because identifier matching alone misses the real
/// resurrection route: `import 'package:hishumi/core/utils/retry_helper.dart';`.
const _basePathFragments = <String>[
  'utils/retry_helper.dart',
  'finance/finance_gateway.dart',
  'dependencies/provider_scope_reader.dart',
  'core/errors/failure.dart',
  'transaction/payment/domain/entities/payment_result.dart',
  'transaction/payment/presentation/providers/payment_state.dart',
  'transaction/payment/presentation/providers/payment_notifier.dart',
  'ui/atomic/input/description_input_component.dart',
  'ui/atomic/input/price_input_component.dart',
  'ui/atomic/input/title_input_component.dart',
  'ui/atomic/location/location_picker_component.dart',
  'ui/atomic/settings/visibility_settings_component.dart',
  'ui/atomic/tagging/user_tagging_component.dart',
  'ui/src/widgets/text_input_reply_preview.dart',
  'widgets/address_display_section.dart',
  'widgets/base_metric_card.dart',
  'widgets/card_header.dart',
  'widgets/hashtag_input_widget.dart',
  'widgets/map_picker/map_accuracy_indicator.dart',
  'widgets/media_carousel_widget_container.dart',
  'widgets/media_carousel_widget_post.dart',
  'widgets/media_viewer_navigation.dart',
  'widgets/payment_method_card.dart',
  'widgets/polling_status_indicator.dart',
  'widgets/status_badge.dart',
  'widgets/list_item/list_item.dart',
  'widgets/list_item/list_item_types.dart',
  'widgets/list_item/list_item_trailing.dart',
  'widgets/list_item/list_item_decorations.dart',
  'entities/main_tab.dart',
  'docs/feature_skeleton_template.dart',
  'widgets/error_widget.dart',
];

/// Slice-3 fragments derive from the paths themselves: the real resurrection
/// route is `import 'package:hishumi/<suffix>'`, and the suffix IS the path
/// minus `lib/` — one source of truth, no second hand-maintained copy.
final _purgedPathFragments = <String>[
  ..._basePathFragments,
  for (final path in _slice3PurgedFiles) path.substring(4),
];

/// Sibling gates that detect these very names — they must state what they
/// detect (prose about a purge cannot resurrect compiled code, and a scanner
/// naming its target is the detector, not a use site). Only non-gate code
/// counts against this lock.
const _gatePeers = <String>[
  'test/core/result_authority_contract_test.dart',
  'test/core/domain_boundary_contract_test.dart',
  // States its own detect-and-ban: the auction screen must NOT import the
  // (now purged) analytics barrel — the same fact this lock enforces.
  'test/domains/commerce/catalog/auction/'
      'create_auction_screen_analytics_contract_test.dart',
];

/// Live files that must survive the purge — proof that two files died, not two
/// directories.
const _mustSurvive = <String>[
  'lib/core/utils/polling_monitor.dart',
  'lib/core/core.dart',
  'lib/domains/finance/transaction/payment/domain/repositories/'
      'payment_repository.dart',
  'lib/domains/system/support/domain/entities/support_ticket.dart',
  'lib/domains/social/share/domain/entities/share_result.dart',
  'lib/domains/finance/transaction/payment/domain/entities/payment.dart',
  'lib/domains/finance/transaction/payment/presentation/providers/'
      'payment_providers.dart',
  'lib/domains/finance/transaction/payment/presentation/providers/'
      'payment_initiation_notifier.dart',
  'lib/shared/ui/src/screens/custom_camera_screen.dart',
  'lib/shared/widgets/hybrid_avatar.dart',
  'lib/shared/widgets/media_carousel_widget.dart',
  'lib/shared/widgets/media_viewer_widget.dart',
  'lib/shared/widgets/map_picker/map_picker_widgets.dart',
];

/// Every file whose contents are swept: all Dart under `lib`/`test`, plus the
/// pubspec (a dependency or asset entry could name a deleted path).
List<File> _sweptFiles() {
  final files = <File>[File('pubspec.yaml')];
  for (final root in ['lib', 'test']) {
    files.addAll(
      Directory(root)
          .listSync(recursive: true)
          .whereType<File>()
          .where((f) => f.path.endsWith('.dart')),
    );
  }
  return files;
}

/// `RetryHelper` as a standalone identifier — `_isRetryableError`-style local
/// names must not be flagged, so the match requires word boundaries.
RegExp _identifier(String name) => RegExp('\\b$name\\b');

void main() {
  test('the purged dead files stay deleted', () {
    for (final path in [..._purgedFiles, ..._slice3PurgedFiles]) {
      expect(
        File(path).existsSync(),
        isFalse,
        reason:
            'purged dead file resurrected: $path. It had zero consumers and was '
            'a fake capability claim — re-add it only with a real call site and '
            'a replacement for the text-matching rule it carried.',
      );
    }
  });

  test('no code names a purged dead file or its vocabulary', () {
    final offenders = <String>[];
    for (final file in _sweptFiles()) {
      final path = file.path.replaceAll(r'\', '/');
      if (path == _selfPath || _gatePeers.contains(path)) continue;
      final source = file.readAsStringSync();
      for (final name in _purgedIdentifiers) {
        if (_identifier(name).hasMatch(source)) {
          offenders.add('$path names $name');
        }
      }
      for (final prefix in _purgedNameFamilies) {
        if (_family(prefix).hasMatch(source)) {
          offenders.add('$path names the $prefix family');
        }
      }
      for (final fragment in _purgedPathFragments) {
        if (source.contains(fragment)) {
          offenders.add('$path imports/exports $fragment');
        }
      }
    }
    expect(
      offenders,
      isEmpty,
      reason:
          'a purged dead file is back in code. These abstractions had no '
          'consumer; reviving the name without a call site re-creates the fake '
          'capability (and, for FinanceResult, a sixth result vocabulary):'
          '\n${offenders.join('\n')}',
    );
  });

  test('the sweep surface is real and the purge was scoped', () {
    // Floors, not exact counts: the lock must cover the real app instead of
    // passing because the sweep found nothing to read.
    expect(_sweptFiles().length, greaterThan(1400));
    for (final path in _mustSurvive) {
      expect(
        File(path).existsSync(),
        isTrue,
        reason:
            'live neighbour of a purged file is gone: $path. The purge must '
            'delete the dead file only — never its directory.',
      );
    }
  });

  test('both detectors actually fire (negative proof)', () {
    expect(_identifier('RetryHelper').hasMatch('class RetryHelper {'), isTrue);
    expect(
      _identifier('FinanceGateway').hasMatch('abstract class FinanceGateway {'),
      isTrue,
    );
    expect(
      _identifier(
        'FinanceResult',
      ).hasMatch('Future<FinanceResult> charge({required String orderId});'),
      isTrue,
    );
    // The path fragment must catch the import/export form that identifiers miss.
    const resurrection =
        "import 'package:hishumi/core/utils/retry_helper.dart';";
    expect(
      _purgedPathFragments.any(resurrection.contains),
      isTrue,
      reason: 'an import of the purged path must be detectable',
    );

    expect(
      _identifier('RetryHelper').hasMatch('_isRetryableError(e)'),
      isFalse,
    );
    expect(
      _identifier('FinanceResult').hasMatch('FinanceResultX'),
      isFalse,
      reason: 'a different name sharing the prefix must stay legal',
    );
    // The dead service-locator holder must be caught by name and by import path.
    expect(
      _identifier(
        '_ProviderScopeHolder',
      ).hasMatch('class _ProviderScopeHolder extends InheritedWidget {'),
      isTrue,
    );
    const holderImport =
        "import 'package:hishumi/core/dependencies/provider_scope_reader.dart';";
    expect(
      _purgedPathFragments.any(holderImport.contains),
      isTrue,
      reason: 'an import of the purged path must be detectable',
    );

    // The second-wave corpses: names, subclass families, and import paths.
    expect(
      _identifier('SupportResult').hasMatch('class SupportResult<T> {'),
      isTrue,
    );
    expect(
      _identifier('SupportResult').hasMatch('SupportResultBanner'),
      isFalse,
      reason: 'a different name sharing the prefix must stay legal',
    );
    expect(
      _family('UnknownFailure').hasMatch('const UnknownFailureNetwork()'),
      isTrue,
    );
    expect(
      _family('NetworkFailure').hasMatch('enum NetworkFailureType {'),
      isTrue,
    );
    expect(_family('UnknownFailure').hasMatch('NotUnknownFailure'), isFalse);

    // Third wave: the finance payment zombie.
    expect(
      _identifier('PaymentState').hasMatch('class PaymentState {'),
      isTrue,
    );
    expect(
      _identifier(
        'PaymentResult',
      ).hasMatch('Future<PaymentResult> charge({required String id});'),
      isTrue,
    );
    const zombieImport =
        "import 'package:hishumi/domains/finance/transaction/payment/domain/"
        "entities/payment_result.dart';";
    expect(
      _purgedPathFragments.any(zombieImport.contains),
      isTrue,
      reason: 'an import of the purged payment_result path must be detectable',
    );
    // The LIVE commerce recon names must stay legal: this lock is a
    // word-boundary identifier lock, not a prefix ban.
    expect(
      _identifier('PaymentResult').hasMatch('class PaymentResultState {'),
      isFalse,
      reason:
          'commerce PaymentResultState/Notifier are canonical and must not be '
          'flagged by the finance payment zombie lock',
    );
    expect(
      _identifier('PaymentState').hasMatch('class PaymentStateX {'),
      isFalse,
      reason: 'a different name sharing the prefix must stay legal',
    );

    // Slice 1: path-only lock. The widget names themselves stay legal — their
    // FILES must never come back.
    const ghostWidgetImport =
        "import 'package:hishumi/shared/widgets/status_badge.dart';";
    expect(
      _purgedPathFragments.any(ghostWidgetImport.contains),
      isTrue,
      reason: 'an import of a purged shared widget must be detectable',
    );
    expect(
      _purgedPathFragments.any(
        "import 'package:hishumi/shared/widgets/media_carousel_widget.dart';"
            .contains,
      ),
      isFalse,
      reason: 'the LIVE carousel widget must not match a purged fragment',
    );
    expect(
      _purgedPathFragments.any("export 'list_item_types.dart';".contains),
      isFalse,
      reason: 'the lock keys on the real import path, not on a bare basename',
    );

    // Slice 3: the derived fragments detect a planted resurrection…
    const slice3Import =
        "import 'package:hishumi/shared/services/mention_notification_service.dart';";
    expect(
      _purgedPathFragments.any(slice3Import.contains),
      isTrue,
      reason: 'an import of a slice-3 purged path must be detectable',
    );
    // …while the LIVE neighbours that replaced them in _mustSurvive stay legal
    // (media_viewer_widget vs media_viewer_indicators; farm vs store section).
    expect(
      _purgedPathFragments.any(
        "import 'package:hishumi/shared/widgets/media_viewer_widget.dart';"
            .contains,
      ),
      isFalse,
      reason: 'the live media_viewer_widget must not match its dead sibling',
    );
    expect(
      _purgedPathFragments.any(
        "import 'package:hishumi/domains/user/profile/presentation/screens/"
                "edit_profile/edit_profile_farm_section.dart';"
            .contains,
      ),
      isFalse,
      reason: 'the live farm section must not match the purged store section',
    );
  });
}
