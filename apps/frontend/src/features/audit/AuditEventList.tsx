import { Pencil, Plus, RefreshCw, Trash2, type LucideIcon } from 'lucide-react'
import Link from 'next/link'
import { format, texts } from '@/config'
import { cx } from '@/lib/cx'
import { formatDate } from '@/lib/format'
import type { AuditAction, AuditEvent, AuditFieldChange, AuditValue } from './types'

const t = texts.audit

const actionStyle: Record<AuditAction, { icon: LucideIcon; tone: string }> = {
  create: { icon: Plus, tone: 'bg-success-soft text-success' },
  update: { icon: Pencil, tone: 'bg-info-soft text-primary' },
  status: { icon: RefreshCw, tone: 'bg-warning-soft text-warning' },
  delete: { icon: Trash2, tone: 'bg-danger-soft text-danger' },
}

const timeFormat = new Intl.DateTimeFormat('th-TH', { day: 'numeric', month: 'short', year: 'numeric', hour: '2-digit', minute: '2-digit' })
const isoDate = /^\d{4}-\d{2}-\d{2}(T00:00:00(\.0+)?(Z|\+00:00))?$/
const isoTime = /^\d{4}-\d{2}-\d{2}T\d{2}:\d{2}/
const uuid = /^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$/i

export function formatTime(iso: string): string {
  const d = new Date(iso)
  return Number.isNaN(d.getTime()) ? iso : timeFormat.format(d)
}

export function tableName(table: string): string {
  return t.tables[table] ?? table
}

export function fieldName(field: string): string {
  return t.fields[field] ?? field
}

/** ค่าที่อ่านได้: วันที่ / เวลาแบบไทย, ใช่-ไม่ใช่, สถานะ, id อ้างอิงแบบย่อ */
export function formatValue(v: AuditValue): string {
  if (v === null || v === '') return '–'
  if (typeof v === 'boolean') return v ? t.yes : t.no
  if (typeof v === 'number') return v.toLocaleString('th-TH', { maximumFractionDigits: 6 })
  if (isoDate.test(v)) return formatDate(v)
  if (isoTime.test(v)) return formatTime(v)
  if (uuid.test(v)) return `#${v.slice(-8)}`
  return t.values[v] ?? v
}

function ActionBadge({ action }: { action: AuditAction }) {
  const s = actionStyle[action] ?? actionStyle.update
  const Icon = s.icon
  return (
    <span className={cx('inline-flex items-center gap-1 rounded-full px-2 py-0.5 text-xs font-medium whitespace-nowrap', s.tone)}>
      <Icon aria-hidden className="size-3" strokeWidth={2.5} />
      {t.actions[action] ?? action}
    </span>
  )
}

/** ตารางค่าเดิม → ใหม่ — สร้าง = แสดงเฉพาะค่าใหม่, ลบ = เฉพาะค่าเดิม */
function Changes({ changes, action }: { changes: AuditFieldChange[]; action: AuditAction }) {
  if (changes.length === 0) return null
  const showBefore = action !== 'create'
  const showAfter = action !== 'delete'
  return (
    <table className="w-full table-fixed text-[13px]">
      <thead className="sr-only">
        <tr>
          <th scope="col">{t.field}</th>
          {showBefore && <th scope="col">{t.before}</th>}
          {showAfter && <th scope="col">{t.after}</th>}
        </tr>
      </thead>
      <tbody>
        {changes.map((c) => (
          <tr key={c.field} className="align-top">
            <th scope="row" className="w-2/5 py-0.5 pr-3 text-left font-normal text-ink-muted">
              {fieldName(c.field)}
            </th>
            <td className="py-0.5 [overflow-wrap:anywhere]">
              {showBefore && showAfter ? (
                <span className="inline-flex flex-wrap items-baseline gap-x-1.5">
                  <del className="text-ink-subtle decoration-ink-subtle/60">{formatValue(c.before)}</del>
                  <span aria-hidden className="text-ink-subtle">→</span>
                  <ins className="font-medium text-ink no-underline">{formatValue(c.after)}</ins>
                </span>
              ) : (
                <span className={cx(showBefore && 'text-ink-subtle line-through')}>{formatValue(showBefore ? c.before : c.after)}</span>
              )}
            </td>
          </tr>
        ))}
      </tbody>
    </table>
  )
}

