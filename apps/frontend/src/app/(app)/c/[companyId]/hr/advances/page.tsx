import type { Metadata } from 'next'
import Link from 'next/link'
import { Badge, SelectField, TextField, type Column } from '@/components'
import { texts } from '@/config'
import { formatAmount } from '@/features/accounting/money'
import { ADVANCE_QUERY_KEYS, hrApi, hrPage, hrPerms, type Advance } from '@/features/hr/types'
import { ListHeader, ListToolbar, ListView, rowHref, rowLinkClass } from '@/features/lists/ListParts'
import { RefFilter } from '@/features/organization/pages'
import { formatDate } from '@/lib/format'
import { can } from '@/lib/permissions'
import { getCompanyContext } from '@/lib/server/company'
import { loadList, loadRef } from '@/lib/server/list'
import { param, type SearchParams } from '@/lib/url'

export const metadata: Metadata = { title: texts.hr.advances.pageTitle }

type Props = { params: Promise<{ companyId: string }>; searchParams: Promise<SearchParams> }

/** เบิกเงินล่วงหน้า — ยอดหักแล้ว / คงค้างมาจาก sub-select ใน query เดียวของ backend */
export default async function Page({ params, searchParams }: Props) {
  const { companyId } = await params
  const sp = await searchParams
  const ctx = await getCompanyContext(companyId)
  if (!ctx) return null
  const t = texts.hr.advances
  const f = t.fields
  const path = hrPage(companyId, 'advances')
  const [list, contractor] = await Promise.all([
    loadList<Advance>(hrApi.advances(companyId), sp, ADVANCE_QUERY_KEYS),
    loadRef(hrApi.contractors(companyId), param(sp, 'contractor_id')),
  ])
  const createHref = can(ctx.permissions, hrPerms.advanceManage) && `${path}/new`
  const money = (v: string) => <span className="tabular-nums whitespace-nowrap">{formatAmount(v, { dashZero: true })}</span>
  const columns: Column<Advance>[] = [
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
    { key: 'contractor', header: f.contractor, render: (x) => `${x.contractor.code} ${x.contractor.name}` },
    { key: 'amount', header: f.amount, sortKey: 'amount', align: 'right', render: (x) => money(x.amount) },
    { key: 'outstanding', header: f.outstanding, align: 'right', render: (x) => money(x.outstanding) },
    { key: 'voucher', header: f.voucher, hideOnMobile: true, render: (x) => <span className="font-mono text-[13px]">{x.voucher.document_no}</span> },
    {
      key: 'status',
      header: f.status,
      render: (x) => (
        <Badge tone={x.status === 'cancelled' ? 'warning' : x.outstanding === '0' ? 'success' : 'info'} dot>
          {x.status === 'active' && x.outstanding === '0' ? f.deducted : t.statuses[x.status]}
        </Badge>
      ),
    },
  ]
  return (
    <>
      <ListHeader title={t.heading} createHref={createHref} count={list.error ? undefined : list.meta.total} />
      <ListToolbar q={param(sp, 'q')} keep={{ sort: param(sp, 'sort'), page_size: param(sp, 'page_size') }}>
        <RefFilter label={f.contractor} name="contractor_id" source={hrApi.contractors(companyId)} value={contractor} />
        <SelectField name="outstanding" label={f.outstanding} defaultValue={param(sp, 'outstanding')}
          options={[{ value: '', label: texts.common.all }, { value: 'true', label: f.outstandingOnly }]} />
        <SelectField name="status" label={f.status} defaultValue={param(sp, 'status')}
          options={[{ value: '', label: texts.common.all }, ...Object.entries(t.statuses).map(([value, label]) => ({ value, label }))]} />
        <TextField name="from" type="date" label={texts.hr.reports.fields.start} defaultValue={param(sp, 'from')} />
        <TextField name="to" type="date" label={texts.hr.reports.fields.end} defaultValue={param(sp, 'to')} />
      </ListToolbar>
      <ListView list={list} path={path} columns={columns} rowKey={(x) => x.id} sort={param(sp, 'sort') || '-date'} createHref={createHref} />
    </>
  )
}
