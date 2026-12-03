import type { Metadata } from 'next'
import { Alert } from '@/components'
import { format, texts } from '@/config'
import { ContractorForm, RatesEditor } from '@/features/hr/Forms'
import { CONTRACTOR_QUERY_KEYS, hrApi, hrPage, hrPerms, type Contractor, type Rate } from '@/features/hr/types'
import { FormPage, loadItem } from '@/features/organization/pages'
import { errorMessage } from '@/lib/http'
import { can } from '@/lib/permissions'
import { backendGet } from '@/lib/server/backend'
import { getCompanyContext } from '@/lib/server/company'
import { listHrefFromBack } from '@/lib/server/list'
import { param, type SearchParams } from '@/lib/url'

export const metadata: Metadata = { title: texts.hr.contractors.pageTitle }

type Props = { params: Promise<{ companyId: string; contractorId: string }>; searchParams: Promise<SearchParams> }

/** ผู้รับเหมา + อัตราค่าจ้าง (โหลดพร้อมกัน) */
export default async function Page({ params, searchParams }: Props) {
  const { companyId, contractorId } = await params
  const ctx = await getCompanyContext(companyId)
  if (!ctx) return null
  const t = texts.hr.contractors
  const listHref = listHrefFromBack(hrPage(companyId, 'contractors'), param(await searchParams, 'back'), CONTRACTOR_QUERY_KEYS)
  const [res, rates] = await Promise.all([
    loadItem<Contractor>(hrApi.contractors(companyId), contractorId, t.notFound),
    backendGet<Rate[]>(hrApi.rates(companyId, contractorId)).then(
      (r) => r.data,
      (err: unknown) => ({ error: errorMessage(err) }),
    ),
  ])
  if ('panel' in res) return res.panel
  const x = res.item
  const canManage = can(ctx.permissions, hrPerms.contractorManage)
  return (
    <FormPage crumb={{ app: texts.apps.hr.name, label: t.heading, href: listHref }} title={format(t.editTitle, { code: x.code })} description={x.name}>
      <div className="flex flex-col gap-8">
        <ContractorForm apiPath={hrApi.contractors(companyId)} listHref={listHref} canManage={canManage} item={x} />
        {'error' in rates ? (
          <Alert tone="error">{rates.error}</Alert>
        ) : (
          <RatesEditor apiPath={hrApi.rates(companyId, x.id)} projectsApi={hrApi.projects(companyId)} canManage={canManage} initial={rates} />
        )}
      </div>
    </FormPage>
  )
}
