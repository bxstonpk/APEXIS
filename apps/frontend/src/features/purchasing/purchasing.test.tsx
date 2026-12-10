import { render, screen } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { afterEach, describe, expect, it, vi } from 'vitest'
import { format, texts } from '@/config'
import { findApp, visibleApps } from '@/config/apps'
import { SalesDocForm } from '@/features/sales/SalesDocForm'
import { CreateMenu } from './CreateMenu'
import { depositPayload, SupplierDepositForm } from './DepositForm'
import { DirectPurchaseForm } from './DirectPurchaseForm'
import { PurchaseFulfilForm } from './FulfilForm'
import { taxInvoicePayload, TaxInvoicesPanel } from './TaxInvoicesPanel'
import { docTypeMenu, documentsHref, flows, PURCHASE_DOC_TYPES, type PurchaseOrder } from './types'

/** จัดซื้อแยกสายซื้อสินค้า / จ้างบริการ: ตัวเลือกสินค้าตามชนิด, ตรวจรับงานไม่เกินที่สั่ง, บันทึกใบกำกับภาษีที่ได้รับ, ลำดับเมนู */

const push = vi.fn()
const refresh = vi.fn()
vi.mock('next/navigation', () => ({ useRouter: () => ({ push, replace: vi.fn(), refresh }) }))

afterEach(() => {
  push.mockReset()
  refresh.mockReset()
  vi.unstubAllGlobals()
  vi.restoreAllMocks()
})

const json = (status: number, body: unknown) => new Response(JSON.stringify(body), { status, headers: { 'Content-Type': 'application/json' } })
type Call = [string, RequestInit?]
const calls = (fetch: ReturnType<typeof vi.fn>) => fetch.mock.calls as unknown as Call[]
const posts = (fetch: ReturnType<typeof vi.fn>) => calls(fetch).filter(([, i]) => i?.method === 'POST')
const bodyOf = (c: Call) => JSON.parse(String(c[1]?.body)) as Record<string, unknown>
const t = texts.purchasing
const line = (field: string) => `${field} ${format(texts.sales.lines.line, { n: 1 })}`

describe('สายเอกสาร', () => {
  it('ตัวเลือกสินค้า: ใบสั่งจ้างค้นหาเฉพาะบริการ, ใบสั่งซื้อเฉพาะสินค้า', async () => {
    expect(flows.service.itemTypes).toBe('service')
    expect(flows.goods.itemTypes).toBe('stock,non_stock')
    const fetch = vi.fn(async () => json(200, { data: [] }))
    vi.stubGlobal('fetch', fetch)
    render(
      <SalesDocForm
        kind="work-order"
        itemTypes={flows.service.itemTypes}
        apiPath="/wo"
        partiesApi="/sup"
        itemsApi="/it"
        docsPath="/d"
        listHref="/l"
        vat={{ registered: true, rate: '7' }}
      />,
    )
    await userEvent.click(screen.getByRole('button', { name: line(texts.sales.lines.item) }))
    await userEvent.type(screen.getByRole('combobox', { name: texts.reference.search }), 'S')
    await vi.waitFor(() => expect(calls(fetch).some(([u]) => String(u).includes('/it?'))).toBe(true))
    const url = calls(fetch).find(([u]) => String(u).includes('/it?'))![0]
    expect(new URL(url, 'http://x').searchParams.get('type')).toBe('service')
  })

  it('เมนูจัดซื้อ: เอกสารซื้อเมนูเดียวรวม 6 ชนิด — แท็บเน้นในหน้าเอกสารทุกชนิด', () => {
    const menu = findApp('purchasing')!.menu
    expect(menu.map((m) => m.path)).toEqual(['dashboard', 'documents', 'deposits', 'credit-notes', 'openings', 'suppliers', 'reports', 'settings'])
    expect(texts.apps.purchasing.menu.documents).toBe('เอกสารซื้อ')
    const docs = menu.find((m) => m.path === 'documents')!
    expect(docs.also).toEqual(['orders', 'receipts', 'invoices', 'work-orders', 'service-acceptances', 'service-invoices'])
    // มีสิทธิ์อ่านชนิดใดชนิดหนึ่ง = เห็นเมนู
    expect(visibleApps(['purchasing.service_invoice:read']).find((a) => a.key === 'purchasing')?.menu.map((m) => m.path)).toEqual(['documents'])
    expect(visibleApps(['purchasing.supplier:read']).find((a) => a.key === 'purchasing')?.menu.map((m) => m.path)).toEqual(['suppliers'])
  })
})

