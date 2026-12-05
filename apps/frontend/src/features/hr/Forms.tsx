'use client'

import { Pencil, Plus, Trash2 } from 'lucide-react'
import { useRouter } from 'next/navigation'
import { useRef, useState, type FormEvent } from 'react'
import { Alert, Button, ReferenceSelect, SelectField, TextField } from '@/components'
import { format, texts } from '@/config'
import { formatAmount, normalizeAmount, toString, toUnits } from '@/features/accounting/money'
import { FormActions, FormBar, FormNotices, FormSection, StatusSelect } from '@/features/forms/FormParts'
import { orNull, useResourceForm } from '@/features/forms/useResourceForm'
import { formatDate, today } from '@/lib/format'
import { apiRequest, errorMessage } from '@/lib/http'
import { showToast } from '@/lib/toast'
import { focusFirstInvalid, normalizeCode, requiredMessage } from '@/lib/validation'
import { recentPeriods, type AdjustmentType, type Contractor, type Job, type Rate, type Ref, type Slip } from './types'
import { PickField } from '@/features/forms/PickField'

const numField = '[&_input]:text-right [&_input]:tabular-nums'

/** เลขผู้เสียภาษี: ตัดขีด / ช่องว่าง — ว่างได้, ไม่ว่าง = 13 หลัก */
const cleanTaxId = (v: string) => v.replace(/[\s-]/g, '')

// ---------------------------------------------------------------- ผู้รับเหมา

/** ผู้รับเหมา — body ตรงกับ POST / PUT /hr-contractors */
export function ContractorForm({ apiPath, listHref, canManage, item }: { apiPath: string; listHref: string; canManage: boolean; item?: Contractor }) {
  const t = texts.hr.contractors
  const f = t.fields
  const readOnly = !canManage
  const formRef = useRef<HTMLFormElement>(null)
  const form = useResourceForm({ apiPath, id: item?.id, listHref })
  const [v, setV] = useState({
    code: item?.code ?? '',
    name: item?.name ?? '',
    tax_type: item?.tax_type ?? 'individual',
    tax_id: item?.tax_id ?? '',
    branch_no: item?.branch_no || '00000',
    address: item?.address ?? '',
    phone: item?.phone ?? '',
    bank_name: item?.bank.bank_name ?? '',
    account_no: item?.bank.account_no ?? '',
    account_name: item?.bank.account_name ?? '',
    wht_rate: item?.wht_rate ?? '3',
    note: item?.note ?? '',
    status: item?.status ?? 'active',
  })
  const [errors, setErrors] = useState<Record<string, string>>({})
  const set = (k: keyof typeof v) => (e: { target: { value: string } }) => setV((s) => ({ ...s, [k]: e.target.value }))

  function submit(e: FormEvent<HTMLFormElement>) {
    e.preventDefault()
    if (readOnly) return
    const errs: Record<string, string> = {}
    if (!v.code) errs.code = requiredMessage(f.code)
    if (!v.name.trim()) errs.name = requiredMessage(f.name)
    const taxId = cleanTaxId(v.tax_id)
    if (taxId && !/^\d{13}$/.test(taxId)) errs.tax_id = t.errors.taxId
    const rate = normalizeAmount(v.wht_rate || '0')
    if (rate === null || toUnits(rate) < 0n || toUnits(rate) > toUnits('100')) errs.wht_rate = t.errors.whtRate
    setErrors(errs)
    if (Object.keys(errs).length) return focusFirstInvalid(formRef.current)
    void form.save({
      code: v.code,
      name: v.name.trim(),
      tax_type: v.tax_type,
      tax_id: taxId,
      branch_no: v.tax_type === 'juristic' ? v.branch_no : '',
      address: v.address.trim(),
      phone: v.phone.trim(),
      bank: { bank_name: v.bank_name.trim(), account_no: v.account_no.trim(), account_name: v.account_name.trim() },
      wht_rate: rate,
      note: v.note.trim(),
      status: v.status,
    })
  }

  return (
    <form ref={formRef} noValidate onSubmit={submit} className="flex flex-col gap-6">
      <FormNotices formError={form.formError} readOnly={readOnly} />
      <FormSection title={t.sections.general}>
        <TextField label={f.code} required value={v.code} maxLength={20} disabled={readOnly || !!item} error={errors.code}
          onChange={(e) => setV((s) => ({ ...s, code: normalizeCode(e.target.value) }))} />
        <TextField label={f.name} required value={v.name} maxLength={200} disabled={readOnly} error={errors.name} onChange={set('name')} />
        <TextField label={f.phone} value={v.phone} maxLength={50} type="tel" disabled={readOnly} onChange={set('phone')} />
        {item && <StatusSelect value={v.status} disabled={readOnly} onChange={(status) => setV((s) => ({ ...s, status: status as Contractor['status'] }))} />}
        <TextField label={f.address} value={v.address} maxLength={500} disabled={readOnly} className="sm:col-span-2" onChange={set('address')} />
        <TextField label={f.note} value={v.note} maxLength={500} disabled={readOnly} className="sm:col-span-2" onChange={set('note')} />
      </FormSection>
      <FormSection title={t.sections.tax}>
        <SelectField label={f.taxType} value={v.tax_type} disabled={readOnly}
          options={Object.entries(texts.hr.taxTypes).map(([value, label]) => ({ value, label }))}
          onChange={(e) => setV((s) => ({ ...s, tax_type: e.target.value as Contractor['tax_type'] }))} />
        <TextField label={f.taxId} value={v.tax_id} maxLength={17} inputMode="numeric" disabled={readOnly} error={errors.tax_id} onChange={set('tax_id')} />
        {v.tax_type === 'juristic' && (
          <TextField label={f.branchNo} value={v.branch_no} maxLength={5} inputMode="numeric" disabled={readOnly} onChange={set('branch_no')} />
        )}
        <TextField label={f.whtRate} value={v.wht_rate} inputMode="decimal" disabled={readOnly} error={errors.wht_rate} className={numField} onChange={set('wht_rate')} />
      </FormSection>
      <FormSection title={t.sections.bank}>
        <TextField label={f.bankName} value={v.bank_name} maxLength={100} disabled={readOnly} onChange={set('bank_name')} />
        <TextField label={f.accountNo} value={v.account_no} maxLength={50} disabled={readOnly} onChange={set('account_no')} />
        <TextField label={f.accountName} value={v.account_name} maxLength={200} disabled={readOnly} className="sm:col-span-2" onChange={set('account_name')} />
      </FormSection>
      <FormActions listHref={listHref} canManage={canManage} canDelete={false} busy={form.busy} />
    </form>
  )
}

