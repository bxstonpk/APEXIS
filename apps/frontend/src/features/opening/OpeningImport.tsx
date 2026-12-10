'use client'

import { Download, FileUp } from 'lucide-react'
import { useRouter } from 'next/navigation'
import { useRef, useState } from 'react'
import { Alert, Button, ButtonLink, ReferenceSelect, TextField, type RefOption } from '@/components'
import { format, texts } from '@/config'
import { downloadCsv } from '@/features/accounting/csv'
import { formatAmount, toString, toUnits } from '@/features/accounting/money'
import { FormBar, FormSection } from '@/features/forms/FormParts'
import { formatDate, today } from '@/lib/format'
import { ApiError, apiRequest, errorMessage } from '@/lib/http'
import { showToast } from '@/lib/toast'
import { requiredMessage } from '@/lib/validation'
import { MAX_IMPORT, parseOpeningCsv, type OpeningRow } from './csv'

/** item N ในข้อความ error ของ backend → แถวในไฟล์ */
const ITEM = /^item (\d+)\b/

/**
 * นำเข้ายอดยกมาจาก CSV (รหัสคู่ค้า, เลขที่ใบเดิม, วันครบกำหนด, ยอดค้าง, ภาษียังไม่ถึงกำหนด, รายละเอียด)
 * POST importPath {offset_account_id, items[{<code_field>, date, due_date, ...}]} — ทรานแซกชันเดียว ผิดหนึ่งแถว = ไม่บันทึกเลย
 */
