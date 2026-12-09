import type { Metadata } from 'next'
import { texts } from '@/config'
import { CategoryForm } from '@/features/assets/Forms'
import { faApi, faPage, faPerms } from '@/features/assets/types'
import { FormPage, NoPermission } from '@/features/organization/pages'
import { can } from '@/lib/permissions'
import { getCompanyContext } from '@/lib/server/company'

export const metadata: Metadata = { title: texts.assets.categories.newTitle }

export default async function Page({ params }: { params: Promise<{ companyId: string }> }) {
  const { companyId } = await params
  const ctx = await getCompanyContext(companyId)
  if (!ctx) return null
  if (!can(ctx.permissions, faPerms.settingsManage)) return <NoPermission />
  const t = texts.assets.categories
  const path = faPage(companyId, 'categories')
  return (
    <FormPage crumb={{ app: texts.apps.assets.name, label: t.heading, href: path }} title={t.newTitle}>
      <CategoryForm apiPath={faApi.categories(companyId)} accountsApi={faApi.accounts(companyId)} listHref={path} canManage />
    </FormPage>
  )
}
