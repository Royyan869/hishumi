import 'dart:async';
import 'dart:io';

import 'package:flutter/foundation.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:hishumi/core/core.dart';
import 'package:hishumi/core/common/types/preparation_time.dart';
import 'package:hishumi/core/media/media_upload_config.dart';
import 'package:hishumi/core/media/media_upload_orchestrator.dart';
import 'package:hishumi/domains/commerce/catalog/auction/data/auction_providers.dart'
    show auctionRepositoryProvider;
import 'package:hishumi/domains/commerce/catalog/auction/domain/domain.dart';
import 'package:hishumi/domains/commerce/catalog/auction/presentation/providers/auction_notifier.dart'
    show marketplaceAuctionPageProvider, marketplaceAuctionsProvider;
import 'package:hishumi/domains/commerce/catalog/auction/presentation/providers/seller_auctions_pager.dart'
    show sellerAuctionsPagerProvider;
import 'package:hishumi/domains/commerce/catalog/for_sale/domain/domain.dart';
import 'package:hishumi/domains/commerce/catalog/for_sale/presentation/providers/for_sale_providers.dart'
    show
        forSaleRepositoryProvider,
        forSalesProvider,
        marketplaceForSalePageProvider;
import 'package:hishumi/domains/social/post/post.dart';
import 'package:hishumi/features/home/presentation/providers/feed/feed_notifier.dart'
    show feedProvider;
import 'package:hishumi/shared/creation/creation_intent_store.dart';
import 'package:hishumi/shared/entities/mention_occurrence.dart';
import 'package:hishumi/shared/entities/map_location.dart';
import 'package:hishumi/shared/entities/post_location.dart' as loc;
import 'package:hishumi/shared/creation/creation_failure.dart';
import 'package:path_provider/path_provider.dart';
import 'package:uuid/uuid.dart';

/// Canonical creation lifecycle for Post, ForSale, and Auction.
///
/// ONE authority for every "user committed to create an entity" flow:
///
///   form (local media) → [CreationLifecycleNotifier.submit] → navigate
///   → manager uploads media → manager calls backend create (stable
///   idempotency key = intent id) → destination invalidation → status card.
///
/// Ownership rules (Owner design):
/// - The manager is a ROOT Riverpod notifier. Intents survive form dispose
///   and navigation, AND are persisted so they survive process death:
///   on restart [CreationLifecycleNotifier] reloads non-terminal intents
///   from [CreationIntentStore] and resumes upload+create under the SAME
///   idempotency key.
/// - Source media is STAGED under an app-owned directory keyed by intent id
///   at submit time, so restart never depends on picker temp files.
/// - [CreationIntent.id] is generated ONCE per user intent and is the create
///   request's Idempotency-Key on every attempt. Retries never mint a new key.
/// - A file's S3 URL is stored on the intent item the moment it uploads
///   (and persisted); retries never re-upload a file that already has a URL.
/// - Backend confirmation is the ONLY success signal.
/// - A failed intent NEVER becomes a permanent banner: the user can retry
///   (same key, never a fork) or dismiss it explicitly. Dismiss only removes
///   the local task record — it never claims anything about the server, and
///   uploaded-but-unused media is swept by the backend media-orphan
///   reconciliation worker. Active (uploading/creating) intents can never be
///   dismissed. Staging files are deleted on success or dismiss.
enum CreationKind { content, forSale, auction }

enum CreationPhase { uploading, creating, succeeded, failed }

/// One local file inside an intent. [url] is written once the file is on S3.
class CreationMediaItem {
  CreationMediaItem({required this.localPath, required this.isVideo});

  final String localPath;
  final bool isVideo;
  String? url;

  /// Post-only blurhash captured at image upload time.
  String? blurhash;

  bool get uploaded => url != null;

  Map<String, Object?> toJson() => {
    'localPath': localPath,
    'isVideo': isVideo,
    'url': url,
    'blurhash': blurhash,
  };

  factory CreationMediaItem.fromJson(Map<String, Object?> json) {
    final item = CreationMediaItem(
      localPath: json['localPath']! as String,
      isVideo: json['isVideo']! as bool,
    );
    item.url = json['url'] as String?;
    item.blurhash = json['blurhash'] as String?;
    return item;
  }
}

/// Immutable form snapshot for a Post create.
class PostCreationPayload {
  const PostCreationPayload({
    required this.authorId,
    this.authorUsername,
    this.authorAvatarUrl,
    required this.content,
    required this.hashtags,
    required this.mentions,
    required this.taggedUserIds,
    required this.visibility,
    this.location,
  });

