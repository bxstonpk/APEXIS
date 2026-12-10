import type { ReactNode } from 'react'
import { ButtonLink, SelectField, TextField, type Column } from '@/components'
import { texts } from '@/config'
import { companyPath } from '@/config/apps'
import { formatAmount, toUnits } from '@/features/accounting/money'
import { ListHeader, ListToolbar, ListView } from '@/features/lists/ListParts'
import { OpeningForm } from '@/features/opening/OpeningForm'
import { OpeningImport } from '@/features/opening/OpeningImport'
import { FormPage, loadItem, NoPermission, RefFilter } from '@/features/organization/pages'
import { DocActions, type DocAction } from '@/features/sales/Actions'
import { noCell, PaymentBadge } from '@/features/sales/pages'
import { dateText, EntryLink, Facts } from '@/features/sales/Views'
import { formatDate } from '@/lib/format'
import { can } from '@/lib/permissions'
import { getCompanyContext } from '@/lib/server/company'
import { listHrefFromBack, loadList, loadRef } from '@/lib/server/list'
import { param, type SearchParams } from '@/lib/url'
import { PurchaseStatus, VatBadge } from './pages'
import { TaxInvoicesPanel } from './TaxInvoicesPanel'
import { PURCHASE_DOC_QUERY_KEYS, purchasingApi, purchasingDocsApi, purchasingPage, type SupplierInvoice, type SupplierInvoiceSummary } from './types'

/** สิทธิ์ของเจ้าหนี้ยกมา = สิทธิ์ใบแจ้งหนี้ซื้อสินค้า */
const perm = { read: 'purchasing.invoice:read', post: 'purchasing.invoice:post' } as const

/**
 * เจ้าหนี้ยกมา (server) — ใบแจ้งหนี้ผู้ขายที่ค้างจ่าย ณ วันเริ่มใช้ระบบ: Dr บัญชีคู่ / Cr เจ้าหนี้
 * จ่ายเงินที่แอปการเงิน, อยู่ในอายุเจ้าหนี้ตามวันครบกำหนดเดิม — ไม่ใช่ยอดซื้อ / ภาษีซื้อของงวด
 * ภาษีซื้อยังไม่ถึงกำหนดในยอด → ใช้สิทธิเมื่อบันทึกใบกำกับภาษีที่ได้รับ
 */
export async function OpeningListPage({ companyId, sp }: { companyId: string; sp: SearchParams }) {
  const ctx = await getCompanyContext(companyId)
  if (!ctx) return null
  if (!can(ctx.permissions, perm.read)) return <NoPermission />
  const t = texts.purchasing
  const o = texts.opening
  const path = purchasingPage(companyId, 'openings')
  const canPost = can(ctx.permissions, perm.post)
  const createHref = canPost && `${path}/new`
  const [list, supplier] = await Promise.all([
    loadList<SupplierInvoiceSummary>(purchasingDocsApi.openings(companyId), sp, PURCHASE_DOC_QUERY_KEYS),
    loadRef(purchasingApi.suppliers(companyId), param(sp, 'supplier_id')),
  ])
  const columns: Column<SupplierInvoiceSummary>[] = [
    { key: 'date', header: t.columns.date, sortKey: 'date', render: (d) => <span className="whitespace-nowrap">{formatDate(d.date)}</span> },
    { key: 'no', header: t.columns.no, sortKey: 'document_no', render: (d) => noCell(path, d.id, d.document_no, list.query, '') },
    {
      key: 'supplier',
      header: t.columns.supplier,
      render: (d) => (
        <span className="block min-w-0">
          <span className="block truncate">{d.supplier.name}</span>
          <span className="block font-mono text-[12px] text-ink-muted">{d.supplier_invoice_no}</span>
        </span>
      ),
    },
    { key: 'due', header: o.fields.dueDate, hideOnMobile: true, render: (d) => <span className="whitespace-nowrap">{formatDate(d.due_date)}</span> },
    { key: 'gross', header: o.fields.amount, align: 'right', hideOnMobile: true, render: (d) => <span className="tabular-nums">{formatAmount(d.totals.gross)}</span> },
    {
      key: 'outstanding',
      header: o.fields.outstanding,
      align: 'right',
      render: (d) => <span className="font-medium tabular-nums">{d.status === 'cancelled' ? '–' : formatAmount(d.outstanding, { dashZero: true })}</span>,
    },
    { key: 'paid', header: t.facts.paid, hideOnMobile: true, render: (d) => <PaymentBadge outstanding={d.outstanding} status={d.status} /> },
    { key: 'status', header: t.columns.status, render: (d) => <PurchaseStatus kind="posted" status={d.status} /> },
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
      <ListToolbar q={param(sp, 'q')} keep={{ sort: param(sp, 'sort'), page_size: param(sp, 'page_size') }}>
        <SelectField
          name="status"
          label={texts.common.status}
          defaultValue={param(sp, 'status')}
          options={[{ value: '', label: texts.common.all }, ...Object.entries(t.statuses.posted).map(([value, label]) => ({ value, label }))]}
        />
        <RefFilter label={t.columns.supplier} name="supplier_id" source={purchasingApi.suppliers(companyId)} value={supplier} />
        <TextField name="start_date" type="date" label={texts.common.dateFrom} defaultValue={param(sp, 'start_date')} />
        <TextField name="end_date" type="date" label={texts.common.dateTo} defaultValue={param(sp, 'end_date')} />
      </ListToolbar>
      <ListView list={list} path={path} columns={columns} rowKey={(d) => d.id} sort={param(sp, 'sort') || '-date'} createHref={createHref} />
    </>
  )
}

