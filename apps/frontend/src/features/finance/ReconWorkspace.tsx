'use client'

import { FilePlus2, Plus, Trash2, Upload, Wand2, X } from 'lucide-react'
import { useRouter } from 'next/navigation'
import { useEffect, useId, useMemo, useRef, useState, type FormEvent, type ReactNode } from 'react'
import { Alert, Badge, Button, ButtonLink, ReferenceSelect, SelectField, TextField } from '@/components'
import { format, texts } from '@/config'
import { formatAmount, normalizeAmount, toUnits } from '@/features/accounting/money'
import { formatDate, today } from '@/lib/format'
import { apiRequest, errorMessage } from '@/lib/http'
import { showToast } from '@/lib/toast'
import { monthLabel } from './tax'
import {
  accountLabel,
  bookKey,
  canMatch,
  initialPostLine,
  postBody,
  postDifference,
  presetLine,
  postLineValid,
  reconApi,
  selectionTotals,
  type MatchView,
  type PostAccount,
  type PostDefaults,
  type PostLine,
  type ReconTotals,
  type StatementRow,
  type Workspace,
} from './reconcile'

const panel = 'rounded-(--radius-panel) border border-line bg-surface shadow-card'
const th = 'px-3 py-2.5 text-left text-[13px] font-medium text-ink-muted whitespace-nowrap'
const num = 'px-3 py-2 text-right tabular-nums whitespace-nowrap'
const iconBtn =
  'inline-flex size-8 cursor-pointer items-center justify-center rounded-(--radius-control) text-ink-muted hover:bg-subtle focus-visible:ring-2 focus-visible:ring-primary focus-visible:outline-none disabled:opacity-50 [&_svg]:size-4'

/** เรียก API แล้ว refresh หน้า — busy = ชื่อการกระทำที่กำลังทำ */
function useAction() {
  const router = useRouter()
  const [busy, setBusy] = useState<string | null>(null)
  const [error, setError] = useState<string | null>(null)
  async function run(name: string, fn: () => Promise<string | void>) {
    setBusy(name)
    setError(null)
    try {
      const msg = await fn()
      if (msg) showToast(msg)
      router.refresh()
      return true
    } catch (err) {
      setError(errorMessage(err))
      return false
    } finally {
      setBusy(null)
    }
  }
  return { busy, error, run }
}

// ---------- สรุปยอด ----------

/** ยอดสองฝั่งหลังปรับปรุง + ผลต่าง (ใช้ทั้งหน้ากระทบยอดและเอกสารที่ปิดแล้ว) */
export function ReconSummaryPanel({ totals }: { totals: ReconTotals }) {
  const s = texts.finance.reconcile.summary
  const diff = toUnits(totals.difference)
  const row = (label: string, value: string, strong = false) => (
    <div className={`flex items-baseline justify-between gap-4 py-1 ${strong ? 'border-t border-line pt-2 font-semibold' : ''}`}>
      <dt className={strong ? '' : 'text-ink-muted'}>{label}</dt>
      <dd className="tabular-nums">{formatAmount(value)}</dd>
    </div>
  )
  return (
    <section className={`${panel} p-5`}>
      <div className="grid gap-6 text-sm md:grid-cols-2">
        <dl>
          <h2 className="mb-2 text-[15px] font-semibold">{s.bankSide}</h2>
          {row(s.statementBalance, totals.statement_balance)}
          {row(s.depositsInTransit, totals.deposits_in_transit)}
          {row(s.outstandingPayments, totals.outstanding_payments)}
          {row(s.adjustedStatement, totals.adjusted_statement, true)}
        </dl>
        <dl>
          <h2 className="mb-2 text-[15px] font-semibold">{s.bookSide}</h2>
          {row(s.bookBalance, totals.book_balance)}
          {row(s.bankCredits, totals.bank_credits)}
          {row(s.bankDebits, totals.bank_debits)}
          {row(s.adjustedBook, totals.adjusted_book, true)}
        </dl>
      </div>
      <div className="mt-4 flex items-center justify-end gap-3 border-t border-line pt-3 text-sm">
        <span className="text-ink-muted">{s.difference}</span>
        <Badge tone={diff === 0n ? 'success' : 'warning'} dot>
          <span className="tabular-nums">{formatAmount(totals.difference)}</span>
        </Badge>
      </div>
    </section>
  )
}

