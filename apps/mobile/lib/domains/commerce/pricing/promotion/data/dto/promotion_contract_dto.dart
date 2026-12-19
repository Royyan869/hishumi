library;

import 'package:hishumi/core/common/types/payment_types.dart';

/// Promotion Contract DTO â€” canonical authority promotion_contracts
/// Maps GET /api/v1/promotions/contracts and POST /api/v1/promotions/contracts
/// Uses budget, CPM, duration, geography, queue â€” NOT package/ownership.

class PromotionContractDto {
  final String id;
  final String sellerId;
  final String kind; // internal|external
  // Canonical lifecycle vocabulary: pending_review | rejected | prepared |
  // active | paused | finalizing | finalized (promotion_contract_status_enum).
  final String status;
  final int budgetRupiah;
  final int cpmRupiah;
  final int durationDays;
  final int creditAppliedRupiah;
  final int amountDueRupiah;
  final String fundingExpiresAt;
  final String? plannedStart;
  final String? plannedFinish;
  final String allocationAccountId;
  final String? finalizedAt;
  // Start of the CURRENT pause. Non-null only while paused.
  final String? pausedAt;
  // Why the campaign most recently entered paused (SELLER_REQUESTED /
  // TARGET_INELIGIBLE). Null on historical paused rows with no recorded cause.
  // Distinct from terminalReason; never used as a terminal fallback.
  final String? pauseReason;
  // Truthful cause of finalization; null while non-terminal and on historical
  // rows finalized before the reason existed. Never rendered raw to sellers.
  final String? terminalReason;
  // Optional campaign placement binding (closed V1 placement set).
  final String? placement;
  // Review lifecycle decision metadata (backend ContractResponse §review).
  // submitted_at is always present; the rest are null until the Admin review
  // decision they describe has happened. review_reason is non-null only on a
  // rejected campaign and is seller-visible; it is never invented locally.
  final String submittedAt;
  final String? approvedAt;
  final String? rejectedAt;
  final String? reviewedAt;
  final String? reviewReason;
  final String? approvalSource;
  // Backend-owned seller capabilities (backend ContractResponse derived
  // flags). Missing keys mean no permission. The UI must never substitute a
  // local status rule for these flags.
  final bool canPay;
  final bool canCancel;
  final String createdAt;
  final String updatedAt;
  final List<String>
  cityIds; // promotion_contract_geographies city_id set; empty = explicit Seluruh Indonesia
  final PromotionCreativeDto? creative;

  PromotionContractDto({
    required this.id,
    required this.sellerId,
    required this.kind,
    required this.status,
    required this.budgetRupiah,
    required this.cpmRupiah,
    required this.durationDays,
    required this.creditAppliedRupiah,
    required this.amountDueRupiah,
    required this.fundingExpiresAt,
    this.plannedStart,
    this.plannedFinish,
    required this.allocationAccountId,
    this.finalizedAt,
    this.pausedAt,
    this.pauseReason,
    this.terminalReason,
    this.placement,
    required this.submittedAt,
    this.approvedAt,
    this.rejectedAt,
    this.reviewedAt,
    this.reviewReason,
    this.approvalSource,
    required this.canPay,
    required this.canCancel,
    required this.createdAt,
    required this.updatedAt,
    required this.cityIds,
    this.creative,
  });

