import { ChevronLeft, ChevronRight } from 'lucide-react'
import type { Metadata } from 'next'
import Form from 'next/form'
import Link from 'next/link'
import { Alert, Button, ButtonLink, PageHeader, TextField } from '@/components'
import { format, texts } from '@/config'
import { daysBetween, hrApi, hrPage, monthRange, type Calendar } from '@/features/hr/types'
import { RefFilter } from '@/features/organization/pages'
import { cx } from '@/lib/cx'
import { formatDate, today } from '@/lib/format'
import { errorMessage } from '@/lib/http'
import { backendGet } from '@/lib/server/backend'
import { getCompanyContext } from '@/lib/server/company'
import { loadRef } from '@/lib/server/list'
import { param, withQuery, type SearchParams } from '@/lib/url'

export const metadata: Metadata = { title: texts.hr.calendar.pageTitle }

type Props = { params: Promise<{ companyId: string }>; searchParams: Promise<SearchParams> }

const WEEKDAYS = ['อา', 'จ', 'อ', 'พ', 'พฤ', 'ศ', 'ส']

const shiftMonth = (month: string, step: number) => {
  const [y, m] = month.split('-').map(Number) as [number, number]
  const d = new Date(Date.UTC(y, m - 1 + step, 1))
  return d.toISOString().slice(0, 7)
}

/**
 * ปฏิทินลงงาน — ?month=YYYY-MM&project_site_id=&contractor_id=
 * แถว = ผู้รับเหมา, คอลัมน์ = วันของเดือน; ช่อง = รหัสโครงการ (½ = ครึ่งวัน) / ลา / ขาด — กดช่องไปหน้าลงงานของวันนั้น
 */
