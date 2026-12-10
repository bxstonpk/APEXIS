import { render, screen } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { afterEach, describe, expect, it, vi } from 'vitest'
import { format, texts } from '@/config'
import { OpeningForm } from './OpeningForm'
import { OpeningImport } from './OpeningImport'

const push = vi.fn()
vi.mock('next/navigation', () => ({ useRouter: () => ({ push, replace: vi.fn(), refresh: vi.fn() }) }))

afterEach(() => {
  push.mockReset()
  vi.unstubAllGlobals()
  vi.restoreAllMocks()
})

const json = (status: number, body: unknown) => new Response(JSON.stringify(body), { status, headers: { 'Content-Type': 'application/json' } })
const t = texts.opening
type Call = [string, RequestInit?]
const posts = (fetch: ReturnType<typeof vi.fn>) => (fetch.mock.calls as unknown as Call[]).filter(([, i]) => i?.method === 'POST')

/** ค้นหาในตัวเลือกอ้างอิง (ReferenceSelect) แล้วเลือกรายการ */
async function pick(label: string, option: RegExp) {
  await userEvent.click(screen.getByRole('button', { name: label }))
  await userEvent.type(screen.getByRole('combobox', { name: texts.reference.search }), 'x')
  await userEvent.click(await screen.findByRole('option', { name: option }))
}

function stubFetch(post: () => Response) {
  const fetch = vi.fn(async (raw: string, init?: RequestInit) => {
    const url = raw.replace('/api/v1', '')
    if (init?.method === 'POST') return post()
    if (url.startsWith('/cu')) return json(200, { data: [{ id: 'c1', code: 'C001', name: 'ลูกค้า ก' }] })
    if (url.startsWith('/acc')) return json(200, { data: [{ id: 'a1', code: '3302000000', name: 'กำไรสะสม' }] })
    return json(200, { data: [] })
  })
  vi.stubGlobal('fetch', fetch)
  return fetch
}

describe('OpeningForm', () => {
  const party = { field: 'customer_id' as const, label: texts.sales.fields.customer, api: '/cu' }

  it('ตรวจยอด / ภาษี แล้ว POST ใบเดียวพร้อมบัญชีคู่ และไปหน้าเอกสาร', async () => {
    const fetch = stubFetch(() => json(201, { data: { id: 'd1', document_no: 'AR2026-000001' } }))
    render(<OpeningForm apiPath="/op" party={party} accountsApi="/acc" docsPath="/docs" listHref="/list" />)
    await userEvent.click(screen.getByRole('button', { name: t.create }))
    expect(screen.getByText(t.errors.amount)).toBeInTheDocument()
    expect(posts(fetch)).toHaveLength(0)

    await pick(party.label, /C001/)
    await pick(t.fields.offsetAccount, /3302000000/)
    await userEvent.type(screen.getByLabelText(t.fields.dueDate, { exact: false }), '2025-11-30')
    await userEvent.type(screen.getByLabelText(t.fields.reference), 'INV-OLD-1')
    await userEvent.type(screen.getByLabelText(t.fields.amount, { exact: false }), '5,350')
    await userEvent.type(screen.getByLabelText(t.fields.undueVat), '5350')
    await userEvent.click(screen.getByRole('button', { name: t.create }))
    expect(screen.getByText(t.errors.undueVat)).toBeInTheDocument()

    await userEvent.clear(screen.getByLabelText(t.fields.undueVat))
    await userEvent.type(screen.getByLabelText(t.fields.undueVat), '350')
    await userEvent.click(screen.getByRole('button', { name: t.create }))
    const [url, init] = posts(fetch)[0]!
    expect(url).toContain('/op')
    expect(JSON.parse(init!.body as string)).toMatchObject({
      customer_id: 'c1', due_date: '2025-11-30', reference: 'INV-OLD-1', amount: '5350', undue_vat: '350', offset_account_id: 'a1',
    })
    await vi.waitFor(() => expect(push).toHaveBeenCalledWith('/docs/d1'))
  }, 20_000)

  it('เจ้าหนี้: บังคับเลขที่ใบเดิม และส่งเป็น supplier_invoice_no', async () => {
    const fetch = stubFetch(() => json(201, { data: { id: 'd2', document_no: 'AP2026-000001' } }))
    const supplier = { field: 'supplier_id' as const, label: texts.purchasing.columns.supplier, api: '/cu', refField: 'supplier_invoice_no' as const }
    render(<OpeningForm apiPath="/po" party={supplier} accountsApi="/acc" docsPath="/docs" listHref="/list" />)
    await pick(supplier.label, /C001/)
    await pick(t.fields.offsetAccount, /3302000000/)
    await userEvent.type(screen.getByLabelText(t.fields.dueDate, { exact: false }), '2025-11-30')
    await userEvent.type(screen.getByLabelText(t.fields.amount, { exact: false }), '1000')
    await userEvent.click(screen.getByRole('button', { name: t.create }))
    expect(posts(fetch)).toHaveLength(0)
    await userEvent.type(screen.getByLabelText(t.fields.reference, { exact: false }), 'BILL-9')
    await userEvent.click(screen.getByRole('button', { name: t.create }))
    const body = JSON.parse(posts(fetch)[0]![1]!.body as string)
    expect(body).toMatchObject({ supplier_id: 'c1', supplier_invoice_no: 'BILL-9', amount: '1000', undue_vat: '0' })
    expect(body).not.toHaveProperty('reference')
  }, 20_000)
})

