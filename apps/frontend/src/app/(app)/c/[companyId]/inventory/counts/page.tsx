import type { Metadata } from 'next'
import Link from 'next/link'
import { Badge, SelectField, TextField, type Column } from '@/components'
import { texts } from '@/config'
import { COUNT_QUERY_KEYS, COUNT_TONES, invApi, inventoryPage, invPerms, type CountSummary } from '@/features/inventory/types'
import { ListHeader, ListToolbar, ListView, rowHref, rowLinkClass } from '@/features/lists/ListParts'
import { RefFilter } from '@/features/organization/pages'
import { formatDate } from '@/lib/format'
import { can } from '@/lib/permissions'
import { getCompanyContext } from '@/lib/server/company'
import { loadList, loadRef } from '@/lib/server/list'
import { param, type SearchParams } from '@/lib/url'

export const metadata: Metadata = { title: texts.inventory.counts.pageTitle }

type Props = { params: Promise<{ companyId: string }>; searchParams: Promise<SearchParams> }

/** ใบตรวจนับ — กรองสถานะ / คลัง / ช่วงวันที่ใน URL (กรองและแบ่งหน้าใน DB) */
export default async function Page({ params, searchParams }: Props) {
  const { companyId } = await params
  const sp = await searchParams
  const ctx = await getCompanyContext(companyId)
  if (!ctx) return null
  const t = texts.inventory.counts
  const f = t.fields
  const path = inventoryPage(companyId, 'counts')
  const [list, warehouse] = await Promise.all([
    loadList<CountSummary>(invApi.counts(companyId), sp, COUNT_QUERY_KEYS),
    loadRef(invApi.warehouses(companyId), param(sp, 'warehouse_id')),
  ])
  const createHref = can(ctx.permissions, invPerms.countManage) && `${path}/new`
  const docs = inventoryPage(companyId, 'documents')
  const columns: Column<CountSummary>[] = [
    { key: 'date', header: f.date, sortKey: 'date', render: (c) => <span className="whitespace-nowrap">{formatDate(c.date)}</span> },
    {
      key: 'no',
      header: f.no,
      sortKey: 'count_no',
      render: (c) => (
        <Link href={rowHref(path, c.id, list.query)} className={`${rowLinkClass} font-mono text-[13px] whitespace-nowrap`}>
          {c.count_no || <span className="font-sans text-ink-muted italic">{t.statuses.draft}</span>}
        </Link>
      ),
    },
    {
      key: 'warehouse',
      header: f.warehouse,
      render: (c) => (
        <span className="block min-w-0">
          <span className="block">{c.warehouse.name}</span>
          {c.description && <span className="block truncate text-[12px] text-ink-muted">{c.description}</span>}
        </span>
      ),
    },
    { key: 'progress', header: f.progress, align: 'right', render: (c) => <span className="tabular-nums">{`${c.counted_count}/${c.line_count}`}</span> },
    { key: 'diff', header: f.differences, align: 'right', hideOnMobile: true, render: (c) => <span className="tabular-nums">{c.difference_count}</span> },
    {
      key: 'adjustment',
      header: f.adjustment,
      hideOnMobile: true,
      render: (c) =>
        c.adjustment ? (
          <Link href={`${docs}/${c.adjustment.id}`} className="font-mono text-[13px] text-primary hover:underline">
            {c.adjustment.document_no}
          </Link>
        ) : (
          <span className="text-ink-muted">–</span>
        ),
    },
    {
      key: 'status',
      header: texts.common.status,
      render: (c) => (
        <Badge tone={COUNT_TONES[c.status] ?? 'neutral'} dot>
          {t.statuses[c.status] ?? c.status}
        </Badge>
      ),
    },
  ]
  return (
    <>
      <ListHeader title={t.heading} createHref={createHref} count={list.error ? undefined : list.meta.total} />
      <ListToolbar q={param(sp, 'q')} keep={{ sort: param(sp, 'sort'), page_size: param(sp, 'page_size') }}>
        <SelectField
          name="status"
          label={texts.common.status}
          defaultValue={param(sp, 'status')}
          options={[{ value: '', label: texts.common.all }, ...Object.entries(t.statuses).map(([value, label]) => ({ value, label }))]}
        />
        <RefFilter label={f.warehouse} name="warehouse_id" source={invApi.warehouses(companyId)} value={warehouse} />
        <TextField name="start_date" type="date" label={texts.common.dateFrom} defaultValue={param(sp, 'start_date')} />
        <TextField name="end_date" type="date" label={texts.common.dateTo} defaultValue={param(sp, 'end_date')} />
      </ListToolbar>
      <ListView list={list} path={path} columns={columns} rowKey={(c) => c.id} sort={param(sp, 'sort') || '-date'} createHref={createHref} />
    </>
  )
}
