import type { Metadata } from 'next'
import { texts } from '@/config'
import { FormPage, NoPermission } from '@/features/organization/pages'
import { PriceForm } from '@/features/sales/PriceForms'
import { perms, PRICE_QUERY_KEYS, salesApi, salesPage } from '@/features/sales/types'
import { can } from '@/lib/permissions'
import { getCompanyContext } from '@/lib/server/company'
import { listHrefFromBack, loadRef } from '@/lib/server/list'
import { param, type SearchParams } from '@/lib/url'

export const metadata: Metadata = { title: texts.sales.prices.newTitle }

type Props = { params: Promise<{ companyId: string }>; searchParams: Promise<SearchParams> }

/** ?item_id= / ?price_group_id= / ?customer_id= = ตั้งค่าเริ่มต้นจากรายการที่กรองไว้ */
export default async function Page({ params, searchParams }: Props) {
  const { companyId } = await params
  const sp = await searchParams
  const ctx = await getCompanyContext(companyId)
  if (!ctx) return null
  if (!can(ctx.permissions, perms.priceManage)) return <NoPermission />
  const t = texts.sales.prices
  const [item, group, customer] = await Promise.all([
    loadRef(salesApi.items(companyId), param(sp, 'item_id')),
    loadRef(salesApi.priceGroups(companyId), param(sp, 'price_group_id')),
    loadRef(salesApi.customers(companyId), param(sp, 'customer_id')),
  ])
  const filter = new URLSearchParams()
  for (const k of ['item_id', 'price_group_id', 'customer_id']) if (param(sp, k)) filter.set(k, param(sp, k))
  const listHref = listHrefFromBack(salesPage(companyId, 'prices'), filter.toString(), PRICE_QUERY_KEYS)
  return (
    <FormPage crumb={{ app: texts.apps.sales.name, label: t.heading, href: listHref }} title={t.newTitle}>
      <PriceForm apiPath={salesApi.prices(companyId)} itemsApi={salesApi.items(companyId)} groupsApi={salesApi.priceGroups(companyId)}
        customersApi={salesApi.customers(companyId)} listHref={listHref} canManage preset={{ item, group, customer }} />
    </FormPage>
  )
}
