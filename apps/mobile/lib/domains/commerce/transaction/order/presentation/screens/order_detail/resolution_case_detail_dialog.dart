import 'package:flutter/material.dart';

import 'package:hishumi/domains/commerce/transaction/order/domain/entities/resolution_case.dart';

import 'resolution_case_card.dart';

class ResolutionCaseDetailDialog extends StatelessWidget {
  final ResolutionCase resolutionCase;
  const ResolutionCaseDetailDialog({super.key, required this.resolutionCase});

  static Future<void> show({
    required BuildContext context,
    required ResolutionCase resolutionCase,
  }) {
    return showDialog<void>(
      context: context,
      builder: (_) => ResolutionCaseDetailDialog(resolutionCase: resolutionCase),
    );
  }

  @override
  Widget build(BuildContext context) {
    return AlertDialog(
      title: const Text('Kasus Pesanan'),
      content: SingleChildScrollView(
        child: ResolutionCaseCard(resolutionCase: resolutionCase),
      ),
      actions: [
        TextButton(
          onPressed: () => Navigator.of(context).pop(),
          child: const Text('Tutup'),
        ),
      ],
    );
  }
}