  factory PromotionContractDto.fromJson(Map<String, dynamic> json) {
    return PromotionContractDto(
      id: json['id'] as String,
      sellerId: json['seller_id'] as String,
      kind: json['kind'] as String,
      status: json['status'] as String,
      budgetRupiah: (json['budget_rupiah'] as num?)?.toInt() ?? 0,
      cpmRupiah: (json['cpm_rupiah'] as num?)?.toInt() ?? 0,
      durationDays: (json['duration_days'] as num?)?.toInt() ?? 0,
      creditAppliedRupiah:
          (json['credit_applied_rupiah'] as num?)?.toInt() ?? 0,
      amountDueRupiah: (json['amount_due_rupiah'] as num?)?.toInt() ?? 0,
      fundingExpiresAt: json['funding_expires_at'] as String? ?? '',
      plannedStart: json['planned_start'] as String?,
      plannedFinish: json['planned_finish'] as String?,
      allocationAccountId: json['allocation_account_id'] as String? ?? '',
      finalizedAt: json['finalized_at'] as String?,
      pausedAt: json['paused_at'] as String?,
      pauseReason: json['pause_reason'] as String?,
      terminalReason: json['terminal_reason'] as String?,
      placement: json['placement'] as String?,
      submittedAt: json['submitted_at'] as String? ?? '',
      approvedAt: json['approved_at'] as String?,
      rejectedAt: json['rejected_at'] as String?,
      reviewedAt: json['reviewed_at'] as String?,
      reviewReason: json['review_reason'] as String?,
      approvalSource: json['approval_source'] as String?,
      // Non-nullable backend bools; an absent key is never permission.
      canPay: json['can_pay'] as bool? ?? false,
      canCancel: json['can_cancel'] as bool? ?? false,
      createdAt: json['created_at'] as String? ?? '',
      updatedAt: json['updated_at'] as String? ?? '',
      cityIds: (json['city_ids'] as List<dynamic>? ?? [])
          .map((e) => e as String)
          .toList(),
      creative: json['creative'] is Map<String, dynamic>
          ? PromotionCreativeDto.fromJson(json['creative'] as Map<String, dynamic>)
          : null,
    );
  }

  bool get isPendingReview => status == 'pending_review';
  bool get isRejected => status == 'rejected';
  bool get isPrepared => status == 'prepared';
  bool get isActive => status == 'active';
  bool get isPaused => status == 'paused';
  bool get isFinalizing => status == 'finalizing';
  bool get isFinalized => status == 'finalized';
  bool get isInternal => kind == 'internal';
  bool get isExternal => kind == 'external';

  /// Delivery became possible for this campaign: the backend persisted a
  /// planned delivery window, which only happens on approval-driven
  /// activation. Pre-approval campaigns (pending_review, rejected) and
  /// never-activated `prepared` campaigns have a null window. This is the
  /// backend-provided delivery fact behind analytics relevance — never a
  /// payment state and never status text alone.
  bool get hasDeliveryWindow => plannedStart != null && plannedFinish != null;

  /// Pause is legal only from `active` (backend `Status.CanPause`).
  bool get canPause => isActive;

  /// Resume is legal only from `paused` (backend `Status.CanResume`).
  /// The backend still re-validates delivery preconditions and may refuse.
  bool get canResume => isPaused;

  /// Stop is legal from any non-terminal, non-finalizing state.
  bool get canStop => isPrepared || isActive || isPaused;
}

class PromotionContractListDto {
  final List<PromotionContractDto> contracts;
  final int count;

  PromotionContractListDto({required this.contracts, required this.count});

  factory PromotionContractListDto.fromJson(Map<String, dynamic> json) {
    final list = (json['contracts'] as List<dynamic>? ?? [])
        .map((e) => PromotionContractDto.fromJson(e as Map<String, dynamic>))
        .toList();
    return PromotionContractListDto(
      contracts: list,
      count: json['count'] as int? ?? list.length,
    );
  }
}

/// One entry of the promotion product queue in the canonical backend shape.
///
/// WIRE AUTHORITY: the create/preview-funding request `targets[]` array, each
/// entry carrying `target_type` (for_sale / auction / external_ad) and
/// `target_id` (uuid string). The backend owns every queue rule
/// (minimum 1, maximum 10, duplicates, kind match, ownership, eligibility).
/// This is transport only â€” never a mobile business authority.
/// Campaign-owned External creative media association.
class PromotionCreativeMediaDto {
  final String mediaType;
  final String storageKey;
  final String url;
  final String? thumbnailUrl;
  final int sortOrder;

  const PromotionCreativeMediaDto({
    required this.mediaType,
    required this.storageKey,
    required this.url,
    this.thumbnailUrl,
    required this.sortOrder,
  });

