import type { Metadata } from 'next'
import Link from 'next/link'
import { Badge, TextField, type Column } from '@/components'
import { texts } from '@/config'
import { formatAmount } from '@/features/accounting/money'
import { ListHeader, ListToolbar, ListView, rowHref, rowLinkClass } from '@/features/lists/ListParts'
import { RefFilter } from '@/features/organization/pages'
import { perms, PRICE_QUERY_KEYS, salesApi, salesPage, type Price } from '@/features/sales/types'
import { formatDate } from '@/lib/format'
import { can } from '@/lib/permissions'
import { getCompanyContext } from '@/lib/server/company'
import { loadList, loadRef } from '@/lib/server/list'
import { param, type SearchParams } from '@/lib/url'

export const metadata: Metadata = { title: texts.sales.prices.pageTitle }

type Props = { params: Promise<{ companyId: string }>; searchParams: Promise<SearchParams> }

/** ราคาขาย — กรองสินค้า / กลุ่มราคา / ลูกค้า / วันที่มีผล ใน URL (กรองและแบ่งหน้าใน DB) */
export default async function Page({ params, searchParams }: Props) {
  const { companyId } = await params
  const sp = await searchParams
  const ctx = await getCompanyContext(companyId)
  if (!ctx) return null
  const t = texts.sales.prices
  const f = t.fields
  const path = salesPage(companyId, 'prices')
  const [list, item, group, customer] = await Promise.all([
    loadList<Price>(salesApi.prices(companyId), sp, PRICE_QUERY_KEYS),
    loadRef(salesApi.items(companyId), param(sp, 'item_id')),
    loadRef(salesApi.priceGroups(companyId), param(sp, 'price_group_id')),
    loadRef(salesApi.customers(companyId), param(sp, 'customer_id')),
  ])
  // เพิ่มราคาจากรายการที่กรองไว้ = ตั้งค่าสินค้า / กลุ่ม / ลูกค้าเดิมให้
  const preset = new URLSearchParams()
  for (const k of ['item_id', 'price_group_id', 'customer_id']) if (param(sp, k)) preset.set(k, param(sp, k))
  const createHref = can(ctx.permissions, perms.priceManage) && `${path}/new${preset.size ? `?${preset}` : ''}`
  const columns: Column<Price>[] = [
    {
      key: 'item',
      header: f.item,
      render: (x) => (
        <Link href={rowHref(path, x.id, list.query)} className={rowLinkClass}>
          <span className="font-mono text-[13px]">{x.item.code}</span> {x.item.name}
        </Link>
      ),
    },
    {
      key: 'target',
      header: f.target,
      render: (x) => {
        const ref = x.customer ?? x.price_group
        return (
          <span className="flex flex-wrap items-center gap-2">
            <Badge tone={x.customer ? 'info' : 'neutral'}>{t.targets[x.customer ? 'customer' : 'group']}</Badge>
            {ref && (
              <span>
                <span className="text-[13px] text-ink-muted">{ref.code}</span> {ref.name}
              </span>
            )}
          </span>
        )
      },
    },
    {
      key: 'price',
      header: f.unitPrice,
      align: 'right',
      render: (x) => (
        <span className="block whitespace-nowrap">
          <span className="tabular-nums">{formatAmount(x.unit_price)}</span>
          <span className="block text-[12px] text-ink-muted">{t.vat[String(x.price_includes_vat)]}</span>
        </span>
      ),
    },
    { key: 'from', header: f.validFrom, sortKey: 'valid_from', render: (x) => <span className="whitespace-nowrap">{formatDate(x.valid_from)}</span> },
    { key: 'to', header: f.validTo, hideOnMobile: true, render: (x) => <span className="whitespace-nowrap">{x.valid_to ? formatDate(x.valid_to) : t.openEnded}</span> },
  ]
  return (
    <>
      <ListHeader title={t.heading} createHref={createHref} count={list.error ? undefined : list.meta.total} />
      <ListToolbar q={param(sp, 'q')} keep={{ sort: param(sp, 'sort'), page_size: param(sp, 'page_size') }}>
        <RefFilter label={f.item} name="item_id" source={salesApi.items(companyId)} value={item} />
        <RefFilter label={f.priceGroup} name="price_group_id" source={salesApi.priceGroups(companyId)} value={group} />
        <RefFilter label={f.customer} name="customer_id" source={salesApi.customers(companyId)} value={customer} />
        <TextField name="date" type="date" label={f.date} defaultValue={param(sp, 'date')} />
      </ListToolbar>
      <ListView list={list} path={path} columns={columns} rowKey={(x) => x.id} sort={param(sp, 'sort') || '-valid_from'} createHref={createHref} />
    </>
  )
}
