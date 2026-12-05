'use client'

import { Pencil, Plus, Trash2 } from 'lucide-react'
import { useRouter } from 'next/navigation'
import { useRef, useState, type FormEvent } from 'react'
import { Alert, Button, ReferenceSelect, SelectField, TextField } from '@/components'
import { format, texts } from '@/config'
import { formatAmount, normalizeAmount, toUnits } from '@/features/accounting/money'
import { FormActions, FormBar, FormNotices, FormSection, StatusSelect } from '@/features/forms/FormParts'
import { orNull, useResourceForm } from '@/features/forms/useResourceForm'
import { cx } from '@/lib/cx'
import { formatDate, today } from '@/lib/format'
import { apiRequest, errorMessage } from '@/lib/http'
import { showToast } from '@/lib/toast'
import { focusFirstInvalid, normalizeCode, requiredMessage } from '@/lib/validation'
import { PickField } from '@/features/forms/PickField'
import {
  recentPayrollPeriods,
  type Allowance,
  type Employee,
  type IncomeType,
  type LeaveType,
  type Leave,
  type PayrollRun,
  type PayrollSettings,
  type Ref,
  type Salary,
  type Schedule,
} from './types'

const numField = '[&_input]:text-right [&_input]:tabular-nums'

/** ชื่อเดือนภาษาไทย ม.ค.–ธ.ค. */
const MONTHS = Array.from({ length: 12 }, (_, i) => new Intl.DateTimeFormat('th-TH', { month: 'short', timeZone: 'UTC' }).format(new Date(Date.UTC(2026, i, 1))))
const th = 'px-3 py-2.5 text-left text-[13px] font-medium text-ink-muted'
const panel = 'rounded-(--radius-panel) border border-line bg-surface shadow-card'

/** จำนวนเงิน / ตัวเลข >= 0 (ว่าง = 0) — null เมื่อรูปแบบผิด */
function amountOrZero(v: string): string | null {
  const n = normalizeAmount(v || '0')
  return n !== null && toUnits(n) >= 0n ? n : null
}

function Check({ label, checked, disabled, onChange }: { label: string; checked: boolean; disabled?: boolean; onChange: (v: boolean) => void }) {
  return (
    <label className={cx('flex min-h-10 items-center gap-2 text-sm', disabled ? 'cursor-default' : 'cursor-pointer')}>
      <input type="checkbox" className="size-4 accent-primary" checked={checked} disabled={disabled} onChange={(e) => onChange(e.target.checked)} />
      {label}
    </label>
  )
}

// ---------------------------------------------------------------- พนักงาน

