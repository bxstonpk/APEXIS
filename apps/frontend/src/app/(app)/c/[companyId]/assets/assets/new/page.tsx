import type { Metadata } from 'next'
import { texts } from '@/config'
import { AssetForm } from '@/features/assets/Forms'
import { loadCategories } from '@/features/assets/server'
import { faApi, faPage, faPerms } from '@/features/assets/types'
import { FormPage, NoPermission } from '@/features/organization/pages'
import { can } from '@/lib/permissions'
import { getCompanyContext } from '@/lib/server/company'
import { param, type SearchParams } from '@/lib/url'

export const metadata: Metadata = { title: texts.assets.assets.newTitle }

/** ขึ้นทะเบียน — ?entry_id=&line_no=&category_id= (จากหน้ารอขึ้นทะเบียน) = เลือกรายการซื้อนั้นไว้ให้ */
export default async function Page({ params, searchParams }: { params: Promise<{ companyId: string }>; searchParams: Promise<SearchParams> }) {
  const { companyId } = await params
  const sp = await searchParams
  const entryId = param(sp, 'entry_id')
  const lineNo = Number(param(sp, 'line_no'))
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
        initialSource={entryId && lineNo > 0 ? { categoryId: param(sp, 'category_id'), entryId, lineNo } : undefined}
      />
    </FormPage>
  )
}
