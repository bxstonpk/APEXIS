import { companyPath } from '@/config/apps'

/** ตรงกับ backend hr responses (พนักงานประจำ / เงินเดือน) — จำนวนเงิน / วัน / ชั่วโมงเป็น string */
export type Ref = { id: string; code: string; name: string }
export type UserRef = { id: string; name: string }
export type Bank = { bank_name: string; account_no: string; account_name: string }

export type Schedule = 'monthly' | 'semimonthly'
export type Part = 'full' | 'first' | 'second'
export type RunStatus = 'draft' | 'approved' | 'cancelled'

export type Employee = {
  id: string
  code: string
  title: string
  first_name: string
  last_name: string
  name: string
  national_id: string
  address: string
  phone: string
  department: Ref | null
  position: string
  start_date: string
  end_date: string | null
  schedule: Schedule
  sso_enrolled: boolean
  pf_rate: string
  pf_employer: string
  bank: Bank
  status: 'active' | 'inactive'
  salary: string | null
}

export type Salary = { id: string; effective_from: string; amount: string; note: string }

export type Allowance = {
  year: number
  spouse: boolean
  children: number
  parents: number
  life_insurance: string
  health_insurance: string
  home_loan_interest: string
  other: string
  /** ยอดยกมาก่อนเริ่มใช้ระบบ: ม.ค. ถึงเดือน month (0 = ไม่มี) */
  opening: { month: number; income: string; tax: string; sso: string; pf: string }
}

export type LeaveType = { id: string; code: string; name: string; paid: boolean; quota: string; status: 'active' | 'inactive' }

export type Leave = {
  id: string
  employee: Ref
  type: Ref
  paid: boolean
  from: string
  to: string
  days: string
  note: string
  status: 'active' | 'cancelled'
  locked: boolean
}

export type TimeEntry = { check_in: string; check_out: string; late_minutes: number; ot_hours: string; ot_multiplier: string; note: string }

export type TimeSheet = {
  date: string
  work_start: string
  locked: boolean
  rows: { employee: Ref; status: 'active' | 'inactive'; entry: TimeEntry | null; leave: Ref | null }[]
}

export type IncomeType = {
  id: string
  code: string
  name: string
  kind: 'earning' | 'deduction'
  taxable: boolean
  sso: boolean
  irregular: boolean
  account: Ref
  status: 'active' | 'inactive'
}

export type Loan = {
  id: string
  document_no: string
  employee: Ref
  date: string
  amount: string
  installment: string
  deducted: string
  outstanding: string
  voucher: { id: string; document_no: string }
  note: string
  status: 'active' | 'cancelled'
  deductions: { pay_run: { id: string; document_no: string }; amount: string }[]
}

export type PayrollTotals = {
  salary: string
  unpaid: string
  late: string
  ot: string
  earnings: string
  deductions: string
  gross: string
  sso: string
  sso_employer: string
  pf: string
  pf_employer: string
  tax: string
  loan: string
  net: string
}

export type PayrollSlip = Omit<PayrollTotals, never> & {
  id: string | null
  employee: Ref
  national_id: string
  department: Ref | null
  bank: Bank
  month_salary: string
  unpaid_days: string
  late_minutes: number
  ot_hours: string
  taxable: string
  irregular: string
  sso_wage: string
  lines: { type: Ref; kind: 'earning' | 'deduction'; amount: string; note: string }[]
  loans: { id: string; document_no: string; date: string; amount: string }[]
  missing: string | null
}

export type PayrollRun = {
  id: string
  document_no: string
  schedule: Schedule
  part: Part
  period_start: string
  period_end: string
  description: string
  status: RunStatus
  totals: PayrollTotals
  slips: PayrollSlip[]
  lines: { employee_id: string; type_id: string; amount: string; note: string }[]
  entry: { id: string; document_no: string } | null
  payment: { id: string; document_no: string; date: string } | null
  created_by: UserRef
  approved_by: UserRef | null
  approved_at: string | null
}

export type PayrollRunRow = {
  id: string
  document_no: string
  schedule: Schedule
  part: Part
  period_start: string
  period_end: string
  description: string
  status: RunStatus
  employees: number
  net: string | null
  paid: boolean
}

export type PayrollSettings = {
  salary_account: Ref | null
  ot_account: Ref | null
  sso_expense_account: Ref | null
  sso_payable_account: Ref | null
  tax_payable_account: Ref | null
  pf_expense_account: Ref | null
  pf_payable_account: Ref | null
  loan_account: Ref | null
  salary_payable_account: Ref | null
  sso_rate: string
  sso_floor: string
  sso_ceiling: string
  sso_account_no: string
  sso_branch_no: string
  work_start: string
  late_deduction: boolean
}

