import type { Metadata } from 'next'
import { texts } from '@/config'
import { PayRunCreateForm } from '@/features/hr/Forms'
import { hrApi, hrPage, hrPerms } from '@/features/hr/types'
import { FormPage, NoPermission } from '@/features/organization/pages'
import { can } from '@/lib/permissions'
import { getCompanyContext } from '@/lib/server/company'

export const metadata: Metadata = { title: texts.hr.payRuns.newTitle }

export default async function Page({ params }: { params: Promise<{ companyId: string }> }) {
  const { companyId } = await params
  const ctx = await getCompanyContext(companyId)
  if (!ctx) return null
  if (!can(ctx.permissions, hrPerms.payRunManage)) return <NoPermission />
  const t = texts.hr.payRuns
  const path = hrPage(companyId, 'pay-runs')
  return (
    <FormPage crumb={{ app: texts.apps.hr.name, label: t.heading, href: path }} title={t.newTitle}>
      <PayRunCreateForm apiPath={hrApi.payRuns(companyId)} docsPath={path} listHref={path} />
    </FormPage>
  )
}
