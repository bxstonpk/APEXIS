import type { Metadata } from 'next'
import Link from 'next/link'
import { SelectField, type Column } from '@/components'
import { texts } from '@/config'
import { formatAmount } from '@/features/accounting/money'
import { ASSET_QUERY_KEYS, faApi, faPage, faPerms, type AssetRow } from '@/features/assets/types'
import { AssetStatus } from '@/features/assets/Views'
import { ListHeader, ListToolbar, ListView, RefText, rowHref, rowLinkClass } from '@/features/lists/ListParts'
import { RefFilter } from '@/features/organization/pages'
import { statusFilterOptions } from '@/features/organization/resources'
import { dateText } from '@/features/sales/Views'
import { can } from '@/lib/permissions'
import { getCompanyContext } from '@/lib/server/company'
import { loadList, loadRef } from '@/lib/server/list'
import { param, type SearchParams } from '@/lib/url'

export const metadata: Metadata = { title: texts.assets.assets.pageTitle }

type Props = { params: Promise<{ companyId: string }>; searchParams: Promise<SearchParams> }

/** ทะเบียนทรัพย์สิน — ค้นหา / กรอง / เรียง / แบ่งหน้าใน DB */
export default async function Page({ params, searchParams }: Props) {
  const { companyId } = await params
  const sp = await searchParams
  const ctx = await getCompanyContext(companyId)
  if (!ctx) return null
  const t = texts.assets.assets
  const c = t.columns
  const path = faPage(companyId, 'assets')
  const [list, category, department] = await Promise.all([
    loadList<AssetRow>(faApi.assets(companyId), sp, ASSET_QUERY_KEYS),
    loadRef(faApi.categories(companyId), param(sp, 'category_id')),
    loadRef(faApi.departments(companyId), param(sp, 'department_id')),
  ])
  const createHref = can(ctx.permissions, faPerms.assetManage) && `${path}/new`
  const money = (v: string) => <span className="tabular-nums whitespace-nowrap">{formatAmount(v)}</span>
  const columns: Column<AssetRow>[] = [
    {
      key: 'no',
      header: c.no,
      sortKey: 'asset_no',
      render: (x) => (
        <Link href={rowHref(path, x.id, list.query)} className={`${rowLinkClass} font-mono text-[13px] whitespace-nowrap`}>
          {x.asset_no}
        </Link>
      ),
    },
    { key: 'name', header: c.name, sortKey: 'name', render: (x) => x.name },
    { key: 'category', header: c.category, hideOnMobile: true, render: (x) => <RefText value={x.category} /> },
    { key: 'acquired', header: c.acquiredOn, sortKey: 'acquired_on', hideOnMobile: true, render: (x) => <span className="whitespace-nowrap">{dateText(x.acquired_on)}</span> },
    { key: 'cost', header: c.cost, sortKey: 'cost', align: 'right', render: (x) => money(x.cost) },
    { key: 'accumulated', header: c.accumulated, align: 'right', hideOnMobile: true, render: (x) => money(x.accumulated_depreciation) },
    { key: 'book', header: c.bookValue, align: 'right', render: (x) => money(x.book_value) },
    { key: 'department', header: c.department, hideOnMobile: true, render: (x) => <RefText value={x.department} /> },
    { key: 'status', header: texts.common.status, render: (x) => <AssetStatus status={x.status} /> },
  ]
  return (
    <>
      <ListHeader title={t.heading} createHref={createHref} count={list.error ? undefined : list.meta.total} />
      <ListToolbar q={param(sp, 'q')} keep={{ sort: param(sp, 'sort'), page_size: param(sp, 'page_size') }}>
        <RefFilter label={t.fields.category} name="category_id" source={faApi.categories(companyId)} value={category} />
        <RefFilter label={t.fields.department} name="department_id" source={faApi.departments(companyId)} value={department} />
        <SelectField name="status" label={texts.common.status} defaultValue={param(sp, 'status')} options={statusFilterOptions(texts.assets.statuses)} />
      </ListToolbar>
      <ListView list={list} path={path} columns={columns} rowKey={(x) => x.id} sort={param(sp, 'sort') || '-asset_no'} createHref={createHref} />
    </>
  )
}
