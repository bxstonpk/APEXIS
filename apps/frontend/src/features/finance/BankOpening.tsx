'use client'

import { CircleAlert, CircleCheck, Plus, Trash2 } from 'lucide-react'
import { useRouter } from 'next/navigation'
import { useEffect, useRef, useState, type FormEvent } from 'react'
import { Button, SelectField, TextField } from '@/components'
import { format, texts } from '@/config'
import { formatAmount, normalizeAmount, toString, toUnits } from '@/features/accounting/money'
import { FormBar, FormNotices, FormSection } from '@/features/forms/FormParts'
import { formatDate } from '@/lib/format'
import { apiRequest, errorMessage } from '@/lib/http'
import { showToast } from '@/lib/toast'
import { focusFirstInvalid, requiredMessage } from '@/lib/validation'
import type { BankOpening } from './reconcile'

/**
 * ยอดยกมาสำหรับกระทบยอดของบัญชีธนาคาร ณ วันเริ่มใช้ระบบ
 * ยอดตามใบแจ้งยอด + รายการค้าง (เงินฝากระหว่างทาง +, เช็คค้างจ่าย −) ต้องเท่ายอดตามบัญชี ณ วันยกมา
 * PUT แทนที่ทั้งก้อน; รายการค้างที่จับคู่แล้ว / มีเดือนที่ปิดหลังวันยกมา = แก้ไม่ได้ (editable = false)
 */

type Kind = 'deposit' | 'payment'
type Item = { key: number; date: string; description: string; reference: string; kind: Kind; amount: string; match: string | null }

let nextKey = 1
const newItem = (p: Partial<Item> = {}): Item => ({ key: nextKey++, date: '', description: '', reference: '', kind: 'payment', amount: '', match: null, ...p })

const signed = (i: Item): bigint => {
  const n = normalizeAmount(i.amount)
  const u = n ? toUnits(n) : 0n
  return i.kind === 'deposit' ? u : -u
}

