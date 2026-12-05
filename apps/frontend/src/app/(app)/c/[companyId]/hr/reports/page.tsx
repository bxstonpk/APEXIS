import type { Metadata } from 'next'
import Form from 'next/form'
import Link from 'next/link'
import type { ReactNode } from 'react'
import { Alert, Button, SelectField, TextField } from '@/components'
import { format, texts } from '@/config'
import type { CsvCell } from '@/features/accounting/csv'
import { formatAmount, plainAmount } from '@/features/accounting/money'
import { ReportActions } from '@/features/accounting/ReportActions'
import { hrApi, hrPage, type Ref } from '@/features/hr/types'
import { RefFilter } from '@/features/organization/pages'
import { ReportTable } from '@/features/reports/ReportTable'
import { formatDate, today } from '@/lib/format'
import { errorMessage } from '@/lib/http'
import { backendGet } from '@/lib/server/backend'
import { getCompanyContext } from '@/lib/server/company'
import { loadRef } from '@/lib/server/list'
import { param, type SearchParams } from '@/lib/url'

export const metadata: Metadata = { title: texts.hr.reports.pageTitle }

type Props = { params: Promise<{ companyId: string }>; searchParams: Promise<SearchParams> }

const BOOKS = ['hr-attendance', 'hr-project-labor', 'hr-contractor-summary', 'hr-outstanding'] as const
type Book = (typeof BOOKS)[number]

type Attendance = { rows: { contractor: Ref; project: Ref; work_days: number; leave: number; absent: number; days: string; ot_hours: string }[]; days: string; ot_hours: string }
type LaborRow = { project?: Ref; contractor?: Ref; days: string; ot_hours: string; labor: string; ot: string; lump_sum: string; total: string }
type Labor = { rows: LaborRow[]; totals: LaborRow }
type SummaryRow = {
  contractor?: Ref
  tax_id?: string
  slips: number
  days: string
  ot_hours: string
  gross: string
  additions: string
  deductions: string
  advance: string
  net: string
  wht_estimate: string
  paid: string
  outstanding: string
}
type Summary = { rows: SummaryRow[]; totals: SummaryRow }
type Outstanding = {
  rows: { pay_run: Ref; slip_id: string; period_start: string; period_end: string; contractor: Ref; net: string; paid: string; outstanding: string }[]
  net: string
  paid: string
  outstanding: string
}

const num = 'px-3 py-2 text-right tabular-nums whitespace-nowrap print:py-0.5'
const totalCell = `${num} border-b-4 border-double border-ink/70`
const cell = 'px-3 py-2'
const refText = (r?: Ref) => (r?.id ? `${r.code} ${r.name}` : '')

/**
 * รายงานบุคคล — ?book=&start_date=&end_date=&project_site_id=&contractor_id= ส่งต่อ GET /reports (แต่ละรายงาน 1 query GROUP BY ใน DB)
 * ค่าแรงค้างจ่าย: ไม่กรองช่วงวันที่ = ทุกรอบ
 */
