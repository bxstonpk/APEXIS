import type { Metadata } from 'next'
import Link from 'next/link'
import { texts } from '@/config'
import { formatAmount } from '@/features/accounting/money'
import { ConfirmActions } from '@/features/assets/Actions'
import { entryHref, faApi, faPage, faPerms, periodText, RUN_QUERY_KEYS, type Run, type RunLine } from '@/features/assets/types'
import { RunStatus, TableSection } from '@/features/assets/Views'
import { RefText } from '@/features/lists/ListParts'
import { FormPage, loadItem } from '@/features/organization/pages'
import { dateText, EntryLink, Facts } from '@/features/sales/Views'
import { can } from '@/lib/permissions'
import { getCompanyContext } from '@/lib/server/company'
import { listHrefFromBack } from '@/lib/server/list'
import { param, type SearchParams } from '@/lib/url'

export const metadata: Metadata = { title: texts.assets.runs.pageTitle }

type Props = { params: Promise<{ companyId: string; runId: string }>; searchParams: Promise<SearchParams> }

/** รายการค่าเสื่อมของงวด — ยกเลิกได้เฉพาะงวดล่าสุด (backend ตรวจ) */
export default async function Page({ params, searchParams }: Props) {
  const { companyId, runId } = await params
  const ctx = await getCompanyContext(companyId)
  if (!ctx) return null
  const t = texts.assets.runs
  const f = t.fields
  const listHref = listHrefFromBack(faPage(companyId, 'depreciation'), param(await searchParams, 'back'), RUN_QUERY_KEYS)
  const res = await loadItem<Run>(faApi.runs(companyId), runId, t.notFound)
  if ('panel' in res) return res.panel
  const x = res.item
  const assetsPath = faPage(companyId, 'assets')
  const actions =
    x.status === 'posted' && can(ctx.permissions, faPerms.depreciationPost) ? [{ path: 'cancel', label: t.cancel, confirm: t.confirm.cancel, danger: true }] : []
  return (
    <FormPage crumb={{ app: texts.apps.assets.name, label: t.heading, href: listHref }} title={x.document_no} description={periodText(x.year, x.month)}
      aside={<RunStatus status={x.status} />}>
      <div className="flex flex-col gap-6">
        <ConfirmActions apiPath={`${faApi.runs(companyId)}/${x.id}`} docNo={x.document_no} actions={actions} />
        <Facts
          items={[
            [f.period, periodText(x.year, x.month)],
            [f.date, dateText(x.date)],
            [f.assets, String(x.asset_count)],
            [f.total, <span key="t" className="font-semibold tabular-nums">{formatAmount(x.total)}</span>],
            [f.entry, <EntryLink key="e" href={entryHref(companyId, x.entry_id, can(ctx.permissions, faPerms.entryRead))} no={x.entry_no} />],
          ]}
        />
        <TableSection<RunLine>
          id="fa-run-lines"
          title={t.heading}
          rows={x.lines}
          rowKey={(l) => l.asset.id}
          columns={[
            {
              key: 'asset',
              header: t.columns.asset,
              render: (l) => (
                <Link href={`${assetsPath}/${l.asset.id}`} className="inline-flex items-baseline gap-1.5 hover:underline">
                  <span className="font-mono text-[13px] text-primary">{l.asset.code}</span>
                  <span>{l.asset.name}</span>
                </Link>
              ),
            },
            { key: 'category', header: t.columns.category, hideOnMobile: true, render: (l) => l.category.name },
            { key: 'department', header: t.columns.department, hideOnMobile: true, render: (l) => <RefText value={l.department} /> },
            { key: 'amount', header: t.columns.amount, align: 'right', render: (l) => <span className="tabular-nums whitespace-nowrap">{formatAmount(l.amount)}</span> },
          ]}
        />
      </div>
    </FormPage>
  )
}
