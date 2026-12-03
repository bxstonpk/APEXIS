import type { Metadata } from 'next'
import Link from 'next/link'
import { SelectField, type Column } from '@/components'
import { texts } from '@/config'
import { CONTRACTOR_QUERY_KEYS, hrApi, hrPage, hrPerms, type Contractor } from '@/features/hr/types'
import { ListHeader, ListToolbar, ListView, rowHref, rowLinkClass, StatusBadge } from '@/features/lists/ListParts'
import { statusFilterOptions } from '@/features/organization/resources'
import { can } from '@/lib/permissions'
import { getCompanyContext } from '@/lib/server/company'
import { loadList } from '@/lib/server/list'
import { param, type SearchParams } from '@/lib/url'

export const metadata: Metadata = { title: texts.hr.contractors.pageTitle }

type Props = { params: Promise<{ companyId: string }>; searchParams: Promise<SearchParams> }

/** ผู้รับเหมา — ค้นหา / กรอง / แบ่งหน้าใน DB (URL query) */
export default async function Page({ params, searchParams }: Props) {
  const { companyId } = await params
  const sp = await searchParams
  const ctx = await getCompanyContext(companyId)
  if (!ctx) return null
  const t = texts.hr.contractors
  const f = t.fields
  const path = hrPage(companyId, 'contractors')
  const list = await loadList<Contractor>(hrApi.contractors(companyId), sp, CONTRACTOR_QUERY_KEYS)
  const createHref = can(ctx.permissions, hrPerms.contractorManage) && `${path}/new`
  const columns: Column<Contractor>[] = [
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
    { key: 'type', header: f.taxType, hideOnMobile: true, render: (x) => texts.hr.taxTypes[x.tax_type] ?? x.tax_type },
    { key: 'tax', header: f.taxId, hideOnMobile: true, render: (x) => <span className="font-mono text-[13px]">{x.tax_id || '–'}</span> },
    { key: 'phone', header: f.phone, hideOnMobile: true, render: (x) => x.phone || '–' },
    { key: 'status', header: texts.common.status, render: (x) => <StatusBadge status={x.status} /> },
  ]
  return (
    <>
      <ListHeader title={t.heading} createHref={createHref} count={list.error ? undefined : list.meta.total} />
      <ListToolbar q={param(sp, 'q')} keep={{ sort: param(sp, 'sort'), page_size: param(sp, 'page_size') }}>
        <SelectField name="tax_type" label={f.taxType} defaultValue={param(sp, 'tax_type')}
          options={[{ value: '', label: texts.common.all }, ...Object.entries(texts.hr.taxTypes).map(([value, label]) => ({ value, label }))]} />
        <SelectField name="status" label={texts.common.status} defaultValue={param(sp, 'status')} options={statusFilterOptions()} />
      </ListToolbar>
      <ListView list={list} path={path} columns={columns} rowKey={(x) => x.id} sort={param(sp, 'sort') || 'code'} createHref={createHref} />
    </>
  )
}