  final String authorId;
  final String? authorUsername;
  final String? authorAvatarUrl;
  final String content;
  final List<String> hashtags;
  final List<MentionOccurrence> mentions;
  final List<String> taggedUserIds;

  /// Wire visibility string from the form ('Public' | 'Followers' | ...).
  final String visibility;
  final loc.PostLocation? location;

  Map<String, Object?> toJson() => {
    'authorId': authorId,
    'authorUsername': authorUsername,
    'authorAvatarUrl': authorAvatarUrl,
    'content': content,
    'hashtags': hashtags,
    'mentions': [for (final mention in mentions) mention.toJson()],
    'taggedUserIds': taggedUserIds,
    'visibility': visibility,
    if (location != null) 'location': location!.toJson(),
  };

  factory PostCreationPayload.fromJson(Map<String, Object?> json) {
    final locationJson = json['location'] as Map<String, Object?>?;
    return PostCreationPayload(
      authorId: json['authorId']! as String,
      authorUsername: json['authorUsername'] as String?,
      authorAvatarUrl: json['authorAvatarUrl'] as String?,
      content: json['content']! as String,
      hashtags: (json['hashtags'] as List).cast<String>(),
      mentions: [
        for (final mention in (json['mentions'] as List? ?? const []))
          MentionOccurrence.fromJson(Map<String, dynamic>.from(mention as Map)),
      ],
      taggedUserIds: (json['taggedUserIds'] as List).cast<String>(),
      visibility: json['visibility']! as String,
      location: locationJson == null
          ? null
          : loc.PostLocation.fromJson(Map<String, dynamic>.from(locationJson)),
    );
  }
}

/// Immutable form snapshot for a ForSale create (media URLs filled at run time).
class ForSaleCreationPayload {
  const ForSaleCreationPayload({
    required this.title,
    required this.description,
    required this.price,
    required this.quantity,
    required this.inventoryModel,
    required this.negotiationEnabled,
    this.varietyId,
    this.varietyCustom,
    required this.sizeCm,
    required this.ageMonths,
    this.gender,
    this.breeder,
    this.bloodline,
    required this.certificates,
    required this.shippingSetupIds,
    required this.preparationTime,
    this.visibility = ForSaleVisibility.public,
    this.chatRoomId,
  });

  final String title;
  final String description;
  final double price;
  final int quantity;
  final ForSaleInventoryModel inventoryModel;
  final bool negotiationEnabled;
  final String? varietyId;
  final String? varietyCustom;
  final double sizeCm;
  // Nullable: null = seller left age empty (unknown), never coerced to 0.
  final int? ageMonths;
  final String? gender;
  final String? breeder;
  final String? bloodline;
  final List<String> certificates;
  final List<String> shippingSetupIds;
  final PreparationTime preparationTime;

  /// Create visibility. Outside Chat is always [ForSaleVisibility.public];
  /// only a persisted direct Chat may select [ForSaleVisibility.private].
  final ForSaleVisibility visibility;

  /// Persisted direct room id. Null outside Chat / non-direct Chat. The client
  /// never sends a recipient id — the backend derives it from this room.
  final String? chatRoomId;

  Map<String, Object?> toJson() => {
    'title': title,
    'description': description,
    'price': price,
    'quantity': quantity,
    'inventoryModel': inventoryModel.wireValue,
    'negotiationEnabled': negotiationEnabled,
    'varietyId': varietyId,
    'varietyCustom': varietyCustom,
    'sizeCm': sizeCm,
    'ageMonths': ageMonths,
    'gender': gender,
    'breeder': breeder,
    'bloodline': bloodline,
    'certificates': certificates,
    'shippingSetupIds': shippingSetupIds,
    'preparationTime': preparationTime.toJson(),
    'visibility': visibility.name,
    'chatRoomId': chatRoomId,
  };

