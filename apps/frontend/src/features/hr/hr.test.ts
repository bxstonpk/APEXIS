import { describe, expect, it } from 'vitest'
import { apps, visibleApps } from '@/config/apps'
import { daysBetween, monthRange, periodOf, recentPeriods, shiftDay, shiftPeriod } from './types'

describe('รอบค่าแรงครึ่งเดือน', () => {
  it('ปัดวันที่เป็นรอบ 1–15 / 16–สิ้นเดือน', () => {
    expect(periodOf('2026-12-03')).toEqual({ start: '2026-12-01', end: '2026-12-15' })
    expect(periodOf('2026-02-20')).toEqual({ start: '2026-02-16', end: '2026-02-28' })
    expect(periodOf('2028-02-16')).toEqual({ start: '2028-02-16', end: '2028-02-29' })
  })

  it('เลื่อนรอบข้ามเดือน / ปี', () => {
    expect(shiftPeriod('2026-12-16', 1)).toEqual({ start: '2027-01-01', end: '2027-01-15' })
    expect(shiftPeriod('2027-01-01', -1)).toEqual({ start: '2026-12-16', end: '2026-12-31' })
    expect(shiftPeriod('2026-12-01', 1).start).toBe('2026-12-16')
    expect(shiftPeriod('2026-12-16', -1).start).toBe('2026-12-01')
  })

  it('วันทั้งหมดในรอบ + รอบล่าสุด', () => {
    expect(daysBetween('2026-12-16', '2026-12-31')).toHaveLength(16)
    expect(recentPeriods('2026-12-03', 3).map((p) => p.start)).toEqual(['2026-12-01', '2026-11-16', '2026-11-01'])
  })
})

describe('วันที่ของหน้าลงงาน / ปฏิทิน', () => {
  it('เลื่อนวันข้ามเดือน และช่วงของเดือน', () => {
    expect(shiftDay('2026-12-31', 1)).toBe('2027-01-01')
    expect(shiftDay('2026-03-01', -1)).toBe('2026-02-28')
    expect(monthRange('2028-02')).toEqual({ start: '2028-02-01', end: '2028-02-29' })
  })
})

describe('แอปบุคคล', () => {
  it('อยู่ในหน้ารวมแอปและเมนูตามสิทธิ์', () => {
    expect(apps.some((a) => a.key === 'hr')).toBe(true)
    const hr = visibleApps(['hr.timesheet:read', 'hr.pay_run:read']).find((a) => a.key === 'hr')
    expect(hr?.menu.map((m) => m.path)).toEqual(['timesheets', 'calendar', 'jobs', 'pay-runs'])
    expect(visibleApps(['sales.order:read']).some((a) => a.key === 'hr')).toBe(false)
  })
})
