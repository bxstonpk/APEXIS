import { companyPath } from '@/config/apps'
import { normalizeAmount, toString as fromUnits, toUnits } from '@/features/accounting/money'

/** กระทบยอดธนาคาร — ตรงกับ backend finance responses (จำนวนเงินเป็น string, + เงินเข้า / − เงินออก) */
export type MatchRef = { id: string; date: string }

export type StatementRow = {
  id: string
  date: string
  description: string
  reference: string
  amount: string
  balance: string | null
  imported: boolean
  match: MatchRef | null
}

/** source = opening: รายการค้างยกมา (entry_id / line_no = null, ใช้ opening_item_id) */
export type BookRow = {
  source?: 'ledger' | 'opening'
  entry_id: string | null
  line_no: number | null
  opening_item_id?: string | null
  entry_no: string
  date: string
  reference: string
  description: string
  amount: string
  reversal_of_id: string | null
  match: MatchRef | null
}

/** entry = รายการบัญชีสร้างจากบรรทัดธนาคาร (ยกเลิกจับคู่ = กลับรายการ) */
export type MatchView = { id: string; date: string; auto: boolean; entry: boolean; statement: StatementRow[]; book: BookRow[]; created_at: string }

export type AccountRef = { id: string; code: string; name: string; bank_name: string; account_no: string }

export type ReconTotals = {
  statement_balance: string
  book_balance: string
  deposits_in_transit: string
  outstanding_payments: string
  bank_credits: string
  bank_debits: string
  adjusted_statement: string
  adjusted_book: string
  difference: string
}

export type ReconSummary = {
  id: string
  cash_account: AccountRef
  period: string
  end_date: string
  totals: ReconTotals
  status: 'closed' | 'reopened'
  item_count: number
  closed_by: string
  closed_at: string
  reopened_at: string | null
}

export type ReconItem = {
  side: 'book' | 'statement'
  entry_id: string | null
  line_no: number | null
  statement_line_id: string | null
  opening_item_id?: string | null
  date: string
  entry_no: string
  description: string
  reference: string
  amount: string
}

export type Reconciliation = ReconSummary & { items: ReconItem[] }

export type Workspace = {
  cash_account: AccountRef
  period: string
  end_date: string
  latest: ReconSummary | null
  /** ยอดยกมาของบัญชี — เดือนแรกที่กระทบยอดได้คือเดือนถัดจากวันยกมา */
  opening?: { id: string; date: string; statement_balance: string } | null
  last_imported_balance: string | null
  totals: ReconTotals
  statement: StatementRow[]
  book: BookRow[]
  matches: MatchView[]
}

export type ImportFormat = {
  encoding: 'utf-8' | 'windows-874'
  delimiter: string
  skip_rows: number
  date_column: number
  date_format: DateFormat
  description_column: number
  reference_column: number
  amount_mode: 'split' | 'signed'
  withdrawal_column: number
  deposit_column: number
  amount_column: number
  balance_column: number
}

export type StatementImport = {
  id: string
  file_name: string
  lines: number
  skipped: number
  first_date: string | null
  last_date: string | null
  created_at: string
}

export const reconApi = {
  workspace: (c: string) => `/companies/${c}/bank-reconciliations/workspace`,
  reconciliations: (c: string) => `/companies/${c}/bank-reconciliations`,
  autoMatch: (c: string) => `/companies/${c}/bank-reconciliations/auto-match`,
  lines: (c: string) => `/companies/${c}/bank-statement-lines`,
  imports: (c: string) => `/companies/${c}/bank-statement-imports`,
  format: (c: string, account: string) => `/companies/${c}/bank-import-formats/${account}`,
  matches: (c: string) => `/companies/${c}/bank-matches`,
  entries: (c: string, line: string) => `/companies/${c}/bank-statement-lines/${line}/entries`,
  cashAccounts: (c: string) => `/companies/${c}/cash-accounts`,
  openings: (c: string, account: string) => `/companies/${c}/bank-reconciliation-openings/${account}`,
}

