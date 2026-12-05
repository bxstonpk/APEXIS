import { Download } from 'lucide-react'
import type { Metadata } from 'next'
import Form from 'next/form'
import Link from 'next/link'
import type { ReactNode } from 'react'
import { Alert, Button, SelectField, TextField } from '@/components'
import { format, texts } from '@/config'
import { appConfig } from '@/config/app'
import type { CsvCell } from '@/features/accounting/csv'
import { formatAmount, plainAmount } from '@/features/accounting/money'
import { ReportActions } from '@/features/accounting/ReportActions'
import { RefFilter } from '@/features/organization/pages'
import { payrollApi, payrollPage, type Ref } from '@/features/payroll/types'
import { ReportTable } from '@/features/reports/ReportTable'
import { formatDate, today } from '@/lib/format'
import { errorMessage } from '@/lib/http'
import { backendGet } from '@/lib/server/backend'
import { getCompanyContext } from '@/lib/server/company'
import { loadRef } from '@/lib/server/list'
import { param, type SearchParams } from '@/lib/url'

export const metadata: Metadata = { title: texts.payroll.reports.pageTitle }

type Props = { params: Promise<{ companyId: string }>; searchParams: Promise<SearchParams> }

const BOOKS = ['hr-payroll-register', 'hr-pnd1', 'hr-sso', 'hr-pnd1a', 'hr-leave-balances'] as const
type Book = (typeof BOOKS)[number]
const MONTHLY: readonly Book[] = ['hr-pnd1', 'hr-sso']
const YEARLY: readonly Book[] = ['hr-pnd1a', 'hr-leave-balances']

type TaxRow = { seq: number; employee: Ref; national_id: string; address: string; paid_date: string | null; income: string; tax: string; sso: string; pf: string }
type TaxReport = { rows: TaxRow[]; income: string; tax: string; sso: string; pf: string }
type SsoRow = { seq: number; employee: Ref; national_id: string; wage: string; employee_contribution: string; employer_contribution: string }
type SsoReport = { month: string; rate: string; account_no: string; branch_no: string; rows: SsoRow[]; wage: string; employee_contribution: string; employer_contribution: string }
type RegisterRow = { run?: { id: string; document_no: string }; period_start?: string; period_end?: string; employee?: Ref; department?: Ref | null
  gross: string; sso: string; pf: string; tax: string; loan: string; deductions: string; net: string }
type Register = { rows: RegisterRow[]; totals: RegisterRow }
type Balances = { rows: { employee: Ref; type: Ref; paid: boolean; quota: string; used: string; remain: string }[] }

const num = 'px-3 py-2 text-right tabular-nums whitespace-nowrap print:py-0.5'
const totalCell = `${num} border-b-4 border-double border-ink/70`
const cell = 'px-3 py-2'
const refText = (r?: Ref | null) => (r?.id ? `${r.code} ${r.name}` : '')
const money = (v: string) => formatAmount(v, { dashZero: true })
const exportLink = 'inline-flex h-10 items-center gap-2 rounded-(--radius-control) border border-line-strong bg-surface px-4 text-sm font-medium hover:bg-subtle focus-visible:ring-2 focus-visible:ring-primary focus-visible:outline-none [&_svg]:size-4'

/**
 * รายงานเงินเดือน — ?book=&month=YYYY-MM | year=YYYY | start_date=&end_date= (+ employee_id) ส่งต่อ GET /reports (แต่ละรายงาน 1 query ใน DB)
 * ภ.ง.ด.1 / สปส.1-10 ดาวน์โหลดไฟล์ยื่นแบบผ่าน proxy ของ Next
 */