/** พนักงาน — body ตรงกับ POST / PUT /hr-employees */
export function EmployeeForm({ apiPath, listHref, departmentsApi, canManage, item }: {
  apiPath: string
  listHref: string
  departmentsApi: string
  canManage: boolean
  item?: Employee
}) {
  const t = texts.payroll.employees
  const f = t.fields
  const readOnly = !canManage
  const formRef = useRef<HTMLFormElement>(null)
  const form = useResourceForm({ apiPath, id: item?.id, listHref })
  const [department, setDepartment] = useState<Ref | null>(item?.department ?? null)
  const [v, setV] = useState({
    code: item?.code ?? '',
    title: item?.title ?? '',
    first_name: item?.first_name ?? '',
    last_name: item?.last_name ?? '',
    national_id: item?.national_id ?? '',
    address: item?.address ?? '',
    phone: item?.phone ?? '',
    position: item?.position ?? '',
    start_date: item?.start_date ?? today(),
    end_date: item?.end_date ?? '',
    schedule: item?.schedule ?? ('monthly' as Schedule),
    sso_enrolled: item?.sso_enrolled ?? true,
    pf_rate: item?.pf_rate ?? '0',
    pf_employer: item?.pf_employer ?? '0',
    bank_name: item?.bank.bank_name ?? '',
    account_no: item?.bank.account_no ?? '',
    account_name: item?.bank.account_name ?? '',
    status: item?.status ?? 'active',
  })
  const [errors, setErrors] = useState<Record<string, string>>({})
  const set = (k: keyof typeof v) => (e: { target: { value: string } }) => setV((s) => ({ ...s, [k]: e.target.value }))

  function submit(e: FormEvent<HTMLFormElement>) {
    e.preventDefault()
    if (readOnly) return
    const errs: Record<string, string> = {}
    if (!v.code) errs.code = requiredMessage(f.code)
    if (!v.first_name.trim()) errs.first_name = requiredMessage(f.firstName)
    if (!v.last_name.trim()) errs.last_name = requiredMessage(f.lastName)
    const nid = v.national_id.replace(/[\s-]/g, '')
    if (!/^\d{13}$/.test(nid)) errs.national_id = t.errors.nationalId
    if (!v.start_date) errs.start_date = requiredMessage(f.startDate)
    if (v.end_date && v.end_date < v.start_date) errs.end_date = t.errors.endDate
    const pct = (x: string) => {
      const n = amountOrZero(x)
      return n !== null && toUnits(n) <= toUnits('15') ? n : null
    }
    const pf = pct(v.pf_rate)
    const pfe = pct(v.pf_employer)
    if (pf === null) errs.pf_rate = t.errors.pf
    if (pfe === null) errs.pf_employer = t.errors.pf
    setErrors(errs)
    if (Object.keys(errs).length) return focusFirstInvalid(formRef.current)
    void form.save({
      code: v.code,
      title: v.title,
      first_name: v.first_name.trim(),
      last_name: v.last_name.trim(),
      national_id: nid,
      address: v.address.trim(),
      phone: v.phone.trim(),
      department_id: orNull(department?.id),
      position: v.position.trim(),
      start_date: v.start_date,
      end_date: orNull(v.end_date),
      schedule: v.schedule,
      sso_enrolled: v.sso_enrolled,
      pf_rate: pf,
      pf_employer: pfe,
      bank: { bank_name: v.bank_name.trim(), account_no: v.account_no.trim(), account_name: v.account_name.trim() },
      status: v.status,
    })
  }

  return (
    <form ref={formRef} noValidate onSubmit={submit} className="flex flex-col gap-6">
      <FormNotices formError={form.formError} readOnly={readOnly} />
      <FormSection title={t.sections.general}>
        <TextField label={f.code} required value={v.code} maxLength={20} disabled={readOnly || !!item} error={errors.code}
          onChange={(e) => setV((s) => ({ ...s, code: normalizeCode(e.target.value) }))} />
        <SelectField label={f.title} value={v.title} disabled={readOnly}
          options={[{ value: '', label: texts.common.none }, ...texts.payroll.titles.map((x) => ({ value: x, label: x }))]} onChange={set('title')} />
        <TextField label={f.firstName} required value={v.first_name} maxLength={100} disabled={readOnly} error={errors.first_name} onChange={set('first_name')} />
        <TextField label={f.lastName} required value={v.last_name} maxLength={100} disabled={readOnly} error={errors.last_name} onChange={set('last_name')} />
        <TextField label={f.nationalId} required value={v.national_id} maxLength={17} inputMode="numeric" disabled={readOnly} error={errors.national_id}
          onChange={set('national_id')} />
        <TextField label={f.phone} value={v.phone} maxLength={50} type="tel" disabled={readOnly} onChange={set('phone')} />
        <TextField label={f.address} value={v.address} maxLength={500} disabled={readOnly} className="sm:col-span-2" onChange={set('address')} />
      </FormSection>
      <FormSection title={t.sections.work}>
        <ReferenceSelect label={f.department} source={departmentsApi} params={{ status: 'active' }} value={department} onChange={setDepartment}
          disabled={readOnly} texts={texts.reference} />
        <TextField label={f.position} value={v.position} maxLength={100} disabled={readOnly} onChange={set('position')} />
        <TextField label={f.startDate} type="date" required value={v.start_date} disabled={readOnly} error={errors.start_date} onChange={set('start_date')} />
        <TextField label={f.endDate} type="date" value={v.end_date} disabled={readOnly} error={errors.end_date} onChange={set('end_date')} />
        <SelectField label={f.schedule} value={v.schedule} disabled={readOnly}
          options={Object.entries(texts.payroll.schedules).map(([value, label]) => ({ value, label }))}
          onChange={(e) => setV((s) => ({ ...s, schedule: e.target.value as Schedule }))} />
        {item && <StatusSelect value={v.status} disabled={readOnly} onChange={(status) => setV((s) => ({ ...s, status: status as Employee['status'] }))} />}
      </FormSection>
      <FormSection title={t.sections.contribution}>
        <div className="sm:col-span-2">
          <Check label={f.ssoEnrolled} checked={v.sso_enrolled} disabled={readOnly} onChange={(x) => setV((s) => ({ ...s, sso_enrolled: x }))} />
        </div>
        <TextField label={f.pfRate} inputMode="decimal" value={v.pf_rate} disabled={readOnly} error={errors.pf_rate} className={numField} onChange={set('pf_rate')} />
        <TextField label={f.pfEmployer} inputMode="decimal" value={v.pf_employer} disabled={readOnly} error={errors.pf_employer} className={numField}
          onChange={set('pf_employer')} />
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

// ---------------------------------------------------------------- ประวัติเงินเดือน

type SalaryDraft = { id: string | null; effective_from: string; amount: string; note: string }

/** ประวัติเงินเดือน — เพิ่ม / แก้ / ลบทีละแถว (API ตอบรายการทั้งหมดกลับมา) */
export function SalariesEditor({ apiPath, canManage, initial }: { apiPath: string; canManage: boolean; initial: Salary[] }) {
  const t = texts.payroll.salaries
  const router = useRouter()
  const [rows, setRows] = useState(initial)
  const [draft, setDraft] = useState<SalaryDraft | null>(null)
  const [errors, setErrors] = useState<Record<string, string>>({})
  const [error, setError] = useState<string | null>(null)
  const [busy, setBusy] = useState(false)

  async function run(request: () => Promise<Salary[] | undefined>) {
    setBusy(true)
    setError(null)
    try {
      const out = await request()
      if (out) setRows(out)
      setDraft(null)
      showToast(texts.common.toast.saved)
      router.refresh()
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
    const amount = normalizeAmount(draft.amount)
    if (!draft.effective_from) errs.date = t.errors.date
    if (!amount || toUnits(amount) <= 0n) errs.amount = t.errors.amount
    setErrors(errs)
    if (Object.keys(errs).length) return
    const body = { effective_from: draft.effective_from, amount, note: draft.note.trim() }
    void run(() =>
      draft.id ? apiRequest<Salary[]>(`${apiPath}/${draft.id}`, { method: 'PUT', body }) : apiRequest<Salary[]>(apiPath, { method: 'POST', body }),
    )
  }

  function remove(s: Salary) {
    if (!window.confirm(format(t.deleteConfirm, { date: formatDate(s.effective_from) }))) return
    void run(async () => {
      await apiRequest(`${apiPath}/${s.id}`, { method: 'DELETE' })
      return rows.filter((x) => x.id !== s.id)
    })
  }

  return (
    <section aria-labelledby="salaries-heading" className="flex flex-col gap-3">
      <div className="flex items-center justify-between gap-3">
        <h2 id="salaries-heading" className="text-[15px] font-semibold">{t.heading}</h2>
        {canManage && !draft && (
          <Button variant="secondary" onClick={() => setDraft({ id: null, effective_from: today(), amount: '', note: '' })}>
            <Plus aria-hidden />
            {t.add}
          </Button>
        )}
      </div>
      {error && <Alert tone="error">{error}</Alert>}
      {draft && (
        <form noValidate onSubmit={save} className={`grid gap-3 p-4 sm:grid-cols-2 lg:grid-cols-4 ${panel}`}>
          <TextField label={t.effectiveFrom} type="date" required value={draft.effective_from} error={errors.date}
            onChange={(e) => setDraft((d) => d && { ...d, effective_from: e.target.value })} />
          <TextField label={t.amount} required inputMode="decimal" value={draft.amount} error={errors.amount} className={numField}
            onChange={(e) => setDraft((d) => d && { ...d, amount: e.target.value })} />
          <TextField label={t.note} value={draft.note} maxLength={300} className="sm:col-span-2" onChange={(e) => setDraft((d) => d && { ...d, note: e.target.value })} />
          <div className="flex items-end justify-end gap-2 sm:col-span-2 lg:col-span-4">
            <Button variant="secondary" disabled={busy} onClick={() => setDraft(null)}>
              {texts.common.cancel}
            </Button>
            <Button type="submit" loading={busy} loadingText={texts.common.saving}>
              {texts.common.save}
            </Button>
          </div>
        </form>
      )}
      <div className={`overflow-x-auto ${panel}`}>
        {rows.length === 0 ? (
          <p className="px-4 py-8 text-center text-sm text-ink-muted">{t.empty}</p>
        ) : (
          <table className="w-full min-w-[32rem] border-collapse text-sm">
            <thead>
              <tr className="border-b border-line bg-subtle">
                <th scope="col" className={th}>{t.effectiveFrom}</th>
                <th scope="col" className={`${th} text-right`}>{t.amount}</th>
                <th scope="col" className={th}>{t.note}</th>
                {canManage && <th scope="col" className="w-24" />}
              </tr>
            </thead>
            <tbody>
              {rows.map((s) => (
                <tr key={s.id} className="border-b border-line last:border-b-0">
                  <td className="px-3 py-2 whitespace-nowrap">{formatDate(s.effective_from)}</td>
                  <td className="px-3 py-2 text-right tabular-nums">{formatAmount(s.amount)}</td>
                  <td className="px-3 py-2 text-ink-muted">{s.note}</td>
                  {canManage && (
                    <td className="px-2 py-1 text-right whitespace-nowrap">
                      <Button size="sm" variant="ghost" aria-label={format(t.edit, { date: formatDate(s.effective_from) })} disabled={busy}
                        onClick={() => setDraft({ id: s.id, effective_from: s.effective_from, amount: s.amount, note: s.note })}>
                        <Pencil aria-hidden />
                      </Button>
                      <Button size="sm" variant="ghost" aria-label={format(t.delete, { date: formatDate(s.effective_from) })} disabled={busy} onClick={() => remove(s)}>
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

// ---------------------------------------------------------------- ค่าลดหย่อน

/** ค่าลดหย่อน (ล.ย.01) ของปีภาษี — เปลี่ยนปี = โหลดของปีนั้น */
export function AllowanceForm({ apiBase, canManage, initial }: { apiBase: string; canManage: boolean; initial: Allowance }) {
  const t = texts.payroll.allowances
  const readOnly = !canManage
  const [v, setV] = useState(initial)
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState<string | null>(null)
  const [errors, setErrors] = useState<Record<string, string>>({})
  const thisYear = new Date().getFullYear()
  const years = [thisYear + 1, thisYear, thisYear - 1, thisYear - 2]

  async function load(year: number) {
    setError(null)
    try {
      setV(await apiRequest<Allowance>(`${apiBase}/${year}`))
    } catch (err) {
      setError(errorMessage(err))
    }
  }

  async function submit(e: FormEvent<HTMLFormElement>) {
    e.preventDefault()
    if (readOnly) return
    const errs: Record<string, string> = {}
    const money = {} as Record<'life_insurance' | 'health_insurance' | 'home_loan_interest' | 'other', string>
    for (const k of ['life_insurance', 'health_insurance', 'home_loan_interest', 'other'] as const) {
      const n = amountOrZero(v[k])
      if (n === null) errs[k] = t.errors.amount
      else money[k] = n
    }
    const opening = { month: v.opening.month, income: '0', tax: '0', sso: '0', pf: '0' }
    if (v.opening.month > 0) {
      for (const k of ['income', 'tax', 'sso', 'pf'] as const) {
        const n = amountOrZero(v.opening[k])
        if (n === null) errs[`opening.${k}`] = t.errors.amount
        else opening[k] = n
      }
    }
    if (!(v.children >= 0 && v.children <= 20)) errs.children = t.errors.count
    if (!(v.parents >= 0 && v.parents <= 4)) errs.parents = t.errors.count
    setErrors(errs)
    if (Object.keys(errs).length) return
    setBusy(true)
    setError(null)
    try {
      setV(await apiRequest<Allowance>(`${apiBase}/${v.year}`, { method: 'PUT', body: { spouse: v.spouse, children: v.children, parents: v.parents, ...money, opening } }))
      showToast(texts.common.toast.saved)
    } catch (err) {
      setError(errorMessage(err))
    } finally {
      setBusy(false)
    }
  }

  const count = (k: 'children' | 'parents', max: number) => (
    <SelectField label={t[k]} value={String(v[k])} disabled={readOnly} error={errors[k]}
      options={Array.from({ length: max + 1 }, (_, i) => ({ value: String(i), label: String(i) }))}
      onChange={(e) => setV((s) => ({ ...s, [k]: Number(e.target.value) }))} />
  )
  const money = (k: 'life_insurance' | 'health_insurance' | 'home_loan_interest' | 'other') => (
    <TextField label={t[k === 'life_insurance' ? 'lifeInsurance' : k === 'health_insurance' ? 'healthInsurance' : k === 'home_loan_interest' ? 'homeLoanInterest' : 'other']}
      inputMode="decimal" value={v[k]} disabled={readOnly} error={errors[k]} className={numField} onChange={(e) => setV((s) => ({ ...s, [k]: e.target.value }))} />
  )

  return (
    <form noValidate onSubmit={submit} className="flex flex-col gap-3" aria-labelledby="allowance-heading">
      <h2 id="allowance-heading" className="text-[15px] font-semibold">{t.heading}</h2>
      {error && <Alert tone="error">{error}</Alert>}
      <div className={`grid gap-3 p-4 sm:grid-cols-2 lg:grid-cols-4 ${panel}`}>
        <SelectField label={t.year} value={String(v.year)} options={years.map((y) => ({ value: String(y), label: String(y + 543) }))}
          onChange={(e) => void load(Number(e.target.value))} />
        <div className="flex items-end">
          <Check label={t.spouse} checked={v.spouse} disabled={readOnly} onChange={(x) => setV((s) => ({ ...s, spouse: x }))} />
        </div>
        {count('children', 20)}
        {count('parents', 4)}
        {money('life_insurance')}
        {money('health_insurance')}
        {money('home_loan_interest')}
        {money('other')}
        <h3 className="border-t border-line pt-3 text-sm font-semibold sm:col-span-2 lg:col-span-4">{t.opening.heading}</h3>
        <SelectField label={t.opening.month} value={String(v.opening.month)} disabled={readOnly}
          options={[{ value: '0', label: t.opening.none }, ...MONTHS.slice(0, 11).map((label, i) => ({ value: String(i + 1), label: `${MONTHS[0]} – ${label}` }))]}
          onChange={(e) => setV((s) => ({ ...s, opening: { ...s.opening, month: Number(e.target.value) } }))} />
        {v.opening.month > 0 &&
          (['income', 'tax', 'sso', 'pf'] as const).map((k) => (
            <TextField key={k} label={t.opening[k]} inputMode="decimal" value={v.opening[k]} disabled={readOnly} error={errors[`opening.${k}`]} className={numField}
              onChange={(e) => setV((s) => ({ ...s, opening: { ...s.opening, [k]: e.target.value } }))} />
          ))}
        {canManage && (
          <div className="flex justify-end sm:col-span-2 lg:col-span-4">
            <Button type="submit" loading={busy} loadingText={texts.common.saving}>
              {t.save}
            </Button>
          </div>
        )}
      </div>
    </form>
  )
}

// ---------------------------------------------------------------- การลา

/** การลา — body ตรงกับ POST / PUT /hr-leaves; อนุมัติเงินเดือนของช่วงแล้ว / ยกเลิกแล้ว = อ่านอย่างเดียว */
export function LeaveForm({ apiPath, listHref, employeesApi, types, canManage, item }: {
  apiPath: string
  listHref: string
  employeesApi: string
  types: LeaveType[]
  canManage: boolean
  item?: Leave
}) {
  const t = texts.payroll.leaves
  const f = t.fields
  const readOnly = !canManage || !!item?.locked || item?.status === 'cancelled'
  const formRef = useRef<HTMLFormElement>(null)
  const form = useResourceForm({ apiPath, id: item?.id, listHref })
  const [employee, setEmployee] = useState<Ref | null>(item?.employee ?? null)
  const [v, setV] = useState({ type: item?.type.id ?? '', from: item?.from ?? today(), to: item?.to ?? today(), days: item?.days ?? '', note: item?.note ?? '' })
  const [errors, setErrors] = useState<Record<string, string>>({})
  const set = (k: keyof typeof v) => (e: { target: { value: string } }) => setV((s) => ({ ...s, [k]: e.target.value }))
  const span = v.from && v.to && v.to >= v.from ? Math.round((Date.parse(v.to) - Date.parse(v.from)) / 86_400_000) + 1 : 0
  const typeOptions = types.filter((x) => x.status === 'active' || x.id === v.type)

  function submit(e: FormEvent<HTMLFormElement>) {
    e.preventDefault()
    if (readOnly) return
    const errs: Record<string, string> = {}
    if (!employee) errs.employee = t.errors.employee
    if (!v.type) errs.type = t.errors.type
    if (!span || v.from.slice(0, 4) !== v.to.slice(0, 4)) errs.to = t.errors.dates
    const days = v.days ? normalizeAmount(v.days) : String(span)
    if (!days || toUnits(days) <= 0n || (toUnits(days) * 2n) % 1_000_000n !== 0n || toUnits(days) > toUnits(String(span || 0))) errs.days = t.errors.days
    setErrors(errs)
    if (Object.keys(errs).length) return focusFirstInvalid(formRef.current)
    void form.save({ employee_id: employee!.id, type_id: v.type, from: v.from, to: v.to, days, note: v.note.trim() })
  }

  return (
    <form ref={formRef} noValidate onSubmit={submit} className="flex flex-col gap-6">
      <FormNotices formError={form.formError} readOnly={readOnly} />
      <FormSection title={t.sections.general}>
        <ReferenceSelect label={f.employee} required source={employeesApi} params={{ status: 'active' }} value={employee} onChange={setEmployee}
          error={errors.employee} disabled={readOnly} texts={texts.reference} />
        <PickField label={f.type} required value={v.type} disabled={readOnly} error={errors.type}
          options={[{ value: '', label: texts.common.none }, ...typeOptions.map((x) => ({ value: x.id, code: x.code, label: x.name }))]} onChange={(type) => setV((s) => ({ ...s, type }))} />
        <TextField label={f.from} type="date" required value={v.from} disabled={readOnly}
          onChange={(e) => setV((s) => ({ ...s, from: e.target.value, to: s.to < e.target.value ? e.target.value : s.to }))} />
        <TextField label={f.to} type="date" required value={v.to} disabled={readOnly} error={errors.to} onChange={set('to')} />
        <TextField label={f.days} inputMode="decimal" value={v.days} placeholder={span ? String(span) : ''} disabled={readOnly} error={errors.days} className={numField}
          onChange={set('days')} />
        <TextField label={f.note} value={v.note} maxLength={300} disabled={readOnly} onChange={set('note')} />
      </FormSection>
      <FormActions listHref={listHref} canManage={!readOnly} canDelete={false} busy={form.busy} />
    </form>
  )
}

// ---------------------------------------------------------------- ประเภทลา / เงินได้-เงินหัก (แก้ในตาราง)

type Crud<T> = { create: (body: object) => Promise<T>; update: (id: string, body: object) => Promise<T>; remove: (id: string) => Promise<void> }

function crud<T>(apiPath: string): Crud<T> {
  return {
    create: (body) => apiRequest<T>(apiPath, { method: 'POST', body }),
    update: (id, body) => apiRequest<T>(`${apiPath}/${id}`, { method: 'PUT', body }),
    remove: async (id) => {
      await apiRequest(`${apiPath}/${id}`, { method: 'DELETE' })
    },
  }
}

function useTypeTable<T extends { id: string; code: string }>(apiPath: string, initial: T[]) {
  const [rows, setRows] = useState(initial)
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState<string | null>(null)
  const api = crud<T>(apiPath)
  async function run(fn: () => Promise<T[]>): Promise<boolean> {
    setBusy(true)
    setError(null)
    try {
      setRows(await fn())
      showToast(texts.common.toast.saved)
      return true
    } catch (err) {
      setError(errorMessage(err))
      return false
    } finally {
      setBusy(false)
    }
  }
  return {
    rows,
    busy,
    error,
    save: (id: string | null, body: object) =>
      run(async () => {
        if (!id) return [...rows, await api.create(body)].sort((a, b) => a.code.localeCompare(b.code))
        const saved = await api.update(id, body)
        return rows.map((r) => (r.id === id ? saved : r))
      }),
    remove: (r: T, confirm: string) =>
      window.confirm(confirm) &&
      void run(async () => {
        await api.remove(r.id)
        return rows.filter((x) => x.id !== r.id)
      }),
  }
}

type LeaveTypeDraft = { id: string | null; code: string; name: string; paid: boolean; quota: string; status: 'active' | 'inactive' }

export function LeaveTypesEditor({ apiPath, canManage, initial }: { apiPath: string; canManage: boolean; initial: LeaveType[] }) {
  const t = texts.payroll.leaveTypes
  const table = useTypeTable(apiPath, initial)
  const [draft, setDraft] = useState<LeaveTypeDraft | null>(null)
  const [errors, setErrors] = useState<Record<string, string>>({})

  function save(e: FormEvent<HTMLFormElement>) {
    e.preventDefault()
    if (!draft) return
    const errs: Record<string, string> = {}
    if (!draft.code) errs.code = t.errors.code
    if (!draft.name.trim()) errs.name = t.errors.name
    const quota = amountOrZero(draft.quota)
    if (quota === null || toUnits(quota) > toUnits('366')) errs.quota = t.errors.quota
    setErrors(errs)
    if (Object.keys(errs).length) return
    void table.save(draft.id, { code: draft.code, name: draft.name.trim(), paid: draft.paid, quota, status: draft.status }).then((ok) => ok && setDraft(null))
  }

  return (
    <div className="flex flex-col gap-3">
      {table.error && <Alert tone="error">{table.error}</Alert>}
      {canManage && !draft && (
        <div>
          <Button variant="secondary" onClick={() => setDraft({ id: null, code: '', name: '', paid: true, quota: '0', status: 'active' })}>
            <Plus aria-hidden />
            {t.add}
          </Button>
        </div>
      )}
      {draft && (
        <form noValidate onSubmit={save} className={`grid gap-3 p-4 sm:grid-cols-2 lg:grid-cols-5 ${panel}`}>
          <TextField label={t.code} required value={draft.code} maxLength={20} error={errors.code} disabled={!!draft.id}
            onChange={(e) => setDraft((d) => d && { ...d, code: normalizeCode(e.target.value) })} />
          <TextField label={t.name} required value={draft.name} maxLength={100} error={errors.name} className="lg:col-span-2"
            onChange={(e) => setDraft((d) => d && { ...d, name: e.target.value })} />
          <TextField label={t.quota} inputMode="decimal" value={draft.quota} error={errors.quota} className={numField}
            onChange={(e) => setDraft((d) => d && { ...d, quota: e.target.value })} />
          <div className="flex items-end">
            <Check label={t.paid} checked={draft.paid} onChange={(x) => setDraft((d) => d && { ...d, paid: x })} />
          </div>
          {draft.id && <StatusSelect value={draft.status} onChange={(s) => setDraft((d) => d && { ...d, status: s as LeaveTypeDraft['status'] })} />}
          <div className="flex items-end justify-end gap-2 sm:col-span-2 lg:col-span-5">
            <Button variant="secondary" disabled={table.busy} onClick={() => setDraft(null)}>
              {texts.common.cancel}
            </Button>
            <Button type="submit" loading={table.busy} loadingText={texts.common.saving}>
              {texts.common.save}
            </Button>
          </div>
        </form>
      )}
      <div className={`overflow-x-auto ${panel}`}>
        {table.rows.length === 0 ? (
          <p className="px-4 py-8 text-center text-sm text-ink-muted">{t.empty}</p>
        ) : (
          <table className="w-full min-w-[36rem] border-collapse text-sm">
            <thead>
              <tr className="border-b border-line bg-subtle">
                <th scope="col" className={th}>{t.code}</th>
                <th scope="col" className={th}>{t.name}</th>
                <th scope="col" className={th}>{t.paid}</th>
                <th scope="col" className={`${th} text-right`}>{t.quota}</th>
                <th scope="col" className={th}>{t.status}</th>
                {canManage && <th scope="col" className="w-24" />}
              </tr>
            </thead>
            <tbody>
              {table.rows.map((r) => (
                <tr key={r.id} className="border-b border-line last:border-b-0">
                  <td className="px-3 py-2 font-mono text-[13px]">{r.code}</td>
                  <td className="px-3 py-2">{r.name}</td>
                  <td className="px-3 py-2">{r.paid ? texts.payroll.leaves.fields.paid : texts.payroll.leaves.fields.unpaid}</td>
                  <td className="px-3 py-2 text-right tabular-nums">{toUnits(r.quota) > 0n ? formatAmount(r.quota) : t.unlimited}</td>
                  <td className="px-3 py-2">{texts.common.statuses[r.status] ?? r.status}</td>
                  {canManage && (
                    <td className="px-2 py-1 text-right whitespace-nowrap">
                      <Button size="sm" variant="ghost" aria-label={format(t.edit, { code: r.code })} disabled={table.busy}
                        onClick={() => setDraft({ id: r.id, code: r.code, name: r.name, paid: r.paid, quota: r.quota, status: r.status })}>
                        <Pencil aria-hidden />
                      </Button>
                      <Button size="sm" variant="ghost" aria-label={format(t.delete, { code: r.code })} disabled={table.busy}
                        onClick={() => table.remove(r, format(t.deleteConfirm, { code: r.code }))}>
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
    </div>
  )
}

type IncomeDraft = Omit<IncomeType, 'id' | 'account'> & { id: string | null; account: Ref | null }

export function IncomeTypesEditor({ apiPath, accountsApi, canManage, initial }: { apiPath: string; accountsApi: string; canManage: boolean; initial: IncomeType[] }) {
  const t = texts.payroll.incomeTypes
  const table = useTypeTable(apiPath, initial)
  const [draft, setDraft] = useState<IncomeDraft | null>(null)
  const [errors, setErrors] = useState<Record<string, string>>({})
  const flags = (r: Pick<IncomeType, 'taxable' | 'sso' | 'irregular' | 'kind'>) =>
    [r.taxable && t.taxable, r.sso && t.sso, r.kind === 'earning' && r.irregular && t.irregular].filter(Boolean).join(' · ')

  function save(e: FormEvent<HTMLFormElement>) {
    e.preventDefault()
    if (!draft) return
    const errs: Record<string, string> = {}
    if (!draft.code) errs.code = t.errors.code
    if (!draft.name.trim()) errs.name = t.errors.name
    if (!draft.account) errs.account = t.errors.account
    setErrors(errs)
    if (Object.keys(errs).length) return
    void table
      .save(draft.id, { code: draft.code, name: draft.name.trim(), kind: draft.kind, taxable: draft.taxable, sso: draft.sso,
        irregular: draft.kind === 'earning' && draft.irregular, account_id: draft.account!.id, status: draft.status })
      .then((ok) => ok && setDraft(null))
  }

  return (
    <div className="flex flex-col gap-3">
      {table.error && <Alert tone="error">{table.error}</Alert>}
      {canManage && !draft && (
        <div>
          <Button variant="secondary"
            onClick={() => setDraft({ id: null, code: '', name: '', kind: 'earning', taxable: true, sso: true, irregular: false, account: null, status: 'active' })}>
            <Plus aria-hidden />
            {t.add}
          </Button>
        </div>
      )}
      {draft && (
        <form noValidate onSubmit={save} className={`grid gap-3 p-4 sm:grid-cols-2 lg:grid-cols-4 ${panel}`}>
          <TextField label={t.code} required value={draft.code} maxLength={20} error={errors.code} disabled={!!draft.id}
            onChange={(e) => setDraft((d) => d && { ...d, code: normalizeCode(e.target.value) })} />
          <TextField label={t.name} required value={draft.name} maxLength={100} error={errors.name} onChange={(e) => setDraft((d) => d && { ...d, name: e.target.value })} />
          <SelectField label={t.kind} value={draft.kind} options={Object.entries(texts.payroll.incomeKinds).map(([value, label]) => ({ value, label }))}
            onChange={(e) => setDraft((d) => d && { ...d, kind: e.target.value as IncomeType['kind'] })} />
          <ReferenceSelect label={t.account} required source={accountsApi} params={{ postable: 'true', status: 'active' }} value={draft.account}
            onChange={(a) => setDraft((d) => d && { ...d, account: a })} error={errors.account} texts={texts.reference} />
          <div className="flex flex-wrap items-center gap-x-6 sm:col-span-2 lg:col-span-3">
            <Check label={t.taxable} checked={draft.taxable} onChange={(x) => setDraft((d) => d && { ...d, taxable: x })} />
            <Check label={t.sso} checked={draft.sso} onChange={(x) => setDraft((d) => d && { ...d, sso: x })} />
            {draft.kind === 'earning' && <Check label={t.irregular} checked={draft.irregular} onChange={(x) => setDraft((d) => d && { ...d, irregular: x })} />}
          </div>
          {draft.id && <StatusSelect value={draft.status} onChange={(s) => setDraft((d) => d && { ...d, status: s as IncomeType['status'] })} />}
          <div className="flex items-end justify-end gap-2 sm:col-span-2 lg:col-span-4">
            <Button variant="secondary" disabled={table.busy} onClick={() => setDraft(null)}>
              {texts.common.cancel}
            </Button>
            <Button type="submit" loading={table.busy} loadingText={texts.common.saving}>
              {texts.common.save}
            </Button>
          </div>
        </form>
      )}
      <div className={`overflow-x-auto ${panel}`}>
        {table.rows.length === 0 ? (
          <p className="px-4 py-8 text-center text-sm text-ink-muted">{t.empty}</p>
        ) : (
          <table className="w-full min-w-[44rem] border-collapse text-sm">
            <thead>
              <tr className="border-b border-line bg-subtle">
                <th scope="col" className={th}>{t.code}</th>
                <th scope="col" className={th}>{t.name}</th>
                <th scope="col" className={th}>{t.kind}</th>
                <th scope="col" className={th}>{t.taxable}</th>
                <th scope="col" className={th}>{t.account}</th>
                <th scope="col" className={th}>{t.status}</th>
                {canManage && <th scope="col" className="w-24" />}
              </tr>
            </thead>
            <tbody>
              {table.rows.map((r) => (
                <tr key={r.id} className="border-b border-line last:border-b-0">
                  <td className="px-3 py-2 font-mono text-[13px]">{r.code}</td>
                  <td className="px-3 py-2">{r.name}</td>
                  <td className="px-3 py-2">{texts.payroll.incomeKinds[r.kind]}</td>
                  <td className="px-3 py-2 text-ink-muted">{flags(r) || '–'}</td>
                  <td className="px-3 py-2">{`${r.account.code} ${r.account.name}`}</td>
                  <td className="px-3 py-2">{texts.common.statuses[r.status] ?? r.status}</td>
                  {canManage && (
                    <td className="px-2 py-1 text-right whitespace-nowrap">
                      <Button size="sm" variant="ghost" aria-label={format(t.edit, { code: r.code })} disabled={table.busy}
                        onClick={() => setDraft({ ...r, id: r.id, account: r.account })}>
                        <Pencil aria-hidden />
                      </Button>
                      <Button size="sm" variant="ghost" aria-label={format(t.delete, { code: r.code })} disabled={table.busy}
                        onClick={() => table.remove(r, format(t.deleteConfirm, { code: r.code }))}>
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
    </div>
  )
}

// ---------------------------------------------------------------- เงินกู้

/** เงินกู้ / เบิกล่วงหน้า — บันทึก = ออกใบสำคัญจ่ายเงินสดย่อยทันที (POST /hr-loans) */
export function LoanForm({ apiPath, listHref, employeesApi, fundsApi }: { apiPath: string; listHref: string; employeesApi: string; fundsApi: string }) {
  const t = texts.payroll.loans
  const f = t.fields
  const formRef = useRef<HTMLFormElement>(null)
  const form = useResourceForm({ apiPath, listHref })
  const [employee, setEmployee] = useState<Ref | null>(null)
  const [fund, setFund] = useState<Ref | null>(null)
  const [v, setV] = useState({ date: today(), amount: '', installment: '', note: '' })
  const [errors, setErrors] = useState<Record<string, string>>({})
  const set = (k: keyof typeof v) => (e: { target: { value: string } }) => setV((s) => ({ ...s, [k]: e.target.value }))

  function submit(e: FormEvent<HTMLFormElement>) {
    e.preventDefault()
    const errs: Record<string, string> = {}
    if (!employee) errs.employee = t.errors.employee
    if (!fund) errs.fund = t.errors.fund
    if (!v.date) errs.date = requiredMessage(f.date)
    const amount = normalizeAmount(v.amount)
    if (!amount || toUnits(amount) <= 0n) errs.amount = t.errors.amount
    const installment = v.installment ? normalizeAmount(v.installment) : amount
    if (amount && (!installment || toUnits(installment) <= 0n || toUnits(installment) > toUnits(amount))) errs.installment = t.errors.installment
    setErrors(errs)
    if (Object.keys(errs).length) return focusFirstInvalid(formRef.current)
    void form.save({ employee_id: employee!.id, fund_id: fund!.id, date: v.date, amount, installment, note: v.note.trim() })
  }

  return (
    <form ref={formRef} noValidate onSubmit={submit} className="flex flex-col gap-6">
      <FormNotices formError={form.formError} readOnly={false} />
      <FormSection title={t.sections.general}>
        <ReferenceSelect label={f.employee} required source={employeesApi} params={{ status: 'active' }} value={employee} onChange={setEmployee}
          error={errors.employee} texts={texts.reference} />
        <ReferenceSelect label={f.fund} required source={fundsApi} params={{ status: 'active' }} value={fund} onChange={setFund} error={errors.fund} texts={texts.reference} />
        <TextField label={f.date} type="date" required value={v.date} error={errors.date} onChange={set('date')} />
        <TextField label={f.amount} required inputMode="decimal" value={v.amount} error={errors.amount} className={numField} onChange={set('amount')} />
        <TextField label={f.installment} inputMode="decimal" value={v.installment} placeholder={v.amount} error={errors.installment} className={numField}
          onChange={set('installment')} />
        <TextField label={f.note} value={v.note} maxLength={300} onChange={set('note')} />
      </FormSection>
      <FormActions listHref={listHref} canManage canDelete={false} busy={form.busy} />
    </form>
  )
}

// ---------------------------------------------------------------- งวดเงินเดือน

/** สร้างงวด: รอบจ่าย + งวด (6 งวดล่าสุด) + คำอธิบาย -> ไปหน้างวด */
export function PayrollCreateForm({ apiPath, docsPath, listHref }: { apiPath: string; docsPath: string; listHref: string }) {
  const t = texts.payroll.runs
  const router = useRouter()
  const [schedule, setSchedule] = useState<Schedule>('monthly')
  const periods = recentPayrollPeriods(schedule, today(), 6)
  const [start, setStart] = useState(periods[0]!.start)
  const [description, setDescription] = useState('')
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState<string | null>(null)
  const startValue = periods.some((p) => p.start === start) ? start : periods[0]!.start

  async function submit(e: FormEvent<HTMLFormElement>) {
    e.preventDefault()
    setBusy(true)
    setError(null)
    try {
      const saved = await apiRequest<{ id: string }>(apiPath, { method: 'POST', body: { schedule, period_start: startValue, description: description.trim() } })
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
        <SelectField label={t.fields.schedule} value={schedule} options={Object.entries(texts.payroll.schedules).map(([value, label]) => ({ value, label }))}
          onChange={(e) => setSchedule(e.target.value as Schedule)} />
        <SelectField label={t.fields.periodStart} required value={startValue}
          options={periods.map((p) => ({ value: p.start, label: format(t.periodLabel, { start: formatDate(p.start), end: formatDate(p.end) }) }))}
          onChange={(e) => setStart(e.target.value)} />
        <TextField label={t.fields.description} value={description} maxLength={500} className="sm:col-span-2" onChange={(e) => setDescription(e.target.value)} />
      </FormSection>
      <FormActions listHref={listHref} canManage canDelete={false} busy={busy ? 'save' : null} />
    </form>
  )
}

type PayLine = { key: number; employee: string; type: string; amount: string; note: string }
let lineKey = 1

/** เงินได้ / เงินหักของร่าง — พนักงานเลือกจากคนในงวด; บันทึกแทนที่ทั้งชุด (PUT /hr-payrolls/{id}) แล้วคำนวณใหม่ */
export function PayrollLinesEditor({ apiPath, run, types }: { apiPath: string; run: PayrollRun; types: IncomeType[] }) {
  const t = texts.payroll.runs.lines
  const router = useRouter()
  const [lines, setLines] = useState<PayLine[]>(run.lines.map((l) => ({ key: lineKey++, employee: l.employee_id, type: l.type_id, amount: l.amount, note: l.note })))
  const [errors, setErrors] = useState<Record<string, string>>({})
  const [error, setError] = useState<string | null>(null)
  const [busy, setBusy] = useState(false)
  const [dirty, setDirty] = useState(false)
  const update = (key: number, patch: Partial<PayLine>) => {
    setDirty(true)
    setLines((ls) => ls.map((l) => (l.key === key ? { ...l, ...patch } : l)))
  }

  async function save() {
    const errs: Record<string, string> = {}
    for (const l of lines) {
      if (!l.employee) errs[`e-${l.key}`] = t.errors.employee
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
          description: run.description,
          lines: lines.map((l) => ({ employee_id: l.employee, type_id: l.type, amount: normalizeAmount(l.amount), note: l.note.trim() })),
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

  const employeeOptions = [{ value: '', label: texts.common.none }, ...run.slips.map((s) => ({ value: s.employee.id, label: `${s.employee.code} ${s.employee.name}` }))]
  const typeOptions = [
    { value: '', label: texts.common.none },
    ...types.filter((x) => x.status === 'active').map((x) => ({ value: x.id, label: `${x.name} · ${texts.payroll.incomeKinds[x.kind]}` })),
  ]
  return (
    <section aria-labelledby="lines-heading" className="flex flex-col gap-3">
      <h2 id="lines-heading" className="text-[15px] font-semibold">{t.heading}</h2>
      {error && <Alert tone="error">{error}</Alert>}
      <div className={`flex flex-col gap-3 p-4 ${panel}`}>
        {lines.length === 0 && <p className="text-sm text-ink-muted">{t.empty}</p>}
        {lines.map((l, i) => (
          <div key={l.key} className="grid items-start gap-2 sm:grid-cols-[1.4fr_1.2fr_9rem_1fr_auto]">
            <PickField label={t.employee} hideLabel={i > 0} value={l.employee} options={employeeOptions} error={errors[`e-${l.key}`]}
              onChange={(v) => update(l.key, { employee: v })} />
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
          <Button variant="secondary" disabled={run.slips.length === 0}
            onClick={() => {
              setDirty(true)
              setLines((ls) => [...ls, { key: lineKey++, employee: '', type: '', amount: '', note: '' }])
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

// ---------------------------------------------------------------- ค่าตั้ง

type AccountKey = 'salary_account' | 'ot_account' | 'sso_expense_account' | 'sso_payable_account' | 'tax_payable_account' | 'pf_expense_account'
  | 'pf_payable_account' | 'loan_account' | 'salary_payable_account'

const ACCOUNT_FIELDS: [AccountKey, keyof typeof texts.payroll.settings.fields, string][] = [
  ['salary_account', 'salary', 'expense'],
  ['ot_account', 'ot', 'expense'],
  ['sso_expense_account', 'ssoExpense', 'expense'],
  ['pf_expense_account', 'pfExpense', 'expense'],
  ['salary_payable_account', 'salaryPayable', 'liability'],
  ['sso_payable_account', 'ssoPayable', 'liability'],
  ['tax_payable_account', 'taxPayable', 'liability'],
  ['pf_payable_account', 'pfPayable', 'liability'],
  ['loan_account', 'loan', 'asset'],
]

export function PayrollSettingsForm({ apiPath, accountsApi, canManage, initial }: { apiPath: string; accountsApi: string; canManage: boolean; initial: PayrollSettings }) {
  const t = texts.payroll.settings
  const f = t.fields
  const readOnly = !canManage
  const [v, setV] = useState(initial)
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState<string | null>(null)
  const [errors, setErrors] = useState<Record<string, string>>({})
  const set = (k: 'sso_rate' | 'sso_floor' | 'sso_ceiling' | 'sso_account_no' | 'sso_branch_no' | 'work_start') => (e: { target: { value: string } }) =>
    setV((s) => ({ ...s, [k]: e.target.value }))

  async function submit(e: FormEvent<HTMLFormElement>) {
    e.preventDefault()
    if (readOnly) return
    const errs: Record<string, string> = {}
    const nums = {} as Record<'sso_rate' | 'sso_floor' | 'sso_ceiling', string>
    for (const k of ['sso_rate', 'sso_floor', 'sso_ceiling'] as const) {
      const n = amountOrZero(v[k])
      if (n === null) errs[k] = t.errors.amount
      else nums[k] = n
    }
    if (!/^([01]\d|2[0-3]):[0-5]\d$/.test(v.work_start)) errs.work_start = t.errors.workStart
    setErrors(errs)
    if (Object.keys(errs).length) return
    setBusy(true)
    setError(null)
    try {
      const body: Record<string, unknown> = { ...nums, sso_account_no: v.sso_account_no.trim(), sso_branch_no: v.sso_branch_no.trim(), work_start: v.work_start,
        late_deduction: v.late_deduction }
      for (const [k] of ACCOUNT_FIELDS) body[`${k}_id`] = orNull(v[k]?.id)
      setV(await apiRequest<PayrollSettings>(apiPath, { method: 'PUT', body }))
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
        {ACCOUNT_FIELDS.map(([k, label, type]) => (
          <ReferenceSelect key={k} label={f[label]} source={accountsApi} params={{ postable: 'true', status: 'active', type }} value={v[k]} disabled={readOnly}
            onChange={(r) => setV((s) => ({ ...s, [k]: r }))} texts={texts.reference} />
        ))}
      </FormSection>
      <FormSection title={t.sections.sso}>
        <TextField label={f.ssoRate} inputMode="decimal" value={v.sso_rate} disabled={readOnly} error={errors.sso_rate} className={numField} onChange={set('sso_rate')} />
        <TextField label={f.ssoAccountNo} value={v.sso_account_no} maxLength={10} inputMode="numeric" disabled={readOnly} onChange={set('sso_account_no')} />
        <TextField label={f.ssoFloor} inputMode="decimal" value={v.sso_floor} disabled={readOnly} error={errors.sso_floor} className={numField} onChange={set('sso_floor')} />
        <TextField label={f.ssoCeiling} inputMode="decimal" value={v.sso_ceiling} disabled={readOnly} error={errors.sso_ceiling} className={numField}
          onChange={set('sso_ceiling')} />
        <TextField label={f.ssoBranchNo} value={v.sso_branch_no} maxLength={6} inputMode="numeric" disabled={readOnly} onChange={set('sso_branch_no')} />
      </FormSection>
      <FormSection title={t.sections.time}>
        <TextField label={f.workStart} type="time" value={v.work_start} disabled={readOnly} error={errors.work_start} onChange={set('work_start')} />
        <div className="flex items-end">
          <Check label={f.lateDeduction} checked={v.late_deduction} disabled={readOnly} onChange={(x) => setV((s) => ({ ...s, late_deduction: x }))} />
        </div>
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
