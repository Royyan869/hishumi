import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:hishumi/core/core.dart';
import 'package:hishumi/shared/utils/money_input_formatter.dart';
import 'package:hishumi/shared/utils/wib_time.dart';
import 'package:hishumi/domains/commerce/catalog/auction/presentation/widgets/auction_wheel_time_picker.dart';
import 'package:hishumi/shared/widgets/app_text_field.dart';
import 'package:hishumi/domains/commerce/catalog/auction/domain/domain.dart';
import 'package:hishumi/domains/commerce/catalog/auction/presentation/providers/auction_notifier.dart';
import 'package:hishumi/domains/commerce/catalog/auction/presentation/providers/auction_state.dart';
import 'package:hishumi/domains/commerce/catalog/auction/presentation/utils/auction_action_labels.dart';
import 'package:hishumi/domains/commerce/catalog/auction/presentation/utils/auction_timing_label.dart';
import 'package:hishumi/domains/commerce/catalog/for_sale/presentation/providers/for_sale_providers.dart'
    show masterVarietiesProvider;
import 'package:hishumi/domains/commerce/catalog/shared/presentation/widgets/commerce_koi_product_form.dart';

/// Auction relist (republish) screen.
///
/// BACKEND CONTRACT (owner decision, Oct 2026): relist IS republish — it
/// re-runs the create form's effect on a relistable auction (ended without
/// any bid/winner/order, or lapsed) with fresh timing/pricing. The backend
/// requires the full payload; there is no body-less relist call and no draft
/// detour.
class SellerAuctionRelistScreen extends ConsumerStatefulWidget {
  final Auction auction;

  const SellerAuctionRelistScreen({super.key, required this.auction});

  @override
  ConsumerState<SellerAuctionRelistScreen> createState() =>
      _SellerAuctionRelistScreenState();
}