export default async function Page({ params, searchParams }: Props) {
  const { companyId } = await params
  const sp = await searchParams
  const ctx = await getCompanyContext(companyId)
  if (!ctx) return null
  const t = texts.hr.calendar
  const path = hrPage(companyId, 'calendar')
  const dayPath = hrPage(companyId, 'timesheets')
  const month = /^\d{4}-\d{2}$/.test(param(sp, 'month')) ? param(sp, 'month') : today().slice(0, 7)
  const range = monthRange(month)
  const q = new URLSearchParams({ from: range.start, to: range.end })
  for (const k of ['project_site_id', 'contractor_id']) if (param(sp, k)) q.set(k, param(sp, k))
  const [cal, project, contractor] = await Promise.all([
    backendGet<Calendar>(hrApi.calendar(companyId), q).then(
      (r) => r.data,
      (err: unknown) => ({ error: errorMessage(err) }),
    ),
    loadRef(hrApi.projects(companyId), param(sp, 'project_site_id')),
    loadRef(hrApi.contractors(companyId), param(sp, 'contractor_id')),
  ])
  const dates = daysBetween(range.start, range.end)
  const keep = new URLSearchParams()
  for (const k of ['project_site_id', 'contractor_id']) if (param(sp, k)) keep.set(k, param(sp, k))
  const th = 'px-1 py-2 text-center text-[12px] font-medium text-ink-muted'
  return (
    <div className="flex flex-col gap-5">
      <PageHeader title={t.heading} description={format(texts.hr.payRuns.periodLabel, { start: formatDate(range.start), end: formatDate(range.end) })} />
      <div className="flex flex-wrap items-end gap-2 rounded-(--radius-panel) border border-line bg-surface p-4 shadow-card">
        <Form action="" className="flex flex-wrap items-end gap-2">
          <TextField name="month" type="month" label={t.month} defaultValue={month} />
          <RefFilter label={t.project} name="project_site_id" source={hrApi.projects(companyId)} value={project} />
          <RefFilter label={t.contractor} name="contractor_id" source={hrApi.contractors(companyId)} value={contractor} />
          <Button type="submit">{t.show}</Button>
        </Form>
        <div className="ml-auto flex gap-2">
          <ButtonLink href={withQuery(path, keep, { month: shiftMonth(month, -1) })} variant="secondary">
            <ChevronLeft aria-hidden />
            {t.prev}
          </ButtonLink>
          <ButtonLink href={withQuery(path, keep, { month: shiftMonth(month, 1) })} variant="secondary">
            {t.next}
            <ChevronRight aria-hidden />
          </ButtonLink>
        </div>
      </div>
      {'error' in cal ? (
        <Alert tone="error">{cal.error}</Alert>
      ) : cal.rows.length === 0 ? (
        <p className="rounded-(--radius-panel) border border-dashed border-line-strong bg-surface px-4 py-10 text-center text-sm text-ink-muted">{t.empty}</p>
      ) : (
        <div className="overflow-x-auto rounded-(--radius-panel) border border-line bg-surface shadow-card">
          <table className="w-full border-collapse text-sm">
            <thead>
              <tr className="border-b border-line bg-subtle">
                <th scope="col" className="sticky left-0 z-10 min-w-44 bg-subtle px-3 py-2 text-left text-[13px] font-medium text-ink-muted">{t.contractor}</th>
                {dates.map((d) => {
                  const wd = new Date(`${d}T00:00:00Z`).getUTCDay()
                  return (
                    <th key={d} scope="col" className={cx(th, 'min-w-11', wd === 0 && 'bg-neutral-soft', d === today() && 'text-primary')}>
                      <span className="block">{WEEKDAYS[wd]}</span>
                      <span className="block text-ink">{Number(d.slice(8))}</span>
                    </th>
                  )
                })}
                <th scope="col" className={cx(th, 'min-w-12')}>{t.workDays}</th>
                <th scope="col" className={cx(th, 'min-w-10')}>{t.leave}</th>
                <th scope="col" className={cx(th, 'min-w-10')}>{t.absent}</th>
              </tr>
            </thead>
            <tbody>
              {cal.rows.map((r) => {
                const byDate = new Map(r.days.map((d) => [d.date, d]))
                const workDays = r.days.filter((d) => d.kind === 'work').reduce((a, d) => a + Number(d.days), 0)
                return (
                  <tr key={r.contractor.id} className="border-b border-line last:border-b-0">
                    <th scope="row" className="sticky left-0 z-10 bg-surface px-3 py-2 text-left font-normal">
                      <span className="block font-mono text-[12px] text-ink-muted">{r.contractor.code}</span>
                      <span className="block font-medium">{r.contractor.name}</span>
                    </th>
                    {dates.map((d) => {
                      const e = byDate.get(d)
                      const value = !e ? '' : e.kind === 'work' ? `${e.project?.code ?? ''}${Number(e.days) < 1 ? ` ${t.half}` : ''}` : texts.hr.workKinds[e.kind]!
                      const full = !e ? '' : e.kind === 'work' ? `${e.project?.code ?? ''} ${e.project?.name ?? ''}${Number(e.days) < 1 ? ` ${t.half}` : ''}` : value
                      return (
                        <td key={d} className={cx('p-0.5 text-center',
                          e?.kind === 'work' && 'bg-primary-soft/60', e?.kind === 'leave' && 'bg-warning-soft', e?.kind === 'absent' && 'bg-danger-soft')}>
                          <Link href={`${dayPath}?date=${d}`} title={full || undefined}
                            aria-label={format(t.cell, { name: r.contractor.name, date: formatDate(d), value: full || '–' })}
                            className={cx('block truncate rounded px-1 py-1.5 font-mono text-[11px] hover:outline hover:outline-1 hover:outline-primary',
                              e?.kind === 'leave' && 'font-sans text-warning', e?.kind === 'absent' && 'font-sans text-danger', !e && 'text-ink-muted/40')}>
                            {value || '·'}
                          </Link>
                        </td>
                      )
                    })}
                    <td className="px-2 py-2 text-right font-medium tabular-nums">{workDays || '–'}</td>
                    <td className="px-2 py-2 text-right tabular-nums">{r.days.filter((d) => d.kind === 'leave').length || '–'}</td>
                    <td className="px-2 py-2 text-right tabular-nums">{r.days.filter((d) => d.kind === 'absent').length || '–'}</td>
                  </tr>
                )
              })}
            </tbody>
          </table>
        </div>
      )}
    </div>
  )
}
