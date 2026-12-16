import 'package:flutter/material.dart';
import 'package:hishumi/core/src/localization/l10n_extension.dart';
import 'package:hishumi/shared/widgets/app_bottom_sheet_base.dart';
import 'package:hishumi/shared/widgets/app_text_field.dart';

/// Collection of modals used in create post screen.
class PostModals {
  /// Show input modal for adding hashtags or other text inputs
  static void showInputModal({
    required BuildContext context,
    required String title,
    required String hintText,
    required Function(String) onAdd,
  }) {
    String inputText = '';

    AppBottomSheetBase.show(
      context: context,
      title: title,
      showSaveButton: true,
      saveButtonText: context.l10n.postAddAction,
      onSave: () {
        if (inputText.isNotEmpty) {
          onAdd(inputText);
          Navigator.of(context).pop();
        }
      },
      content: AppTextField(
        autofocus: true,
        hintText: hintText,
        onChanged: (value) => inputText = value,
      ),
    );
  }
}
