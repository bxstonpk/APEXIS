import type { Metadata } from 'next'
import Link from 'next/link'
import { Badge, SelectField, type Column } from '@/components'
import { texts } from '@/config'
import { formatAmount } from '@/features/accounting/money'
import { ListHeader, ListToolbar, ListView, rowHref, rowLinkClass } from '@/features/lists/ListParts'
import { RefFilter } from '@/features/organization/pages'
import { EMPLOYEE_QUERY_KEYS, payrollApi, payrollPage, payrollPerms, type Employee } from '@/features/payroll/types'
import { formatDate } from '@/lib/format'
import { can } from '@/lib/permissions'
import { getCompanyContext } from '@/lib/server/company'
import { loadList, loadRef } from '@/lib/server/list'
import { param, type SearchParams } from '@/lib/url'

export const metadata: Metadata = { title: texts.payroll.employees.pageTitle }

type Props = { params: Promise<{ companyId: string }>; searchParams: Promise<SearchParams> }

/** พนักงาน — เงินเดือนปัจจุบันมาจาก sub-select ใน query เดียวของ backend; ชื่อแผนกเติมจาก organization ครั้งเดียว */
export default async function Page({ params, searchParams }: Props) {
  const { companyId } = await params
  const sp = await searchParams
  const ctx = await getCompanyContext(companyId)
  if (!ctx) return null
  const t = texts.payroll.employees
  const f = t.fields
  const path = payrollPage(companyId, 'employees')
  const [list, department] = await Promise.all([
    loadList<Employee>(payrollApi.employees(companyId), sp, EMPLOYEE_QUERY_KEYS),
    loadRef(payrollApi.departments(companyId), param(sp, 'department_id')),
  ])
  const createHref = can(ctx.permissions, payrollPerms.employeeManage) && `${path}/new`
  const columns: Column<Employee>[] = [
    {
      key: 'code',
      header: f.code,
      sortKey: 'code',
      render: (x) => (
        <Link href={rowHref(path, x.id, list.query)} className={`${rowLinkClass} font-mono text-[13px] whitespace-nowrap`}>
          {x.code}
        </Link>
      ),
    },
    { key: 'name', header: f.name, sortKey: 'name', render: (x) => x.name },
    { key: 'department', header: f.department, hideOnMobile: true, render: (x) => x.department?.name || '–' },
    { key: 'position', header: f.position, hideOnMobile: true, render: (x) => x.position || '–' },
    { key: 'start', header: f.startDate, sortKey: 'start_date', hideOnMobile: true, render: (x) => <span className="whitespace-nowrap">{formatDate(x.start_date)}</span> },
    { key: 'schedule', header: f.schedule, hideOnMobile: true, render: (x) => texts.payroll.schedules[x.schedule] },
    {
      key: 'salary',
      header: f.salary,
      align: 'right',
      render: (x) => <span className="tabular-nums whitespace-nowrap">{x.salary === null ? '–' : formatAmount(x.salary)}</span>,
    },
    {
      key: 'status',
      header: f.status,
      render: (x) => (
        <Badge tone={x.status === 'active' ? 'success' : 'neutral'} dot>
          {texts.common.statuses[x.status] ?? x.status}
        </Badge>
      ),
    },
  ]
  const options = (o: Record<string, string>) => [{ value: '', label: texts.common.all }, ...Object.entries(o).map(([value, label]) => ({ value, label }))]
  return (
    <>
      <ListHeader title={t.heading} createHref={createHref} count={list.error ? undefined : list.meta.total} />
      <ListToolbar q={param(sp, 'q')} keep={{ sort: param(sp, 'sort'), page_size: param(sp, 'page_size') }}>
        <RefFilter label={f.department} name="department_id" source={payrollApi.departments(companyId)} value={department} />
        <SelectField name="schedule" label={f.schedule} defaultValue={param(sp, 'schedule')} options={options(texts.payroll.schedules)} />
        <SelectField name="status" label={f.status} defaultValue={param(sp, 'status')} options={options(texts.common.statuses)} />
      </ListToolbar>
      <ListView list={list} path={path} columns={columns} rowKey={(x) => x.id} sort={param(sp, 'sort') || 'code'} createHref={createHref} />
    </>
  )
}