// ---------------------------------------------------------------- อัตราค่าจ้าง

type RateDraft = { id: string | null; project: Ref | null; effective_from: string; daily_rate: string; ot_hourly_rate: string; note: string }

const newRate = (): RateDraft => ({ id: null, project: null, effective_from: today(), daily_rate: '', ot_hourly_rate: '', note: '' })

/** อัตราค่าจ้างของผู้รับเหมา — เพิ่ม / แก้ / ลบทีละแถว (API ตอบรายการอัตราทั้งหมดกลับมา) */
export function RatesEditor({ apiPath, projectsApi, canManage, initial }: { apiPath: string; projectsApi: string; canManage: boolean; initial: Rate[] }) {
  const t = texts.hr.rates
  const [rates, setRates] = useState(initial)
  const [draft, setDraft] = useState<RateDraft | null>(null)
  const [errors, setErrors] = useState<Record<string, string>>({})
  const [error, setError] = useState<string | null>(null)
  const [busy, setBusy] = useState(false)

  async function run(request: () => Promise<Rate[] | undefined>) {
    setBusy(true)
    setError(null)
    try {
      const rows = await request()
      if (rows) setRates(rows)
      setDraft(null)
      showToast(texts.common.toast.saved)
    } catch (err) {
      setError(errorMessage(err))
    } finally {
      setBusy(false)
    }
  }

  function save(e: FormEvent<HTMLFormElement>) {
    e.preventDefault()
    if (!draft) return
    const errs: Record<string, string> = {}
    const daily = normalizeAmount(draft.daily_rate)
    if (!draft.effective_from) errs.date = t.errors.date
    if (!daily || toUnits(daily) <= 0n) errs.daily = t.errors.daily
    setErrors(errs)
    if (Object.keys(errs).length) return
    const body = {
      project_site_id: draft.project?.id ?? null,
      effective_from: draft.effective_from,
      daily_rate: daily,
      ot_hourly_rate: normalizeAmount(draft.ot_hourly_rate || '0'),
      note: draft.note.trim(),
    }
    void run(() =>
      draft.id ? apiRequest<Rate[]>(`${apiPath}/${draft.id}`, { method: 'PUT', body }) : apiRequest<Rate[]>(apiPath, { method: 'POST', body }),
    )
  }

  function remove(r: Rate) {
    if (!window.confirm(format(t.deleteConfirm, { date: formatDate(r.effective_from) }))) return
    void run(async () => {
      await apiRequest(`${apiPath}/${r.id}`, { method: 'DELETE' })
      return rates.filter((x) => x.id !== r.id)
    })
  }

  const th = 'px-3 py-2.5 text-left text-[13px] font-medium text-ink-muted'
  return (
    <section aria-labelledby="rates-heading" className="flex flex-col gap-3">
      <div className="flex items-center justify-between gap-3">
        <h2 id="rates-heading" className="text-[15px] font-semibold">
          {texts.hr.contractors.sections.rates}
        </h2>
        {canManage && !draft && (
          <Button variant="secondary" onClick={() => setDraft(newRate())}>
            <Plus aria-hidden />
            {t.add}
          </Button>
        )}
      </div>
      {error && <Alert tone="error">{error}</Alert>}
      {draft && (
        <form noValidate onSubmit={save} className="grid gap-3 rounded-(--radius-panel) border border-line bg-surface p-4 shadow-card sm:grid-cols-2 lg:grid-cols-5">
          <ReferenceSelect label={t.project} source={projectsApi} value={draft.project} onChange={(p) => setDraft((d) => d && { ...d, project: p })}
            texts={{ ...texts.reference, placeholder: t.general }} className="lg:col-span-2" />
          <TextField label={t.effectiveFrom} type="date" required value={draft.effective_from} error={errors.date}
            onChange={(e) => setDraft((d) => d && { ...d, effective_from: e.target.value })} />
          <TextField label={t.daily} required inputMode="decimal" value={draft.daily_rate} error={errors.daily} className={numField}
            onChange={(e) => setDraft((d) => d && { ...d, daily_rate: e.target.value })} />
          <TextField label={t.ot} inputMode="decimal" value={draft.ot_hourly_rate} className={numField}
            onChange={(e) => setDraft((d) => d && { ...d, ot_hourly_rate: e.target.value })} />
          <TextField label={t.note} value={draft.note} maxLength={300} className="sm:col-span-2 lg:col-span-3"
            onChange={(e) => setDraft((d) => d && { ...d, note: e.target.value })} />
          <div className="flex items-end justify-end gap-2 sm:col-span-2">
            <Button variant="secondary" disabled={busy} onClick={() => setDraft(null)}>
              {texts.common.cancel}
            </Button>
            <Button type="submit" loading={busy} loadingText={texts.common.saving}>
              {texts.common.save}
            </Button>
          </div>
        </form>
      )}
      <div className="overflow-x-auto rounded-(--radius-panel) border border-line bg-surface shadow-card">
        {rates.length === 0 ? (
          <p className="px-4 py-8 text-center text-sm text-ink-muted">{t.empty}</p>
        ) : (
          <table className="w-full min-w-[40rem] border-collapse text-sm">
            <thead>
              <tr className="border-b border-line bg-subtle">
                <th scope="col" className={th}>{t.effectiveFrom}</th>
                <th scope="col" className={th}>{t.project}</th>
                <th scope="col" className={`${th} text-right`}>{t.daily}</th>
                <th scope="col" className={`${th} text-right`}>{t.ot}</th>
                <th scope="col" className={th}>{t.note}</th>
                {canManage && <th scope="col" className="w-24" />}
              </tr>
            </thead>
            <tbody>
              {rates.map((r) => (
                <tr key={r.id} className="border-b border-line last:border-b-0">
                  <td className="px-3 py-2 whitespace-nowrap">{formatDate(r.effective_from)}</td>
                  <td className="px-3 py-2">{r.project ? `${r.project.code} ${r.project.name}` : t.general}</td>
                  <td className="px-3 py-2 text-right tabular-nums">{formatAmount(r.daily_rate)}</td>
                  <td className="px-3 py-2 text-right tabular-nums">{formatAmount(r.ot_hourly_rate, { dashZero: true })}</td>
                  <td className="px-3 py-2 text-ink-muted">{r.note}</td>
                  {canManage && (
                    <td className="px-2 py-1 text-right whitespace-nowrap">
                      <Button size="sm" variant="ghost" aria-label={format(t.edit, { date: formatDate(r.effective_from) })} disabled={busy}
                        onClick={() => setDraft({ id: r.id, project: r.project, effective_from: r.effective_from, daily_rate: r.daily_rate, ot_hourly_rate: r.ot_hourly_rate, note: r.note })}>
                        <Pencil aria-hidden />
                      </Button>
                      <Button size="sm" variant="ghost" aria-label={format(t.delete, { date: formatDate(r.effective_from) })} disabled={busy} onClick={() => remove(r)}>
                        <Trash2 aria-hidden />
                      </Button>
                    </td>
                  )}
                </tr>
              ))}
            </tbody>
          </table>
        )}
      </div>
    </section>
  )
}

