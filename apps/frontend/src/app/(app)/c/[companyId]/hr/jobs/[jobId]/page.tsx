import type { Metadata } from 'next'
import { format, texts } from '@/config'
import { JobForm } from '@/features/hr/Forms'
import { hrApi, hrPage, hrPerms, JOB_QUERY_KEYS, type Job } from '@/features/hr/types'
import { FormPage, loadItem } from '@/features/organization/pages'
import { formatDate } from '@/lib/format'
import { can } from '@/lib/permissions'
import { getCompanyContext } from '@/lib/server/company'
import { listHrefFromBack } from '@/lib/server/list'
import { param, type SearchParams } from '@/lib/url'

export const metadata: Metadata = { title: texts.hr.jobs.pageTitle }

type Props = { params: Promise<{ companyId: string; jobId: string }>; searchParams: Promise<SearchParams> }

export default async function Page({ params, searchParams }: Props) {
  const { companyId, jobId } = await params
  const ctx = await getCompanyContext(companyId)
  if (!ctx) return null
  const t = texts.hr.jobs
  const listHref = listHrefFromBack(hrPage(companyId, 'jobs'), param(await searchParams, 'back'), JOB_QUERY_KEYS)
  const res = await loadItem<Job>(hrApi.jobs(companyId), jobId, t.notFound)
  if ('panel' in res) return res.panel
  const x = res.item
  return (
    <FormPage crumb={{ app: texts.apps.hr.name, label: t.heading, href: listHref }} title={format(t.editTitle, { date: formatDate(x.date) })} description={x.description}>
      <JobForm apiPath={hrApi.jobs(companyId)} listHref={listHref} contractorsApi={hrApi.contractors(companyId)} projectsApi={hrApi.projects(companyId)}
        canManage={can(ctx.permissions, hrPerms.timesheetManage)} item={x} />
    </FormPage>
  )
}
