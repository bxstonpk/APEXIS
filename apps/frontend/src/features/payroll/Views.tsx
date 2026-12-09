import { TriangleAlert } from 'lucide-react'
import type { ReactNode } from 'react'
import { Badge } from '@/components'
import { format, texts } from '@/config'
import { formatAmount } from '@/features/accounting/money'
import { RUN_TONES, type PayrollSlip, type PayrollTotals } from './types'

export function RunStatus({ status }: { status: string }) {
  return (
    <Badge tone={RUN_TONES[status] ?? 'neutral'} dot>
      {texts.payroll.statuses[status] ?? status}
    </Badge>
  )
}

const num = 'px-3 py-2 text-right tabular-nums whitespace-nowrap'
const amt = (v: string) => formatAmount(v, { dashZero: true })
const KEYS = ['salary', 'unpaid', 'late', 'ot', 'earnings', 'deductions', 'gross', 'sso', 'pf', 'tax', 'loan'] as const

/** ใบรายคนของงวดเงินเดือน: แถวละคน + รายละเอียด (ลา / สาย / OT / เงินได้-หัก / เงินกู้ / นายจ้างสมทบ) ในแถวย่อย */
export function PayrollSlipsTable({ slips, totals }: { slips: PayrollSlip[]; totals: PayrollTotals }) {
  const t = texts.payroll.runs.slips
  const th = 'px-3 py-2.5 text-[13px] font-medium text-ink-muted'
  if (slips.length === 0) {
    return <p className="rounded-(--radius-panel) border border-dashed border-line-strong bg-surface px-4 py-10 text-center text-sm text-ink-muted">{texts.payroll.runs.empty}</p>
  }
  return (
    <div className="overflow-x-auto rounded-(--radius-panel) border border-line bg-surface shadow-card">
      <table className="w-full min-w-[78rem] border-collapse text-sm">
        <thead>
          <tr className="border-b border-line bg-subtle">
            <th scope="col" className={`${th} text-left`}>{t.employee}</th>
            {KEYS.map((k) => (
              <th key={k} scope="col" className={`${th} text-right`}>{t[k]}</th>
            ))}
            <th scope="col" className={`${th} text-right`}>{t.net}</th>
          </tr>
        </thead>
        {slips.map((s) => {
          const details: ReactNode[] = []
          if (Number(s.unpaid_days) > 0) details.push(format(t.unpaidDays, { days: s.unpaid_days }))
          if (s.late_minutes > 0) details.push(format(t.lateMinutes, { minutes: s.late_minutes }))
          if (Number(s.ot_hours) > 0) details.push(format(t.otHours, { hours: s.ot_hours }))
          for (const l of s.lines) details.push(`${l.type.name}${l.note ? ` (${l.note})` : ''} ${l.kind === 'deduction' ? '−' : '+'}${formatAmount(l.amount)}`)
          for (const l of s.loans) details.push(`${texts.payroll.runs.slips.loan} ${l.document_no} −${formatAmount(l.amount)}`)
          if (Number(s.sso_employer) > 0 || Number(s.pf_employer) > 0) details.push(format(t.employer, { sso: amt(s.sso_employer), pf: amt(s.pf_employer) }))
          return (
            <tbody key={s.employee.id} className="border-b border-line last:border-b-0">
              <tr className="align-top">
                <th scope="row" className="px-3 py-2 text-left font-normal">
                  <span className="block font-mono text-[12px] text-ink-muted">{s.employee.code}</span>
                  <span className="block font-medium">{s.employee.name}</span>
                  {s.department && <span className="block text-[12px] text-ink-muted">{s.department.name}</span>}
                  {s.missing && (
                    <Badge tone="warning">
                      <TriangleAlert aria-hidden className="size-3.5" />
                      {t.missing}
                    </Badge>
                  )}
                </th>
                {KEYS.map((k) => (
                  <td key={k} className={k === 'gross' ? `${num} font-medium` : num}>{amt(s[k])}</td>
                ))}
                <td className={`${num} font-semibold`}>{formatAmount(s.net)}</td>
              </tr>
              {details.length > 0 && (
                <tr>
                  <td colSpan={KEYS.length + 2} className="px-3 pb-2 text-[13px] text-ink-muted">
                    <span className="sr-only">{format(t.detail, { name: s.employee.name })}: </span>
                    {details.map((d, i) => (
                      <span key={i} className="mr-4 inline-block tabular-nums">{d}</span>
                    ))}
                  </td>
                </tr>
              )}
            </tbody>
          )
        })}
        <tfoot>
          <tr className="border-t-2 border-ink/70 font-semibold">
            <th scope="row" className="px-3 py-2 text-right">{t.total}</th>
            {KEYS.map((k) => (
              <td key={k} className={num}>{amt(totals[k])}</td>
            ))}
            <td className={num}>{formatAmount(totals.net)}</td>
          </tr>
        </tfoot>
      </table>
    </div>
  )
}