export default async function Page({ params, searchParams }: Props) {
  const { companyId } = await params
  const sp = await searchParams
  const ctx = await getCompanyContext(companyId)
  if (!ctx) return null
  const t = texts.hr.reports
  const c = t.columns
  const runsPath = hrPage(companyId, 'pay-runs')
  const book: Book = (BOOKS as readonly string[]).includes(param(sp, 'book')) ? (param(sp, 'book') as Book) : BOOKS[0]
  const end = param(sp, 'end_date') || today()
  const start = param(sp, 'start_date') || `${end.slice(0, 8)}01`
  const ranged = book !== 'hr-outstanding' || !!param(sp, 'start_date')
  const query = new URLSearchParams({ book })
  if (book !== 'hr-outstanding' || param(sp, 'start_date')) query.set('start_date', start)
  if (book !== 'hr-outstanding' || param(sp, 'end_date')) query.set('end_date', end)
  for (const k of ['project_site_id', 'contractor_id']) if (param(sp, k)) query.set(k, param(sp, k))
  const [res, project, contractor] = await Promise.all([
    backendGet<unknown>(hrApi.reports(companyId), query).then(
      (r) => ({ data: r.data }),
      (err: unknown) => ({ error: errorMessage(err) }),
    ),
    loadRef(hrApi.projects(companyId), param(sp, 'project_site_id')),
    loadRef(hrApi.contractors(companyId), param(sp, 'contractor_id')),
  ])
  const period = ranged ? format(texts.reports.period, { start: formatDate(start), end: formatDate(end) }) : ''
  const head: CsvCell[][] = [[ctx.company.name], [t.books[book]!, period], []]
  let table: ReactNode = null
  let csv: CsvCell[][] = []

  if ('data' in res && book === 'hr-attendance') {
    const d = res.data as Attendance
    csv = [...head, [c.contractor, c.project, c.workDays, c.days, c.ot, c.leave, c.absent],
      ...d.rows.map((r) => [refText(r.contractor), refText(r.project), r.work_days, plainAmount(r.days), plainAmount(r.ot_hours), r.leave, r.absent]),
      ['', c.sum, '', plainAmount(d.days), plainAmount(d.ot_hours), d.rows.reduce((a, r) => a + r.leave, 0), d.rows.reduce((a, r) => a + r.absent, 0)]]
    table = (
      <ReportTable minWidth="52rem" head={[c.contractor, c.project]} numHead={[c.workDays, c.days, c.ot, c.leave, c.absent]} empty={d.rows.length === 0}
        foot={
          <tr className="border-t-2 border-ink/70 font-semibold">
            <td colSpan={3} className={`${cell} text-right`}>{c.sum}</td>
            <td className={totalCell}>{formatAmount(d.days)}</td>
            <td className={totalCell}>{formatAmount(d.ot_hours)}</td>
            <td className={totalCell}>{d.rows.reduce((a, r) => a + r.leave, 0) || '–'}</td>
            <td className={totalCell}>{d.rows.reduce((a, r) => a + r.absent, 0) || '–'}</td>
          </tr>
        }>
        {d.rows.map((r) => (
          <tr key={`${r.contractor.id}-${r.project.id}`} className="border-b border-line break-inside-avoid">
            <td className={cell}>{refText(r.contractor)}</td>
            <td className={cell}>{refText(r.project) || '–'}</td>
            <td className={num}>{r.work_days || '–'}</td>
            <td className={num}>{formatAmount(r.days, { dashZero: true })}</td>
            <td className={num}>{formatAmount(r.ot_hours, { dashZero: true })}</td>
            <td className={num}>{r.leave || '–'}</td>
            <td className={num}>{r.absent || '–'}</td>
          </tr>
        ))}
      </ReportTable>
    )
  }

  if ('data' in res && book === 'hr-project-labor') {
    const d = res.data as Labor
    const nums = (r: LaborRow) => [r.days, r.ot_hours, r.labor, r.ot, r.lump_sum, r.total]
    csv = [...head, [c.project, c.contractor, c.days, c.ot, c.labor, c.otAmount, c.lumpSum, c.total],
      ...d.rows.map((r) => [refText(r.project), refText(r.contractor), ...nums(r).map(plainAmount)]), ['', c.sum, ...nums(d.totals).map(plainAmount)]]
    table = (
      <ReportTable minWidth="60rem" head={[c.project, c.contractor]} numHead={[c.days, c.ot, c.labor, c.otAmount, c.lumpSum, c.total]} empty={d.rows.length === 0}
        foot={
          <tr className="border-t-2 border-ink/70 font-semibold">
            <td colSpan={2} className={`${cell} text-right`}>{c.sum}</td>
            {nums(d.totals).map((v, i) => <td key={i} className={totalCell}>{formatAmount(v, { dashZero: true })}</td>)}
          </tr>
        }>
        {d.rows.map((r, i) => (
          <tr key={`${r.project?.id}-${r.contractor?.id}`} className="border-b border-line break-inside-avoid">
            <td className={cell}>{i > 0 && d.rows[i - 1]!.project?.id === r.project?.id ? '' : refText(r.project)}</td>
            <td className={cell}>{refText(r.contractor)}</td>
            {nums(r).map((v, j) => <td key={j} className={j === 5 ? `${num} font-medium` : num}>{formatAmount(v, { dashZero: true })}</td>)}
          </tr>
        ))}
      </ReportTable>
    )
  }

  if ('data' in res && book === 'hr-contractor-summary') {
    const d = res.data as Summary
    const nums = (r: SummaryRow) => [r.days, r.ot_hours, r.gross, r.additions, r.deductions, r.advance, r.net, r.wht_estimate, r.paid, r.outstanding]
    csv = [...head, [c.contractor, c.taxId, c.slips, c.days, c.ot, c.gross, c.additions, c.deductions, c.advance, c.net, c.wht, c.paid, c.outstanding],
      ...d.rows.map((r) => [refText(r.contractor), r.tax_id ?? '', r.slips, ...nums(r).map(plainAmount)]), [c.sum, '', d.totals.slips, ...nums(d.totals).map(plainAmount)]]
    table = (
      <ReportTable minWidth="82rem" head={[c.contractor, c.taxId]} numHead={[c.slips, c.days, c.ot, c.gross, c.additions, c.deductions, c.advance, c.net, c.wht, c.paid, c.outstanding]}
        empty={d.rows.length === 0}
        foot={
          <tr className="border-t-2 border-ink/70 font-semibold">
            <td colSpan={2} className={`${cell} text-right`}>{c.sum}</td>
            <td className={totalCell}>{d.totals.slips}</td>
            {nums(d.totals).map((v, i) => <td key={i} className={totalCell}>{formatAmount(v, { dashZero: true })}</td>)}
          </tr>
        }>
        {d.rows.map((r) => (
          <tr key={r.contractor?.id} className="border-b border-line break-inside-avoid">
            <td className={cell}>{refText(r.contractor)}</td>
            <td className={`${cell} font-mono text-[13px] whitespace-nowrap`}>{r.tax_id || '–'}</td>
            <td className={num}>{r.slips}</td>
            {nums(r).map((v, j) => <td key={j} className={j === 6 ? `${num} font-medium` : num}>{formatAmount(v, { dashZero: true })}</td>)}
          </tr>
        ))}
      </ReportTable>
    )
  }

  if ('data' in res && book === 'hr-outstanding') {
    const d = res.data as Outstanding
    csv = [...head, [c.payRun, c.period, c.contractor, c.net, c.paid, c.outstanding],
      ...d.rows.map((r) => [r.pay_run.code, `${r.period_start} – ${r.period_end}`, refText(r.contractor), plainAmount(r.net), plainAmount(r.paid), plainAmount(r.outstanding)]),
      ['', '', c.sum, plainAmount(d.net), plainAmount(d.paid), plainAmount(d.outstanding)]]
    table = (
      <ReportTable minWidth="56rem" head={[c.payRun, c.period, c.contractor]} numHead={[c.net, c.paid, c.outstanding]} empty={d.rows.length === 0}
        foot={
          <tr className="border-t-2 border-ink/70 font-semibold">
            <td colSpan={3} className={`${cell} text-right`}>{c.sum}</td>
            <td className={totalCell}>{formatAmount(d.net)}</td>
            <td className={totalCell}>{formatAmount(d.paid, { dashZero: true })}</td>
            <td className={totalCell}>{formatAmount(d.outstanding)}</td>
          </tr>
        }>
        {d.rows.map((r) => (
          <tr key={r.slip_id} className="border-b border-line break-inside-avoid">
            <td className={cell}>
              <Link href={`${runsPath}/${r.pay_run.id}`} className="font-mono text-[13px] whitespace-nowrap text-primary hover:underline print:text-ink">
                {r.pay_run.code}
              </Link>
            </td>
            <td className={`${cell} whitespace-nowrap`}>{format(texts.hr.payRuns.periodLabel, { start: formatDate(r.period_start), end: formatDate(r.period_end) })}</td>
            <td className={cell}>{refText(r.contractor)}</td>
            <td className={num}>{formatAmount(r.net)}</td>
            <td className={num}>{formatAmount(r.paid, { dashZero: true })}</td>
            <td className={`${num} font-medium`}>{formatAmount(r.outstanding)}</td>
          </tr>
        ))}
      </ReportTable>
    )
  }

  return (
    <div className="flex flex-col gap-5">
      <header className="flex flex-wrap items-end justify-between gap-3 border-b border-line pb-4">
        <div>
          <p className="text-[13px] text-ink-muted print:text-ink">{ctx.company.name}</p>
          <h1 className="text-[22px] leading-tight font-semibold tracking-tight">{t.books[book]}</h1>
          {period && <p className="mt-1 text-sm text-ink-muted">{period}</p>}
        </div>
        {'data' in res && <ReportActions rows={csv} filename={`${book}_${end}.csv`} />}
      </header>
      <Form key={query.toString()} action="" className="flex flex-wrap items-end gap-2 rounded-(--radius-panel) border border-line bg-surface p-4 shadow-card print:hidden">
        <SelectField name="book" label={t.fields.book} defaultValue={book} options={BOOKS.map((b) => ({ value: b, label: t.books[b]! }))} className="w-full sm:w-64" />
        <TextField name="start_date" type="date" label={t.fields.start} defaultValue={ranged ? start : ''} />
        <TextField name="end_date" type="date" label={t.fields.end} defaultValue={ranged ? end : ''} />
        <RefFilter label={t.fields.project} name="project_site_id" source={hrApi.projects(companyId)} value={project} />
        <RefFilter label={t.fields.contractor} name="contractor_id" source={hrApi.contractors(companyId)} value={contractor} />
        <Button type="submit">{t.fields.show}</Button>
      </Form>
      {'error' in res && <Alert tone="error">{res.error}</Alert>}
      {table}
    </div>
  )
}
