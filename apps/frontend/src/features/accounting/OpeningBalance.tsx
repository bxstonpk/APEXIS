'use client'

import { CircleAlert, CircleCheck, Download, FileUp, Plus, Trash2 } from 'lucide-react'
import { useRouter } from 'next/navigation'
import { useRef, useState, type FormEvent } from 'react'
import { Alert, Button, ReferenceSelect, TextField } from '@/components'
import { format, texts } from '@/config'
import { FormBar, FormNotices, FormSection } from '@/features/forms/FormParts'
import { today } from '@/lib/format'
import { ApiError, apiRequest, errorMessage } from '@/lib/http'
import { showToast } from '@/lib/toast'
import { focusFirstInvalid, requiredMessage } from '@/lib/validation'
import { downloadCsv } from './csv'
import { formatAmount, normalizeAmount, sum, toUnits } from './money'
import { MAX_OPENING_LINES, parseTrialBalanceCsv } from './openingCsv'
import type { Entry, Ref } from './types'

/**
 * งบทดลองยกมา ณ วันเริ่มใช้ระบบ — กรอกเอง (เลือกบัญชี) หรือนำเข้า CSV (รหัสบัญชี, เดบิต, เครดิต, คำอธิบาย)
 * POST /opening-balances สร้างและผ่านรายการทันที — ต้องสมดุล; บรรทัดจาก CSV ส่ง account_code ให้ backend แปลง
 */

/** บรรทัด: account (เลือกเอง) หรือ code (จากไฟล์) อย่างใดอย่างหนึ่ง; fileLine = เลขแถวในไฟล์ */
type Line = { key: number; account: Ref | null; code: string; fileLine?: number; description: string; debit: string; credit: string }
type LineErrors = Partial<Record<'account' | 'amount', string>>

let nextKey = 1
const newLine = (partial: Partial<Line> = {}): Line => ({ key: nextKey++, account: null, code: '', description: '', debit: '', credit: '', ...partial })

/** "line N" ในข้อความ error ของ backend → บรรทัดที่ส่ง */
const LINE = /\bline (\d+)\b/

