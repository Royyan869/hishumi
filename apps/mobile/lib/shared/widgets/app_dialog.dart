import 'dart:async';

import 'package:flutter/material.dart';
import 'package:hishumi/core/core.dart';
import 'package:hishumi/generated/app_localizations.dart';

import 'loading_indicator.dart';

/// The one tone a confirming action may carry.
///
/// This is deliberately NOT a general colour knob. The app has exactly two
/// action roles inside a dialog: the neutral confirming action (brand ink from
/// the button theme) and the DESTRUCTIVE one (`scheme.error`). A status tone
/// (success/warning) as a CTA fill is the anti-pattern the button authority
/// already outlawed, so it is not a legal intent here.
enum AppDialogIntent { neutral, destructive }

/// The lifecycle handle for the canonical loading overlay.
///
/// The route is owned here; callers never close loading with a blind
/// `Navigator.pop`. Closing is idempotent and removes the exact route even when
/// another dialog was pushed above it.
class AppDialogLoadingHandle {
  AppDialogLoadingHandle._(this._navigator, this._route);

  final NavigatorState _navigator;
  final DialogRoute<void> _route;

  /// Whether this loading route is still in the navigator history.
  bool get isActive => _route.isActive;

  /// Close this loading overlay.
  ///
  /// If the route is still current, pop it. If another route is above it,
  /// remove this exact route so the unrelated top route is never popped.
  /// Calling this more than once is a no-op after the first close.
  void close() {
    if (!_route.isActive) return;
    if (_route.isCurrent) {
      _navigator.pop();
    } else {
      _navigator.removeRoute(_route);
    }
  }
}

/// The canonical dialog authority.
///
/// ONE compositor for the app's common dialog grammar:
///  * [confirm] — a yes/no decision that resolves to a `bool`;
///  * [info] — an acknowledge-only notice;
///  * [loading] — the one non-dismissible progress overlay, closed through its
///    lifecycle handle;
///  * [form] — an editable form surface with a header, a bounded scrolling
///    body and pinned actions.
///
/// The CONFIRM and INFO categories use Flutter's [AlertDialog] on purpose: it
/// already owns action geometry, overflow, scrolling, inset policy, semantics
/// and focus. Those two categories own only what every call site used to
/// re-decide for itself:
///  1. the ACTION GRAMMAR — a cancel button plus exactly one confirming
///     button, in that order;
///  2. the TONE of the confirming action — [AppDialogIntent.neutral] leaves the
///     fill to the button theme, [AppDialogIntent.destructive] uses
///     `scheme.error`; and
///  3. the RESULT CONTRACT — [confirm] always resolves a non-nullable `bool`,
///     and a dismissed barrier is a cancel (`false`), never `null`.
///
/// For CONFIRM and INFO, this class does NOT decide surface, shape, elevation,
/// inset, padding or typography: those come from `dialogTheme`, the resolved
/// [TextTheme] and Flutter's own [AlertDialog]; a call site that restates them
/// is a competing authority.
///
/// FORM is the deliberate exception: it owns its shell and geometry in the
/// private `_AppDialogFormShell` (panel tone, width, header, bounded scroll
/// region, pinned actions) because the three local form-dialog shells it
/// replaced had drifted apart. Consumers of `form` supply state and content
/// only; they never restate those decisions.
///
/// MINIMUM DIALOG LAW — the layout floor every HiShumi dialog surface keeps:
/// this authority's grammar above, AND bespoke `AlertDialog` consumers such
/// as the seller withdraw gate. The framework shell already owns the
/// viewport inset, width capping and action stacking; the law only fixes
/// what call sites used to break:
///  1. TITLE — must be able to wrap onto several lines inside the dialog.
///     A title composed as icon + label (a [Row]) MUST bound the label with
///     [Expanded]; never leave it as a bare Row child (the Row gives it an
///     unbounded main axis, so it cannot wrap and runs past the right edge),
///     never force a single line, never ellipsize to make the layout fit.
///  2. SIZE — the dialog follows the viewport: no fixed width or height at
///     the call site; the framework inset and its minimum width stay
///     authoritative.
///  3. CONTENT — must never cover the title or the actions. When it can
///     outgrow the viewport it is bounded and scrolls (the shell scroll
///     contract [confirm] and [info] use, or a scroll view inside the
///     shell's flexible content area); short content renders at its natural
///     height.
///  4. ACTIONS — keep the shell's overflow bar: labels stack when a single
///     row no longer fits. Do not shrink labels, drop actions, or change
///     semantics to force one row. Tone stays with the button theme (brand
///     fill for the neutral action, `scheme.error` for the destructive one).
///  5. THEME — surface and type come from `dialogTheme` / `Theme.of(context)`
///     in light and dark; no local colours.
///
/// Locked by `test/shared/widgets/app_dialog_authority_test.dart` (authority
/// side) and
/// `test/domains/user/preference/seller/presentation/widgets/withdraw_dialog_layout_test.dart`
/// (bespoke-consumer layout proof).
class AppDialog {
  AppDialog._();