/** บรรทัดเลขที่ (line_no) = "บรรทัด n" (มีหลายตาราง = นำด้วยชื่อตาราง), คีย์อื่น = ชื่อตาราง: คีย์ */
function lineLabel(table: string, key: string, multi: boolean): string {
  if (/^\d+$/.test(key)) return (multi ? `${tableName(table)} · ` : '') + format(t.line, { key })
  return key ? `${tableName(table)}: ${formatValue(key)}` : tableName(table)
}

export type AuditEventListProps = {
  events: AuditEvent[]
  /** แสดงชื่อรายการ (หน้ารวม) — ในหน้าต่างประวัติของรายการเดียวไม่ต้อง */
  showEntity?: boolean
  /** ลิงก์กรองตามรายการ / ผู้ใช้ (หน้ารวม) */
  entityHref?: (e: AuditEvent) => string
  userHref?: (e: AuditEvent) => string
}

/** รายการเหตุการณ์แบบเส้นเวลา: การกระทำ · รายการ · ผู้ใช้ · เวลา แล้วค่าที่เปลี่ยน (รวมบรรทัดของเอกสาร) */
export function AuditEventList({ events, showEntity = false, entityHref, userHref }: AuditEventListProps) {
  return (
    <ol className="divide-y divide-line">
      {events.map((e, i) => {
        const userName = e.user ? e.user.name || t.former : t.system
        const multi = new Set(e.lines.map((l) => l.table)).size > 1
        return (
          <li key={`${e.entity_id}-${e.at}-${i}`} className="px-4 py-3">
            <div className="flex flex-wrap items-center gap-x-2 gap-y-1">
              <ActionBadge action={e.action} />
              {showEntity && (
                <span className="min-w-0 text-sm">
                  <span className="text-ink-muted">{tableName(e.entity_type)}</span>
                  {e.label && (
                    <>
                      {' '}
                      {entityHref ? (
                        <Link href={entityHref(e)} title={t.filters.entity} className="font-medium text-primary hover:underline">
                          {e.label}
                        </Link>
                      ) : (
                        <span className="font-medium">{e.label}</span>
                      )}
                    </>
                  )}
                </span>
              )}
              <span className="ml-auto flex items-center gap-2 text-[13px] text-ink-muted">
                {userHref && e.user ? (
                  <Link href={userHref(e)} title={t.filters.user} className="hover:text-primary hover:underline">
                    {userName}
                  </Link>
                ) : (
                  <span>{userName}</span>
                )}
                <span aria-hidden>·</span>
                <time dateTime={e.at} className="tabular-nums">
                  {formatTime(e.at)}
                </time>
              </span>
            </div>
            {(e.changes.length > 0 || e.lines.length > 0) && (
              <div className="mt-2 space-y-2 rounded-(--radius-control) bg-subtle px-3 py-2">
                <Changes changes={e.changes} action={e.action} />
                {e.lines.map((l) => (
                  <div key={`${l.table}-${l.key}`}>
                    <div className="flex items-center gap-2 text-[13px] font-medium">
                      <ActionBadge action={l.action} />
                      <span>{lineLabel(l.table, l.key, multi)}</span>
                    </div>
                    {l.changes.length > 0 && (
                      <div className="mt-1 border-l-2 border-line pl-3">
                        <Changes changes={l.changes} action={l.action} />
                      </div>
                    )}
                  </div>
                ))}
              </div>
            )}
          </li>
        )
      })}
    </ol>
  )
}
