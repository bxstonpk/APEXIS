import type { Metadata } from 'next'
import Link from 'next/link'
import { Badge, SelectField, TextField, type Column } from '@/components'
import { format, texts } from '@/config'
import { formatAmount } from '@/features/accounting/money'
import { ListHeader, ListToolbar, ListView, rowHref, rowLinkClass } from '@/features/lists/ListParts'
import { RefFilter } from '@/features/organization/pages'
import { LEAVE_QUERY_KEYS, payrollApi, payrollPage, payrollPerms, type Leave } from '@/features/payroll/types'
import { formatDate } from '@/lib/format'
import { can } from '@/lib/permissions'
import { getCompanyContext } from '@/lib/server/company'
import { loadList, loadRef } from '@/lib/server/list'
import { param, type SearchParams } from '@/lib/url'

export const metadata: Metadata = { title: texts.payroll.leaves.pageTitle }

type Props = { params: Promise<{ companyId: string }>; searchParams: Promise<SearchParams> }

/** การลา — พนักงาน / ประเภท JOIN + สถานะล็อกจากงวดที่อนุมัติ ใน query เดียวของ backend */
export default async function Page({ params, searchParams }: Props) {
  const { companyId } = await params
  const sp = await searchParams
  const ctx = await getCompanyContext(companyId)
  if (!ctx) return null
  const t = texts.payroll.leaves
  const f = t.fields
  const path = payrollPage(companyId, 'leaves')
  const [list, employee] = await Promise.all([
    loadList<Leave>(payrollApi.leaves(companyId), sp, LEAVE_QUERY_KEYS),
    loadRef(payrollApi.employees(companyId), param(sp, 'employee_id')),
  ])
  const createHref = can(ctx.permissions, payrollPerms.attendanceManage) && `${path}/new`
  const columns: Column<Leave>[] = [
    {
      key: 'from',
      header: f.from,
      sortKey: 'from',
      render: (x) => (
        <Link href={rowHref(path, x.id, list.query)} className={`${rowLinkClass} whitespace-nowrap`}>
          {x.from === x.to ? formatDate(x.from) : format(texts.payroll.runs.periodLabel, { start: formatDate(x.from), end: formatDate(x.to) })}
        </Link>
      ),
    },
    { key: 'employee', header: f.employee, render: (x) => `${x.employee.code} ${x.employee.name}` },
    { key: 'type', header: f.type, render: (x) => x.type.name },
    { key: 'days', header: f.days, align: 'right', render: (x) => <span className="tabular-nums">{formatAmount(x.days)}</span> },
    { key: 'note', header: f.note, hideOnMobile: true, render: (x) => x.note || '–' },
    {
      key: 'status',
      header: f.status,
      render: (x) => (
        <Badge tone={x.status === 'cancelled' ? 'warning' : x.paid ? 'success' : 'info'} dot>
          {x.status === 'cancelled' ? texts.payroll.leaveStatuses.cancelled : x.paid ? f.paid : f.unpaid}
        </Badge>
      ),
    },
  ]
  return (
    <>
      <ListHeader title={t.heading} createHref={createHref} count={list.error ? undefined : list.meta.total} />
      <ListToolbar q={param(sp, 'q')} keep={{ sort: param(sp, 'sort'), page_size: param(sp, 'page_size') }}>
        <RefFilter label={f.employee} name="employee_id" source={payrollApi.employees(companyId)} value={employee} />
        <SelectField name="status" label={f.status} defaultValue={param(sp, 'status')}
          options={[{ value: '', label: texts.common.all }, ...Object.entries(texts.payroll.leaveStatuses).map(([value, label]) => ({ value, label }))]} />
        <TextField name="from" type="date" label={texts.payroll.reports.fields.start} defaultValue={param(sp, 'from')} />
        <TextField name="to" type="date" label={texts.payroll.reports.fields.end} defaultValue={param(sp, 'to')} />
      </ListToolbar>
      <ListView list={list} path={path} columns={columns} rowKey={(x) => x.id} sort={param(sp, 'sort') || '-from'} createHref={createHref} />
    </>
  )
}
