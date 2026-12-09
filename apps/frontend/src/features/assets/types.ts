import { texts } from '@/config'
import { companyPath } from '@/config/apps'
import { normalizeAmount, toUnits } from '@/features/accounting/money'

/** ตรงกับ backend assets responses — จำนวนเงินเป็น string */
export type Ref = { id: string; code: string; name: string }

export type Settings = { journal: Ref | null; disposal_account: Ref | null }

export type Category = {
  id: string
  code: string
  name: string
  cost_account: Ref
  depreciable: boolean
  accumulated_account: Ref | null
  expense_account: Ref | null
  useful_life_months: number
  status: 'active' | 'inactive'
  asset_count: number
  updated_at: string
}

export type AssetStatus = 'active' | 'disposed' | 'cancelled'

export type AssetRow = {
  id: string
  asset_no: string
  name: string
  category: Ref
  acquired_on: string
  cost: string
  accumulated_depreciation: string
  book_value: string
  department: Ref | null
  location: string
  status: AssetStatus
}

export type Source = {
  kind: 'ledger' | 'opening'
  entry_id: string | null
  entry_no: string
  line_no: number
  opening_as_of: string | null
  opening_accumulated: string
}

export type Disposal = {
  kind: 'sale' | 'write_off'
  date: string
  reference: string
  note: string
  depreciation: string
  book_value: string
  entry_id: string
  entry_no: string
}

export type DepreciationRow = { run_id: string; document_no: string; date: string; amount: string; entry_id: string; entry_no: string }

export type TransferRow = {
  date: string
  from_department: Ref | null
  to_department: Ref | null
  from_location: string
  to_location: string
  note: string
  created_at: string
}

export type Asset = AssetRow & {
  in_service_on: string
  salvage_value: string
  useful_life_months: number
  depreciable: boolean
  cost_account: Ref
  accumulated_account: Ref | null
  expense_account: Ref | null
  note: string
  source: Source
  monthly_depreciation: string
  fully_depreciated_on: string | null
  has_depreciation: boolean
  disposal: Disposal | null
  depreciation: DepreciationRow[]
  transfers: TransferRow[]
}

/** รายการซื้อที่ลงบัญชีแล้ว (เดบิตบัญชีราคาทุนของหมวด) ที่ยังขึ้นทะเบียนไม่ครบ */
export type SourceLine = {
  entry_id: string
  entry_no: string
  line_no: number
  date: string
  reference: string
  description: string
  account: Ref
  category: Ref
  amount: string
  registered: string
  remaining: string
  department: Ref | null
  /** เอกสารซื้อของรายการ (null = ไม่ได้มาจากจัดซื้อ) — items เฉพาะบรรทัดที่ลงบัญชีราคาทุนเดียวกัน */
  document: SourceDocument | null
}

export type SourceDocument = {
  type: 'goods_receipt' | 'supplier_invoice' | 'service_invoice'
  id: string
  document_no: string
  supplier: Ref
  items: { item: Ref; description: string; quantity: string; amount: string }[]
}

const PURCHASE_DOC_PAGES: Record<SourceDocument['type'], string> = {
  goods_receipt: 'receipts',
  supplier_invoice: 'invoices',
  service_invoice: 'service-invoices',
}

/** สิทธิ์อ่านเอกสารซื้อแต่ละชนิด */
export const PURCHASE_DOC_PERMS: Record<SourceDocument['type'], string> = {
  goods_receipt: 'purchasing.receipt:read',
  supplier_invoice: 'purchasing.invoice:read',
  service_invoice: 'purchasing.service_invoice:read',
}

/** ลิงก์เอกสารซื้อ (ไม่มีสิทธิ์อ่านเอกสารชนิดนั้น = null แสดงเลขที่อย่างเดียว) */
export function purchaseDocHref(c: string, d: SourceDocument, canRead: boolean): string | null {
  return canRead ? `${companyPath(c, 'purchasing', PURCHASE_DOC_PAGES[d.type])}/${d.id}` : null
}

/**
 * ค่าเริ่มต้นของทรัพย์สินจากรายการซื้อ: ชื่อ = สินค้าบรรทัดเดียวของเอกสาร (ไม่มี = คำอธิบายรายการ);
 * ราคาทุน = ราคาต่อหน่วยเมื่อซื้อหลายชิ้น (ขึ้นทะเบียนทีละชิ้น) ไม่เกินยอดคงเหลือ
 */
