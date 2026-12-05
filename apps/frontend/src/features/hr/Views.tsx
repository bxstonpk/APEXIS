import { TriangleAlert } from 'lucide-react'
import { Badge } from '@/components'
import { format, texts } from '@/config'
import { formatAmount, sum } from '@/features/accounting/money'
import { formatDate } from '@/lib/format'
import { PAY_RUN_TONES, type Slip, type Totals } from './types'

export function PayRunStatus({ status }: { status: string }) {
  return (
    <Badge tone={PAY_RUN_TONES[status] ?? 'neutral'} dot>
      {texts.hr.payRunStatuses[status] ?? status}
    </Badge>
  )
}

const num = 'px-3 py-2 text-right tabular-nums whitespace-nowrap'
const amt = (v: string) => formatAmount(v, { dashZero: true })

/**
 * ใบรายคนของใบสรุปค่าแรง: แถวละคน (วัน / OT / ค่าแรง / งานเหมา / บวก / หัก / สุทธิ / ภาษีประมาณ / จ่ายแล้ว)
 * รายละเอียดแยกโครงการ + เงินบวก-หัก อยู่ในแถวย่อยใต้แต่ละคน
 */
export function SlipsTable({ slips, totals, showPaid }: { slips: Slip[]; totals: Totals; showPaid: boolean }) {
  const t = texts.hr.payRuns.slips
  const th = 'px-3 py-2.5 text-[13px] font-medium text-ink-muted'
  if (slips.length === 0) {
    return <p className="rounded-(--radius-panel) border border-dashed border-line-strong bg-surface px-4 py-10 text-center text-sm text-ink-muted">{texts.hr.payRuns.empty}</p>
  }
  return (
    <div className="overflow-x-auto rounded-(--radius-panel) border border-line bg-surface shadow-card">
      <table className="w-full min-w-[70rem] border-collapse text-sm">
        <thead>
          <tr className="border-b border-line bg-subtle">
            <th scope="col" className={`${th} text-left`}>{t.contractor}</th>
            <th scope="col" className={`${th} text-right`}>{t.days}</th>
            <th scope="col" className={`${th} text-right`}>{t.ot}</th>
            <th scope="col" className={`${th} text-right`}>{t.labor}</th>
            <th scope="col" className={`${th} text-right`}>{t.otAmount}</th>
            <th scope="col" className={`${th} text-right`}>{t.lumpSum}</th>
            <th scope="col" className={`${th} text-right`}>{t.additions}</th>
            <th scope="col" className={`${th} text-right`}>{t.deductions}</th>
            <th scope="col" className={`${th} text-right`}>{t.advance}</th>
            <th scope="col" className={`${th} text-right`}>{t.net}</th>
            <th scope="col" className={`${th} text-right`}>{t.wht}</th>
            {showPaid && <th scope="col" className={`${th} text-right`}>{t.paid}</th>}
          </tr>
        </thead>
        {slips.map((s) => (
          <tbody key={s.contractor.id} className="border-b border-line last:border-b-0">
            <tr className="align-top">
              <th scope="row" className="px-3 py-2 text-left font-normal">
                <span className="block font-mono text-[12px] text-ink-muted">{s.contractor.code}</span>
                <span className="block font-medium">{s.contractor.name}</span>
                {s.missing_rates.length > 0 && (
                  <span className="mt-1 flex flex-col gap-1">
                    {s.missing_rates.map((m) => (
                      <Badge key={`${m.date}-${m.project.id}`} tone="warning">
                        <TriangleAlert aria-hidden className="size-3.5" />
                        {format(t.missingRate, { date: formatDate(m.date), project: m.project.code })}
                      </Badge>
                    ))}
                  </span>
                )}
              </th>
              <td className={num}>{amt(s.days)}</td>
              <td className={num}>{amt(s.ot_hours)}</td>
              <td className={num}>{amt(s.labor)}</td>
              <td className={num}>{amt(s.ot)}</td>
              <td className={num}>{amt(s.lump_sum)}</td>
              <td className={num}>{amt(s.additions)}</td>
              <td className={num}>{amt(s.deductions)}</td>
              <td className={num}>{amt(s.advance)}</td>
              <td className={`${num} font-semibold`}>{formatAmount(s.net)}</td>
              <td className={`${num} text-ink-muted`}>{amt(s.wht_estimate)}</td>
              {showPaid && <td className={num}>{amt(s.paid)}</td>}
            </tr>
            {(s.projects.length > 1 || s.adjustments.length > 0 || s.advances.length > 0) && (
              <tr>
                <td colSpan={showPaid ? 12 : 11} className="px-3 pb-3">
                  <details className="rounded-(--radius-control) bg-subtle px-3 py-2 text-[13px]">
                    <summary className="cursor-pointer text-ink-muted">{format(t.detail, { name: s.contractor.name })}</summary>
                    <table className="mt-2 w-full border-collapse">
                      <tbody>
                        {s.projects.map((p) => (
                          <tr key={p.project.id}>
                            <td className="py-1 pr-3">
                              {t.project} {p.project.code} {p.project.name}
                            </td>
                            <td className="py-1 pr-3 text-right tabular-nums">
                              {amt(p.days)} {t.days}
                            </td>
                            <td className="py-1 pr-3 text-right tabular-nums">
                              {amt(p.ot_hours)} {t.ot}
                            </td>
                            <td className="py-1 pr-3 text-right tabular-nums">{t.lumpSum} {amt(p.lump_sum)}</td>
                            <td className="py-1 text-right font-medium tabular-nums">{formatAmount(p.total)}</td>
                          </tr>
                        ))}
                        {s.advances.map((a) => (
                          <tr key={a.id}>
                            <td className="py-1 pr-3" colSpan={4}>
                              {t.advance} {a.document_no} · {formatDate(a.date)}
                            </td>
                            <td className="py-1 text-right tabular-nums">−{formatAmount(a.amount)}</td>
                          </tr>
                        ))}
                        {s.adjustments.map((a, i) => (
                          <tr key={`${a.type.id}-${i}`}>
                            <td className="py-1 pr-3" colSpan={4}>
                              {a.type.name}
                              {a.note && <span className="text-ink-muted"> · {a.note}</span>}
                            </td>
                            <td className="py-1 text-right tabular-nums">
                              {a.kind === 'deduction' ? '−' : '+'}
                              {formatAmount(a.amount)}
                            </td>
                          </tr>
                        ))}
                      </tbody>
                    </table>
                  </details>
                </td>
              </tr>
            )}
          </tbody>
        ))}
        <tfoot>
          <tr className="border-t-2 border-ink/70 font-semibold">
            <th scope="row" className="px-3 py-2 text-right">{t.total}</th>
            <td className={num}>{amt(totals.days)}</td>
            <td className={num}>{amt(totals.ot_hours)}</td>
            <td className={num}>{amt(totals.labor)}</td>
            <td className={num}>{amt(totals.ot)}</td>
            <td className={num}>{amt(totals.lump_sum)}</td>
            <td className={num}>{amt(totals.additions)}</td>
            <td className={num}>{amt(totals.deductions)}</td>
            <td className={num}>{amt(totals.advance)}</td>
            <td className={num}>{formatAmount(totals.net)}</td>
            <td className={num}>{formatAmount(sum(slips.map((s) => s.wht_estimate)), { dashZero: true })}</td>
            {showPaid && <td className={num}>{formatAmount(sum(slips.map((s) => s.paid)), { dashZero: true })}</td>}
          </tr>
        </tfoot>
      </table>
    </div>
  )
}
