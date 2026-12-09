import type { ReactNode } from 'react'
import { SelectField, TextField, type Column } from '@/components'
import { format, texts } from '@/config'
import { companyPath } from '@/config/apps'
import { formatAmount, toUnits } from '@/features/accounting/money'
import { ListHeader, ListToolbar, ListView } from '@/features/lists/ListParts'
import { FormPage, loadItem, NoPermission, RefFilter } from '@/features/organization/pages'
import { DocActions, type DocAction } from '@/features/sales/Actions'
import { noCell, PaymentBadge } from '@/features/sales/pages'
import { branchLabel } from '@/features/sales/PrintDocument'
import { dateText, EntryLink, Facts } from '@/features/sales/Views'
import { MessagePanel } from '@/features/shell'
import { formatDate } from '@/lib/format'
import { can } from '@/lib/permissions'
import { getCompanyContext } from '@/lib/server/company'
import { listHrefFromBack, loadList, loadRef } from '@/lib/server/list'
import { param, type SearchParams } from '@/lib/url'
import { SupplierDepositForm } from './DepositForm'
import { flowTexts, PurchaseStatus, VatBadge } from './pages'
import { TaxInvoicesPanel } from './TaxInvoicesPanel'
import {
  depositFlow,
  flows,
  PURCHASE_DOC_QUERY_KEYS,
  purchasingApi,
  purchasingPage,
  type PurchaseOrder,
  type SupplierInvoice,
  type SupplierInvoiceSummary,
} from './types'

/**
 * มัดจำจ่ายผู้ขาย (server) — ตามใบสั่งซื้อ / ใบสั่งจ้างที่อนุมัติแล้ว; ตั้งเจ้าหนี้ทันที, จ่ายเงินที่แอปการเงิน
 * จ่ายครบแล้วจึงหักในซื้อสินค้า / ซื้อบริการ (คงเหลือหักได้ = ก่อน VAT); ภาษีซื้อรอใบกำกับจนกว่าจะบันทึกใบกำกับที่ได้รับ
 */
