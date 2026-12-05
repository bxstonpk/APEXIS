'use client'

import { Clock } from 'lucide-react'
import { useRouter } from 'next/navigation'
import { useState } from 'react'
import { Alert, Badge, Button } from '@/components'
import { format, texts } from '@/config'
import { normalizeAmount, toUnits } from '@/features/accounting/money'
import { FormBar } from '@/features/forms/FormParts'
import { cx } from '@/lib/cx'
import { formatDate } from '@/lib/format'
import { apiRequest, errorMessage } from '@/lib/http'
import { showToast } from '@/lib/toast'
import type { Ref, TimeSheet } from './types'

type Row = { employee: Ref; inactive: boolean; leave: Ref | null; check_in: string; check_out: string; late: number; ot: string; mul: string; note: string }

const MULTIPLIERS = ['1', '1.5', '2', '3']
const minutes = (hhmm: string) => (/^\d{2}:\d{2}$/.test(hhmm) ? Number(hhmm.slice(0, 2)) * 60 + Number(hhmm.slice(3)) : -1)
const input = 'h-10 rounded-(--radius-control) border border-line bg-surface px-2 disabled:bg-subtle'

/**
 * ลงเวลาเข้า-ออก + OT ของทุกคนในวันเดียว — สาย = เวลาเข้า - เวลาเข้างานในค่าตั้ง (คำนวณซ้ำที่ backend)
 * บันทึก = PUT /hr-time-sheets แทนที่ทั้งวัน (แถวที่ไม่มีเวลา / OT / หมายเหตุ = ไม่บันทึก); งวดที่อนุมัติแล้ว = อ่านอย่างเดียว
 */
