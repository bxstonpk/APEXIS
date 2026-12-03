import type { Metadata } from 'next'
import Link from 'next/link'
import { Badge, TextField, type Column } from '@/components'
import { texts } from '@/config'
import { formatAmount } from '@/features/accounting/money'
import { hrApi, hrPage, hrPerms, JOB_QUERY_KEYS, type Job } from '@/features/hr/types'
import { ListHeader, ListToolbar, ListView, rowHref, rowLinkClass } from '@/features/lists/ListParts'
import { RefFilter } from '@/features/organization/pages'
import { formatDate } from '@/lib/format'
import { can } from '@/lib/permissions'
import { getCompanyContext } from '@/lib/server/company'
import { loadList, loadRef } from '@/lib/server/list'
import { param, type SearchParams } from '@/lib/url'

export const metadata: Metadata = { title: texts.hr.jobs.pageTitle }

type Props = { params: Promise<{ companyId: string }>; searchParams: Promise<SearchParams> }

/** งานเหมา — ค้นหา / กรองผู้รับเหมา / โครงการ / ช่วงวันที่ใน DB */
export default async function Page({ params, searchParams }: Props) {
  const { companyId } = await params
  const sp = await searchParams
  const ctx = await getCompanyContext(companyId)
  if (!ctx) return null
  const t = texts.hr.jobs
  const f = t.fields
  const path = hrPage(companyId, 'jobs')
  const [list, contractor, project] = await Promise.all([
    loadList<Job>(hrApi.jobs(companyId), sp, JOB_QUERY_KEYS),
    loadRef(hrApi.contractors(companyId), param(sp, 'contractor_id')),
    loadRef(hrApi.projects(companyId), param(sp, 'project_site_id')),
  ])
  const createHref = can(ctx.permissions, hrPerms.timesheetManage) && `${path}/new`
  const columns: Column<Job>[] = [
    {
      key: 'date',
      header: f.date,
      sortKey: 'date',
      render: (x) => (
        <Link href={rowHref(path, x.id, list.query)} className={`${rowLinkClass} whitespace-nowrap`}>
          {formatDate(x.date)}
        </Link>
      ),
    },
    {
      key: 'description',
      header: f.description,
      render: (x) => (
        <span className="flex flex-wrap items-center gap-2">
          {x.description}
          {x.locked && <Badge tone="info">{t.locked}</Badge>}
        </span>
      ),
    },
    { key: 'contractor', header: f.contractor, render: (x) => `${x.contractor.code} ${x.contractor.name}` },
    { key: 'project', header: f.project, hideOnMobile: true, render: (x) => `${x.project.code} ${x.project.name}` },
    {
      key: 'qty',
      header: f.quantity,
      align: 'right',
      hideOnMobile: true,
      render: (x) => <span className="tabular-nums whitespace-nowrap">{`${formatAmount(x.quantity)} ${x.unit}`}</span>,
    },
    { key: 'amount', header: f.amount, sortKey: 'amount', align: 'right', render: (x) => <span className="tabular-nums whitespace-nowrap">{formatAmount(x.amount)}</span> },
  ]
  return (
    <>
      <ListHeader title={t.heading} createHref={createHref} count={list.error ? undefined : list.meta.total} />
      <ListToolbar q={param(sp, 'q')} keep={{ sort: param(sp, 'sort'), page_size: param(sp, 'page_size') }}>
        <RefFilter label={f.contractor} name="contractor_id" source={hrApi.contractors(companyId)} value={contractor} />
        <RefFilter label={f.project} name="project_site_id" source={hrApi.projects(companyId)} value={project} />
        <TextField name="from" type="date" label={texts.hr.reports.fields.start} defaultValue={param(sp, 'from')} />
        <TextField name="to" type="date" label={texts.hr.reports.fields.end} defaultValue={param(sp, 'to')} />
      </ListToolbar>
      <ListView list={list} path={path} columns={columns} rowKey={(x) => x.id} sort={param(sp, 'sort') || '-date'} createHref={createHref} />
    </>
  )
}
