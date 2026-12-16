// Viewport-aware popover placement (Phase 2D.3C).
//
// Pure geometry: given the visible viewport size and the trigger's client
// rect, compute a fixed-position panel that stays fully inside the viewport
// on EVERY size — not just mobile. No DOM access here, so the math is fully
// unit-testable in jsdom (which cannot do real layout).

export interface ViewportSize {
  width: number
  height: number
}

export interface TriggerRect {
  top: number
  right: number
  bottom: number
  left: number
}

export interface PopoverPlacement {
  top: number
  left: number
  width: number
  maxHeight: number
  placement: 'below' | 'above'
}

/** Preferred panel width (matches the former `sm:w-96`). */
export const POPOVER_PANEL_WIDTH = 384
/** Minimum gap to the viewport edges and to the trigger. */
export const POPOVER_MARGIN = 8
export const POPOVER_GAP = 8
/**
 * When the space below the trigger is smaller than this, the panel flips
 * above the trigger — but only if there is more room above.
 */
export const POPOVER_MIN_VISIBLE_HEIGHT = 200

export function isSamePlacement(
  a: PopoverPlacement | null,
  b: PopoverPlacement | null
): boolean {
  if (a === null || b === null) return a === b
  return (
    a.top === b.top &&
    a.left === b.left &&
    a.width === b.width &&
    a.maxHeight === b.maxHeight &&
    a.placement === b.placement
  )
}

/**
 * Compute a fixed-position panel rect clamped into the viewport.
 *
 * - Horizontal: prefer right-aligning to the trigger (current desktop
 *   look); clamp into `[margin, viewport.width - margin - width]` so the
 *   panel never leaves the viewport left or right. The panel shrinks below
 *   its preferred width on viewports narrower than the panel.
 * - Vertical: prefer below the trigger; flip above only when the space
 *   below is cramped AND there is more room above. `maxHeight` is exactly
 *   the available space, so header + scrollable list + footer always fit
 *   without clipping the viewport.
 */
export function computePopoverPlacement(
  viewport: ViewportSize,
  trigger: TriggerRect,
  opts?: {
    panelWidth?: number
    margin?: number
    gap?: number
    minVisibleHeight?: number
  }
): PopoverPlacement {
  const panelWidth = opts?.panelWidth ?? POPOVER_PANEL_WIDTH
  const margin = opts?.margin ?? POPOVER_MARGIN
  const gap = opts?.gap ?? POPOVER_GAP
  const minVisibleHeight = opts?.minVisibleHeight ?? POPOVER_MIN_VISIBLE_HEIGHT

  const width = Math.max(0, Math.min(panelWidth, viewport.width - margin * 2))

  const preferredLeft = trigger.right - width
  const maxLeft = Math.max(margin, viewport.width - margin - width)
  const left = Math.min(Math.max(preferredLeft, margin), maxLeft)

  const spaceBelow = viewport.height - trigger.bottom - gap - margin
  const spaceAbove = trigger.top - gap - margin
  const placeAbove = spaceBelow < minVisibleHeight && spaceAbove > spaceBelow
  const maxHeight = Math.max(0, placeAbove ? spaceAbove : spaceBelow)
  const top = placeAbove ? trigger.top - gap - maxHeight : trigger.bottom + gap

  return {
    top: Math.max(margin, top),
    left,
    width,
    maxHeight,
    placement: placeAbove ? 'above' : 'below',
  }
}
