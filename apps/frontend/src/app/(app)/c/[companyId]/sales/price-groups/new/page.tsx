import type { Metadata } from 'next'
import { texts } from '@/config'
import { FormPage, NoPermission } from '@/features/organization/pages'
import { PriceGroupForm } from '@/features/sales/PriceForms'
import { perms, salesApi, salesPage } from '@/features/sales/types'
import { can } from '@/lib/permissions'
import { getCompanyContext } from '@/lib/server/company'

export const metadata: Metadata = { title: texts.sales.priceGroups.newTitle }

export default async function Page({ params }: { params: Promise<{ companyId: string }> }) {
  const { companyId } = await params
  const ctx = await getCompanyContext(companyId)
  if (!ctx) return null
  if (!can(ctx.permissions, perms.priceManage)) return <NoPermission />
  const t = texts.sales.priceGroups
  const path = salesPage(companyId, 'price-groups')
  return (
    <FormPage crumb={{ app: texts.apps.sales.name, label: t.heading, href: path }} title={t.newTitle}>
      <PriceGroupForm apiPath={salesApi.priceGroups(companyId)} listHref={path} canManage />
    </FormPage>
  )
}