// ---------- หน้ากระทบยอด ----------

export function ReconWorkspace({ companyId, data, canManage, importHref, docBase, postDefaults }: {
  companyId: string
  /** บัญชีเริ่มต้นของการบันทึกบัญชีจากรายการธนาคาร (ค่าตั้งการเงิน) */
  postDefaults?: PostDefaults
  data: Workspace
  canManage: boolean
  importHref: string
  /** หน้าเอกสารกระทบยอด (ไปต่อหลังปิด) */
  docBase: string
}) {
  const t = texts.finance.reconcile
  const { busy, error, run } = useAction()
  const [stmtSel, setStmtSel] = useState<Set<string>>(new Set())
  const [bookSel, setBookSel] = useState<Set<string>>(new Set())
  const [posting, setPosting] = useState<StatementRow | null>(null)
  const selectedStmt = useMemo(() => data.statement.filter((s) => stmtSel.has(s.id)), [data.statement, stmtSel])
  const selectedBook = useMemo(() => data.book.filter((b) => bookSel.has(bookKey(b))), [data.book, bookSel])
  const totals = selectionTotals(selectedStmt, selectedBook)
  const period = monthLabel(data.period)
  const clear = () => {
    setStmtSel(new Set())
    setBookSel(new Set())
  }
  const toggle = (set: Set<string>, setter: (s: Set<string>) => void, key: string) => {
    const next = new Set(set)
    if (next.has(key)) next.delete(key)
    else next.add(key)
    setter(next)
  }

  const match = () =>
    run('match', async () => {
      await apiRequest(reconApi.matches(companyId), {
        method: 'POST',
        body: {
          cash_account_id: data.cash_account.id,
          statement_line_ids: selectedStmt.map((s) => s.id),
          book_lines: selectedBook.filter((b) => !b.opening_item_id).map((b) => ({ entry_id: b.entry_id, line_no: b.line_no })),
          opening_item_ids: selectedBook.flatMap((b) => (b.opening_item_id ? [b.opening_item_id] : [])),
        },
      })
      clear()
      return t.toast.matched
    })
  const autoMatch = () =>
    run('auto', async () => {
      const res = await apiRequest<{ data: { matched: number } }>(reconApi.autoMatch(companyId), {
        method: 'POST',
        body: { cash_account_id: data.cash_account.id, period: data.period },
      })
      clear()
      return format(t.toast.autoMatched, { n: res.data.matched })
    })
  const unmatch = (m: MatchView) => {
    if (!window.confirm(m.entry ? t.confirm.unmatchEntry : t.confirm.unmatch)) return
    void run(`unmatch-${m.id}`, async () => {
      await apiRequest(`${reconApi.matches(companyId)}/${m.id}`, { method: 'DELETE' })
      return t.toast.unmatched
    })
  }
  const deleteLine = (s: StatementRow) => {
    if (!window.confirm(t.confirm.deleteLine)) return
    void run(`del-${s.id}`, async () => {
      await apiRequest(`${reconApi.lines(companyId)}/${s.id}`, { method: 'DELETE' })
      return t.toast.deleted
    })
  }

  return (
    <div className="flex flex-col gap-5">
      {error && <Alert tone="error">{error}</Alert>}
      <ReconSummaryPanel totals={data.totals} />

      {canManage && (
        <div className={`${panel} flex flex-wrap items-center gap-2 px-4 py-3 print:hidden`}>
          <Button variant="secondary" onClick={() => void autoMatch()} loading={busy === 'auto'} loadingText={t.actions.working} disabled={busy !== null}>
            <Wand2 aria-hidden />
            {t.actions.autoMatch}
          </Button>
          <ButtonLink href={importHref} variant="secondary">
            <Upload aria-hidden />
            {t.actions.import}
          </ButtonLink>
        </div>
      )}

      {canManage && posting && (
        <PostEntryForm key={posting.id} companyId={companyId} line={posting} defaults={postDefaults} onDone={() => setPosting(null)} />
      )}

      <div className="grid min-w-0 gap-5 xl:grid-cols-2">
        <LinesTable
          title={t.statement}
          rows={data.statement}
          rowKey={(s) => s.id}
          selected={stmtSel}
          onToggle={(k) => toggle(stmtSel, setStmtSel, k)}
          selectable={canManage}
          describe={(s) => (
            <>
              {s.description || '–'}
              {(s.reference || !s.imported) && (
                <span className="block text-[12px] text-ink-muted">{[s.reference, !s.imported && t.manual].filter(Boolean).join(' · ')}</span>
              )}
            </>
          )}
          extra={(s) =>
            canManage && !s.match ? (
              <div className="flex items-center justify-end">
                <button
                  type="button"
                  onClick={() => setPosting(s)}
                  disabled={busy !== null}
                  aria-label={`${t.actions.post} ${formatDate(s.date)} ${formatAmount(s.amount)}`}
                  title={t.actions.post}
                  className={`${iconBtn} hover:text-primary`}
                >
                  <FilePlus2 aria-hidden />
                </button>
                {!s.imported && (
                  <button type="button" onClick={() => deleteLine(s)} disabled={busy !== null} aria-label={t.actions.deleteLine} title={t.actions.deleteLine}
                    className={`${iconBtn} hover:text-danger`}>
                    <Trash2 aria-hidden />
                  </button>
                )}
              </div>
            ) : null
          }
        />
        <LinesTable
          title={t.book}
          rows={data.book}
          rowKey={bookKey}
          selected={bookSel}
          onToggle={(k) => toggle(bookSel, setBookSel, k)}
          selectable={canManage}
          describe={(b) => (
            <>
              {b.description || '–'}
              <span className="block font-mono text-[12px] text-ink-muted">{[b.opening_item_id ? t.opening.item : b.entry_no, b.reference].filter(Boolean).join(' · ')}</span>
            </>
          )}
        />
      </div>

      {canManage && <AddLineForm companyId={companyId} accountId={data.cash_account.id} />}
      <MatchesList matches={data.matches} canManage={canManage} busy={busy} onUnmatch={unmatch} />
      {canManage && (
        <CloseForm companyId={companyId} docBase={docBase} accountId={data.cash_account.id} account={accountLabel(data.cash_account)} period={data.period} periodText={period}
          suggested={data.last_imported_balance ?? data.totals.statement_balance} />
      )}

      {totals.count > 0 && (
        <div role="status" className={`${panel} sticky bottom-4 z-10 flex flex-wrap items-center gap-x-6 gap-y-2 px-4 py-3 text-sm print:hidden`}>
          <span className="font-medium">{format(t.selection.count, { n: totals.count })}</span>
          <span>
            <span className="text-ink-muted">{t.selection.statement} </span>
            <span className="tabular-nums">{formatAmount(totals.statement)}</span>
          </span>
          <span>
            <span className="text-ink-muted">{t.selection.book} </span>
            <span className="tabular-nums">{formatAmount(totals.book)}</span>
          </span>
          <span>
            <span className="text-ink-muted">{t.selection.difference} </span>
            <span className={`tabular-nums font-semibold ${totals.difference === 0n ? 'text-success' : 'text-warning'}`}>{formatAmount(totals.difference)}</span>
          </span>
          <div className="ml-auto flex gap-2">
            <Button variant="secondary" onClick={clear} disabled={busy !== null}>
              {t.actions.clear}
            </Button>
            <Button onClick={() => void match()} disabled={!canMatch(selectedStmt, selectedBook) || busy !== null} loading={busy === 'match'}
              loadingText={t.actions.working}>
              {t.actions.match}
            </Button>
          </div>
        </div>
      )}
    </div>
  )
}