// ---------------------------------------------------------------- งานเหมา

/** งานเหมา — จำนวน × ราคาต่อหน่วย (backend ปัดตามทศนิยมบริษัท) */
export function JobForm({ apiPath, listHref, contractorsApi, projectsApi, canManage, item }: {
  apiPath: string
  listHref: string
  contractorsApi: string
  projectsApi: string
  canManage: boolean
  item?: Job
}) {
  const t = texts.hr.jobs
  const f = t.fields
  const readOnly = !canManage || !!item?.locked
  const formRef = useRef<HTMLFormElement>(null)
  const form = useResourceForm({ apiPath, id: item?.id, listHref })
  const [contractor, setContractor] = useState<Ref | null>(item?.contractor ?? null)
  const [project, setProject] = useState<Ref | null>(item?.project ?? null)
  const [v, setV] = useState({
    date: item?.date ?? today(),
    description: item?.description ?? '',
    quantity: item?.quantity ?? '1',
    unit: item?.unit ?? '',
    unit_price: item?.unit_price ?? '',
  })
  const [errors, setErrors] = useState<Record<string, string>>({})
  const set = (k: keyof typeof v) => (e: { target: { value: string } }) => setV((s) => ({ ...s, [k]: e.target.value }))
  const qty = normalizeAmount(v.quantity)
  const price = normalizeAmount(v.unit_price)
  const amount = qty && price ? (toUnits(qty) * toUnits(price)) / 1_000_000n : 0n

  function submit(e: FormEvent<HTMLFormElement>) {
    e.preventDefault()
    if (readOnly) return
    const errs: Record<string, string> = {}
    if (!contractor) errs.contractor = t.errors.contractor
    if (!project) errs.project = t.errors.project
    if (!v.date) errs.date = requiredMessage(f.date)
    if (!v.description.trim()) errs.description = requiredMessage(f.description)
    if (!qty || toUnits(qty) <= 0n) errs.quantity = t.errors.quantity
    if (!price || toUnits(price) <= 0n) errs.unit_price = t.errors.unitPrice
    setErrors(errs)
    if (Object.keys(errs).length) return focusFirstInvalid(formRef.current)
    void form.save({
      contractor_id: contractor!.id,
      project_site_id: project!.id,
      date: v.date,
      description: v.description.trim(),
      quantity: qty,
      unit: v.unit.trim(),
      unit_price: price,
    })
  }

  return (
    <form ref={formRef} noValidate onSubmit={submit} className="flex flex-col gap-6">
      <FormNotices formError={form.formError} readOnly={readOnly} />
      <FormSection title={t.sections.general}>
        <ReferenceSelect label={f.contractor} required source={contractorsApi} params={{ status: 'active' }} value={contractor} onChange={setContractor}
          error={errors.contractor} disabled={readOnly} texts={texts.reference} />
        <ReferenceSelect label={f.project} required source={projectsApi} params={{ status: 'active' }} value={project} onChange={setProject}
          error={errors.project} disabled={readOnly} texts={texts.reference} />
        <TextField label={f.date} type="date" required value={v.date} error={errors.date} disabled={readOnly} onChange={set('date')} />
        <TextField label={f.description} required value={v.description} maxLength={300} error={errors.description} disabled={readOnly} onChange={set('description')} />
        <TextField label={f.quantity} required inputMode="decimal" value={v.quantity} error={errors.quantity} disabled={readOnly} className={numField} onChange={set('quantity')} />
        <TextField label={f.unit} value={v.unit} maxLength={30} disabled={readOnly} onChange={set('unit')} />
        <TextField label={f.unitPrice} required inputMode="decimal" value={v.unit_price} error={errors.unit_price} disabled={readOnly} className={numField} onChange={set('unit_price')} />
        <div className="flex flex-col justify-end">
          <span className="text-[13px] text-ink-muted">{f.amount}</span>
          <span className="text-lg font-semibold tabular-nums" aria-live="polite">{formatAmount(toString(amount))}</span>
        </div>
      </FormSection>
      <FormActions listHref={listHref} canManage={!readOnly} canDelete={!!item} busy={form.busy} onDelete={() => void form.remove(t.deleteConfirm)} />
    </form>
  )
}

