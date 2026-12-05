import type { Metadata } from 'next'
import Link from 'next/link'
import { Badge, SelectField, type Column } from '@/components'
import { texts } from '@/config'
import { formatAmount } from '@/features/accounting/money'
import { ListHeader, ListToolbar, ListView, rowHref, rowLinkClass } from '@/features/lists/ListParts'
import { RefFilter } from '@/features/organization/pages'
import { LOAN_QUERY_KEYS, payrollApi, payrollPage, payrollPerms, type Loan } from '@/features/payroll/types'
import { formatDate } from '@/lib/format'
import { can } from '@/lib/permissions'
import { getCompanyContext } from '@/lib/server/company'
import { loadList, loadRef } from '@/lib/server/list'
import { param, type SearchParams } from '@/lib/url'

export const metadata: Metadata = { title: texts.payroll.loans.pageTitle }

type Props = { params: Promise<{ companyId: string }>; searchParams: Promise<SearchParams> }

/** เงินกู้พนักงาน — ยอดหักแล้ว / คงค้างมาจาก sub-select ใน query เดียวของ backend */
export default async function Page({ params, searchParams }: Props) {
  const { companyId } = await params
  const sp = await searchParams
  const ctx = await getCompanyContext(companyId)
  if (!ctx) return null
  const t = texts.payroll.loans
  const f = t.fields
  const path = payrollPage(companyId, 'loans')
  const [list, employee] = await Promise.all([
    loadList<Loan>(payrollApi.loans(companyId), sp, LOAN_QUERY_KEYS),
    loadRef(payrollApi.employees(companyId), param(sp, 'employee_id')),
  ])
  const createHref = can(ctx.permissions, payrollPerms.payrollManage) && `${path}/new`
  const money = (v: string) => <span className="tabular-nums whitespace-nowrap">{formatAmount(v, { dashZero: true })}</span>
  const columns: Column<Loan>[] = [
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
    { key: 'date', header: f.date, sortKey: 'date', render: (x) => <span className="whitespace-nowrap">{formatDate(x.date)}</span> },
    { key: 'employee', header: f.employee, render: (x) => `${x.employee.code} ${x.employee.name}` },
    { key: 'amount', header: f.amount, sortKey: 'amount', align: 'right', render: (x) => money(x.amount) },
    { key: 'installment', header: f.installment, align: 'right', hideOnMobile: true, render: (x) => money(x.installment) },
    { key: 'outstanding', header: f.outstanding, align: 'right', render: (x) => money(x.outstanding) },
    {
      key: 'status',
      header: f.status,
      render: (x) => (
        <Badge tone={x.status === 'cancelled' ? 'warning' : x.outstanding === '0' ? 'success' : 'info'} dot>
          {x.status === 'active' && x.outstanding === '0' ? f.paidOff : texts.payroll.loanStatuses[x.status]}
        </Badge>
      ),
    },
  ]
  return (
    <>
      <ListHeader title={t.heading} createHref={createHref} count={list.error ? undefined : list.meta.total} />
      <ListToolbar q={param(sp, 'q')} keep={{ sort: param(sp, 'sort'), page_size: param(sp, 'page_size') }}>
        <RefFilter label={f.employee} name="employee_id" source={payrollApi.employees(companyId)} value={employee} />
        <SelectField name="outstanding" label={f.outstanding} defaultValue={param(sp, 'outstanding')}
          options={[{ value: '', label: texts.common.all }, { value: 'true', label: f.outstandingOnly }]} />
        <SelectField name="status" label={f.status} defaultValue={param(sp, 'status')}
          options={[{ value: '', label: texts.common.all }, ...Object.entries(texts.payroll.loanStatuses).map(([value, label]) => ({ value, label }))]} />
      </ListToolbar>
      <ListView list={list} path={path} columns={columns} rowKey={(x) => x.id} sort={param(sp, 'sort') || '-date'} createHref={createHref} />
    </>
  )
}