type Line = { date: string; amount: string; match: { date: string } | null }

function LinesTable<T extends Line>({
  title,
  rows,
  rowKey,
  selected,
  onToggle,
  selectable,
  describe,
  extra,
}: {
  title: string
  rows: readonly T[]
  rowKey: (r: T) => string
  selected: Set<string>
  onToggle: (key: string) => void
  selectable: boolean
  describe: (r: T) => ReactNode
  extra?: (r: T) => ReactNode
}) {
  const t = texts.finance.reconcile
  const id = useId()
  const total = rows.reduce((acc, r) => acc + toUnits(r.amount), 0n)
  return (
    <section aria-labelledby={id} className="flex min-w-0 flex-col gap-3">
      <div className="flex items-baseline justify-between gap-3">
        <h2 id={id} className="text-[15px] font-semibold">
          {title}
        </h2>
        <span className="text-sm text-ink-muted tabular-nums">
          {rows.length} · {formatAmount(total)}
        </span>
      </div>
      <div className={`${panel} relative max-h-[36rem] overflow-auto`}>
        <table className="w-full border-collapse text-sm">
          <thead className="sticky top-0 bg-subtle">
            <tr className="border-b border-line">
              {selectable && (
                <th scope="col" className={`${th} w-10`}>
                  <span className="sr-only">{t.cols.select}</span>
                </th>
              )}
              <th scope="col" className={th}>{t.cols.date}</th>
              <th scope="col" className={th}>{t.cols.description}</th>
              <th scope="col" className={`${th} text-right`}>{t.cols.amount}</th>
              {extra && <th scope="col" className={`${th} w-20`} />}
            </tr>
          </thead>
          <tbody>
            {rows.length === 0 && (
              <tr>
                <td colSpan={5} className="px-3 py-10 text-center text-ink-muted">{t.noOutstanding}</td>
              </tr>
            )}
            {rows.map((r) => {
              const key = rowKey(r)
              const checked = selected.has(key)
              return (
                <tr key={key} className={`border-b border-line last:border-b-0 ${checked ? 'bg-info-soft' : ''}`}>
                  {selectable && (
                    <td className="px-3 py-2 align-top">
                      {!r.match && (
                        <input type="checkbox" checked={checked} onChange={() => onToggle(key)} aria-label={`${t.cols.select} ${formatDate(r.date)} ${formatAmount(r.amount)}`}
                          className="mt-0.5 size-4 cursor-pointer accent-primary" />
                      )}
                    </td>
                  )}
                  <td className="px-3 py-2 align-top whitespace-nowrap">{formatDate(r.date)}</td>
                  <td className="min-w-0 px-3 py-2 align-top break-words">
                    {describe(r)}
                    {r.match && (
                      <span className="mt-1 block">
                        <Badge tone="info">{format(t.matchedLater, { date: formatDate(r.match.date) })}</Badge>
                      </span>
                    )}
                  </td>
                  <td className={`${num} align-top`}>{formatAmount(r.amount)}</td>
                  {extra && <td className="px-1 py-1 align-top">{extra(r)}</td>}
                </tr>
              )
            })}
          </tbody>
        </table>
      </div>
    </section>
  )
}

