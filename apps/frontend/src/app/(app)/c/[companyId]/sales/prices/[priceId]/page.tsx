import type { Metadata } from 'next'
import { format, texts } from '@/config'
import { FormPage, loadItem } from '@/features/organization/pages'
import { PriceForm } from '@/features/sales/PriceForms'
import { perms, PRICE_QUERY_KEYS, salesApi, salesPage, type Price } from '@/features/sales/types'
import { can } from '@/lib/permissions'
import { getCompanyContext } from '@/lib/server/company'
import { listHrefFromBack } from '@/lib/server/list'
import { param, type SearchParams } from '@/lib/url'

export const metadata: Metadata = { title: texts.sales.prices.pageTitle }

type Props = { params: Promise<{ companyId: string; priceId: string }>; searchParams: Promise<SearchParams> }

export default async function Page({ params, searchParams }: Props) {
  const { companyId, priceId } = await params
  const ctx = await getCompanyContext(companyId)
  if (!ctx) return null
  const t = texts.sales.prices
  const listHref = listHrefFromBack(salesPage(companyId, 'prices'), param(await searchParams, 'back'), PRICE_QUERY_KEYS)
  const res = await loadItem<Price>(salesApi.prices(companyId), priceId, t.notFound)
  if ('panel' in res) return res.panel
  const x = res.item
  const target = x.customer ?? x.price_group
  return (
    <FormPage crumb={{ app: texts.apps.sales.name, label: t.heading, href: listHref }} title={format(t.editTitle, { code: x.item.code })}
      description={`${x.item.name} · ${t.targets[x.customer ? 'customer' : 'group']} ${target ? `${target.code} ${target.name}` : ''}`}>
      <PriceForm apiPath={salesApi.prices(companyId)} itemsApi={salesApi.items(companyId)} groupsApi={salesApi.priceGroups(companyId)}
        customersApi={salesApi.customers(companyId)} listHref={listHref} canManage={can(ctx.permissions, perms.priceManage)} item={x} />
    </FormPage>
  )
}
