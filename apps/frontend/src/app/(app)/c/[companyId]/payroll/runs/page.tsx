import type { Metadata } from 'next'
import Link from 'next/link'
import { Badge, SelectField, type Column } from '@/components'
import { format, texts } from '@/config'
import { formatAmount } from '@/features/accounting/money'
import { ListHeader, ListToolbar, ListView, rowHref, rowLinkClass } from '@/features/lists/ListParts'
import { payrollApi, payrollPage, payrollPerms, RUN_QUERY_KEYS, type PayrollRunRow } from '@/features/payroll/types'
import { RunStatus } from '@/features/payroll/Views'
import { formatDate } from '@/lib/format'
import { can } from '@/lib/permissions'
import { getCompanyContext } from '@/lib/server/company'
import { loadList } from '@/lib/server/list'
import { param, type SearchParams } from '@/lib/url'

export const metadata: Metadata = { title: texts.payroll.runs.pageTitle }

type Props = { params: Promise<{ companyId: string }>; searchParams: Promise<SearchParams> }

/** งวดเงินเดือน — จำนวนคนมาจาก sub-select ใน query เดียวของ backend */
export default async function Page({ params, searchParams }: Props) {
  const { companyId } = await params
  const sp = await searchParams
  const ctx = await getCompanyContext(companyId)
  if (!ctx) return null
  const t = texts.payroll.runs
  const f = t.fields
  const path = payrollPage(companyId, 'runs')
  const list = await loadList<PayrollRunRow>(payrollApi.runs(companyId), sp, RUN_QUERY_KEYS)
  const createHref = can(ctx.permissions, payrollPerms.payrollManage) && `${path}/new`
  const columns: Column<PayrollRunRow>[] = [
    {
      key: 'no',
      header: f.no,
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
    { key: 'schedule', header: f.schedule, hideOnMobile: true, render: (x) => `${texts.payroll.schedules[x.schedule]} · ${texts.payroll.parts[x.part]}` },
    { key: 'description', header: f.description, hideOnMobile: true, render: (x) => x.description || '–' },
    { key: 'employees', header: f.employees, align: 'right', hideOnMobile: true, render: (x) => <span className="tabular-nums">{x.employees || '–'}</span> },
    { key: 'net', header: f.net, align: 'right', render: (x) => <span className="tabular-nums whitespace-nowrap">{x.net === null ? '–' : formatAmount(x.net)}</span> },
    {
      key: 'status',
      header: f.status,
      render: (x) => (
        <span className="flex flex-wrap gap-1">
          <RunStatus status={x.status} />
          {x.status === 'approved' && <Badge tone={x.paid ? 'success' : 'neutral'}>{x.paid ? f.paid : f.unpaid}</Badge>}
        </span>
      ),
    },
  ]
  const options = (o: Record<string, string>) => [{ value: '', label: texts.common.all }, ...Object.entries(o).map(([value, label]) => ({ value, label }))]
  return (
    <>
      <ListHeader title={t.heading} createHref={createHref} count={list.error ? undefined : list.meta.total} />
      <ListToolbar q={param(sp, 'q')} keep={{ sort: param(sp, 'sort'), page_size: param(sp, 'page_size') }}>
        <SelectField name="schedule" label={f.schedule} defaultValue={param(sp, 'schedule')} options={options(texts.payroll.schedules)} />
        <SelectField name="status" label={f.status} defaultValue={param(sp, 'status')} options={options(texts.payroll.statuses)} />
      </ListToolbar>
      <ListView list={list} path={path} columns={columns} rowKey={(x) => x.id} sort={param(sp, 'sort') || '-period'} createHref={createHref} />
    </>
  )
}
