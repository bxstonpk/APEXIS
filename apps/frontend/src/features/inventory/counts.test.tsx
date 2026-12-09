import { render, screen } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { afterEach, describe, expect, it, vi } from 'vitest'
import { texts } from '@/config'
import { apps } from '@/config/apps'
import { applyCsv, countBody, difference, sheetRows, validQty, type SheetRow } from './count'
import { CountSheet } from './CountForms'
import type { StockCount } from './types'

const refresh = vi.fn()
vi.mock('next/navigation', () => ({ useRouter: () => ({ push: vi.fn(), replace: vi.fn(), refresh }) }))

afterEach(() => {
  refresh.mockReset()
  vi.unstubAllGlobals()
  vi.restoreAllMocks()
})

const json = (status: number, body: unknown) => new Response(JSON.stringify(body), { status, headers: { 'Content-Type': 'application/json' } })
const t = texts.inventory.counts

const row = (code: string, system: string | null, counted = '', cost = ''): SheetRow => ({
  item: { id: `id-${code}`, code, name: `สินค้า ${code}` },
  uom: 'ชิ้น',
  system,
  counted,
  cost,
  note: '',
})

describe('count helpers', () => {
  it('ส่วนต่าง = นับได้ - ตามระบบ; ยังไม่นับ / ไม่รู้ยอดระบบ = null', () => {
    expect(difference(row('A', '10', '7'))).toBe('-3')
    expect(difference(row('A', '10', '12.5'))).toBe('2.5')
    expect(difference(row('A', '10'))).toBeNull()
    expect(difference(row('A', null, '3'))).toBeNull()
  })

  it('ยอดนับ / ต้นทุน: ว่างได้, ติดลบหรือไม่ใช่ตัวเลขไม่ได้', () => {
    expect(validQty('')).toBe(true)
    expect(validQty('1,000')).toBe(true)
    expect(validQty('-1')).toBe(false)
    expect(validQty('abc')).toBe(false)
  })

  it('countBody: ช่องว่างส่ง null', () => {
    expect(countBody(' นับสิ้นปี ', [row('A', '10', '7'), row('B', '5', '', '')])).toEqual({
      description: 'นับสิ้นปี',
      lines: [
        { item_id: 'id-A', counted_quantity: '7', unit_cost: null, note: '' },
        { item_id: 'id-B', counted_quantity: null, unit_cost: null, note: '' },
      ],
    })
  })

  it('applyCsv: รูปแบบที่ส่งออก (7 คอลัมน์) จับคู่รหัสไม่สนตัวพิมพ์', () => {
    const text = [t.csv.header.join(','), 'a,สินค้า A,ชิ้น,10,8,,แตก', 'B,สินค้า B,ชิ้น,5,6,20,', 'Z,ไม่มี,ชิ้น,1,1,,'].join('\n')
    const res = applyCsv([row('A', '10'), row('B', '5')], text)
    expect(res.applied).toBe(2)
    expect(res.unknown).toEqual(['Z'])
    expect(res.invalid).toEqual([])
    expect(res.rows.map((r) => [r.counted, r.cost, r.note])).toEqual([['8', '', 'แตก'], ['6', '20', '']])
  })

  it('applyCsv: แบบสั้น รหัส;นับได้ และแจ้งแถวที่ตัวเลขผิด', () => {
    const res = applyCsv([row('A', '10'), row('B', '5')], 'A;3\nB;-1\n')
    expect(res.applied).toBe(1)
    expect(res.invalid).toEqual([2])
    expect(res.rows[0]!.counted).toBe('3')
    expect(res.rows[1]!.counted).toBe('')
  })
})

const draft: StockCount = {
  id: 'c1',
  count_no: '',
  date: '2026-01-15',
  warehouse: { id: 'w1', code: 'WH1', name: 'คลังหลัก' },
  description: '',
  status: 'draft',
  line_count: 2,
  counted_count: 0,
  difference_count: 0,
  adjustment: null,
  created_by: 'u1',
  confirmed_at: null,
  cancelled_at: null,
  lines: [
    { item: { id: 'i1', code: 'A', name: 'สินค้า A' }, uom_code: 'ชิ้น', system_quantity: '10', counted_quantity: null, difference: null, unit_cost: null, note: '' },
    { item: { id: 'i2', code: 'B', name: 'สินค้า B' }, uom_code: 'ชิ้น', system_quantity: '5', counted_quantity: null, difference: null, unit_cost: null, note: '' },
  ],
}

