import { render, screen } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { afterEach, describe, expect, it, vi } from 'vitest'
import { format, texts } from '@/config'
import { needsCost } from './DocForm'
import { StockOpeningImport } from './OpeningImport'
import { parseStockOpeningCsv, stockValue } from './openingCsv'

const push = vi.fn()
vi.mock('next/navigation', () => ({ useRouter: () => ({ push, replace: vi.fn(), refresh: vi.fn() }) }))

afterEach(() => {
  push.mockReset()
  vi.unstubAllGlobals()
  vi.restoreAllMocks()
})

const im = texts.inventory.documents.openingImport
const json = (status: number, body: unknown) => new Response(JSON.stringify(body), { status, headers: { 'Content-Type': 'application/json' } })
type Call = [string, RequestInit?]
const posts = (fetch: ReturnType<typeof vi.fn>) => (fetch.mock.calls as unknown as Call[]).filter(([, i]) => i?.method === 'POST')
const file = (text: string) => {
  const f = new File([text], 'stock.csv', { type: 'text/csv' })
  Object.defineProperty(f, 'text', { value: async () => text })
  return f
}

describe('สินค้ายกมา', () => {
  it('ต้องระบุต้นทุนเสมอ', () => {
    expect(needsCost('opening', '5')).toBe(true)
  })

  it('อ่าน CSV: ข้ามหัวตาราง, แถวผิด = เลขแถว, มูลค่ารวม', () => {
    const res = parseStockOpeningCsv('รหัสสินค้า,รหัสคลัง,จำนวน,ต้นทุน\nA1,WH1,10,"1,000.5"\nA2,WH2,2.5,4\nA3,WH1,0,1\nA4,,1,1\nA5,WH1,1,\n')
    expect(res.rows).toEqual([
      { line: 2, item: 'A1', warehouse: 'WH1', quantity: '10', unitCost: '1000.5' },
      { line: 3, item: 'A2', warehouse: 'WH2', quantity: '2.5', unitCost: '4' },
    ])
    expect(res.invalid).toEqual([4, 5, 6])
    expect(stockValue(res.rows)).toBe(10_015_000_000n)
  })

  it('นำเข้า: POST ทุกแถวด้วยรหัส; backend ปฏิเสธ item N = บอกแถวในไฟล์', async () => {
    let fail = true
    const fetch = vi.fn(async () =>
      fail ? json(404, { error: { code: 'item_not_found', message: 'item 2: item not found: NOPE' } }) : json(201, { data: [{ id: 'd1' }, { id: 'd2' }] }),
    )
    vi.stubGlobal('fetch', fetch)
    render(<StockOpeningImport importPath="/sd/opening-imports" listHref="/docs?type=opening" />)
    const input = screen.getByLabelText(im.file, { selector: 'input' })
    await userEvent.upload(input, file('A1,WH1,10,5\nNOPE,WH2,1,1\n'))
    const submit = await screen.findByRole('button', { name: format(im.submit, { n: 2 }) })
    await userEvent.click(submit)
    expect(await screen.findByText((text) => text.startsWith(`${im.line} 2 (NOPE · WH2):`))).toBeInTheDocument()

    fail = false
    await userEvent.click(submit)
    const body = JSON.parse(posts(fetch)[1]![1]!.body as string)
    expect(body.items).toEqual([
      { item_code: 'A1', warehouse_code: 'WH1', quantity: '10', unit_cost: '5' },
      { item_code: 'NOPE', warehouse_code: 'WH2', quantity: '1', unit_cost: '1' },
    ])
    await vi.waitFor(() => expect(push).toHaveBeenCalledWith('/docs?type=opening'))
  })
})