export function sourceDefaults(l: SourceLine): { name: string; cost: string } {
  const items = l.document?.items ?? []
  const one = items.length === 1 ? items[0]! : null
  const name = one ? one.description || one.item.name : l.description
  let cost = l.remaining
  if (one) {
    const qty = Number(one.quantity)
    if (Number.isInteger(qty) && qty > 1) {
      const unit = normalizeAmount((Number(one.amount) / qty).toFixed(6).replace(/\.?0+$/, ''))
      if (unit && toUnits(unit) > 0n && toUnits(unit) < toUnits(l.remaining)) cost = unit
    }
  }
  return { name, cost }
}

export type RunStatus = 'posted' | 'cancelled'

export type RunLine = { asset: Ref; category: Ref; amount: string; department: Ref | null }

export type RunRow = {
  id: string
  document_no: string
  year: number
  month: number
  date: string
  total: string
  status: RunStatus
  entry_id: string
  entry_no: string
  asset_count: number
  created_at: string
}

export type Run = RunRow & { lines: RunLine[] }

export type RunPreview = { year: number; month: number; date: string; total: string; lines: RunLine[] }

export const PENDING_QUERY_KEYS = ['category_id', 'from', 'to'] as const
export const ASSET_QUERY_KEYS = ['q', 'category_id', 'department_id', 'status', 'sort', 'page', 'page_size'] as const
export const CATEGORY_QUERY_KEYS = ['q', 'status', 'sort', 'page', 'page_size'] as const
export const RUN_QUERY_KEYS = ['year', 'status', 'sort', 'page', 'page_size'] as const

export const faPerms = {
  assetRead: 'assets.asset:read',
  assetManage: 'assets.asset:manage',
  assetDispose: 'assets.asset:dispose',
  depreciationPost: 'assets.depreciation:post',
  settingsManage: 'assets.settings:manage',
  reportRead: 'assets.report:read',
  entryRead: 'ledger.entry:read',
} as const

export const faApi = {
  settings: (c: string) => `/companies/${c}/fixed-asset-settings`,
  categories: (c: string) => `/companies/${c}/fixed-asset-categories`,
  sources: (c: string) => `/companies/${c}/fixed-asset-sources`,
  assets: (c: string) => `/companies/${c}/fixed-assets`,
  runs: (c: string) => `/companies/${c}/depreciation-runs`,
  reports: (c: string) => `/companies/${c}/reports`,
  accounts: (c: string) => `/companies/${c}/accounts`,
  journals: (c: string) => `/companies/${c}/journals`,
  departments: (c: string) => `/companies/${c}/departments`,
}

/** เมนูของแอปทรัพย์สิน: assets, depreciation, categories, reports, settings */
export const faPage = (c: string, menu: string) => companyPath(c, 'assets', menu)

/** ลิงก์รายการบัญชี (ไม่มีสิทธิ์ดูรายการบัญชี = null แสดงเลขที่อย่างเดียว) */
export function entryHref(c: string, entryId: string | null | undefined, canRead: boolean): string | null {
  return canRead && entryId ? `${companyPath(c, 'accounting', 'entries')}/${entryId}` : null
}

export const ASSET_TONES: Record<string, 'success' | 'neutral' | 'warning' | 'info'> = {
  active: 'success',
  disposed: 'info',
  cancelled: 'warning',
}

export const RUN_TONES: Record<string, 'success' | 'neutral' | 'warning' | 'info'> = {
  posted: 'success',
  cancelled: 'warning',
}

/** งวดสำหรับแสดงผล เช่น "มกราคม 2570" (พ.ศ.) */
export function periodText(year: number, month: number): string {
  return `${texts.company.months[month - 1] ?? month} ${year + 543}`
}

/** ปีที่เลือกได้ (ค่า ค.ศ., ป้าย พ.ศ.) — ใหม่ไปเก่า */
export function yearOptions(around: number, back = 10, ahead = 1): { value: string; label: string }[] {
  const out: { value: string; label: string }[] = []
  for (let y = around + ahead; y >= around - back; y--) out.push({ value: String(y), label: String(y + 543) })
  return out
}

/** งวดถัดจากงวดล่าสุด (ไม่มีงวดล่าสุด = เดือนก่อนของวันที่ today) */
export function nextPeriod(latest: { year: number; month: number } | null, today: string): { year: number; month: number } {
  if (latest) return latest.month === 12 ? { year: latest.year + 1, month: 1 } : { year: latest.year, month: latest.month + 1 }
  const y = Number(today.slice(0, 4))
  const m = Number(today.slice(5, 7))
  return m === 1 ? { year: y - 1, month: 12 } : { year: y, month: m - 1 }
}

/** จำนวนเงิน > 0 (ค่าว่าง / ไม่ใช่ตัวเลข = false) */
export function positive(raw: string): boolean {
  const v = normalizeAmount(raw)
  return !!v && toUnits(v) > 0n
}
