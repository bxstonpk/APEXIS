/** เหตุการณ์จาก GET /companies/{id}/audit-events — before / after เป็นค่า JSON ตามที่เก็บ (ข้อความ / ตัวเลข / true-false / null) */
export type AuditValue = string | number | boolean | null

export type AuditFieldChange = { field: string; before: AuditValue; after: AuditValue }

export type AuditLineChange = { table: string; key: string; action: AuditAction; changes: AuditFieldChange[] }

export type AuditAction = 'create' | 'update' | 'status' | 'delete'

export type AuditEvent = {
  at: string
  user: { id: string; name: string } | null
  module: string
  entity_type: string
  entity_id: string
  label: string
  action: AuditAction
  changes: AuditFieldChange[]
  lines: AuditLineChange[]
}

/** key ใน URL ของหน้าประวัติที่ส่งต่อให้ API */
export const auditQueryKeys = ['q', 'module', 'entity_type', 'entity_id', 'user_id', 'action', 'from', 'to', 'page', 'page_size'] as const

export const auditPermission = 'audit.log:read'

const uuid = /^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$/i

/** id ของรายการจาก URL หน้ารายละเอียด: segment สุดท้ายที่เป็น UUID (ข้าม /edit /print ...) — ไม่มี = ไม่ใช่หน้ารายการ */
export function entityIdFromPath(pathname: string): string | null {
  const parts = pathname.split('/').filter(Boolean)
  // /c/{companyId}/{app}/... — ไม่นับ companyId
  for (let i = parts.length - 1; i >= Math.max(3, parts.length - 2); i--) {
    if (uuid.test(parts[i]!)) return parts[i]!
  }
  return null
}