const workOrder: PurchaseOrder = {
  kind: 'service',
  id: 'wo1',
  order_no: 'WO2026-000001',
  date: '2026-11-01',
  delivery_date: null,
  supplier: { id: 's1', code: 'V001', name: 'ผู้รับจ้าง ก' },
  supplier_branch_no: '00000',
  reference: '',
  vat_rate: '7',
  price_includes_vat: false,
  totals: { net: '4000', vat: '280', gross: '4280' },
  status: 'approved',
  description: '',
  vat_registered: true,
  payment_term_days: 30,
  created_by: 'u1',
  approved_at: '2026-11-01T00:00:00Z',
  closed_at: null,
  cancelled_at: null,
  lines: [
    {
      line_no: 1,
      item: { id: 'i1', code: 'SVC1', name: 'ค่าซ่อมบำรุง' },
      description: '',
      quantity: '4',
      unit_price: '1000',
      amounts: { net: '4000', vat: '280', gross: '4280' },
      received_quantity: '1',
      invoiced_quantity: '0',
    },
  ],
}

describe('ตรวจรับงาน', () => {
  it('ตรวจรับเกินที่ค้าง = แจ้งที่ช่อง ไม่ส่ง; ไม่มีช่องคลัง', async () => {
    const fetch = vi.fn(async () => json(201, { data: { id: 'sa1', document_no: 'SA2026-000001' } }))
    vi.stubGlobal('fetch', fetch)
    render(<PurchaseFulfilForm mode="receipt" service order={workOrder} apiPath="/sa" warehousesApi="/w" docsPath="/d" orderHref="/o" />)
    expect(screen.queryByRole('combobox', { name: t.fulfil.warehouse })).not.toBeInTheDocument()
    expect(screen.getByRole('columnheader', { name: t.fulfil.accepted })).toBeInTheDocument()
    const qty = screen.getByLabelText(`${t.fulfil.thisTime} SVC1`)
    expect(qty).toHaveValue('3')
    await userEvent.clear(qty)
    await userEvent.type(qty, '4')
    await userEvent.click(screen.getByRole('button', { name: t.actions.accept }))
    expect(screen.getByText(t.fulfil.overRemaining)).toBeInTheDocument()
    expect(posts(fetch)).toHaveLength(0)

    await userEvent.clear(qty)
    await userEvent.type(qty, '2')
    await userEvent.click(screen.getByRole('button', { name: t.actions.accept }))
    await vi.waitFor(() => expect(posts(fetch)).toHaveLength(1))
    const body = bodyOf(posts(fetch)[0]!)
    expect(body).toMatchObject({ order_id: 'wo1', lines: [{ order_line_no: 1, quantity: '2' }] })
    expect(body).not.toHaveProperty('warehouse_id')
  })
})

