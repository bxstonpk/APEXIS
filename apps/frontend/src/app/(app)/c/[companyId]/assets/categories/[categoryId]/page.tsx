import type { Metadata } from 'next'
import { format, texts } from '@/config'
import { CategoryForm } from '@/features/assets/Forms'
import { CATEGORY_QUERY_KEYS, faApi, faPage, faPerms, type Category } from '@/features/assets/types'
import { FormPage, loadItem } from '@/features/organization/pages'
import { can } from '@/lib/permissions'
import { getCompanyContext } from '@/lib/server/company'
import { listHrefFromBack } from '@/lib/server/list'
import { param, type SearchParams } from '@/lib/url'

export const metadata: Metadata = { title: texts.assets.categories.pageTitle }

type Props = { params: Promise<{ companyId: string; categoryId: string }>; searchParams: Promise<SearchParams> }

export default async function Page({ params, searchParams }: Props) {
  const { companyId, categoryId } = await params
  const ctx = await getCompanyContext(companyId)
  if (!ctx) return null
  const t = texts.assets.categories
  const listHref = listHrefFromBack(faPage(companyId, 'categories'), param(await searchParams, 'back'), CATEGORY_QUERY_KEYS)
  const res = await loadItem<Category>(faApi.categories(companyId), categoryId, t.notFound)
  if ('panel' in res) return res.panel
  const x = res.item
  return (
    <FormPage crumb={{ app: texts.apps.assets.name, label: t.heading, href: listHref }} title={format(t.editTitle, { code: x.code })} description={x.name}>
      <CategoryForm apiPath={faApi.categories(companyId)} accountsApi={faApi.accounts(companyId)} listHref={listHref}
        canManage={can(ctx.permissions, faPerms.settingsManage)} item={x} />
    </FormPage>
  )
}
