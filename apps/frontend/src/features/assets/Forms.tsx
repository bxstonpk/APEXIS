'use client'

import { useEffect, useRef, useState, type FormEvent } from 'react'
import { Button, ReferenceSelect, SelectField, TextField, type RefOption } from '@/components'
import { format, texts } from '@/config'
import { formatAmount, normalizeAmount, toUnits } from '@/features/accounting/money'
import { FormActions, FormBar, FormNotices, FormSection, StatusSelect } from '@/features/forms/FormParts'
import { PickField } from '@/features/forms/PickField'
import { orNull, useResourceForm } from '@/features/forms/useResourceForm'
import { formatDate, today } from '@/lib/format'
import { apiRequest, errorMessage } from '@/lib/http'
import { showToast } from '@/lib/toast'
import { focusFirstInvalid, normalizeCode, requiredMessage } from '@/lib/validation'
import { positive, sourceDefaults, type Asset, type Category, type Ref, type Settings, type SourceLine } from './types'

const numField = '[&_input]:text-right [&_input]:tabular-nums'
const MAX_LIFE = 1200

/** จำนวนเดือน 1 – 1200 */
function validLife(raw: string): boolean {
  const n = Number(raw)
  return /^\d+$/.test(raw) && n >= 1 && n <= MAX_LIFE
}

// ---------------------------------------------------------------- หมวดทรัพย์สิน

/** หมวดทรัพย์สิน — body ตรงกับ POST / PUT /fixed-asset-categories */
export function CategoryForm({ apiPath, accountsApi, listHref, canManage, item }: {
  apiPath: string
  accountsApi: string
  listHref: string
  canManage: boolean
  item?: Category
}) {
  const t = texts.assets.categories
  const f = t.fields
  const readOnly = !canManage
  const formRef = useRef<HTMLFormElement>(null)
  const form = useResourceForm({ apiPath, id: item?.id, listHref })
  const [v, setV] = useState({
    code: item?.code ?? '',
    name: item?.name ?? '',
    depreciable: item?.depreciable ?? true,
    life: item?.useful_life_months ? String(item.useful_life_months) : '60',
    status: item?.status ?? 'active',
  })
  const [cost, setCost] = useState<RefOption | null>(item?.cost_account ?? null)
  const [accum, setAccum] = useState<RefOption | null>(item?.accumulated_account ?? null)
  const [expense, setExpense] = useState<RefOption | null>(item?.expense_account ?? null)
  const [errors, setErrors] = useState<Record<string, string>>({})

  function submit(e: FormEvent<HTMLFormElement>) {
    e.preventDefault()
    if (readOnly) return
    const errs: Record<string, string> = {}
    if (!v.code) errs.code = requiredMessage(f.code)
    if (!v.name.trim()) errs.name = requiredMessage(f.name)
    if (!cost) errs.cost = t.errors.costAccountRequired
    if (v.depreciable) {
      if (!accum) errs.accum = t.errors.accountRequired
      if (!expense) errs.expense = t.errors.accountRequired
      if (!validLife(v.life)) errs.life = t.errors.lifeInvalid
    }
    setErrors(errs)
    if (Object.keys(errs).length) return focusFirstInvalid(formRef.current)
    void form.save({
      code: v.code,
      name: v.name.trim(),
      cost_account_id: cost!.id,
      depreciable: v.depreciable,
      accumulated_account_id: v.depreciable ? accum!.id : null,
      expense_account_id: v.depreciable ? expense!.id : null,
      useful_life_months: v.depreciable ? Number(v.life) : 0,
      status: v.status,
    })
  }

  const account = (type: string) => ({ postable: 'true', status: 'active', type })
  return (
    <form ref={formRef} noValidate onSubmit={submit} className="flex flex-col gap-6">
      <FormNotices formError={form.formError} readOnly={readOnly} />
      <FormSection title={t.sections.general}>
        <TextField label={f.code} required value={v.code} maxLength={20} disabled={readOnly || !!item} error={errors.code}
          onChange={(e) => setV((s) => ({ ...s, code: normalizeCode(e.target.value) }))} />
        <TextField label={f.name} required value={v.name} maxLength={200} disabled={readOnly} error={errors.name}
          onChange={(e) => setV((s) => ({ ...s, name: e.target.value }))} />
        <ReferenceSelect label={f.costAccount} required source={accountsApi} params={account('asset')} value={cost} onChange={setCost}
          disabled={readOnly} error={errors.cost} texts={texts.reference} />
        {item && <StatusSelect value={v.status} disabled={readOnly} onChange={(status) => setV((s) => ({ ...s, status: status as Category['status'] }))} />}
      </FormSection>
      <FormSection title={t.sections.depreciation}>
        <label className="flex cursor-pointer items-center gap-3 sm:col-span-2">
          <input type="checkbox" checked={v.depreciable} disabled={readOnly} onChange={(e) => setV((s) => ({ ...s, depreciable: e.target.checked }))}
            className="size-4 accent-primary" />
          <span className="text-sm font-medium">{f.depreciable}</span>
        </label>
        {v.depreciable && (
          <>
            <ReferenceSelect label={f.accumAccount} required source={accountsApi} params={account('asset')} value={accum} onChange={setAccum}
              disabled={readOnly} error={errors.accum} texts={texts.reference} />
            <ReferenceSelect label={f.expenseAccount} required source={accountsApi} params={account('expense')} value={expense} onChange={setExpense}
              disabled={readOnly} error={errors.expense} texts={texts.reference} />
            <TextField label={f.life} required inputMode="numeric" value={v.life} disabled={readOnly} error={errors.life} className={numField}
              onChange={(e) => setV((s) => ({ ...s, life: e.target.value.trim() }))} />
          </>
        )}
      </FormSection>
      <FormActions listHref={listHref} canManage={canManage} canDelete={false} busy={form.busy} />
    </form>
  )
}

