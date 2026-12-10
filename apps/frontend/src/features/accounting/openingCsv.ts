import { parseCsv } from '@/features/finance/reconcile'
import { normalizeAmount, toUnits } from './money'

/** บรรทัดงบทดลองยกมาสูงสุด (ตรงกับ backend MaxLines) */
export const MAX_OPENING_LINES = 500

/** แถวที่อ่านได้: line = เลขแถวในไฟล์ (นับ 1); debit / credit อย่างใดอย่างหนึ่ง > 0 */
export type TrialBalanceRow = { line: number; code: string; debit: string; credit: string; description: string }

/**
 * อ่านงบทดลองยกมา: รหัสบัญชี, เดบิต, เครดิต, คำอธิบาย — คั่นด้วย , หรือ ;
 * แถวแรกที่เดบิตและเครดิตไม่ใช่ตัวเลขถือเป็นหัวตาราง; แถวที่ไม่มีรหัส / ไม่มียอด / มียอดทั้งสองด้าน = invalid (เลขแถว)
 */
export function parseTrialBalanceCsv(text: string): { rows: TrialBalanceRow[]; invalid: number[] } {
  const first = text.replace(/^﻿/, '').split(/\r?\n/, 1)[0] ?? ''
  const data = parseCsv(text, first.includes(',') || !first.includes(';') ? ',' : ';')
  const rows: TrialBalanceRow[] = []
  const invalid: number[] = []
  data.forEach((cells, n) => {
    const [code = '', debitRaw = '', creditRaw = '', description = ''] = cells.map((c) => c.trim())
    const debit = normalizeAmount(debitRaw)
    const credit = normalizeAmount(creditRaw)
    if (n === 0 && debit === null && credit === null) return // หัวตาราง
    const d = debit === null ? -1n : toUnits(debit)
    const c = credit === null ? -1n : toUnits(credit)
    if (!code || d < 0n || c < 0n || (d > 0n) === (c > 0n)) {
      invalid.push(n + 1)
      return
    }
    rows.push({ line: n + 1, code, debit: d > 0n ? debit! : '', credit: c > 0n ? credit! : '', description })
  })
  return { rows, invalid }
}