export function OpeningBalanceForm({ api, defaultJournal }: { api: { openings: string; accounts: string; journals: string }; defaultJournal: Ref | null }) {
  const t = texts.openingBalance
  const tl = texts.entries.lines
  const router = useRouter()
  const formRef = useRef<HTMLFormElement>(null)
  const fileRef = useRef<HTMLInputElement>(null)
  const [journal, setJournal] = useState<Ref | null>(defaultJournal)
  const [head, setHead] = useState({ date: today(), reference: '', description: t.defaultDescription })
  const [lines, setLines] = useState<Line[]>(() => [newLine(), newLine()])
  const [invalidRows, setInvalidRows] = useState<number[]>([])
  const [errors, setErrors] = useState<{ journal?: string; date?: string; lines?: string; byLine: Record<number, LineErrors> }>({ byLine: {} })
  const [formError, setFormError] = useState<string | null>(null)
  const [busy, setBusy] = useState(false)

  const totalDebit = sum(lines.map((l) => l.debit))
  const totalCredit = sum(lines.map((l) => l.credit))
  const diff = totalDebit - totalCredit
  const balanced = diff === 0n && totalDebit > 0n

  const update = (key: number, patch: Partial<Line>) => setLines((ls) => ls.map((l) => (l.key === key ? { ...l, ...patch } : l)))
  const setAmount = (key: number, side: 'debit' | 'credit', raw: string) =>
    update(key, side === 'debit' ? { debit: raw, ...(raw ? { credit: '' } : {}) } : { credit: raw, ...(raw ? { debit: '' } : {}) })
  const tidy = (key: number, side: 'debit' | 'credit', raw: string) => {
    const n = normalizeAmount(raw)
    if (n !== null && n !== raw) update(key, { [side]: n === '0' ? '' : n })
  }

  async function read(file: File) {
    const res = parseTrialBalanceCsv(await file.text())
    setInvalidRows(res.invalid)
    setFormError(null)
    setErrors({ byLine: {} })
    if (res.invalid.length === 0 && res.rows.length > 0)
      setLines(res.rows.map((r) => newLine({ code: r.code, fileLine: r.line, description: r.description, debit: r.debit, credit: r.credit })))
  }

  const used = () => lines.filter((l) => l.account || l.code || l.debit || l.credit || l.description.trim())

  function validate() {
    const byLine: Record<number, LineErrors> = {}
    const rows = used()
    for (const l of rows) {
      const e: LineErrors = {}
      if (!l.account && !l.code) e.account = tl.accountRequired
      const d = normalizeAmount(l.debit)
      const c = normalizeAmount(l.credit)
      if (d === null || c === null || toUnits(d) < 0n || toUnits(c) < 0n) e.amount = tl.invalidAmount
      else if (toUnits(d) > 0n && toUnits(c) > 0n) e.amount = tl.bothSides
      else if (toUnits(d) === 0n && toUnits(c) === 0n) e.amount = tl.amountRequired
      if (e.account || e.amount) byLine[l.key] = e
    }
    const out = {
      journal: journal ? undefined : requiredMessage(texts.entries.fields.journal),
      date: head.date ? undefined : requiredMessage(t.fields.date),
      lines:
        rows.length < 2
          ? tl.minLines
          : rows.length > MAX_OPENING_LINES
            ? format(t.tooMany, { max: MAX_OPENING_LINES })
            : !balanced
              ? format(tl.unbalanced, { amount: formatAmount(diff < 0n ? -diff : diff) })
              : undefined,
      byLine,
    }
    setErrors(out)
    return { ok: !out.journal && !out.date && !out.lines && Object.keys(byLine).length === 0, rows }
  }

  async function submit(e: FormEvent<HTMLFormElement>) {
    e.preventDefault()
    setFormError(null)
    const { ok, rows } = validate()
    if (!ok) return focusFirstInvalid(formRef.current)
    if (!window.confirm(t.confirm)) return
    setBusy(true)
    try {
      const saved = await apiRequest<Entry>(api.openings, {
        method: 'POST',
        body: {
          journal_id: journal!.id,
          date: head.date,
          reference: head.reference.trim(),
          description: head.description.trim(),
          lines: rows.map((l) => ({
            ...(l.account ? { account_id: l.account.id } : { account_code: l.code }),
            description: l.description.trim(),
            debit: normalizeAmount(l.debit) || '0',
            credit: normalizeAmount(l.credit) || '0',
          })),
        },
      })
      showToast(format(t.posted, { no: saved.entry_no ?? '' }))
      router.refresh()
    } catch (err) {
      const m = err instanceof ApiError ? LINE.exec(err.message) : null
      const row = m ? rows[Number(m[1]) - 1] : undefined
      const where = row ? `${format(tl.line, { n: lines.indexOf(row) + 1 })}${row.fileLine ? ` (${t.fileRow} ${row.fileLine})` : ''}: ` : ''
      setFormError(where + errorMessage(err))
      setBusy(false)
    }
  }

  return (
    <form ref={formRef} noValidate onSubmit={submit} className="flex flex-col gap-6">
      <FormNotices formError={formError} readOnly={false} />
      <FormSection title={texts.entries.sections.header}>
        <ReferenceSelect
          label={texts.entries.fields.journal}
          required
          source={api.journals}
          params={{ status: 'active' }}
          value={journal}
          onChange={setJournal}
          error={errors.journal}
          texts={texts.reference}
        />
        <TextField label={t.fields.date} required type="date" value={head.date} error={errors.date} onChange={(e) => setHead((h) => ({ ...h, date: e.target.value }))} />
        <TextField label={texts.entries.fields.reference} value={head.reference} maxLength={100} onChange={(e) => setHead((h) => ({ ...h, reference: e.target.value }))} />
        <TextField label={texts.entries.fields.description} value={head.description} maxLength={500} onChange={(e) => setHead((h) => ({ ...h, description: e.target.value }))} />
      </FormSection>

      <section aria-labelledby="opening-lines" className="flex min-w-0 flex-col gap-3">
        <div className="flex flex-wrap items-center justify-between gap-2">
          <h2 id="opening-lines" className="text-[15px] font-semibold">
            {t.sections.lines}
          </h2>
          <div className="flex flex-wrap gap-2">
            <Button type="button" size="sm" variant="secondary" onClick={() => fileRef.current?.click()}>
              <FileUp aria-hidden />
              {t.import}
            </Button>
            <Button type="button" size="sm" variant="ghost" onClick={() => downloadCsv(t.templateName, [t.header])}>
              <Download aria-hidden />
              {t.template}
            </Button>
            <input
              ref={fileRef}
              type="file"
              accept=".csv,text/csv,text/plain"
              hidden
              aria-label={t.import}
              onChange={(e) => {
                const file = e.target.files?.[0]
                if (file) void read(file)
                e.target.value = ''
              }}
            />
          </div>
        </div>
        {invalidRows.length > 0 && <Alert tone="error">{format(t.invalidRows, { rows: invalidRows.slice(0, 20).join(', ') })}</Alert>}
        <div className="relative overflow-x-auto rounded-(--radius-panel) border border-line bg-surface shadow-card">
          <table className="w-full min-w-[48rem] border-collapse text-sm">
            <thead>
              <tr className="border-b border-line bg-subtle text-left text-[13px] text-ink-muted">
                <th scope="col" className="w-10 px-3 py-2.5 text-center font-medium">
                  #
                </th>
                <th scope="col" className="w-[34%] px-2 py-2.5 font-medium">
                  {tl.account}
                </th>
                <th scope="col" className="px-2 py-2.5 font-medium">
                  {tl.description}
                </th>
                <th scope="col" className="w-36 px-2 py-2.5 text-right font-medium">
                  {tl.debit}
                </th>
                <th scope="col" className="w-36 px-2 py-2.5 text-right font-medium">
                  {tl.credit}
                </th>
                <th scope="col" className="w-12 px-2 py-2.5">
                  <span className="sr-only">{texts.common.delete}</span>
                </th>
              </tr>
            </thead>
            <tbody>
              {lines.map((l, i) => {
                const n = i + 1
                const e = errors.byLine[l.key] ?? {}
                return (
                  <tr key={l.key} className="border-b border-line align-top">
                    <td className="px-3 pt-4 text-center text-[13px] text-ink-subtle tabular-nums">{n}</td>
                    <td className="px-2 py-2">
                      {l.code ? (
                        <div className="flex min-h-10 items-center gap-2">
                          <span className="font-mono text-[13px] tabular-nums">{l.code}</span>
                          <button
                            type="button"
                            onClick={() => update(l.key, { code: '' })}
                            className="cursor-pointer rounded-(--radius-control) px-2 py-1 text-[13px] text-primary hover:bg-neutral-soft focus-visible:outline-2 focus-visible:outline-primary"
                            aria-label={`${t.changeAccount} ${format(tl.line, { n })}`}
                          >
                            {t.changeAccount}
                          </button>
                        </div>
                      ) : (
                        <ReferenceSelect
                          label={`${tl.account} ${format(tl.line, { n })}`}
                          hideLabel
                          source={api.accounts}
                          params={{ postable: 'true', status: 'active' }}
                          value={l.account}
                          onChange={(a) => update(l.key, { account: a })}
                          error={e.account}
                          texts={texts.reference}
                        />
                      )}
                    </td>
                    <td className="px-2 py-2">
                      <TextField
                        label={`${tl.description} ${format(tl.line, { n })}`}
                        hideLabel
                        value={l.description}
                        maxLength={500}
                        onChange={(ev) => update(l.key, { description: ev.target.value })}
                      />
                    </td>
                    {(['debit', 'credit'] as const).map((side) => (
                      <td key={side} className="px-2 py-2">
                        <TextField
                          label={`${side === 'debit' ? tl.debit : tl.credit} ${format(tl.line, { n })}`}
                          hideLabel
                          inputMode="decimal"
                          autoComplete="off"
                          value={l[side]}
                          error={side === 'debit' ? e.amount : undefined}
                          className="[&_input]:text-right [&_input]:tabular-nums"
                          onChange={(ev) => setAmount(l.key, side, ev.target.value)}
                          onBlur={(ev) => tidy(l.key, side, ev.target.value)}
                        />
                      </td>
                    ))}
                    <td className="px-2 py-2">
                      <button
                        type="button"
                        aria-label={format(tl.remove, { n })}
                        disabled={lines.length <= 2}
                        onClick={() => setLines((ls) => ls.filter((x) => x.key !== l.key))}
                        className="flex size-10 cursor-pointer items-center justify-center rounded-(--radius-control) text-ink-subtle hover:bg-danger-soft hover:text-danger focus-visible:outline-2 focus-visible:outline-primary disabled:cursor-not-allowed disabled:opacity-40 disabled:hover:bg-transparent disabled:hover:text-ink-subtle"
                      >
                        <Trash2 aria-hidden className="size-4" />
                      </button>
                    </td>
                  </tr>
                )
              })}
            </tbody>
            <tfoot>
              <tr className="bg-subtle font-semibold">
                <td colSpan={2} className="px-3 py-3">
                  <Button size="sm" variant="secondary" onClick={() => setLines((ls) => [...ls, newLine()])}>
                    <Plus aria-hidden />
                    {tl.add}
                  </Button>
                </td>
                <td className="px-2 py-3 text-right text-[13px] text-ink-muted">{tl.total}</td>
                <td className="px-5 py-3 text-right tabular-nums">{formatAmount(totalDebit)}</td>
                <td className="px-5 py-3 text-right tabular-nums">{formatAmount(totalCredit)}</td>
                <td />
              </tr>
            </tfoot>
          </table>
        </div>
        <div className="flex flex-wrap items-center justify-end gap-3 text-sm" aria-live="polite">
          {balanced ? (
            <span className="inline-flex items-center gap-1.5 font-medium text-success">
              <CircleCheck aria-hidden className="size-4" />
              {tl.balanced}
            </span>
          ) : (
            totalDebit + totalCredit > 0n && (
              <span className="inline-flex items-center gap-1.5 font-medium text-warning">
                <CircleAlert aria-hidden className="size-4" />
                {format(tl.unbalanced, { amount: formatAmount(diff < 0n ? -diff : diff) })}
              </span>
            )
          )}
        </div>
        {errors.lines && (
          <p role="alert" className="text-right text-[13px] text-danger">
            {errors.lines}
          </p>
        )}
      </section>

      <FormBar>
        <div className="ml-auto flex gap-2">
          <Button type="submit" loading={busy} loadingText={texts.entries.actions.posting} disabled={busy}>
            {t.submit}
          </Button>
        </div>
      </FormBar>
    </form>
  )
}
