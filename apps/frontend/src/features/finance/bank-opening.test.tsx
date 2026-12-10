import { render, screen } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { afterEach, describe, expect, it, vi } from 'vitest'
import { format, texts } from '@/config'
import { BankOpeningForm } from './BankOpening'
import { bookKey, type BankOpening } from './reconcile'

const refresh = vi.fn()
vi.mock('next/navigation', () => ({ useRouter: () => ({ push: vi.fn(), replace: vi.fn(), refresh }) }))

afterEach(() => {
  refresh.mockReset()
  vi.unstubAllGlobals()
  vi.restoreAllMocks()
})

const t = texts.finance.reconcile.opening
const cols = texts.finance.reconcile.cols
const json = (status: number, body: unknown) => new Response(JSON.stringify(body), { status, headers: { 'Content-Type': 'application/json' } })
type Call = [string, RequestInit?]

function stubFetch(book: string) {
  const fetch = vi.fn(async (url: string, init?: RequestInit) => {
    if (url.includes('/book-balance')) return json(200, { data: { date: '2026-01-31', book_balance: book } })
    if (init?.method === 'PUT') return json(200, { data: { book_balance: book } })
    return json(200, { data: null })
  })
  vi.stubGlobal('fetch', fetch)
  return fetch
}

describe('bookKey', () => {
  it('รายการค้างยกมาใช้ id ของรายการ', () => {
    expect(bookKey({ entry_id: 'e1', line_no: 2, opening_item_id: null })).toBe('e1:2')
    expect(bookKey({ entry_id: null, line_no: null, opening_item_id: 'o1' })).toBe('opening:o1')
  })
})

describe('BankOpeningForm', () => {
  it('ยอดธนาคาร + รายการค้าง ต้องเท่ายอดบัญชีจึงบันทึกได้ — เช็คค้างจ่ายส่งเป็นยอดลบ', async () => {
    const fetch = stubFetch('900')
    render(<BankOpeningForm api="/bo/a1" opening={null} canManage today="2026-01-31" />)
    await userEvent.type(screen.getByLabelText(t.statementBalance, { exact: false }), '1000')
    const save = screen.getByRole('button', { name: t.save })
    expect(await screen.findByText(texts.errors.opening_does_not_match_the_book_balance!)).toBeInTheDocument()
    expect(save).toBeDisabled()

    await userEvent.click(screen.getByRole('button', { name: t.add }))
    await userEvent.type(screen.getByLabelText(`${cols.amount} ${format(t.row, { n: 1 })}`), '100')
    expect(await screen.findByText(t.balanced)).toBeInTheDocument()
    await userEvent.click(save)
    const put = (fetch.mock.calls as unknown as Call[]).find(([, i]) => i?.method === 'PUT')!
    expect(JSON.parse(put[1]!.body as string)).toEqual({
      date: '2026-01-31',
      statement_balance: '1000',
      items: [{ date: '2026-01-31', description: '', reference: '', amount: '-100' }],
    })
    await vi.waitFor(() => expect(refresh).toHaveBeenCalled())
  })

  it('แก้ไม่ได้เมื่อ editable = false', () => {
    stubFetch('500')
    const opening: BankOpening = {
      id: 'o1',
      cash_account: { id: 'a1', code: 'B1', name: 'ธนาคาร', bank_name: 'KBANK', account_no: '1' },
      date: '2026-01-31',
      statement_balance: '400',
      items: [{ id: 'i1', date: '2026-01-30', description: 'ฝาก', reference: '', amount: '100', match: { id: 'm1', date: '2026-02-02' } }],
      items_total: '100',
      book_balance: '500',
      difference: '0',
      editable: false,
    }
    render(<BankOpeningForm api="/bo/a1" opening={opening} canManage today="2026-02-10" />)
    expect(screen.queryByRole('button', { name: t.save })).not.toBeInTheDocument()
    expect(screen.getByText(format(t.matched, { date: '2 ก.พ. 2569' }), { exact: false })).toBeInTheDocument()
  })
})
