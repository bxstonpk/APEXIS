import type { Metadata } from 'next'
import Form from 'next/form'
import Link from 'next/link'
import { Button, SelectField, type Column } from '@/components'
import { texts } from '@/config'
import { formatAmount } from '@/features/accounting/money'
import { entryHref, faApi, faPage, faPerms, periodText, RUN_QUERY_KEYS, yearOptions, type RunRow } from '@/features/assets/types'
import { RunStatus } from '@/features/assets/Views'
import { ListHeader, ListView, rowHref, rowLinkClass } from '@/features/lists/ListParts'
import { statusFilterOptions } from '@/features/organization/resources'
import { dateText, EntryLink } from '@/features/sales/Views'
import { today } from '@/lib/format'
import { can } from '@/lib/permissions'
import { getCompanyContext } from '@/lib/server/company'
import { loadList } from '@/lib/server/list'
import { param, type SearchParams } from '@/lib/url'

export const metadata: Metadata = { title: texts.assets.runs.pageTitle }

type Props = { params: Promise<{ companyId: string }>; searchParams: Promise<SearchParams> }

/** ค่าเสื่อมราคาประจำเดือน — หนึ่งงวดต่อเดือน เรียงงวดล่าสุดก่อน */
export default async function Page({ params, searchParams }: Props) {
  const { companyId } = await params
  const sp = await searchParams
  const ctx = await getCompanyContext(companyId)
  if (!ctx) return null
  const t = texts.assets.runs
  const f = t.fields
  const path = faPage(companyId, 'depreciation')
  const list = await loadList<RunRow>(faApi.runs(companyId), sp, RUN_QUERY_KEYS)
  const createHref = can(ctx.permissions, faPerms.depreciationPost) && `${path}/new`
  const canEntry = can(ctx.permissions, faPerms.entryRead)
  const columns: Column<RunRow>[] = [
    {
      key: 'no',
      header: f.no,
      render: (x) => (
        <Link href={rowHref(path, x.id, list.query)} className={`${rowLinkClass} font-mono text-[13px] whitespace-nowrap`}>
          {x.document_no}
        </Link>
      ),
    },
    { key: 'period', header: f.period, sortKey: 'period', render: (x) => <span className="whitespace-nowrap">{periodText(x.year, x.month)}</span> },
    { key: 'date', header: f.date, hideOnMobile: true, render: (x) => <span className="whitespace-nowrap">{dateText(x.date)}</span> },
    { key: 'assets', header: f.assets, align: 'right', hideOnMobile: true, render: (x) => <span className="tabular-nums">{x.asset_count}</span> },
    { key: 'total', header: f.total, align: 'right', render: (x) => <span className="tabular-nums whitespace-nowrap">{formatAmount(x.total)}</span> },
    { key: 'entry', header: f.entry, hideOnMobile: true, render: (x) => <EntryLink href={entryHref(companyId, x.entry_id, canEntry)} no={x.entry_no} /> },
    { key: 'status', header: texts.common.status, render: (x) => <RunStatus status={x.status} /> },
  ]
  const year = Number(today().slice(0, 4))
  return (
    <>
      <ListHeader title={t.heading} createHref={createHref} count={list.error ? undefined : list.meta.total} />
      <Form action="" className="mb-3 flex flex-wrap items-end gap-2">
        <SelectField name="year" label={f.year} defaultValue={param(sp, 'year')} options={[{ value: '', label: texts.common.all }, ...yearOptions(year)]} />
        <SelectField name="status" label={texts.common.status} defaultValue={param(sp, 'status')} options={statusFilterOptions(texts.assets.runStatuses)} />
        {param(sp, 'page_size') && <input type="hidden" name="page_size" value={param(sp, 'page_size')} />}
        <Button type="submit" variant="secondary">
          {texts.common.search}
        </Button>
      </Form>
      <ListView list={list} path={path} columns={columns} rowKey={(x) => x.id} sort={param(sp, 'sort') || '-period'} createHref={createHref} />
    </>
  )
}