export async function OpeningNewPage({ companyId }: { companyId: string }) {
  const ctx = await getCompanyContext(companyId)
  if (!ctx) return null
  if (!can(ctx.permissions, perm.post)) return <NoPermission />
  const t = texts.purchasing
  const path = purchasingPage(companyId, 'openings')
  return (
    <FormPage crumb={{ app: texts.apps.purchasing.name, label: t.openings.heading, href: path }} title={t.openings.newTitle}>
      <OpeningForm
        apiPath={purchasingDocsApi.openings(companyId)}
        party={{ field: 'supplier_id', label: t.columns.supplier, api: purchasingApi.suppliers(companyId), refField: 'supplier_invoice_no' }}
        accountsApi={purchasingDocsApi.accounts(companyId)}
        docsPath={path}
        listHref={path}
      />
    </FormPage>
  )
}

export async function OpeningImportPage({ companyId }: { companyId: string }) {
  const ctx = await getCompanyContext(companyId)
  if (!ctx) return null
  if (!can(ctx.permissions, perm.post)) return <NoPermission />
  const t = texts.purchasing
  const path = purchasingPage(companyId, 'openings')
  return (
    <FormPage crumb={{ app: texts.apps.purchasing.name, label: t.openings.heading, href: path }} title={t.openings.importTitle}>
      <OpeningImport
        importPath={`${purchasingDocsApi.openings(companyId)}/import`}
        codeField="supplier_code"
        refField="supplier_invoice_no"
        partyLabel={t.columns.supplier}
        accountsApi={purchasingDocsApi.accounts(companyId)}
        listHref={path}
      />
    </FormPage>
  )
}

export async function OpeningViewPage({ companyId, docId, sp }: { companyId: string; docId: string; sp: SearchParams }) {
  const ctx = await getCompanyContext(companyId)
  if (!ctx) return null
  const t = texts.purchasing
  const o = texts.opening
  const path = purchasingPage(companyId, 'openings')
  const listHref = listHrefFromBack(path, param(sp, 'back'), PURCHASE_DOC_QUERY_KEYS)
  const res = await loadItem<SupplierInvoice>(purchasingDocsApi.openings(companyId), docId, t.openings.notFound)
  if ('panel' in res) return res.panel
  const d = res.item
  const posted = d.status === 'posted'
  const has = (p: string) => can(ctx.permissions, p)
  const canPost = has(perm.post)
  const vat = toUnits(d.totals.vat) > 0n
  const unpaid = posted && toUnits(d.outstanding) === toUnits(d.totals.gross)
  const entryBase = has('ledger.entry:read') ? companyPath(companyId, 'accounting', 'entries') : null
  const actions: DocAction[] = []
  if (unpaid && canPost) actions.push({ kind: 'patch', status: 'cancelled', label: t.actions.cancelDoc, confirm: t.actions.confirm.cancelDoc, danger: true })
  const facts: [string, ReactNode][] = [
    [t.columns.supplier, `${d.supplier.code} ${d.supplier.name}`],
    [o.fields.reference, d.supplier_invoice_no],
    [o.fields.date, dateText(d.date)],
    [o.fields.dueDate, dateText(d.due_date)],
    [o.fields.description, d.description],
    [t.facts.entry, <EntryLink key="e" href={d.entry_id && entryBase ? `${entryBase}/${d.entry_id}` : null} no={d.entry_no} />],
  ]
  const amounts: [string, string][] = [
    [o.fields.amount, d.totals.gross],
    ...(vat ? ([[o.fields.undueVat, d.totals.vat]] as [string, string][]) : []),
    [o.fields.settled, d.paid_amount],
    [o.fields.outstanding, posted ? d.outstanding : '0'],
  ]
  return (
    <FormPage
      crumb={{ app: texts.apps.purchasing.name, label: t.openings.heading, href: listHref }}
      title={d.document_no}
      description={`${d.supplier.name} · ${d.supplier_invoice_no}`}
      aside={
        <span className="flex flex-wrap items-center gap-2">
          {posted && vat && <VatBadge status={d.vat_status} />}
          <PaymentBadge outstanding={d.outstanding} status={d.status} />
          <PurchaseStatus kind="posted" status={d.status} />
        </span>
      }
    >
      <div className="flex flex-col gap-6">
        <DocActions apiPath={`${purchasingDocsApi.openings(companyId)}/${d.id}`} listHref={listHref} docNo={d.document_no} actions={actions} />
        <Facts items={facts} />
        <dl className="grid gap-3 rounded-(--radius-panel) border border-line bg-surface p-5 text-sm shadow-card sm:grid-cols-2 lg:grid-cols-4">
          {amounts.map(([label, v]) => (
            <div key={label}>
              <dt className="text-[13px] text-ink-muted">{label}</dt>
              <dd className="mt-0.5 text-[17px] font-semibold tabular-nums">{formatAmount(v)}</dd>
            </div>
          ))}
        </dl>
        {vat && (
          <TaxInvoicesPanel
            apiPath={`${purchasingDocsApi.openings(companyId)}/${d.id}/tax-invoices`}
            records={d.tax_invoices ?? []}
            withInvoice={null}
            undue={d.vat_undue ?? '0'}
            suggested={d.vat_suggested ?? '0'}
            canPost={posted && canPost}
            entryBase={entryBase}
          />
        )}
      </div>
    </FormPage>
  )
}