  /// Show the canonical non-dismissible loading overlay.
  ///
  /// The barrier is not dismissible and [PopScope] blocks the system back button.
  /// The returned [AppDialogLoadingHandle] is the only closer, so the route
  /// cannot be popped blindly and an unrelated route cannot be closed by
  /// mistake.
  static AppDialogLoadingHandle loading({
    required BuildContext context,
    String? message,
  }) {
    final navigator = Navigator.of(context, rootNavigator: true);
    final route = DialogRoute<void>(
      context: context,
      barrierDismissible: false,
      builder: (_) => PopScope(
        canPop: false,
        child: _AppDialogLoadingOverlay(message: message),
      ),
    );
    unawaited(navigator.push(route));
    return AppDialogLoadingHandle._(navigator, route);
  }

  /// Show a confirmation dialog and resolve to the user's decision.
  ///
  /// Returns `true` only when the confirming action is tapped. Cancelling the
  /// dialog or dismissing it through the barrier resolves `false`.
  ///
  /// BOUNDED-CONTENT CONTRACT: same principle as [info] — the dialog must
  /// never overflow merely because caller-provided `content` is taller than
  /// the available viewport. [AlertDialog.scrollable] is enabled so the
  /// framework bounds the dialog to the available height and scrolls the
  /// title+body internally while pinning both actions. Short content renders
  /// exactly as before — a scroll view that fits its child paints no
  /// scrollbar and takes the child's height.
  static Future<bool> confirm({
    required BuildContext context,
    required String title,
    String? message,
    Widget? content,
    String? confirmLabel,
    String? cancelLabel,
    AppDialogIntent intent = AppDialogIntent.neutral,
    bool barrierDismissible = true,
  }) async {
    assert(
      message != null || content != null,
      'AppDialog.confirm needs a message or custom content',
    );

    final confirmed = await showDialog<bool>(
      context: context,
      barrierDismissible: barrierDismissible,
      builder: (dialogContext) {
        final scheme = Theme.of(dialogContext).colorScheme;
        final localization = AppLocalizations.of(dialogContext);
        final resolvedCancel =
            cancelLabel ??
            localization?.cancel ??
            MaterialLocalizations.of(dialogContext).cancelButtonLabel;
        final resolvedConfirm =
            confirmLabel ??
            localization?.ok ??
            MaterialLocalizations.of(dialogContext).okButtonLabel;
        return AlertDialog(
          // Bounded height + internal scroll, owned by the framework — the
          // same contract as [info]. Surface/shape/inset/typography still
          // come from `dialogTheme` and the resolved [TextTheme]; this is a
          // layout-mechanic flag, not a style.
          scrollable: true,
          title: Text(title),
          content: content ?? Text(message!),
          actions: [
            TextButton(
              onPressed: () => Navigator.of(dialogContext).pop(false),
              child: Text(resolvedCancel),
            ),
            ElevatedButton(
              onPressed: () => Navigator.of(dialogContext).pop(true),
              style: intent == AppDialogIntent.destructive
                  ? ElevatedButton.styleFrom(
                      backgroundColor: scheme.error,
                      foregroundColor: scheme.onError,
                    )
                  : null,
              child: Text(resolvedConfirm),
            ),
          ],
        );
      },
    );

    return confirmed ?? false;
  }

