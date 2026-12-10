import type { ReactNode } from 'react'
import { ButtonLink, type Column } from '@/components'
import { texts } from '@/config'
import { companyPath } from '@/config/apps'
import { formatAmount, toUnits } from '@/features/accounting/money'
import { ListHeader, ListView } from '@/features/lists/ListParts'
import { FormPage, loadItem, NoPermission } from '@/features/organization/pages'
import { OpeningForm } from '@/features/opening/OpeningForm'
import { OpeningImport } from '@/features/opening/OpeningImport'
import { formatDate } from '@/lib/format'
import { can } from '@/lib/permissions'
import { getCompanyContext } from '@/lib/server/company'
import { listHrefFromBack, loadList, loadRef } from '@/lib/server/list'
import { param, type SearchParams } from '@/lib/url'
import { DocActions, type DocAction } from './Actions'
import { DocFilters, noCell, PaymentBadge, SalesStatus } from './pages'
import { DOC_QUERY_KEYS, perms, salesApi, salesPage, type Invoice, type InvoiceSummary } from './types'
import { dateText, EntryLink, Facts } from './Views'

/**
 * ลูกหนี้ยกมา (server) — ใบแจ้งหนี้ที่ค้างรับ ณ วันเริ่มใช้ระบบ: Dr ลูกหนี้ / Cr บัญชีคู่
 * รับชำระที่แอปการเงิน, อยู่ในอายุลูกหนี้ตามวันครบกำหนดเดิม — ไม่ใช่ยอดขาย / ภาษีขายของงวด
 */
export async function OpeningListPage({ companyId, sp }: { companyId: string; sp: SearchParams }) {
  const ctx = await getCompanyContext(companyId)
  if (!ctx) return null
  const t = texts.sales
  const o = texts.opening
  const path = salesPage(companyId, 'openings')
  const canPost = can(ctx.permissions, perms.invoicePost)
  const createHref = canPost && `${path}/new`
  const [list, customer] = await Promise.all([
    loadList<InvoiceSummary & { reference?: string }>(salesApi.openings(companyId), sp, DOC_QUERY_KEYS),
    loadRef(salesApi.customers(companyId), param(sp, 'customer_id')),
  ])
  const columns: Column<InvoiceSummary>[] = [
    { key: 'date', header: t.columns.date, sortKey: 'date', render: (d) => <span className="whitespace-nowrap">{formatDate(d.date)}</span> },
    { key: 'no', header: t.columns.no, sortKey: 'document_no', render: (d) => noCell(path, d.id, d.document_no, list.query, '') },
    { key: 'customer', header: t.columns.customer, render: (d) => <span className="block truncate">{d.customer.name}</span> },
    { key: 'due', header: o.fields.dueDate, hideOnMobile: true, render: (d) => <span className="whitespace-nowrap">{formatDate(d.due_date)}</span> },
    { key: 'gross', header: o.fields.amount, align: 'right', hideOnMobile: true, render: (d) => <span className="tabular-nums">{formatAmount(d.totals.gross)}</span> },
    { key: 'outstanding', header: o.fields.outstanding, align: 'right', render: (d) => <span className="font-medium tabular-nums">{d.status === 'cancelled' ? '–' : formatAmount(d.outstanding, { dashZero: true })}</span> },
    { key: 'paid', header: t.fields.received, hideOnMobile: true, render: (d) => <PaymentBadge outstanding={d.outstanding} status={d.status} /> },
    { key: 'status', header: t.columns.status, render: (d) => <SalesStatus kind="posted" status={d.status} /> },
  ]
  return (
    <>
      <ListHeader
        title={t.openings.heading}
        createHref={createHref}
        count={list.error ? undefined : list.meta.total}
        actions={
          canPost ? (
            <ButtonLink href={`${path}/import`} variant="secondary">
              {o.import.action}
            </ButtonLink>
          ) : undefined
        }
      />
      <DocFilters sp={sp} companyId={companyId} kind="posted" customer={customer} />
      <ListView list={list} path={path} columns={columns} rowKey={(d) => d.id} sort={param(sp, 'sort') || '-date'} createHref={createHref} />
    </>
  )
}