  factory ForSaleCreationPayload.fromJson(Map<String, Object?> json) {
    return ForSaleCreationPayload(
      title: json['title']! as String,
      description: json['description']! as String,
      price: (json['price']! as num).toDouble(),
      quantity: json['quantity']! as int,
      inventoryModel: ForSaleInventoryModel.fromWire(json['inventoryModel']),
      negotiationEnabled: json['negotiationEnabled']! as bool,
      varietyId: json['varietyId'] as String?,
      varietyCustom: json['varietyCustom'] as String?,
      sizeCm: (json['sizeCm']! as num).toDouble(),
      ageMonths: json['ageMonths'] as int?,
      gender: json['gender'] as String?,
      breeder: json['breeder'] as String?,
      bloodline: json['bloodline'] as String?,
      certificates: (json['certificates'] as List).cast<String>(),
      shippingSetupIds: (json['shippingSetupIds'] as List).cast<String>(),
      preparationTime: PreparationTime.fromJson(
        json['preparationTime']! as String,
      ),
      // Persisted intents created before visibility existed were always
      // Public (backend default), so an absent value must restore as Public.
      visibility: json['visibility'] == ForSaleVisibility.private.name
          ? ForSaleVisibility.private
          : ForSaleVisibility.public,
      chatRoomId: json['chatRoomId'] as String?,
    );
  }
}

class AuctionCreationPayload {
  const AuctionCreationPayload({
    required this.sellerId,
    this.sellerUsername,
    this.sellerAvatar,
    required this.title,
    required this.description,
    required this.koiDetails,
    required this.openingBid,
    required this.bidIncrement,
    this.buyNowPrice,
    required this.startMode,
    this.scheduledStartAt,
    required this.endAt,
    required this.preparationTime,
    required this.shippingSetupIds,
  });

  final String sellerId;
  final String? sellerUsername;
  final String? sellerAvatar;
  final String title;
  final String description;
  final KoiDetails koiDetails;
  final int openingBid;
  final int bidIncrement;
  final int? buyNowPrice;
  final String startMode;
  final DateTime? scheduledStartAt;
  final DateTime endAt;
  final PreparationTime preparationTime;
  final List<String> shippingSetupIds;

  Map<String, Object?> toJson() => {
    'sellerId': sellerId,
    'sellerUsername': sellerUsername,
    'sellerAvatar': sellerAvatar,
    'title': title,
    'description': description,
    'koi': {
      'variety': koiDetails.variety,
      'sizeInCm': koiDetails.sizeInCm,
      'ageInMonths': koiDetails.ageInMonths,
      'gender': koiDetails.gender,
      'certificates': koiDetails.certificates,
      'breeder': koiDetails.breeder,
      'bloodline': koiDetails.bloodline,
    },
    'openingBid': openingBid,
    'bidIncrement': bidIncrement,
    'buyNowPrice': buyNowPrice,
    'startMode': startMode,
    'scheduledStartAt': scheduledStartAt?.toUtc().toIso8601String(),
    'endAt': endAt.toUtc().toIso8601String(),
    'preparationTime': preparationTime.toJson(),
    'shippingSetupIds': shippingSetupIds,
  };

  factory AuctionCreationPayload.fromJson(Map<String, Object?> json) {
    final koi = json['koi']! as Map<String, Object?>;
    final scheduled = json['scheduledStartAt'] as String?;
    return AuctionCreationPayload(
      sellerId: json['sellerId']! as String,
      sellerUsername: json['sellerUsername'] as String?,
      sellerAvatar: json['sellerAvatar'] as String?,
      title: json['title']! as String,
      description: json['description']! as String,
      koiDetails: KoiDetails(
        variety: koi['variety']! as String,
        sizeInCm: (koi['sizeInCm'] as num?)?.toDouble(),
        ageInMonths: koi['ageInMonths'] as int?,
        gender: koi['gender']! as String,
        certificates: (koi['certificates'] as List).cast<String>(),
        breeder: koi['breeder'] as String?,
        bloodline: koi['bloodline'] as String?,
      ),
      openingBid: json['openingBid']! as int,
      bidIncrement: json['bidIncrement']! as int,
      buyNowPrice: json['buyNowPrice'] as int?,
      startMode: json['startMode']! as String,
      scheduledStartAt: scheduled == null ? null : DateTime.parse(scheduled),
      endAt: DateTime.parse(json['endAt']! as String).toUtc(),
      preparationTime: PreparationTime.fromJson(
        json['preparationTime']! as String,
      ),
      shippingSetupIds: (json['shippingSetupIds'] as List).cast<String>(),
    );
  }
}

/// One user creation intent. Identity for idempotency + retry.
class CreationIntent {
  CreationIntent({
    required this.id,
    required this.kind,
    required this.description,
    required this.media,
    required this.payload,
    required this.createdAt,
    this.phase = CreationPhase.uploading,
    this.failure,
    this.errorCode,
  });