describe('มัดจำจ่ายผู้ขาย', () => {
  it('ข้อมูลที่ส่ง: ใบกำกับว่าง = ไม่ส่ง (ภาษีซื้อรอใบกำกับ); มีเลขที่ = วันที่ตั้งต้นตามเอกสารผู้ขาย', () => {
    const h = { supplierDocNo: ' DP-1 ', supplierDocDate: '2026-11-02', date: '2026-11-03', amount: '3,000', inclusive: false, description: '', taxInvoiceNo: '', taxInvoiceDate: '' }
    expect(depositPayload('wo1', h)).toEqual({
      order_id: 'wo1', supplier_invoice_no: 'DP-1', invoice_date: '2026-11-02', date: '2026-11-03', amount: '3000', price_includes_vat: false, description: '',
    })
    expect(depositPayload('wo1', { ...h, taxInvoiceNo: 'TX-1' })).toMatchObject({ tax_invoice_no: 'TX-1', tax_invoice_date: '2026-11-02' })
  })

  it('จำนวนเงินต้องมากกว่า 0; ยอด VAT ตามอัตราของใบสั่ง', async () => {
    const fetch = vi.fn(async () => json(201, { data: { id: 'd1', document_no: 'PD2026-000001' } }))
    vi.stubGlobal('fetch', fetch)
    render(<SupplierDepositForm order={workOrder} apiPath="/dep" docsPath="/d" orderHref="/o" />)
    await userEvent.type(screen.getByLabelText(new RegExp(t.deposits.fields.supplierDocNo)), 'DP-1')
    await userEvent.click(screen.getByRole('button', { name: t.deposits.create }))
    expect(screen.getByText(t.deposits.amountInvalid)).toBeInTheDocument()
    expect(posts(fetch)).toHaveLength(0)
    await userEvent.type(screen.getByLabelText(new RegExp(t.deposits.fields.amount)), '3000')
    expect(screen.getByText('3,210.00')).toBeInTheDocument()
    await userEvent.click(screen.getByRole('button', { name: t.deposits.create }))
    await vi.waitFor(() => expect(posts(fetch)).toHaveLength(1))
    expect(bodyOf(posts(fetch)[0]!)).toMatchObject({ order_id: 'wo1', amount: '3000', supplier_invoice_no: 'DP-1' })
    expect(push).toHaveBeenCalledWith('/d/d1')
  })

  it('ซื้อบริการหักมัดจำ: แสดงมัดจำคงเหลือของผู้ขาย, หักเกินคงเหลือ = ไม่ส่ง, ส่ง deposits', async () => {
    const open = [{ id: 'dep1', document_no: 'PD2026-000001', date: '2026-11-02', vat_rate: '7', base: '3000', vat: '210', remaining_amount: '3000' }]
    const fetch = vi.fn(async (_url: string, init?: RequestInit) =>
      init?.method === 'POST' ? json(201, { data: { id: 'si1', document_no: 'SI2026-000001' } }) : json(200, { data: open }),
    )
    vi.stubGlobal('fetch', fetch)
    render(<PurchaseFulfilForm mode="invoice" service order={workOrder} apiPath="/si" warehousesApi="/w" docsPath="/d" orderHref="/o" openDepositsApi="/dep/open" />)
    await userEvent.type(screen.getByLabelText(new RegExp(t.fulfil.serviceInvoiceNo)), 'S-1')
    const apply = await screen.findByLabelText(`${texts.sales.depositsBlock.apply} PD2026-000001`)
    expect(calls(fetch)[0]![0]).toContain('/dep/open?supplier_id=s1')
    await userEvent.type(apply, '3001')
    await userEvent.click(screen.getByRole('button', { name: t.actions.serviceInvoice }))
    expect(posts(fetch)).toHaveLength(0)
    await userEvent.clear(apply)
    await userEvent.type(apply, '1000')
    await userEvent.click(screen.getByRole('button', { name: t.actions.serviceInvoice }))
    await vi.waitFor(() => expect(posts(fetch)).toHaveLength(1))
    expect(bodyOf(posts(fetch)[0]!).deposits).toEqual([{ deposit_id: 'dep1', amount: '1000' }])
  })
})

