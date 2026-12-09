import type { Metadata } from 'next'
import Link from 'next/link'
import { SelectField, type Column } from '@/components'
import { texts } from '@/config'
import { ListHeader, ListToolbar, ListView, rowHref, rowLinkClass, StatusBadge } from '@/features/lists/ListParts'
import { statusFilterOptions } from '@/features/organization/resources'
import { perms, PRICE_GROUP_QUERY_KEYS, salesApi, salesPage, type PriceGroup } from '@/features/sales/types'
import { can } from '@/lib/permissions'
import { getCompanyContext } from '@/lib/server/company'
import { loadList } from '@/lib/server/list'
import { param, type SearchParams } from '@/lib/url'

export const metadata: Metadata = { title: texts.sales.priceGroups.pageTitle }

type Props = { params: Promise<{ companyId: string }>; searchParams: Promise<SearchParams> }

/** กลุ่มราคา — จำนวนลูกค้า / ราคา ลิงก์ไปรายการที่กรองตามกลุ่ม */
export default async function Page({ params, searchParams }: Props) {
  const { companyId } = await params
  const sp = await searchParams
  const ctx = await getCompanyContext(companyId)
  if (!ctx) return null
  const t = texts.sales.priceGroups
  const f = t.fields
  const path = salesPage(companyId, 'price-groups')
  const customersPath = salesPage(companyId, 'customers')
  const pricesPath = salesPage(companyId, 'prices')
  const list = await loadList<PriceGroup>(salesApi.priceGroups(companyId), sp, PRICE_GROUP_QUERY_KEYS)
  const createHref = can(ctx.permissions, perms.priceManage) && `${path}/new`
  const countLink = (href: string, n: number) => (
    <Link href={href} className="tabular-nums text-primary hover:underline">
      {n}
    </Link>
  )
  const columns: Column<PriceGroup>[] = [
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
    { key: 'customers', header: f.customers, align: 'right', render: (x) => countLink(`${customersPath}?price_group_id=${x.id}`, x.customer_count) },
    { key: 'prices', header: f.prices, align: 'right', render: (x) => countLink(`${pricesPath}?price_group_id=${x.id}`, x.price_count) },
    { key: 'status', header: texts.common.status, render: (x) => <StatusBadge status={x.status} /> },
  ]
  return (
    <>
      <ListHeader title={t.heading} createHref={createHref} count={list.error ? undefined : list.meta.total} />
      <ListToolbar q={param(sp, 'q')} keep={{ sort: param(sp, 'sort'), page_size: param(sp, 'page_size') }}>
        <SelectField name="status" label={texts.common.status} defaultValue={param(sp, 'status')} options={statusFilterOptions()} />
      </ListToolbar>
      <ListView list={list} path={path} columns={columns} rowKey={(x) => x.id} sort={param(sp, 'sort') || 'code'} createHref={createHref} />
    </>
  )
}
