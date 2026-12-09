'use client'

import { useRouter } from 'next/navigation'
import { useRef, useState, type FormEvent } from 'react'
import { Alert, Button, ButtonLink, TextField } from '@/components'
import { format, texts } from '@/config'
import { formatAmount, normalizeAmount, toUnits } from '@/features/accounting/money'
import { FormBar, FormSection } from '@/features/forms/FormParts'
import { lineAmounts } from '@/features/sales/calc'
import { today } from '@/lib/format'
import { apiRequest, errorMessage } from '@/lib/http'
import { showToast } from '@/lib/toast'
import { focusFirstInvalid, requiredMessage } from '@/lib/validation'
import type { PurchaseOrder } from './types'

/** ข้อมูลที่ส่งเมื่อบันทึกมัดจำ — POST /supplier-deposits */
export function depositPayload(
  orderId: string,
  h: { supplierDocNo: string; supplierDocDate: string; date: string; amount: string; inclusive: boolean; description: string; taxInvoiceNo: string; taxInvoiceDate: string },
): Record<string, unknown> {
  const body: Record<string, unknown> = {
    order_id: orderId,
    supplier_invoice_no: h.supplierDocNo.trim(),
    invoice_date: h.supplierDocDate || h.date,
    date: h.date,
    amount: normalizeAmount(h.amount),
    price_includes_vat: h.inclusive,
    description: h.description.trim(),
  }
  if (h.taxInvoiceNo.trim()) {
    body.tax_invoice_no = h.taxInvoiceNo.trim()
    body.tax_invoice_date = h.taxInvoiceDate || h.supplierDocDate || h.date
  }
  return body
}

/**
 * มัดจำจ่ายผู้ขายตามใบสั่งซื้อ / ใบสั่งจ้างที่อนุมัติแล้ว — ผู้ขาย / อัตรา VAT ตามใบสั่ง
 * บันทึก = ตั้งเจ้าหนี้; จ่ายเงินที่แอปการเงิน แล้วจึงหักในซื้อสินค้า / ซื้อบริการได้
 */
export function SupplierDepositForm({ order, apiPath, docsPath, orderHref }: { order: PurchaseOrder; apiPath: string; docsPath: string; orderHref: string }) {
  const t = texts.purchasing
  const f = t.deposits.fields
  const ff = t.fulfil
  const router = useRouter()
  const formRef = useRef<HTMLFormElement>(null)
  const [head, setHead] = useState({
    supplierDocNo: '',
    supplierDocDate: today(),
    date: today(),
    amount: '',
    inclusive: order.price_includes_vat,
    description: '',
    taxInvoiceNo: '',
    taxInvoiceDate: '',
  })
  const [errors, setErrors] = useState<Record<string, string>>({})
  const [error, setError] = useState<string | null>(null)
  const [busy, setBusy] = useState(false)
  const set = (k: keyof typeof head) => (e: { target: { value: string } }) => setHead((h) => ({ ...h, [k]: e.target.value }))
  const amounts = lineAmounts('1', normalizeAmount(head.amount) ?? '0', order.vat_rate, head.inclusive)

  async function submit(e: FormEvent<HTMLFormElement>) {
    e.preventDefault()
    const errs: Record<string, string> = {}
    if (!head.supplierDocNo.trim()) errs.supplierDocNo = requiredMessage(f.supplierDocNo)
    if (!head.date) errs.date = requiredMessage(ff.postingDate)
    const n = normalizeAmount(head.amount)
    if (!n || toUnits(n) <= 0n) errs.amount = t.deposits.amountInvalid
    setErrors(errs)
    if (Object.keys(errs).length) return focusFirstInvalid(formRef.current)
    setBusy(true)
    setError(null)
    try {
      const saved = await apiRequest<{ id: string; document_no: string }>(apiPath, { method: 'POST', body: depositPayload(order.id, head) })
      showToast(format(texts.sales.toast.posted, { no: saved.document_no }))
      router.push(`${docsPath}/${saved.id}`)
      router.refresh()
    } catch (err) {
      setError(errorMessage(err))
      setBusy(false)
    }
  }

  return (
    <form ref={formRef} noValidate onSubmit={submit} className="flex flex-col gap-6">
      {error && <Alert tone="error">{error}</Alert>}
      <FormSection title={texts.sales.sections.header}>
        <TextField label={f.supplierDocNo} required value={head.supplierDocNo} maxLength={50} error={errors.supplierDocNo} onChange={set('supplierDocNo')} />
        <TextField label={f.supplierDocDate} type="date" value={head.supplierDocDate} onChange={set('supplierDocDate')} />
        <TextField label={ff.postingDate} required type="date" value={head.date} error={errors.date} onChange={set('date')} />
        <TextField
          label={f.amount}
          required
          inputMode="decimal"
          value={head.amount}
          error={errors.amount}
          className="[&_input]:text-right [&_input]:tabular-nums"
          onChange={set('amount')}
        />
        <TextField label={ff.taxInvoiceNo} value={head.taxInvoiceNo} maxLength={50} onChange={set('taxInvoiceNo')} />
        <TextField label={ff.taxInvoiceDate} type="date" value={head.taxInvoiceDate} disabled={!head.taxInvoiceNo.trim()} onChange={set('taxInvoiceDate')} />
        <TextField label={texts.sales.fields.description} value={head.description} maxLength={500} className="sm:col-span-2" onChange={set('description')} />
        {toUnits(order.vat_rate) > 0n && (
          <label className="flex cursor-pointer items-start gap-3 sm:col-span-2">
            <input
              type="checkbox"
              checked={head.inclusive}
              onChange={(e) => setHead((h) => ({ ...h, inclusive: e.target.checked }))}
              className="mt-0.5 size-4 accent-primary"
            />
            <span className="block text-sm font-medium">{texts.sales.fields.priceIncludesVat}</span>
          </label>
        )}
      </FormSection>

      <div className="flex justify-end">
        <dl aria-live="polite" className="w-full max-w-sm rounded-(--radius-panel) border border-line bg-surface p-4 text-sm shadow-card">
          <div className="flex justify-between gap-4">
            <dt className="text-ink-muted">{f.base}</dt>
            <dd className="tabular-nums">{formatAmount(amounts.net)}</dd>
          </div>
          <div className="mt-2 flex justify-between gap-4">
            <dt className="text-ink-muted">{format(texts.sales.totals.vat, { rate: order.vat_rate })}</dt>
            <dd className="tabular-nums">{formatAmount(amounts.vat)}</dd>
          </div>
          <div className="mt-2 flex justify-between gap-4 border-t border-line pt-2 font-semibold">
            <dt>{f.gross}</dt>
            <dd className="tabular-nums">{formatAmount(amounts.gross)}</dd>
          </div>
        </dl>
      </div>

      <FormBar>
        <div className="ml-auto flex gap-2">
          <ButtonLink href={orderHref} variant="secondary">
            {texts.common.cancel}
          </ButtonLink>
          <Button type="submit" loading={busy} loadingText={texts.common.saving}>
            {t.deposits.create}
          </Button>
        </div>
      </FormBar>
    </form>
  )
}
