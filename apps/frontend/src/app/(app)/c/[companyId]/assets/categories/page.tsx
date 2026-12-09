import type { Metadata } from 'next'
import Link from 'next/link'
import { SelectField, type Column } from '@/components'
import { texts } from '@/config'
import { CATEGORY_QUERY_KEYS, faApi, faPage, faPerms, type Category } from '@/features/assets/types'
import { ListHeader, ListToolbar, ListView, RefText, rowHref, rowLinkClass, StatusBadge } from '@/features/lists/ListParts'
import { statusFilterOptions } from '@/features/organization/resources'
import { can } from '@/lib/permissions'
import { getCompanyContext } from '@/lib/server/company'
import { loadList } from '@/lib/server/list'
import { param, type SearchParams } from '@/lib/url'

export const metadata: Metadata = { title: texts.assets.categories.pageTitle }

type Props = { params: Promise<{ companyId: string }>; searchParams: Promise<SearchParams> }

/** หมวดทรัพย์สิน — บัญชีราคาทุน / ค่าเสื่อม และอายุการใช้งานเริ่มต้น */
export default async function Page({ params, searchParams }: Props) {
  const { companyId } = await params
  const sp = await searchParams
  const ctx = await getCompanyContext(companyId)
  if (!ctx) return null
  const t = texts.assets.categories
  const f = t.fields
  const path = faPage(companyId, 'categories')
  const list = await loadList<Category>(faApi.categories(companyId), sp, CATEGORY_QUERY_KEYS)
  const createHref = can(ctx.permissions, faPerms.settingsManage) && `${path}/new`
  const columns: Column<Category>[] = [
    {
      key: 'code',
      header: f.code,
      sortKey: 'code',
      render: (x) => (
        <Link href={rowHref(path, x.id, list.query)} className={`${rowLinkClass} font-mono text-[13px] whitespace-nowrap`}>
          {x.code}
        </Link>
      ),
    },
    { key: 'name', header: f.name, sortKey: 'name', render: (x) => x.name },
    { key: 'cost', header: f.costAccount, hideOnMobile: true, render: (x) => <RefText value={x.cost_account} /> },
    {
      key: 'life',
      header: f.life,
      align: 'right',
      render: (x) => <span className="tabular-nums">{x.depreciable ? x.useful_life_months : texts.assets.assets.fields.notDepreciable}</span>,
    },
    { key: 'count', header: f.assetCount, align: 'right', hideOnMobile: true, render: (x) => <span className="tabular-nums">{x.asset_count}</span> },
    { key: 'status', header: texts.common.status, render: (x) => <StatusBadge status={x.status} /> },
  ]
  return (
    <>
      <ListHeader title={t.heading} createHref={createHref} count={list.error ? undefined : list.meta.total} />
      <ListToolbar q={param(sp, 'q')} keep={{ sort: param(sp, 'sort'), page_size: param(sp, 'page_size') }}>
        <SelectField name="status" label={texts.common.status} defaultValue={param(sp, 'status')} options={statusFilterOptions()} />
      </ListToolbar>
      <ListView list={list} path={path} columns={columns} rowKey={(x) => x.id} sort={param(sp, 'sort') || 'code'} createHref={createHref} />
    </>
  )
}
