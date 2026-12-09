'use client'

import { Download, Trash2, Upload } from 'lucide-react'
import { useRouter } from 'next/navigation'
import { useMemo, useRef, useState, type FormEvent } from 'react'
import { Alert, Button, ReferenceSelect, SelectField, TextField, type RefOption } from '@/components'
import { format, texts } from '@/config'
import { downloadCsv } from '@/features/accounting/csv'
import { formatAmount, toUnits } from '@/features/accounting/money'
import { FormBar, FormSection } from '@/features/forms/FormParts'
import { today } from '@/lib/format'
import { apiRequest, errorMessage } from '@/lib/http'
import { showToast } from '@/lib/toast'
import { cx } from '@/lib/cx'
import { focusFirstInvalid, requiredMessage } from '@/lib/validation'
import { applyCsv, countBody, difference, exportRows, sheetRows, validQty, type SheetRow } from './count'
import type { StockCount } from './types'

const num = 'text-right tabular-nums'
const numField = '[&_input]:text-right [&_input]:tabular-nums'

// ---------------------------------------------------------------- สร้างใบตรวจนับ

/** สร้างใบตรวจนับ: คลัง + วันที่ (+ หมวด) → ระบบดึงสินค้าและยอด ณ วันที่ แล้วเปิดใบเพื่อกรอกยอดนับ */
export function NewCountForm({ apiPath, warehousesApi, categoriesApi, countsPath, listHref }: {
  apiPath: string
  warehousesApi: string
  categoriesApi: string
  countsPath: string
  listHref: string
}) {
  const t = texts.inventory.counts
  const f = t.fields
  const router = useRouter()
  const formRef = useRef<HTMLFormElement>(null)
  const [warehouse, setWarehouse] = useState<RefOption | null>(null)
  const [category, setCategory] = useState<RefOption | null>(null)
  const [v, setV] = useState({ date: today(), description: '', allItems: false })
  const [errors, setErrors] = useState<Record<string, string>>({})
  const [error, setError] = useState<string | null>(null)
  const [busy, setBusy] = useState(false)

  async function submit(e: FormEvent<HTMLFormElement>) {
    e.preventDefault()
    const errs: Record<string, string> = {}
    if (!warehouse) errs.warehouse = requiredMessage(f.warehouse)
    if (!v.date) errs.date = requiredMessage(f.date)
    setErrors(errs)
    if (Object.keys(errs).length) return focusFirstInvalid(formRef.current)
    setBusy(true)
    setError(null)
    try {
      const c = await apiRequest<StockCount>(apiPath, {
        method: 'POST',
        body: { warehouse_id: warehouse!.id, date: v.date, description: v.description.trim(), category_id: category?.id ?? null, all_items: v.allItems },
      })
      showToast(texts.common.toast.created)
      router.push(`${countsPath}/${c.id}`)
      router.refresh()
    } catch (err) {
      setError(errorMessage(err))
      setBusy(false)
    }
  }

  return (
    <form ref={formRef} noValidate onSubmit={submit} className="flex flex-col gap-6">
      {error && <Alert tone="error">{error}</Alert>}
      <FormSection title={t.heading}>
        <ReferenceSelect label={f.warehouse} required source={warehousesApi} params={{ status: 'active' }} value={warehouse} onChange={setWarehouse}
          error={errors.warehouse} texts={texts.reference} />
        <TextField label={f.date} required type="date" value={v.date} error={errors.date} onChange={(e) => setV((s) => ({ ...s, date: e.target.value }))} />
        <ReferenceSelect label={f.category} source={categoriesApi} params={{ status: 'active' }} value={category} onChange={setCategory} texts={texts.reference} />
        <label className="flex cursor-pointer items-center gap-3 self-end pb-2.5">
          <input type="checkbox" checked={v.allItems} onChange={(e) => setV((s) => ({ ...s, allItems: e.target.checked }))} className="size-4 accent-primary" />
          <span className="text-sm font-medium">{f.allItems}</span>
        </label>
        <TextField label={f.description} value={v.description} maxLength={500} className="sm:col-span-2"
          onChange={(e) => setV((s) => ({ ...s, description: e.target.value }))} />
      </FormSection>
      <FormBar>
        <div className="ml-auto flex gap-2">
          <Button type="button" variant="secondary" onClick={() => router.push(listHref)}>
            {texts.common.cancel}
          </Button>
          <Button type="submit" loading={busy} loadingText={texts.common.saving}>
            {t.actions.create}
          </Button>
        </div>
      </FormBar>
    </form>
  )
}