describe('ซื้อตรงหักมัดจำ', () => {
  it('ส่วนหักมัดจำแสดงเมื่อเลือกผู้ขาย, โหลดมัดจำของผู้ขายนั้น, ส่ง deposits', async () => {
    const open = [{ id: 'dep1', document_no: 'PD2026-000001', date: '2026-11-02', vat_rate: '7', base: '3000', vat: '210', remaining_amount: '3000' }]
    const fetch = vi.fn(async (raw: string, init?: RequestInit) => {
      const url = raw.replace('/api/v1', '')
      if (init?.method === 'POST') return json(201, { data: { id: 'pi1', document_no: 'PI2026-000001' } })
      if (url.startsWith('/dep/open')) return json(200, { data: open })
      if (url.startsWith('/sup')) return json(200, { data: [{ id: 's1', code: 'S1', name: 'ผู้ขาย 1' }] })
      if (url.startsWith('/it')) return json(200, { data: [{ id: 'i1', code: 'I1', name: 'สินค้า' }] })
      return json(200, { data: [] })
    })
    vi.stubGlobal('fetch', fetch)
    render(
      <DirectPurchaseForm flow="goods" apiPath="/pi" suppliersApi="/sup" itemsApi="/it" itemTypes="stock,non_stock" warehousesApi="/w" docsPath="/d" vat={{ registered: true, rate: '7' }} openDepositsApi="/dep/open" />,
    )
    expect(screen.queryByText(t.depositsBlock.heading)).not.toBeInTheDocument()
    await userEvent.click(screen.getByRole('button', { name: new RegExp(t.orders.fields.supplier) }))
    await userEvent.type(screen.getByRole('combobox', { name: texts.reference.search }), 'S')
    await userEvent.click(await screen.findByRole('option', { name: /S1/ }))
    const apply = await screen.findByLabelText(`${texts.sales.depositsBlock.apply} PD2026-000001`)
    expect(calls(fetch).some(([u]) => u.includes('/dep/open?supplier_id=s1'))).toBe(true)
    await userEvent.click(screen.getByRole('button', { name: line(texts.sales.lines.item) }))
    await userEvent.type(screen.getByRole('combobox', { name: texts.reference.search }), 'I')
    await userEvent.click(await screen.findByRole('option', { name: /I1/ }))
    await userEvent.type(screen.getByLabelText(new RegExp(t.fulfil.supplierInvoiceNo)), 'INV-1')
    await userEvent.type(screen.getByLabelText(line(texts.sales.lines.unitPrice)), '5000')
    await userEvent.type(apply, '3001')
    await userEvent.click(screen.getByRole('button', { name: t.actions.invoice }))
    expect(posts(fetch)).toHaveLength(0)
    await userEvent.clear(apply)
    await userEvent.type(apply, '2000')
    await userEvent.click(screen.getByRole('button', { name: t.actions.invoice }))
    await vi.waitFor(() => expect(posts(fetch)).toHaveLength(1))
    expect(bodyOf(posts(fetch)[0]!)).toMatchObject({ supplier_id: 's1', deposits: [{ deposit_id: 'dep1', amount: '2000' }] })
  })
})

describe('ใบกำกับภาษีที่ได้รับ (ซื้อบริการ)', () => {
  it('ข้อมูลที่ส่ง: ภาษีเท่าที่ระบบเสนอ = ไม่ส่ง vat (ให้ backend คิดตามสัดส่วน), แก้แล้ว = ส่ง', () => {
    expect(taxInvoicePayload({ no: ' TX-001 ', date: '2026-11-20', vat: '140.00' }, '140')).toEqual({ tax_invoice_no: 'TX-001', tax_invoice_date: '2026-11-20' })
    expect(taxInvoicePayload({ no: 'TX-001', date: '2026-11-20', vat: '100' }, '140')).toEqual({ tax_invoice_no: 'TX-001', tax_invoice_date: '2026-11-20', vat: '100' })
  })

  it('ภาษีเกินที่รอ = แจ้งที่ช่อง ไม่ส่ง; ถูกต้อง = POST แล้ว refresh', async () => {
    const fetch = vi.fn(async () => json(201, { data: { id: 'tx1' } }))
    vi.stubGlobal('fetch', fetch)
    const v = t.vat
    render(<TaxInvoicesPanel apiPath="/si/1/tax-invoices" records={[]} withInvoice={null} undue="280" suggested="140" canPost entryBase={null} />)
    await userEvent.click(screen.getByRole('button', { name: v.record }))
    const vat = screen.getByLabelText(v.fields.vat, { exact: false })
    expect(vat).toHaveValue('140')
    await userEvent.type(screen.getByLabelText(v.fields.no, { exact: false }), 'TX-001')
    await userEvent.clear(vat)
    await userEvent.type(vat, '300')
    const submit = screen.getAllByRole('button', { name: v.record }).at(-1)!
    await userEvent.click(submit)
    expect(screen.getByText(format(v.overUndue, { max: '280.00' }))).toBeInTheDocument()
    expect(posts(fetch)).toHaveLength(0)

    await userEvent.clear(vat)
    await userEvent.type(vat, '140')
    await userEvent.click(submit)
    await vi.waitFor(() => expect(posts(fetch)).toHaveLength(1))
    expect(String(posts(fetch)[0]![0])).toContain('/si/1/tax-invoices')
    expect(bodyOf(posts(fetch)[0]!)).toEqual({ tax_invoice_no: 'TX-001', tax_invoice_date: expect.any(String) })
    await vi.waitFor(() => expect(refresh).toHaveBeenCalled())
  })
})