function MatchesList({ matches, canManage, busy, onUnmatch }: { matches: MatchView[]; canManage: boolean; busy: string | null; onUnmatch: (m: MatchView) => void }) {
  const t = texts.finance.reconcile
  if (matches.length === 0) return null
  return (
    <details className={`${panel} group`}>
      <summary className="cursor-pointer px-5 py-3 text-[15px] font-semibold select-none">
        {t.matches.title} <span className="font-normal text-ink-muted">({matches.length})</span>
      </summary>
      <ul className="divide-y divide-line border-t border-line">
        {matches.map((m) => {
          const lines: { key: string; side: string; date: string; text: string; amount: string }[] = [
            ...m.statement.map((s) => ({ key: s.id, side: t.selection.statement, date: s.date, text: s.description || s.reference, amount: s.amount })),
            ...m.book.map((b) => ({ key: bookKey(b), side: t.selection.book, date: b.date, text: [b.entry_no, b.description].filter(Boolean).join(' · '), amount: b.amount })),
          ]
          return (
            <li key={m.id} className="flex flex-wrap items-start gap-4 px-5 py-3 text-sm">
              <div className="w-28 shrink-0">
                <div className="whitespace-nowrap">{formatDate(m.date)}</div>
                {m.auto && <Badge tone="neutral">{t.matches.auto}</Badge>}
                {m.entry && <Badge tone="info">{t.matches.entry}</Badge>}
              </div>
              <ul className="min-w-0 flex-1">
                {lines.map((l) => (
                  <li key={l.key} className="flex gap-3">
                    <span className="w-14 shrink-0 text-ink-muted">{l.side}</span>
                    <span className="w-24 shrink-0 whitespace-nowrap">{formatDate(l.date)}</span>
                    <span className="min-w-0 flex-1 truncate" title={l.text}>{l.text || '–'}</span>
                    <span className="tabular-nums">{formatAmount(l.amount)}</span>
                  </li>
                ))}
              </ul>
              {canManage && (
                <Button variant="secondary" size="sm" onClick={() => onUnmatch(m)} disabled={busy !== null} loading={busy === `unmatch-${m.id}`}
                  loadingText={t.actions.working}>
                  {t.actions.unmatch}
                </Button>
              )}
            </li>
          )
        })}
      </ul>
    </details>
  )
}

