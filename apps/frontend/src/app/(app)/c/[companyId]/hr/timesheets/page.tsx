import { ChevronLeft, ChevronRight } from 'lucide-react'
import type { Metadata } from 'next'
import Form from 'next/form'
import { Alert, Button, ButtonLink, PageHeader, TextField } from '@/components'
import { texts } from '@/config'
import { DaySheetForm } from '@/features/hr/DaySheetForm'
import { hrApi, hrPage, hrPerms, shiftDay, type DaySheet, type Ref } from '@/features/hr/types'
import { formatDate, today } from '@/lib/format'
import { errorMessage } from '@/lib/http'
import { can } from '@/lib/permissions'
import { backendGet } from '@/lib/server/backend'
import { getCompanyContext } from '@/lib/server/company'
import { param, type SearchParams } from '@/lib/url'

export const metadata: Metadata = { title: texts.hr.timesheets.pageTitle }

type Props = { params: Promise<{ companyId: string }>; searchParams: Promise<SearchParams> }

/**
 * ลงงานรายวัน — ?date=YYYY-MM-DD (ไม่ส่ง = วันนี้)
 * ลงงานของวัน (ทุกคน, JOIN เดียว) + โครงการที่ดำเนินการอยู่โหลดพร้อมกัน
 */
export default async function Page({ params, searchParams }: Props) {
  const { companyId } = await params
  const sp = await searchParams
  const ctx = await getCompanyContext(companyId)
  if (!ctx) return null
  const t = texts.hr.timesheets
  const path = hrPage(companyId, 'timesheets')
  const raw = param(sp, 'date')
  const date = /^\d{4}-\d{2}-\d{2}$/.test(raw) ? raw : today()
  const [sheet, projects] = await Promise.all([
    backendGet<DaySheet>(hrApi.daySheets(companyId), new URLSearchParams({ date })).then(
      (r) => r.data,
      (err: unknown) => ({ error: errorMessage(err) }),
    ),
    backendGet<Ref[]>(hrApi.projects(companyId), new URLSearchParams({ status: 'active', page_size: '100', sort: 'code' })).then(
      (r) => r.data,
      () => [] as Ref[],
    ),
  ])
  return (
    <div className="flex flex-col gap-5">
      <PageHeader title={t.heading} description={formatDate(date)} />
      <div className="flex flex-wrap items-end gap-2 rounded-(--radius-panel) border border-line bg-surface p-4 shadow-card">
        <Form action="" className="flex flex-wrap items-end gap-2">
          <TextField name="date" type="date" label={t.date} defaultValue={date} />
          <Button type="submit">{t.show}</Button>
        </Form>
        <div className="ml-auto flex flex-wrap gap-2">
          <ButtonLink href={`${path}?date=${shiftDay(date, -1)}`} variant="secondary">
            <ChevronLeft aria-hidden />
            {t.prev}
          </ButtonLink>
          <ButtonLink href={`${path}?date=${today()}`} variant="secondary">
            {t.today}
          </ButtonLink>
          <ButtonLink href={`${path}?date=${shiftDay(date, 1)}`} variant="secondary">
            {t.next}
            <ChevronRight aria-hidden />
          </ButtonLink>
        </div>
      </div>
      {'error' in sheet ? (
        <Alert tone="error">{sheet.error}</Alert>
      ) : (
        <DaySheetForm key={date} apiPath={hrApi.daySheets(companyId)} sheet={sheet} projects={projects} canManage={can(ctx.permissions, hrPerms.timesheetManage)} />
      )}
    </div>
  )
}
