'use client'

import { useRouter } from 'next/navigation'
import { useRef, useState, type FormEvent } from 'react'
import { Alert, Button, ButtonLink, ReferenceSelect, TextField, type RefOption } from '@/components'
import { format, texts } from '@/config'
import { normalizeAmount, toUnits } from '@/features/accounting/money'
import { FormBar, FormSection } from '@/features/forms/FormParts'
import { today } from '@/lib/format'
import { apiRequest, errorMessage } from '@/lib/http'
import { showToast } from '@/lib/toast'
import { focusFirstInvalid, requiredMessage } from '@/lib/validation'

/** ฝั่งของยอดยกมา: ลูกหนี้ (customer_id, reference ไม่บังคับ) / เจ้าหนี้ (supplier_id, supplier_invoice_no บังคับ) */
export type OpeningParty = { field: 'customer_id' | 'supplier_id'; label: string; api: string; refField?: 'reference' | 'supplier_invoice_no' }

/**
 * ลูกหนี้ / เจ้าหนี้ยกมาหนึ่งใบ — ใบที่ค้าง ณ วันเริ่มใช้ระบบ (ลงบัญชีคู่กับบัญชีที่เลือก, รับ / จ่ายชำระที่แอปการเงิน)
 * POST apiPath {party_id, date, due_date, reference | supplier_invoice_no, description, amount, undue_vat, offset_account_id}
 */
export function OpeningForm({ apiPath, party, accountsApi, docsPath, listHref }: { apiPath: string; party: OpeningParty; accountsApi: string; docsPath: string; listHref: string }) {
  const t = texts.opening
  const f = t.fields
  const router = useRouter()
  const formRef = useRef<HTMLFormElement>(null)
  const [partyRef, setPartyRef] = useState<RefOption | null>(null)
  const [account, setAccount] = useState<RefOption | null>(null)
  const [s, setS] = useState({ date: today(), dueDate: '', reference: '', description: '', amount: '', undueVat: '' })
  const [errors, setErrors] = useState<Record<string, string>>({})
  const [formError, setFormError] = useState<string | null>(null)
  const [busy, setBusy] = useState(false)
  const set = (p: Partial<typeof s>) => setS((cur) => ({ ...cur, ...p }))
  const refField = party.refField ?? 'reference'
  const refRequired = refField === 'supplier_invoice_no'

  async function submit(e: FormEvent<HTMLFormElement>) {
    e.preventDefault()
    setFormError(null)
    const errs: Record<string, string> = {}
    if (!partyRef) errs.party = requiredMessage(party.label)
    if (!account) errs.account = requiredMessage(f.offsetAccount)
    if (!s.date) errs.date = requiredMessage(f.date)
    if (!s.dueDate) errs.dueDate = requiredMessage(f.dueDate)
    if (refRequired && !s.reference.trim()) errs.reference = requiredMessage(f.reference)
    const amount = normalizeAmount(s.amount)
    const undue = normalizeAmount(s.undueVat)
    if (!amount || toUnits(amount) <= 0n) errs.amount = t.errors.amount
    else if (undue === null || toUnits(undue) < 0n || toUnits(undue) >= toUnits(amount)) errs.undueVat = t.errors.undueVat
    setErrors(errs)
    if (Object.keys(errs).length) return focusFirstInvalid(formRef.current)
    setBusy(true)
    try {
      const saved = await apiRequest<{ id: string; document_no: string }>(apiPath, {
        method: 'POST',
        body: {
          [party.field]: partyRef!.id,
          date: s.date,
          due_date: s.dueDate,
          [refField]: s.reference.trim(),
          description: s.description.trim(),
          amount,
          undue_vat: undue || '0',
          offset_account_id: account!.id,
        },
      })
      showToast(format(t.posted, { no: saved.document_no }))
      router.push(`${docsPath}/${saved.id}`)
      router.refresh()
    } catch (err) {
      setFormError(errorMessage(err))
      setBusy(false)
    }
  }

  return (
    <form ref={formRef} noValidate onSubmit={submit} className="flex flex-col gap-6">
      {formError && <Alert tone="error">{formError}</Alert>}
      <FormSection title={t.sections.doc}>
        <ReferenceSelect
          label={party.label}
          required
          source={party.api}
          params={{ status: 'active' }}
          value={partyRef}
          onChange={setPartyRef}
          error={errors.party}
          texts={texts.reference}
          className="sm:col-span-2"
        />
        <TextField label={f.date} required type="date" value={s.date} error={errors.date} onChange={(e) => set({ date: e.target.value })} />
        <TextField label={f.dueDate} required type="date" value={s.dueDate} error={errors.dueDate} onChange={(e) => set({ dueDate: e.target.value })} />
        <TextField label={f.reference} required={refRequired} value={s.reference} error={errors.reference} maxLength={100} onChange={(e) => set({ reference: e.target.value })} />
        <TextField label={f.description} value={s.description} maxLength={500} onChange={(e) => set({ description: e.target.value })} />
      </FormSection>
      <FormSection title={t.sections.amounts}>
        <TextField
          label={f.amount}
          required
          inputMode="decimal"
          value={s.amount}
          error={errors.amount}
          className="[&_input]:text-right [&_input]:tabular-nums"
          onChange={(e) => set({ amount: e.target.value })}
        />
        <TextField
          label={f.undueVat}
          inputMode="decimal"
          value={s.undueVat}
          error={errors.undueVat}
          className="[&_input]:text-right [&_input]:tabular-nums"
          onChange={(e) => set({ undueVat: e.target.value })}
        />
        <ReferenceSelect
          label={f.offsetAccount}
          required
          source={accountsApi}
          params={{ postable: 'true', status: 'active' }}
          value={account}
          onChange={setAccount}
          error={errors.account}
          texts={texts.reference}
          className="sm:col-span-2"
        />
      </FormSection>
      <FormBar>
        <div className="ml-auto flex gap-2">
          <ButtonLink href={listHref} variant="secondary">
            {texts.common.cancel}
          </ButtonLink>
          <Button type="submit" loading={busy} loadingText={texts.common.saving}>
            {t.create}
          </Button>
        </div>
      </FormBar>
    </form>
  )
}