  factory PromotionCreativeMediaDto.fromJson(Map<String, dynamic> json) {
    return PromotionCreativeMediaDto(
      mediaType: json['media_type'] as String? ?? '',
      storageKey: json['storage_key'] as String? ?? '',
      url: json['url'] as String? ?? '',
      thumbnailUrl: json['thumbnail_url'] as String?,
      sortOrder: (json['sort_order'] as num?)?.toInt() ?? 0,
    );
  }
}

/// Campaign-owned External creative (one per campaign).
class PromotionCreativeDto {
  final String id;
  final String objectName;
  final String headline;
  final String? description;
  final String ctaType;
  final String destinationUrl;
  final String normalizedDestinationUrl;
  final String status;
  final String? invalidReason;
  final List<PromotionCreativeMediaDto> media;

  const PromotionCreativeDto({
    required this.id,
    required this.objectName,
    required this.headline,
    this.description,
    required this.ctaType,
    required this.destinationUrl,
    required this.normalizedDestinationUrl,
    required this.status,
    this.invalidReason,
    required this.media,
  });

  factory PromotionCreativeDto.fromJson(Map<String, dynamic> json) {
    return PromotionCreativeDto(
      id: json['id'] as String? ?? '',
      objectName: json['object_name'] as String? ?? '',
      headline: json['headline'] as String? ?? '',
      description: json['description'] as String?,
      ctaType: json['cta_type'] as String? ?? '',
      destinationUrl: json['destination_url'] as String? ?? '',
      normalizedDestinationUrl: json['normalized_destination_url'] as String? ?? '',
      status: json['status'] as String? ?? 'active',
      invalidReason: json['invalid_reason'] as String?,
      media: (json['media'] as List<dynamic>? ?? [])
          .whereType<Map<String, dynamic>>()
          .map(PromotionCreativeDto.fromJsonMedia)
          .toList(),
    );
  }

  static PromotionCreativeMediaDto fromJsonMedia(Map<String, dynamic> json) =>
      PromotionCreativeMediaDto.fromJson(json);

  bool get isActive => status == 'active';
  bool get isLegacyCta => ctaType == 'LEGACY_UNSPECIFIED';
}

/// One ordered uploaded creative object supplied at submission.
class PromotionCreativeMediaInputDto {
  final String storageKey;
  const PromotionCreativeMediaInputDto({required this.storageKey});
  Map<String, dynamic> toJson() => {'storage_key': storageKey};
}

/// External creative submitted with the campaign.
class PromotionCreativeInputDto {
  final String objectName;
  final String headline;
  final String? description;
  final String ctaType;
  final String destinationUrl;
  final List<PromotionCreativeMediaInputDto> media;

  const PromotionCreativeInputDto({
    required this.objectName,
    required this.headline,
    this.description,
    required this.ctaType,
    required this.destinationUrl,
    required this.media,
  });

  Map<String, dynamic> toJson() => {
    'object_name': objectName,
    'headline': headline,
    if (description != null) 'description': description,
    'cta_type': ctaType,
    'destination_url': destinationUrl,
    'media': media.map((m) => m.toJson()).toList(),
  };
}

/// Public CTA vocabulary accepted from clients.
const List<String> promotionSelectableCtas = <String>[
  'LEARN_MORE',
  'VISIT_WEBSITE',
  'SHOP_NOW',
  'REGISTER',
];

class PromotionTargetDto {
  final String targetType;
  final String targetId;

  const PromotionTargetDto({required this.targetType, required this.targetId});

  Map<String, dynamic> toJson() => {
    'target_type': targetType,
    'target_id': targetId,
  };
}

/// One persisted queue entry returned by
/// GET /promotions/contracts/:id/targets.
///
/// WIRE AUTHORITY: the backend returns the promotion_contract_targets rows as
/// the Go contract entity, which carries no json tags â€” the wire keys are the
/// Go field names (ID, ContractID, TargetType, TargetID, Position, AddedAt).
/// This is a read projection only; the backend owns the queue.
class PromotionContractTargetDto {
  final String id;
  final String contractId;
  final String targetType; // for_sale | auction | external_ad
  final String targetId;
  final int position;
  final String addedAt;