/** บันทึกบัญชีจากบรรทัดธนาคาร (ค่าธรรมเนียม / ดอกเบี้ย / ภาษีถูกหัก ณ ที่จ่าย) — backend ลงรายการแล้วจับคู่ทันที */
function PostEntryForm({ companyId, line, defaults, onDone }: { companyId: string; line: StatementRow; defaults?: PostDefaults; onDone: () => void }) {
  const t = texts.finance.reconcile
  const tp = t.post
  const headingId = useId()
  const headingRef = useRef<HTMLHeadingElement>(null)
  const { busy, error, run } = useAction()
  const [description, setDescription] = useState(line.description)
  const [lines, setLines] = useState<PostLine[]>([initialPostLine(line.amount, 'l1', defaults)])
  const [seq, setSeq] = useState(2)
  const [submitted, setSubmitted] = useState(false)
  useEffect(() => headingRef.current?.focus(), [])

  const bankIn = toUnits(line.amount) > 0n
  const abs = line.amount.replace(/^-/, '')
  const diff = postDifference(line.amount, lines)
  const update = (key: string, patch: Partial<PostLine>) => setLines((ls) => ls.map((l) => (l.key === key ? { ...l, ...patch } : l)))
  const add = (account?: PostAccount) => {
    setLines((ls) => [...ls, account ? presetLine(`l${seq}`, account, postDifference(line.amount, ls)) : { key: `l${seq}`, account: null, debit: '', credit: '' }])
    setSeq((n) => n + 1)
  }
  const presets = (['fee', 'interest', 'whtReceived'] as const).flatMap((k) => (defaults?.[k] ? [{ key: k, account: defaults[k]! }] : []))
  const sumSide = (side: 'debit' | 'credit') =>
    lines.reduce((acc, l) => acc + toUnits(normalizeAmount(l[side]) ?? '0'), side === 'debit' ? (bankIn ? toUnits(abs) : 0n) : bankIn ? 0n : toUnits(abs))

  async function submit(e: FormEvent<HTMLFormElement>) {
    e.preventDefault()
    setSubmitted(true)
    if (lines.some((l) => { const v = postLineValid(l); return !v.account || !v.amount }) || diff !== 0n) return
    const ok = await run('post', async () => {
      const res = await apiRequest<{ data: { entry_no: string } }>(reconApi.entries(companyId, line.id), { method: 'POST', body: postBody(description, lines) })
      return format(t.toast.posted, { no: res.data.entry_no })
    })
    if (ok) onDone()
  }

  const amountCell = 'px-2 py-2 [&_input]:text-right [&_input]:tabular-nums'
  return (
    <section aria-labelledby={headingId} className={`${panel} print:hidden`}>
      <div className="flex items-start justify-between gap-3 border-b border-line px-5 py-3">
        <div>
          <h2 id={headingId} ref={headingRef} tabIndex={-1} className="text-[15px] font-semibold focus:outline-none">{tp.title}</h2>
          <p className="text-sm text-ink-muted">
            {formatDate(line.date)} · {line.description || line.reference || '–'} · <span className="tabular-nums">{formatAmount(line.amount)}</span>
          </p>
        </div>
        <button type="button" onClick={onDone} aria-label={tp.cancel} title={tp.cancel} className={iconBtn}>
          <X aria-hidden />
        </button>
      </div>
      <form noValidate onSubmit={submit} className="flex flex-col gap-4 p-5">
        {error && <Alert tone="error">{error}</Alert>}
        <TextField label={tp.description} value={description} maxLength={500} onChange={(e) => setDescription(e.target.value)} />
        <div className="relative overflow-x-auto">
          <table className="w-full min-w-[36rem] border-collapse text-sm">
            <thead>
              <tr className="border-b border-line">
                <th scope="col" className={th}>{tp.account}</th>
                <th scope="col" className={`${th} w-40 text-right`}>{tp.debit}</th>
                <th scope="col" className={`${th} w-40 text-right`}>{tp.credit}</th>
                <th scope="col" className={`${th} w-12`}><span className="sr-only">{tp.remove}</span></th>
              </tr>
            </thead>
            <tbody>
              <tr className="border-b border-line bg-subtle">
                <td className="px-3 py-2.5">{tp.bank}</td>
                <td className={`${num}`}>{bankIn ? formatAmount(abs) : ''}</td>
                <td className={`${num}`}>{bankIn ? '' : formatAmount(abs)}</td>
                <td />
              </tr>
              {lines.map((l, i) => {
                const n = i + 1
                const v = postLineValid(l)
                return (
                  <tr key={l.key} className="border-b border-line align-top">
                    <td className="px-2 py-2">
                      <ReferenceSelect label={`${tp.account} ${format(tp.line, { n })}`} hideLabel source={`/companies/${companyId}/accounts`}
                        params={{ postable: 'true', status: 'active' }} value={l.account} onChange={(a) => update(l.key, { account: a })}
                        error={submitted && !v.account ? tp.accountRequired : undefined} texts={texts.reference} />
                    </td>
                    {(['debit', 'credit'] as const).map((side) => (
                      <td key={side} className={amountCell}>
                        <TextField label={`${side === 'debit' ? tp.debit : tp.credit} ${format(tp.line, { n })}`} hideLabel inputMode="decimal" autoComplete="off"
                          value={l[side]} error={side === 'debit' && submitted && !v.amount ? tp.amountInvalid : undefined}
                          onChange={(e) => update(l.key, { [side]: e.target.value })} />
                      </td>
                    ))}
                    <td className="px-1 py-2">
                      {lines.length > 1 && (
                        <button type="button" onClick={() => setLines((ls) => ls.filter((x) => x.key !== l.key))} aria-label={format(tp.remove, { n })}
                          title={format(tp.remove, { n })} className={`${iconBtn} mt-1 hover:text-danger`}>
                          <Trash2 aria-hidden />
                        </button>
                      )}
                    </td>
                  </tr>
                )
              })}
            </tbody>
            <tfoot>
              <tr className="font-semibold">
                <td className="px-3 py-2.5">{tp.total}</td>
                <td className={num}>{formatAmount(sumSide('debit'))}</td>
                <td className={num}>{formatAmount(sumSide('credit'))}</td>
                <td />
              </tr>
            </tfoot>
          </table>
        </div>
        <div className="flex flex-wrap items-center gap-3">
          <Button type="button" variant="secondary" size="sm" onClick={() => add()} disabled={lines.length >= 20}>
            <Plus aria-hidden />
            {tp.addLine}
          </Button>
          {presets.map((p) => (
            <Button key={p.key} type="button" variant="secondary" size="sm" onClick={() => add(p.account)} disabled={lines.length >= 20} title={`${p.account.code} ${p.account.name}`}>
              <Plus aria-hidden />
              {tp.presets[p.key]}
            </Button>
          ))}
          <span role="status" className="text-sm">
            <span className="text-ink-muted">{tp.difference} </span>
            <span className={`font-semibold tabular-nums ${diff === 0n ? 'text-success' : 'text-warning'}`}>{formatAmount(diff < 0n ? -diff : diff)}</span>
            {submitted && diff !== 0n && <span className="ml-2 text-danger">{tp.unbalanced}</span>}
          </span>
          <div className="ml-auto flex gap-2">
            <Button type="button" variant="secondary" onClick={onDone} disabled={busy !== null}>{tp.cancel}</Button>
            <Button type="submit" loading={busy === 'post'} loadingText={t.actions.working}>{tp.submit}</Button>
          </div>
        </div>
      </form>
    </section>
  )
}