  /// Stable intent identity. Doubles as the backend Idempotency-Key.
  final String id;
  final CreationKind kind;

  /// Short human label (title / caption preview) for the status card.
  final String description;
  final List<CreationMediaItem> media;
  final Object payload;
  final DateTime createdAt;

  /// Completes when the intent reaches succeeded OR failed. Awaited only by
  /// callers that need the created entity synchronously (chat attach mode);
  /// always completes WITHOUT an error so an unawaited completer can never
  /// surface an unhandled async exception. Check [phase] after awaiting.
  final Completer<void> done = Completer<void>();

  /// Backend id of the created entity, set on success only.
  String? createdEntityId;

  /// In-flight run token. Bumped by [CreationLifecycleNotifier.retry] and
  /// [CreationLifecycleNotifier.dismiss] so a stale in-flight run that
  /// resolves late cannot overwrite newer state (or resurrect a dismissed
  /// intent). Never persisted — after a process kill there is no concurrent
  /// run to race with.
  int _runToken = 0;

  CreationPhase phase;
  CreationFailure? failure;
  String? errorCode;

  int get uploadedCount => media.where((m) => m.uploaded).length;
  int get totalMedia => media.length;

  /// Retry re-runs the same intent: same id, same key, skip uploaded files.
  bool get canRetry => phase == CreationPhase.failed;

  /// Dismiss is allowed for ANY failed intent — including one whose media
  /// already reached S3. Dismiss removes only the LOCAL task record; it is
  /// not a server cancel. Uploaded-but-unused media is swept by the backend
  /// media-orphan reconciliation worker (positive abandonment authority:
  /// only EXPIRED, unreferenced staging rows are reclaimed), so removing the
  /// local record strands nothing the backend would keep waiting on.
  bool get canDismiss => phase == CreationPhase.failed;
}

class CreationLifecycleState {
  const CreationLifecycleState({this.intents = const []});

  final List<CreationIntent> intents;

  bool get isEmpty => intents.isEmpty;

  CreationLifecycleState copyWith({List<CreationIntent>? intents}) =>
      CreationLifecycleState(intents: intents ?? this.intents);
}

/// Root-scope creation manager. Not autoDispose by design — intents must not
/// die with any screen, and non-terminal intents are restored after app kill.
class CreationLifecycleNotifier extends Notifier<CreationLifecycleState> {
  final CreationIntentStore _store = CreationIntentStore();
  bool _restored = false;

  /// Test seam: override the staging root (defaults to app documents).
  @visibleForTesting
  String? debugStagingRoot;

  @override
  CreationLifecycleState build() {
    Future.microtask(_restorePendingIntents);
    return const CreationLifecycleState();
  }

  /// Registers an intent, STAGES the source files under an app-owned
  /// directory, persists the intent, and starts processing.
  ///
  /// Await this before navigating so staging (local disk copy) cannot be
  /// interrupted by the form being torn down.
  Future<CreationIntent> submit({
    required CreationKind kind,
    required String description,
    required List<File> files,
    required Object payload,
    bool Function(File file)? isVideo,
  }) async {
    final detectVideo = isVideo ?? MediaUploadOrchestrator.isVideoFile;
    final intentId = const Uuid().v4();
    if (kind == CreationKind.content &&
        payload is PostCreationPayload &&
        payload.content.trim().isEmpty &&
        files.isEmpty) {
      final intent = CreationIntent(
        id: intentId,
        kind: kind,
        description: description,
        media: const [],
        payload: payload,
        createdAt: DateTime.now(),
        phase: CreationPhase.failed,
        failure: CreationFailure.emptyContent,
      );
      state = state.copyWith(intents: [...state.intents, intent]);
      await _persist();
      return intent;
    }
    final staged = await _stageFiles(intentId, files);
    final intent = CreationIntent(
      id: intentId,
      kind: kind,
      description: description,
      media: [
        for (var i = 0; i < files.length; i++)
          CreationMediaItem(
            localPath: staged[i],
            isVideo: detectVideo(files[i]),
          ),
      ],
      payload: payload,
      createdAt: DateTime.now(),
    );
    state = state.copyWith(intents: [...state.intents, intent]);
    await _persist();
    unawaited(_process(intent));
    return intent;
  }

