import { normalizeAmount, toString, toUnits } from '@/features/accounting/money'
import { parseCsv } from '@/features/finance/reconcile'
import type { CountLine, Ref } from './types'

/** แถวในใบนับที่กำลังแก้ — system = null คือสินค้าที่เพิ่งเพิ่ม (ยอดตามระบบคำนวณตอนบันทึก) */
export type SheetRow = { item: Ref; uom: string; system: string | null; counted: string; cost: string; note: string }

export const sheetRows = (lines: CountLine[]): SheetRow[] =>
  lines.map((l) => ({ item: l.item, uom: l.uom_code, system: l.system_quantity, counted: l.counted_quantity ?? '', cost: l.unit_cost ?? '', note: l.note }))

/** ส่วนต่าง นับได้ - ตามระบบ (ยังไม่นับ / ยังไม่รู้ยอดระบบ / ตัวเลขผิด = null) */
export function difference(r: SheetRow): string | null {
  const c = normalizeAmount(r.counted)
  if (!c || r.system === null) return null
  return toString(toUnits(c) - toUnits(r.system))
}

/** ช่องยอดนับ / ต้นทุน: ว่าง = ถูกต้อง, ต้องเป็นตัวเลขไม่ติดลบ */
export function validQty(raw: string): boolean {
  const v = normalizeAmount(raw)
  return v === '' || (v !== null && toUnits(v) >= 0n)
}

export function countBody(description: string, rows: SheetRow[]) {
  return {
    description: description.trim(),
    lines: rows.map((r) => ({
      item_id: r.item.id,
      counted_quantity: normalizeAmount(r.counted) || null,
      unit_cost: normalizeAmount(r.cost) || null,
      note: r.note.trim(),
    })),
  }
}

/** ใบนับเป็น CSV (รหัส, ชื่อ, หน่วย, ตามระบบ, นับได้, ต้นทุน, หมายเหตุ) — กรอกแล้วนำเข้ากลับได้ */
export function exportRows(header: readonly string[], rows: SheetRow[]): string[][] {
  return [[...header], ...rows.map((r) => [r.item.code, r.item.name, r.uom, r.system ?? '', r.counted, r.cost, r.note])]
}

/**
 * นำเข้ายอดนับจาก CSV — จับคู่ด้วยรหัสสินค้า (ไม่สนตัวพิมพ์) กับแถวที่มีในใบ
 *   - 5 คอลัมน์ขึ้นไป = รูปแบบที่ส่งออก (นับได้ = คอลัมน์ 5, ต้นทุน 6, หมายเหตุ 7)
 *   - น้อยกว่านั้น = รหัส, นับได้[, ต้นทุน[, หมายเหตุ]]
 *   - แถวหัวตาราง / แถวที่ไม่มียอดนับถูกข้าม; ตัวคั่น ; ใช้เมื่อแถวแรกไม่มี ,
 */
export function applyCsv(rows: SheetRow[], text: string): { rows: SheetRow[]; applied: number; unknown: string[]; invalid: number[] } {
  const first = text.split(/\r?\n/, 1)[0] ?? ''
  const data = parseCsv(text, first.includes(',') || !first.includes(';') ? ',' : ';')
  const index = new Map(rows.map((r, i) => [r.item.code.toUpperCase(), i]))
  const next = rows.map((r) => ({ ...r }))
  const unknown: string[] = []
  const invalid: number[] = []
  let applied = 0
  data.forEach((cells, n) => {
    const wide = cells.length >= 5
    const code = (cells[0] ?? '').toUpperCase()
    const [counted = '', cost = '', note] = wide ? [cells[4], cells[5], cells[6]] : [cells[1], cells[2], cells[3]]
    const i = index.get(code)
    if (i === undefined) {
      if (n > 0 && code) unknown.push(cells[0]!)
      return
    }
    if (counted === '') return
    const q = normalizeAmount(counted)
    const c = normalizeAmount(cost)
    if (!q || toUnits(q) < 0n || c === null || (c !== '' && toUnits(c) < 0n)) {
      invalid.push(n + 1)
      return
    }
    next[i] = { ...next[i]!, counted: q, cost: c || next[i]!.cost, note: note ?? next[i]!.note }
    applied++
  })
  return { rows: next, applied, unknown, invalid }
}
