import { describe, expect, it } from 'vitest'
import type { AppealReport } from '@/shared/types/domain'

describe('CRM Appeals types and conversion formatting', () => {
  it('supports empty and populated appeal report conversion rate', () => {
    const emptyReport: AppealReport = {
      rows: [],
      total_appeals: 0,
      with_application: 0,
      with_completed_cert: 0,
      closed_without_app_by_loss: {},
      unique_calls_count: 0,
      unique_applications_count: 0,
      unique_certificates_count: 0,
      total_amount: 0,
      conversion_rate: null
    }
    expect(emptyReport.conversion_rate).toBeNull()

    const populated: AppealReport = {
      ...emptyReport,
      total_appeals: 3,
      with_application: 2,
      with_completed_cert: 2,
      unique_calls_count: 3,
      unique_applications_count: 3,
      unique_certificates_count: 2,
      conversion_rate: 66.67
    }
    expect(populated.conversion_rate).toBe(66.67)
  })
})
