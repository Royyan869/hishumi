import 'package:equatable/equatable.dart';

/// Bank Account Status — mirrors backend bank_account_status_enum.
enum BankAccountStatus {
  /// Newly added; admin review required before withdrawal.
  pendingReview,

  /// Admin approved; eligible for withdrawal when selected as default.
  approved,

  /// Admin rejected; never eligible for withdrawal.
  rejected,

  /// Soft-deleted by the seller.
  deleted,
}

extension BankAccountStatusExtension on BankAccountStatus {
  String get toApiString {
    switch (this) {
      case BankAccountStatus.pendingReview:
        return 'pending_review';
      case BankAccountStatus.approved:
        return 'approved';
      case BankAccountStatus.rejected:
        return 'rejected';
      case BankAccountStatus.deleted:
        return 'deleted';
    }
  }

  /// Parses the canonical backend `status` field.
  ///
  /// The wire contract sends one of the four canonical status strings and
  /// never null/empty. Contract drift is surfaced as [FormatException] at the
  /// DTO boundary instead of being disguised as a valid business status.
  static BankAccountStatus parse(String? raw) {
    if (raw == null || raw.trim().isEmpty) {
      throw FormatException('BankAccountStatus is missing or empty', raw);
    }
    switch (raw) {
      case 'pending_review':
        return BankAccountStatus.pendingReview;
      case 'approved':
        return BankAccountStatus.approved;
      case 'rejected':
        return BankAccountStatus.rejected;
      case 'deleted':
        return BankAccountStatus.deleted;
      default:
        throw FormatException('Unknown BankAccountStatus: $raw', raw);
    }
  }
}

/// Bank Account Entity for seller payout information.
///
/// Wire shape (backend snake_case JSON):
///   id, bank_name, bank_code, account_number, account_holder_name,
///   is_default, status, can_set_primary, created_at, updated_at
///
/// This is not wallet balance; it stores payout destination data and its
/// backend-owned review state. `can_set_primary` is the backend authority for
/// whether the authenticated actor may set this account as primary.
class BankAccountEntity extends Equatable {
  final String id;
  final String bankName;
  final String bankCode;
  final String accountNumber;
  final String accountHolderName;
  final bool isDefault;
  final BankAccountStatus status;
  final bool canSetPrimary;
  final DateTime createdAt;
  final DateTime updatedAt;

  const BankAccountEntity({
    required this.id,
    required this.bankName,
    required this.bankCode,
    required this.accountNumber,
    required this.accountHolderName,
    required this.isDefault,
    required this.status,
    required this.canSetPrimary,
    required this.createdAt,
    required this.updatedAt,
  });

  factory BankAccountEntity.fromMap(Map<String, dynamic> map) {
    return BankAccountEntity(
      id: map['id'] as String? ?? '',
      bankName: map['bank_name'] as String? ?? '',
      bankCode: map['bank_code'] as String? ?? '',
      accountNumber: map['account_number'] as String? ?? '',
      accountHolderName: map['account_holder_name'] as String? ?? '',
      isDefault: map['is_default'] as bool? ?? false,
      status: BankAccountStatusExtension.parse(map['status'] as String?),
      canSetPrimary: map['can_set_primary'] as bool? ?? false,
      createdAt: DateTime.parse(map['created_at'] as String),
      updatedAt: DateTime.parse(map['updated_at'] as String),
    );
  }

  /// toMap is used for the POST /api/v1/bank-accounts request body.
  Map<String, dynamic> toMap() {
    return {
      'bank_name': bankName,
      'bank_code': bankCode,
      'account_number': accountNumber,
      'account_holder_name': accountHolderName,
      'is_default': isDefault,
    };
  }

  @override
  List<Object?> get props => [
    id,
    bankName,
    bankCode,
    accountNumber,
    accountHolderName,
    isDefault,
    status,
    canSetPrimary,
    createdAt,
    updatedAt,
  ];
}

/// Bank Info for dropdown selection (local-only, not serialized).
class BankInfo {
  final String code;
  final String name;
  final String icon;

  const BankInfo({required this.code, required this.name, required this.icon});
}
