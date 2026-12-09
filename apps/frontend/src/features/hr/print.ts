import { format, texts } from '@/config'
import { formatAmount, toString, toUnits } from '@/features/accounting/money'
import { slipPrintData, tableDocument } from '@/features/print-templates/data'
import { formatDate } from '@/lib/format'
import type { PayRun, Slip } from './types'

/** ข้อมูลพิมพ์ของใบสรุปค่าแรงผู้รับเหมา (แม่แบบ hr.pay_run / hr.contractor_slip) */

const period = (x: PayRun) => format(texts.hr.payRuns.periodLabel, { start: formatDate(x.period_start), end: formatDate(x.period_end) })
const add = (...vs: string[]) => toString(vs.reduce((acc, v) => acc + toUnits(v), 0n))

/** ใบสรุปค่าแรง (hr.pay_run) — 1 แถวต่อผู้รับเหมา + ยอดรวม + ลงนามผู้จัดทำ / ผู้อนุมัติ */
export function payRunPrintData(companyName: string, x: PayRun) {
  const p = texts.hr.payRuns.print
  const c = texts.hr.payRuns.slips
  const f = texts.hr.payRuns.fields
  const right = 'right' as const
  return tableDocument({
    letterhead: null,
    companyName,
    copyLabel: '',
    title: p.title,
    docNo: x.document_no,
    info: [
      [f.period, period(x)],
      [f.status, texts.hr.payRunStatuses[x.status] ?? x.status],
    ],
    party: x.description ? { label: f.description, name: x.description } : null,
    columns: [
      { label: p.seq, align: 'center', width: '2.5rem' },
      { label: c.contractor, align: 'left', width: '' },
      { label: c.days, align: 'right', width: '3.5rem' },
      { label: c.ot, align: 'right', width: '4rem' },
      { label: p.gross, align: 'right', width: '6.5rem' },
      { label: c.additions, align: 'right', width: '5.5rem' },
      { label: p.deduct, align: 'right', width: '6rem' },
      { label: c.net, align: 'right', width: '6.5rem' },
    ],
    lines: x.slips.map((s, i) => {
      const gross = add(s.labor, s.ot, s.lump_sum)
      const deduct = add(s.deductions, s.advance)
      return {
        no: i + 1,
        description: s.contractor.name,
        detail: s.contractor.code,
        quantity: s.days,
        unit_price: '',
        amount: s.net,
        cells: [
          { value: String(i + 1), align: 'center' as const },
          { value: `${s.contractor.code} ${s.contractor.name}` },
          { value: s.days, align: right },
          { value: s.ot_hours, align: right },
          { value: formatAmount(gross), align: right },
          { value: formatAmount(s.additions), align: right },
          { value: formatAmount(deduct), align: right },
          { value: formatAmount(s.net), align: right },
        ],
      }
    }),
    totals: [
      { label: p.gross, value: formatAmount(add(x.totals.labor, x.totals.ot, x.totals.lump_sum)), raw: add(x.totals.labor, x.totals.ot, x.totals.lump_sum), strong: false },
      { label: c.additions, value: formatAmount(x.totals.additions), raw: x.totals.additions, strong: false },
      { label: p.deduct, value: formatAmount(add(x.totals.deductions, x.totals.advance)), raw: add(x.totals.deductions, x.totals.advance), strong: false },
      { label: p.total, value: formatAmount(x.totals.net), raw: x.totals.net, strong: true },
    ],
    amountInWords: x.totals.net,
    signatures: [p.signPreparer, p.signApprover],
  })
}

/** รายได้ / รายการหักของผู้รับเหมาหนึ่งคน (เงินบวก / หักแยกตามประเภท) */
export function contractorSlipRows(s: Slip): { earnings: [string, string][]; deductions: [string, string][] } {
  const c = texts.hr.payRuns.slips
  return {
    earnings: [
      [c.labor, s.labor],
      [c.otAmount, s.ot],
      [c.lumpSum, s.lump_sum],
      ...s.adjustments.filter((a) => a.kind === 'addition').map((a) => [a.type.name, a.amount] as [string, string]),
    ],
    deductions: [
      ...s.adjustments.filter((a) => a.kind === 'deduction').map((a) => [a.type.name, a.amount] as [string, string]),
      [c.advance, s.advance],
    ],
  }
}

/** ใบแจ้งค่าแรงรายคน (hr.contractor_slip) — 1 คนต่อหน้า; หมายเหตุ = ค่าแรงตามโครงการ + ภาษีหัก ณ ที่จ่าย (ประมาณ) */
export function contractorSlipsPrintData(companyName: string, x: PayRun) {
  const p = texts.hr.payRuns.print
  return slipPrintData({
    letterhead: null,
    companyName,
    title: p.slipTitle,
    docNo: x.document_no,
    period: period(x),
    slips: x.slips.map((s) => ({
      name: `${s.contractor.code} ${s.contractor.name}`,
      info: [
        [p.taxId, s.tax_id],
        [p.workDays, s.days],
        [p.otHours, toUnits(s.ot_hours) > 0n ? s.ot_hours : ''],
      ],
      ...contractorSlipRows(s),
      net: s.net,
      note: [
        ...s.projects.map((pr) => format(p.projectLine, { project: pr.project.name, days: pr.days, total: formatAmount(pr.total) })),
        toUnits(s.wht_estimate) > 0n ? `${p.wht} ${formatAmount(s.wht_estimate)}` : '',
      ]
        .filter(Boolean)
        .join('\n'),
    })),
  })
}