  /// Re-runs a failed intent under the SAME idempotency key. Files that
  /// already have a URL are skipped.
  ///
  /// Race guard: the intent bumps its run token so a stale in-flight run
  /// that resolves late cannot overwrite the retry's state.
  void retry(String intentId) {
    final intent = _find(intentId);
    if (intent == null || intent.phase != CreationPhase.failed) return;
    intent.failure = null;
    intent.errorCode = null;
    intent._runToken += 1;
    _notify();
    unawaited(_persist());
    unawaited(_process(intent, runToken: intent._runToken));
  }

  /// Removes a failed intent (any failed phase — with or without uploaded
  /// media). Active (uploading/creating) intents can NEVER be dismissed.
  ///
  /// Semantics, kept explicit so dismiss is never confused with a cancel:
  /// - removes only the LOCAL task record (in-memory state + persisted
  ///   store) and deletes the intent's staging directory;
  /// - makes NO claim about the server: a post may already exist under this
  ///   intent's idempotency key (e.g. a create whose response was lost), and
  ///   the user is told so at the call site before confirming;
  /// - does NOT cancel an in-flight run — the run-token guard makes a late
  ///   completion from a stale run a no-op instead of resurrecting the
  ///   dismissed intent (in particular, success can never re-add it).
  Future<void> dismiss(String intentId) async {
    final intent = _find(intentId);
    if (intent == null || !intent.canDismiss) return;
    // Invalidate any in-flight run for this intent: a late completion must
    // not resurrect the dismissed record (see _process runToken guard).
    intent._runToken += 1;
    state = state.copyWith(
      intents: state.intents.where((i) => i.id != intentId).toList(),
    );
    await _deleteStaging(intentId);
    await _persist();
  }

  // ── persistence / recovery ──

  Future<void> _restorePendingIntents() async {
    if (_restored) return;
    _restored = true;
    try {
      final records = await _store.loadAll();
      final restored = <CreationIntent>[];
      for (final map in records) {
        final intent = _intentFromJson(map);
        if (intent == null) continue;
        if (intent.phase == CreationPhase.succeeded) continue;
        // Terminal failures with uploaded media stay retryable after restart.
        // Reset phase so _process re-enters from the top (skips uploaded).
        if (intent.phase == CreationPhase.failed) {
          // Keep failed as failed — user decides retry from the card.
          restored.add(intent);
          continue;
        }
        intent.phase = CreationPhase.uploading;
        restored.add(intent);
      }
      if (restored.isEmpty) return;
      state = state.copyWith(intents: [...state.intents, ...restored]);
      for (final intent in restored) {
        if (intent.phase == CreationPhase.uploading) {
          unawaited(_process(intent));
        }
      }
    } catch (_) {
      // Recovery must never crash startup.
    }
  }

  Future<void> _persist() async {
    try {
      // Snapshot under a guard: a disposed container must not throw.
      final intents = state.intents;
      await _store.saveAll([
        for (final i in intents)
          if (i.phase != CreationPhase.succeeded) _intentToJson(i),
      ]);
    } catch (_) {
      // Best-effort durability; a failed write only loses recovery, never
      // the in-memory lifecycle.
    }
  }

  Map<String, Object?> _intentToJson(CreationIntent i) => {
    'id': i.id,
    'kind': i.kind.name,
    'description': i.description,
    'createdAt': i.createdAt.toIso8601String(),
    'phase': i.phase.name,
    'failure': i.failure?.name,
    'errorCode': i.errorCode,
    'createdEntityId': i.createdEntityId,
    'media': [for (final m in i.media) m.toJson()],
    'payload': _payloadToJson(i.payload),
  };

  Object? _payloadToJson(Object payload) => switch (payload) {
    PostCreationPayload p => p.toJson(),
    ForSaleCreationPayload p => p.toJson(),
    AuctionCreationPayload p => p.toJson(),
    _ => null,
  };

  CreationIntent? _intentFromJson(Map<String, Object?> map) {
    try {
      final kind = CreationKind.values.byName(map['kind']! as String);
      final payloadMap = map['payload'] as Map<String, Object?>;
      final payload = switch (kind) {
        CreationKind.content => PostCreationPayload.fromJson(payloadMap),
        CreationKind.forSale => ForSaleCreationPayload.fromJson(payloadMap),
        CreationKind.auction => AuctionCreationPayload.fromJson(payloadMap),
      };
      final intent = CreationIntent(
        id: map['id']! as String,
        kind: kind,
        description: map['description']! as String,
        media: [
          for (final m in (map['media'] as List))
            CreationMediaItem.fromJson(Map<String, Object?>.from(m as Map)),
        ],
        payload: payload,
        createdAt: DateTime.parse(map['createdAt']! as String),
        phase: CreationPhase.values.byName(map['phase']! as String),
        failure: creationFailureFromCode(map['failure'] as String?),
        errorCode: map['errorCode'] as String?,
      );
      intent.createdEntityId = map['createdEntityId'] as String?;
      return intent;
    } catch (_) {
      return null;
    }
  }