  /// Show an acknowledge-only dialog. Resolves when the dialog closes.
  ///
  /// LONG-CONTENT CONTRACT: this is the canonical Page Info / Help surface, so
  /// it must never overflow on a long payload. The shell is still Flutter's
  /// [AlertDialog]; [AlertDialog.scrollable] is enabled so the framework bounds
  /// the dialog to the available height and scrolls the title+body internally
  /// while pinning the actions. Short content renders exactly as before — a
  /// scroll view that fits its child paints no scrollbar and takes the child's
  /// height. No call site may add its own height/scroll padding workaround.
  ///
  /// SECONDARY ACTION: [secondaryLabel] + [onSecondary] add one optional
  /// follow-up action after the close action. The secondary action closes the
  /// dialog first and then invokes its domain-owned callback; the close action
  /// remains the neutral dismiss. Both parameters must be provided together.
  static Future<void> info({
    required BuildContext context,
    required String title,
    String? message,
    Widget? content,
    String? closeLabel,
    String? secondaryLabel,
    VoidCallback? onSecondary,
    bool barrierDismissible = true,
  }) async {
    assert(
      message != null || content != null,
      'AppDialog.info needs a message or custom content',
    );
    assert(
      (secondaryLabel == null) == (onSecondary == null),
      'AppDialog.info needs both secondaryLabel and onSecondary, or neither',
    );

    await showDialog<void>(
      context: context,
      barrierDismissible: barrierDismissible,
      builder: (dialogContext) {
        final resolvedClose =
            closeLabel ??
            AppLocalizations.of(dialogContext)?.ok ??
            MaterialLocalizations.of(dialogContext).okButtonLabel;
        return AlertDialog(
          // Bounded height + internal scroll, owned by the framework. The
          // surface/shape/inset/typography still come from `dialogTheme` and the
          // resolved [TextTheme]; this is a layout-mechanic flag, not a style.
          scrollable: true,
          title: Text(title),
          content: content ?? Text(message!),
          actions: [
            TextButton(
              onPressed: () => Navigator.of(dialogContext).pop(),
              child: Text(resolvedClose),
            ),
            if (secondaryLabel != null)
              ElevatedButton(
                onPressed: () {
                  Navigator.of(dialogContext).pop();
                  onSecondary!();
                },
                child: Text(secondaryLabel),
              ),
          ],
        );
      },
    );
  }

  /// The form category's ONE width ceiling.
  ///
  /// The shell is already inset from the viewport (`p24` on every side), so a
  /// phone gets the full available width and a tablet is capped here. A
  /// consumer may never pass its own `maxWidth` or a width formula.
  static const double _formMaxWidth = 500;

  /// THE editable-form shell.
  ///
  /// ONE contract for every form dialog (bank account, phone verification,
  /// refund request, comment edit):
  ///  * SHELL — a [Dialog] with the canonical inset (`p24`) and shape (`r20`),
  ///    transparent so only the panel paints;
  ///  * PANEL — `surfaceContainerLow`, one tonal step BELOW the canonical
  ///    field fill (`surfaceContainerHigh` from `inputDecorationTheme`), so an
  ///    input well is always visible against its panel;
  ///  * HEADER — one title ([AppTypeRoles.titleSection]), optional subtitle
  ///    and leading slot, and the ONE close action;
  ///  * BODY — bounded by the viewport and scrollable, padding `p24`;
  ///  * ACTIONS — pinned below the scroll region, never scrolled away.
  ///
  /// The consumer supplies the STATE and the CONTENT (`body`, button
  /// `actions`); it never owns the shell, surface tone, width, header, scroll
  /// policy or action placement. Show it through [showForm] so the route
  /// (barrier semantics) is owned here too.
  static Widget form({
    required String title,
    String? subtitle,
    Widget? leading,
    required Widget body,
    required Widget actions,
    VoidCallback? onClose,
  }) {
    return _AppDialogFormShell(
      title: title,
      subtitle: subtitle,
      leading: leading,
      body: body,
      actions: actions,
      onClose: onClose,
    );
  }

  /// Show a consumer built on [form] — the ONE dialog route for forms.
  ///
  /// Route ownership stays here (barrier semantics included); the consumer
  /// only builds its stateful form widget.
  static Future<T?> showForm<T>({
    required BuildContext context,
    required Widget Function(BuildContext dialogContext) builder,
    bool barrierDismissible = true,
  }) {
    return showDialog<T>(
      context: context,
      barrierDismissible: barrierDismissible,
      builder: builder,
    );
  }
}

class _AppDialogLoadingOverlay extends StatelessWidget {
  const _AppDialogLoadingOverlay({this.message});

  final String? message;

  @override
  Widget build(BuildContext context) {
    if (message == null) {
      return const Center(child: CircularProgressIndicator());
    }
    // The loading panel follows the canonical dialog shell: the same surface
    // and r20 shape the decision/form categories inherit from `dialogTheme`.
    final dialogTheme = Theme.of(context).dialogTheme;
    return Center(
      child: Card(
        color: dialogTheme.backgroundColor,
        shape: dialogTheme.shape,
        child: Padding(
          padding: const EdgeInsets.all(AppMetrics.p24),
          child: LoadingIndicator.large(message: message),
        ),
      ),
    );
  }
}

