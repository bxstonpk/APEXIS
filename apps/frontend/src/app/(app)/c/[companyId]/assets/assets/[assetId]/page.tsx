import type { Metadata } from 'next'
import Link from 'next/link'
import type { ReactNode } from 'react'
import { format, texts } from '@/config'
import { formatAmount } from '@/features/accounting/money'
import { AssetActions } from '@/features/assets/Actions'
import { AssetForm } from '@/features/assets/Forms'
import { loadCategories } from '@/features/assets/server'
import { ASSET_QUERY_KEYS, entryHref, faApi, faPage, faPerms, type Asset, type DepreciationRow, type TransferRow } from '@/features/assets/types'
import { AssetStatus, TableSection } from '@/features/assets/Views'
import { RefText } from '@/features/lists/ListParts'
import { FormPage, loadItem } from '@/features/organization/pages'
import { dateText, EntryLink, Facts } from '@/features/sales/Views'
import { can } from '@/lib/permissions'
import { getCompanyContext } from '@/lib/server/company'
import { listHrefFromBack } from '@/lib/server/list'
import { param, type SearchParams } from '@/lib/url'

export const metadata: Metadata = { title: texts.assets.assets.pageTitle }

type Props = { params: Promise<{ companyId: string; assetId: string }>; searchParams: Promise<SearchParams> }

const refText = (r: { code: string; name: string } | null | undefined) => (r ? `${r.code} ${r.name}` : '')

/**
 * ทรัพย์สิน — มูลค่า / ค่าเสื่อม + การกระทำ (โอนย้าย / จำหน่าย / ยกเลิก) + ฟอร์มแก้ไข (ใช้งานอยู่)
 * + ประวัติค่าเสื่อมและการโอนย้าย
 */