/** เพิ่มบรรทัดธนาคารเอง (เช่น ยอดยกมา / รายการที่ไม่มีในไฟล์) */
function AddLineForm({ companyId, accountId }: { companyId: string; accountId: string }) {
  const t = texts.finance.reconcile
  const { busy, error, run } = useAction()
  const empty = { date: today(), direction: 'in', amount: '', description: '', reference: '' }
  const [v, setV] = useState(empty)
  const [amountError, setAmountError] = useState<string>()
  const set = (k: keyof typeof empty) => (e: { target: { value: string } }) => setV((x) => ({ ...x, [k]: e.target.value }))

  async function submit(e: FormEvent<HTMLFormElement>) {
    e.preventDefault()
    const n = normalizeAmount(v.amount)
    if (!n || toUnits(n) <= 0n) {
      setAmountError(t.addLine.amountInvalid)
      return
    }
    setAmountError(undefined)
    const ok = await run('add', async () => {
      await apiRequest(reconApi.lines(companyId), {
        method: 'POST',
        body: { cash_account_id: accountId, date: v.date, amount: v.direction === 'out' ? `-${n}` : n, description: v.description.trim(), reference: v.reference.trim() },
      })
      return t.toast.added
    })
    if (ok) setV({ ...empty, date: v.date })
  }

  return (
    <details className={`${panel} print:hidden`}>
      <summary className="cursor-pointer px-5 py-3 text-[15px] font-semibold select-none">{t.actions.addLine}</summary>
      <form noValidate onSubmit={submit} className="grid gap-3 border-t border-line p-5 sm:grid-cols-3 lg:grid-cols-6">
        {error && (
          <div className="sm:col-span-3 lg:col-span-6">
            <Alert tone="error">{error}</Alert>
          </div>
        )}
        <TextField label={t.cols.date} type="date" required value={v.date} onChange={set('date')} />
        <SelectField label={t.addLine.direction} value={v.direction} onChange={set('direction')}
          options={[{ value: 'in', label: t.addLine.in }, { value: 'out', label: t.addLine.out }]} />
        <TextField label={t.cols.amount} required inputMode="decimal" value={v.amount} error={amountError} onChange={set('amount')} />
        <TextField label={t.cols.description} value={v.description} maxLength={500} onChange={set('description')} className="lg:col-span-2" />
        <TextField label={t.cols.reference} value={v.reference} maxLength={100} onChange={set('reference')} />
        <div className="flex justify-end sm:col-span-3 lg:col-span-6">
          <Button type="submit" loading={busy === 'add'} loadingText={t.actions.working}>
            {t.actions.add}
          </Button>
        </div>
      </form>
    </details>
  )
}

