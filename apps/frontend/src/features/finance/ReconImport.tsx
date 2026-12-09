'use client'

import { useRouter } from 'next/navigation'
import { useMemo, useState, type FormEvent } from 'react'
import { Alert, Button, SelectField, TextField } from '@/components'
import { format, texts } from '@/config'
import { formatAmount } from '@/features/accounting/money'
import { formatDate } from '@/lib/format'
import { apiRequest, errorMessage } from '@/lib/http'
import { showToast } from '@/lib/toast'
import { buildStatement, DATE_FORMATS, decodeFile, DEFAULT_FORMAT, parseCsv, reconApi, type ImportFormat } from './reconcile'

const panel = 'rounded-(--radius-panel) border border-line bg-surface shadow-card'
const th = 'px-3 py-2.5 text-left text-[13px] font-medium text-ink-muted whitespace-nowrap'
const PREVIEW = 100

/**
 * นำเข้าไฟล์ CSV ของธนาคาร — อ่านไฟล์ในเบราว์เซอร์ตามรูปแบบที่เลือก (บันทึกรูปแบบไว้ต่อบัญชี) แสดงตัวอย่าง แล้วส่งบรรทัดไป backend
 * บรรทัดที่ซ้ำกับที่นำเข้าแล้วถูกข้ามที่ backend
 */