export default async function Page({ params, searchParams }: Props) {
  const { companyId, assetId } = await params
  const ctx = await getCompanyContext(companyId)
  if (!ctx) return null
  const t = texts.assets.assets
  const f = t.fields
  const path = faPage(companyId, 'assets')
  const listHref = listHrefFromBack(path, param(await searchParams, 'back'), ASSET_QUERY_KEYS)
  const res = await loadItem<Asset>(faApi.assets(companyId), assetId, t.notFound)
  if ('panel' in res) return res.panel
  const x = res.item
  const canManage = can(ctx.permissions, faPerms.assetManage)
  const canEntry = can(ctx.permissions, faPerms.entryRead)
  const entry = (id: string | null, no: string) => <EntryLink href={entryHref(companyId, id, canEntry)} no={no} />
  const money = (v: string, strong = false) => <span className={`tabular-nums${strong ? ' font-semibold' : ''}`}>{formatAmount(v)}</span>
  const editing = x.status === 'active' && canManage
  const runsPath = faPage(companyId, 'depreciation')

  const source =
    x.source.kind === 'ledger' ? (
      <span>
        {texts.assets.sourceKinds.ledger} · {entry(x.source.entry_id, `${x.source.entry_no} #${x.source.line_no}`)}
      </span>
    ) : (
      format(t.sourceText.opening, { date: dateText(x.source.opening_as_of) })
    )
  const facts: [string, ReactNode][] = [
    [f.category, refText(x.category)],
    [f.source, source],
    [f.acquiredOn, dateText(x.acquired_on)],
    [f.inServiceOn, dateText(x.in_service_on)],
    [f.cost, money(x.cost)],
    [f.accumulated, money(x.accumulated_depreciation)],
    [f.bookValue, money(x.book_value, true)],
  ]
  if (x.depreciable) {
    facts.push(
      [f.salvage, money(x.salvage_value)],
      [f.life, String(x.useful_life_months)],
      [f.monthly, money(x.monthly_depreciation)],
      [f.fullyDepreciatedOn, dateText(x.fully_depreciated_on)],
    )
    if (x.source.kind === 'opening') facts.push([f.openingAccumulated, money(x.source.opening_accumulated)])
  } else {
    facts.push([f.life, f.notDepreciable])
  }
  facts.push([f.department, refText(x.department)], [f.location, x.location], [f.costAccount, refText(x.cost_account)])
  if (x.depreciable) facts.push([f.accumAccount, refText(x.accumulated_account)], [f.expenseAccount, refText(x.expense_account)])
  if (!editing && x.note) facts.push([f.note, x.note])

  const d = t.disposal
  const h = t.history
  const tr = t.transfers
  return (
    <FormPage crumb={{ app: texts.apps.assets.name, label: t.heading, href: listHref }} title={x.asset_no} description={x.name}
      aside={<AssetStatus status={x.status} />}>
      <div className="flex flex-col gap-6">
        <AssetActions apiPath={`${faApi.assets(companyId)}/${x.id}`} departmentsApi={faApi.departments(companyId)} asset={x} canManage={canManage}
          canDispose={can(ctx.permissions, faPerms.assetDispose)} />
        <Facts items={facts} />
        {x.disposal && (
          <section aria-labelledby="fa-disposal" className="flex flex-col gap-3">
            <h2 id="fa-disposal" className="text-[15px] font-semibold">
              {d.title}
            </h2>
            <Facts
              items={[
                [d.kind, texts.assets.disposalKinds[x.disposal.kind] ?? x.disposal.kind],
                [d.date, dateText(x.disposal.date)],
                [d.depreciation, money(x.disposal.depreciation)],
                [d.bookValue, money(x.disposal.book_value, true)],
                [d.entry, entry(x.disposal.entry_id, x.disposal.entry_no)],
                [d.reference, x.disposal.reference],
                [d.note, x.disposal.note],
              ]}
            />
          </section>
        )}
        {editing && (
          <AssetForm
            apiPath={faApi.assets(companyId)}
            sourcesApi={faApi.sources(companyId)}
            departmentsApi={faApi.departments(companyId)}
            listHref={listHref}
            categories={await loadCategories(companyId, false)}
            canManage={canManage}
            asset={x}
          />
        )}
        {x.depreciable && (
          <TableSection<DepreciationRow>
            id="fa-history"
            title={h.title}
            rows={x.depreciation}
            rowKey={(r) => r.run_id}
            empty={h.empty}
            columns={[
              {
                key: 'no',
                header: h.run,
                render: (r) => (
                  <Link href={`${runsPath}/${r.run_id}`} className="font-mono text-[13px] whitespace-nowrap text-primary hover:underline">
                    {r.document_no}
                  </Link>
                ),
              },
              { key: 'date', header: h.date, render: (r) => <span className="whitespace-nowrap">{dateText(r.date)}</span> },
              { key: 'entry', header: h.entry, hideOnMobile: true, render: (r) => entry(r.entry_id, r.entry_no) },
              { key: 'amount', header: h.amount, align: 'right', render: (r) => money(r.amount) },
            ]}
          />
        )}
        {x.transfers.length > 0 && (
          <TableSection<TransferRow>
            id="fa-transfers"
            title={tr.title}
            rows={x.transfers}
            rowKey={(r) => r.created_at}
            columns={[
              { key: 'date', header: tr.date, render: (r) => <span className="whitespace-nowrap">{dateText(r.date)}</span> },
              {
                key: 'department',
                header: tr.department,
                render: (r) => (
                  <span className="inline-flex flex-wrap items-center gap-1.5">
                    <RefText value={r.from_department} />
                    <span aria-hidden>→</span>
                    <RefText value={r.to_department} />
                  </span>
                ),
              },
              { key: 'location', header: tr.location, hideOnMobile: true, render: (r) => `${r.from_location || '–'} → ${r.to_location || '–'}` },
              { key: 'note', header: tr.note, hideOnMobile: true, render: (r) => r.note },
            ]}
          />
        )}
      </div>
    </FormPage>
  )
}
