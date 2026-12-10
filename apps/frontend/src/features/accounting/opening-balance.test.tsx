import { render, screen } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { afterEach, describe, expect, it, vi } from 'vitest'
import { format, texts } from '@/config'
import { OpeningBalanceForm } from './OpeningBalance'
import { parseTrialBalanceCsv } from './openingCsv'

const refresh = vi.fn()
vi.mock('next/navigation', () => ({ useRouter: () => ({ push: vi.fn(), replace: vi.fn(), refresh }) }))

afterEach(() => {
  refresh.mockReset()
  vi.unstubAllGlobals()
  vi.restoreAllMocks()
})

const t = texts.openingBalance
const tl = texts.entries.lines
const json = (status: number, body: unknown) => new Response(JSON.stringify(body), { status, headers: { 'Content-Type': 'application/json' } })
type Call = [string, RequestInit?]
const posts = (fetch: ReturnType<typeof vi.fn>) => (fetch.mock.calls as unknown as Call[]).filter(([, i]) => i?.method === 'POST')
const file = (text: string) => {
  const f = new File([text], 'tb.csv', { type: 'text/csv' })
  Object.defineProperty(f, 'text', { value: async () => text })
  return f
}
const api = { openings: '/ob', accounts: '/acc', journals: '/j' }
const gen = { id: 'j1', code: 'GEN', name: 'ทั่วไป' }

function stubFetch(post: () => Response) {
  const fetch = vi.fn(async (_url: string, init?: RequestInit) => (init?.method === 'POST' ? post() : json(200, { data: [] })))
  vi.stubGlobal('fetch', fetch)
  return fetch
}

describe('parseTrialBalanceCsv', () => {
  it('ข้ามหัวตาราง, รับจุลภาคในยอด, แถวผิด = เลขแถว', () => {
    const res = parseTrialBalanceCsv('รหัสบัญชี,เดบิต,เครดิต,คำอธิบาย\n1101,"1,000.50",,เงินสด\n3100,,1000.5\n2100,5,5\n,1,\n4100,abc,\n')
    expect(res.rows).toEqual([
      { line: 2, code: '1101', debit: '1000.5', credit: '', description: 'เงินสด' },
      { line: 3, code: '3100', debit: '', credit: '1000.5', description: '' },
    ])
    expect(res.invalid).toEqual([4, 5, 6])
  })
})

describe('OpeningBalanceForm', () => {
  it('นำเข้า CSV แล้ว POST ด้วย account_code — ไม่สมดุลส่งไม่ได้', async () => {
    vi.spyOn(window, 'confirm').mockReturnValue(true)
    const fetch = stubFetch(() => json(201, { data: { id: 'e1', entry_no: 'GEN2026-000001' } }))
    render(<OpeningBalanceForm api={api} defaultJournal={gen} />)
    const input = screen.getByLabelText(t.import, { selector: 'input' })

    await userEvent.upload(input, file('1101,100,\n3100,,90\n'))
    expect(await screen.findByText(format(tl.unbalanced, { amount: '10.00' }), { selector: 'span' })).toBeInTheDocument()
    await userEvent.click(screen.getByRole('button', { name: t.submit }))
    expect(posts(fetch)).toHaveLength(0)

    await userEvent.upload(input, file('1101,100,\n6400,30,\n3100,,130\n'))
    expect(await screen.findByText(tl.balanced)).toBeInTheDocument()
    await userEvent.click(screen.getByRole('button', { name: t.submit }))
    const body = JSON.parse(posts(fetch)[0]![1]!.body as string)
    expect(body).toMatchObject({ journal_id: 'j1', description: t.defaultDescription })
    expect(body.lines).toEqual([
      { account_code: '1101', description: '', debit: '100', credit: '0' },
      { account_code: '6400', description: '', debit: '30', credit: '0' },
      { account_code: '3100', description: '', debit: '0', credit: '130' },
    ])
    await vi.waitFor(() => expect(refresh).toHaveBeenCalled())
  })

  it('แถวไฟล์ผิด = แจ้งเลขแถว; backend ปฏิเสธ line N = บอกบรรทัดและแถวในไฟล์', async () => {
    vi.spyOn(window, 'confirm').mockReturnValue(true)
    stubFetch(() => json(422, { error: { code: 'account_is_a_header_account_or_inactive', message: 'account is a header account or inactive: line 2 account NOPE' } }))
    render(<OpeningBalanceForm api={api} defaultJournal={gen} />)
    const input = screen.getByLabelText(t.import, { selector: 'input' })
    await userEvent.upload(input, file('1101,1,1\n'))
    expect(await screen.findByText(format(t.invalidRows, { rows: '1' }))).toBeInTheDocument()

    await userEvent.upload(input, file('รหัส,เดบิต,เครดิต\n1101,1,\nNOPE,,1\n'))
    await userEvent.click(await screen.findByRole('button', { name: t.submit }))
    expect(await screen.findByText((text) => text.startsWith(`${format(tl.line, { n: 2 })} (${t.fileRow} 3):`))).toBeInTheDocument()
  })
})