  /// Copies each source file into `documents/creation_staging/{intentId}/`
  /// so restart never depends on picker temp files. Missing sources keep
  /// their original path (upload will fail later with a clear error).
  Future<List<String>> _stageFiles(String intentId, List<File> files) async {
    final out = <String>[];
    Directory? dir;
    for (final f in files) {
      try {
        dir ??= await _stagingDir(intentId);
        final name =
            '${out.length}_${f.path.split(Platform.pathSeparator).last}';
        final target = '${dir.path}/$name';
        await f.copy(target);
        out.add(target);
      } catch (_) {
        out.add(f.path);
      }
    }
    return out;
  }

  Future<Directory> _stagingDir(String intentId) async {
    final root = debugStagingRoot;
    final base = root ?? (await getApplicationDocumentsDirectory()).path;
    final dir = Directory(
      '$base${Platform.pathSeparator}creation_staging${Platform.pathSeparator}$intentId',
    );
    return dir.create(recursive: true);
  }

  Future<void> _deleteStaging(String intentId) async {
    try {
      final dir = await _stagingDir(intentId);
      if (await dir.exists()) {
        await dir.delete(recursive: true);
      }
    } catch (_) {
      // Best-effort: leftover staging is swept with the OS temp cleanup.
    }
  }

  CreationIntent? _find(String id) {
    for (final i in state.intents) {
      if (i.id == id) return i;
    }
    return null;
  }

  void _notify() {
    try {
      state = state.copyWith(intents: [...state.intents]);
    } catch (_) {
      // Container disposed (process tearing down) — in-memory state is moot.
    }
  }

  /// Runs one attempt of [intent] (upload remainder, then create).
  ///
  /// [runToken] is the intent's token at launch (see [retry]/[dismiss]).
  /// Every terminal write below first checks that the token is still
  /// current AND that the intent is still registered; a stale run
  /// (superseded by retry, or orphaned by dismiss) drops its completion
  /// instead of overwriting newer state or resurrecting a dismissed record.
  Future<void> _process(CreationIntent intent, {int? runToken}) async {
    final container = ref.container;
    final token = runToken ?? intent._runToken;

    bool alive() =>
        identical(_find(intent.id), intent) && intent._runToken == token;

    Future<void> fail(CreationFailure failure, {String? code}) async {
      if (!alive()) return;
      intent.phase = CreationPhase.failed;
      intent.failure = failure;
      intent.errorCode = code;
      if (!intent.done.isCompleted) intent.done.complete();
      _notify();
      await _persist();
    }

    try {
      if (!alive()) return;
      intent.phase = CreationPhase.uploading;
      _notify();
      await _persist();

      final s3 = container.read(s3ServiceProvider);
      for (final item in intent.media) {
        if (item.uploaded) continue;
        final failure = await _uploadOne(
          s3,
          intent.kind,
          item,
          intentId: intent.id,
        );
        if (failure != null) {
          await fail(failure);
          return;
        }
        if (!alive()) return;
        // Persist each successful URL so a mid-upload kill resumes here.
        await _persist();
      }

      if (!alive()) return;
      intent.phase = CreationPhase.creating;
      _notify();
      await _persist();

      final result = await _createEntity(container, intent);
      if (!alive()) return;
      if (!result.ok) {
        // Staging expired: the backend reclaimed our uploaded objects.
        // Clear URLs so the next retry re-uploads under a fresh staging row.
        if (result.code == 'MEDIA_STAGING_EXPIRED') {
          for (final item in intent.media) {
            item.url = null;
            item.blurhash = null;
          }
        }
        await fail(
          result.failure ?? CreationFailure.unexpected,
          code: result.code,
        );
        return;
      }

      intent.phase = CreationPhase.succeeded;
      intent.createdEntityId = result.entityId;
      if (!intent.done.isCompleted) intent.done.complete();
      _notify();
      _invalidateDestination(container, intent.kind);
      // Success removes the record from the store (persist skips succeeded)
      // and frees the staged source files.
      await _persist();
      await _deleteStaging(intent.id);
      await Future<void>.delayed(const Duration(seconds: 5));
      if (!alive()) return;
      state = state.copyWith(
        intents: state.intents.where((i) => i.id != intent.id).toList(),
      );
    } catch (e) {
      await fail(CreationFailure.unexpected);
    }
  }