  const PromotionContractTargetDto({
    required this.id,
    required this.contractId,
    required this.targetType,
    required this.targetId,
    required this.position,
    required this.addedAt,
  });

  factory PromotionContractTargetDto.fromJson(Map<String, dynamic> json) {
    return PromotionContractTargetDto(
      id: json['ID'] as String,
      contractId: json['ContractID'] as String,
      targetType: json['TargetType'] as String,
      targetId: json['TargetID'] as String,
      position: (json['Position'] as num?)?.toInt() ?? 0,
      addedAt: json['AddedAt'] as String? ?? '',
    );
  }
}

/// Canonical persisted queue for one promotion contract.
class PromotionTargetListDto {
  final List<PromotionContractTargetDto> targets;
  final int count;

  const PromotionTargetListDto({required this.targets, required this.count});

  factory PromotionTargetListDto.fromJson(Map<String, dynamic> json) {
    final list = (json['targets'] as List<dynamic>? ?? [])
        .map(
          (e) => PromotionContractTargetDto.fromJson(e as Map<String, dynamic>),
        )
        .toList();
    return PromotionTargetListDto(
      targets: list,
      count: json['count'] as int? ?? list.length,
    );
  }
}

class CreatePromotionContractRequestDto {
  final String kind;
  final int budgetRupiah;
  final int durationDays;
  final List<String> cityIds;
  // Explicit `Seluruh Indonesia` selection. Never inferred from an empty
  // city_ids array (canonical Â§8.4).
  final bool nationwide;
  final List<PromotionTargetDto> targets;
  final PromotionCreativeInputDto? creative;
  final String? placement;

  CreatePromotionContractRequestDto({
    required this.kind,
    required this.budgetRupiah,
    required this.durationDays,
    required this.cityIds,
    required this.nationwide,
    required this.targets,
    this.creative,
    this.placement,
  });

  Map<String, dynamic> toJson() => {
    'kind': kind,
    'budget_rupiah': budgetRupiah,
    'duration_days': durationDays,
    'city_ids': cityIds,
    'nationwide': nationwide,
    if (targets.isNotEmpty) 'targets': targets.map((t) => t.toJson()).toList(),
    if (creative != null) 'creative': creative!.toJson(),
    if (placement != null && placement!.isNotEmpty) 'placement': placement,
  };
}

/// Kredit Promosi balance (read-only ledger projection).
class PromotionCreditDto {
  final int balance;

  const PromotionCreditDto({required this.balance});

  factory PromotionCreditDto.fromJson(Map<String, dynamic> json) {
    return PromotionCreditDto(balance: (json['balance'] as num?)?.toInt() ?? 0);
  }
}

/// Server-authoritative funding preview before creating a contract.
class PromotionFundingPreviewDto {
  final int requiredCost;
  final int availableFunding;
  final int creditApplied;
  final int shortage;
  final bool paymentRequired;
  final int estimatedImpressions;

  const PromotionFundingPreviewDto({
    required this.requiredCost,
    required this.availableFunding,
    required this.creditApplied,
    required this.shortage,
    required this.paymentRequired,
    required this.estimatedImpressions,
  });

  factory PromotionFundingPreviewDto.fromJson(Map<String, dynamic> json) {
    return PromotionFundingPreviewDto(
      requiredCost: (json['required_cost'] as num?)?.toInt() ?? 0,
      availableFunding: (json['available_funding'] as num?)?.toInt() ?? 0,
      creditApplied: (json['credit_applied'] as num?)?.toInt() ?? 0,
      shortage: (json['shortage'] as num?)?.toInt() ?? 0,
      paymentRequired: json['payment_required'] as bool? ?? false,
      estimatedImpressions:
          (json['estimated_impressions'] as num?)?.toInt() ?? 0,
    );
  }
}

