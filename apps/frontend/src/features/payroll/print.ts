import { format, texts } from '@/config'
import { slipPrintData } from '@/features/print-templates/data'
import { formatDate } from '@/lib/format'
import type { PayrollRun, PayrollSlip } from './types'

/** รายได้ / รายการหักของสลิปเงินเดือน (ลำดับเดียวกับหน้าจอ) */
export function payslipRows(slip: PayrollSlip): { earnings: [string, string][]; deductions: [string, string][] } {
  const t = texts.payroll.payslip
  return {
    earnings: [
      [t.salary, slip.salary],
      [t.ot, slip.ot],
      ...slip.lines.filter((l) => l.kind === 'earning').map((l) => [l.type.name, l.amount] as [string, string]),
    ],
    deductions: [
      [t.unpaid, slip.unpaid],
      [t.late, slip.late],
      ...slip.lines.filter((l) => l.kind === 'deduction').map((l) => [l.type.name, l.amount] as [string, string]),
      [t.sso, slip.sso],
      [t.pf, slip.pf],
      [t.tax, slip.tax],
      [t.loan, slip.loan],
    ],
  }
}

/** สลิปเงินเดือนทั้งงวด (แม่แบบ hr.payslip) — 1 คนต่อหน้า */
export function payslipsPrintData(companyName: string, run: PayrollRun) {
  const t = texts.payroll.payslip
  return slipPrintData({
    letterhead: null,
    companyName,
    title: t.title,
    docNo: run.document_no,
    period: format(texts.payroll.runs.periodLabel, { start: formatDate(run.period_start), end: formatDate(run.period_end) }),
    slips: run.slips.map((s) => ({
      name: `${s.employee.code} ${s.employee.name}`,
      info: [[t.department, s.department?.name ?? '']],
      ...payslipRows(s),
      net: s.net,
      note: s.bank.account_no ? `${t.bank}: ${s.bank.bank_name} ${s.bank.account_no}` : '',
    })),
  })
}