  /// Uploads one local file. Returns the typed failure, or null on success.
  ///
  /// Post images use [S3Service.uploadImageWithBlurhash] so the content
  /// create payload carries a blurhash. Commerce images use
  /// [S3Service.uploadImageWithMeta] so the blurhash lands in
  /// [BlurhashCacheService] for the typed `media[]` write path.
  Future<CreationFailure?> _uploadOne(
    S3Service s3,
    CreationKind kind,
    CreationMediaItem item, {
    required String intentId,
  }) async {
    final file = File(item.localPath);
    final config = kind == CreationKind.content
        ? MediaUploadConfig.forPost
        : MediaUploadConfig.forCommerce;

    if (item.isVideo) {
      final result = await s3.uploadVideoWithMeta(
        file,
        folder: config.videoFolder,
        creationIntentId: intentId,
      );
      if (result.isError || result.data == null) {
        return CreationFailure.uploadVideoFailed;
      }
      item.url = result.data!.url;
      return null;
    }

    if (kind == CreationKind.content) {
      final result = await s3.uploadImageWithBlurhash(
        file,
        folder: config.imageFolder,
        creationIntentId: intentId,
      );
      if (result.isError || result.data == null) {
        return CreationFailure.uploadPhotoFailed;
      }
      item.url = result.data!.originalUrl;
      item.blurhash = result.data!.blurhash;
      return null;
    }

    final result = await s3.uploadImageWithMeta(
      file,
      folder: config.imageFolder,
      creationIntentId: intentId,
    );
    if (result.isError || result.data == null) {
      return CreationFailure.uploadPhotoFailed;
    }
    item.url = result.data!.url;
    return null;
  }

  Future<_CreateOutcome> _createEntity(
    ProviderContainer container,
    CreationIntent intent,
  ) async {
    switch (intent.kind) {
      case CreationKind.content:
        return _createPost(container, intent);
      case CreationKind.forSale:
        return _createForSale(container, intent);
      case CreationKind.auction:
        return _createAuction(container, intent);
    }
  }

  Future<_CreateOutcome> _createPost(
    ProviderContainer container,
    CreationIntent intent,
  ) async {
    final payload = intent.payload as PostCreationPayload;
    final visibility = switch (payload.visibility) {
      'Public' => PostVisibility.public,
      'Followers' => PostVisibility.followersOnly,
      _ => PostVisibility.private,
    };

    final media = <MediaEntity>[
      for (final item in intent.media)
        MediaEntity(
          id: DateTime.now().millisecondsSinceEpoch.toString(),
          originalUrl: item.url!,
          type: item.isVideo ? MediaType.video : MediaType.image,
          blurhash: item.blurhash,
          createdAt: DateTime.now(),
        ),
    ];

    final repo = container.read(postRepositoryProvider);
    final result = await repo.createPost(
      authorId: payload.authorId,
      authorUsername: payload.authorUsername,
      authorAvatarUrl: payload.authorAvatarUrl,
      post: payload.content.trim(),
      media: media,
      tags: payload.hashtags,
      mentions: payload.mentions,
      taggedUserIds: payload.taggedUserIds,
      settings: PostSettings(visibility: visibility),
      // The picked place is carried WHOLE: its label is the display authority
      // (the author's own text), and its pin survives to the wire so another
      // user can open it. Never collapsed to a single text field.
      location: payload.location != null
          ? PostLocationInfo(
              label: payload.location!.address.trim().isEmpty
                  ? null
                  : payload.location!.address,
              mapLocation: payload.location!.hasCoordinates
                  ? MapLocation(
                      label: payload.location!.address,
                      latitude: payload.location!.latitude!,
                      longitude: payload.location!.longitude!,
                    )
                  : null,
            )
          : null,
      idempotencyKey: intent.id,
    );
    if (result.isSuccess) {
      return _CreateOutcome.ok(result.data?.id);
    }
    // Forward the machine-readable code: the caller branches on it
    // (MEDIA_STAGING_EXPIRED clears uploaded URLs so retry re-uploads;
    // CREATE_OUTCOME_UNKNOWN keeps the copy honest about an unknown server
    // outcome). forSale/auction already forward theirs — post must too.
    return _CreateOutcome.fail(
      CreationFailure.createPostFailed,
      code: result.errorCode,
    );
  }

