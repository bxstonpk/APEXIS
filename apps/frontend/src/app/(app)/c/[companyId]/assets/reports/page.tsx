import type { Metadata } from 'next'
import Form from 'next/form'
import Link from 'next/link'
import { Alert, Button, Pagination, SelectField, TextField } from '@/components'
import { texts } from '@/config'
import type { CsvCell } from '@/features/accounting/csv'
import { formatAmount, plainAmount } from '@/features/accounting/money'
import { ReportActions } from '@/features/accounting/ReportActions'
import { faApi, faPage, type Ref } from '@/features/assets/types'
import { RefFilter } from '@/features/organization/pages'
import { ReportTable } from '@/features/reports/ReportTable'
import { formatDate, today } from '@/lib/format'
import { errorMessage } from '@/lib/http'
import { backendGet, type ListMeta } from '@/lib/server/backend'
import { getCompanyContext } from '@/lib/server/company'
import { loadRef } from '@/lib/server/list'
import { param, withQuery, type SearchParams } from '@/lib/url'

export const metadata: Metadata = { title: texts.assets.reports.pageTitle }

type Props = { params: Promise<{ companyId: string }>; searchParams: Promise<SearchParams> }

const BOOKS = ['fixed-asset-register'] as const
type Book = (typeof BOOKS)[number]

type Amounts = { cost: string; accumulated_depreciation: string; book_value: string }
type RegisterRow = Amounts & { id: string; asset_no: string; name: string; category: Ref; acquired_on: string }
type RegisterData = { rows: RegisterRow[]; totals: Amounts }

const num = 'px-3 py-2 text-right tabular-nums whitespace-nowrap print:py-0.5'
const totalCell = `${num} border-b-4 border-double border-ink/70`

/** รายงานทรัพย์สิน — ?book=&end_date=&category_id=&page= ส่งต่อ GET /reports (ทะเบียน ณ วันที่) */
export default async function Page({ params, searchParams }: Props) {
  const { companyId } = await params
  const sp = await searchParams
  const ctx = await getCompanyContext(companyId)
  if (!ctx) return null
  const t = texts.assets.reports
  const c = texts.assets.assets.columns
  const path = faPage(companyId, 'reports')
  const assetsPath = faPage(companyId, 'assets')
  const book: Book = (BOOKS as readonly string[]).includes(param(sp, 'book')) ? (param(sp, 'book') as Book) : BOOKS[0]
  const end = param(sp, 'end_date') || today()
  const query = new URLSearchParams({ book, page_size: '100', end_date: end })
  if (param(sp, 'category_id')) query.set('category_id', param(sp, 'category_id'))
  if (param(sp, 'page')) query.set('page', param(sp, 'page'))
  const [res, category] = await Promise.all([
    backendGet<RegisterData>(faApi.reports(companyId), query).then(
      (r) => r as { data: RegisterData; meta?: ListMeta },
      (err: unknown) => ({ error: errorMessage(err) }),
    ),
    loadRef(faApi.categories(companyId), param(sp, 'category_id')),
  ])
  const period = `${t.fields.asOf} ${formatDate(end)}`
  let csv: CsvCell[][] = []
  let table = null
  if ('data' in res) {
    const d = res.data
    const rows = d.rows ?? []
    csv = [
      [ctx.company.name],
      [t.books[book], period],
      [],
      [c.no, c.name, c.category, c.acquiredOn, c.cost, c.accumulated, c.bookValue],
      ...rows.map((r) => [r.asset_no, r.name, r.category.name, r.acquired_on, plainAmount(r.cost), plainAmount(r.accumulated_depreciation), plainAmount(r.book_value)]),
      ['', '', '', t.total, plainAmount(d.totals.cost), plainAmount(d.totals.accumulated_depreciation), plainAmount(d.totals.book_value)],
    ]
    table = (
      <ReportTable
        minWidth="56rem"
        head={[c.no, c.name, c.category, c.acquiredOn]}
        numHead={[c.cost, c.accumulated, c.bookValue]}
        empty={rows.length === 0}
        foot={
          <tr className="border-t-2 border-ink/70 font-semibold">
            <td colSpan={4} className="px-3 py-2 text-right">
              {t.total}
            </td>
            <td className={totalCell}>{formatAmount(d.totals.cost)}</td>
            <td className={totalCell}>{formatAmount(d.totals.accumulated_depreciation)}</td>
            <td className={totalCell}>{formatAmount(d.totals.book_value)}</td>
          </tr>
        }
      >
        {rows.map((r) => (
          <tr key={r.id} className="border-b border-line break-inside-avoid">
            <td className="px-3 py-2">
              <Link href={`${assetsPath}/${r.id}`} className="font-mono text-[13px] whitespace-nowrap text-primary hover:underline print:text-ink">
                {r.asset_no}
              </Link>
            </td>
            <td className="px-3 py-2">{r.name}</td>
            <td className="px-3 py-2">{r.category.name}</td>
            <td className="px-3 py-2 whitespace-nowrap">{formatDate(r.acquired_on)}</td>
            <td className={num}>{formatAmount(r.cost)}</td>
            <td className={num}>{formatAmount(r.accumulated_depreciation, { dashZero: true })}</td>
            <td className={`${num} font-medium`}>{formatAmount(r.book_value)}</td>
          </tr>
        ))}
      </ReportTable>
    )
  }

  const current = new URLSearchParams(query)
  current.delete('page_size')
  return (
    <div className="flex flex-col gap-5">
      <header className="flex flex-wrap items-end justify-between gap-3 border-b border-line pb-4">
        <div>
          <p className="text-[13px] text-ink-muted print:text-ink">{ctx.company.name}</p>
          <h1 className="text-[22px] leading-tight font-semibold tracking-tight">{t.books[book]}</h1>
          <p className="mt-1 text-sm text-ink-muted">{period}</p>
        </div>
        {'data' in res && <ReportActions rows={csv} filename={`${book}_${end}.csv`} />}
      </header>
      <Form key={query.toString()} action="" className="flex flex-wrap items-end gap-2 rounded-(--radius-panel) border border-line bg-surface p-4 shadow-card print:hidden">
        <SelectField name="book" label={t.fields.book} defaultValue={book} options={BOOKS.map((b) => ({ value: b, label: t.books[b]! }))} className="w-full sm:w-72" />
        <TextField name="end_date" type="date" label={t.fields.asOf} defaultValue={end} />
        <RefFilter label={t.fields.category} name="category_id" source={faApi.categories(companyId)} value={category} />
        <Button type="submit">{t.fields.show}</Button>
      </Form>
      {'error' in res && <Alert tone="error">{res.error}</Alert>}
      {table}
      {'meta' in res && res.meta && res.meta.total > res.meta.page_size && (
        <div className="print:hidden">
          <Pagination page={res.meta.page} pageSize={res.meta.page_size} total={res.meta.total} href={(p) => withQuery(path, current, { page: p })} labels={texts.common.pagination} />
        </div>
      )}
    </div>
  )
}
