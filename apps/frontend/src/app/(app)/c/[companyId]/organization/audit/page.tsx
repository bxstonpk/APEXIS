import type { Metadata } from 'next'
import { X } from 'lucide-react'
import Link from 'next/link'
import { Alert, Pagination, PageHeader, SelectField, TextField } from '@/components'
import { format, texts } from '@/config'
import { AuditEventList } from '@/features/audit/AuditEventList'
import { auditQueryKeys, type AuditEvent } from '@/features/audit/types'
import { ListToolbar } from '@/features/lists/ListParts'
import { getCompanyContext } from '@/lib/server/company'
import { loadList } from '@/lib/server/list'
import { param, withQuery, type SearchParams } from '@/lib/url'

export const metadata: Metadata = { title: texts.audit.pageTitle }

type Props = { params: Promise<{ companyId: string }>; searchParams: Promise<SearchParams> }

const t = texts.audit

/** ประวัติการใช้งานทั้งบริษัท — ตัวกรองอยู่ใน URL (ระบบงาน / การกระทำ / ช่วงวันที่ / เลขที่-รหัส / รายการ / ผู้ใช้) คิวรีเดียว */
export default async function Page({ params, searchParams }: Props) {
  const { companyId } = await params
  const sp = await searchParams
  const ctx = await getCompanyContext(companyId)
  if (!ctx) return null
  const list = await loadList<AuditEvent>(`/companies/${companyId}/audit-events`, sp, auditQueryKeys)
  const path = `/c/${companyId}/organization/audit`
  const all = { value: '', label: t.filters.all }
  const moduleOptions = [all, ...Object.entries(t.modules).map(([value, label]) => ({ value, label }))]
  const actionOptions = [all, ...Object.entries(t.actions).map(([value, label]) => ({ value, label }))]
  const entityId = param(sp, 'entity_id')
  const userId = param(sp, 'user_id')
  // ตัวกรองที่มาจากการกดชื่อรายการ / ผู้ใช้ — แสดงเป็นป้ายที่กดเอาออกได้
  const scoped = list.rows[0]
  const chips = [
    entityId && { key: 'entity_id', label: `${t.filters.entity}${scoped?.entity_id === entityId && scoped.label ? `: ${scoped.label}` : ''}` },
    userId && { key: 'user_id', label: `${t.filters.user}${scoped?.user?.id === userId && scoped.user.name ? `: ${scoped.user.name}` : ''}` },
  ].filter(Boolean) as { key: string; label: string }[]

  return (
    <>
      <PageHeader title={t.heading} description={list.error ? undefined : format(texts.common.count, { n: list.meta.total.toLocaleString('th-TH') })} />
      <ListToolbar q={param(sp, 'q')} keep={{ entity_id: entityId, user_id: userId, page_size: param(sp, 'page_size') }}>
        <SelectField name="module" label={t.filters.module} defaultValue={param(sp, 'module')} options={moduleOptions} />
        <SelectField name="action" label={t.filters.action} defaultValue={param(sp, 'action')} options={actionOptions} />
        <TextField name="from" type="date" label={t.filters.start} defaultValue={param(sp, 'from')} />
        <TextField name="to" type="date" label={t.filters.end} defaultValue={param(sp, 'to')} />
      </ListToolbar>
      {chips.length > 0 && (
        <div className="mb-3 flex flex-wrap gap-2">
          {chips.map((c) => (
            <Link
              key={c.key}
              href={withQuery(path, list.query, { [c.key]: null, page: null })}
              className="inline-flex min-h-8 items-center gap-1.5 rounded-full border border-line-strong bg-surface px-3 text-[13px] hover:bg-neutral-soft"
            >
              {c.label}
              <X aria-hidden className="size-3.5 text-ink-muted" />
              <span className="sr-only">{texts.common.clearFilters}</span>
            </Link>
          ))}
        </div>
      )}
      {list.error ? (
        <Alert tone="error">{list.error}</Alert>
      ) : (
        <div className="overflow-hidden rounded-(--radius-panel) border border-line bg-surface shadow-card">
          {list.rows.length === 0 ? (
            <p className="px-4 py-14 text-center text-sm text-ink-muted">{[...list.query.keys()].some((k) => !['page', 'page_size'].includes(k)) ? texts.common.noMatch : t.empty}</p>
          ) : (
            <AuditEventList
              events={list.rows}
              showEntity
              entityHref={(e) => withQuery(path, {}, { entity_id: e.entity_id })}
              userHref={(e) => withQuery(path, {}, { user_id: e.user?.id ?? null })}
            />
          )}
          <div className="border-t border-line bg-subtle px-4 py-2.5">
            <Pagination
              page={list.meta.page}
              pageSize={list.meta.page_size}
              total={list.meta.total}
              href={(page) => withQuery(path, list.query, { page })}
              labels={texts.common.pagination}
            />
          </div>
        </div>
      )}
    </>
  )
}
