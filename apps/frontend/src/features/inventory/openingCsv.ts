import { normalizeAmount, toUnits } from '@/features/accounting/money'
import { parseCsv } from '@/features/finance/reconcile'

/** นำเข้าสินค้ายกมาได้ครั้งละไม่เกินนี้ (ตรงกับ backend MaxOpeningImport) */
export const MAX_STOCK_IMPORT = 500

/** แถวที่อ่านได้: line = เลขแถวในไฟล์ (นับ 1) */
export type StockOpeningRow = { line: number; item: string; warehouse: string; quantity: string; unitCost: string }

/**
 * อ่านสินค้ายกมา: รหัสสินค้า, รหัสคลัง, จำนวน (> 0), ต้นทุนต่อหน่วย (≥ 0) — คั่นด้วย , หรือ ;
 * แถวแรกที่จำนวนไม่ใช่ตัวเลขถือเป็นหัวตาราง; แถวที่ผิด = invalid (เลขแถว)
 */
export function parseStockOpeningCsv(text: string): { rows: StockOpeningRow[]; invalid: number[] } {
  const first = text.replace(/^﻿/, '').split(/\r?\n/, 1)[0] ?? ''
  const data = parseCsv(text, first.includes(',') || !first.includes(';') ? ',' : ';')
  const rows: StockOpeningRow[] = []
  const invalid: number[] = []
  data.forEach((cells, n) => {
    const [item = '', warehouse = '', qtyRaw = '', costRaw = ''] = cells.map((c) => c.trim())
    const quantity = normalizeAmount(qtyRaw)
    if (n === 0 && quantity === null) return // หัวตาราง
    const unitCost = normalizeAmount(costRaw)
    if (!item || !warehouse || !quantity || toUnits(quantity) <= 0n || !unitCost || toUnits(unitCost) < 0n) {
      invalid.push(n + 1)
      return
    }
    rows.push({ line: n + 1, item, warehouse, quantity, unitCost })
  })
  return { rows, invalid }
}

/** มูลค่ารวม (หน่วยย่อย 10^6): จำนวน × ต้นทุน — ตัดเศษเกินสเกลทิ้ง */
export function stockValue(rows: readonly StockOpeningRow[]): bigint {
  return rows.reduce((s, r) => s + (toUnits(r.quantity) * toUnits(r.unitCost)) / 1_000_000n, 0n)
}