export default async function Page({ params, searchParams }: Props) {
  const { companyId } = await params
  const sp = await searchParams
  const ctx = await getCompanyContext(companyId)
  if (!ctx) return null
  const t = texts.payroll.reports
  const c = t.columns
  const book: Book = (BOOKS as readonly string[]).includes(param(sp, 'book')) ? (param(sp, 'book') as Book) : BOOKS[0]
  const now = today()
  const month = /^\d{4}-\d{2}$/.test(param(sp, 'month')) ? param(sp, 'month') : now.slice(0, 7)
  const year = /^\d{4}$/.test(param(sp, 'year')) ? param(sp, 'year') : now.slice(0, 4)
  const end = param(sp, 'end_date') || now
  const start = param(sp, 'start_date') || `${end.slice(0, 8)}01`
  const query = new URLSearchParams({ book })
  let period: string
  if (MONTHLY.includes(book)) {
    query.set('month', month)
    period = format(texts.reports.period, { start: formatDate(`${month}-01`), end: formatDate(new Date(Date.UTC(+month.slice(0, 4), +month.slice(5), 0)).toISOString().slice(0, 10)) })
  } else if (YEARLY.includes(book)) {
    query.set('year', year)
    if (param(sp, 'employee_id')) query.set('employee_id', param(sp, 'employee_id'))
    period = String(Number(year) + 543)
  } else {
    query.set('start_date', start)
    query.set('end_date', end)
    period = format(texts.reports.period, { start: formatDate(start), end: formatDate(end) })
  }
  const [res, employee] = await Promise.all([
    backendGet<unknown>(payrollApi.reports(companyId), query).then(
      (r) => ({ data: r.data }),
      (err: unknown) => ({ error: errorMessage(err) }),
    ),
    loadRef(payrollApi.employees(companyId), param(sp, 'employee_id')),
  ])
  const head: CsvCell[][] = [[ctx.company.name], [t.books[book]!, period], []]
  let table: ReactNode = null
  let csv: CsvCell[][] = []
  let extra: ReactNode = null

  if ('data' in res && (book === 'hr-pnd1' || book === 'hr-pnd1a')) {
    const d = res.data as TaxReport
    csv = [...head, [c.seq, c.nationalId, c.name, c.paidDate, c.income, c.tax, c.sso, c.pf],
      ...d.rows.map((r) => [r.seq, r.national_id, r.employee.name, r.paid_date ?? '', plainAmount(r.income), plainAmount(r.tax), plainAmount(r.sso), plainAmount(r.pf)]),
      ['', '', c.sum, '', plainAmount(d.income), plainAmount(d.tax), plainAmount(d.sso), plainAmount(d.pf)]]
    table = (
      <ReportTable minWidth="60rem" head={[c.seq, c.nationalId, c.name, c.paidDate]} numHead={[c.income, c.tax, c.sso, c.pf]} empty={d.rows.length === 0}
        foot={
          <tr className="border-t-2 border-ink/70 font-semibold">
            <td colSpan={4} className={`${cell} text-right`}>{c.sum}</td>
            {[d.income, d.tax, d.sso, d.pf].map((v, i) => <td key={i} className={totalCell}>{money(v)}</td>)}
          </tr>
        }>
        {d.rows.map((r) => (
          <tr key={r.employee.id} className="border-b border-line break-inside-avoid">
            <td className={`${cell} tabular-nums`}>{r.seq}</td>
            <td className={`${cell} font-mono text-[13px] whitespace-nowrap`}>{r.national_id}</td>
            <td className={cell}>{refText(r.employee)}</td>
            <td className={`${cell} whitespace-nowrap`}>{formatDate(r.paid_date ?? undefined)}</td>
            {[r.income, r.tax, r.sso, r.pf].map((v, i) => <td key={i} className={num}>{money(v)}</td>)}
          </tr>
        ))}
      </ReportTable>
    )
    if (book === 'hr-pnd1' && d.rows.length > 0) {
      extra = (
        <a href={`${appConfig.api.baseUrl}${payrollApi.exports(companyId, 'pnd1')}?month=${month}`} download={`PND1_${month}.txt`} className={exportLink}>
          <Download aria-hidden />
          {t.exportPnd1}
        </a>
      )
    }
  }

  if ('data' in res && book === 'hr-sso') {
    const d = res.data as SsoReport
    csv = [...head, [c.seq, c.nationalId, c.name, c.wage, c.employee5, c.employer],
      ...d.rows.map((r) => [r.seq, r.national_id, r.employee.name, plainAmount(r.wage), plainAmount(r.employee_contribution), plainAmount(r.employer_contribution)]),
      ['', '', c.sum, plainAmount(d.wage), plainAmount(d.employee_contribution), plainAmount(d.employer_contribution)]]
    table = (
      <ReportTable minWidth="52rem" head={[c.seq, c.nationalId, c.name]} numHead={[c.wage, c.employee5, c.employer]} empty={d.rows.length === 0}
        foot={
          <tr className="border-t-2 border-ink/70 font-semibold">
            <td colSpan={3} className={`${cell} text-right`}>{c.sum}</td>
            {[d.wage, d.employee_contribution, d.employer_contribution].map((v, i) => <td key={i} className={totalCell}>{money(v)}</td>)}
          </tr>
        }>
        {d.rows.map((r) => (
          <tr key={r.employee.id} className="border-b border-line break-inside-avoid">
            <td className={`${cell} tabular-nums`}>{r.seq}</td>
            <td className={`${cell} font-mono text-[13px] whitespace-nowrap`}>{r.national_id}</td>
            <td className={cell}>{refText(r.employee)}</td>
            {[r.wage, r.employee_contribution, r.employer_contribution].map((v, i) => <td key={i} className={num}>{money(v)}</td>)}
          </tr>
        ))}
      </ReportTable>
    )
    extra = (
      <>
        <p className="text-sm text-ink-muted">{format(t.account, { no: d.account_no || '–', branch: d.branch_no || '–' })}</p>
        {d.rows.length > 0 && (
          <a href={`${appConfig.api.baseUrl}${payrollApi.exports(companyId, 'sso')}?month=${month}`} download={`SSO_${month}.txt`} className={exportLink}>
            <Download aria-hidden />
            {t.exportSso}
          </a>
        )}
      </>
    )
  }

  if ('data' in res && book === 'hr-payroll-register') {
    const d = res.data as Register
    const nums = (r: RegisterRow) => [r.gross, r.sso, r.pf, r.tax, r.loan, r.deductions, r.net]
    const runs = payrollPage(companyId, 'runs')
    csv = [...head, [c.payroll, c.period, c.employee, c.department, c.gross, c.sso, c.pf, c.tax, c.loan, c.deductions, c.net],
      ...d.rows.map((r) => [r.run?.document_no ?? '', `${r.period_start} – ${r.period_end}`, refText(r.employee), r.department?.name ?? '', ...nums(r).map(plainAmount)]),
      ['', '', c.sum, '', ...nums(d.totals).map(plainAmount)]]
    table = (
      <ReportTable minWidth="76rem" head={[c.payroll, c.period, c.employee, c.department]} numHead={[c.gross, c.sso, c.pf, c.tax, c.loan, c.deductions, c.net]}
        empty={d.rows.length === 0}
        foot={
          <tr className="border-t-2 border-ink/70 font-semibold">
            <td colSpan={4} className={`${cell} text-right`}>{c.sum}</td>
            {nums(d.totals).map((v, i) => <td key={i} className={totalCell}>{money(v)}</td>)}
          </tr>
        }>
        {d.rows.map((r, i) => (
          <tr key={`${r.run?.id}-${r.employee?.id}-${i}`} className="border-b border-line break-inside-avoid">
            <td className={cell}>
              {r.run && (
                <Link href={`${runs}/${r.run.id}`} className="font-mono text-[13px] whitespace-nowrap text-primary hover:underline print:text-ink">
                  {r.run.document_no}
                </Link>
              )}
            </td>
            <td className={`${cell} whitespace-nowrap`}>{format(texts.payroll.runs.periodLabel, { start: formatDate(r.period_start), end: formatDate(r.period_end) })}</td>
            <td className={cell}>{refText(r.employee)}</td>
            <td className={cell}>{r.department?.name ?? '–'}</td>
            {nums(r).map((v, j) => <td key={j} className={j === 6 ? `${num} font-medium` : num}>{money(v)}</td>)}
          </tr>
        ))}
      </ReportTable>
    )
  }

  if ('data' in res && book === 'hr-leave-balances') {
    const d = res.data as Balances
    const quota = (r: Balances['rows'][number], v: string) => (Number(r.quota) > 0 ? formatAmount(v) : '–')
    csv = [...head, [c.employee, c.type, c.quota, c.used, c.remain],
      ...d.rows.map((r) => [refText(r.employee), r.type.name, plainAmount(r.quota), plainAmount(r.used), plainAmount(r.remain)])]
    table = (
      <ReportTable minWidth="44rem" head={[c.employee, c.type]} numHead={[c.quota, c.used, c.remain]} empty={d.rows.length === 0}>
        {d.rows.map((r, i) => (
          <tr key={`${r.employee.id}-${r.type.id}`} className="border-b border-line break-inside-avoid">
            <td className={cell}>{i > 0 && d.rows[i - 1]!.employee.id === r.employee.id ? '' : refText(r.employee)}</td>
            <td className={cell}>{r.type.name}</td>
            <td className={num}>{quota(r, r.quota)}</td>
            <td className={num}>{money(r.used)}</td>
            <td className={`${num} font-medium`}>{quota(r, r.remain)}</td>
          </tr>
        ))}
      </ReportTable>
    )
  }

  const years = Array.from({ length: 5 }, (_, i) => String(Number(now.slice(0, 4)) - i))
  return (
    <div className="flex flex-col gap-5">
      <header className="flex flex-wrap items-end justify-between gap-3 border-b border-line pb-4">
        <div>
          <p className="text-[13px] text-ink-muted print:text-ink">{ctx.company.name}</p>
          <h1 className="text-[22px] leading-tight font-semibold tracking-tight">{t.books[book]}</h1>
          <p className="mt-1 text-sm text-ink-muted">{period}</p>
        </div>
        {'data' in res && (
          <div className="flex flex-wrap items-center gap-2 print:hidden">
            {extra}
            <ReportActions rows={csv} filename={`${book}_${query.get('month') ?? query.get('year') ?? end}.csv`} />
          </div>
        )}
      </header>
      <Form key={query.toString()} action="" className="flex flex-wrap items-end gap-2 rounded-(--radius-panel) border border-line bg-surface p-4 shadow-card print:hidden">
        <SelectField name="book" label={t.fields.book} defaultValue={book} options={BOOKS.map((b) => ({ value: b, label: t.books[b]! }))} className="w-full sm:w-64" />
        {MONTHLY.includes(book) && <TextField name="month" type="month" label={t.fields.month} defaultValue={month} />}
        {YEARLY.includes(book) && (
          <>
            <SelectField name="year" label={t.fields.year} defaultValue={year} options={years.map((y) => ({ value: y, label: String(Number(y) + 543) }))} />
            <RefFilter label={t.fields.employee} name="employee_id" source={payrollApi.employees(companyId)} value={employee} />
          </>
        )}
        {book === 'hr-payroll-register' && (
          <>
            <TextField name="start_date" type="date" label={t.fields.start} defaultValue={start} />
            <TextField name="end_date" type="date" label={t.fields.end} defaultValue={end} />
          </>
        )}
        <Button type="submit">{t.fields.show}</Button>
      </Form>
      {'error' in res && <Alert tone="error">{res.error}</Alert>}
      {table}
    </div>
  )
}