// ---------------------------------------------------------------- ตั้งค่า

/** ค่าตั้งการลงบัญชี — PUT /fixed-asset-settings */
export function SettingsForm({ apiPath, journalsApi, accountsApi, canManage, settings }: {
  apiPath: string
  journalsApi: string
  accountsApi: string
  canManage: boolean
  settings: Settings
}) {
  const t = texts.assets.settings
  const readOnly = !canManage
  const [journal, setJournal] = useState<RefOption | null>(settings.journal)
  const [disposal, setDisposal] = useState<RefOption | null>(settings.disposal_account)
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState<string | null>(null)

  async function submit(e: FormEvent<HTMLFormElement>) {
    e.preventDefault()
    if (readOnly) return
    setBusy(true)
    setError(null)
    try {
      await apiRequest(apiPath, { method: 'PUT', body: { journal_id: orNull(journal?.id), disposal_account_id: orNull(disposal?.id) } })
      showToast(texts.common.toast.saved)
    } catch (err) {
      setError(errorMessage(err))
    } finally {
      setBusy(false)
    }
  }

  return (
    <form noValidate onSubmit={submit} className="flex flex-col gap-6">
      <FormNotices formError={error} readOnly={readOnly} />
      <FormSection title={t.sections.posting}>
        <ReferenceSelect label={t.fields.journal} source={journalsApi} params={{ status: 'active' }} value={journal} onChange={setJournal}
          disabled={readOnly} texts={texts.reference} />
        <ReferenceSelect label={t.fields.disposalAccount} source={accountsApi} params={{ postable: 'true', status: 'active' }} value={disposal}
          onChange={setDisposal} disabled={readOnly} texts={texts.reference} />
      </FormSection>
      {canManage && (
        <FormBar>
          <div className="ml-auto">
            <Button type="submit" loading={busy} loadingText={texts.common.saving}>
              {texts.common.save}
            </Button>
          </div>
        </FormBar>
      )}
    </form>
  )
}

// ---------------------------------------------------------------- ทะเบียนทรัพย์สิน

const lineKey = (l: { entry_id: string; line_no: number }) => `${l.entry_id}:${l.line_no}`

/** ป้ายของรายการซื้อ: เลขที่รายการบัญชี #บรรทัด · วันที่ · ผู้ขาย เอกสาร (หรือคำอธิบาย) · คงเหลือ */
export function sourceLabel(l: SourceLine): string {
  const what = l.document ? `${l.document.supplier.name} ${l.document.document_no}` : l.description || l.reference
  return [`${l.entry_no} #${l.line_no}`, formatDate(l.date), what, format(texts.assets.assets.sourcePick.remaining, { amount: formatAmount(l.remaining) })]
    .filter(Boolean)
    .join(' · ')
}

