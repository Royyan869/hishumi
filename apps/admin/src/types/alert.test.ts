import { describe, expect, it } from 'vitest'
import { ALERT_TYPE, alertTypeLabels, type AlertType } from './alert'

const ALL_ALERT_TYPES = Object.values(ALERT_TYPE) as AlertType[]

const RESOLUTION_ALERT_TYPES = [
  ALERT_TYPE.RESOLUTION_ADMIN_REVIEW,
  ALERT_TYPE.RESOLUTION_SETTLEMENT_PENDING,
  ALERT_TYPE.RESOLUTION_SETTLEMENT_FAILED,
] as const

describe('alert type contract', () => {
  it('exports a label for every registered alert type', () => {
    for (const alertType of ALL_ALERT_TYPES) {
      expect(alertTypeLabels[alertType], `missing label for ${alertType}`).toBeTruthy()
    }
  })

  it('registers the three Resolution alert types', () => {
    expect(ALERT_TYPE.RESOLUTION_ADMIN_REVIEW).toBe('resolution_admin_review')
    expect(ALERT_TYPE.RESOLUTION_SETTLEMENT_PENDING).toBe('resolution_settlement_pending')
    expect(ALERT_TYPE.RESOLUTION_SETTLEMENT_FAILED).toBe('resolution_settlement_failed')

    for (const alertType of RESOLUTION_ALERT_TYPES) {
      expect(alertTypeLabels[alertType]).toBeTruthy()
    }
  })

  it('keeps Resolution alert labels operationally distinct', () => {
    const labels = RESOLUTION_ALERT_TYPES.map((alertType) => alertTypeLabels[alertType])
    expect(new Set(labels).size).toBe(labels.length)
  })
})
