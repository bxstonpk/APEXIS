import type { Metadata } from 'next'
import { texts } from '@/config'
import { ContractorForm } from '@/features/hr/Forms'
import { hrApi, hrPage, hrPerms } from '@/features/hr/types'
import { FormPage, NoPermission } from '@/features/organization/pages'
import { can } from '@/lib/permissions'
import { getCompanyContext } from '@/lib/server/company'

export const metadata: Metadata = { title: texts.hr.contractors.newTitle }

export default async function Page({ params }: { params: Promise<{ companyId: string }> }) {
  const { companyId } = await params
  const ctx = await getCompanyContext(companyId)
  if (!ctx) return null
  if (!can(ctx.permissions, hrPerms.contractorManage)) return <NoPermission />
  const t = texts.hr.contractors
  const path = hrPage(companyId, 'contractors')
  return (
    <FormPage crumb={{ app: texts.apps.hr.name, label: t.heading, href: path }} title={t.newTitle}>
      <ContractorForm apiPath={hrApi.contractors(companyId)} listHref={path} canManage />
    </FormPage>
  )
}