/**
 * ขึ้นทะเบียน / แก้ไขทรัพย์สิน — body ตรงกับ POST / PUT /fixed-assets
 * ที่มา: รายการซื้อที่ลงบัญชีแล้ว (เดบิตบัญชีราคาทุนของหมวด) หรือยอดยกมา
 * แผนก / สถานที่ เปลี่ยนผ่านการโอนย้ายหลังขึ้นทะเบียน; มีค่าเสื่อมที่ลงบัญชีแล้ว = แก้ข้อมูลที่มีผลต่อค่าเสื่อมไม่ได้
 */
export function AssetForm({ apiPath, sourcesApi, departmentsApi, listHref, categories, canManage, asset, initialSource }: {
  apiPath: string
  sourcesApi: string
  departmentsApi: string
  listHref: string
  /** หมวดที่ใช้งาน (สร้าง) / ทุกหมวด (แก้ไข) */
  categories: Category[]
  canManage: boolean
  asset?: Asset
  /** มาจากหน้ารอขึ้นทะเบียน: เลือกหมวด + รายการซื้อให้ (เติมชื่อ / ราคาทุน / วันที่ / แผนก เมื่อโหลดรายการแล้ว) */
  initialSource?: { categoryId: string; entryId: string; lineNo: number }
}) {
  const t = texts.assets.assets
  const f = t.fields
  const readOnly = !canManage
  const locked = readOnly || !!asset?.has_depreciation
  const formRef = useRef<HTMLFormElement>(null)
  const form = useResourceForm({ apiPath, id: asset?.id, listHref })
  const [v, setV] = useState({
    source: asset?.source.kind ?? 'ledger',
    category: asset?.category.id ?? (categories.some((c) => c.id === initialSource?.categoryId) ? initialSource!.categoryId : ''),
    line: asset?.source.entry_id ? `${asset.source.entry_id}:${asset.source.line_no}` : '',
    openingAsOf: asset?.source.opening_as_of ?? '',
    openingAccumulated: asset && asset.source.kind === 'opening' ? asset.source.opening_accumulated : '0',
    name: asset?.name ?? '',
    acquiredOn: asset?.acquired_on ?? today(),
    inServiceOn: asset?.in_service_on ?? '',
    cost: asset?.cost ?? '',
    salvage: asset?.salvage_value ?? '0',
    life: asset?.useful_life_months
      ? String(asset.useful_life_months)
      : (() => {
          const c = categories.find((x) => x.id === initialSource?.categoryId)
          return c?.depreciable ? String(c.useful_life_months) : ''
        })(),
    location: asset?.location ?? '',
    note: asset?.note ?? '',
  })
  const [department, setDepartment] = useState<RefOption | null>(asset?.department ?? null)
  const [lines, setLines] = useState<SourceLine[] | null>(null)
  const [linesError, setLinesError] = useState<string | null>(null)
  const [pending, setPending] = useState(initialSource ? `${initialSource.entryId}:${initialSource.lineNo}` : '')
  const [errors, setErrors] = useState<Record<string, string>>({})
  const set = (k: keyof typeof v) => (e: { target: { value: string } }) => setV((s) => ({ ...s, [k]: e.target.value }))
  const category = categories.find((c) => c.id === v.category) ?? null
  const depreciable = category?.depreciable ?? asset?.depreciable ?? true
  const ledger = v.source === 'ledger'

  // รายการซื้อของหมวดที่เลือก (สร้างใหม่เท่านั้น — แก้ไขแสดงที่มาเดิม)
  useEffect(() => {
    if (asset || !ledger || !v.category) return
    const ctrl = new AbortController()
    setLines(null)
    setLinesError(null)
    apiRequest<SourceLine[]>(`${sourcesApi}?category_id=${encodeURIComponent(v.category)}`, { signal: ctrl.signal }).then(
      (r) => setLines(r),
      (err: unknown) => {
        if (!ctrl.signal.aborted) setLinesError(errorMessage(err))
      },
    )
    return () => ctrl.abort()
  }, [asset, ledger, v.category, sourcesApi])

  function pickCategory(id: string) {
    const c = categories.find((x) => x.id === id)
    setV((s) => ({ ...s, category: id, line: '', life: c?.depreciable ? String(c.useful_life_months) : s.life }))
  }

  function pickLine(key: string, from: SourceLine[] | null = lines) {
    const l = from?.find((x) => lineKey(x) === key)
    const d = l && sourceDefaults(l)
    setV((s) => ({
      ...s,
      line: key,
      ...(l && d ? { cost: d.cost, acquiredOn: l.date, name: s.name || d.name } : {}),
    }))
    if (l?.department) setDepartment(l.department)
  }

  // รายการที่เลือกมาจากหน้ารอขึ้นทะเบียน: เลือกให้เมื่อรายการของหมวดโหลดเสร็จ (ครั้งเดียว)
  useEffect(() => {
    if (!pending || !lines) return
    setPending('')
    if (lines.some((x) => lineKey(x) === pending)) pickLine(pending, lines)
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [lines, pending])

  function submit(e: FormEvent<HTMLFormElement>) {
    e.preventDefault()
    if (readOnly) return
    const errs: Record<string, string> = {}
    if (!v.category) errs.category = t.errors.categoryRequired
    if (!asset && ledger && !v.line) errs.line = t.errors.sourceRequired
    if (!asset && !ledger && !v.openingAsOf) errs.openingAsOf = t.errors.dateRequired
    if (!v.name.trim()) errs.name = requiredMessage(f.name)
    if (!v.acquiredOn) errs.acquiredOn = t.errors.dateRequired
    if (v.inServiceOn && v.acquiredOn && v.inServiceOn < v.acquiredOn) errs.inServiceOn = t.errors.inServiceBefore
    if (!positive(v.cost)) errs.cost = t.errors.amountInvalid
    const salvage = normalizeAmount(v.salvage || '0')
    const cost = normalizeAmount(v.cost)
    if (depreciable) {
      if (salvage === null || toUnits(salvage) < 0n || (cost && toUnits(salvage) >= toUnits(cost))) errs.salvage = t.errors.salvageInvalid
      if (!validLife(v.life)) errs.life = t.errors.lifeInvalid
    }
    const opening = normalizeAmount(v.openingAccumulated || '0')
    if (!ledger && (opening === null || toUnits(opening) < 0n)) errs.openingAccumulated = t.errors.openingInvalid
    setErrors(errs)
    if (Object.keys(errs).length) return focusFirstInvalid(formRef.current)
    const [entryId, lineNo] = v.line ? v.line.split(':') : ['', '0']
    void form.save({
      source: v.source,
      entry_id: ledger ? entryId : '',
      line_no: ledger ? Number(lineNo) : 0,
      opening_as_of: ledger ? '' : v.openingAsOf,
      opening_accumulated: ledger || !depreciable ? null : opening,
      name: v.name.trim(),
      category_id: v.category,
      acquired_on: v.acquiredOn,
      in_service_on: v.inServiceOn,
      cost,
      salvage_value: depreciable ? salvage : '0',
      useful_life_months: depreciable ? Number(v.life) : 0,
      department_id: orNull(department?.id),
      location: v.location.trim(),
      note: v.note.trim(),
    })
  }

  const categoryOptions = [{ value: '', label: texts.common.none }, ...categories.map((c) => ({ value: c.id, label: c.name, code: c.code }))]
  return (
    <form ref={formRef} noValidate onSubmit={submit} className="flex flex-col gap-6">
      <FormNotices formError={form.formError} readOnly={readOnly} />
      <FormSection title={t.sections.source}>
        <SelectField label={f.source} value={v.source} disabled={readOnly || !!asset}
          options={Object.entries(texts.assets.sourceKinds).map(([value, label]) => ({ value, label }))}
          onChange={(e) => setV((s) => ({ ...s, source: e.target.value as 'ledger' | 'opening', line: '' }))} />
        <PickField label={f.category} required value={v.category} disabled={locked} error={errors.category} options={categoryOptions} onChange={pickCategory} />
        {ledger && !asset && (
          <SourcePicker
            value={v.line}
            lines={lines}
            loadError={linesError}
            hasCategory={!!v.category}
            disabled={readOnly}
            error={errors.line}
            onChange={pickLine}
          />
        )}
        {!ledger && (
          <>
            <TextField label={f.openingAsOf} required type="date" value={v.openingAsOf} disabled={readOnly || !!asset} error={errors.openingAsOf}
              onChange={set('openingAsOf')} />
            {depreciable && (
              <TextField label={f.openingAccumulated} inputMode="decimal" value={v.openingAccumulated} disabled={readOnly || !!asset}
                error={errors.openingAccumulated} className={numField} onChange={set('openingAccumulated')} />
            )}
          </>
        )}
      </FormSection>
      <FormSection title={t.sections.general}>
        <TextField label={f.name} required value={v.name} maxLength={200} disabled={readOnly} error={errors.name} className="sm:col-span-2" onChange={set('name')} />
        <TextField label={f.acquiredOn} required type="date" value={v.acquiredOn} disabled={locked} error={errors.acquiredOn} onChange={set('acquiredOn')} />
        <TextField label={f.inServiceOn} type="date" value={v.inServiceOn} disabled={locked} error={errors.inServiceOn} onChange={set('inServiceOn')} />
        <TextField label={f.cost} required inputMode="decimal" value={v.cost} disabled={locked} error={errors.cost} className={numField} onChange={set('cost')} />
        <TextField label={f.note} value={v.note} maxLength={500} disabled={readOnly} onChange={set('note')} />
      </FormSection>
      {depreciable && (
        <FormSection title={t.sections.depreciation}>
          <TextField label={f.salvage} inputMode="decimal" value={v.salvage} disabled={locked} error={errors.salvage} className={numField} onChange={set('salvage')} />
          <TextField label={f.life} required inputMode="numeric" value={v.life} disabled={locked} error={errors.life} className={numField}
            onChange={(e) => setV((s) => ({ ...s, life: e.target.value.trim() }))} />
        </FormSection>
      )}
      {!asset && (
        <FormSection title={t.sections.location}>
          <ReferenceSelect label={f.department} source={departmentsApi} params={{ status: 'active' }} value={department} onChange={setDepartment}
            disabled={readOnly} texts={texts.reference} />
          <TextField label={f.location} value={v.location} maxLength={200} disabled={readOnly} onChange={set('location')} />
        </FormSection>
      )}
      <FormActions listHref={listHref} canManage={canManage} canDelete={false} busy={form.busy} />
    </form>
  )
}

/** เลือกรายการซื้อของหมวด — ยังไม่เลือกหมวด / กำลังโหลด / ไม่มีรายการ แสดงในช่องเดียวกัน */
function SourcePicker({ value, lines, loadError, hasCategory, disabled, error, onChange }: {
  value: string
  lines: SourceLine[] | null
  loadError: string | null
  hasCategory: boolean
  disabled: boolean
  error?: string
  onChange: (key: string) => void
}) {
  const t = texts.assets.assets
  const sp = t.sourcePick
  const placeholder = !hasCategory ? sp.pickCategory : loadError ? loadError : lines === null ? sp.loading : lines.length === 0 ? sp.none : sp.pick
  const options = [{ value: '', label: placeholder }, ...(lines ?? []).map((l) => ({ value: lineKey(l), label: sourceLabel(l) }))]
  return (
    <SelectField
      label={t.fields.sourceLine}
      required
      value={value}
      disabled={disabled || !hasCategory || !lines?.length}
      error={error ?? (loadError || undefined)}
      options={options}
      className="sm:col-span-2"
      onChange={(e) => onChange(e.target.value)}
    />
  )
}

// ---------------------------------------------------------------- โอนย้าย / จำหน่าย

/** ฟอร์มย่อยของหน้าทรัพย์สิน: POST {apiPath}/{action} แล้ว refresh */
function useAction(apiPath: string, onDone: () => void) {
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState<string | null>(null)
  async function post(action: string, body: unknown) {
    setBusy(true)
    setError(null)
    try {
      await apiRequest(`${apiPath}/${action}`, { method: 'POST', body })
      showToast(texts.common.toast.saved)
      onDone()
    } catch (err) {
      setError(errorMessage(err))
    } finally {
      setBusy(false)
    }
  }
  return { busy, error, post }
}

export function TransferForm({ apiPath, departmentsApi, current, onClose, onDone }: {
  apiPath: string
  departmentsApi: string
  current: { department: Ref | null; location: string }
  onClose: () => void
  onDone: () => void
}) {
  const t = texts.assets.assets
  const formRef = useRef<HTMLFormElement>(null)
  const action = useAction(apiPath, onDone)
  const [date, setDate] = useState(today())
  const [department, setDepartment] = useState<RefOption | null>(current.department)
  const [location, setLocation] = useState(current.location)
  const [note, setNote] = useState('')
  const [errors, setErrors] = useState<Record<string, string>>({})

  function submit(e: FormEvent<HTMLFormElement>) {
    e.preventDefault()
    const errs: Record<string, string> = {}
    if (!date) errs.date = t.errors.dateRequired
    setErrors(errs)
    if (Object.keys(errs).length) return focusFirstInvalid(formRef.current)
    void action.post('transfer', { date, department_id: orNull(department?.id), location: location.trim(), note: note.trim() })
  }

  return (
    <form ref={formRef} noValidate onSubmit={submit} className="flex flex-col gap-4">
      <FormNotices formError={action.error} readOnly={false} />
      <FormSection title={t.transfer.title}>
        <TextField label={t.transfer.date} required type="date" value={date} error={errors.date} onChange={(e) => setDate(e.target.value)} />
        <ReferenceSelect label={t.fields.department} source={departmentsApi} params={{ status: 'active' }} value={department} onChange={setDepartment}
          texts={texts.reference} />
        <TextField label={t.fields.location} value={location} maxLength={200} onChange={(e) => setLocation(e.target.value)} />
        <TextField label={t.fields.note} value={note} maxLength={500} onChange={(e) => setNote(e.target.value)} />
      </FormSection>
      <SubFormBar busy={action.busy} submit={t.actions.submitTransfer} onClose={onClose} />
    </form>
  )
}

export function DisposeForm({ apiPath, assetNo, onClose, onDone }: { apiPath: string; assetNo: string; onClose: () => void; onDone: () => void }) {
  const t = texts.assets.assets
  const d = t.disposal
  const formRef = useRef<HTMLFormElement>(null)
  const action = useAction(apiPath, onDone)
  const [v, setV] = useState({ kind: 'sale', date: today(), reference: '', note: '' })
  const [errors, setErrors] = useState<Record<string, string>>({})
  const set = (k: keyof typeof v) => (e: { target: { value: string } }) => setV((s) => ({ ...s, [k]: e.target.value }))

  function submit(e: FormEvent<HTMLFormElement>) {
    e.preventDefault()
    const errs: Record<string, string> = {}
    if (!v.date) errs.date = t.errors.dateRequired
    setErrors(errs)
    if (Object.keys(errs).length) return focusFirstInvalid(formRef.current)
    if (!window.confirm(format(t.confirm.dispose, { no: assetNo }))) return
    void action.post('dispose', { kind: v.kind, date: v.date, reference: v.reference.trim(), note: v.note.trim() })
  }

  return (
    <form ref={formRef} noValidate onSubmit={submit} className="flex flex-col gap-4">
      <FormNotices formError={action.error} readOnly={false} />
      <FormSection title={d.title}>
        <SelectField label={d.kind} value={v.kind} options={Object.entries(texts.assets.disposalKinds).map(([value, label]) => ({ value, label }))}
          onChange={set('kind')} />
        <TextField label={d.date} required type="date" value={v.date} error={errors.date} onChange={set('date')} />
        <TextField label={d.reference} value={v.reference} maxLength={100} onChange={set('reference')} />
        <TextField label={d.note} value={v.note} maxLength={500} onChange={set('note')} />
      </FormSection>
      <SubFormBar busy={action.busy} submit={t.actions.submitDispose} danger onClose={onClose} />
    </form>
  )
}

function SubFormBar({ busy, submit, danger, onClose }: { busy: boolean; submit: string; danger?: boolean; onClose: () => void }) {
  return (
    <div className="flex justify-end gap-2">
      <Button variant="secondary" disabled={busy} onClick={onClose}>
        {texts.assets.assets.actions.close}
      </Button>
      <Button type="submit" variant={danger ? 'danger' : 'primary'} loading={busy} loadingText={texts.assets.working}>
        {submit}
      </Button>
    </div>
  )
}
