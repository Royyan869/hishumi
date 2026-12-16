import 'package:flutter/material.dart';
import 'package:hishumi/core/src/localization/l10n_extension.dart';
import 'package:hishumi/core/src/theme/app_theme.dart';
import 'package:hishumi/domains/commerce/catalog/auction/presentation/utils/auction_timing_label.dart';
import 'package:hishumi/shared/utils/wib_time.dart';

/// Identifies the STATIC selection highlight overlay inside each wheel.
///
/// The highlight is painted once, pinned to the viewport centre, and the numbers
/// scroll THROUGH it — so its position is invariant. Two wheels => two widgets
/// carrying this key (hour then minute, in tree order).
const Key auctionWheelHighlightKey = ValueKey('auction-wheel-highlight');

/// ONE wheel pitch and visible row count. The viewport height and the scroll
/// delegate's `itemExtent` both read these names, so the box and its items can
/// never drift apart (176 = 44 × 4 before this foundation).
const double _wheelItemExtent = 44;
const int _wheelVisibleRows = 4;

/// Alarm-style 24h scroll-wheel time picker for auction scheduling.
///
/// Replaces the analog Material time picker: the seller scrolls an hour wheel
/// and a minute wheel (never types), while the DATE is still chosen from the
/// calendar by the caller. The wheels are built from the allowed absolute
/// window [`minUtc`, `maxUtc`] for the chosen calendar day, so every hour and
/// minute that can be dialed in already produces a valid end time — a value one
/// minute past the maximum is not offered, and the minute range is narrowed on
/// the boundary hour (never just the hour).
///
/// WIB (Asia/Jakarta) is the input/display zone; the returned instant is an
/// absolute UTC [DateTime], matching the wire contract.
///
/// [durationBasisUtc], when provided (the effective start instant), makes the
/// dialog show a live duration preview that updates on every wheel move.
Future<DateTime?> showAuctionWheelTimePicker(
  BuildContext context, {
  required int year,
  required int month,
  required int day,
  required int initialHour,
  required int initialMinute,
  required DateTime minUtc,
  required DateTime maxUtc,
  DateTime? durationBasisUtc,
}) {
  return showDialog<DateTime>(
    context: context,
    builder: (context) => _AuctionWheelTimePickerDialog(
      year: year,
      month: month,
      day: day,
      initialHour: initialHour,
      initialMinute: initialMinute,
      minUtc: minUtc,
      maxUtc: maxUtc,
      durationBasisUtc: durationBasisUtc,
    ),
  );
}

int _clampInt(int value, int low, int high) {
  if (value < low) return low;
  if (value > high) return high;
  return value;
}

class _AuctionWheelTimePickerDialog extends StatefulWidget {
  const _AuctionWheelTimePickerDialog({
    required this.year,
    required this.month,
    required this.day,
    required this.initialHour,
    required this.initialMinute,
    required this.minUtc,
    required this.maxUtc,
    this.durationBasisUtc,
  });

  final int year;
  final int month;
  final int day;
  final int initialHour;
  final int initialMinute;
  final DateTime minUtc;
  final DateTime maxUtc;
  final DateTime? durationBasisUtc;

  @override
  State<_AuctionWheelTimePickerDialog> createState() =>
      _AuctionWheelTimePickerDialogState();
}

