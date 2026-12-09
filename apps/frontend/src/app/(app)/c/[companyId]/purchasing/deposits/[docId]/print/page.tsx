import type { Metadata } from 'next'
import { Alert } from '@/components'
import { format, texts } from '@/config'
import { toUnits } from '@/features/accounting/money'
import { loadItem } from '@/features/organization/pages'
import { depositFlow, purchasingPage, type SupplierInvoice } from '@/features/purchasing/types'
import { loadLetterhead } from '@/features/sales/pages'
import { PrintDocument, printDate } from '@/features/sales/PrintDocument'
import { PrintToolbar } from '@/features/sales/PrintToolbar'
import { getCompanyContext } from '@/lib/server/company'

export const metadata: Metadata = { title: texts.purchasing.print.deposit }

/** พิมพ์มัดจำจ่ายผู้ขาย A4 — ผู้ขายตามข้อมูลที่บันทึกไว้ในเอกสาร (bill_from) บรรทัดเดียว = ยอดมัดจำก่อน VAT */
export default async function Page({ params }: { params: Promise<{ companyId: string; docId: string }> }) {
  const { companyId, docId } = await params
  const ctx = await getCompanyContext(companyId)
  if (!ctx) return null
  const p = texts.sales.print
  const pp = texts.purchasing.print
  const [res, letterhead] = await Promise.all([loadItem<SupplierInvoice>(depositFlow.api(companyId), docId, texts.purchasing.deposits.notFound), loadLetterhead(companyId)])
  if ('panel' in res) return res.panel
  const d = res.item
  if (!letterhead) return <Alert tone="error">{p.unavailable}</Alert>
  const b = d.bill_from
  const vat = toUnits(d.totals.vat) > 0n
  return (
    <>
      <PrintToolbar backHref={`${purchasingPage(companyId, depositFlow.menu)}/${d.id}`} />
      <PrintDocument
        docType="purchasing.deposit"
        letterhead={letterhead}
        title={pp.deposit}
        docNo={d.document_no}
        info={[
          [p.date, printDate(d.date)],
          [pp.order, d.order.order_no],
          [pp.supplierDoc, d.supplier_invoice_no],
        ]}
        party={{ label: pp.supplier, name: b.name || d.supplier.name, taxId: b.tax_id, branchNo: b.branch_no, address: b.address }}
        lines={[{ description: format(pp.depositLine, { no: d.order.order_no }), quantity: '1', unitPrice: d.totals.net, amount: d.totals.net }]}
        totals={[
          { label: p.subtotal, value: d.totals.net },
          ...(vat ? [{ label: format(p.vat, { rate: d.vat_rate }), value: d.totals.vat }] : []),
          { label: p.grand, value: d.totals.gross, strong: true },
        ]}
        amountInWords={d.totals.gross}
        note={d.description}
        signatures={[pp.preparer, p.approver]}
      />
    </>
  )
}
