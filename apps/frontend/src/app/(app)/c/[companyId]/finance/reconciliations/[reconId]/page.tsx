import { Printer, Scale } from 'lucide-react'
import type { Metadata } from 'next'
import { Badge, ButtonLink, type Column } from '@/components'
import { format, texts } from '@/config'
import { formatAmount, toUnits } from '@/features/accounting/money'
import { TableSection } from '@/features/assets/Views'
import { ReconSummaryPanel, ReopenButton } from '@/features/finance/ReconWorkspace'
import { accountLabel, RECON_QUERY_KEYS, reconApi, reconPage, reconPerms, workspaceHref, type ReconItem, type Reconciliation } from '@/features/finance/reconcile'
import { monthLabel } from '@/features/finance/tax'
import { FormPage, loadItem } from '@/features/organization/pages'
import { PrintButton } from '@/features/payroll/PrintButton'
import { Facts } from '@/features/sales/Views'
import { formatDate } from '@/lib/format'
import { can } from '@/lib/permissions'
import { getCompanyContext } from '@/lib/server/company'
import { listHrefFromBack } from '@/lib/server/list'
import { param, type SearchParams } from '@/lib/url'

export const metadata: Metadata = { title: texts.finance.reconcile.pageTitle }

type Props = { params: Promise<{ companyId: string; reconId: string }>; searchParams: Promise<SearchParams> }

/** เอกสารกระทบยอดเดือนที่ปิดแล้ว: ยอดสองฝั่ง + รายการกระทบยอด 4 กลุ่ม (ภาพ ณ ตอนปิด) — เปิดใหม่ได้เฉพาะเดือนล่าสุด */
export default async function Page({ params, searchParams }: Props) {
  const { companyId, reconId } = await params
  const ctx = await getCompanyContext(companyId)
  if (!ctx) return null
  const t = texts.finance.reconcile
  const s = t.summary
  const base = reconPage(companyId)
  const listHref = listHrefFromBack(base, param(await searchParams, 'back'), RECON_QUERY_KEYS)
  const res = await loadItem<Reconciliation>(reconApi.reconciliations(companyId), reconId, t.doc.notFound)
  if ('panel' in res) return res.panel
  const x = res.item
  const period = monthLabel(x.period)
  const groups: { id: string; title: string; rows: ReconItem[] }[] = [
    { id: 'dit', title: s.depositsInTransit, rows: x.items.filter((i) => i.side === 'book' && toUnits(i.amount) > 0n) },
    { id: 'op', title: s.outstandingPayments, rows: x.items.filter((i) => i.side === 'book' && toUnits(i.amount) < 0n) },
    { id: 'bc', title: s.bankCredits, rows: x.items.filter((i) => i.side === 'statement' && toUnits(i.amount) > 0n) },
    { id: 'bd', title: s.bankDebits, rows: x.items.filter((i) => i.side === 'statement' && toUnits(i.amount) < 0n) },
  ].filter((g) => g.rows.length > 0)
  const columns: Column<ReconItem>[] = [
    { key: 'date', header: t.cols.date, render: (i) => <span className="whitespace-nowrap">{formatDate(i.date)}</span> },
    { key: 'entry', header: t.cols.entry, hideOnMobile: true, render: (i) => <span className="font-mono text-[13px]">{i.entry_no || (i.opening_item_id ? t.opening.item : '–')}</span> },
    { key: 'description', header: t.cols.description, render: (i) => i.description || '–' },
    { key: 'reference', header: t.cols.reference, hideOnMobile: true, render: (i) => i.reference || '–' },
    { key: 'amount', header: t.cols.amount, align: 'right', render: (i) => <span className="tabular-nums whitespace-nowrap">{formatAmount(i.amount, { parens: false }).replace(/^-/, '')}</span> },
  ]
  return (
    <FormPage
      crumb={{ app: texts.apps.finance.name, label: t.history, href: listHref }}
      title={format(t.doc.title, { account: x.cash_account.name, period })}
      description={t.doc.report}
      aside={
        <Badge tone={x.status === 'closed' ? 'success' : 'neutral'} dot>
          {t.statuses[x.status] ?? x.status}
        </Badge>
      }
    >
      <div className="flex flex-col gap-6">
        <div className="flex flex-wrap items-start justify-between gap-3 print:hidden">
          <div className="flex flex-wrap gap-2">
            <PrintButton>
              <Printer aria-hidden />
              {t.actions.print}
            </PrintButton>
            <ButtonLink href={workspaceHref(companyId, x.cash_account.id)} variant="secondary">
              <Scale aria-hidden />
              {t.open}
            </ButtonLink>
          </div>
          {x.status === 'closed' && can(ctx.permissions, reconPerms.manage) && <ReopenButton companyId={companyId} id={x.id} periodText={period} />}
        </div>
        <Facts
          items={[
            [t.account, accountLabel(x.cash_account)],
            [t.doc.endDate, formatDate(x.end_date)],
            [t.doc.closedAt, formatDate(x.closed_at)],
            ...(x.reopened_at ? [[t.doc.reopenedAt, formatDate(x.reopened_at)] as [string, string]] : []),
          ]}
        />
        <ReconSummaryPanel totals={x.totals} />
        {groups.map((g) => (
          <TableSection<ReconItem>
            key={g.id}
            id={`recon-${g.id}`}
            title={g.title}
            rows={g.rows}
            rowKey={(i) => `${i.side}-${i.statement_line_id ?? i.opening_item_id ?? `${i.entry_id}:${i.line_no}`}`}
            columns={columns}
          />
        ))}
      </div>
    </FormPage>
  )
}