/// One funding billing obligation returned by GET /promotions/contracts/:id/funding.
class PromotionFundingBillingDto {
  final String id;
  final String status;
  final int grossAmount;

  const PromotionFundingBillingDto({
    required this.id,
    required this.status,
    required this.grossAmount,
  });

  factory PromotionFundingBillingDto.fromJson(Map<String, dynamic> json) {
    return PromotionFundingBillingDto(
      id: json['id'] as String? ?? '',
      status: json['status'] as String? ?? '',
      grossAmount: (json['gross_amount'] as num?)?.toInt() ?? 0,
    );
  }
}

/// One selectable payment method for a funding billing obligation.
class PromotionFundingMethodDto {
  final String methodCode;
  final String displayName;
  final int serviceFeeAmount;
  final int grossAmount;
  final PaymentFeeDisclosure? feeDisclosure;

  const PromotionFundingMethodDto({
    required this.methodCode,
    required this.displayName,
    required this.serviceFeeAmount,
    required this.grossAmount,
    this.feeDisclosure,
  });

  factory PromotionFundingMethodDto.fromJson(Map<String, dynamic> json) {
    return PromotionFundingMethodDto(
      methodCode: json['method_code'] as String? ?? '',
      displayName: json['display_name'] as String? ?? '',
      serviceFeeAmount: (json['service_fee_amount'] as num?)?.toInt() ?? 0,
      grossAmount: (json['gross_amount'] as num?)?.toInt() ?? 0,
      feeDisclosure: PaymentFeeDisclosure.fromJson(json['fee_disclosure']),
    );
  }
}

/// Funding disclosure for one contract: immutable amount due, billing id,
/// deadline, and enabled methods with backend-computed fees.
class PromotionFundingDto {
  final String contractId;
  final String status;
  final int creditAppliedRupiah;
  final int amountDueRupiah;
  final String fundingExpiresAt;
  final PromotionFundingBillingDto? billing;
  final List<PromotionFundingMethodDto> methods;

  const PromotionFundingDto({
    required this.contractId,
    required this.status,
    required this.creditAppliedRupiah,
    required this.amountDueRupiah,
    required this.fundingExpiresAt,
    this.billing,
    required this.methods,
  });

  factory PromotionFundingDto.fromJson(Map<String, dynamic> json) {
    final billingJson = json['billing'] as Map<String, dynamic>?;
    return PromotionFundingDto(
      contractId: json['contract_id'] as String? ?? '',
      status: json['status'] as String? ?? '',
      creditAppliedRupiah:
          (json['credit_applied_rupiah'] as num?)?.toInt() ?? 0,
      amountDueRupiah: (json['amount_due_rupiah'] as num?)?.toInt() ?? 0,
      fundingExpiresAt: json['funding_expires_at'] as String? ?? '',
      billing: billingJson == null
          ? null
          : PromotionFundingBillingDto.fromJson(billingJson),
      methods: (json['methods'] as List<dynamic>? ?? const [])
          .map(
            (e) =>
                PromotionFundingMethodDto.fromJson(e as Map<String, dynamic>),
          )
          .toList(),
    );
  }
}

/// Billing payment initiation result from POST /payments/billing.
class PromotionBillingPaymentDto {
  final String paymentId;
  final String paymentUrl;
  final int grossAmount;
  final String expiredAt;

  const PromotionBillingPaymentDto({
    required this.paymentId,
    required this.paymentUrl,
    required this.grossAmount,
    required this.expiredAt,
  });

  factory PromotionBillingPaymentDto.fromJson(Map<String, dynamic> json) {
    return PromotionBillingPaymentDto(
      paymentId: json['payment_id'] as String? ?? '',
      paymentUrl: json['payment_url'] as String? ?? '',
      grossAmount: (json['gross_amount'] as num?)?.toInt() ?? 0,
      expiredAt: json['expired_at'] as String? ?? '',
    );
  }
}
