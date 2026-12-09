'use client'

import { useEffect, useRef } from 'react'
import { SelectField, TextField } from '@/components'
import { format, texts } from '@/config'
import { formatAmount, normalizeAmount, toUnits } from '@/features/accounting/money'
import { apiRequest } from '@/lib/http'
import type { DiscountInput } from './calc'
import type { PriceQuote } from './types'

/** ส่วนลดท้ายบิลของฟอร์มขาย: ชนิด (ไม่มี / ร้อยละ / จำนวนเงิน) + ค่า */
export function DiscountFields({ value, onChange, error }: { value: DiscountInput; onChange: (d: DiscountInput) => void; error?: string }) {
  const t = texts.sales.discount
  return (
    <div className="grid grid-cols-[minmax(0,1fr)_8rem] items-start gap-2">
      <SelectField
        label={t.label}
        value={value.kind}
        options={(['none', 'percent', 'amount'] as const).map((k) => ({ value: k, label: t.kinds[k]! }))}
        onChange={(e) => onChange({ kind: e.target.value as DiscountInput['kind'], value: e.target.value === 'none' ? '' : value.value })}
      />
      <TextField
        label={value.kind === 'percent' ? `${t.value} (%)` : t.value}
        inputMode="decimal"
        disabled={value.kind === 'none'}
        value={value.value}
        error={error}
        className="[&_input]:text-right [&_input]:tabular-nums"
        onChange={(e) => onChange({ ...value, value: e.target.value })}
      />
    </div>
  )
}

/** ตรวจส่วนลดก่อนส่ง: ร้อยละ 0 < v ≤ 100, จำนวนเงิน > 0 — คืนข้อความ error หรือ null; exceeds = เกินยอดรวม */
export function discountError(d: DiscountInput, exceeds: boolean): string | null {
  if (d.kind === 'none') return null
  const v = normalizeAmount(d.value)
  if (!v || toUnits(v) <= 0n || (d.kind === 'percent' && toUnits(v) > toUnits('100'))) return texts.sales.discount.invalid
  return exceeds ? texts.sales.discount.exceeds : null
}

/** ค่าที่ส่ง backend: discount_kind + discount_value */
export function discountBody(d: DiscountInput) {
  return d.kind === 'none' ? { discount_kind: 'none' } : { discount_kind: d.kind, discount_value: normalizeAmount(d.value) }
}

/** แถวยอดก่อนส่วนลด / ส่วนลด (แสดงเมื่อมีส่วนลด) — ใช้ใน dl ของยอดรวม */
export function DiscountRows({ subtotal, discount, d }: { subtotal: bigint; discount: bigint; d: DiscountInput }) {
  if (discount <= 0n) return null
  const t = texts.sales.totals
  return (
    <>
      <div className="flex justify-between gap-4">
        <dt className="text-ink-muted">{t.subtotal}</dt>
        <dd className="tabular-nums">{formatAmount(subtotal)}</dd>
      </div>
      <div className="mt-2 flex justify-between gap-4">
        <dt className="text-ink-muted">{d.kind === 'percent' ? format(t.discountPercent, { pct: normalizeAmount(d.value) ?? '' }) : t.discount}</dt>
        <dd className="tabular-nums">−{formatAmount(discount)}</dd>
      </div>
      <div className="mt-2 border-t border-line" />
    </>
  )
}


/**
 * ราคาตามกลุ่มราคา / ราคาเฉพาะลูกค้า: เมื่อเลือกลูกค้า / วันที่ / ราคารวม VAT / สินค้า เปลี่ยน
 * เติมราคาให้บรรทัดที่ยังไม่ได้แก้ราคาเอง (auto) — ไม่มีราคาในทะเบียน = คงค่าเดิม; ไม่มีสิทธิ์ / เรียกไม่สำเร็จ = เงียบ
 */
export function usePriceLookup<L extends { key: number; item: { id: string } | null; unitPrice: string; auto?: boolean }>({
  pricesApi,
  customerId,
  date,
  inclusive,
  lines,
  apply,
  enabled = true,
}: {
  pricesApi: string
  customerId: string | null
  date: string
  inclusive: boolean
  lines: L[]
  apply: (prices: Map<number, string>) => void
  enabled?: boolean
}) {
  const itemKey = lines.map((l) => `${l.key}:${l.item?.id ?? ''}:${l.auto ? 1 : 0}`).join(',')
  const applyRef = useRef(apply)
  applyRef.current = apply
  const linesRef = useRef(lines)
  linesRef.current = lines
  useEffect(() => {
    if (!enabled || !customerId || !date) return
    const targets = linesRef.current.filter((l) => l.item && (l.auto || l.unitPrice.trim() === ''))
    if (targets.length === 0) return
    const ids = [...new Set(targets.map((l) => l.item!.id))]
    let live = true
    const q = new URLSearchParams({ customer_id: customerId, date, price_includes_vat: String(inclusive), item_ids: ids.join(',') })
    apiRequest<PriceQuote[]>(`${pricesApi}/lookup?${q}`)
      .then((quotes) => {
        if (!live) return
        const byItem = new Map(quotes.map((x) => [x.item_id, x.unit_price]))
        const out = new Map<number, string>()
        for (const l of targets) {
          const p = byItem.get(l.item!.id)
          if (p !== undefined) out.set(l.key, p)
        }
        if (out.size) applyRef.current(out)
      })
      .catch(() => undefined)
    return () => {
      live = false
    }
  }, [enabled, pricesApi, customerId, date, inclusive, itemKey])
}