export function BankOpeningForm({ api, opening, canManage, today }: { api: string; opening: BankOpening | null; canManage: boolean; today: string }) {
  const t = texts.finance.reconcile.opening
  const router = useRouter()
  const formRef = useRef<HTMLFormElement>(null)
  const readOnly = !canManage || (opening !== null && !opening.editable)
  const [date, setDate] = useState(opening?.date ?? today)
  const [statement, setStatement] = useState(opening?.statement_balance ?? '')
  const [items, setItems] = useState<Item[]>(() =>
    (opening?.items ?? []).map((i) =>
      newItem({
        date: i.date,
        description: i.description,
        reference: i.reference,
        kind: toUnits(i.amount) > 0n ? 'deposit' : 'payment',
        amount: toString(toUnits(i.amount) < 0n ? -toUnits(i.amount) : toUnits(i.amount)),
        match: i.match?.date ?? null,
      }),
    ),
  )
  const [book, setBook] = useState<string | null>(opening?.book_balance ?? null)
  const [errors, setErrors] = useState<Record<string, string>>({})
  const [formError, setFormError] = useState<string | null>(null)
  const [busy, setBusy] = useState<'save' | 'delete' | null>(null)

  // ยอดตามบัญชี ณ วันยกมา — โหลดใหม่เมื่อเปลี่ยนวันที่
  useEffect(() => {
    if (!/^\d{4}-\d{2}-\d{2}$/.test(date)) return
    const ctrl = new AbortController()
    apiRequest<{ date: string; book_balance: string }>(`${api}/book-balance?date=${date}`, { signal: ctrl.signal }).then(
      (r) => setBook(r.book_balance),
      () => undefined,
    )
    return () => ctrl.abort()
  }, [api, date])

  const itemsTotal = items.reduce((s, i) => s + signed(i), 0n)
  const adjusted = toUnits(normalizeAmount(statement) ?? '') + itemsTotal
  const diff = book === null ? null : toUnits(book) - adjusted
  const up = (key: number, patch: Partial<Item>) => setItems((xs) => xs.map((x) => (x.key === key ? { ...x, ...patch } : x)))

  function validate() {
    const e: Record<string, string> = {}
    if (!date) e.date = requiredMessage(t.date)
    if (normalizeAmount(statement) === null || statement.trim() === '') e.statement = requiredMessage(t.statementBalance)
    for (const i of items) {
      if (!i.date) e[`date-${i.key}`] = requiredMessage(texts.finance.reconcile.cols.date)
      else if (date && i.date > date) e[`date-${i.key}`] = t.afterDate
      const n = normalizeAmount(i.amount)
      if (!n || toUnits(n) <= 0n) e[`amount-${i.key}`] = t.amountRequired
    }
    setErrors(e)
    return Object.keys(e).length === 0
  }

  async function save(ev: FormEvent<HTMLFormElement>) {
    ev.preventDefault()
    setFormError(null)
    if (!validate()) return focusFirstInvalid(formRef.current)
    setBusy('save')
    try {
      const saved = await apiRequest<BankOpening>(api, {
        method: 'PUT',
        body: {
          date,
          statement_balance: normalizeAmount(statement) || '0',
          items: items.map((i) => ({ date: i.date, description: i.description.trim(), reference: i.reference.trim(), amount: toString(signed(i)) })),
        },
      })
      setBook(saved.book_balance)
      showToast(t.saved)
      router.refresh()
    } catch (err) {
      setFormError(errorMessage(err))
    }
    setBusy(null)
  }

  async function remove() {
    if (!window.confirm(t.deleteConfirm)) return
    setFormError(null)
    setBusy('delete')
    try {
      await apiRequest(api, { method: 'DELETE' })
      showToast(t.deleted)
      router.refresh()
    } catch (err) {
      setFormError(errorMessage(err))
    }
    setBusy(null)
  }

  const cols = texts.finance.reconcile.cols
  return (
    <form ref={formRef} noValidate onSubmit={save} className="flex flex-col gap-6">
      <FormNotices formError={formError} readOnly={readOnly} />
      <FormSection title={t.title}>
        <TextField label={t.date} required type="date" value={date} disabled={readOnly} error={errors.date} onChange={(e) => setDate(e.target.value)} />
        <TextField
          label={t.statementBalance}
          required
          inputMode="decimal"
          autoComplete="off"
          value={statement}
          disabled={readOnly}
          error={errors.statement}
          className="[&_input]:text-right [&_input]:tabular-nums"
          onChange={(e) => setStatement(e.target.value)}
        />
      </FormSection>

      <section aria-labelledby="opening-items" className="flex min-w-0 flex-col gap-3">
        <h2 id="opening-items" className="text-[15px] font-semibold">
          {t.items}
        </h2>
        <div className="overflow-x-auto rounded-(--radius-panel) border border-line bg-surface shadow-card">
          <table className="w-full min-w-[56rem] border-collapse text-sm">
            <thead>
              <tr className="border-b border-line bg-subtle text-left text-[13px] text-ink-muted">
                <th scope="col" className="w-40 px-2 py-2.5 font-medium">
                  {cols.date}
                </th>
                <th scope="col" className="w-56 px-2 py-2.5 font-medium">
                  {t.kind}
                </th>
                <th scope="col" className="px-2 py-2.5 font-medium">
                  {cols.description}
                </th>
                <th scope="col" className="w-36 px-2 py-2.5 font-medium">
                  {cols.reference}
                </th>
                <th scope="col" className="w-40 px-2 py-2.5 text-right font-medium">
                  {cols.amount}
                </th>
                <th scope="col" className="w-12 px-2 py-2.5">
                  <span className="sr-only">{texts.common.delete}</span>
                </th>
              </tr>
            </thead>
            <tbody>
              {items.map((i, idx) => {
                const row = format(t.row, { n: idx + 1 })
                return (
                  <tr key={i.key} className="border-b border-line align-top">
                    <td className="px-2 py-2">
                      <TextField label={`${cols.date} ${row}`} hideLabel type="date" value={i.date} disabled={readOnly} error={errors[`date-${i.key}`]} onChange={(e) => up(i.key, { date: e.target.value })} />
                    </td>
                    <td className="px-2 py-2">
                      <SelectField
                        label={`${t.kind} ${row}`}
                        hideLabel
                        value={i.kind}
                        disabled={readOnly}
                        options={(['payment', 'deposit'] as const).map((k) => ({ value: k, label: t.kinds[k] }))}
                        onChange={(e) => up(i.key, { kind: e.target.value as Kind })}
                      />
                    </td>
                    <td className="px-2 py-2">
                      <TextField label={`${cols.description} ${row}`} hideLabel value={i.description} maxLength={500} disabled={readOnly} onChange={(e) => up(i.key, { description: e.target.value })} />
                      {i.match && <p className="mt-1 text-[12px] text-ink-muted">{format(t.matched, { date: formatDate(i.match) })}</p>}
                    </td>
                    <td className="px-2 py-2">
                      <TextField label={`${cols.reference} ${row}`} hideLabel value={i.reference} maxLength={100} disabled={readOnly} onChange={(e) => up(i.key, { reference: e.target.value })} />
                    </td>
                    <td className="px-2 py-2">
                      <TextField
                        label={`${cols.amount} ${row}`}
                        hideLabel
                        inputMode="decimal"
                        autoComplete="off"
                        value={i.amount}
                        disabled={readOnly}
                        error={errors[`amount-${i.key}`]}
                        className="[&_input]:text-right [&_input]:tabular-nums"
                        onChange={(e) => up(i.key, { amount: e.target.value })}
                      />
                    </td>
                    <td className="px-2 py-2">
                      {!readOnly && (
                        <button
                          type="button"
                          aria-label={format(t.remove, { n: idx + 1 })}
                          onClick={() => setItems((xs) => xs.filter((x) => x.key !== i.key))}
                          className="flex size-10 cursor-pointer items-center justify-center rounded-(--radius-control) text-ink-subtle hover:bg-danger-soft hover:text-danger focus-visible:outline-2 focus-visible:outline-primary"
                        >
                          <Trash2 aria-hidden className="size-4" />
                        </button>
                      )}
                    </td>
                  </tr>
                )
              })}
            </tbody>
          </table>
        </div>
        {!readOnly && (
          <div>
            <Button size="sm" variant="secondary" onClick={() => setItems((xs) => [...xs, newItem({ date })])}>
              <Plus aria-hidden />
              {t.add}
            </Button>
          </div>
        )}
        <dl className="ml-auto grid w-full max-w-md grid-cols-[1fr_auto] gap-x-6 gap-y-1.5 text-sm tabular-nums">
          <dt className="text-ink-muted">{t.adjusted}</dt>
          <dd className="text-right">{formatAmount(adjusted)}</dd>
          <dt className="text-ink-muted">{t.bookBalance}</dt>
          <dd className="text-right">{book === null ? '–' : formatAmount(book)}</dd>
          <dt className="font-semibold">{t.difference}</dt>
          <dd className="text-right font-semibold">{diff === null ? '–' : formatAmount(diff)}</dd>
        </dl>
        {diff !== null && (
          <p className="flex items-center justify-end gap-1.5 text-sm font-medium" aria-live="polite">
            {diff === 0n ? (
              <span className="inline-flex items-center gap-1.5 text-success">
                <CircleCheck aria-hidden className="size-4" />
                {t.balanced}
              </span>
            ) : (
              <span className="inline-flex items-center gap-1.5 text-warning">
                <CircleAlert aria-hidden className="size-4" />
                {texts.errors.opening_does_not_match_the_book_balance}
              </span>
            )}
          </p>
        )}
      </section>

      {!readOnly && (
        <FormBar>
          {opening && (
            <Button variant="danger" loading={busy === 'delete'} loadingText={texts.common.deleting} disabled={busy !== null} onClick={remove}>
              <Trash2 aria-hidden />
              {t.delete}
            </Button>
          )}
          <div className="ml-auto flex gap-2">
            <Button type="submit" loading={busy === 'save'} loadingText={texts.common.saving} disabled={busy !== null || diff !== 0n}>
              {t.save}
            </Button>
          </div>
        </FormBar>
      )}
    </form>
  )
}
