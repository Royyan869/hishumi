import 'package:equatable/equatable.dart';

/// Canonical Resolution Case — the ONLY buyer problem intake.
class ResolutionCase extends Equatable {
  final String id;
  final String orderId;
  final String status;
  final String settlementStatus;
  final String reasonCode;
  final String? description;
  final List<String> evidenceUrls;
  final double requestedAmount;
  final double? approvedAmount;
  final DateTime? sellerResponseDeadline;
  final String? sellerDecision;
  final String? sellerNotes;
  final List<String> sellerEvidenceUrls;
  final String? adminDecision;
  final double? adminDecisionAmount;
  final String? adminNotes;
  final DateTime openedAt;
  final DateTime? decidedAt;
  final DateTime? closedAt;

  const ResolutionCase({
    required this.id,
    required this.orderId,
    required this.status,
    required this.settlementStatus,
    required this.reasonCode,
    this.description,
    this.evidenceUrls = const [],
    required this.requestedAmount,
    this.approvedAmount,
    this.sellerResponseDeadline,
    this.sellerDecision,
    this.sellerNotes,
    this.sellerEvidenceUrls = const [],
    this.adminDecision,
    this.adminDecisionAmount,
    this.adminNotes,
    required this.openedAt,
    this.decidedAt,
    this.closedAt,
  });

  bool get isAwaitingSeller => status == 'awaiting_seller';
  bool get isAdminReview => status == 'admin_review';
  bool get isDecisionFinal =>
      status == 'resolved_refund' ||
      status == 'resolved_product_refund' ||
      status == 'resolved_release';
  bool get isClosed => closedAt != null;

  @override
  List<Object?> get props => [
        id, orderId, status, settlementStatus, reasonCode, description,
        evidenceUrls, requestedAmount, approvedAmount, sellerResponseDeadline,
        sellerDecision, sellerNotes, sellerEvidenceUrls, adminDecision,
        adminDecisionAmount, adminNotes, openedAt, decidedAt, closedAt,
      ];
}
