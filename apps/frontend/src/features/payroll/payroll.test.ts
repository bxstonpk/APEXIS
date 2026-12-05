import { describe, expect, it } from 'vitest'
import { apps } from '@/config/apps'
import { bankRows, payrollPeriod, recentPayrollPeriods, type PayrollSlip } from './types'

describe('งวดเงินเดือน', () => {
  it('เดือนละครั้ง = ทั้งเดือน, เดือนละ 2 รอบ = 1–15 / 16–สิ้นเดือน', () => {
    expect(payrollPeriod('monthly', '2026-02-20')).toEqual({ start: '2026-02-01', end: '2026-02-28', part: 'full' })
    expect(payrollPeriod('semimonthly', '2026-12-03')).toEqual({ start: '2026-12-01', end: '2026-12-15', part: 'first' })
    expect(payrollPeriod('semimonthly', '2028-02-16')).toEqual({ start: '2028-02-16', end: '2028-02-29', part: 'second' })
  })

  it('งวดล่าสุดย้อนข้ามปี', () => {
    expect(recentPayrollPeriods('monthly', '2027-01-10', 3).map((p) => p.start)).toEqual(['2027-01-01', '2026-12-01', '2026-11-01'])
    expect(recentPayrollPeriods('semimonthly', '2027-01-10', 4).map((p) => p.start)).toEqual(['2027-01-01', '2026-12-16', '2026-12-01', '2026-11-16'])
  })

  it('ไฟล์โอน: เฉพาะสุทธิ > 0, ชื่อบัญชีว่าง = ชื่อพนักงาน', () => {
    const slip = (code: string, net: string, accountName: string) =>
      ({ employee: { id: code, code, name: `name ${code}` }, net, bank: { bank_name: 'KBANK', account_no: '1', account_name: accountName } }) as PayrollSlip
    expect(bankRows([slip('E1', '100.50', ''), slip('E2', '0', 'x')])).toEqual([
      { code: 'E1', name: 'name E1', bank: 'KBANK', accountNo: '1', accountName: 'name E1', amount: '100.50' },
    ])
  })

  it('แอปเงินเดือนอยู่ในหน้ารวมแอป', () => {
    expect(apps.find((a) => a.key === 'payroll')?.menu.map((m) => m.path)).toContain('runs')
  })
})