/// The private form shell — the only place the category's geometry lives.
class _AppDialogFormShell extends StatelessWidget {
  const _AppDialogFormShell({
    required this.title,
    this.subtitle,
    this.leading,
    required this.body,
    required this.actions,
    this.onClose,
  });

  final String title;
  final String? subtitle;
  final Widget? leading;
  final Widget body;
  final Widget actions;
  final VoidCallback? onClose;

  @override
  Widget build(BuildContext context) {
    final scheme = Theme.of(context).colorScheme;
    final topRadius = BorderRadius.vertical(top: Radius.circular(AppShape.r20));
    final bottomRadius = BorderRadius.vertical(
      bottom: Radius.circular(AppShape.r20),
    );

    return Dialog(
      // The shape is owned by `dialogTheme` (r20); this shell only makes the
      // dialog surface transparent so its private panel can paint.
      backgroundColor: Colors.transparent,
      insetPadding: const EdgeInsets.all(AppMetrics.p24),
      child: ConstrainedBox(
        constraints: const BoxConstraints(maxWidth: AppDialog._formMaxWidth),
        child: Container(
          decoration: BoxDecoration(
            color: scheme.surfaceContainerLow,
            borderRadius: BorderRadius.circular(AppShape.r20),
          ),
          child: Column(
            mainAxisSize: MainAxisSize.min,
            children: [
              // HEADER + BODY — ONE bounded scroll region. Keeping the header
              // in this region is what lets an extremely short (keyboard-open)
              // viewport shrink the scroll area instead of overflowing above
              // the pinned actions (same contract as `AlertDialog.scrollable`).
              Flexible(
                child: SingleChildScrollView(
                  child: Column(
                    mainAxisSize: MainAxisSize.min,
                    children: [
                      // HEADER — title, optional subtitle/leading, ONE close.
                      Container(
                        padding: const EdgeInsets.symmetric(
                          horizontal: AppMetrics.p24,
                          vertical: AppMetrics.p16,
                        ),
                        decoration: BoxDecoration(
                          color: scheme.surfaceContainerHighest,
                          borderRadius: topRadius,
                        ),
                        child: Row(
                          crossAxisAlignment: CrossAxisAlignment.start,
                          children: [
                            if (leading != null) ...[
                              leading!,
                              const SizedBox(width: AppMetrics.p12),
                            ],
                            Expanded(
                              child: Column(
                                crossAxisAlignment: CrossAxisAlignment.start,
                                mainAxisSize: MainAxisSize.min,
                                children: [
                                  Text(
                                    title,
                                    style: context.typeRoles.titleSection
                                        .copyWith(
                                          fontWeight: FontWeight.w700,
                                          color: scheme.onSurface,
                                        ),
                                    maxLines: 2,
                                    overflow: TextOverflow.ellipsis,
                                  ),
                                  if (subtitle != null) ...[
                                    const SizedBox(height: AppMetrics.p4),
                                    Text(
                                      subtitle!,
                                      style: context.typeRoles.labelMicro
                                          .copyWith(
                                            color: scheme.onSurfaceVariant,
                                          ),
                                      maxLines: 1,
                                      overflow: TextOverflow.ellipsis,
                                    ),
                                  ],
                                ],
                              ),
                            ),
                            IconButton(
                              onPressed:
                                  onClose ?? () => Navigator.of(context).pop(),
                              icon: Icon(
                                Icons.close,
                                semanticLabel:
                                    AppLocalizations.of(context)?.close ??
                                    MaterialLocalizations.of(
                                      context,
                                    ).closeButtonTooltip,
                              ),
                              tooltip:
                                  AppLocalizations.of(context)?.close ??
                                  MaterialLocalizations.of(
                                    context,
                                  ).closeButtonTooltip,
                            ),
                          ],
                        ),
                      ),

                      // BODY — caller content, canonical p24 padding.
                      Padding(
                        padding: const EdgeInsets.all(AppMetrics.p24),
                        child: body,
                      ),
                    ],
                  ),
                ),
              ),

              // ACTIONS — pinned; never inside the scroll region.
              Container(
                padding: const EdgeInsets.symmetric(
                  horizontal: AppMetrics.p24,
                  vertical: AppMetrics.p16,
                ),
                decoration: BoxDecoration(
                  color: scheme.surfaceContainerHighest,
                  borderRadius: bottomRadius,
                ),
                child: actions,
              ),
            ],
          ),
        ),
      ),
    );
  }
}