// ---------------------------------------------------------------- ประเภทเงินบวก / หัก

export function AdjustmentTypeForm({ apiPath, listHref, accountsApi, canManage, item }: {
  apiPath: string
  listHref: string
  accountsApi: string
  canManage: boolean
  item?: AdjustmentType
}) {
  const t = texts.hr.adjustmentTypes
  const f = t.fields
  const readOnly = !canManage
  const formRef = useRef<HTMLFormElement>(null)
  const form = useResourceForm({ apiPath, id: item?.id, listHref })
  const [v, setV] = useState({ code: item?.code ?? '', name: item?.name ?? '', kind: item?.kind ?? 'deduction', status: item?.status ?? 'active' })
  const [account, setAccount] = useState<Ref | null>(item?.account ?? null)
  const [errors, setErrors] = useState<Record<string, string>>({})

  function submit(e: FormEvent<HTMLFormElement>) {
    e.preventDefault()
    if (readOnly) return
    const errs: Record<string, string> = {}
    if (!v.code) errs.code = requiredMessage(f.code)
    if (!v.name.trim()) errs.name = requiredMessage(f.name)
    if (!account) errs.account = t.errors.account
    setErrors(errs)
    if (Object.keys(errs).length) return focusFirstInvalid(formRef.current)
    void form.save({ code: v.code, name: v.name.trim(), kind: v.kind, account_id: account!.id, status: v.status })
  }

  return (
    <form ref={formRef} noValidate onSubmit={submit} className="flex flex-col gap-6">
      <FormNotices formError={form.formError} readOnly={readOnly} />
      <FormSection title={t.sections.general}>
        <TextField label={f.code} required value={v.code} maxLength={20} disabled={readOnly} error={errors.code}
          onChange={(e) => setV((s) => ({ ...s, code: normalizeCode(e.target.value) }))} />
        <TextField label={f.name} required value={v.name} maxLength={100} disabled={readOnly} error={errors.name} onChange={(e) => setV((s) => ({ ...s, name: e.target.value }))} />
        <SelectField label={f.kind} value={v.kind} disabled={readOnly}
          options={Object.entries(texts.hr.adjustmentKinds).map(([value, label]) => ({ value, label }))}
          onChange={(e) => setV((s) => ({ ...s, kind: e.target.value as AdjustmentType['kind'] }))} />
        <ReferenceSelect label={f.account} required source={accountsApi} params={{ postable: 'true', status: 'active' }} value={account} onChange={setAccount}
          error={errors.account} disabled={readOnly} texts={texts.reference} />
        {item && <StatusSelect value={v.status} disabled={readOnly} onChange={(status) => setV((s) => ({ ...s, status: status as AdjustmentType['status'] }))} />}
      </FormSection>
      <FormActions listHref={listHref} canManage={canManage} canDelete={!!item} busy={form.busy}
        onDelete={() => void form.remove(format(t.deleteConfirm, { code: item?.code ?? '' }))} />
    </form>
  )
}

