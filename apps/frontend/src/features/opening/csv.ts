import { normalizeAmount, toUnits } from '@/features/accounting/money'
import { parseCsv } from '@/features/finance/reconcile'

/** นำเข้ายอดยกมาได้ครั้งละไม่เกินนี้ (ตรงกับ backend MaxOpeningImport) */
export const MAX_IMPORT = 500

/** แถวที่อ่านได้: line = เลขแถวในไฟล์ (นับ 1) */
export type OpeningRow = { line: number; code: string; reference: string; dueDate: string; amount: string; undueVat: string; description: string }

/**
 * วันที่ในไฟล์: YYYY-MM-DD หรือ D/M/YYYY (ปี พ.ศ. > 2400 แปลงเป็น ค.ศ.) → YYYY-MM-DD; อ่านไม่ได้ = null
 */
export function parseDate(raw: string): string | null {
  const s = raw.trim()
  let y: number, m: number, d: number
  let iso = /^(\d{4})-(\d{1,2})-(\d{1,2})$/.exec(s)
  if (iso) [y, m, d] = [Number(iso[1]), Number(iso[2]), Number(iso[3])]
  else {
    iso = /^(\d{1,2})\/(\d{1,2})\/(\d{4})$/.exec(s)
    if (!iso) return null
    ;[d, m, y] = [Number(iso[1]), Number(iso[2]), Number(iso[3])]
  }
  if (y > 2400) y -= 543
  const dt = new Date(Date.UTC(y, m - 1, d))
  if (dt.getUTCFullYear() !== y || dt.getUTCMonth() !== m - 1 || dt.getUTCDate() !== d) return null
  return `${y}-${String(m).padStart(2, '0')}-${String(d).padStart(2, '0')}`
}

/**
 * อ่านไฟล์ยอดยกมา: รหัสคู่ค้า, เลขที่ใบเดิม, วันครบกำหนด, ยอดค้าง (รวม VAT), ภาษียังไม่ถึงกำหนด, รายละเอียด
 * คั่นด้วย , หรือ ; — แถวแรกที่ยอดเงินไม่ใช่ตัวเลขถือเป็นหัวตาราง; แถวที่ผิด = invalid (เลขแถว)
 */
export function parseOpeningCsv(text: string): { rows: OpeningRow[]; invalid: number[] } {
  const first = text.replace(/^﻿/, '').split(/\r?\n/, 1)[0] ?? ''
  const data = parseCsv(text, first.includes(',') || !first.includes(';') ? ',' : ';')
  const rows: OpeningRow[] = []
  const invalid: number[] = []
  data.forEach((cells, n) => {
    const [code = '', reference = '', due = '', amountRaw = '', undueRaw = '', description = ''] = cells
    const amount = normalizeAmount(amountRaw)
    if (n === 0 && amount === null) return // หัวตาราง
    const undueVat = normalizeAmount(undueRaw)
    const dueDate = parseDate(due)
    if (!code || !dueDate || !amount || toUnits(amount) <= 0n || undueVat === null || toUnits(undueVat) < 0n || toUnits(undueVat) >= toUnits(amount)) {
      invalid.push(n + 1)
      return
    }
    rows.push({ line: n + 1, code, reference, dueDate, amount, undueVat: undueVat || '0', description })
  })
  return { rows, invalid }
}