export const reconPerms = { read: 'finance.reconciliation:read', manage: 'finance.reconciliation:manage' } as const

export const reconPage = (c: string) => companyPath(c, 'finance', 'reconciliations')
export const workspaceHref = (c: string, account: string, period?: string) =>
  `${reconPage(c)}/workspace?${new URLSearchParams(period ? { cash_account_id: account, period } : { cash_account_id: account })}`

export const RECON_QUERY_KEYS = ['cash_account_id', 'year', 'status', 'sort', 'page', 'page_size'] as const

/** ป้ายบัญชีธนาคาร: "BANK · KBANK 111-1-11111-1" */
export const accountLabel = (a: AccountRef) => [a.code, a.name, a.bank_name && `${a.bank_name} ${a.account_no}`].filter(Boolean).join(' · ')

/** key ของบรรทัดบัญชี (entry + line) — รายการค้างยกมาใช้ id ของรายการ */
export const bookKey = (b: Pick<BookRow, 'entry_id' | 'line_no' | 'opening_item_id'>) => (b.opening_item_id ? `opening:${b.opening_item_id}` : `${b.entry_id}:${b.line_no}`)

/** ยอดยกมาสำหรับกระทบยอด (GET /bank-reconciliation-openings/{account} — null = ยังไม่ตั้ง) */
export type BankOpeningItem = { id: string; date: string; description: string; reference: string; amount: string; match: MatchRef | null }
export type BankOpening = {
  id: string
  cash_account: AccountRef
  date: string
  statement_balance: string
  items: BankOpeningItem[]
  items_total: string
  book_balance: string
  difference: string
  editable: boolean
}

/** ผลรวมของบรรทัดที่เลือก (หน่วยย่อย) */
export function selectionTotals(statement: readonly StatementRow[], book: readonly BookRow[]) {
  const s = statement.reduce((acc, r) => acc + toUnits(r.amount), 0n)
  const b = book.reduce((acc, r) => acc + toUnits(r.amount), 0n)
  return { statement: s, book: b, difference: s - b, count: statement.length + book.length }
}

/** จับคู่ได้เมื่อเลือกอย่างน้อย 2 บรรทัดและยอดสองฝั่งเท่ากัน */
export function canMatch(statement: readonly StatementRow[], book: readonly BookRow[]): boolean {
  const t = selectionTotals(statement, book)
  return t.count >= 2 && t.difference === 0n
}

// ---------- บันทึกบัญชีจากรายการธนาคาร ----------

export type PostAccount = { id: string; code: string; name: string }
export type PostLine = { key: string; account: PostAccount | null; debit: string; credit: string }

/** บัญชีเริ่มต้นจากค่าตั้งการเงิน (null = ไม่ได้ตั้ง / ไม่มีสิทธิ์อ่านค่าตั้ง) */
export type PostDefaults = { fee: PostAccount | null; interest: PostAccount | null; whtReceived: PostAccount | null }

/** บรรทัดเริ่มต้น: ฝั่งตรงข้ามธนาคารเต็มจำนวน (เงินออก = เดบิต ค่าธรรมเนียม, เงินเข้า = เครดิต ดอกเบี้ยรับ) */
export function initialPostLine(amount: string, key = 'l1', defaults?: PostDefaults): PostLine {
  const units = toUnits(amount)
  const abs = fromUnits(units < 0n ? -units : units)
  const account = (units < 0n ? defaults?.fee : defaults?.interest) ?? null
  return { key, account, debit: units < 0n ? abs : '', credit: units < 0n ? '' : abs }
}

/** บรรทัดสำเร็จรูป: บัญชีที่เลือก + ยอดที่ทำให้สมดุล (ผลต่าง > 0 = เครดิต, < 0 = เดบิต, 0 = ว่าง) */
export function presetLine(key: string, account: PostAccount, diff: bigint): PostLine {
  const abs = diff < 0n ? -diff : diff
  const v = abs === 0n ? '' : fromUnits(abs)
  return { key, account, debit: diff < 0n ? v : '', credit: diff > 0n ? v : '' }
}