export function StatementImporter({ companyId, accountId, initialFormat, doneHref }: {
  companyId: string
  accountId: string
  initialFormat: ImportFormat | null
  doneHref: string
}) {
  const t = texts.finance.reconcile
  const p = t.importPage
  const router = useRouter()
  const [fmt, setFmt] = useState<ImportFormat>(initialFormat ?? DEFAULT_FORMAT)
  const [file, setFile] = useState<{ name: string; bytes: ArrayBuffer } | null>(null)
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState<string | null>(null)

  const rows = useMemo(() => (file ? parseCsv(decodeFile(file.bytes, fmt.encoding), fmt.delimiter) : []), [file, fmt.encoding, fmt.delimiter])
  const parsed = useMemo(() => buildStatement(rows, fmt), [rows, fmt])
  const width = rows.reduce((n, r) => Math.max(n, r.length), 0)
  const header = fmt.skip_rows > 0 ? rows[fmt.skip_rows - 1] : undefined
  const columnOptions = (optional: boolean) => [
    ...(optional ? [{ value: '-1', label: p.none }] : []),
    ...Array.from({ length: Math.max(width, 1) }, (_, i) => ({
      value: String(i),
      label: [format(p.column, { n: i + 1 }), header?.[i]].filter(Boolean).join(' · '),
    })),
  ]
  const setNum = (k: keyof ImportFormat) => (e: { target: { value: string } }) => setFmt((f) => ({ ...f, [k]: Number(e.target.value) }))
  const setStr = (k: keyof ImportFormat) => (e: { target: { value: string } }) => setFmt((f) => ({ ...f, [k]: e.target.value }))

  async function submit(e: FormEvent<HTMLFormElement>) {
    e.preventDefault()
    if (!file || parsed.lines.length === 0) {
      setError(p.noLines)
      return
    }
    setBusy(true)
    setError(null)
    try {
      const res = await apiRequest<{ data: { imported: number; skipped: number } }>(reconApi.imports(companyId), {
        method: 'POST',
        body: { cash_account_id: accountId, file_name: file.name, format: fmt, lines: parsed.lines },
      })
      showToast(format(t.toast.imported, { n: res.data.imported, skipped: res.data.skipped }))
      router.push(doneHref)
      router.refresh()
    } catch (err) {
      setError(errorMessage(err))
      setBusy(false)
    }
  }

  return (
    <form noValidate onSubmit={submit} className="flex flex-col gap-5">
      {error && <Alert tone="error">{error}</Alert>}
      <section className={`${panel} grid gap-3 p-5 sm:grid-cols-2 lg:grid-cols-4`}>
        <label className="flex flex-col gap-1.5 text-sm sm:col-span-2">
          <span className="font-medium">{p.file}</span>
          <input
            type="file"
            accept=".csv,.txt,text/csv,text/plain"
            onChange={async (e) => {
              const f = e.target.files?.[0]
              setFile(f ? { name: f.name, bytes: await f.arrayBuffer() } : null)
            }}
            className="text-sm file:mr-3 file:h-9 file:cursor-pointer file:rounded-(--radius-control) file:border file:border-line-strong file:bg-surface file:px-3 file:text-sm hover:file:bg-subtle"
          />
        </label>
        <SelectField label={p.encoding} value={fmt.encoding} onChange={setStr('encoding')}
          options={Object.entries(p.encodings).map(([value, label]) => ({ value, label }))} />
        <SelectField label={p.delimiter} value={fmt.delimiter} onChange={setStr('delimiter')}
          options={[{ value: ',', label: ',' }, { value: ';', label: ';' }, { value: '|', label: '|' }, { value: '\t', label: p.tab }]} />
        <TextField label={p.skipRows} type="number" min={0} max={100} value={String(fmt.skip_rows)}
          onChange={(e) => setFmt((f) => ({ ...f, skip_rows: Math.min(100, Math.max(0, Number(e.target.value) || 0)) }))} />
        <SelectField label={p.dateColumn} value={String(fmt.date_column)} onChange={setNum('date_column')} options={columnOptions(false)} />
        <SelectField label={p.dateFormat} value={fmt.date_format} onChange={setStr('date_format')} options={DATE_FORMATS.map((d) => ({ value: d, label: d }))} />
        <SelectField label={p.descriptionColumn} value={String(fmt.description_column)} onChange={setNum('description_column')} options={columnOptions(true)} />
        <SelectField label={p.referenceColumn} value={String(fmt.reference_column)} onChange={setNum('reference_column')} options={columnOptions(true)} />
        <SelectField label={p.amountMode} value={fmt.amount_mode} onChange={setStr('amount_mode')}
          options={[{ value: 'split', label: p.split }, { value: 'signed', label: p.signed }]} />
        {fmt.amount_mode === 'split' ? (
          <>
            <SelectField label={p.withdrawalColumn} value={String(fmt.withdrawal_column)} onChange={setNum('withdrawal_column')} options={columnOptions(false)} />
            <SelectField label={p.depositColumn} value={String(fmt.deposit_column)} onChange={setNum('deposit_column')} options={columnOptions(false)} />
          </>
        ) : (
          <SelectField label={p.amountColumn} value={String(fmt.amount_column)} onChange={setNum('amount_column')} options={columnOptions(false)} />
        )}
        <SelectField label={p.balanceColumn} value={String(fmt.balance_column)} onChange={setNum('balance_column')} options={columnOptions(true)} />
      </section>

      {file && (
        <section className="flex flex-col gap-3">
          <div className="flex flex-wrap items-baseline gap-x-4 gap-y-1 text-sm">
            <h2 className="text-[15px] font-semibold">{format(p.preview, { n: parsed.lines.length })}</h2>
            {parsed.skipped > 0 && <span className="text-ink-muted">{format(p.skipped, { n: parsed.skipped })}</span>}
            {parsed.errors.length > 0 && <span className="text-danger">{format(p.errors, { n: new Set(parsed.errors.map((x) => x.row)).size })}</span>}
          </div>
          {parsed.errors.length > 0 && (
            <ul className="text-[13px] text-danger">
              {parsed.errors.slice(0, 10).map((x) => (
                <li key={`${x.row}-${x.column}`}>{format(p.errorRow, { row: x.row, column: p.errorColumns[x.column] ?? x.column })}</li>
              ))}
            </ul>
          )}
          <div className={`${panel} max-h-[32rem] overflow-auto`}>
            <table className="w-full border-collapse text-sm">
              <thead className="sticky top-0 bg-subtle">
                <tr className="border-b border-line">
                  <th scope="col" className={th}>{t.cols.date}</th>
                  <th scope="col" className={th}>{t.cols.description}</th>
                  <th scope="col" className={th}>{t.cols.reference}</th>
                  <th scope="col" className={`${th} text-right`}>{t.cols.amount}</th>
                  <th scope="col" className={`${th} text-right`}>{t.cols.balance}</th>
                </tr>
              </thead>
              <tbody>
                {parsed.lines.slice(0, PREVIEW).map((l, i) => (
                  <tr key={i} className="border-b border-line last:border-b-0">
                    <td className="px-3 py-2 whitespace-nowrap">{formatDate(l.date)}</td>
                    <td className="px-3 py-2">{l.description}</td>
                    <td className="px-3 py-2">{l.reference}</td>
                    <td className="px-3 py-2 text-right tabular-nums whitespace-nowrap">{formatAmount(l.amount)}</td>
                    <td className="px-3 py-2 text-right tabular-nums whitespace-nowrap">{l.balance === null ? '' : formatAmount(l.balance)}</td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        </section>
      )}

      <div className="flex justify-end">
        <Button type="submit" loading={busy} loadingText={t.actions.working} disabled={!file || parsed.lines.length === 0 || parsed.errors.length > 0}>
          {p.submit}
        </Button>
      </div>
    </form>
  )
}
