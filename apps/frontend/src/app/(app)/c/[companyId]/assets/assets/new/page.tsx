import type { Metadata } from 'next'
import { texts } from '@/config'
import { AssetForm } from '@/features/assets/Forms'
import { loadCategories } from '@/features/assets/server'
import { faApi, faPage, faPerms } from '@/features/assets/types'
import { FormPage, NoPermission } from '@/features/organization/pages'
import { can } from '@/lib/permissions'
import { getCompanyContext } from '@/lib/server/company'

export const metadata: Metadata = { title: texts.assets.assets.newTitle }

export default async function Page({ params }: { params: Promise<{ companyId: string }> }) {
  const { companyId } = await params
  const ctx = await getCompanyContext(companyId)
  if (!ctx) return null
  if (!can(ctx.permissions, faPerms.assetManage)) return <NoPermission />
  const t = texts.assets.assets
  const path = faPage(companyId, 'assets')
  return (
    <FormPage crumb={{ app: texts.apps.assets.name, label: t.heading, href: path }} title={t.newTitle}>
      <AssetForm
        apiPath={faApi.assets(companyId)}
        sourcesApi={faApi.sources(companyId)}
        departmentsApi={faApi.departments(companyId)}
        listHref={path}
        categories={await loadCategories(companyId, true)}
        canManage
      />
    </FormPage>
  )
}