export async function SupplierDepositListPage({ companyId, sp }: { companyId: string; sp: SearchParams }) {
  const ctx = await getCompanyContext(companyId)
  if (!ctx) return null
  if (!can(ctx.permissions, depositFlow.perms.read)) return <NoPermission />
  const t = texts.purchasing
  const path = purchasingPage(companyId, depositFlow.menu)
  // สร้างจากหน้าใบสั่ง — เปิดรายการใบสั่งซื้อ / ใบสั่งจ้างที่อนุมัติแล้ว
  const createHref = can(ctx.permissions, depositFlow.perms.post) && `${purchasingPage(companyId, 'documents')}?type=order,work_order&status=approved`
  const [list, supplier] = await Promise.all([
    loadList<SupplierInvoiceSummary>(depositFlow.api(companyId), sp, PURCHASE_DOC_QUERY_KEYS),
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
          <span className="block font-mono text-[12px] text-ink-muted">{[d.order.order_no, d.supplier_invoice_no].filter(Boolean).join(' · ')}</span>
        </span>
      ),
    },
    { key: 'gross', header: t.columns.total, align: 'right', hideOnMobile: true, render: (d) => <span className="tabular-nums">{formatAmount(d.totals.gross)}</span> },
    {
      key: 'remaining',
      header: t.deposits.fields.remaining,
      align: 'right',
      render: (d) => <span className="font-medium tabular-nums">{d.status === 'cancelled' ? '–' : formatAmount(d.deposit_remaining ?? '0', { dashZero: true })}</span>,
    },
    { key: 'paid', header: t.facts.paid, hideOnMobile: true, render: (d) => <PaymentBadge outstanding={d.outstanding} status={d.status} /> },
    { key: 'status', header: t.columns.status, render: (d) => <PurchaseStatus kind="posted" status={d.status} /> },
  ]
  return (
    <>
      <ListHeader title={t.deposits.heading} createHref={createHref} count={list.error ? undefined : list.meta.total} />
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

/** บันทึกมัดจำจาก ?order_id=&kind= (kind = service: ใบสั่งจ้าง) */
export async function SupplierDepositNewPage({ companyId, orderId, kind }: { companyId: string; orderId: string; kind: string }) {
  const ctx = await getCompanyContext(companyId)
  if (!ctx) return null
  if (!can(ctx.permissions, depositFlow.perms.post)) return <NoPermission />
  const t = texts.purchasing
  const flow = kind === 'service' ? flows.service : flows.goods
  const ft = flowTexts(flow)
  const path = purchasingPage(companyId, depositFlow.menu)
  if (!orderId) return <MessagePanel title={ft.orders.notFound} />
  const res = await loadItem<PurchaseOrder>(flow.api.orders(companyId), orderId, ft.orders.notFound)
  if ('panel' in res) return res.panel
  const o = res.item
  const orderHref = `${purchasingPage(companyId, flow.menu.orders)}/${o.id}`
  return (
    <FormPage crumb={{ app: texts.apps.purchasing.name, label: t.deposits.heading, href: path }} title={t.deposits.newTitle} description={`${o.order_no ?? ''} · ${o.supplier.name}`}>
      {o.status === 'approved' ? (
        <SupplierDepositForm order={o} apiPath={depositFlow.api(companyId)} docsPath={path} orderHref={orderHref} />
      ) : (
        <MessagePanel title={t.fulfil.orderNotApproved} />
      )}
    </FormPage>
  )
}

export async function SupplierDepositViewPage({ companyId, docId, sp }: { companyId: string; docId: string; sp: SearchParams }) {
  const ctx = await getCompanyContext(companyId)
  if (!ctx) return null
  const t = texts.purchasing
  const f = t.deposits.fields
  const path = purchasingPage(companyId, depositFlow.menu)
  const listHref = listHrefFromBack(path, param(sp, 'back'), PURCHASE_DOC_QUERY_KEYS)
  const res = await loadItem<SupplierInvoice>(depositFlow.api(companyId), docId, t.deposits.notFound)
  if ('panel' in res) return res.panel
  const d = res.item
  const posted = d.status === 'posted'
  const has = (p: string) => can(ctx.permissions, p)
  const canPost = has(depositFlow.perms.post)
  const applied = toUnits(d.deposit_applied ?? '0') > 0n
  const vat = toUnits(d.totals.vat) > 0n
  const entryBase = has('ledger.entry:read') ? companyPath(companyId, 'accounting', 'entries') : null
  const actions: DocAction[] = []
  if (posted && !applied && canPost) actions.push({ kind: 'patch', status: 'cancelled', label: t.deposits.cancel, confirm: t.actions.confirm.cancelDoc, danger: true })
  if (posted) actions.push({ kind: 'link', href: `${path}/${d.id}/print`, label: t.actions.print, icon: 'print' })
  // ใบสั่งของมัดจำเป็นได้ทั้งใบสั่งซื้อ / ใบสั่งจ้าง — ลิงก์ผ่านเอกสารซื้อ (ค้นด้วยเลขที่ใบสั่ง)
  const orderHref = `${purchasingPage(companyId, 'documents')}?q=${encodeURIComponent(d.order.order_no)}`
  const b = d.bill_from
  const uses = d.deposits ?? []
  const facts: [string, ReactNode][] = [
    [t.facts.billFrom, [b.name || d.supplier.name, b.tax_id, branchLabel(b.branch_no)].filter(Boolean).join(' · ')],
    [f.supplierDocNo, d.supplier_invoice_no],
    [f.supplierDocDate, dateText(d.invoice_date)],
    [texts.sales.fields.date, dateText(d.date)],
    [t.columns.order, <EntryLink key="o" href={orderHref} no={d.order.order_no} />],
    [t.facts.entry, <EntryLink key="e" href={d.entry_id && entryBase ? `${entryBase}/${d.entry_id}` : null} no={d.entry_no} />],
    [texts.sales.fields.description, d.description],
    [t.facts.paid, formatAmount(d.paid_amount)],
    [t.columns.outstanding, posted ? formatAmount(d.outstanding) : ''],
  ]
  return (
    <FormPage
      crumb={{ app: texts.apps.purchasing.name, label: t.deposits.heading, href: listHref }}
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
        <DocActions apiPath={`${depositFlow.api(companyId)}/${d.id}`} listHref={listHref} docNo={d.document_no} actions={actions} />
        <Facts items={facts} />
        <dl className="grid gap-3 rounded-(--radius-panel) border border-line bg-surface p-5 text-sm shadow-card sm:grid-cols-3 lg:grid-cols-5">
          {(
            [
              [f.base, d.totals.net],
              [format(texts.sales.totals.vat, { rate: d.vat_rate }), d.totals.vat],
              [f.gross, d.totals.gross],
              [f.applied, d.deposit_applied ?? '0'],
              [f.remaining, d.deposit_remaining ?? '0'],
            ] as const
          ).map(([label, v]) => (
            <div key={label}>
              <dt className="text-[13px] text-ink-muted">{label}</dt>
              <dd className="mt-0.5 text-[17px] font-semibold tabular-nums">{formatAmount(v)}</dd>
            </div>
          ))}
        </dl>
        {uses.length > 0 && <DepositUsesTable title={f.usedIn} uses={uses} />}
        {vat && (
          <TaxInvoicesPanel
            apiPath={`${depositFlow.api(companyId)}/${d.id}/tax-invoices`}
            records={d.tax_invoices ?? []}
            withInvoice={d.tax_invoice_no ? { no: d.tax_invoice_no, date: d.tax_invoice_date ?? d.invoice_date, vat: d.totals.vat } : null}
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

/** มัดจำที่หักในใบ / เอกสารที่หักมัดจำนี้ — เลขที่, ฐานที่หัก, ภาษี */
export function DepositUsesTable({ title, uses }: { title: string; uses: { document: { id: string; code: string }; amount: string; vat: string }[] }) {
  const f = texts.purchasing.deposits.fields
  const num = 'px-3 py-2.5 text-right tabular-nums'
  return (
    <section aria-labelledby="pur-deposit-uses" className="flex min-w-0 flex-col gap-3">
      <h2 id="pur-deposit-uses" className="text-[15px] font-semibold">
        {title}
      </h2>
      <div className="relative overflow-x-auto rounded-(--radius-panel) border border-line bg-surface shadow-card">
        <table className="w-full min-w-[28rem] border-collapse text-sm">
          <thead>
            <tr className="border-b border-line bg-subtle text-left text-[13px] text-ink-muted">
              <th scope="col" className="px-3 py-2.5 font-medium">
                {texts.purchasing.columns.no}
              </th>
              <th scope="col" className="px-3 py-2.5 text-right font-medium">
                {f.base}
              </th>
              <th scope="col" className="px-3 py-2.5 text-right font-medium">
                {f.vat}
              </th>
            </tr>
          </thead>
          <tbody>
            {uses.map((u) => (
              <tr key={u.document.id} className="border-b border-line last:border-b-0">
                <td className="px-3 py-2.5 font-mono text-[13px]">{u.document.code}</td>
                <td className={num}>{formatAmount(u.amount)}</td>
                <td className={num}>{formatAmount(u.vat)}</td>
              </tr>
            ))}
          </tbody>
        </table>
      </div>
    </section>
  )
}
