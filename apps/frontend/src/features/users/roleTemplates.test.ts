import { describe, expect, it } from 'vitest'
import { ROLE_TEMPLATES, templatePermissions } from './roleTemplates'
import type { PermissionEntry } from './types'

/** รายการสิทธิ์ที่ backend ลงทะเบียน (AllPermissions ของทุก module ณ 2026-12-10) — ใช้ตรวจว่าแม่แบบไม่อ้างสิทธิ์ที่ไม่มีจริง */
const CODES = [
  'identity.member:read',
  'identity.member:manage',
  'identity.role:read',
  'identity.role:manage',
  'organization.company:read',
  'organization.company:manage',
  'organization.branch:read',
  'organization.branch:manage',
  'organization.business_unit:read',
  'organization.business_unit:manage',
  'organization.department:read',
  'organization.department:manage',
  'organization.cost_center:read',
  'organization.cost_center:manage',
  'organization.project_site:read',
  'organization.project_site:manage',
  'organization.fiscal_period:read',
  'organization.fiscal_period:manage',
  'organization.fiscal_period:close',
  'organization.numbering:read',
  'organization.numbering:manage',
  'organization.document_template:read',
  'organization.document_template:manage',
  'ledger.account:read',
  'ledger.account:manage',
  'ledger.journal:read',
  'ledger.journal:manage',
  'ledger.entry:read',
  'ledger.entry:manage',
  'ledger.entry:post',
  'ledger.report:read',
  'ledger.year_end:close',
  'inventory.uom:read',
  'inventory.uom:manage',
  'inventory.category:read',
  'inventory.category:manage',
  'inventory.item:read',
  'inventory.item:manage',
  'inventory.warehouse:read',
  'inventory.warehouse:manage',
  'inventory.document:read',
  'inventory.document:manage',
  'inventory.document:post',
  'inventory.report:read',
  'inventory.settings:read',
  'inventory.settings:manage',
  'inventory.closing:read',
  'inventory.closing:post',
  'inventory.count:read',
  'inventory.count:manage',
  'finance.cash_account:read',
  'finance.cash_account:manage',
  'finance.receipt:read',
  'finance.receipt:post',
  'finance.payment:read',
  'finance.payment:post',
  'finance.transfer:read',
  'finance.transfer:post',
  'finance.settings:read',
  'finance.settings:manage',
  'finance.report:read',
  'finance.tax_filing:read',
  'finance.tax_filing:manage',
  'finance.reconciliation:read',
  'finance.reconciliation:manage',
  'purchasing.settings:read',
  'purchasing.settings:manage',
  'purchasing.supplier:read',
  'purchasing.supplier:manage',
  'purchasing.order:read',
  'purchasing.order:manage',
  'purchasing.order:approve',
  'purchasing.receipt:read',
  'purchasing.receipt:post',
  'purchasing.invoice:read',
  'purchasing.invoice:post',
  'purchasing.work_order:read',
  'purchasing.work_order:manage',
  'purchasing.work_order:approve',
  'purchasing.service_acceptance:read',
  'purchasing.service_acceptance:post',
  'purchasing.service_invoice:read',
  'purchasing.service_invoice:post',
  'purchasing.deposit:read',
  'purchasing.deposit:post',
  'purchasing.report:read',
  'sales.settings:read',
  'sales.settings:manage',
  'sales.customer:read',
  'sales.customer:manage',
  'sales.price:read',
  'sales.price:manage',
  'sales.quotation:read',
  'sales.quotation:manage',
  'sales.order:read',
  'sales.order:manage',
  'sales.order:approve',
  'sales.billing_note:read',
  'sales.billing_note:manage',
  'sales.invoice:read',
  'sales.invoice:post',
  'sales.report:read',
  'manufacturing.settings:read',
  'manufacturing.settings:manage',
  'manufacturing.bom:read',
  'manufacturing.bom:manage',
  'manufacturing.order:read',
  'manufacturing.order:manage',
  'manufacturing.report:read',
  'petty_cash.fund:read',
  'petty_cash.fund:manage',
  'petty_cash.voucher:read',
  'petty_cash.voucher:manage',
  'petty_cash.voucher:approve',
  'petty_cash.replenishment:read',
  'petty_cash.replenishment:post',
  'petty_cash.report:read',
  'hr.contractor:read',
  'hr.contractor:manage',
  'hr.timesheet:read',
  'hr.timesheet:manage',
  'hr.advance:read',
  'hr.advance:manage',
  'hr.pay_run:read',
  'hr.pay_run:manage',
  'hr.pay_run:approve',
  'hr.settings:read',
  'hr.settings:manage',
  'hr.report:read',
  'hr.employee:read',
  'hr.employee:manage',
  'hr.attendance:read',
  'hr.attendance:manage',
  'hr.payroll:read',
  'hr.payroll:manage',
  'hr.payroll:approve',
  'assets.asset:read',
  'assets.asset:manage',
  'assets.asset:dispose',
  'assets.depreciation:post',
  'assets.settings:manage',
  'assets.report:read',
  'audit.log:read',
]
const catalog: PermissionEntry[] = CODES.map((code) => {
  const [res = '', action = ''] = code.split(':')
  const i = res.indexOf('.')
  return { code, module: res.slice(0, i), resource: res.slice(i + 1), action }
})
const perms = (key: string) => templatePermissions(ROLE_TEMPLATES.find((t) => t.key === key)!, catalog)