export function OpeningImport({
  importPath,
  codeField,
  refField = 'reference',
  partyLabel,
  accountsApi,
  listHref,
}: {
  importPath: string
  codeField: 'customer_code' | 'supplier_code'
  /** supplier_invoice_no = บังคับเลขที่ใบเดิมทุกแถว */
  refField?: 'reference' | 'supplier_invoice_no'
  partyLabel: string
  accountsApi: string
  listHref: string
}) {
  const t = texts.opening
  const f = t.fields
  const im = t.import
  const router = useRouter()
  const fileRef = useRef<HTMLInputElement>(null)
  const [rows, setRows] = useState<OpeningRow[] | null>(null)
  const [invalid, setInvalid] = useState<number[]>([])
  const [date, setDate] = useState(today())
  const [account, setAccount] = useState<RefOption | null>(null)
  const [errors, setErrors] = useState<Record<string, string>>({})
  const [formError, setFormError] = useState<string | null>(null)
  const [busy, setBusy] = useState(false)

  async function read(file: File) {
    const res = parseOpeningCsv(await file.text())
    const noRef = refField === 'supplier_invoice_no' ? res.rows.filter((r) => !r.reference).map((r) => r.line) : []
    setRows(res.rows)
    setInvalid([...res.invalid, ...noRef].sort((a, b) => a - b))
    setFormError(null)
  }

  const total = (rows ?? []).reduce((s, r) => s + toUnits(r.amount), 0n)
  const ready = !!rows?.length && rows.length <= MAX_IMPORT && invalid.length === 0

  async function submit() {
    const errs: Record<string, string> = {}
    if (!date) errs.date = requiredMessage(f.date)
    if (!account) errs.account = requiredMessage(f.offsetAccount)
    setErrors(errs)
    if (Object.keys(errs).length || !ready) return
    setFormError(null)
    setBusy(true)
    try {
      const out = await apiRequest<{ id: string }[]>(importPath, {
        method: 'POST',
        body: {
          offset_account_id: account!.id,
          items: rows!.map((r) => ({
            [codeField]: r.code,
            date,
            due_date: r.dueDate,
            [refField]: r.reference,
            description: r.description,
            amount: r.amount,
            undue_vat: r.undueVat,
          })),
        },
      })
      showToast(format(im.done, { n: out.length }))
      router.push(listHref)
      router.refresh()
    } catch (err) {
      const m = err instanceof ApiError ? ITEM.exec(err.message) : null
      const row = m ? rows![Number(m[1]) - 1] : undefined
      setFormError(row ? `${im.line} ${row.line} (${row.code}): ${errorMessage(err)}` : errorMessage(err))
      setBusy(false)
    }
  }

  return (
    <div className="flex flex-col gap-6">
      {formError && <Alert tone="error">{formError}</Alert>}
      <FormSection title={t.sections.file}>
        <div className="flex flex-wrap gap-2 sm:col-span-2">
          <Button type="button" variant="secondary" onClick={() => fileRef.current?.click()}>
            <FileUp aria-hidden />
            {im.file}
          </Button>
          <Button type="button" variant="ghost" onClick={() => downloadCsv(im.templateName, [[partyLabel, ...im.header.slice(1)]])}>
            <Download aria-hidden />
            {im.template}
          </Button>
          <input
            ref={fileRef}
            type="file"
            accept=".csv,text/csv,text/plain"
            hidden
            aria-label={im.file}
            onChange={(e) => {
              const file = e.target.files?.[0]
              if (file) void read(file)
              e.target.value = ''
            }}
          />
        </div>
        {invalid.length > 0 && (
          <div className="sm:col-span-2">
            <Alert tone="error">{format(im.invalid, { rows: invalid.slice(0, 20).join(', ') })}</Alert>
          </div>
        )}
        {rows && rows.length === 0 && invalid.length === 0 && (
          <div className="sm:col-span-2">
            <Alert tone="error">{im.empty}</Alert>
          </div>
        )}
        {rows && rows.length > MAX_IMPORT && (
          <div className="sm:col-span-2">
            <Alert tone="error">{format(im.tooMany, { max: MAX_IMPORT })}</Alert>
          </div>
        )}
      </FormSection>

      {rows && rows.length > 0 && (
        <FormSection title={format(im.rows, { n: rows.length, total: formatAmount(toString(total)) })}>
          <div className="overflow-x-auto rounded-(--radius-panel) border border-line sm:col-span-2">
            <table className="w-full text-sm">
              <thead className="bg-subtle text-left text-[13px] text-ink-muted">
                <tr>
                  <th className="px-3 py-2 font-medium">{im.line}</th>
                  <th className="px-3 py-2 font-medium">{partyLabel}</th>
                  <th className="px-3 py-2 font-medium">{f.reference}</th>
                  <th className="px-3 py-2 font-medium">{f.dueDate}</th>
                  <th className="px-3 py-2 text-right font-medium">{f.amount}</th>
                  <th className="px-3 py-2 text-right font-medium">{f.undueVat}</th>
                </tr>
              </thead>
              <tbody>
                {rows.slice(0, 200).map((r) => (
                  <tr key={r.line} className="border-t border-line">
                    <td className="px-3 py-2 tabular-nums text-ink-muted">{r.line}</td>
                    <td className="px-3 py-2">{r.code}</td>
                    <td className="px-3 py-2">{r.reference}</td>
                    <td className="whitespace-nowrap px-3 py-2">{formatDate(r.dueDate)}</td>
                    <td className="px-3 py-2 text-right tabular-nums">{formatAmount(r.amount)}</td>
                    <td className="px-3 py-2 text-right tabular-nums">{formatAmount(r.undueVat, { dashZero: true })}</td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
          <TextField label={f.date} required type="date" value={date} error={errors.date} onChange={(e) => setDate(e.target.value)} />
          <ReferenceSelect
            label={f.offsetAccount}
            required
            source={accountsApi}
            params={{ postable: 'true', status: 'active' }}
            value={account}
            onChange={setAccount}
            error={errors.account}
            texts={texts.reference}
          />
        </FormSection>
      )}

      <FormBar>
        <div className="ml-auto flex gap-2">
          <ButtonLink href={listHref} variant="secondary">
            {texts.common.cancel}
          </ButtonLink>
          <Button type="button" loading={busy} loadingText={texts.common.saving} disabled={!ready} onClick={submit}>
            {format(im.submit, { n: rows?.length ?? 0 })}
          </Button>
        </div>
      </FormBar>
    </div>
  )
}