export async function OpeningNewPage({ companyId }: { companyId: string }) {
  const ctx = await getCompanyContext(companyId)
  if (!ctx) return null
  if (!can(ctx.permissions, perms.invoicePost)) return <NoPermission />
  const t = texts.sales
  const path = salesPage(companyId, 'openings')
  return (
    <FormPage crumb={{ app: texts.apps.sales.name, label: t.openings.heading, href: path }} title={t.openings.newTitle}>
      <OpeningForm
        apiPath={salesApi.openings(companyId)}
        party={{ field: 'customer_id', label: t.fields.customer, api: salesApi.customers(companyId) }}
        accountsApi={salesApi.accounts(companyId)}
        docsPath={path}
        listHref={path}
      />
    </FormPage>
  )
}

export async function OpeningImportPage({ companyId }: { companyId: string }) {
  const ctx = await getCompanyContext(companyId)
  if (!ctx) return null
  if (!can(ctx.permissions, perms.invoicePost)) return <NoPermission />
  const t = texts.sales
  const path = salesPage(companyId, 'openings')
  return (
    <FormPage crumb={{ app: texts.apps.sales.name, label: t.openings.heading, href: path }} title={t.openings.importTitle}>
      <OpeningImport
        importPath={`${salesApi.openings(companyId)}/import`}
        codeField="customer_code"
        partyLabel={t.fields.customer}
        accountsApi={salesApi.accounts(companyId)}
        listHref={path}
      />
    </FormPage>
  )
}

export async function OpeningViewPage({ companyId, docId, sp }: { companyId: string; docId: string; sp: SearchParams }) {
  const ctx = await getCompanyContext(companyId)
  if (!ctx) return null
  const t = texts.sales
  const o = texts.opening
  const path = salesPage(companyId, 'openings')
  const listHref = listHrefFromBack(path, param(sp, 'back'), DOC_QUERY_KEYS)
  const res = await loadItem<Invoice>(salesApi.openings(companyId), docId, t.openings.notFound)
  if ('panel' in res) return res.panel
  const d = res.item
  const has = (p: string) => can(ctx.permissions, p)
  const unpaid = d.status === 'posted' && toUnits(d.outstanding) === toUnits(d.totals.gross)
  const entryHref = d.entry_id && has('ledger.entry:read') ? `${companyPath(companyId, 'accounting', 'entries')}/${d.entry_id}` : null
  const actions: DocAction[] = []
  if (unpaid && has(perms.invoicePost)) actions.push({ kind: 'patch', status: 'cancelled', label: t.actions.cancelDoc, confirm: t.actions.confirm.cancelDoc, danger: true })
  const facts: [string, ReactNode][] = [
    [t.fields.customer, `${d.customer.code} ${d.customer.name}`],
    [o.fields.date, dateText(d.date)],
    [o.fields.dueDate, dateText(d.due_date)],
    [o.fields.reference, d.reference],
    [o.fields.description, d.description],
    [t.fields.entry, <EntryLink key="e" href={entryHref} no={d.entry_no} />],
  ]
  const amounts: [string, string][] = [
    [o.fields.amount, d.totals.gross],
    ...(toUnits(d.totals.vat) > 0n ? ([[o.fields.undueVat, d.vat_undue ?? '0']] as [string, string][]) : []),
    [o.fields.settled, d.received_amount],
    [o.fields.outstanding, d.status === 'posted' ? d.outstanding : '0'],
  ]
  return (
    <FormPage
      crumb={{ app: texts.apps.sales.name, label: t.openings.heading, href: listHref }}
      title={d.document_no}
      description={d.customer.name}
      aside={
        <span className="flex flex-wrap items-center gap-2">
          <PaymentBadge outstanding={d.outstanding} status={d.status} />
          <SalesStatus kind="posted" status={d.status} />
        </span>
      }
    >
      <div className="flex flex-col gap-6">
        <DocActions apiPath={`${salesApi.openings(companyId)}/${d.id}`} listHref={listHref} docNo={d.document_no} actions={actions} />
        <Facts items={facts} />
        <dl className="grid gap-3 rounded-(--radius-panel) border border-line bg-surface p-5 text-sm shadow-card sm:grid-cols-2 lg:grid-cols-4">
          {amounts.map(([label, v]) => (
            <div key={label}>
              <dt className="text-[13px] text-ink-muted">{label}</dt>
              <dd className="mt-0.5 text-[17px] font-semibold tabular-nums">{formatAmount(v)}</dd>
            </div>
          ))}
        </dl>
      </div>
    </FormPage>
  )
}
