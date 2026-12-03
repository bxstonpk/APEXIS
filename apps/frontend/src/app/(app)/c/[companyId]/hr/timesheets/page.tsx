import { ChevronLeft, ChevronRight } from 'lucide-react'
import type { Metadata } from 'next'
import Form from 'next/form'
import { Alert, Button, ButtonLink, PageHeader, TextField } from '@/components'
import { format, texts } from '@/config'
import { TimesheetGrid } from '@/features/hr/TimesheetGrid'
import { hrApi, hrPage, hrPerms, periodOf, shiftPeriod, type Timesheet } from '@/features/hr/types'
import { RefFilter } from '@/features/organization/pages'
import { formatDate, today } from '@/lib/format'
import { errorMessage } from '@/lib/http'
import { can } from '@/lib/permissions'
import { backendGet } from '@/lib/server/backend'
import { getCompanyContext } from '@/lib/server/company'
import { loadRef } from '@/lib/server/list'
import { param, withQuery, type SearchParams } from '@/lib/url'

export const metadata: Metadata = { title: texts.hr.timesheets.pageTitle }

type Props = { params: Promise<{ companyId: string }>; searchParams: Promise<SearchParams> }

/**
 * ลงงานรายวัน — ?project_site_id=&period=YYYY-MM-DD (วันใดก็ได้ในรอบ — ปัดเป็นรอบ 1–15 / 16–สิ้นเดือน)
 * โครงการ + ลงงานของรอบโหลดพร้อมกัน (GET /hr-timesheets คืนลงงาน + วันที่ลงโครงการอื่น + รอบที่อนุมัติแล้ว)
 */
export default async function Page({ params, searchParams }: Props) {
  const { companyId } = await params
  const sp = await searchParams
  const ctx = await getCompanyContext(companyId)
  if (!ctx) return null
  const t = texts.hr.timesheets
  const path = hrPage(companyId, 'timesheets')
  const projectId = param(sp, 'project_site_id')
  const raw = param(sp, 'period')
  const period = periodOf(/^\d{4}-\d{2}-\d{2}$/.test(raw) ? raw : today())
  const [project, sheet] = await Promise.all([
    loadRef(hrApi.projects(companyId), projectId),
    projectId
      ? backendGet<Timesheet>(hrApi.timesheets(companyId), new URLSearchParams({ project_site_id: projectId, from: period.start, to: period.end })).then(
          (r) => r.data,
          (err: unknown) => ({ error: errorMessage(err) }),
        )
      : Promise.resolve(null),
  ])
  const query = new URLSearchParams(projectId ? { project_site_id: projectId } : {})
  const prev = shiftPeriod(period.start, -1)
  const next = shiftPeriod(period.start, 1)
  return (
    <div className="flex flex-col gap-5">
      <PageHeader title={t.heading} description={format(texts.hr.payRuns.periodLabel, { start: formatDate(period.start), end: formatDate(period.end) })} />
      <div className="flex flex-wrap items-end gap-2 rounded-(--radius-panel) border border-line bg-surface p-4 shadow-card">
        <Form action="" className="flex flex-wrap items-end gap-2">
          <RefFilter label={t.project} name="project_site_id" source={hrApi.projects(companyId)} value={project} />
          <TextField name="period" type="date" label={t.period} defaultValue={period.start} />
          <Button type="submit">{t.show}</Button>
        </Form>
        <div className="ml-auto flex gap-2">
          <ButtonLink href={withQuery(path, query, { period: prev.start })} variant="secondary">
            <ChevronLeft aria-hidden />
            {t.prev}
          </ButtonLink>
          <ButtonLink href={withQuery(path, query, { period: next.start })} variant="secondary">
            {t.next}
            <ChevronRight aria-hidden />
          </ButtonLink>
        </div>
      </div>
      {!projectId && <p className="rounded-(--radius-panel) border border-dashed border-line-strong bg-surface px-4 py-10 text-center text-sm text-ink-muted">{t.pickProject}</p>}
      {sheet && 'error' in sheet && <Alert tone="error">{sheet.error}</Alert>}
      {sheet && !('error' in sheet) && (
        <TimesheetGrid
          key={`${projectId}-${period.start}`}
          apiPath={hrApi.timesheets(companyId)}
          contractorsApi={hrApi.contractors(companyId)}
          sheet={sheet}
          canManage={can(ctx.permissions, hrPerms.timesheetManage)}
        />
      )}
    </div>
  )
}
