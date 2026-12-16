import 'dart:io';

import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:image_picker/image_picker.dart';

import 'package:hishumi/core/core.dart' as core;
import 'package:hishumi/core/media/media_upload_config.dart';
import 'package:hishumi/core/media/media_upload_orchestrator.dart';
import 'package:hishumi/core/providers/core_providers.dart';
import 'package:hishumi/core/src/localization/l10n_extension.dart';
import 'package:hishumi/core/src/theme/app_theme.dart';
import 'package:hishumi/domains/commerce/transaction/order/data/order_providers.dart';
import 'package:hishumi/domains/commerce/transaction/order/presentation/providers/order_providers.dart';
import 'package:hishumi/shared/widgets/app_dialog.dart';
import 'package:hishumi/shared/widgets/app_dropdown_field.dart';
import 'package:hishumi/shared/widgets/app_snackbar.dart';
import 'package:hishumi/shared/widgets/app_text_field.dart';

class ResolutionReasonOption {
  final String code;
  final String label;
  const ResolutionReasonOption(this.code, this.label);
}

const resolutionReasonOptions = <ResolutionReasonOption>[
  ResolutionReasonOption('item_not_received', 'Barang tidak diterima'),
  ResolutionReasonOption('item_not_as_described', 'Barang tidak sesuai deskripsi'),
  ResolutionReasonOption('item_damaged', 'Barang rusak'),
  ResolutionReasonOption('defective_item', 'Barang cacat'),
  ResolutionReasonOption('wrong_item', 'Barang salah'),
  ResolutionReasonOption('incomplete_item', 'Barang tidak lengkap'),
  ResolutionReasonOption('delivery_delay', 'Pengiriman terlambat'),
  ResolutionReasonOption('other', 'Lainnya'),
];

class ResolutionCaseDialog extends ConsumerStatefulWidget {
  final String orderId;
  const ResolutionCaseDialog({super.key, required this.orderId});

  static Future<void> show({
    required BuildContext context,
    required String orderId,
  }) {
    return showDialog<void>(
      context: context,
      builder: (_) => ResolutionCaseDialog(orderId: orderId),
    );
  }

  @override
  ConsumerState<ResolutionCaseDialog> createState() => _ResolutionCaseDialogState();
}

class _ResolutionCaseDialogState extends ConsumerState<ResolutionCaseDialog> {
  final _description = TextEditingController();
  final List<XFile> _photos = [];
  ResolutionReasonOption? _reason;
  bool _submitting = false;

  @override
  void dispose() {
    _description.dispose();
    super.dispose();
  }

  Future<void> _pickPhotos() async {
    final photos = await MediaUploadOrchestrator.pickGalleryImages(
      context: context,
      maxAssets: 5,
    );
    if (!mounted || photos.isEmpty) return;
    setState(() {
      _photos.addAll(photos.take(5 - _photos.length));
    });
  }

  Future<void> _submit() async {
    if (_reason == null) {
      AppSnackBar.showError(context, 'Pilih alasan masalah terlebih dahulu.');
      return;
    }
    // Canonical rule: a buyer submission requires at least one evidence
    // media item. The backend enforces this; the form blocks early.
    if (_photos.isEmpty) {
      AppSnackBar.showError(context, 'Lampirkan minimal 1 bukti foto.');
      return;
    }
    setState(() => _submitting = true);
    try {
      final s3 = ref.read(s3ServiceProvider);
      final evidence = <String>[];
      for (final photo in _photos) {
        final result = await s3.uploadImage(
          File(photo.path),
          folder: MediaUploadConfig.forEvidence.imageFolder,
        );
        if (result.isSuccess && result.data != null) {
          evidence.add(result.data!);
        }
      }
      await ref.read(orderApiDatasourceProvider).createResolutionCase(
            widget.orderId,
            reasonCode: _reason!.code,
            description: _description.text.trim(),
            evidenceUrls: evidence,
          );
      if (!mounted) return;
      Navigator.of(context).pop();
      reconcileOrderStateFromWidget(ref, orderId: widget.orderId);
      AppSnackBar.showSuccess(context, 'Masalah pesanan berhasil diajukan.');
    } catch (e) {
      if (!mounted) return;
      setState(() => _submitting = false);
      AppSnackBar.showError(context, 'Gagal mengajukan masalah: $e');
    }
  }

