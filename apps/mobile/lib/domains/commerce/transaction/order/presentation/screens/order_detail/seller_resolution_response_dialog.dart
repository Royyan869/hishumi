import 'dart:io';

import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:image_picker/image_picker.dart';

import 'package:hishumi/core/core.dart' as core;
import 'package:hishumi/core/media/media_upload_config.dart';
import 'package:hishumi/core/media/media_upload_orchestrator.dart';
import 'package:hishumi/core/providers/core_providers.dart';
import 'package:hishumi/core/src/localization/l10n_extension.dart';
import 'package:hishumi/domains/commerce/transaction/order/data/order_providers.dart';
import 'package:hishumi/domains/commerce/transaction/order/domain/entities/resolution_case.dart';
import 'package:hishumi/domains/commerce/transaction/order/presentation/providers/order_providers.dart';
import 'package:hishumi/shared/widgets/app_dialog.dart';
import 'package:hishumi/shared/widgets/app_snackbar.dart';
import 'package:hishumi/shared/widgets/app_text_field.dart';

class SellerResolutionResponseDialog extends ConsumerStatefulWidget {
  final ResolutionCase resolutionCase;
  const SellerResolutionResponseDialog({super.key, required this.resolutionCase});

  static Future<void> show({
    required BuildContext context,
    required ResolutionCase resolutionCase,
  }) {
    return showDialog<void>(
      context: context,
      builder: (_) => SellerResolutionResponseDialog(resolutionCase: resolutionCase),
    );
  }

  @override
  ConsumerState<SellerResolutionResponseDialog> createState() =>
      _SellerResolutionResponseDialogState();
}

class _SellerResolutionResponseDialogState
    extends ConsumerState<SellerResolutionResponseDialog> {
  final _notes = TextEditingController();
  final List<XFile> _photos = [];
  bool _submitting = false;

  @override
  void dispose() {
    _notes.dispose();
    super.dispose();
  }

  Future<void> _pickPhotos() async {
    final photos = await MediaUploadOrchestrator.pickGalleryImages(
      context: context,
      maxAssets: 5,
    );
    if (!mounted || photos.isEmpty) return;
    setState(() => _photos.addAll(photos.take(5 - _photos.length)));
  }

  Future<void> _respond(String decision) async {
    if (decision == 'rejected' && _notes.text.trim().isEmpty) {
      AppSnackBar.showError(context, 'Alasan penolakan wajib diisi.');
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
      await ref.read(orderApiDatasourceProvider).respondResolutionCase(
            widget.resolutionCase.id,
            decision: decision,
            // Canonical rule: seller acceptance is always a Full Refund.
            // The Product-Only outcome exists only on the admin decision path.
            refundType: decision == 'accepted' ? 'full_refund' : null,
            notes: _notes.text.trim().isEmpty ? null : _notes.text.trim(),
            evidenceUrls: evidence,
          );
      if (!mounted) return;
      Navigator.of(context).pop();
      reconcileOrderStateFromWidget(
        ref,
        orderId: widget.resolutionCase.orderId,
      );
      AppSnackBar.showSuccess(context, 'Respons seller terkirim.');
    } catch (e) {
      if (!mounted) return;
      setState(() => _submitting = false);
      AppSnackBar.showError(context, 'Gagal mengirim respons: $e');
    }
  }

  @override
  Widget build(BuildContext context) {
    final colorScheme = Theme.of(context).colorScheme;
    return AppDialog.form(
      title: 'Tanggapi Kasus Pesanan',
      subtitle: 'Setujui permintaan buyer atau tolak dengan alasan yang jelas.',
      onClose: _submitting ? null : () => Navigator.of(context).pop(),
      body: Column(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          AppTextField(
            controller: _notes,
            labelText: 'Tanggapan seller',
            hintText: 'Wajib untuk penolakan',
            maxLines: 3,
            maxLength: 500,
          ),
          const SizedBox(height: core.AppMetrics.p16),
          Text(
            'Menyetujui berarti refund penuh (produk + ongkir).',
            style: context.typeRoles.labelMicro.copyWith(
              color: colorScheme.onSurfaceVariant,
            ),
          ),
          const SizedBox(height: core.AppMetrics.p16),
          Wrap(
            spacing: 8,
            runSpacing: 8,
            children: [
              ..._photos.asMap().entries.map(
                    (e) => Stack(
                      children: [
                        ClipRRect(
                          borderRadius: BorderRadius.circular(core.AppShape.r8),
                          child: Image.file(File(e.value.path),
                              width: 64, height: 64, fit: BoxFit.cover),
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
        ],
      ),
      actions: Row(
        children: [
          Expanded(
            child: OutlinedButton(
              onPressed: _submitting ? null : () => _respond('rejected'),
              style: OutlinedButton.styleFrom(foregroundColor: colorScheme.error),
              child: const Text('Tolak'),
            ),
          ),
          const SizedBox(width: 12),
          Expanded(
            child: ElevatedButton(
              onPressed: _submitting ? null : () => _respond('accepted'),
              child: _submitting
                  ? const SizedBox(
                      width: 16, height: 16,
                      child: CircularProgressIndicator(strokeWidth: 2))
                  : Text(context.l10n.orderResolutionAcceptAction),
            ),
          ),
        ],
      ),
    );
  }
}
