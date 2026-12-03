import type { Metadata } from 'next'
import { format, texts } from '@/config'
import { AdjustmentTypeForm } from '@/features/hr/Forms'
import { ADJUSTMENT_TYPE_QUERY_KEYS, hrApi, hrPage, hrPerms, type AdjustmentType } from '@/features/hr/types'
import { FormPage, loadItem } from '@/features/organization/pages'
import { can } from '@/lib/permissions'
import { getCompanyContext } from '@/lib/server/company'
import { listHrefFromBack } from '@/lib/server/list'
import { param, type SearchParams } from '@/lib/url'

export const metadata: Metadata = { title: texts.hr.adjustmentTypes.pageTitle }

type Props = { params: Promise<{ companyId: string; typeId: string }>; searchParams: Promise<SearchParams> }

export default async function Page({ params, searchParams }: Props) {
  const { companyId, typeId } = await params
  const ctx = await getCompanyContext(companyId)
  if (!ctx) return null
  const t = texts.hr.adjustmentTypes
  const listHref = listHrefFromBack(hrPage(companyId, 'adjustment-types'), param(await searchParams, 'back'), ADJUSTMENT_TYPE_QUERY_KEYS)
  const res = await loadItem<AdjustmentType>(hrApi.adjustmentTypes(companyId), typeId, t.notFound)
  if ('panel' in res) return res.panel
  const x = res.item
  return (
    <FormPage crumb={{ app: texts.apps.hr.name, label: t.heading, href: listHref }} title={format(t.editTitle, { code: x.code })} description={x.name}>
      <AdjustmentTypeForm apiPath={hrApi.adjustmentTypes(companyId)} listHref={listHref} accountsApi={hrApi.accounts(companyId)}
        canManage={can(ctx.permissions, hrPerms.settingsManage)} item={x} />
    </FormPage>
  )
}