class _AuctionWheelTimePickerDialogState
    extends State<_AuctionWheelTimePickerDialog> {
  late final int _minHour;
  late final int _minMinute;
  late final int _maxHour;
  late final int _maxMinute;
  late int _hour;
  late int _minute;

  bool _isSameDay(DateTime instant) {
    final wib = WibTime.fromInstant(instant);
    return wib.year == widget.year &&
        wib.month == widget.month &&
        wib.day == widget.day;
  }

  /// Lowest selectable minute for [hour] on the chosen day.
  int _minuteFrom(int hour) => hour == _minHour ? _minMinute : 0;

  /// Highest selectable minute for [hour] on the chosen day.
  int _minuteTo(int hour) => hour == _maxHour ? _maxMinute : 59;

  @override
  void initState() {
    super.initState();
    final minWib = WibTime.fromInstant(widget.minUtc);
    final maxWib = WibTime.fromInstant(widget.maxUtc);
    // Bounds are minute-granular: only the boundary day constrains the hours,
    // and only the boundary hour constrains the minutes.
    _minHour = _isSameDay(widget.minUtc) ? minWib.hour : 0;
    _minMinute = _isSameDay(widget.minUtc) ? minWib.minute : 0;
    _maxHour = _isSameDay(widget.maxUtc) ? maxWib.hour : 23;
    _maxMinute = _isSameDay(widget.maxUtc) ? maxWib.minute : 59;

    // Normalize the incoming selection into the chosen day's legal range so an
    // out-of-range initial value can never open the wheel on an invalid time.
    _hour = _clampInt(widget.initialHour, _minHour, _maxHour);
    _minute = _clampInt(
      widget.initialMinute,
      _minuteFrom(_hour),
      _minuteTo(_hour),
    );
  }

  void _onHourChanged(int hour) {
    setState(() {
      _hour = hour;
      // Changing the hour can narrow or widen the minute range (boundary hour).
      // Never keep a minute the new hour forbids.
      _minute = _clampInt(_minute, _minuteFrom(hour), _minuteTo(hour));
    });
  }

  DateTime get _selectedUtc => WibTime.toUtc(
    year: widget.year,
    month: widget.month,
    day: widget.day,
    hour: _hour,
    minute: _minute,
  );

  @override
  Widget build(BuildContext context) {
    final theme = Theme.of(context);
    final selected = _selectedUtc;
    final duration = widget.durationBasisUtc == null
        ? null
        : selected.difference(widget.durationBasisUtc!);

    return AlertDialog(
      title: Text(context.l10n.auctionTimePickerTitle),
      content: Column(
        mainAxisSize: MainAxisSize.min,
        children: [
          SizedBox(
            height: _wheelItemExtent * _wheelVisibleRows,
            child: Row(
              mainAxisAlignment: MainAxisAlignment.center,
              children: [
                SizedBox(
                  width: 68,
                  child: _NumberWheel(
                    key: ValueKey('auction-hour-$_minHour-$_maxHour'),
                    first: _minHour,
                    count: _maxHour - _minHour + 1,
                    selected: _hour,
                    onSelected: _onHourChanged,
                  ),
                ),
                Padding(
                  padding: const EdgeInsets.symmetric(
                    horizontal: AppMetrics.p8,
                  ),
                  child: Text(
                    ':',
                    // Plain separator: present between the two wheels, dimmer
                    // than the active number, never a card or focal point.
                    style: theme.textTheme.titleLarge?.copyWith(
                      color: theme.colorScheme.onSurfaceVariant.withValues(
                        alpha: 0.55,
                      ),
                      fontWeight: FontWeight.w400,
                    ),
                  ),
                ),
                SizedBox(
                  width: 68,
                  child: _NumberWheel(
                    key: ValueKey(
                      'auction-minute-${_minuteFrom(_hour)}-${_minuteTo(_hour)}',
                    ),
                    first: _minuteFrom(_hour),
                    count: _minuteTo(_hour) - _minuteFrom(_hour) + 1,
                    selected: _minute,
                    onSelected: (minute) => setState(() => _minute = minute),
                  ),
                ),
              ],
            ),
          ),
          const SizedBox(height: 14),
          Text(
            WibTime.formatDateTime(selected),
            style: theme.textTheme.titleMedium?.copyWith(
              color: theme.colorScheme.onSurface,
              fontWeight: FontWeight.w600,
            ),
          ),
          if (duration != null) ...[
            const SizedBox(height: 4),
            Text(
              context.l10n.auctionDurationPreview(
                formatAuctionDuration(context.l10n, duration),
              ),
              style: theme.textTheme.bodySmall?.copyWith(
                color: theme.colorScheme.onSurfaceVariant,
              ),
            ),
          ],
        ],
      ),
      actions: [
        TextButton(
          onPressed: () => Navigator.of(context).pop(),
          child: Text(context.l10n.cancel),
        ),
        FilledButton(
          onPressed: () => Navigator.of(context).pop(selected),
          child: Text(context.l10n.save),
        ),
      ],
    );
  }
}

