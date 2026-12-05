'use client'

import { Copy, Eraser, UsersRound } from 'lucide-react'
import { useRouter } from 'next/navigation'
import { useState } from 'react'
import { Alert, Badge, Button, SelectField } from '@/components'
import { format, texts } from '@/config'
import { normalizeAmount, toUnits } from '@/features/accounting/money'
import { FormBar } from '@/features/forms/FormParts'
import { cx } from '@/lib/cx'
import { formatDate } from '@/lib/format'
import { apiRequest, errorMessage } from '@/lib/http'
import { showToast } from '@/lib/toast'
import { shiftDay, type DaySheet, type Ref, type WorkKind } from './types'
import { PickField } from '@/features/forms/PickField'

type Row = { contractor: Ref; inactive: boolean; kind: '' | WorkKind; project: string; days: '1' | '0.5'; ot: string; note: string }

function rowsFrom(sheet: DaySheet): Row[] {
  return sheet.rows.map((r) => ({
    contractor: r.contractor,
    inactive: r.status !== 'active',
    kind: r.entry?.kind ?? '',
    project: r.entry?.project?.id ?? '',
    days: r.entry && toUnits(r.entry.days) === toUnits('0.5') ? '0.5' : '1',
    ot: r.entry && toUnits(r.entry.ot_hours) > 0n ? r.entry.ot_hours : '',
    note: r.entry?.note ?? '',
  }))
}

const KINDS: ('' | WorkKind)[] = ['work', 'leave', 'absent', '']

/**
 * ลงงานรายวัน: ทุกคนในวันเดียว — ทำงานที่โครงการ (1 / ½ วัน + OT) / ลา / ขาด / ยังไม่ลง
 * บันทึก = PUT /hr-day-sheets แทนที่ทั้งวัน; รอบที่อนุมัติใบสรุปค่าแรงแล้ว = อ่านอย่างเดียว
 */
