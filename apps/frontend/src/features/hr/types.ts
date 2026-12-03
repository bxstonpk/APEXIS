import { companyPath } from '@/config/apps'

/** ตรงกับ backend hr responses — จำนวนเงิน / วัน / ชั่วโมงเป็น string */
export type Ref = { id: string; code: string; name: string }
export type UserRef = { id: string; name: string }

export type Contractor = {
  id: string
  code: string
  name: string
  tax_type: 'individual' | 'juristic'
  tax_id: string
  branch_no: string
  address: string
  phone: string
  bank: { bank_name: string; account_no: string; account_name: string }
  wht_rate: string
  note: string
  status: 'active' | 'inactive'
}

export type Rate = { id: string; project: Ref | null; effective_from: string; daily_rate: string; ot_hourly_rate: string; note: string }

export type WorkKind = 'work' | 'leave' | 'absent'

export type DayEntry = { kind: WorkKind; project: Ref | null; days: string; ot_hours: string; note: string }

export type LockedPeriod = { start: string; end: string; document_no: string }

export type DaySheet = {
  date: string
  locked: LockedPeriod | null
  rows: { contractor: Ref; status: 'active' | 'inactive'; entry: DayEntry | null }[]
}

export type Calendar = {
  from: string
  to: string
  rows: { contractor: Ref; days: (DayEntry & { date: string })[] }[]
  locked: LockedPeriod[]
}

export type AdvanceStatus = 'active' | 'cancelled'

export type Advance = {
  id: string
  document_no: string
  contractor: Ref
  date: string
  amount: string
  deducted: string
  outstanding: string
  fund_id: string
  voucher: { id: string; document_no: string }
  note: string
  status: AdvanceStatus
  deductions: { pay_run: { id: string; document_no: string }; amount: string }[]
}

export type Job = {
  id: string
  contractor: Ref
  project: Ref
  date: string
  description: string
  quantity: string
  unit: string
  unit_price: string
  amount: string
  locked: boolean
}

export type AdjustmentType = { id: string; code: string; name: string; kind: 'addition' | 'deduction'; account: Ref; status: 'active' | 'inactive' }

export type PayRunStatus = 'draft' | 'approved' | 'cancelled'

export type SlipProject = { project: Ref; days: string; ot_hours: string; labor: string; ot: string; lump_sum: string; total: string }
export type SlipAdjustment = { type: Ref; kind: 'addition' | 'deduction'; amount: string; note: string }

export type Slip = {
  id: string | null
  contractor: Ref
  tax_type: string
  tax_id: string
  days: string
  ot_hours: string
  labor: string
  ot: string
  lump_sum: string
  gross: string
  additions: string
  deductions: string
  advance: string
  advances: { id: string; document_no: string; date: string; amount: string }[]
  net: string
  wht_rate: string
  wht_estimate: string
  paid: string
  outstanding: string
  projects: SlipProject[]
  adjustments: SlipAdjustment[]
  missing_rates: { project: Ref; date: string }[]
}

export type Totals = {
  days: string
  ot_hours: string
  labor: string
  ot: string
  lump_sum: string
  additions: string
  deductions: string
  advance: string
  net: string
}

export type PayRun = {
  id: string
  document_no: string
  period_start: string
  period_end: string
  description: string
  status: PayRunStatus
  totals: Totals
  paid: string
  outstanding: string
  slips: Slip[]
  journal: Ref | null
  entry: Ref | null
  created_by: UserRef
  approved_by: UserRef | null
  approved_at: string | null
}

export type PayRunRow = {
  id: string
  document_no: string
  period_start: string
  period_end: string
  description: string
  status: PayRunStatus
  contractors: number
  net: string | null
  paid: string
}

export const CONTRACTOR_QUERY_KEYS = ['q', 'status', 'tax_type', 'sort', 'page', 'page_size'] as const
export const JOB_QUERY_KEYS = ['q', 'contractor_id', 'project_site_id', 'from', 'to', 'sort', 'page', 'page_size'] as const
export const PAY_RUN_QUERY_KEYS = ['q', 'status', 'from', 'to', 'sort', 'page', 'page_size'] as const
export const ADVANCE_QUERY_KEYS = ['q', 'contractor_id', 'status', 'outstanding', 'from', 'to', 'sort', 'page', 'page_size'] as const
export const ADJUSTMENT_TYPE_QUERY_KEYS = ['q', 'kind', 'status', 'sort', 'page', 'page_size'] as const

export const hrPerms = {
  contractorRead: 'hr.contractor:read',
  contractorManage: 'hr.contractor:manage',
  timesheetRead: 'hr.timesheet:read',
  timesheetManage: 'hr.timesheet:manage',
  advanceRead: 'hr.advance:read',
  advanceManage: 'hr.advance:manage',
  payRunRead: 'hr.pay_run:read',
  payRunManage: 'hr.pay_run:manage',
  payRunApprove: 'hr.pay_run:approve',
  settingsRead: 'hr.settings:read',
  settingsManage: 'hr.settings:manage',
  reportRead: 'hr.report:read',
} as const