// ---------------------------------------------------------------- ค่าตั้ง

export type HrSettingsRefs = { journal: Ref | null; labor_account: Ref | null; payable_account: Ref | null; advance_account: Ref | null }

export function HrSettingsForm({ apiPath, journalsApi, accountsApi, canManage, refs }: {
  apiPath: string
  journalsApi: string
  accountsApi: string
  canManage: boolean
  refs: HrSettingsRefs
}) {
  const t = texts.hr.settings
  const f = t.fields
  const readOnly = !canManage
  const [v, setV] = useState(refs)
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState<string | null>(null)

  async function submit(e: FormEvent<HTMLFormElement>) {
    e.preventDefault()
    if (readOnly) return
    setBusy(true)
    setError(null)
    try {
      await apiRequest(apiPath, {
        method: 'PUT',
        body: { journal_id: orNull(v.journal?.id), labor_account_id: orNull(v.labor_account?.id), payable_account_id: orNull(v.payable_account?.id),
          advance_account_id: orNull(v.advance_account?.id),
        },
      })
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
        <ReferenceSelect label={f.journal} source={journalsApi} params={{ status: 'active' }} value={v.journal} disabled={readOnly}
          onChange={(r) => setV((s) => ({ ...s, journal: r }))} texts={texts.reference} />
        <ReferenceSelect label={f.labor} source={accountsApi} params={{ postable: 'true', status: 'active', type: 'expense' }} value={v.labor_account} disabled={readOnly}
          onChange={(r) => setV((s) => ({ ...s, labor_account: r }))} texts={texts.reference} />
        <ReferenceSelect label={f.payable} source={accountsApi} params={{ postable: 'true', status: 'active', type: 'liability' }} value={v.payable_account} disabled={readOnly}
          onChange={(r) => setV((s) => ({ ...s, payable_account: r }))} texts={texts.reference} />
        <ReferenceSelect label={f.advance} source={accountsApi} params={{ postable: 'true', status: 'active', type: 'asset' }} value={v.advance_account} disabled={readOnly}
          onChange={(r) => setV((s) => ({ ...s, advance_account: r }))} texts={texts.reference} />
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

// ---------------------------------------------------------------- ใบสรุปค่าแรง

/** สร้างใบสรุปค่าแรง: เลือกรอบ (6 รอบล่าสุด) + คำอธิบาย -> ไปหน้าใบ */
export function PayRunCreateForm({ apiPath, docsPath, listHref }: { apiPath: string; docsPath: string; listHref: string }) {
  const t = texts.hr.payRuns
  const router = useRouter()
  const periods = recentPeriods(today(), 6)
  const [start, setStart] = useState(periods[0]!.start)
  const [description, setDescription] = useState('')
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState<string | null>(null)

  async function submit(e: FormEvent<HTMLFormElement>) {
    e.preventDefault()
    setBusy(true)
    setError(null)
    try {
      const saved = await apiRequest<{ id: string }>(apiPath, { method: 'POST', body: { period_start: start, description: description.trim() } })
      showToast(texts.common.toast.created)
      router.push(`${docsPath}/${saved.id}`)
      router.refresh()
    } catch (err) {
      setError(errorMessage(err))
      setBusy(false)
    }
  }

  return (
    <form noValidate onSubmit={submit} className="flex flex-col gap-6">
      <FormNotices formError={error} readOnly={false} />
      <FormSection title={t.fields.period}>
        <SelectField label={t.fields.periodStart} required value={start}
          options={periods.map((p) => ({ value: p.start, label: format(t.periodLabel, { start: formatDate(p.start), end: formatDate(p.end) }) }))}
          onChange={(e) => setStart(e.target.value)} />
        <TextField label={t.fields.description} value={description} maxLength={500} onChange={(e) => setDescription(e.target.value)} />
      </FormSection>
      <FormActions listHref={listHref} canManage canDelete={false} busy={busy ? 'save' : null} />
    </form>
  )
}

type AdjLine = { key: number; contractor: string; type: string; amount: string; note: string }
let adjKey = 1

/** เงินบวก / หักของร่าง — ผู้รับเหมาเลือกจากคนที่มีงานในรอบ; บันทึกแทนที่ทั้งชุด (PUT /hr-pay-runs/{id}) */
export function AdjustmentsEditor({ apiPath, description, slips, types, initial }: {
  apiPath: string
  description: string
  slips: Slip[]
  types: AdjustmentType[]
  initial: { contractor: string; type: string; amount: string; note: string }[]
}) {
  const t = texts.hr.payRuns.adjustments
  const router = useRouter()
  const [lines, setLines] = useState<AdjLine[]>(initial.map((l) => ({ ...l, key: adjKey++ })))
  const [errors, setErrors] = useState<Record<string, string>>({})
  const [error, setError] = useState<string | null>(null)
  const [busy, setBusy] = useState(false)
  const [dirty, setDirty] = useState(false)
  const update = (key: number, patch: Partial<AdjLine>) => {
    setDirty(true)
    setLines((ls) => ls.map((l) => (l.key === key ? { ...l, ...patch } : l)))
  }

  async function save() {
    const errs: Record<string, string> = {}
    for (const l of lines) {
      if (!l.contractor) errs[`c-${l.key}`] = t.errors.contractor
      if (!l.type) errs[`t-${l.key}`] = t.errors.type
      const n = normalizeAmount(l.amount)
      if (!n || toUnits(n) <= 0n) errs[`a-${l.key}`] = t.errors.amount
    }
    setErrors(errs)
    if (Object.keys(errs).length) return
    setBusy(true)
    setError(null)
    try {
      await apiRequest(apiPath, {
        method: 'PUT',
        body: {
          description,
          adjustments: lines.map((l) => ({ contractor_id: l.contractor, type_id: l.type, amount: normalizeAmount(l.amount), note: l.note.trim() })),
        },
      })
      setDirty(false)
      showToast(texts.common.toast.saved)
      router.refresh()
    } catch (err) {
      setError(errorMessage(err))
    } finally {
      setBusy(false)
    }
  }

  const contractorOptions = [{ value: '', label: texts.common.none }, ...slips.map((s) => ({ value: s.contractor.id, label: `${s.contractor.code} ${s.contractor.name}` }))]
  const typeOptions = [
    { value: '', label: texts.common.none },
    ...types.map((x) => ({ value: x.id, label: `${x.name} · ${texts.hr.adjustmentKinds[x.kind]}` })),
  ]
  return (
    <section aria-labelledby="adj-heading" className="flex flex-col gap-3">
      <h2 id="adj-heading" className="text-[15px] font-semibold">
        {t.heading}
      </h2>
      {error && <Alert tone="error">{error}</Alert>}
      <div className="flex flex-col gap-3 rounded-(--radius-panel) border border-line bg-surface p-4 shadow-card">
        {lines.length === 0 && <p className="text-sm text-ink-muted">{t.empty}</p>}
        {lines.map((l, i) => (
          <div key={l.key} className="grid items-start gap-2 sm:grid-cols-[1.4fr_1.2fr_9rem_1fr_auto]">
            <PickField label={t.contractor} hideLabel={i > 0} value={l.contractor} options={contractorOptions} error={errors[`c-${l.key}`]}
              onChange={(v) => update(l.key, { contractor: v })} />
            <PickField label={t.type} hideLabel={i > 0} value={l.type} options={typeOptions} error={errors[`t-${l.key}`]}
              onChange={(v) => update(l.key, { type: v })} />
            <TextField label={t.amount} hideLabel={i > 0} inputMode="decimal" value={l.amount} error={errors[`a-${l.key}`]} className={numField}
              onChange={(e) => update(l.key, { amount: e.target.value })} />
            <TextField label={t.note} hideLabel={i > 0} value={l.note} maxLength={200} onChange={(e) => update(l.key, { note: e.target.value })} />
            <Button variant="ghost" aria-label={format(t.remove, { n: i + 1 })} className={i === 0 ? 'sm:mt-6' : ''}
              onClick={() => {
                setDirty(true)
                setLines((ls) => ls.filter((x) => x.key !== l.key))
              }}>
              <Trash2 aria-hidden />
            </Button>
          </div>
        ))}
        <div className="flex flex-wrap items-center gap-2 border-t border-line pt-3">
          <Button variant="secondary" disabled={slips.length === 0}
            onClick={() => {
              setDirty(true)
              setLines((ls) => [...ls, { key: adjKey++, contractor: '', type: '', amount: '', note: '' }])
            }}>
            <Plus aria-hidden />
            {t.add}
          </Button>
          <Button className="ml-auto" loading={busy} loadingText={texts.common.saving} disabled={!dirty} onClick={() => void save()}>
            {t.save}
          </Button>
        </div>
      </div>
    </section>
  )
}

// ---------------------------------------------------------------- เบิกเงิน

/** เบิกเงินล่วงหน้า — บันทึก = ออกใบสำคัญจ่ายเงินสดย่อยทันที (POST /hr-advances) */
export function AdvanceForm({ apiPath, listHref, contractorsApi, fundsApi }: { apiPath: string; listHref: string; contractorsApi: string; fundsApi: string }) {
  const t = texts.hr.advances
  const f = t.fields
  const formRef = useRef<HTMLFormElement>(null)
  const form = useResourceForm({ apiPath, listHref })
  const [contractor, setContractor] = useState<Ref | null>(null)
  const [fund, setFund] = useState<Ref | null>(null)
  const [v, setV] = useState({ date: today(), amount: '', note: '' })
  const [errors, setErrors] = useState<Record<string, string>>({})

  function submit(e: FormEvent<HTMLFormElement>) {
    e.preventDefault()
    const errs: Record<string, string> = {}
    if (!contractor) errs.contractor = t.errors.contractor
    if (!fund) errs.fund = t.errors.fund
    if (!v.date) errs.date = requiredMessage(f.date)
    const amount = normalizeAmount(v.amount)
    if (!amount || toUnits(amount) <= 0n) errs.amount = t.errors.amount
    setErrors(errs)
    if (Object.keys(errs).length) return focusFirstInvalid(formRef.current)
    void form.save({ contractor_id: contractor!.id, fund_id: fund!.id, date: v.date, amount, note: v.note.trim() })
  }

  return (
    <form ref={formRef} noValidate onSubmit={submit} className="flex flex-col gap-6">
      <FormNotices formError={form.formError} readOnly={false} />
      <FormSection title={t.sections.general}>
        <ReferenceSelect label={f.contractor} required source={contractorsApi} params={{ status: 'active' }} value={contractor} onChange={setContractor}
          error={errors.contractor} texts={texts.reference} />
        <ReferenceSelect label={f.fund} required source={fundsApi} params={{ status: 'active' }} value={fund} onChange={setFund}
          error={errors.fund} texts={texts.reference} />
        <TextField label={f.date} type="date" required value={v.date} error={errors.date} onChange={(e) => setV((s) => ({ ...s, date: e.target.value }))} />
        <TextField label={f.amount} required inputMode="decimal" value={v.amount} error={errors.amount} className={numField}
          onChange={(e) => setV((s) => ({ ...s, amount: e.target.value }))} />
        <TextField label={f.note} value={v.note} maxLength={300} className="sm:col-span-2" onChange={(e) => setV((s) => ({ ...s, note: e.target.value }))} />
      </FormSection>
      <FormActions listHref={listHref} canManage canDelete={false} busy={form.busy} />
    </form>
  )
}
