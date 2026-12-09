import { screen } from '@testing-library/react'
import { afterEach, describe, expect, it } from 'vitest'
import { builtinTemplate } from '@/features/print-templates/builtin'
import { renderTemplate, sanitize } from '@/features/print-templates/engine'
import { payslipsPrintData } from '@/features/payroll/print'
import type { PayrollRun } from '@/features/payroll/types'
import { contractorSlipsPrintData, payRunPrintData } from './print'
import type { PayRun, Slip } from './types'

afterEach(() => {
  document.body.innerHTML = ''
})

const ref = (code: string, name: string) => ({ id: code, code, name })
const slip = (over: Partial<Slip> = {}): Slip => ({
  id: 's1', contractor: ref('C001', 'นายสมชาย'), tax_type: 'individual', tax_id: '1100000000001', days: '12', ot_hours: '3', labor: '6000', ot: '450',
  lump_sum: '0', gross: '6450', additions: '200', deductions: '100', advance: '1000', advances: [], net: '5550', wht_rate: '3', wht_estimate: '166.50',
  paid: '0', outstanding: '5550', missing_rates: [],
  projects: [{ project: ref('P1', 'อาคาร A'), days: '12', ot_hours: '3', labor: '6000', ot: '450', lump_sum: '0', total: '6450' }],
  adjustments: [
    { type: ref('BON', 'เบี้ยขยัน'), kind: 'addition', amount: '200', note: '' },
    { type: ref('EQ', 'ค่าอุปกรณ์'), kind: 'deduction', amount: '100', note: '' },
  ],
  ...over,
})
const run: PayRun = {
  id: 'r1', document_no: 'LP2026-000001', period_start: '2026-11-01', period_end: '2026-11-15', description: '', status: 'approved',
  totals: { days: '12', ot_hours: '3', labor: '6000', ot: '450', lump_sum: '0', additions: '200', deductions: '100', advance: '1000', net: '5550' },
  paid: '0', outstanding: '5550', slips: [slip()], journal: null, entry: null, created_by: { id: 'u', name: 'U' }, approved_by: null, approved_at: null,
}

const render = (html: string, data: Record<string, unknown>) => {
  document.body.innerHTML = sanitize(renderTemplate(html, data))
}

describe('พิมพ์ใบสรุปค่าแรง / สลิป', () => {
  it('ใบสรุปค่าแรง: 1 แถวต่อคน (ค่าแรงรวม = ค่าแรง + OT + เหมา, หัก = เงินหัก + เบิก) + ยอดสุทธิตัวอักษร', () => {
    const d = payRunPrintData('บริษัท ก', run)
    expect(d.lines[0]!.cells.map((c) => c.value)).toEqual(['1', 'C001 นายสมชาย', '12', '3', '6,450.00', '200.00', '1,100.00', '5,550.00'])
    expect(d.totals.at(-1)).toMatchObject({ value: '5,550.00', strong: true })
    expect(d.amount_in_words).toBe('ห้าพันห้าร้อยห้าสิบบาทถ้วน')
    expect(d.signatures).toHaveLength(2)
  })

  it('ใบแจ้งค่าแรงรายคน: เงินบวก / หักแยกประเภท, ข้ามรายการที่เป็น 0, หมายเหตุโครงการ + ภาษีประมาณ', () => {
    const d = contractorSlipsPrintData('บริษัท ก', run)
    const s = d.slips[0]!
    expect(s.earnings.map((e) => e.label)).toEqual(['ค่าแรง', 'ค่า OT', 'เบี้ยขยัน'])
    expect(s.deductions).toEqual([{ label: 'ค่าอุปกรณ์', value: '100.00' }, { label: 'หักเงินเบิก', value: '1,000.00' }])
    expect(s.total_earnings).toBe('6,650.00')
    expect(s.total_deductions).toBe('1,100.00')
    expect(s.note).toContain('อาคาร A: 12 วัน · 6,450.00')
    expect(s.note).toContain('166.50')
    render(builtinTemplate('hr.contractor_slip').html, d)
    expect(screen.getByText('C001 นายสมชาย')).toBeInTheDocument()
    expect(screen.getByText('รับสุทธิ 5,550.00')).toBeInTheDocument()
    expect(document.querySelectorAll('.sheet')).toHaveLength(1)
  })

  it('สลิปเงินเดือน: 1 หน้าต่อคน', () => {
    const z = '0'
    const pslip = {
      id: 'p', employee: ref('E01', 'นางสาวสมหญิง'), national_id: '', department: ref('D1', 'บัญชี'),
      bank: { bank_name: 'KBANK', account_no: '111', account_name: '' }, month_salary: '20000', unpaid_days: z, late_minutes: 0, ot_hours: z,
      taxable: z, irregular: z, sso_wage: '15000', lines: [], loans: [], missing: null,
      salary: '20000', unpaid: z, late: z, ot: z, earnings: z, deductions: z, gross: '20000', sso: '750', sso_employer: '750', pf: z, pf_employer: z,
      tax: '200', loan: z, net: '19050',
    }
    const prun = { id: 'r', document_no: 'PR2026-000001', period_start: '2026-11-01', period_end: '2026-11-30', slips: [pslip, { ...pslip, employee: ref('E02', 'นายสอง') }] } as unknown as PayrollRun
    const d = payslipsPrintData('บริษัท ก', prun)
    expect(d.slips[0]!.deductions.map((x) => x.label)).toEqual(['ประกันสังคม', 'ภาษีเงินได้หัก ณ ที่จ่าย'])
    expect(d.slips[0]!.info).toEqual([{ label: 'แผนก', value: 'บัญชี' }])
    render(builtinTemplate('hr.payslip').html, d)
    expect(document.querySelectorAll('.sheet')).toHaveLength(2)
    expect(screen.getByText('E02 นายสอง')).toBeInTheDocument()
  })
})
