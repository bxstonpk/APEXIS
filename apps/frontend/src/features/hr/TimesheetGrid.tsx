'use client'

import { Eraser, ListChecks, X } from 'lucide-react'
import { useRouter } from 'next/navigation'
import { useMemo, useState } from 'react'
import { Alert, Badge, Button, ReferenceSelect } from '@/components'
import { format, texts } from '@/config'
import { formatAmount, normalizeAmount, toString, toUnits } from '@/features/accounting/money'
import { FormBar } from '@/features/forms/FormParts'
import { cx } from '@/lib/cx'
import { formatDate } from '@/lib/format'
import { apiRequest, errorMessage } from '@/lib/http'
import { showToast } from '@/lib/toast'
import { daysBetween, type Ref, type Timesheet } from './types'

type Cell = { days: '' | '1' | '0.5'; ot: string }
type Row = { contractor: Ref; cells: Record<string, Cell> }

const WEEKDAYS = ['อา', 'จ', 'อ', 'พ', 'พฤ', 'ศ', 'ส']

function rowsFrom(sheet: Timesheet): Row[] {
  const rows = new Map<string, Row>()
  for (const e of sheet.entries) {
    const row = rows.get(e.contractor.id) ?? { contractor: e.contractor, cells: {} }
    row.cells[e.date] = { days: toUnits(e.days) === toUnits('0.5') ? '0.5' : '1', ot: toUnits(e.ot_hours) > 0n ? e.ot_hours : '' }
    rows.set(e.contractor.id, row)
  }
  return [...rows.values()]
}

/**
 * ลงงานรายวันของโครงการ 1 รอบ (ครึ่งเดือน): แถว = ผู้รับเหมา, คอลัมน์ = วัน
 * ช่องวัน: – / 1 / ½ + OT (ชม.); วันที่ลงโครงการอื่นแล้ว = ล็อก (1 คน 1 วัน 1 โครงการ)
 * บันทึก = PUT /hr-timesheets แทนที่ทั้งรอบของโครงการ; รอบที่อนุมัติแล้ว = อ่านอย่างเดียว
 */