/// One scroll wheel of zero-padded numbers across `first .. first + count - 1`.
class _NumberWheel extends StatefulWidget {
  const _NumberWheel({
    super.key,
    required this.first,
    required this.count,
    required this.selected,
    required this.onSelected,
  });

  final int first;
  final int count;
  final int selected;
  final ValueChanged<int> onSelected;

  @override
  State<_NumberWheel> createState() => _NumberWheelState();
}

class _NumberWheelState extends State<_NumberWheel> {
  late final FixedExtentScrollController _controller =
      FixedExtentScrollController(initialItem: widget.selected - widget.first);

  /// Index of the value that is truly selected (sits under the FIXED centre of
  /// the wheel). It only drives per-number styling (bright/bold at the centre,
  /// dimming by distance) — never the highlight's position, which is static.
  late int _selectedIndex = widget.selected - widget.first;

  @override
  void dispose() {
    _controller.dispose();
    super.dispose();
  }

  /// Distance-based dimming for the non-selected neighbours: the active value
  /// is full-strength; each step away fades, floored so it stays readable.
  double _opacityFor(int distance) {
    switch (distance) {
      case 0:
        return 1.0;
      case 1:
        return 0.55;
      case 2:
        return 0.32;
      default:
        return 0.22;
    }
  }

  @override
  Widget build(BuildContext context) {
    final theme = Theme.of(context);
    final scheme = theme.colorScheme;
    return Stack(
      alignment: Alignment.center,
      children: [
        // STATIC selection highlight: pinned to the viewport centre. It never
        // scrolls; the numbers below travel THROUGH it. (The old design put the
        // field on each item, which made the highlight ride the wheel.)
        Center(
          child: Container(
            key: auctionWheelHighlightKey,
            height: 40,
            width: double.infinity,
            margin: const EdgeInsets.symmetric(horizontal: AppMetrics.p4),
            decoration: BoxDecoration(
              color: scheme.surfaceContainerHighest,
              borderRadius: BorderRadius.circular(AppShape.r12),
            ),
          ),
        ),
        ListWheelScrollView.useDelegate(
          controller: _controller,
          itemExtent: _wheelItemExtent,
          diameterRatio: 1.9,
          physics: const FixedExtentScrollPhysics(),
          // The wheel stays the value authority: it reports the centred value
          // and the local index only re-styles the numbers. The highlight does
          // not move.
          onSelectedItemChanged: (index) {
            if (index == _selectedIndex) return;
            setState(() => _selectedIndex = index);
            widget.onSelected(widget.first + index);
          },
          childDelegate: ListWheelChildBuilderDelegate(
            childCount: widget.count,
            builder: (context, index) {
              final value = widget.first + index;
              final isSelected = index == _selectedIndex;
              // Items render ONLY the number — no per-item field.
              return Center(
                child: Text(
                  value.toString().padLeft(2, '0'),
                  style: isSelected
                      ? theme.textTheme.headlineSmall?.copyWith(
                          fontWeight: FontWeight.w700,
                          color: scheme.onSurface,
                        )
                      : theme.textTheme.titleMedium?.copyWith(
                          fontWeight: FontWeight.w400,
                          color: scheme.onSurface.withValues(
                            alpha: _opacityFor((index - _selectedIndex).abs()),
                          ),
                        ),
                ),
              );
            },
          ),
        ),
      ],
    );
  }
}