describe('เอกสารซื้อ (รายการรวม)', () => {
  it('ลิงก์กลับรายการคงตัวกรองเดิม (รวม type) — ไม่มี type เดิม = ชนิดของเอกสารนี้', () => {
    expect(documentsHref('c1', 'work_order')).toBe('/c/c1/purchasing/documents?type=work_order')
    expect(documentsHref('c1', 'order', 'type=order%2Cinvoice&q=abc&page=2&foo=x')).toBe('/c/c1/purchasing/documents?type=order%2Cinvoice&q=abc&page=2')
    expect(Object.keys(docTypeMenu).sort()).toEqual([...PURCHASE_DOC_TYPES].sort())
  })

  it('ชื่อชนิดเอกสารครบ 6 ชนิดสำหรับป้ายในตาราง', () => {
    expect(PURCHASE_DOC_TYPES.map((t) => texts.purchasing.documents.types[t])).toEqual(['ใบสั่งซื้อ', 'ใบรับสินค้า', 'ซื้อสินค้า', 'ใบสั่งจ้าง', 'ตรวจรับงาน', 'ซื้อบริการ'])
  })

  it('ปุ่มสร้าง: เมนูกลุ่มสินค้า / บริการ, ลูกศรเลื่อน, Esc ปิดแล้วโฟกัสกลับปุ่ม', async () => {
    render(
      <CreateMenu
        label="สร้าง"
        groups={[
          { label: 'สินค้า', items: [{ label: 'ใบสั่งซื้อ', href: '/po/new' }, { label: 'ซื้อสินค้า', href: '/pi/new' }] },
          { label: 'บริการ', items: [{ label: 'ใบสั่งจ้าง', href: '/wo/new' }] },
        ]}
      />,
    )
    const button = screen.getByRole('button', { name: 'สร้าง' })
    expect(button).toHaveAttribute('aria-expanded', 'false')
    button.focus()
    await userEvent.keyboard('{ArrowDown}')
    expect(button).toHaveAttribute('aria-expanded', 'true')
    expect(screen.getAllByRole('group').map((g) => g.getAttribute('aria-labelledby') && g.textContent)).toEqual(['สินค้าใบสั่งซื้อซื้อสินค้า', 'บริการใบสั่งจ้าง'])
    await vi.waitFor(() => expect(screen.getByRole('menuitem', { name: 'ใบสั่งซื้อ' })).toHaveFocus())
    await userEvent.keyboard('{ArrowDown}{ArrowDown}')
    expect(screen.getByRole('menuitem', { name: 'ใบสั่งจ้าง' })).toHaveFocus()
    expect(screen.getByRole('menuitem', { name: 'ใบสั่งจ้าง' })).toHaveAttribute('href', '/wo/new')
    await userEvent.keyboard('{Escape}')
    expect(button).toHaveAttribute('aria-expanded', 'false')
    expect(button).toHaveFocus()
  })
})