/** ปิดกระทบยอด — ยอดคงเหลือตามใบแจ้งยอดต้องตรงกับผลรวมรายการธนาคาร (backend ตรวจ) */
function CloseForm({ companyId, docBase, accountId, account, period, periodText, suggested }: {
  companyId: string
  docBase: string
  accountId: string
  account: string
  period: string
  periodText: string
  suggested: string
}) {
  const t = texts.finance.reconcile
  const router = useRouter()
  const { busy, error, run } = useAction()
  const [balance, setBalance] = useState(suggested)
  const [balanceError, setBalanceError] = useState<string>()

  async function submit(e: FormEvent<HTMLFormElement>) {
    e.preventDefault()
    const n = normalizeAmount(balance)
    if (n === null || n === '') {
      setBalanceError(t.closeForm.balanceInvalid)
      return
    }
    setBalanceError(undefined)
    if (!window.confirm(format(t.confirm.close, { account, period: periodText }))) return
    let id = ''
    const ok = await run('close', async () => {
      const res = await apiRequest<{ data: { id: string } }>(reconApi.reconciliations(companyId), {
        method: 'POST',
        body: { cash_account_id: accountId, period, statement_balance: n },
      })
      id = res.data.id
      return t.toast.closed
    })
    if (ok && id) router.push(`${docBase}/${id}`)
  }

  return (
    <form noValidate onSubmit={submit} className={`${panel} flex flex-col gap-3 p-5 print:hidden`}>
      <h2 className="text-[15px] font-semibold">{t.actions.close}</h2>
      {error && <Alert tone="error">{error}</Alert>}
      <div className="flex flex-wrap items-end gap-3">
        <TextField label={t.closeForm.balance} required inputMode="decimal" value={balance} error={balanceError} onChange={(e) => setBalance(e.target.value)}
          className="w-72" />
        <Button type="submit" loading={busy === 'close'} loadingText={t.actions.working}>
          {t.actions.close}
        </Button>
      </div>
    </form>
  )
}

