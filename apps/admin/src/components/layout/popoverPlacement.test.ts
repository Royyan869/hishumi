import { describe, expect, it } from 'vitest'
import {
  computePopoverPlacement,
  isSamePlacement,
  POPOVER_MARGIN,
  type PopoverPlacement,
  type TriggerRect,
  type ViewportSize,
} from './popoverPlacement'

// A bell near the top-right, as rendered in the h-16 Topbar (trigger height
// 40px, vertically centered → top ≈ 12, height 40).
function topRightBell(viewport: ViewportSize, triggerWidth = 40): TriggerRect {
  const right = viewport.width - 16 // px-4 Topbar padding
  return { top: 12, right, bottom: 52, left: right - triggerWidth }
}

function assertContained(viewport: ViewportSize, p: PopoverPlacement) {
  expect(p.left).toBeGreaterThanOrEqual(POPOVER_MARGIN)
  expect(p.left + p.width).toBeLessThanOrEqual(viewport.width - POPOVER_MARGIN)
  expect(p.top).toBeGreaterThanOrEqual(POPOVER_MARGIN)
  expect(p.top + p.maxHeight).toBeLessThanOrEqual(viewport.height - POPOVER_MARGIN + 1e-9)
  expect(p.width).toBeGreaterThan(0)
}

const VIEWPORTS: { name: string; viewport: ViewportSize }[] = [
  { name: 'desktop wide', viewport: { width: 1440, height: 900 } },
  { name: 'laptop', viewport: { width: 1280, height: 800 } },
  { name: 'tablet landscape', viewport: { width: 1024, height: 768 } },
  { name: 'tablet portrait', viewport: { width: 768, height: 1024 } },
  { name: 'mobile portrait', viewport: { width: 360, height: 740 } },
  { name: 'mobile landscape', viewport: { width: 740, height: 360 } },
]

describe('computePopoverPlacement (viewport-adaptive)', () => {
  it.each(VIEWPORTS)('stays fully inside the viewport on $name', ({ viewport }) => {
    const p = computePopoverPlacement(viewport, topRightBell(viewport))
    assertContained(viewport, p)
    // No horizontal overflow by construction.
    expect(p.left + p.width).toBeLessThanOrEqual(viewport.width)
  })

  it.each(VIEWPORTS)('keeps full preferred width on $name when it fits', ({ viewport }) => {
    const p = computePopoverPlacement(viewport, topRightBell(viewport))
    if (viewport.width >= 384 + POPOVER_MARGIN * 2) {
      expect(p.width).toBe(384)
    } else {
      expect(p.width).toBe(viewport.width - POPOVER_MARGIN * 2)
    }
  })

  it('right-aligns to the trigger on desktop (no visual regression)', () => {
    const viewport = { width: 1440, height: 900 }
    const trigger = topRightBell(viewport)
    const p = computePopoverPlacement(viewport, trigger)
    expect(p.placement).toBe('below')
    expect(p.left + p.width).toBe(trigger.right)
    expect(p.top).toBe(trigger.bottom + 8)
    expect(p.width).toBe(384)
  })

  it('never overflows the left edge when the trigger is near the left', () => {
    const viewport = { width: 360, height: 740 }
    const trigger: TriggerRect = { top: 12, right: 60, bottom: 52, left: 20 }
    const p = computePopoverPlacement(viewport, trigger)
    assertContained(viewport, p)
    expect(p.left).toBe(POPOVER_MARGIN)
  })

  it('flips above the trigger when there is no usable space below', () => {
    const viewport = { width: 1280, height: 800 }
    // Trigger pinned near the bottom (e.g. scrolled shell) with almost no
    // space below but plenty above.
    const trigger: TriggerRect = { top: 700, right: 1264, bottom: 740, left: 1224 }
    const p = computePopoverPlacement(viewport, trigger)
    expect(p.placement).toBe('above')
    assertContained(viewport, p)
    expect(p.maxHeight).toBeGreaterThanOrEqual(200)
    expect(p.top + p.maxHeight).toBeLessThanOrEqual(trigger.top - 8 + 1e-9)
  })

  it('prefers below even when both sides fit (stable desktop behavior)', () => {
    const viewport = { width: 1280, height: 800 }
    const trigger: TriggerRect = { top: 400, right: 1264, bottom: 440, left: 1224 }
    const p = computePopoverPlacement(viewport, trigger)
    expect(p.placement).toBe('below')
    assertContained(viewport, p)
  })

  it('caps height to the visible space on short landscape viewports', () => {
    const viewport = { width: 740, height: 360 }
    const p = computePopoverPlacement(viewport, topRightBell(viewport))
    assertContained(viewport, p)
    // 360 - 52 - 8 - 8 = 292 available below the bell.
    expect(p.maxHeight).toBe(360 - 52 - 8 - 8)
  })

  it('shrinks the panel instead of overflowing on very narrow viewports', () => {
    const viewport = { width: 300, height: 600 }
    const p = computePopoverPlacement(viewport, topRightBell(viewport))
    assertContained(viewport, p)
    expect(p.width).toBe(300 - POPOVER_MARGIN * 2)
  })
})

describe('isSamePlacement', () => {
  it('detects equal and changed placements for the no-loop guard', () => {
    const viewport = { width: 1440, height: 900 }
    const trigger = topRightBell(viewport)
    const a = computePopoverPlacement(viewport, trigger)
    const b = computePopoverPlacement(viewport, trigger)
    expect(isSamePlacement(a, b)).toBe(true)
    expect(isSamePlacement(null, null)).toBe(true)
    expect(isSamePlacement(a, null)).toBe(false)
    expect(isSamePlacement(null, a)).toBe(false)
    const moved = computePopoverPlacement(
      { width: 360, height: 740 },
      topRightBell({ width: 360, height: 740 })
    )
    expect(isSamePlacement(a, moved)).toBe(false)
  })
})
