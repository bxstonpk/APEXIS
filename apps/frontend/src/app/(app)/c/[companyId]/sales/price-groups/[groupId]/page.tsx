import type { Metadata } from 'next'
import { ButtonLink } from '@/components'
import { format, texts } from '@/config'
import { FormPage, loadItem } from '@/features/organization/pages'
import { PriceGroupForm } from '@/features/sales/PriceForms'
import { perms, PRICE_GROUP_QUERY_KEYS, salesApi, salesPage, type PriceGroup } from '@/features/sales/types'
import { can } from '@/lib/permissions'
import { getCompanyContext } from '@/lib/server/company'
import { listHrefFromBack } from '@/lib/server/list'
import { param, type SearchParams } from '@/lib/url'

export const metadata: Metadata = { title: texts.sales.priceGroups.pageTitle }

type Props = { params: Promise<{ companyId: string; groupId: string }>; searchParams: Promise<SearchParams> }

export default async function Page({ params, searchParams }: Props) {
  const { companyId, groupId } = await params
  const ctx = await getCompanyContext(companyId)
  if (!ctx) return null
  const t = texts.sales.priceGroups
  const listHref = listHrefFromBack(salesPage(companyId, 'price-groups'), param(await searchParams, 'back'), PRICE_GROUP_QUERY_KEYS)
  const res = await loadItem<PriceGroup>(salesApi.priceGroups(companyId), groupId, t.notFound)
  if ('panel' in res) return res.panel
  const x = res.item
  const aside = (
    <div className="flex flex-wrap gap-2">
      <ButtonLink href={`${salesPage(companyId, 'customers')}?price_group_id=${x.id}`} variant="secondary">
        {t.viewCustomers} ({x.customer_count})
      </ButtonLink>
      <ButtonLink href={`${salesPage(companyId, 'prices')}?price_group_id=${x.id}`} variant="secondary">
        {t.viewPrices} ({x.price_count})
      </ButtonLink>
    </div>
  )
  return (
    <FormPage crumb={{ app: texts.apps.sales.name, label: t.heading, href: listHref }} title={format(t.editTitle, { code: x.code })} description={x.name} aside={aside}>
      <PriceGroupForm apiPath={salesApi.priceGroups(companyId)} listHref={listHref} canManage={can(ctx.permissions, perms.priceManage)} item={x} />
    </FormPage>
  )
}
