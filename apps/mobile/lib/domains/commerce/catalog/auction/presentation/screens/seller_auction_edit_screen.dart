import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:hishumi/core/core.dart';
import 'package:hishumi/domains/commerce/catalog/auction/domain/domain.dart';
import 'package:hishumi/domains/commerce/catalog/auction/presentation/providers/auction_notifier.dart';
import 'package:hishumi/domains/commerce/catalog/auction/presentation/providers/auction_state.dart';
import 'package:hishumi/domains/commerce/catalog/auction/presentation/utils/auction_action_labels.dart';
import 'package:hishumi/domains/commerce/transaction/shipping/presentation/widgets/seller_product_shipping_editor.dart';
import 'package:hishumi/shared/widgets/app_text_field.dart';

/// Scheduled-auction edit screen.
///
/// BACKEND CONTRACT (create = publish): there is no draft state — scheduled
/// is the only editable state, and only title/description may change.
/// Pricing, media, variety and preparation are immutable after create.
class SellerAuctionEditScreen extends ConsumerStatefulWidget {
  final Auction auction;

  const SellerAuctionEditScreen({super.key, required this.auction});

  @override
  ConsumerState<SellerAuctionEditScreen> createState() =>
      _SellerAuctionEditScreenState();
}

class _SellerAuctionEditScreenState
    extends ConsumerState<SellerAuctionEditScreen> {
  final _formKey = GlobalKey<FormState>();
  late final TextEditingController _titleController;
  late final TextEditingController _descriptionController;
  bool _isSubmitting = false;
  String? _errorMessage;

  @override
  void initState() {
    super.initState();
    _titleController = TextEditingController(text: widget.auction.title);
    _descriptionController = TextEditingController(
      text: widget.auction.description,
    );
  }

  @override
  void dispose() {
    _titleController.dispose();
    _descriptionController.dispose();
    super.dispose();
  }

  Future<void> _submit() async {
    if (!_formKey.currentState!.validate()) return;

    final l10n = context.l10n;
    final authState = ref.read(authControllerProvider);
    final currentUser = switch (authState) {
      AuthStateAuthenticated(:final user) => user,
      _ => null,
    };

    if (currentUser == null || currentUser.id != widget.auction.sellerId) {
      setState(() {
        _errorMessage = l10n.auctionEditNoPermission;
      });
      return;
    }

    if (widget.auction.status != AuctionStatus.scheduled) {
      setState(() {
        _errorMessage = l10n.auctionEditScheduledOnly;
      });
      return;
    }

    setState(() {
      _isSubmitting = true;
      _errorMessage = null;
    });

    final success = await ref
        .read(auctionNotifierProvider.notifier)
        .updateAuction(widget.auction.id, {
          'title': _titleController.text.trim(),
          'description': _descriptionController.text.trim(),
        });

    if (!mounted) return;

    if (!success) {
      setState(() {
        _isSubmitting = false;
        final failure =
            ref.read(auctionNotifierProvider).failure ??
            AuctionFailure.updateFailed;
        _errorMessage = auctionFailureMessage(l10n, failure);
      });
      return;
    }

    Navigator.of(context).pop(true);
  }

  @override
  Widget build(BuildContext context) {
    final l10n = context.l10n;
    final authState = ref.watch(authControllerProvider);
    final currentUser = switch (authState) {
      AuthStateAuthenticated(:final user) => user,
      _ => null,
    };
    final isOwner = currentUser?.id == widget.auction.sellerId;
    final canEditContent =
        isOwner && widget.auction.status == AuctionStatus.scheduled;
    final canEditShipping =
        isOwner &&
        (widget.auction.status == AuctionStatus.scheduled ||
            widget.auction.status == AuctionStatus.active ||
            widget.auction.status == AuctionStatus.waitingSettlement);

    if (!isOwner || !canEditShipping) {
      return Scaffold(
        appBar: AppBar(title: Text(l10n.auctionEditTitle)),
        body: SafeArea(
          child: Center(
            child: Padding(
              padding: const EdgeInsets.all(AppMetrics.p24),
              child: Column(
                mainAxisAlignment: MainAxisAlignment.center,
                children: [
                  Icon(
                    Icons.lock_outline,
                    size: AppIconSize.display,
                    color: Theme.of(context).colorScheme.onSurfaceVariant,
                  ),
                  const SizedBox(height: 12),
                  Text(
                    isOwner
                        ? l10n.auctionEditStatusLocked
                        : l10n.auctionEditNoPermission,
                    textAlign: TextAlign.center,
                  ),
                ],
              ),
            ),
          ),
        ),
      );
    }

    final productId = widget.auction.productId;
    return Scaffold(
      appBar: AppBar(title: Text(l10n.auctionEditTitle)),
      body: SafeArea(
        child: ListView(
          padding: const EdgeInsets.all(AppMetrics.p16),
          children: [
            if (canEditContent) ...[
              Text(
                l10n.auctionEditContentScheduledOnly,
                style: Theme.of(context).textTheme.bodyMedium,
              ),
              const SizedBox(height: 16),
              Form(
                key: _formKey,
                child: Column(
                  children: [
                    AppTextField(
                      controller: _titleController,
                      labelText: l10n.catalogCreateTitleLabel,
                      isRequired: true,
                      validator: (value) {
                        if (value == null || value.trim().isEmpty) {
                          return l10n.catalogCreateTitleRequired;
                        }
                        if (value.trim().length > 200) {
                          return l10n.catalogCreateTitleMaxLength;
                        }
                        return null;
                      },
                    ),
                    const SizedBox(height: 12),
                    AppTextField(
                      controller: _descriptionController,
                      maxLines: 4,
                      labelText: l10n.catalogCreateDescriptionLabel,
                      validator: (value) {
                        if (value != null && value.length > 5000) {
                          return l10n.catalogCreateDescriptionMaxLength;
                        }
                        return null;
                      },
                    ),
                    const SizedBox(height: 16),
                    if (_errorMessage != null) ...[
                      Text(
                        _errorMessage!,
                        style: TextStyle(
                          color: Theme.of(context).colorScheme.error,
                        ),
                      ),
                      const SizedBox(height: 12),
                    ],
                    SizedBox(
                      width: double.infinity,
                      child: FilledButton(
                        onPressed: _isSubmitting ? null : _submit,
                        child: _isSubmitting
                            ? const SizedBox(
                                width: 16,
                                height: 16,
                                child: CircularProgressIndicator(
                                  strokeWidth: 2,
                                ),
                              )
                            : Text(l10n.auctionEditSaveAction),
                      ),
                    ),
                  ],
                ),
              ),
              const SizedBox(height: 24),
            ] else
              Padding(
                padding: const EdgeInsets.only(bottom: AppMetrics.p16),
                child: Text(
                  l10n.auctionEditImmutableNote,
                  style: Theme.of(context).textTheme.bodyMedium,
                ),
              ),
            const Divider(),
            const SizedBox(height: 16),
            if (productId == null || productId.isEmpty)
              Text(
                l10n.auctionEditProductUnavailable,
                style: TextStyle(color: Theme.of(context).colorScheme.error),
              )
            else
              SellerProductShippingEditor(
                productId: productId,
                title: l10n.shippingSettingsTitle,
                helperText: l10n.auctionEditShippingHelper,
              ),
          ],
        ),
      ),
    );
  }
}