export const EMPLOYEE_QUERY_KEYS = ['q', 'status', 'schedule', 'department_id', 'sort', 'page', 'page_size'] as const
export const LEAVE_QUERY_KEYS = ['q', 'employee_id', 'type_id', 'status', 'from', 'to', 'sort', 'page', 'page_size'] as const
export const LOAN_QUERY_KEYS = ['q', 'employee_id', 'status', 'outstanding', 'sort', 'page', 'page_size'] as const
export const RUN_QUERY_KEYS = ['q', 'schedule', 'status', 'sort', 'page', 'page_size'] as const

export const payrollPerms = {
  employeeRead: 'hr.employee:read',
  employeeManage: 'hr.employee:manage',
  attendanceRead: 'hr.attendance:read',
  attendanceManage: 'hr.attendance:manage',
  payrollRead: 'hr.payroll:read',
  payrollManage: 'hr.payroll:manage',
  payrollApprove: 'hr.payroll:approve',
  settingsRead: 'hr.settings:read',
  settingsManage: 'hr.settings:manage',
  reportRead: 'hr.report:read',
} as const

export const payrollApi = {
  settings: (c: string) => `/companies/${c}/hr-payroll-settings`,
  employees: (c: string) => `/companies/${c}/hr-employees`,
  salaries: (c: string, employeeId: string) => `/companies/${c}/hr-employees/${employeeId}/salaries`,
  allowances: (c: string, employeeId: string, year: number) => `/companies/${c}/hr-employees/${employeeId}/allowances/${year}`,
  timeSheets: (c: string) => `/companies/${c}/hr-time-sheets`,
  leaves: (c: string) => `/companies/${c}/hr-leaves`,
  leaveTypes: (c: string) => `/companies/${c}/hr-leave-types`,
  incomeTypes: (c: string) => `/companies/${c}/hr-income-types`,
  loans: (c: string) => `/companies/${c}/hr-loans`,
  runs: (c: string) => `/companies/${c}/hr-payrolls`,
  exports: (c: string, form: 'pnd1' | 'sso') => `/companies/${c}/hr-payroll-exports/${form}`,
  reports: (c: string) => `/companies/${c}/reports`,
  departments: (c: string) => `/companies/${c}/departments`,
  funds: (c: string) => `/companies/${c}/petty-cash-funds`,
  accounts: (c: string) => `/companies/${c}/accounts`,
}

/** เมนูของแอปเงินเดือน: runs, time-sheets, leaves, loans, employees, reports, leave-types, income-types, settings */
export const payrollPage = (c: string, menu: string) => companyPath(c, 'payroll', menu)

export const RUN_TONES: Record<string, 'success' | 'neutral' | 'warning' | 'info'> = { draft: 'neutral', approved: 'info', cancelled: 'warning' }

const pad = (n: number) => String(n).padStart(2, '0')

/** งวดของรอบจ่าย (ตรงกับ backend PayrollPeriodOf): monthly = ทั้งเดือน, semimonthly = 1–15 / 16–สิ้นเดือน */
export function payrollPeriod(schedule: Schedule, start: string): { start: string; end: string; part: Part } {
  const [y, m, d] = start.split('-').map(Number) as [number, number, number]
  const last = new Date(Date.UTC(y, m, 0)).getUTCDate()
  const ym = `${y}-${pad(m)}`
  if (schedule === 'monthly') return { start: `${ym}-01`, end: `${ym}-${pad(last)}`, part: 'full' }
  return d <= 15 ? { start: `${ym}-01`, end: `${ym}-15`, part: 'first' } : { start: `${ym}-16`, end: `${ym}-${pad(last)}`, part: 'second' }
}

/** งวดล่าสุด n งวดจนถึงงวดของวันที่ date (ใหม่สุดก่อน) — ตัวเลือกตอนสร้างงวดเงินเดือน */
export function recentPayrollPeriods(schedule: Schedule, date: string, n: number): { start: string; end: string; part: Part }[] {
  const out = [payrollPeriod(schedule, date)]
  while (out.length < n) {
    const [y, m, d] = out[out.length - 1]!.start.split('-').map(Number) as [number, number, number]
    const prevMonth = m === 1 ? `${y - 1}-12` : `${y}-${pad(m - 1)}`
    const prev = schedule === 'semimonthly' && d === 16 ? `${y}-${pad(m)}-01` : schedule === 'semimonthly' ? `${prevMonth}-16` : `${prevMonth}-01`
    out.push(payrollPeriod(schedule, prev))
  }
  return out
}

/** แถว CSV โอนเงินเดือนเข้าบัญชีพนักงาน (ใบที่สุทธิ > 0) */
export function bankRows(slips: PayrollSlip[]): { code: string; name: string; bank: string; accountNo: string; accountName: string; amount: string }[] {
  return slips
    .filter((s) => Number(s.net) > 0)
    .map((s) => ({
      code: s.employee.code,
      name: s.employee.name,
      bank: s.bank.bank_name,
      accountNo: s.bank.account_no,
      accountName: s.bank.account_name || s.employee.name,
      amount: s.net,
    }))
}