export function TimeSheetForm({ apiPath, sheet, canManage }: { apiPath: string; sheet: TimeSheet; canManage: boolean }) {
  const t = texts.payroll.timeSheets
  const router = useRouter()
  const readOnly = !canManage || sheet.locked
  const start = minutes(sheet.work_start)
  const [rows, setRows] = useState<Row[]>(() =>
    sheet.rows.map((r) => ({
      employee: r.employee,
      inactive: r.status !== 'active',
      leave: r.leave,
      check_in: r.entry?.check_in ?? '',
      check_out: r.entry?.check_out ?? '',
      late: r.entry?.late_minutes ?? 0,
      ot: r.entry && toUnits(r.entry.ot_hours) > 0n ? r.entry.ot_hours : '',
      mul: r.entry?.ot_multiplier ?? '1.5',
      note: r.entry?.note ?? '',
    })),
  )
  const [dirty, setDirty] = useState(false)
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState<string | null>(null)
  const [errors, setErrors] = useState<Record<string, string>>({})

  const update = (id: string, patch: Partial<Row>) => {
    setDirty(true)
    setRows((rs) =>
      rs.map((r) => {
        if (r.employee.id !== id) return r
        const next = { ...r, ...patch }
        const m = minutes(next.check_in)
        next.late = m >= 0 && start >= 0 && m > start ? m - start : 0
        return next
      }),
    )
  }

  const filled = (r: Row) => !!(r.check_in || r.check_out || r.ot || r.note.trim())

  async function save() {
    const errs: Record<string, string> = {}
    for (const r of rows) {
      if (!filled(r)) continue
      const i = minutes(r.check_in)
      const o = minutes(r.check_out)
      if (i >= 0 && o >= 0 && o <= i) errs[r.employee.id] = t.errors.time
      const ot = normalizeAmount(r.ot || '0')
      if (ot === null || toUnits(ot) < 0n || toUnits(ot) > toUnits('24')) errs[r.employee.id] = t.errors.time
    }
    setErrors(errs)
    if (Object.keys(errs).length) return
    setBusy(true)
    setError(null)
    const entries = rows.filter(filled).map((r) => ({
      employee_id: r.employee.id,
      check_in: r.check_in,
      check_out: r.check_out,
      ot_hours: normalizeAmount(r.ot || '0') ?? '0',
      ot_multiplier: r.mul,
      note: r.note.trim(),
    }))
    try {
      await apiRequest(apiPath, { method: 'PUT', body: { date: sheet.date, entries } })
      setDirty(false)
      showToast(texts.common.toast.saved)
      router.refresh()
    } catch (err) {
      setError(errorMessage(err))
    } finally {
      setBusy(false)
    }
  }

  const th = 'px-3 py-2.5 text-left text-[13px] font-medium text-ink-muted'
  const done = rows.filter(filled).length
  return (
    <div className="flex flex-col gap-4">
      <div className="flex flex-wrap items-center gap-2">
        {sheet.locked && <Badge tone="info" dot>{t.locked}</Badge>}
        <Badge>{format(t.workStart, { time: sheet.work_start })}</Badge>
        <p className="text-sm text-ink-muted" aria-live="polite">{format(t.summary, { done, all: rows.length })}</p>
        {!readOnly && rows.length > 0 && (
          <Button variant="secondary" className="ml-auto"
            onClick={() => rows.forEach((r) => !r.check_in && !r.leave && !r.inactive && update(r.employee.id, { check_in: sheet.work_start }))}>
            <Clock aria-hidden />
            {t.fillStart}
          </Button>
        )}
      </div>
      {error && <Alert tone="error">{error}</Alert>}
      <div className="overflow-x-auto rounded-(--radius-panel) border border-line bg-surface shadow-card">
        {rows.length === 0 ? (
          <p className="px-4 py-10 text-center text-sm text-ink-muted">{t.empty}</p>
        ) : (
          <table className="w-full min-w-[56rem] border-collapse text-sm">
            <thead>
              <tr className="border-b border-line bg-subtle">
                <th scope="col" className={th}>{t.employee}</th>
                <th scope="col" className={th}>{t.checkIn}</th>
                <th scope="col" className={th}>{t.checkOut}</th>
                <th scope="col" className={`${th} text-right`}>{t.late}</th>
                <th scope="col" className={th}>{t.otHours}</th>
                <th scope="col" className={th}>{t.otMultiplier}</th>
                <th scope="col" className={th}>{t.note}</th>
              </tr>
            </thead>
            <tbody>
              {rows.map((r) => {
                const name = r.employee.name
                return (
                  <tr key={r.employee.id} className={cx('border-b border-line align-top last:border-b-0', r.leave && 'bg-warning-soft/50')}>
                    <th scope="row" className="px-3 py-2 text-left font-normal">
                      <span className="block font-mono text-[12px] text-ink-muted">{r.employee.code}</span>
                      <span className="block font-medium">{name}</span>
                      {r.leave && <Badge tone="warning">{`${t.leave} ${r.leave.name}`}</Badge>}
                      {r.inactive && <Badge>{t.inactive}</Badge>}
                      {errors[r.employee.id] && <span role="alert" className="block text-[12px] text-danger">{errors[r.employee.id]}</span>}
                    </th>
                    <td className="px-3 py-2">
                      <input type="time" aria-label={`${t.checkIn} ${name}`} value={r.check_in} disabled={readOnly} className={`${input} w-28`}
                        onChange={(e) => update(r.employee.id, { check_in: e.target.value })} />
                    </td>
                    <td className="px-3 py-2">
                      <input type="time" aria-label={`${t.checkOut} ${name}`} value={r.check_out} disabled={readOnly} className={`${input} w-28`}
                        onChange={(e) => update(r.employee.id, { check_out: e.target.value })} />
                    </td>
                    <td className={cx('px-3 py-2 text-right tabular-nums leading-10', r.late > 0 && 'font-medium text-warning')}>{r.late || '–'}</td>
                    <td className="px-3 py-2">
                      <input aria-label={`${t.otHours} ${name}`} inputMode="decimal" value={r.ot} disabled={readOnly} className={`${input} w-20 text-right tabular-nums`}
                        onChange={(e) => update(r.employee.id, { ot: e.target.value })} />
                    </td>
                    <td className="px-3 py-2">
                      <select aria-label={`${t.otMultiplier} ${name}`} value={r.mul} disabled={readOnly} className={`${input} w-20`}
                        onChange={(e) => update(r.employee.id, { mul: e.target.value })}>
                        {MULTIPLIERS.map((m) => (
                          <option key={m} value={m}>{`× ${m}`}</option>
                        ))}
                      </select>
                    </td>
                    <td className="px-3 py-2">
                      <input aria-label={`${t.note} ${name}`} value={r.note} maxLength={200} disabled={readOnly} className={`${input} w-full min-w-40`}
                        onChange={(e) => update(r.employee.id, { note: e.target.value })} />
                    </td>
                  </tr>
                )
              })}
            </tbody>
          </table>
        )}
      </div>
      {!readOnly && rows.length > 0 && (
        <FormBar>
          <span className="text-sm text-ink-muted">{formatDate(sheet.date)}</span>
          <div className="ml-auto flex items-center gap-3">
            {dirty && <span className="text-[13px] text-warning">{t.unsaved}</span>}
            <Button loading={busy} loadingText={texts.common.saving} disabled={!dirty || busy} onClick={() => void save()}>
              {t.save}
            </Button>
          </div>
        </FormBar>
      )}
    </div>
  )
}