const units = (v: string) => {
  const n = normalizeAmount(v)
  return n ? toUnits(n) : 0n
}

/** ผลต่าง (หน่วยย่อย): ธนาคาร (+ เดบิต / − เครดิต) + เดบิต − เครดิตของบรรทัดที่กรอก — 0 = สมดุล */
export function postDifference(amount: string, lines: readonly PostLine[]): bigint {
  return lines.reduce((acc, l) => acc + units(l.debit) - units(l.credit), toUnits(amount))
}

/** บรรทัดที่ถูกต้อง: มีบัญชี + กรอกเดบิตหรือเครดิตด้านเดียวมากกว่า 0 */
export function postLineValid(l: PostLine): { account: boolean; amount: boolean } {
  const d = units(l.debit)
  const c = units(l.credit)
  return { account: l.account !== null, amount: d >= 0n && c >= 0n && (d > 0n) !== (c > 0n) }
}

export function postBody(description: string, lines: readonly PostLine[]) {
  return {
    description: description.trim(),
    lines: lines.map((l) => ({
      account_id: l.account?.id,
      debit: units(l.debit) > 0n ? normalizeAmount(l.debit) : null,
      credit: units(l.credit) > 0n ? normalizeAmount(l.credit) : null,
    })),
  }
}

// ---------- อ่านไฟล์ CSV ----------

export const DATE_FORMATS = ['dd/mm/yyyy', 'mm/dd/yyyy', 'yyyy-mm-dd', 'dd-mm-yyyy'] as const
export type DateFormat = (typeof DATE_FORMATS)[number]

export const DEFAULT_FORMAT: ImportFormat = {
  encoding: 'utf-8',
  delimiter: ',',
  skip_rows: 1,
  date_column: 0,
  date_format: 'dd/mm/yyyy',
  description_column: 1,
  reference_column: -1,
  amount_mode: 'split',
  withdrawal_column: 2,
  deposit_column: 3,
  amount_column: -1,
  balance_column: 4,
}

/** แยก CSV (รองรับ "..." และ "" ภายในเครื่องหมายคำพูด, CRLF, BOM) — ตัดแถวว่างทิ้ง */
export function parseCsv(text: string, delimiter: string): string[][] {
  const rows: string[][] = []
  let row: string[] = []
  let cell = ''
  let quoted = false
  const s = text.replace(/^﻿/, '')
  for (let i = 0; i < s.length; i++) {
    const ch = s[i]!
    if (quoted) {
      if (ch === '"' && s[i + 1] === '"') {
        cell += '"'
        i++
      } else if (ch === '"') quoted = false
      else cell += ch
    } else if (ch === '"' && cell === '') quoted = true
    else if (ch === delimiter) {
      row.push(cell)
      cell = ''
    } else if (ch === '\n' || ch === '\r') {
      if (ch === '\r' && s[i + 1] === '\n') i++
      row.push(cell)
      rows.push(row)
      row = []
      cell = ''
    } else cell += ch
  }
  if (cell !== '' || row.length > 0) {
    row.push(cell)
    rows.push(row)
  }
  return rows.map((r) => r.map((c) => c.trim())).filter((r) => r.some((c) => c !== ''))
}

/** จำนวนเงินในไฟล์ธนาคาร: "1,234.50" / "(100.00)" / "100.00-" / "-100" → ทศนิยม; ว่าง = ''; อ่านไม่ได้ = null */
export function parseBankAmount(raw: string): string | null {
  let s = raw.replace(/[\s,฿]/g, '').replace(/^THB/i, '')
  if (s === '' || s === '-') return ''
  let neg = false
  if (/^\(.*\)$/.test(s)) {
    neg = true
    s = s.slice(1, -1)
  } else if (s.endsWith('-')) {
    neg = true
    s = s.slice(0, -1)
  }
  const n = normalizeAmount(s)
  if (n === null || n === '') return n
  if (!neg) return n
  return n.startsWith('-') ? n.slice(1) : `-${n}`
}