  @override
  Widget build(BuildContext context) {
    final colorScheme = Theme.of(context).colorScheme;
    return AppDialog.form(
      title: 'Ajukan Masalah Pesanan',
      subtitle: 'Seller memiliki 24 jam untuk merespons. Setelah itu kasus masuk pemeriksaan admin.',
      onClose: _submitting ? null : () => Navigator.of(context).pop(),
      body: Column(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          AppDropdownField<ResolutionReasonOption>(
            value: _reason,
            labelText: 'Alasan',
            isRequired: true,
            hintText: 'Pilih alasan',
            items: resolutionReasonOptions
                .map((e) => DropdownMenuItem(value: e, child: Text(e.label)))
                .toList(),
            onChanged: (v) => setState(() => _reason = v),
          ),
          const SizedBox(height: core.AppMetrics.p16),
          AppTextField(
            controller: _description,
            labelText: 'Deskripsi (opsional)',
            maxLines: 3,
            maxLength: 500,
          ),
          const SizedBox(height: core.AppMetrics.p16),
          Text(
            'Bukti foto (wajib, min. 1)',
            style: context.typeRoles.titleCompact.copyWith(
              fontWeight: FontWeight.w600,
              color: colorScheme.onSurface,
            ),
          ),
          const SizedBox(height: core.AppMetrics.p8),
          Wrap(
            spacing: 8,
            runSpacing: 8,
            children: [
              ..._photos.asMap().entries.map(
                    (e) => Stack(
                      children: [
                        ClipRRect(
                          borderRadius: BorderRadius.circular(core.AppShape.r8),
                          child: Image.file(
                            File(e.value.path),
                            width: 64,
                            height: 64,
                            fit: BoxFit.cover,
                          ),
                        ),
                        Positioned(
                          top: -4,
                          right: -4,
                          child: GestureDetector(
                            onTap: () => setState(() => _photos.removeAt(e.key)),
                            child: CircleAvatar(
                              radius: 10,
                              backgroundColor: colorScheme.error,
                              child: Icon(Icons.close,
                                  size: 12, color: colorScheme.onError),
                            ),
                          ),
                        ),
                      ],
                    ),
                  ),
              if (_photos.length < 5)
                GestureDetector(
                  onTap: _submitting ? null : _pickPhotos,
                  child: Container(
                    width: 64,
                    height: 64,
                    decoration: BoxDecoration(
                      borderRadius: BorderRadius.circular(core.AppShape.r8),
                      border: Border.all(color: colorScheme.outlineVariant),
                    ),
                    child: Icon(Icons.add_photo_alternate,
                        color: colorScheme.onSurfaceVariant),
                  ),
                ),
            ],
          ),
          const SizedBox(height: core.AppMetrics.p16),
          Text(
            'Dana tetap ditahan sampai kasus selesai. Tidak ada pengembalian barang fisik melalui HiShumi.',
            style: context.typeRoles.labelMicro.copyWith(
              color: colorScheme.onSurfaceVariant,
            ),
          ),
        ],
      ),
      actions: Row(
        children: [
          Expanded(
            child: OutlinedButton(
              onPressed: _submitting ? null : () => Navigator.of(context).pop(),
              child: Text(context.l10n.cancel),
            ),
          ),
          const SizedBox(width: 12),
          Expanded(
            flex: 2,
            child: ElevatedButton(
              onPressed: _submitting ? null : _submit,
              child: _submitting
                  ? const SizedBox(
                      width: 16,
                      height: 16,
                      child: CircularProgressIndicator(strokeWidth: 2),
                    )
                  : const Text('Kirim Pengajuan'),
            ),
          ),
        ],
      ),
    );
  }
}