class _SellerAuctionRelistScreenState
    extends ConsumerState<SellerAuctionRelistScreen> {
  final _formKey = GlobalKey<FormState>();
  late final TextEditingController _titleController;
  late final TextEditingController _descriptionController;
  late final TextEditingController _openingBidController;
  late final TextEditingController _bidIncrementController;
  late final TextEditingController _buyNowPriceController;

  /// 'now' or 'scheduled' — mirrors the create form's start modes.
  String _startMode = 'now';

  /// Scheduled start instant (WIB wall-clock converted to UTC).
  DateTime? _scheduledStartAt;

  /// Seller-chosen absolute end instant (WIB wall-clock converted to UTC).
  /// Duration is DERIVED by the backend from start -> end.
  DateTime? _endAt;

  /// Previous run's duration, used only to seed the end picker suggestion.
  /// initState replaces it with `previous run end - start` (clamped); this
  /// initializer is a safe fallback, never a selectable preset.
  Duration _suggestedDuration = AuctionTimingRules.minDuration;

  /// Variety source (XOR): master UUID or custom name. Seeded from the
  /// current auction; nil/nil keeps the backend's existing source.
  String? _varietyId;
  String? _varietyCustom;

  bool _isSubmitting = false;
  String? _errorMessage;

  @override
  void initState() {
    super.initState();
    _titleController = TextEditingController(text: widget.auction.title);
    _descriptionController = TextEditingController(
      text: widget.auction.description,
    );
    // Seed variety source from the current auction. Master (varietyId set)
    // is preserved as-is; custom/legacy seeds the free-text name so the
    // seller can confirm or change it. Backend keeps the source when both
    // variety_id and variety_custom are nil on the relist payload.
    final koi = widget.auction.koiDetails;
    if (koi.varietyId != null) {
      _varietyId = koi.varietyId;
    } else if (koi.variety.isNotEmpty) {
      _varietyCustom = koi.variety;
    }
    // Seeded in the canonical money-input display form (grouped while the
    // business value below stays a plain int).
    _openingBidController = TextEditingController(
      text: MoneyInputFormatter.display(widget.auction.openingBid),
    );
    _bidIncrementController = TextEditingController(
      text: MoneyInputFormatter.display(widget.auction.bidIncrement),
    );
    _buyNowPriceController = TextEditingController(
      text: widget.auction.buyNowPrice == null
          ? ''
          : MoneyInputFormatter.display(widget.auction.buyNowPrice!),
    );

    // Seed the end-picker suggestion from the previous run, clamped to the
    // canonical initial bound. It is a suggestion only — the seller confirms
    // an absolute end time.
    final previous = widget.auction.endTime.difference(
      widget.auction.startTime,
    );
    if (previous < AuctionTimingRules.minDuration) {
      _suggestedDuration = AuctionTimingRules.minDuration;
    } else if (previous > AuctionTimingRules.maxDuration) {
      _suggestedDuration = AuctionTimingRules.maxDuration;
    } else {
      _suggestedDuration = previous;
    }
  }

  @override
  void dispose() {
    _titleController.dispose();
    _descriptionController.dispose();
    _openingBidController.dispose();
    _bidIncrementController.dispose();
    _buyNowPriceController.dispose();
    super.dispose();
  }

  Future<void> _pickScheduledStartAt() async {
    final nowUtc = DateTime.now().toUtc();
    final minStart = nowUtc;
    final maxStart = nowUtc.add(AuctionTimingRules.maxScheduledStartHorizon);
    final minWib = WibTime.fromInstant(minStart);
    final maxWib = WibTime.fromInstant(maxStart);
    final firstDate = DateTime(minWib.year, minWib.month, minWib.day);
    final lastDate = DateTime(maxWib.year, maxWib.month, maxWib.day);
    final currentWib = _scheduledStartAt == null
        ? WibTime.fromInstant(nowUtc.add(const Duration(hours: 1)))
        : WibTime.fromInstant(_scheduledStartAt!);
    var initial = DateTime(currentWib.year, currentWib.month, currentWib.day);
    if (initial.isBefore(firstDate)) initial = firstDate;
    if (initial.isAfter(lastDate)) initial = lastDate;

    final pickedDate = await showDatePicker(
      context: context,
      initialDate: initial,
      firstDate: firstDate,
      lastDate: lastDate,
    );
    if (pickedDate == null || !mounted) return;

    final picked = await showAuctionWheelTimePicker(
      context,
      year: pickedDate.year,
      month: pickedDate.month,
      day: pickedDate.day,
      initialHour: currentWib.hour,
      initialMinute: currentWib.minute,
      minUtc: minStart,
      maxUtc: maxStart,
    );
    if (picked == null || !mounted) return;

    setState(() {
      _scheduledStartAt = picked;
    });
  }

  Future<void> _pickEndAt() async {
    final nowUtc = DateTime.now().toUtc();
    final startUtc = _startMode == 'scheduled' ? _scheduledStartAt : null;
    final basisUtc = startUtc ?? nowUtc;
    final minEnd = basisUtc.add(AuctionTimingRules.minDuration);
    final maxEnd = basisUtc.add(AuctionTimingRules.maxDuration);

    // Calendar range: start date (WIB) through start + 3 days. The wheel keeps
    // the absolute start + 96 hour cap, so the last date can offer up to 23:59
    // while anything past the cap stays disabled.
    final basisWib = WibTime.fromInstant(basisUtc);
    final minWib = WibTime.fromInstant(minEnd);
    final firstDate = DateTime(minWib.year, minWib.month, minWib.day);
    final lastDate = AuctionTimingRules.maxCalendarDate(
      year: basisWib.year,
      month: basisWib.month,
      day: basisWib.day,
    );

    final suggestedWib = WibTime.fromInstant(basisUtc.add(_suggestedDuration));
    final selectedWib = _endAt == null ? null : WibTime.fromInstant(_endAt!);
    final seedWib = selectedWib ?? suggestedWib;
    var initial = DateTime(seedWib.year, seedWib.month, seedWib.day);
    if (initial.isBefore(firstDate)) initial = firstDate;
    if (initial.isAfter(lastDate)) initial = lastDate;

    final date = await showDatePicker(
      context: context,
      initialDate: initial,
      firstDate: firstDate,
      lastDate: lastDate,
    );
    if (date == null || !mounted) return;

    final picked = await showAuctionWheelTimePicker(
      context,
      year: date.year,
      month: date.month,
      day: date.day,
      initialHour: seedWib.hour,
      initialMinute: seedWib.minute,
      minUtc: minEnd,
      maxUtc: maxEnd,
      durationBasisUtc: basisUtc,
    );
    if (picked == null || !mounted) return;

    setState(() {
      _endAt = picked;
    });
  }

  /// The ONE timing verdict for the current start mode + end time. Duration
  /// preview, inline error, and the CTA gate all read this, so a mode change
  /// can never leave them disagreeing (mirrors the create form). [_submit]
  /// re-validates the same rules once more before calling the backend.
  AuctionTimingFeedback _timing() => AuctionTimingRules.feedback(
    startMode: _startMode,
    scheduledStartAt: _scheduledStartAt,
    endAt: _endAt,
  );

  Future<void> _submit() async {
    if (!_formKey.currentState!.validate()) return;

    final openingBid = MoneyInputFormatter.parseAmount(
      _openingBidController.text,
    );
    final bidIncrement = MoneyInputFormatter.parseAmount(
      _bidIncrementController.text,
    );
    if (openingBid == null || bidIncrement == null) {
      setState(() {
        _errorMessage = context.l10n.auctionRelistOpeningBidInvalid;
      });
      return;
    }

    final buyNowPriceText = _buyNowPriceController.text.trim();
    final buyNowPrice = MoneyInputFormatter.parseAmount(buyNowPriceText);
    if (buyNowPriceText.isNotEmpty && buyNowPrice == null) {
      setState(() {
        _errorMessage = context.l10n.auctionRelistBuyNowInvalid;
      });
      return;
    }
    // Canonical pricing floor (identical to create):
    // buy_now >= start_price + bid_increment.
    if (buyNowPriceText.isNotEmpty &&
        buyNowPrice != null &&
        buyNowPrice < openingBid + bidIncrement) {
      setState(() {
        _errorMessage = context.l10n.catalogCreateAuctionBuyNowFloor;
      });
      return;
    }

    DateTime? scheduledStartAt;
    if (_startMode == 'scheduled') {
      final startIssue = AuctionTimingRules.validateScheduledStart(
        _scheduledStartAt,
      );
      if (startIssue != null) {
        setState(
          () =>
              _errorMessage = auctionTimingIssueLabel(context.l10n, startIssue),
        );
        return;
      }
      scheduledStartAt = _scheduledStartAt;
    }

    final endAt = _endAt;
    if (endAt == null) {
      setState(
        () => _errorMessage = context.l10n.catalogCreateAuctionEndMissing,
      );
      return;
    }
    final startForValidation = AuctionTimingRules.effectiveStartUtc(
      startMode: _startMode,
      scheduledStartAt: scheduledStartAt,
    );
    final endIssue = AuctionTimingRules.validateEnd(endAt, startForValidation);
    if (endIssue != null) {
      setState(
        () => _errorMessage = auctionTimingIssueLabel(context.l10n, endIssue),
      );
      return;
    }

    setState(() {
      _isSubmitting = true;
      _errorMessage = null;
    });

    final success = await ref
        .read(auctionNotifierProvider.notifier)
        .relistAuction(
          auctionId: widget.auction.id,
          title: _titleController.text.trim(),
          description: _descriptionController.text.trim(),
          openingBid: openingBid,
          bidIncrement: bidIncrement,
          buyNowPrice: buyNowPrice,
          startMode: _startMode,
          scheduledStartAt: scheduledStartAt,
          endAt: endAt,
          varietyId: _varietyId,
          varietyCustom: _varietyCustom,
        );

    if (!mounted) return;

    if (!success) {
      setState(() {
        _isSubmitting = false;
        final failure =
            ref.read(auctionNotifierProvider).failure ??
            AuctionFailure.relistFailed;
        _errorMessage = auctionFailureMessage(context.l10n, failure);
      });
      return;
    }

    Navigator.of(context).pop(true);
  }

  @override
  Widget build(BuildContext context) {
    final timing = _timing();
    return Scaffold(
      appBar: AppBar(title: Text(context.l10n.auctionRelistAppBar)),
      body: SafeArea(
        child: Form(
          key: _formKey,
          child: ListView(
            padding: const EdgeInsets.all(AppMetrics.p16),
            children: [
              Text(
                context.l10n.auctionRelistIntro,
                style: Theme.of(context).textTheme.bodyMedium,
              ),
              const SizedBox(height: 16),
              AppTextField(
                controller: _titleController,
                labelText: context.l10n.catalogCreateTitleLabel,
                isRequired: true,
                validator: (value) {
                  if (value == null || value.trim().isEmpty) {
                    return context.l10n.catalogCreateTitleRequired;
                  }
                  // Canonical bound shared with create + backend (1..200).
                  if (value.trim().length > 200) {
                    return context.l10n.catalogCreateTitleMaxLength;
                  }
                  return null;
                },
              ),
              const SizedBox(height: 12),
              AppTextField(
                controller: _descriptionController,
                maxLines: 4,
                labelText: context.l10n.catalogCreateDescriptionLabel,
                validator: (value) {
                  // Optional (empty accepted) with the canonical max 5000
                  // shared with create + backend.
                  if (value != null && value.length > 5000) {
                    return context.l10n.catalogCreateDescriptionMaxLength;
                  }
                  return null;
                },
              ),
              const SizedBox(height: 12),
              // Variety source (master/custom) — same provider + form as
              // Create For Sale / Create Auction. Backend rewrites the
              // source when either field is set; nil/nil keeps current.
              ref
                  .watch(masterVarietiesProvider)
                  .when(
                    loading: () => const Center(
                      child: Padding(
                        padding: EdgeInsets.symmetric(vertical: AppMetrics.p12),
                        child: CircularProgressIndicator(),
                      ),
                    ),
                    error: (error, _) => Padding(
                      padding: const EdgeInsets.symmetric(
                        vertical: AppMetrics.p8,
                      ),
                      child: Text(
                        context.l10n.catalogCreateVarietiesLoadFailed,
                        style: Theme.of(context).textTheme.bodyMedium?.copyWith(
                          color: Theme.of(context).colorScheme.error,
                        ),
                      ),
                    ),
                    data: (varieties) => CommerceKoiCoreFields(
                      varietyId: _varietyId,
                      varietyCustom: _varietyCustom,
                      onVarietyIdChanged: (value) =>
                          setState(() => _varietyId = value),
                      onVarietyCustomChanged: (value) =>
                          setState(() => _varietyCustom = value),
                      masterVarieties: [
                        for (final v in varieties)
                          VarietyMasterOption(
                            id: v.id,
                            slug: v.slug,
                            displayName: v.displayName,
                          ),
                      ],
                      gender: widget.auction.koiDetails.gender,
                      onGenderChanged: (_) {},
                      sizeInCm: widget.auction.koiDetails.sizeInCm?.round(),
                      onSizeChanged: (_) {},
                    ),
                  ),
              const SizedBox(height: 12),
              AppTextField(
                controller: _openingBidController,
                keyboardType: TextInputType.number,
                inputFormatters: const [MoneyInputFormatter()],
                labelText: context.l10n.catalogCreateAuctionOpeningBidLabel,
                validator: (value) {
                  if (value == null || value.trim().isEmpty) {
                    return context.l10n.catalogCreateAuctionOpeningBidRequired;
                  }
                  if (MoneyInputFormatter.parseAmount(value) == null) {
                    return context.l10n.auctionRelistOpeningBidNumber;
                  }
                  return null;
                },
              ),
              const SizedBox(height: 12),
              AppTextField(
                controller: _bidIncrementController,
                keyboardType: TextInputType.number,
                inputFormatters: const [MoneyInputFormatter()],
                labelText: context.l10n.catalogCreateAuctionBidIncrementLabel,
                validator: (value) {
                  if (value == null || value.trim().isEmpty) {
                    return context
                        .l10n
                        .catalogCreateAuctionBidIncrementRequired;
                  }
                  if (MoneyInputFormatter.parseAmount(value) == null) {
                    return context.l10n.auctionRelistBidIncrementNumber;
                  }
                  return null;
                },
              ),
              const SizedBox(height: 12),
              AppTextField(
                controller: _buyNowPriceController,
                keyboardType: TextInputType.number,
                inputFormatters: const [MoneyInputFormatter()],
                labelText: context.l10n.catalogCreateAuctionBuyNowLabel,
                validator: (value) {
                  if (value == null || value.trim().isEmpty) return null;
                  if (MoneyInputFormatter.parseAmount(value) == null) {
                    return context.l10n.auctionRelistBuyNowNumber;
                  }
                  return null;
                },
              ),
              const SizedBox(height: 16),
              SegmentedButton<String>(
                segments: [
                  ButtonSegment(
                    value: 'now',
                    label: Text(context.l10n.catalogCreateAuctionStartNow),
                  ),
                  ButtonSegment(
                    value: 'scheduled',
                    label: Text(context.l10n.catalogCreateAuctionSchedule),
                  ),
                ],
                selected: {_startMode},
                onSelectionChanged: (selection) {
                  setState(() => _startMode = selection.first);
                },
              ),
              if (_startMode == 'scheduled') ...[
                const SizedBox(height: 12),
                OutlinedButton.icon(
                  onPressed: _pickScheduledStartAt,
                  icon: const Icon(Icons.schedule_outlined),
                  label: Text(
                    _scheduledStartAt == null
                        ? context.l10n.auctionRelistStartPlaceholder
                        : context.l10n.auctionRelistStartSelected(
                            WibTime.formatDateTime(_scheduledStartAt!),
                          ),
                  ),
                ),
              ],
              const SizedBox(height: 12),
              Text(
                context.l10n.auctionEndTimeHint,
                style: Theme.of(context).textTheme.bodySmall?.copyWith(
                  color: Theme.of(context).colorScheme.onSurfaceVariant,
                ),
              ),
              const SizedBox(height: 8),
              OutlinedButton.icon(
                onPressed: _pickEndAt,
                icon: const Icon(Icons.event_outlined),
                label: Text(
                  _endAt == null
                      ? context.l10n.auctionRelistEndPlaceholder
                      : context.l10n.auctionRelistEndSelected(
                          WibTime.formatDateTime(_endAt!),
                        ),
                ),
              ),
              if (timing.startIssue == null && timing.duration != null) ...[
                const SizedBox(height: 8),
                Text(
                  context.l10n.auctionDurationPreview(
                    formatAuctionDuration(
                      context.l10n,
                      timing.duration!,
                    ),
                  ),
                  style: Theme.of(context).textTheme.bodySmall,
                ),
              ],
              if (timing.endIssue != null) ...[
                const SizedBox(height: 8),
                Text(
                  auctionTimingIssueLabel(context.l10n, timing.endIssue!),
                  style: TextStyle(
                    color: Theme.of(context).colorScheme.error,
                  ),
                ),
              ],
              const SizedBox(height: 16),
              if (_errorMessage != null) ...[
                Text(
                  _errorMessage!,
                  style: TextStyle(color: Theme.of(context).colorScheme.error),
                ),
                const SizedBox(height: 12),
              ],
              FilledButton(
                onPressed: (_isSubmitting || _endAt == null || timing.isInvalid)
                    ? null
                    : _submit,
                child: _isSubmitting
                    ? const SizedBox(
                        width: 16,
                        height: 16,
                        child: CircularProgressIndicator(strokeWidth: 2),
                      )
                    : Text(context.l10n.auctionRelistSubmit),
              ),
            ],
          ),
        ),
      ),
    );
  }
}