describe('บทบาทสำเร็จรูป', () => {
  it('ทุกรูปแบบใน include / exclude ตรงกับสิทธิ์จริงอย่างน้อย 1 รายการ, รหัสไม่ซ้ำ', () => {
    for (const t of ROLE_TEMPLATES) {
      expect(perms(t.key).size, t.key).toBeGreaterThan(0)
      for (const p of [...t.include, ...(t.exclude ?? [])]) {
        expect(templatePermissions({ key: t.key, code: t.code, include: [p] }, catalog).size, `${t.key}: ${p}`).toBeGreaterThan(0)
      }
    }
    expect(new Set(ROLE_TEMPLATES.map((t) => t.code)).size).toBe(ROLE_TEMPLATES.length)
  })

  it('ทุกสิทธิ์ที่ไม่ใช่ read มี read ของข้อมูลเดียวกันด้วย', () => {
    for (const t of ROLE_TEMPLATES) {
      const s = perms(t.key)
      for (const code of s) {
        const [res] = code.split(':')
        if (CODES.includes(`${res}:read`)) expect(s.has(`${res}:read`), `${t.key}: ${code}`).toBe(true)
      }
    }
  })

  it('ขอบเขตของแต่ละบทบาท', () => {
    const sales = perms('sales')
    expect(sales.has('sales.order:manage')).toBe(true)
    expect(sales.has('sales.order:approve')).toBe(false)
    expect(sales.has('sales.settings:manage')).toBe(false)
    expect(sales.has('sales.settings:read')).toBe(true)
    expect(sales.has('inventory.item:manage')).toBe(false)
    expect(perms('salesManager').has('sales.order:approve')).toBe(true)
    const buyer = perms('purchasing')
    expect(buyer.has('purchasing.order:approve')).toBe(false)
    expect([...buyer].some((c) => c.startsWith('finance.'))).toBe(false)
    expect(perms('warehouse').has('inventory.closing:post')).toBe(false)
    expect(perms('accounting').has('ledger.year_end:close')).toBe(true)
    expect(perms('finance').has('finance.settings:manage')).toBe(false)
    expect(perms('finance').has('finance.receipt:post')).toBe(true)
    const viewer = perms('viewer')
    expect([...viewer].every((c) => c.endsWith(':read'))).toBe(true)
    expect([...viewer].some((c) => c.startsWith('identity.') || c === 'audit.log:read')).toBe(false)
    // ไม่มีแม่แบบใดจัดการผู้ใช้ / บทบาท (สงวนไว้ให้เจ้าของ)
    for (const t of ROLE_TEMPLATES) expect([...perms(t.key)].some((c) => c.startsWith('identity.')), t.key).toBe(false)
  })
})