export function TimesheetGrid({ apiPath, contractorsApi, sheet, canManage }: { apiPath: string; contractorsApi: string; sheet: Timesheet; canManage: boolean }) {
  const t = texts.hr.timesheets
  const router = useRouter()
  const dates = useMemo(() => daysBetween(sheet.from, sheet.to), [sheet.from, sheet.to])
  const locked = sheet.locked[0]
  const readOnly = !canManage || !!locked
  const [rows, setRows] = useState<Row[]>(() => rowsFrom(sheet))
  const [elsewhere, setElsewhere] = useState(sheet.elsewhere)
  const [dirty, setDirty] = useState(false)
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState<string | null>(null)

  const busyAt = useMemo(() => {
    const m = new Map<string, Ref>()
    for (const e of elsewhere) m.set(`${e.contractor.id}|${e.date}`, e.project)
    return m
  }, [elsewhere])

  const setCell = (cid: string, date: string, patch: Partial<Cell>) => {
    setDirty(true)
    setRows((rs) =>
      rs.map((r) => {
        if (r.contractor.id !== cid) return r
        const cell = { days: '' as Cell['days'], ot: '', ...r.cells[date], ...patch }
        if (!cell.days) cell.ot = ''
        return { ...r, cells: { ...r.cells, [date]: cell } }
      }),
    )
  }

  const fillRow = (cid: string, days: Cell['days']) => {
    setDirty(true)
    setRows((rs) =>
      rs.map((r) =>
        r.contractor.id !== cid
          ? r
          : {
              ...r,
              cells: Object.fromEntries(dates.filter((d) => !busyAt.has(`${cid}|${d}`)).map((d) => [d, days ? { days, ot: r.cells[d]?.ot ?? '' } : { days: '', ot: '' }])),
            },
      ),
    )
  }

  async function addContractor(c: Ref | null) {
    if (!c || rows.some((r) => r.contractor.id === c.id)) return
    setRows((rs) => [...rs, { contractor: c, cells: {} }])
    // วันที่คนนี้ลงโครงการอื่นในรอบ
    try {
      const q = new URLSearchParams({ project_site_id: sheet.project.id, from: sheet.from, to: sheet.to, contractor_ids: c.id })
      const res = await apiRequest<Timesheet>(`${apiPath}?${q.toString()}`)
      setElsewhere((es) => [...es.filter((e) => e.contractor.id !== c.id), ...res.elsewhere.filter((e) => e.contractor.id === c.id)])
    } catch (err) {
      setError(errorMessage(err))
    }
  }

  async function save() {
    setBusy(true)
    setError(null)
    const entries = rows.flatMap((r) =>
      dates
        .filter((d) => r.cells[d]?.days)
        .map((d) => ({ contractor_id: r.contractor.id, date: d, days: r.cells[d]!.days, ot_hours: normalizeAmount(r.cells[d]!.ot || '0') ?? '0' })),
    )
    try {
      const res = await apiRequest<Timesheet>(apiPath, { method: 'PUT', body: { project_site_id: sheet.project.id, from: sheet.from, to: sheet.to, entries } })
      setElsewhere(res.elsewhere)
      setDirty(false)
      showToast(texts.common.toast.saved)
      router.refresh()
    } catch (err) {
      setError(errorMessage(err))
    } finally {
      setBusy(false)
    }
  }

  const totalDays = (r: Row) => toString(dates.reduce((a, d) => a + toUnits(r.cells[d]?.days || '0'), 0n))
  const totalOt = (r: Row) => toString(dates.reduce((a, d) => a + toUnits(normalizeAmount(r.cells[d]?.ot || '0') ?? '0'), 0n))
  const th = 'px-1 py-2 text-center text-[12px] font-medium text-ink-muted'

  return (
    <div className="flex flex-col gap-4">
      {locked && (
        <div>
          <Badge tone="info" dot>
            {format(t.locked, { no: locked.document_no })}
          </Badge>
        </div>
      )}
      {error && <Alert tone="error">{error}</Alert>}
      <div className="overflow-x-auto rounded-(--radius-panel) border border-line bg-surface shadow-card">
        {rows.length === 0 ? (
          <p className="px-4 py-10 text-center text-sm text-ink-muted">{t.empty}</p>
        ) : (
          <table className="w-full border-collapse text-sm">
            <thead>
              <tr className="border-b border-line bg-subtle">
                <th scope="col" className="sticky left-0 z-10 min-w-48 bg-subtle px-3 py-2 text-left text-[13px] font-medium text-ink-muted">
                  {t.contractor}
                </th>
                {dates.map((d) => {
                  const wd = new Date(`${d}T00:00:00Z`).getUTCDay()
                  return (
                    <th key={d} scope="col" className={cx(th, 'min-w-14', wd === 0 && 'bg-neutral-soft')}>
                      <span className="block">{WEEKDAYS[wd]}</span>
                      <span className="block text-ink">{Number(d.slice(8))}</span>
                    </th>
                  )
                })}
                <th scope="col" className={cx(th, 'min-w-14')}>{t.totalDays}</th>
                <th scope="col" className={cx(th, 'min-w-14')}>{t.totalOt}</th>
              </tr>
            </thead>
            <tbody>
              {rows.map((r) => (
                <tr key={r.contractor.id} className="border-b border-line align-top last:border-b-0">
                  <th scope="row" className="sticky left-0 z-10 bg-surface px-3 py-2 text-left font-normal">
                    <span className="block font-mono text-[12px] text-ink-muted">{r.contractor.code}</span>
                    <span className="block font-medium">{r.contractor.name}</span>
                    {!readOnly && (
                      <span className="mt-1 flex gap-1">
                        <Button size="sm" variant="ghost" aria-label={`${t.fillRow} ${r.contractor.name}`} title={t.fillRow} onClick={() => fillRow(r.contractor.id, '1')}>
                          <ListChecks aria-hidden />
                        </Button>
                        <Button size="sm" variant="ghost" aria-label={`${t.clearRow} ${r.contractor.name}`} title={t.clearRow} onClick={() => fillRow(r.contractor.id, '')}>
                          <Eraser aria-hidden />
                        </Button>
                        {totalDays(r) === '0' && (
                          <Button size="sm" variant="ghost" aria-label={format(t.removeRow, { name: r.contractor.name })} title={format(t.removeRow, { name: r.contractor.name })}
                            onClick={() => setRows((rs) => rs.filter((x) => x.contractor.id !== r.contractor.id))}>
                            <X aria-hidden />
                          </Button>
                        )}
                      </span>
                    )}
                  </th>
                  {dates.map((d) => {
                    const other = busyAt.get(`${r.contractor.id}|${d}`)
                    const cell = r.cells[d]
                    const label = { name: r.contractor.name, date: formatDate(d) }
                    if (other) {
                      return (
                        <td key={d} className="bg-neutral-soft px-1 py-2 text-center">
                          <span className="block truncate font-mono text-[11px] text-ink-muted" title={format(t.elsewhere, { project: `${other.code} ${other.name}` })}>
                            {other.code}
                          </span>
                          <span className="sr-only">{format(t.elsewhere, { project: other.name })}</span>
                        </td>
                      )
                    }
                    return (
                      <td key={d} className={cx('px-1 py-1.5', cell?.days && 'bg-primary-soft/40')}>
                        <select
                          aria-label={format(t.dayLabel, label)}
                          value={cell?.days ?? ''}
                          disabled={readOnly}
                          onChange={(e) => setCell(r.contractor.id, d, { days: e.target.value as Cell['days'] })}
                          className="h-8 w-full cursor-pointer rounded-(--radius-control) border border-line bg-surface text-center text-sm tabular-nums disabled:cursor-default disabled:opacity-70"
                        >
                          <option value="">{t.none}</option>
                          <option value="1">{t.full}</option>
                          <option value="0.5">{t.half}</option>
                        </select>
                        {cell?.days && (
                          <input
                            aria-label={format(t.otLabel, label)}
                            placeholder={t.ot}
                            inputMode="decimal"
                            value={cell.ot}
                            disabled={readOnly}
                            onChange={(e) => setCell(r.contractor.id, d, { ot: e.target.value })}
                            className="mt-1 h-7 w-full rounded-(--radius-control) border border-line bg-surface px-1 text-right text-[12px] tabular-nums"
                          />
                        )}
                      </td>
                    )
                  })}
                  <td className="px-2 py-2 text-right font-medium tabular-nums">{formatAmount(totalDays(r), { dashZero: true })}</td>
                  <td className="px-2 py-2 text-right tabular-nums">{formatAmount(totalOt(r), { dashZero: true })}</td>
                </tr>
              ))}
            </tbody>
          </table>
        )}
      </div>
      {!readOnly && (
        <FormBar>
          <ReferenceSelect label={t.addContractor} source={contractorsApi} params={{ status: 'active' }} value={null} onChange={(c) => void addContractor(c)}
            texts={texts.reference} className="w-full sm:w-80" />
          <div className="ml-auto flex items-center gap-3">
            {dirty && <span className="text-[13px] text-warning">{t.unsaved}</span>}
            <Button loading={busy} loadingText={texts.common.saving} disabled={!dirty} onClick={() => void save()}>
              {t.save}
            </Button>
          </div>
        </FormBar>
      )}
    </div>
  )
}