// ---------- เอกสารที่ปิดแล้ว ----------

/** เปิดกระทบยอดใหม่ (เฉพาะเดือนล่าสุด — backend ตรวจ) */
export function ReopenButton({ companyId, id, periodText }: { companyId: string; id: string; periodText: string }) {
  const t = texts.finance.reconcile
  const { busy, error, run } = useAction()
  return (
    <div className="flex flex-col gap-2 print:hidden">
      {error && <Alert tone="error">{error}</Alert>}
      <div>
        <Button variant="danger" loading={busy === 'reopen'} loadingText={t.actions.working}
          onClick={() => {
            if (!window.confirm(format(t.confirm.reopen, { period: periodText }))) return
            void run('reopen', async () => {
              await apiRequest(`${reconApi.reconciliations(companyId)}/${id}/reopen`, { method: 'POST', body: {} })
              return t.toast.reopened
            })
          }}>
          {t.actions.reopen}
        </Button>
      </div>
    </div>
  )
}

/** ลบไฟล์ที่นำเข้า (ต้องยังไม่มีรายการที่จับคู่) */
export function DeleteImportButton({ companyId, id, name }: { companyId: string; id: string; name: string }) {
  const t = texts.finance.reconcile
  const { busy, error, run } = useAction()
  return (
    <span className="inline-flex flex-col items-end gap-1">
      <Button variant="secondary" size="sm" loading={busy !== null} loadingText={t.actions.working}
        onClick={() => {
          if (!window.confirm(format(t.confirm.deleteImport, { name }))) return
          void run('delete', async () => {
            await apiRequest(`${reconApi.imports(companyId)}/${id}`, { method: 'DELETE' })
            return t.toast.importDeleted
          })
        }}>
        {t.importPage.deleteImport}
      </Button>
      {error && <span className="text-[12px] text-danger">{error}</span>}
    </span>
  )
}