describe('CountSheet', () => {
  it('กรอกยอดนับ → แสดงส่วนต่าง กรองเฉพาะไม่ตรงระบบ แล้วยืนยัน = PUT แล้ว PATCH confirmed', async () => {
    vi.spyOn(window, 'confirm').mockReturnValue(true)
    const fetch = vi.fn(async () => json(200, { data: { id: 'c1' } }))
    vi.stubGlobal('fetch', fetch)
    render(<CountSheet apiPath="/companies/x/stock-counts/c1" itemsApi="/i" listHref="/l" canConfirm count={draft} />)
    await userEvent.type(screen.getByLabelText(`${t.lines.counted} A`), '7')
    await userEvent.type(screen.getByLabelText(`${t.lines.counted} B`), '5')
    expect(screen.getByText(/^-3(\.0+)?$/)).toBeInTheDocument()
    expect(screen.getByText(t.unsaved)).toBeInTheDocument()
    await userEvent.selectOptions(screen.getByLabelText(texts.inventory.reports.fields.show), 'differences')
    expect(screen.queryByLabelText(`${t.lines.counted} B`)).not.toBeInTheDocument()
    await userEvent.click(screen.getByRole('button', { name: t.actions.confirm }))
    const calls = (fetch.mock.calls as unknown as [string, RequestInit][]).filter(([, i]) => i?.method === 'PUT' || i?.method === 'PATCH')
    expect(calls.map(([, i]) => i.method)).toEqual(['PUT', 'PATCH'])
    expect(JSON.parse(String(calls[0]![1].body)).lines).toEqual([
      { item_id: 'i1', counted_quantity: '7', unit_cost: null, note: '' },
      { item_id: 'i2', counted_quantity: '5', unit_cost: null, note: '' },
    ])
    expect(JSON.parse(String(calls[1]![1].body))).toEqual({ status: 'confirmed' })
    expect(refresh).toHaveBeenCalled()
  })

  it('ยอดนับติดลบ = แจ้งที่ช่องและไม่ส่ง; ไม่มีสิทธิ์ผ่านเอกสาร = ไม่มีปุ่มยืนยัน', async () => {
    const fetch = vi.fn(async () => json(200, { data: {} }))
    vi.stubGlobal('fetch', fetch)
    render(<CountSheet apiPath="/p" itemsApi="/i" listHref="/l" canConfirm={false} count={draft} />)
    expect(screen.queryByRole('button', { name: t.actions.confirm })).not.toBeInTheDocument()
    await userEvent.type(screen.getByLabelText(`${t.lines.counted} A`), '-2')
    await userEvent.click(screen.getByRole('button', { name: t.actions.save }))
    expect(screen.getByText(t.lines.qtyInvalid)).toBeInTheDocument()
    expect(fetch).not.toHaveBeenCalled()
  })

  it('นำเข้า CSV เติมยอดนับและแจ้งผล', async () => {
    render(<CountSheet apiPath="/p" itemsApi="/i" listHref="/l" canConfirm count={draft} />)
    const csv = 'A,9\nQ,1\n'
    const file = new File([csv], 'count.csv', { type: 'text/csv' })
    Object.defineProperty(file, 'text', { value: async () => csv })
    await userEvent.upload(screen.getByLabelText(t.csv.import, { selector: 'input' }), file)
    expect(await screen.findByText(new RegExp(t.csv.done.replace('{n}', '1')))).toBeInTheDocument()
    expect(screen.getByLabelText(`${t.lines.counted} A`)).toHaveValue('9')
    expect(sheetRows(draft.lines)).toHaveLength(2)
  })
})

describe('inventory menu', () => {
  it('มีเมนูตรวจนับสต็อก', () => {
    expect(apps.find((a) => a.key === 'inventory')?.menu.some((m) => m.path === 'counts' && m.permission === 'inventory.count:read')).toBe(true)
  })
})
