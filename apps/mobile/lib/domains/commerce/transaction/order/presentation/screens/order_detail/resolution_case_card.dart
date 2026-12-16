import 'package:flutter/material.dart';

import 'package:hishumi/core/core.dart' as core;
import 'package:hishumi/core/src/theme/app_theme.dart';
import 'package:hishumi/domains/commerce/transaction/order/domain/entities/resolution_case.dart';

String resolutionStatusLabel(String status) {
  switch (status) {
    case 'awaiting_seller':
      return 'Menunggu respons seller';
    case 'admin_review':
      return 'Pemeriksaan admin';
    case 'resolved_refund':
      return 'Diputuskan: refund penuh';
    case 'resolved_product_refund':
      return 'Diputuskan: refund harga produk';
    case 'resolved_release':
      return 'Diputuskan: dana ke seller';
    default:
      return status;
  }
}

String resolutionSettlementLabel(String status) {
  switch (status) {
    case 'pending':
      return 'Menunggu eksekusi gateway';
    case 'succeeded':
      return 'Selesai';
    case 'failed':
      return 'Eksekusi gagal — admin akan menindaklanjuti';
    default:
      return '';
  }
}

String resolutionReasonLabel(String code) {
  switch (code) {
    case 'item_not_received':
      return 'Barang tidak diterima';
    case 'item_not_as_described':
      return 'Barang tidak sesuai deskripsi';
    case 'item_damaged':
      return 'Barang rusak';
    case 'defective_item':
      return 'Barang cacat';
    case 'wrong_item':
      return 'Barang salah';
    case 'incomplete_item':
      return 'Barang tidak lengkap';
    case 'delivery_delay':
      return 'Pengiriman terlambat';
    default:
      return 'Lainnya';
  }
}

class ResolutionCaseCard extends StatelessWidget {
  final ResolutionCase resolutionCase;
  const ResolutionCaseCard({super.key, required this.resolutionCase});

  @override
  Widget build(BuildContext context) {
    final colorScheme = Theme.of(context).colorScheme;
    final active = !resolutionCase.isClosed;
    return Container(
      margin: const EdgeInsets.only(bottom: core.AppMetrics.p16),
      padding: const EdgeInsets.all(core.AppMetrics.p16),
      decoration: BoxDecoration(
        color: colorScheme.surface,
        borderRadius: BorderRadius.circular(core.AppShape.r12),
        border: Border.all(
          color: (active ? colorScheme.primary : colorScheme.outlineVariant)
              .withValues(alpha: active ? 0.5 : 1),
        ),
      ),
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          Row(
            children: [
              Icon(Icons.support_agent,
                  size: AppIconSize.action, color: colorScheme.primary),
              const SizedBox(width: 8),
              Expanded(
                child: Text(
                  'Kasus Pesanan',
                  style: context.typeRoles.titleCompact
                      .copyWith(fontWeight: FontWeight.w600),
                ),
              ),
              Container(
                padding: const EdgeInsets.symmetric(horizontal: 8, vertical: 4),
                decoration: BoxDecoration(
                  color: colorScheme.primary.withValues(alpha: 0.1),
                  borderRadius: BorderRadius.circular(core.AppShape.r8),
                ),
                child: Text(
                  resolutionStatusLabel(resolutionCase.status),
                  style: context.typeRoles.labelMicro
                      .copyWith(fontWeight: FontWeight.w600),
                ),
              ),
            ],
          ),
          const SizedBox(height: 10),
          _row(context, 'Alasan', resolutionReasonLabel(resolutionCase.reasonCode)),
          if (resolutionCase.description != null &&
              resolutionCase.description!.isNotEmpty)
            _row(context, 'Deskripsi', resolutionCase.description!),
          if (resolutionCase.sellerNotes != null &&
              resolutionCase.sellerNotes!.isNotEmpty)
            _row(context, 'Respons seller', resolutionCase.sellerNotes!),
          if (resolutionCase.adminNotes != null &&
              resolutionCase.adminNotes!.isNotEmpty)
            _row(context, 'Catatan admin', resolutionCase.adminNotes!),
          if (resolutionSettlementLabel(resolutionCase.settlementStatus).isNotEmpty)
            _row(context, 'Status dana',
                resolutionSettlementLabel(resolutionCase.settlementStatus)),
        ],
      ),
    );
  }

  Widget _row(BuildContext context, String label, String value) {
    final colorScheme = Theme.of(context).colorScheme;
    return Padding(
      padding: const EdgeInsets.only(top: 6),
      child: Row(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          SizedBox(
            width: 110,
            child: Text(label,
                style: context.typeRoles.labelMicro
                    .copyWith(color: colorScheme.onSurfaceVariant)),
          ),
          Expanded(
            child: Text(value,
                style: context.typeRoles.bodyDense
                    .copyWith(color: colorScheme.onSurface)),
          ),
        ],
      ),
    );
  }
}
