'use client'

import { Download, FileUp } from 'lucide-react'
import { useRouter } from 'next/navigation'
import { useRef, useState } from 'react'
import { Alert, Button, ButtonLink, TextField } from '@/components'
import { format, texts } from '@/config'
import { downloadCsv } from '@/features/accounting/csv'
import { formatAmount, toString } from '@/features/accounting/money'
import { FormBar, FormSection } from '@/features/forms/FormParts'
import { today } from '@/lib/format'
import { ApiError, apiRequest, errorMessage } from '@/lib/http'
import { showToast } from '@/lib/toast'
import { requiredMessage } from '@/lib/validation'
import { MAX_STOCK_IMPORT, parseStockOpeningCsv, stockValue, type StockOpeningRow } from './openingCsv'

/** item N ในข้อความ error ของ backend → แถวในไฟล์ */
const ITEM = /^item (\d+)\b/

/**
 * นำเข้าสินค้ายกมาจาก CSV (รหัสสินค้า, รหัสคลัง, จำนวน, ต้นทุนต่อหน่วย)
 * POST {importPath} {date, items[{item_code, warehouse_code, quantity, unit_cost}]} — ผ่านเอกสารยกมาคลังละใบ ใน transaction เดียว
 */
export function StockOpeningImport({ importPath, listHref }: { importPath: string; listHref: string }) {
  const t = texts.inventory.documents
  const im = t.openingImport
  const router = useRouter()
  const fileRef = useRef<HTMLInputElement>(null)
  const [rows, setRows] = useState<StockOpeningRow[] | null>(null)
  const [invalid, setInvalid] = useState<number[]>([])
  const [date, setDate] = useState(today())
  const [description, setDescription] = useState('')
  const [dateError, setDateError] = useState<string>()
  const [formError, setFormError] = useState<string | null>(null)
  const [busy, setBusy] = useState(false)

  async function read(file: File) {
    const res = parseStockOpeningCsv(await file.text())
    setRows(res.rows)
    setInvalid(res.invalid)
    setFormError(null)
  }

  const ready = !!rows?.length && rows.length <= MAX_STOCK_IMPORT && invalid.length === 0

  async function submit() {
    setDateError(date ? undefined : requiredMessage(t.fields.date))
    if (!date || !ready) return
    setFormError(null)
    setBusy(true)
    try {
      const out = await apiRequest<{ id: string }[]>(importPath, {
        method: 'POST',
        body: {
          date,
          description: description.trim(),
          items: rows!.map((r) => ({ item_code: r.item, warehouse_code: r.warehouse, quantity: r.quantity, unit_cost: r.unitCost })),
        },
      })
      showToast(format(im.done, { n: out.length }))
      router.push(listHref)
      router.refresh()
    } catch (err) {
      const m = err instanceof ApiError ? ITEM.exec(err.message) : null
      const row = m ? rows![Number(m[1]) - 1] : undefined
      setFormError(row ? `${im.line} ${row.line} (${row.item} · ${row.warehouse}): ${errorMessage(err)}` : errorMessage(err))
      setBusy(false)
    }
  }

  return (
    <div className="flex flex-col gap-6">
      {formError && <Alert tone="error">{formError}</Alert>}
      <FormSection title={im.file}>
        <div className="flex flex-wrap gap-2 sm:col-span-2">
          <Button type="button" variant="secondary" onClick={() => fileRef.current?.click()}>
            <FileUp aria-hidden />
            {im.file}
          </Button>
          <Button type="button" variant="ghost" onClick={() => downloadCsv(im.templateName, [im.header])}>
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
        {rows && rows.length > MAX_STOCK_IMPORT && (
          <div className="sm:col-span-2">
            <Alert tone="error">{format(im.tooMany, { max: MAX_STOCK_IMPORT })}</Alert>
          </div>
        )}
      </FormSection>

      {rows && rows.length > 0 && (
        <FormSection title={format(im.rows, { n: rows.length, total: formatAmount(toString(stockValue(rows))) })}>
          <div className="overflow-x-auto rounded-(--radius-panel) border border-line sm:col-span-2">
            <table className="w-full text-sm">
              <thead className="bg-subtle text-left text-[13px] text-ink-muted">
                <tr>
                  <th className="px-3 py-2 font-medium">{im.line}</th>
                  <th className="px-3 py-2 font-medium">{t.lines.item}</th>
                  <th className="px-3 py-2 font-medium">{im.warehouse}</th>
                  <th className="px-3 py-2 text-right font-medium">{t.lines.quantity}</th>
                  <th className="px-3 py-2 text-right font-medium">{t.lines.unitCost}</th>
                </tr>
              </thead>
              <tbody>
                {rows.slice(0, 200).map((r) => (
                  <tr key={r.line} className="border-t border-line">
                    <td className="px-3 py-2 tabular-nums text-ink-muted">{r.line}</td>
                    <td className="px-3 py-2 font-mono text-[13px]">{r.item}</td>
                    <td className="px-3 py-2 font-mono text-[13px]">{r.warehouse}</td>
                    <td className="px-3 py-2 text-right tabular-nums">{r.quantity}</td>
                    <td className="px-3 py-2 text-right tabular-nums">{formatAmount(r.unitCost)}</td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
          <TextField label={t.fields.date} required type="date" value={date} error={dateError} onChange={(e) => setDate(e.target.value)} />
          <TextField label={t.fields.description} value={description} maxLength={500} onChange={(e) => setDescription(e.target.value)} />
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