export function DaySheetForm({ apiPath, sheet, projects, canManage }: { apiPath: string; sheet: DaySheet; projects: Ref[]; canManage: boolean }) {
  const t = texts.hr.timesheets
  const router = useRouter()
  const readOnly = !canManage || !!sheet.locked
  const [rows, setRows] = useState<Row[]>(() => rowsFrom(sheet))
  const [bulk, setBulk] = useState('')
  const [dirty, setDirty] = useState(false)
  const [busy, setBusy] = useState<'save' | 'copy' | null>(null)
  const [error, setError] = useState<string | null>(null)
  const [errors, setErrors] = useState<Record<string, string>>({})

  // โครงการที่ปิดไปแล้วแต่ยังมีในรายการเดิม — แสดงให้เลือกค้างไว้ได้
  const options = [...projects]
  for (const r of sheet.rows) {
    const p = r.entry?.project
    if (p && !options.some((o) => o.id === p.id)) options.push(p)
  }
  const projectOptions = [{ value: '', label: t.pickProject }, ...options.map((p) => ({ value: p.id, label: `${p.code} ${p.name}` }))]

  const update = (id: string, patch: Partial<Row>) => {
    setDirty(true)
    setRows((rs) => rs.map((r) => (r.contractor.id === id ? { ...r, ...patch } : r)))
  }

  function applyBulk() {
    if (!bulk) return
    setDirty(true)
    setRows((rs) => rs.map((r) => (r.kind || r.inactive ? r : { ...r, kind: 'work', project: bulk, days: '1' })))
  }

  async function copyPrevious() {
    setBusy('copy')
    setError(null)
    try {
      const prev = await apiRequest<DaySheet>(`${apiPath}?date=${shiftDay(sheet.date, -1)}`)
      const byId = new Map(rowsFrom(prev).map((r) => [r.contractor.id, r]))
      setRows((rs) => rs.map((r) => {
        const p = byId.get(r.contractor.id)
        return p && p.kind ? { ...r, kind: p.kind, project: p.project, days: p.days, ot: '', note: '' } : r
      }))
      setDirty(true)
    } catch (err) {
      setError(errorMessage(err))
    } finally {
      setBusy(null)
    }
  }

  async function save() {
    const errs: Record<string, string> = {}
    for (const r of rows) if (r.kind === 'work' && !r.project) errs[r.contractor.id] = texts.hr.timesheets.errors.project
    setErrors(errs)
    if (Object.keys(errs).length) return
    setBusy('save')
    setError(null)
    const entries = rows
      .filter((r) => r.kind)
      .map((r) =>
        r.kind === 'work'
          ? { contractor_id: r.contractor.id, kind: 'work', project_site_id: r.project, days: r.days, ot_hours: normalizeAmount(r.ot || '0') ?? '0', note: r.note.trim() }
          : { contractor_id: r.contractor.id, kind: r.kind, note: r.note.trim() },
      )
    try {
      await apiRequest<DaySheet>(apiPath, { method: 'PUT', body: { date: sheet.date, entries } })
      setDirty(false)
      showToast(texts.common.toast.saved)
      router.refresh()
    } catch (err) {
      setError(errorMessage(err))
    } finally {
      setBusy(null)
    }
  }

  const count = (k: '' | WorkKind) => rows.filter((r) => r.kind === k).length
  const th = 'px-3 py-2.5 text-left text-[13px] font-medium text-ink-muted'

  return (
    <div className="flex flex-col gap-4">
      <div className="flex flex-wrap items-center gap-2">
        {sheet.locked && (
          <Badge tone="info" dot>
            {format(t.locked, { no: sheet.locked.document_no })}
          </Badge>
        )}
        <p className="text-sm text-ink-muted" aria-live="polite">
          {format(t.summary, { work: count('work'), leave: count('leave'), absent: count('absent'), none: count('') })}
        </p>
      </div>
      {error && <Alert tone="error">{error}</Alert>}
      {!readOnly && rows.length > 0 && (
        <div className="flex flex-wrap items-end gap-2 rounded-(--radius-panel) border border-line bg-surface p-4 shadow-card">
          <PickField label={t.bulkProject} value={bulk} options={projectOptions} onChange={(v) => setBulk(v)} className="w-full sm:w-80" />
          <Button variant="secondary" disabled={!bulk} onClick={applyBulk}>
            <UsersRound aria-hidden />
            {t.applyBulk}
          </Button>
          <div className="ml-auto flex flex-wrap gap-2">
            <Button variant="secondary" loading={busy === 'copy'} disabled={busy !== null} onClick={() => void copyPrevious()}>
              <Copy aria-hidden />
              {t.copyPrev}
            </Button>
            <Button variant="ghost" disabled={busy !== null}
              onClick={() => {
                setDirty(true)
                setRows((rs) => rs.map((r) => ({ ...r, kind: '', project: '', days: '1', ot: '', note: '' })))
              }}>
              <Eraser aria-hidden />
              {t.clearAll}
            </Button>
          </div>
        </div>
      )}
      <div className="overflow-x-auto rounded-(--radius-panel) border border-line bg-surface shadow-card">
        {rows.length === 0 ? (
          <p className="px-4 py-10 text-center text-sm text-ink-muted">{t.empty}</p>
        ) : (
          <table className="w-full min-w-[56rem] border-collapse text-sm">
            <thead>
              <tr className="border-b border-line bg-subtle">
                <th scope="col" className={th}>{t.contractor}</th>
                <th scope="col" className={th}>{t.kind}</th>
                <th scope="col" className={th}>{t.project}</th>
                <th scope="col" className={th}>{t.days}</th>
                <th scope="col" className={th}>{t.ot}</th>
                <th scope="col" className={th}>{t.note}</th>
              </tr>
            </thead>
            <tbody>
              {rows.map((r) => {
                const name = r.contractor.name
                const work = r.kind === 'work'
                return (
                  <tr key={r.contractor.id} className={cx('border-b border-line align-top last:border-b-0', work && 'bg-primary-soft/30', r.kind === 'leave' && 'bg-warning-soft/50')}>
                    <th scope="row" className="px-3 py-2 text-left font-normal">
                      <span className="block font-mono text-[12px] text-ink-muted">{r.contractor.code}</span>
                      <span className="block font-medium">{name}</span>
                      {r.inactive && <Badge>{t.inactive}</Badge>}
                    </th>
                    <td className="px-3 py-2">
                      <fieldset disabled={readOnly} className="flex flex-wrap gap-1">
                        <legend className="sr-only">{`${t.kind} ${name}`}</legend>
                        {KINDS.map((k) => (
                          <label key={k || 'none'}
                            className={cx(
                              'cursor-pointer rounded-(--radius-control) border px-2.5 py-1.5 text-[13px] transition-colors has-[:focus-visible]:ring-2 has-[:focus-visible]:ring-primary',
                              r.kind === k ? 'border-primary bg-primary-soft font-medium text-primary' : 'border-line hover:bg-subtle',
                              readOnly && 'cursor-default',
                            )}>
                            <input type="radio" className="sr-only" name={`kind-${r.contractor.id}`} checked={r.kind === k}
                              onChange={() => update(r.contractor.id, { kind: k, ...(k === 'work' && !r.project && bulk ? { project: bulk } : {}) })} />
                            {k ? texts.hr.workKinds[k] : t.notSet}
                          </label>
                        ))}
                      </fieldset>
                    </td>
                    <td className="px-3 py-2">
                      {work && (
                        <PickField label={`${t.project} ${name}`} hideLabel value={r.project} options={projectOptions} disabled={readOnly}
                          error={errors[r.contractor.id]} onChange={(v) => update(r.contractor.id, { project: v })} className="min-w-56" />
                      )}
                    </td>
                    <td className="px-3 py-2">
                      {work && (
                        <SelectField label={`${t.days} ${name}`} hideLabel value={r.days} disabled={readOnly}
                          options={[{ value: '1', label: t.full }, { value: '0.5', label: t.half }]}
                          onChange={(e) => update(r.contractor.id, { days: e.target.value as Row['days'] })} className="w-24" />
                      )}
                    </td>
                    <td className="px-3 py-2">
                      {work && (
                        <input aria-label={`${t.ot} ${name}`} inputMode="decimal" value={r.ot} disabled={readOnly}
                          onChange={(e) => update(r.contractor.id, { ot: e.target.value })}
                          className="h-10 w-20 rounded-(--radius-control) border border-line bg-surface px-2 text-right tabular-nums" />
                      )}
                    </td>
                    <td className="px-3 py-2">
                      {r.kind && (
                        <input aria-label={`${t.note} ${name}`} value={r.note} maxLength={200} disabled={readOnly}
                          onChange={(e) => update(r.contractor.id, { note: e.target.value })}
                          className="h-10 w-full min-w-40 rounded-(--radius-control) border border-line bg-surface px-2" />
                      )}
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
            <Button loading={busy === 'save'} loadingText={texts.common.saving} disabled={!dirty || busy !== null} onClick={() => void save()}>
              {t.save}
            </Button>
          </div>
        </FormBar>
      )}
    </div>
  )
}