describe('OpeningImport', () => {
  const file = (text: string) => {
    const f = new File([text], 'open.csv', { type: 'text/csv' })
    Object.defineProperty(f, 'text', { value: async () => text })
    return f
  }

  it('แถวผิด = ปุ่มนำเข้าใช้ไม่ได้; ไฟล์ถูก = POST ทุกแถวด้วยรหัสคู่ค้า', async () => {
    const fetch = stubFetch(() => json(201, { data: [{ id: 'd1' }, { id: 'd2' }] }))
    render(<OpeningImport importPath="/op/import" codeField="customer_code" partyLabel="ลูกค้า" accountsApi="/acc" listHref="/list" />)
    const input = screen.getByLabelText(t.import.file, { selector: 'input' })

    await userEvent.upload(input, file('C001,INV-1,2026-01-15,10,,\nC002,INV-2,2026-01-15,abc,,\n'))
    expect(await screen.findByText(format(t.import.invalid, { rows: '2' }))).toBeInTheDocument()
    expect(screen.getByRole('button', { name: format(t.import.submit, { n: 1 }) })).toBeDisabled()

    await userEvent.upload(input, file('รหัส,เลขที่,ครบกำหนด,ยอด,ภาษี,รายละเอียด\nC001,INV-1,30/11/2568,5350,350,\nc002,INV-2,2026-01-15,1000,,\n'))
    expect(await screen.findByText(format(t.import.rows, { n: 2, total: '6,350.00' }))).toBeInTheDocument()
    const submit = screen.getByRole('button', { name: format(t.import.submit, { n: 2 }) })
    await userEvent.click(submit)
    expect(posts(fetch)).toHaveLength(0) // ยังไม่เลือกบัญชีคู่
    await pick(t.fields.offsetAccount, /3302000000/)
    await userEvent.click(submit)
    const body = JSON.parse(posts(fetch)[0]![1]!.body as string)
    expect(body.offset_account_id).toBe('a1')
    expect(body.items).toHaveLength(2)
    expect(body.items[0]).toMatchObject({ customer_code: 'C001', due_date: '2025-11-30', amount: '5350', undue_vat: '350' })
    expect(body.items[1]).toMatchObject({ customer_code: 'c002', undue_vat: '0' })
    await vi.waitFor(() => expect(push).toHaveBeenCalledWith('/list'))
  })

  it('backend ปฏิเสธ item N = บอกแถวในไฟล์', async () => {
    stubFetch(() => json(404, { error: { code: 'customer_not_found', message: 'item 2: customer not found: X9' } }))
    render(<OpeningImport importPath="/op/import" codeField="customer_code" partyLabel="ลูกค้า" accountsApi="/acc" listHref="/list" />)
    await userEvent.upload(screen.getByLabelText(t.import.file, { selector: 'input' }), file('C001,A,2026-01-15,10,,\nX9,B,2026-01-15,20,,\n'))
    await pick(t.fields.offsetAccount, /3302000000/)
    await userEvent.click(await screen.findByRole('button', { name: format(t.import.submit, { n: 2 }) }))
    expect(await screen.findByText(new RegExp(`${t.import.line} 2 \\(X9\\)`))).toBeInTheDocument()
  })

  it('เจ้าหนี้: แถวที่ไม่มีเลขที่ใบเดิม = ผิด; ส่ง supplier_code + supplier_invoice_no', async () => {
    const fetch = stubFetch(() => json(201, { data: [{ id: 'd1' }] }))
    render(<OpeningImport importPath="/po/import" codeField="supplier_code" refField="supplier_invoice_no" partyLabel="ผู้ขาย" accountsApi="/acc" listHref="/list" />)
    const input = screen.getByLabelText(t.import.file, { selector: 'input' })
    await userEvent.upload(input, file('V01,B-1,2026-01-15,10,,\nV02,,2026-01-15,20,,\n'))
    expect(await screen.findByText(format(t.import.invalid, { rows: '2' }))).toBeInTheDocument()
    await userEvent.upload(input, file('V01,B-1,2026-01-15,10,,\n'))
    await pick(t.fields.offsetAccount, /3302000000/)
    await userEvent.click(await screen.findByRole('button', { name: format(t.import.submit, { n: 1 }) }))
    const body = JSON.parse(posts(fetch)[0]![1]!.body as string)
    expect(body.items[0]).toMatchObject({ supplier_code: 'V01', supplier_invoice_no: 'B-1' })
  })
})
