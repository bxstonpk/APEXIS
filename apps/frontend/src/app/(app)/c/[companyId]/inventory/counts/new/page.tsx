import type { Metadata } from 'next'
import { texts } from '@/config'
import { NewCountForm } from '@/features/inventory/CountForms'
import { invApi, inventoryPage, invPerms } from '@/features/inventory/types'
import { FormPage, NoPermission } from '@/features/organization/pages'
import { can } from '@/lib/permissions'
import { getCompanyContext } from '@/lib/server/company'

export const metadata: Metadata = { title: texts.inventory.counts.newTitle }

export default async function Page({ params }: { params: Promise<{ companyId: string }> }) {
  const { companyId } = await params
  const ctx = await getCompanyContext(companyId)
  if (!ctx) return null
  if (!can(ctx.permissions, invPerms.countManage)) return <NoPermission />
  const t = texts.inventory.counts
  const path = inventoryPage(companyId, 'counts')
  return (
    <FormPage crumb={{ app: texts.apps.inventory.name, label: t.heading, href: path }} title={t.newTitle}>
      <NewCountForm apiPath={invApi.counts(companyId)} warehousesApi={invApi.warehouses(companyId)} categoriesApi={invApi.categories(companyId)}
        countsPath={path} listHref={path} />
    </FormPage>
  )
}