// ---------------------------------------------------------------- กรอกยอดนับ

type Show = 'all' | 'uncounted' | 'differences'

/**
 * ใบนับ (ร่าง): กรอกยอดนับรายสินค้า / นำเข้า CSV / เพิ่มสินค้า → บันทึก (ระบบคำนวณยอดตามระบบใหม่)
 * ยืนยัน = บันทึกแล้ว PATCH confirmed (ออกใบปรับปรุงสต็อกตามส่วนต่าง)
 */
export function CountSheet({ apiPath, itemsApi, listHref, canConfirm, count }: {
  apiPath: string
  itemsApi: string
  listHref: string
  canConfirm: boolean
  count: StockCount
}) {
  const t = texts.inventory.counts
  const tl = t.lines
  const router = useRouter()
  const formRef = useRef<HTMLFormElement>(null)
  const fileRef = useRef<HTMLInputElement>(null)
  const [rows, setRows] = useState<SheetRow[]>(() => sheetRows(count.lines))
  const [description, setDescription] = useState(count.description)
  const [show, setShow] = useState<Show>('all')
  const [dirty, setDirty] = useState(false)
  const [errors, setErrors] = useState<Record<string, string>>({})
  const [error, setError] = useState<string | null>(null)
  const [notice, setNotice] = useState<string | null>(null)
  const [busy, setBusy] = useState<'save' | 'confirm' | 'delete' | null>(null)
  const [adding, setAdding] = useState<RefOption | null>(null)

  const up = (id: string, patch: Partial<SheetRow>) => {
    setRows((rs) => rs.map((r) => (r.item.id === id ? { ...r, ...patch } : r)))
    setDirty(true)
  }
  const counted = rows.filter((r) => r.counted !== '').length
  const diffs = rows.filter((r) => {
    const d = difference(r)
    return d !== null && toUnits(d) !== 0n
  }).length
  const visible = useMemo(
    () =>
      rows.filter((r) => {
        if (show === 'uncounted') return r.counted === ''
        if (show === 'differences') {
          const d = difference(r)
          return d !== null && toUnits(d) !== 0n
        }
        return true
      }),
    [rows, show],
  )

  function addItem(item: RefOption | null) {
    setAdding(null)
    if (!item) return
    if (rows.some((r) => r.item.id === item.id)) {
      setNotice(tl.duplicate)
      return
    }
    setRows((rs) => [...rs, { item: { id: item.id, code: item.code, name: item.name }, uom: '', system: null, counted: '', cost: '', note: '' }])
    setShow('all')
    setDirty(true)
  }

  async function importCsv(file: File) {
    const res = applyCsv(rows, await file.text())
    setRows(res.rows)
    setDirty(res.applied > 0 || dirty)
    const msgs = [format(t.csv.done, { n: res.applied })]
    if (res.unknown.length) msgs.push(format(t.csv.unknown, { codes: res.unknown.slice(0, 10).join(', ') }))
    if (res.invalid.length) msgs.push(format(t.csv.invalid, { rows: res.invalid.slice(0, 10).join(', ') }))
    setNotice(msgs.join(' · '))
  }

  function validate(): boolean {
    const errs: Record<string, string> = {}
    for (const r of rows) {
      if (!validQty(r.counted)) errs[`qty-${r.item.id}`] = tl.qtyInvalid
      if (!validQty(r.cost)) errs[`cost-${r.item.id}`] = tl.costInvalid
    }
    setErrors(errs)
    if (Object.keys(errs).length) {
      setShow('all')
      focusFirstInvalid(formRef.current)
      return false
    }
    return true
  }

  async function run(kind: 'save' | 'confirm') {
    if (!validate()) return
    if (kind === 'confirm' && !window.confirm(t.confirm.confirm)) return
    setBusy(kind)
    setError(null)
    try {
      await apiRequest(apiPath, { method: 'PUT', body: countBody(description, rows) })
      if (kind === 'confirm') await apiRequest(apiPath, { method: 'PATCH', body: { status: 'confirmed' } })
      setDirty(false)
      showToast(kind === 'confirm' ? texts.sales.toast.done : texts.common.toast.saved)
      router.refresh()
    } catch (err) {
      setError(errorMessage(err))
    } finally {
      setBusy(null)
    }
  }

  async function remove() {
    if (!window.confirm(t.confirm.delete)) return
    setBusy('delete')
    try {
      await apiRequest(apiPath, { method: 'DELETE' })
      showToast(texts.common.toast.deleted)
      router.push(listHref)
      router.refresh()
    } catch (err) {
      setError(errorMessage(err))
      setBusy(null)
    }
  }

  const showOptions = (Object.keys(t.show) as Show[]).map((k) => ({ value: k, label: t.show[k] ?? k }))
  return (
    <form ref={formRef} noValidate onSubmit={(e) => (e.preventDefault(), void run('save'))} className="flex flex-col gap-5">
      {error && <Alert tone="error">{error}</Alert>}
      {notice && <Alert tone="info">{notice}</Alert>}
      <div className="flex flex-wrap items-end gap-3">
        <div className="flex gap-6 text-sm">
          <Stat label={t.fields.progress} value={`${counted}/${rows.length}`} />
          <Stat label={t.fields.differences} value={String(diffs)} />
        </div>
        <div className="ml-auto flex flex-wrap items-end gap-2">
          <SelectField label={texts.inventory.reports.fields.show} value={show} options={showOptions} onChange={(e) => setShow(e.target.value as Show)} className="w-40" />
          <Button type="button" variant="secondary" onClick={() => downloadCsv(`${count.count_no || 'stock-count'}_${count.date}.csv`, exportRows(t.csv.header, rows))}>
            <Download aria-hidden />
            {t.csv.export}
          </Button>
          <Button type="button" variant="secondary" onClick={() => fileRef.current?.click()}>
            <Upload aria-hidden />
            {t.csv.import}
          </Button>
          <input ref={fileRef} type="file" accept=".csv,text/csv,text/plain" hidden aria-label={t.csv.import}
            onChange={(e) => {
              const f = e.target.files?.[0]
              e.target.value = ''
              if (f) void importCsv(f)
            }} />
        </div>
      </div>
      <div className="overflow-x-auto rounded-(--radius-panel) border border-line bg-surface shadow-card">
        <table className="w-full min-w-[56rem] text-sm">
          <thead className="border-b border-line bg-subtle text-left text-[13px] text-ink-muted">
            <tr>
              <th className="px-3 py-2.5 font-medium">{tl.item}</th>
              <th className="w-28 px-3 py-2.5 text-right font-medium">{tl.system}</th>
              <th className="w-36 px-2 py-2.5 text-right font-medium">{tl.counted}</th>
              <th className="w-28 px-3 py-2.5 text-right font-medium">{tl.difference}</th>
              <th className="w-36 px-2 py-2.5 text-right font-medium">{tl.unitCost}</th>
              <th className="w-48 px-2 py-2.5 font-medium">{tl.note}</th>
              <th className="w-12 px-2 py-2.5" />
            </tr>
          </thead>
          <tbody>
            {visible.length === 0 && (
              <tr>
                <td colSpan={7} className="px-3 py-8 text-center text-ink-muted">
                  {rows.length === 0 ? tl.empty : texts.inventory.reports.noRows}
                </td>
              </tr>
            )}
            {visible.map((r) => {
              const d = difference(r)
              const du = d === null ? 0n : toUnits(d)
              const label = (field: string) => `${field} ${r.item.code}`
              return (
                <tr key={r.item.id} className="border-b border-line align-top last:border-b-0">
                  <td className="px-3 py-3">
                    <span className="font-mono text-[13px] text-ink-muted">{r.item.code}</span> {r.item.name}
                    {r.uom && <span className="ml-1 text-[12px] text-ink-muted">({r.uom})</span>}
                  </td>
                  <td className={`px-3 py-3 ${num}`}>{r.system === null ? '–' : formatAmount(r.system, { parens: false })}</td>
                  <td className="px-2 py-1.5">
                    <TextField label={label(tl.counted)} hideLabel inputMode="decimal" value={r.counted} error={errors[`qty-${r.item.id}`]} className={numField}
                      onChange={(e) => up(r.item.id, { counted: e.target.value })} />
                  </td>
                  <td className={cx('px-3 py-3 font-medium', num, du < 0n && 'text-danger', du > 0n && 'text-success')}>
                    {d === null ? '' : du > 0n ? `+${formatAmount(d)}` : formatAmount(d, { parens: false })}
                  </td>
                  <td className="px-2 py-1.5">
                    {du > 0n || r.cost ? (
                      <TextField label={label(tl.unitCost)} hideLabel inputMode="decimal" value={r.cost} placeholder={tl.lastCost} error={errors[`cost-${r.item.id}`]}
                        className={numField} onChange={(e) => up(r.item.id, { cost: e.target.value })} />
                    ) : null}
                  </td>
                  <td className="px-2 py-1.5">
                    <TextField label={label(tl.note)} hideLabel value={r.note} maxLength={200} onChange={(e) => up(r.item.id, { note: e.target.value })} />
                  </td>
                  <td className="px-2 py-1.5 text-center">
                    {r.system === null && (
                      <Button type="button" variant="ghost" size="sm" aria-label={format(tl.remove, { code: r.item.code })}
                        onClick={() => {
                          setRows((rs) => rs.filter((x) => x.item.id !== r.item.id))
                          setDirty(true)
                        }}>
                        <Trash2 aria-hidden />
                      </Button>
                    )}
                  </td>
                </tr>
              )
            })}
          </tbody>
        </table>
      </div>
      <div className="grid gap-4 sm:grid-cols-2">
        <ReferenceSelect label={tl.add} source={itemsApi} params={{ status: 'active', type: 'stock' }} value={adding} onChange={addItem} texts={texts.reference} />
        <TextField label={t.fields.description} value={description} maxLength={500}
          onChange={(e) => {
            setDescription(e.target.value)
            setDirty(true)
          }} />
      </div>
      <FormBar>
        <Button type="button" variant="danger" disabled={busy !== null} loading={busy === 'delete'} loadingText={texts.common.deleting} onClick={() => void remove()}>
          <Trash2 aria-hidden />
          {t.actions.delete}
        </Button>
        <div className="ml-auto flex flex-wrap items-center gap-2">
          {dirty && <span className="text-[13px] text-warning">{t.unsaved}</span>}
          <Button type="submit" variant={canConfirm ? 'secondary' : 'primary'} disabled={busy !== null} loading={busy === 'save'} loadingText={texts.common.saving}>
            {t.actions.save}
          </Button>
          {canConfirm && (
            <Button type="button" disabled={busy !== null} loading={busy === 'confirm'} loadingText={texts.common.saving} onClick={() => void run('confirm')}>
              {t.actions.confirm}
            </Button>
          )}
        </div>
      </FormBar>
    </form>
  )
}

