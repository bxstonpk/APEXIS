import type { PermissionEntry } from './types'

/**
 * บทบาทสำเร็จรูป (ตั้งต้นในหน้าสร้างบทบาท — ผู้ใช้ปรับสิทธิ์ต่อเองได้)
 * include / exclude: รหัสสิทธิ์ `module.resource:action` ที่ใช้ `*` แทนส่วนใดก็ได้ (`sales.*:*`, `*:read`, `*.settings:manage`)
 * แล้วกรองกับรายการสิทธิ์จริงจาก backend — สิทธิ์ที่ module ไม่ได้ลงทะเบียนจะไม่ถูกเลือก
 */
export type RoleTemplate = { key: RoleTemplateKey; code: string; include: readonly string[]; exclude?: readonly string[] }

export type RoleTemplateKey = 'sales' | 'salesManager' | 'purchasing' | 'warehouse' | 'production' | 'accounting' | 'finance' | 'hr' | 'viewer'

const SETTINGS_MANAGE = ['*.settings:manage']

export const ROLE_TEMPLATES: readonly RoleTemplate[] = [
  {
    key: 'sales',
    code: 'sales-staff',
    include: ['sales.*:*', 'inventory.item:read', 'inventory.warehouse:read', 'inventory.report:read'],
    exclude: ['sales.order:approve', 'sales.price:manage', ...SETTINGS_MANAGE],
  },
  {
    key: 'salesManager',
    code: 'sales-manager',
    include: ['sales.*:*', 'inventory.item:read', 'inventory.warehouse:read', 'inventory.report:read'],
    exclude: SETTINGS_MANAGE,
  },
  {
    key: 'purchasing',
    code: 'purchasing',
    include: ['purchasing.*:*', 'inventory.item:read', 'inventory.warehouse:read', 'inventory.report:read'],
    exclude: ['purchasing.order:approve', 'purchasing.work_order:approve', ...SETTINGS_MANAGE],
  },
  {
    key: 'warehouse',
    code: 'warehouse',
    include: ['inventory.*:*', 'purchasing.order:read', 'purchasing.receipt:*', 'sales.order:read'],
    exclude: ['inventory.closing:post', ...SETTINGS_MANAGE],
  },
  {
    key: 'production',
    code: 'production',
    include: ['manufacturing.*:*', 'inventory.item:read', 'inventory.warehouse:read', 'inventory.report:read'],
    exclude: SETTINGS_MANAGE,
  },
  {
    key: 'accounting',
    code: 'accountant',
    include: [
      'ledger.*:*',
      'organization.fiscal_period:*',
      'inventory.closing:*',
      'assets.*:*',
      'finance.tax_filing:*',
      'finance.report:read',
      'finance.reconciliation:read',
      'sales.report:read',
      'purchasing.report:read',
      'inventory.report:read',
      'hr.report:read',
      'petty_cash.report:read',
      'audit.log:read',
    ],
  },
  {
    key: 'finance',
    code: 'finance',
    include: [
      'finance.*:*',
      'petty_cash.*:*',
      'sales.customer:read',
      'sales.invoice:read',
      'purchasing.supplier:read',
      'purchasing.invoice:read',
      'purchasing.service_invoice:read',
      'purchasing.deposit:read',
      'hr.pay_run:read',
      'hr.payroll:read',
    ],
    exclude: SETTINGS_MANAGE,
  },
  { key: 'hr', code: 'hr', include: ['hr.*:*'] },
  { key: 'viewer', code: 'viewer', include: ['*:read'], exclude: ['identity.*:read', 'audit.log:read'] },
]

const patterns = new Map<string, RegExp>()
function matches(pattern: string, code: string): boolean {
  let re = patterns.get(pattern)
  if (!re) {
    re = new RegExp(`^${pattern.replace(/[.]/g, '\\.').replace(/\*/g, '[a-z_.]*')}$`)
    patterns.set(pattern, re)
  }
  return re.test(code)
}

/** รหัสสิทธิ์ของแม่แบบตามรายการสิทธิ์จริง + read ของข้อมูลเดียวกันเมื่อได้ action อื่น (ต้องเห็นก่อนจึงทำได้) */
export function templatePermissions(t: RoleTemplate, catalog: readonly PermissionEntry[]): Set<string> {
  const picked = catalog.filter((p) => t.include.some((g) => matches(g, p.code)) && !(t.exclude ?? []).some((g) => matches(g, p.code)))
  const out = new Set(picked.map((p) => p.code))
  for (const p of picked) {
    const read = catalog.find((c) => c.module === p.module && c.resource === p.resource && c.action === 'read')
    if (read) out.add(read.code)
  }
  return out
}
