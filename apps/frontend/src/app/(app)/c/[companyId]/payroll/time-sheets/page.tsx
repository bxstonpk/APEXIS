import { ChevronLeft, ChevronRight } from 'lucide-react'
import type { Metadata } from 'next'
import Form from 'next/form'
import { Alert, Button, ButtonLink, PageHeader, TextField } from '@/components'
import { texts } from '@/config'
import { shiftDay } from '@/features/hr/types'
import { TimeSheetForm } from '@/features/payroll/TimeSheetForm'
import { payrollApi, payrollPage, payrollPerms, type TimeSheet } from '@/features/payroll/types'
import { formatDate, today } from '@/lib/format'
import { errorMessage } from '@/lib/http'
import { can } from '@/lib/permissions'
import { backendGet } from '@/lib/server/backend'
import { getCompanyContext } from '@/lib/server/company'
import { param, type SearchParams } from '@/lib/url'

export const metadata: Metadata = { title: texts.payroll.timeSheets.pageTitle }

type Props = { params: Promise<{ companyId: string }>; searchParams: Promise<SearchParams> }

/** ลงเวลา — ?date=YYYY-MM-DD (ไม่ส่ง = วันนี้); ทุกคนที่ทำงาน ณ วันนั้น + การลาของวัน (backend รวมในคำขอเดียว) */
export default async function Page({ params, searchParams }: Props) {
  const { companyId } = await params
  const sp = await searchParams
  const ctx = await getCompanyContext(companyId)
  if (!ctx) return null
  const t = texts.payroll.timeSheets
  const path = payrollPage(companyId, 'time-sheets')
  const raw = param(sp, 'date')
  const date = /^\d{4}-\d{2}-\d{2}$/.test(raw) ? raw : today()
  const sheet = await backendGet<TimeSheet>(payrollApi.timeSheets(companyId), new URLSearchParams({ date })).then(
    (r) => r.data,
    (err: unknown) => ({ error: errorMessage(err) }),
  )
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
        <TimeSheetForm key={date} apiPath={payrollApi.timeSheets(companyId)} sheet={sheet} canManage={can(ctx.permissions, payrollPerms.attendanceManage)} />
      )}
    </div>
  )
}