export const hrApi = {
  settings: (c: string) => `/companies/${c}/hr-settings`,
  contractors: (c: string) => `/companies/${c}/hr-contractors`,
  rates: (c: string, contractorId: string) => `/companies/${c}/hr-contractors/${contractorId}/rates`,
  daySheets: (c: string) => `/companies/${c}/hr-day-sheets`,
  calendar: (c: string) => `/companies/${c}/hr-calendar`,
  advances: (c: string) => `/companies/${c}/hr-advances`,
  funds: (c: string) => `/companies/${c}/petty-cash-funds`,
  jobs: (c: string) => `/companies/${c}/hr-jobs`,
  adjustmentTypes: (c: string) => `/companies/${c}/hr-adjustment-types`,
  payRuns: (c: string) => `/companies/${c}/hr-pay-runs`,
  reports: (c: string) => `/companies/${c}/reports`,
  projects: (c: string) => `/companies/${c}/project-sites`,
  accounts: (c: string) => `/companies/${c}/accounts`,
  journals: (c: string) => `/companies/${c}/journals`,
}

/** เมนูของแอปบุคคล: timesheets (ลงงานรายวัน), calendar, advances, jobs, pay-runs, contractors, reports, adjustment-types, settings */
export const hrPage = (c: string, menu: string) => companyPath(c, 'hr', menu)

export const WORK_TONES: Record<WorkKind, 'success' | 'neutral' | 'warning' | 'info'> = { work: 'info', leave: 'warning', absent: 'neutral' }

/** วันถัดไป / ก่อนหน้า (YYYY-MM-DD) */
export function shiftDay(date: string, step: number): string {
  const d = new Date(`${date}T00:00:00Z`)
  d.setUTCDate(d.getUTCDate() + step)
  return d.toISOString().slice(0, 10)
}

/** วันแรก / วันสุดท้ายของเดือน (YYYY-MM) */
export function monthRange(month: string): { start: string; end: string } {
  const [y, m] = month.split('-').map(Number) as [number, number]
  const last = new Date(Date.UTC(y, m, 0)).getUTCDate()
  return { start: `${month}-01`, end: `${month}-${String(last).padStart(2, '0')}` }
}

export const PAY_RUN_TONES: Record<string, 'success' | 'neutral' | 'warning' | 'info'> = {
  draft: 'neutral',
  approved: 'info',
  cancelled: 'warning',
}

// ---------- รอบค่าแรง (ครึ่งเดือน) ----------

const pad = (n: number) => String(n).padStart(2, '0')
const iso = (y: number, m: number, d: number) => `${y}-${pad(m)}-${pad(d)}`

/** วันสุดท้ายของเดือน (m = 1–12) */
function lastDay(y: number, m: number): number {
  return new Date(Date.UTC(y, m, 0)).getUTCDate()
}

/** รอบที่มีวันที่ date (YYYY-MM-DD): 1–15 หรือ 16–สิ้นเดือน */
export function periodOf(date: string): { start: string; end: string } {
  const [y, m, d] = date.split('-').map(Number) as [number, number, number]
  return d <= 15 ? { start: iso(y, m, 1), end: iso(y, m, 15) } : { start: iso(y, m, 16), end: iso(y, m, lastDay(y, m)) }
}

/** รอบก่อน / ถัดไปของรอบที่เริ่ม start */
export function shiftPeriod(start: string, step: -1 | 1): { start: string; end: string } {
  const [y, m, d] = start.split('-').map(Number) as [number, number, number]
  if (step === 1) return d === 1 ? periodOf(iso(y, m, 16)) : periodOf(m === 12 ? iso(y + 1, 1, 1) : iso(y, m + 1, 1))
  return d === 16 ? periodOf(iso(y, m, 1)) : periodOf(m === 1 ? iso(y - 1, 12, 16) : iso(y, m - 1, 16))
}

/** วันที่ทุกวันในช่วง (รวมหัวท้าย) */
export function daysBetween(start: string, end: string): string[] {
  const out: string[] = []
  const d = new Date(`${start}T00:00:00Z`)
  const last = new Date(`${end}T00:00:00Z`)
  while (d <= last) {
    out.push(d.toISOString().slice(0, 10))
    d.setUTCDate(d.getUTCDate() + 1)
  }
  return out
}

/** รอบล่าสุด n รอบจนถึงรอบของวันที่ date (ใหม่สุดก่อน) — ตัวเลือกตอนสร้างใบสรุปค่าแรง */
export function recentPeriods(date: string, n: number): { start: string; end: string }[] {
  const out = [periodOf(date)]
  while (out.length < n) out.push(shiftPeriod(out[out.length - 1]!.start, -1))
  return out
}
