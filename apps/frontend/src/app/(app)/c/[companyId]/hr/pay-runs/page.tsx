import type { Metadata } from 'next'
import Link from 'next/link'
import { SelectField, TextField, type Column } from '@/components'
import { format, texts } from '@/config'
import { formatAmount } from '@/features/accounting/money'
import { hrApi, hrPage, hrPerms, PAY_RUN_QUERY_KEYS, type PayRunRow } from '@/features/hr/types'
import { PayRunStatus } from '@/features/hr/Views'
import { ListHeader, ListToolbar, ListView, rowHref, rowLinkClass } from '@/features/lists/ListParts'
import { formatDate } from '@/lib/format'
import { can } from '@/lib/permissions'
import { getCompanyContext } from '@/lib/server/company'
import { loadList } from '@/lib/server/list'
import { param, type SearchParams } from '@/lib/url'

export const metadata: Metadata = { title: texts.hr.payRuns.pageTitle }

type Props = { params: Promise<{ companyId: string }>; searchParams: Promise<SearchParams> }

/** ใบสรุปค่าแรง — จำนวนคน / ยอดจ่ายมาจาก sub-select ใน query เดียวของ backend */
export default async function Page({ params, searchParams }: Props) {
  const { companyId } = await params
  const sp = await searchParams
  const ctx = await getCompanyContext(companyId)
  if (!ctx) return null
  const t = texts.hr.payRuns
  const f = t.fields
  const path = hrPage(companyId, 'pay-runs')
  const list = await loadList<PayRunRow>(hrApi.payRuns(companyId), sp, PAY_RUN_QUERY_KEYS)
  const createHref = can(ctx.permissions, hrPerms.payRunManage) && `${path}/new`
  const money = (v: string | null) => <span className="tabular-nums whitespace-nowrap">{v === null ? '–' : formatAmount(v)}</span>
  const columns: Column<PayRunRow>[] = [
    {
      key: 'no',
      header: texts.finance.columns.no,
      sortKey: 'document_no',
      render: (x) => (
        <Link href={rowHref(path, x.id, list.query)} className={`${rowLinkClass} font-mono text-[13px] whitespace-nowrap`}>
          {x.document_no}
        </Link>
      ),
    },
    {
      key: 'period',
      header: f.period,
      sortKey: 'period',
      render: (x) => <span className="whitespace-nowrap">{format(t.periodLabel, { start: formatDate(x.period_start), end: formatDate(x.period_end) })}</span>,
    },
    { key: 'description', header: f.description, hideOnMobile: true, render: (x) => x.description || '–' },
    { key: 'contractors', header: f.contractors, align: 'right', hideOnMobile: true, render: (x) => <span className="tabular-nums">{x.contractors || '–'}</span> },
    { key: 'net', header: f.net, align: 'right', render: (x) => money(x.net) },
    { key: 'paid', header: f.paid, align: 'right', hideOnMobile: true, render: (x) => money(x.status === 'approved' ? x.paid : null) },
    { key: 'status', header: f.status, render: (x) => <PayRunStatus status={x.status} /> },
  ]
  return (
    <>
      <ListHeader title={t.heading} createHref={createHref} count={list.error ? undefined : list.meta.total} />
      <ListToolbar q={param(sp, 'q')} keep={{ sort: param(sp, 'sort'), page_size: param(sp, 'page_size') }}>
        <SelectField name="status" label={f.status} defaultValue={param(sp, 'status')}
          options={[{ value: '', label: texts.common.all }, ...Object.entries(texts.hr.payRunStatuses).map(([value, label]) => ({ value, label }))]} />
        <TextField name="from" type="date" label={texts.hr.reports.fields.start} defaultValue={param(sp, 'from')} />
        <TextField name="to" type="date" label={texts.hr.reports.fields.end} defaultValue={param(sp, 'to')} />
      </ListToolbar>
      <ListView list={list} path={path} columns={columns} rowKey={(x) => x.id} sort={param(sp, 'sort') || '-period'} createHref={createHref} />
    </>
  )
}