/** วันที่ในไฟล์ → YYYY-MM-DD (ปี พ.ศ. > 2400 แปลงเป็น ค.ศ., ปี 2 หลัก = 20xx; ตัดเวลาท้ายทิ้ง) — อ่านไม่ได้ = null */
export function parseBankDate(raw: string, format: DateFormat): string | null {
  const parts = raw.trim().split(/\s+/)[0]!.split(/[/.-]/)
  if (parts.length !== 3 || parts.some((p) => !/^\d+$/.test(p))) return null
  const [a, b, c] = parts.map(Number) as [number, number, number]
  let [y, m, d] = format === 'yyyy-mm-dd' ? [a, b, c] : format === 'mm/dd/yyyy' ? [c, a, b] : [c, b, a]
  if (y < 100) y += 2000
  if (y > 2400) y -= 543
  const dt = new Date(Date.UTC(y, m - 1, d))
  if (dt.getUTCFullYear() !== y || dt.getUTCMonth() !== m - 1 || dt.getUTCDate() !== d) return null
  return dt.toISOString().slice(0, 10)
}

export type StatementLineInput = { date: string; description: string; reference: string; amount: string; balance: string | null }
export type ParsedStatement = { lines: StatementLineInput[]; errors: { row: number; column: 'date' | 'amount' | 'balance' }[]; skipped: number }

/**
 * แปลงแถวของไฟล์เป็นบรรทัด statement ตามรูปแบบ
 * - ข้ามแถวหัว (skip_rows) และแถวที่ไม่มีวันที่หรือไม่มีจำนวนเงิน (เช่น ยอดยกมา / แถวสรุปท้ายไฟล์) — นับเป็น skipped
 * - row ใน errors นับจาก 1 ตามแถวของไฟล์ (ไม่นับแถวว่าง)
 */
export function buildStatement(rows: readonly string[][], f: ImportFormat): ParsedStatement {
  const out: ParsedStatement = { lines: [], errors: [], skipped: 0 }
  const cell = (r: readonly string[], i: number) => (i >= 0 ? (r[i] ?? '') : '')
  rows.forEach((r, idx) => {
    if (idx < f.skip_rows) return
    const row = idx + 1
    const rawDate = cell(r, f.date_column)
    let amount: string | null
    if (f.amount_mode === 'signed') amount = parseBankAmount(cell(r, f.amount_column))
    else {
      const w = parseBankAmount(cell(r, f.withdrawal_column))
      const d = parseBankAmount(cell(r, f.deposit_column))
      amount = w === null || d === null ? null : w === '' && d === '' ? '' : fromUnits(toUnits(d) - abs(toUnits(w)))
    }
    if (rawDate === '' || amount === '' || (amount !== null && toUnits(amount) === 0n)) {
      out.skipped++
      return
    }
    const date = parseBankDate(rawDate, f.date_format)
    const balance = parseBankAmount(cell(r, f.balance_column))
    if (!date) out.errors.push({ row, column: 'date' })
    if (amount === null) out.errors.push({ row, column: 'amount' })
    if (balance === null) out.errors.push({ row, column: 'balance' })
    if (!date || amount === null || balance === null) return
    out.lines.push({
      date,
      description: cell(r, f.description_column).slice(0, 500),
      reference: cell(r, f.reference_column).slice(0, 100),
      amount,
      balance: balance === '' ? null : balance,
    })
  })
  return out
}

const abs = (v: bigint) => (v < 0n ? -v : v)

/** ถอดรหัสไฟล์ตาม encoding (ไฟล์ธนาคารไทยมักเป็น windows-874) */
export function decodeFile(bytes: ArrayBuffer, encoding: ImportFormat['encoding']): string {
  return new TextDecoder(encoding).decode(bytes)
}

/** "2026-01" → เดือนถัดไป / ก่อนหน้า */
export function shiftMonth(period: string, delta: number): string {
  const [y, m] = period.split('-').map(Number) as [number, number]
  const d = new Date(Date.UTC(y, m - 1 + delta, 1))
  return d.toISOString().slice(0, 7)
}
