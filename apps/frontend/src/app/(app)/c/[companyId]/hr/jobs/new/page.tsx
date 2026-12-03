import type { Metadata } from 'next'
import { texts } from '@/config'
import { JobForm } from '@/features/hr/Forms'
import { hrApi, hrPage, hrPerms } from '@/features/hr/types'
import { FormPage, NoPermission } from '@/features/organization/pages'
import { can } from '@/lib/permissions'
import { getCompanyContext } from '@/lib/server/company'

export const metadata: Metadata = { title: texts.hr.jobs.newTitle }

export default async function Page({ params }: { params: Promise<{ companyId: string }> }) {
  const { companyId } = await params
  const ctx = await getCompanyContext(companyId)
  if (!ctx) return null
  if (!can(ctx.permissions, hrPerms.timesheetManage)) return <NoPermission />
  const t = texts.hr.jobs
  const path = hrPage(companyId, 'jobs')
  return (
    <FormPage crumb={{ app: texts.apps.hr.name, label: t.heading, href: path }} title={t.newTitle}>
      <JobForm apiPath={hrApi.jobs(companyId)} listHref={path} contractorsApi={hrApi.contractors(companyId)} projectsApi={hrApi.projects(companyId)} canManage />
    </FormPage>
  )
}