  Future<_CreateOutcome> _createForSale(
    ProviderContainer container,
    CreationIntent intent,
  ) async {
    final payload = intent.payload as ForSaleCreationPayload;
    final request = CreateForSaleRequest(
      title: payload.title,
      description: payload.description,
      price: payload.price,
      quantity: payload.quantity,
      inventoryModel: payload.inventoryModel,
      negotiationEnabled: payload.negotiationEnabled,
      mediaUrls: [for (final m in intent.media) m.url!],
      varietyId: payload.varietyId,
      varietyCustom: payload.varietyCustom,
      sizeCm: payload.sizeCm,
      ageMonths: payload.ageMonths,
      gender: payload.gender,
      breeder: payload.breeder,
      bloodline: payload.bloodline,
      certificates: payload.certificates,
      shippingSetupIds: payload.shippingSetupIds,
      preparationTime: payload.preparationTime,
      visibility: payload.visibility,
      chatRoomId: payload.chatRoomId,
    );

    final repo = container.read(forSaleRepositoryProvider);
    final result = await repo.createForSale(request, idempotencyKey: intent.id);
    if (result.isSuccess) {
      return _CreateOutcome.ok(result.data?.forSaleId);
    }
    return _CreateOutcome.fail(
      CreationFailure.createForSaleFailed,
      code: result.errorCode,
    );
  }

  Future<_CreateOutcome> _createAuction(
    ProviderContainer container,
    CreationIntent intent,
  ) async {
    final payload = intent.payload as AuctionCreationPayload;
    final urls = [for (final m in intent.media) m.url!];

    final repo = container.read(auctionRepositoryProvider);
    final result = await repo.createAuction(
      sellerId: payload.sellerId,
      sellerUsername: payload.sellerUsername,
      sellerAvatar: payload.sellerAvatar,
      title: payload.title,
      description: payload.description,
      mediaUrls: urls,
      koiDetails: payload.koiDetails,
      openingBid: payload.openingBid,
      bidIncrement: payload.bidIncrement,
      buyNowPrice: payload.buyNowPrice,
      startMode: payload.startMode,
      scheduledStartAt: payload.scheduledStartAt,
      endAt: payload.endAt,
      preparationTime: payload.preparationTime,
      shippingSetupIds: payload.shippingSetupIds,
      idempotencyKey: intent.id,
    );
    if (result.isError) {
      return _CreateOutcome.fail(
        CreationFailure.createAuctionFailed,
        code: result.errorCode,
      );
    }
    return _CreateOutcome.ok(result.data?.id);
  }

  void _invalidateDestination(ProviderContainer container, CreationKind kind) {
    _refreshDestination(container, kind);
    // The display derivative (video poster / image medium) is produced
    // asynchronously AFTER the create response, so the first post-create list
    // fetch can legitimately have no thumbnail yet. One or two follow-up
    // refreshes make the media appear in place — no navigation, no per-widget
    // retry loop. The backend readiness worker flips the row within seconds.
    for (final delay in const [Duration(seconds: 6), Duration(seconds: 16)]) {
      Future<void>.delayed(delay, () {
        if (!ref.mounted) return;
        _refreshDestination(container, kind);
      });
    }
  }

  void _refreshDestination(ProviderContainer container, CreationKind kind) {
    try {
      switch (kind) {
        case CreationKind.content:
          container.invalidate(feedProvider);
        case CreationKind.forSale:
          container.invalidate(forSalesProvider);
          container.invalidate(marketplaceForSalePageProvider);
        case CreationKind.auction:
          container.invalidate(marketplaceAuctionsProvider);
          container.invalidate(marketplaceAuctionPageProvider);
          container.invalidate(sellerAuctionsPagerProvider);
      }
    } catch (_) {
      // Invalidation is best-effort: a disposed family instance is a no-op.
    }
  }
}

class _CreateOutcome {
  const _CreateOutcome.ok([this.entityId])
    : ok = true,
      failure = null,
      code = null;
  const _CreateOutcome.fail(this.failure, {this.code})
    : ok = false,
      entityId = null;

  final bool ok;
  final CreationFailure? failure;
  final String? code;
  final String? entityId;
}

/// ROOT provider — never autoDispose. Intents live with the container.
final creationLifecycleProvider =
    NotifierProvider<CreationLifecycleNotifier, CreationLifecycleState>(
      CreationLifecycleNotifier.new,
    );