function Stat({ label, value }: { label: string; value: string }) {
  return (
    <div>
      <div className="text-[12px] text-ink-muted">{label}</div>
      <div className="text-lg font-semibold tabular-nums">{value}</div>
    </div>
  )
}

// ---------------------------------------------------------------- อ่านอย่างเดียว

/** ใบนับที่ยืนยัน / ยกเลิกแล้ว — ตารางผลนับ */
export function CountResult({ count }: { count: StockCount }) {
  const tl = texts.inventory.counts.lines
  return (
    <div className="overflow-x-auto rounded-(--radius-panel) border border-line bg-surface shadow-card">
      <table className="w-full min-w-[44rem] text-sm">
        <thead className="border-b border-line bg-subtle text-left text-[13px] text-ink-muted">
          <tr>
            <th className="px-3 py-2.5 font-medium">{tl.item}</th>
            <th className="px-3 py-2.5 font-medium">{tl.uom}</th>
            <th className="px-3 py-2.5 text-right font-medium">{tl.system}</th>
            <th className="px-3 py-2.5 text-right font-medium">{tl.counted}</th>
            <th className="px-3 py-2.5 text-right font-medium">{tl.difference}</th>
            <th className="px-3 py-2.5 font-medium">{tl.note}</th>
          </tr>
        </thead>
        <tbody>
          {count.lines.map((l) => {
            const du = toUnits(l.difference)
            return (
              <tr key={l.item.id} className="border-b border-line last:border-b-0">
                <td className="px-3 py-2">
                  <span className="font-mono text-[13px] text-ink-muted">{l.item.code}</span> {l.item.name}
                </td>
                <td className="px-3 py-2 text-ink-muted">{l.uom_code}</td>
                <td className={`px-3 py-2 ${num}`}>{formatAmount(l.system_quantity, { parens: false })}</td>
                <td className={`px-3 py-2 ${num}`}>{l.counted_quantity === null ? '–' : formatAmount(l.counted_quantity, { parens: false })}</td>
                <td className={cx('px-3 py-2 font-medium', num, du < 0n && 'text-danger', du > 0n && 'text-success')}>
                  {l.difference === null ? '' : du > 0n ? `+${formatAmount(l.difference)}` : formatAmount(l.difference, { parens: false })}
                </td>
                <td className="px-3 py-2 text-ink-muted">{l.note}</td>
              </tr>
            )
          })}
        </tbody>
      </table>
    </div>
  )
}
