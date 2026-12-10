import { render, screen, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { afterEach, describe, expect, it, vi } from 'vitest'
import { texts } from '@/config'
import { findApp } from '@/config/apps'
import { can } from '@/lib/permissions'
import {
  buildStatement,
  canMatch,
  DEFAULT_FORMAT,
  initialPostLine,
  parseBankAmount,
  parseBankDate,
  parseCsv,
  postBody,
  postDifference,
  postLineValid,
  presetLine,
  shiftMonth,
  type BookRow,
  type StatementRow,
  type Workspace,
} from './reconcile'
import { ReconSummaryPanel, ReconWorkspace } from './ReconWorkspace'

const refresh = vi.fn()
vi.mock('next/navigation', () => ({ useRouter: () => ({ push: vi.fn(), replace: vi.fn(), refresh }) }))

afterEach(() => {
  refresh.mockReset()
  vi.unstubAllGlobals()
  vi.restoreAllMocks()
})

const t = texts.finance.reconcile

describe('อ่านไฟล์ CSV ของธนาคาร', () => {
  it('parseCsv: เครื่องหมายคำพูด / CRLF / BOM / แถวว่าง', () => {
    expect(parseCsv('﻿a,"b,1","say ""hi"""\r\n\r\n1,2,3\n', ',')).toEqual([
      ['a', 'b,1', 'say "hi"'],
      ['1', '2', '3'],
    ])
    expect(parseCsv('x;y', ';')).toEqual([['x', 'y']])
  })

  it('parseBankAmount: จุลภาค / วงเล็บ / ลบท้าย / ว่าง', () => {
    expect(parseBankAmount('1,234.50')).toBe('1234.5')
    expect(parseBankAmount('(100.00)')).toBe('-100')
    expect(parseBankAmount('250.00-')).toBe('-250')
    expect(parseBankAmount('')).toBe('')
    expect(parseBankAmount('abc')).toBeNull()
  })

  it('parseBankDate: พ.ศ. / ค.ศ. / ปี 2 หลัก / วันที่ผิด', () => {
    expect(parseBankDate('05/01/2569', 'dd/mm/yyyy')).toBe('2026-01-05')
    expect(parseBankDate('05/01/2026 10:31', 'dd/mm/yyyy')).toBe('2026-01-05')
    expect(parseBankDate('01/05/26', 'mm/dd/yyyy')).toBe('2026-01-05')
    expect(parseBankDate('2026-01-05', 'yyyy-mm-dd')).toBe('2026-01-05')
    expect(parseBankDate('31/02/2026', 'dd/mm/yyyy')).toBeNull()
    expect(parseBankDate('ยอดยกมา', 'dd/mm/yyyy')).toBeNull()
  })

  it('buildStatement: แยกถอน / ฝาก, ข้ามแถวหัว + แถวไม่มีจำนวนเงิน, แจ้งแถวที่อ่านไม่ได้', () => {
    const rows = parseCsv(
      ['วันที่,รายการ,ถอน,ฝาก,คงเหลือ', ',ยอดยกมา,,,5000.00', '05/01/2569,ฝากเงิน,,"1,000.00","6,000.00"', '06/01/2569,ถอน,200.00,,5800.00', '32/01/2569,ผิด,1,,'].join(
        '\n',
      ),
      ',',
    )
    const r = buildStatement(rows, DEFAULT_FORMAT)
    expect(r.lines).toEqual([
      { date: '2026-01-05', description: 'ฝากเงิน', reference: '', amount: '1000', balance: '6000' },
      { date: '2026-01-06', description: 'ถอน', reference: '', amount: '-200', balance: '5800' },
    ])
    expect(r.skipped).toBe(1)
    expect(r.errors).toEqual([{ row: 5, column: 'date' }])
    const signed = buildStatement(parseCsv('2026-01-07|-50|fee', '|'), {
      ...DEFAULT_FORMAT,
      skip_rows: 0,
      date_format: 'yyyy-mm-dd',
      amount_mode: 'signed',
      amount_column: 1,
      description_column: 2,
      balance_column: -1,
    })
    expect(signed.lines).toEqual([{ date: '2026-01-07', description: 'fee', reference: '', amount: '-50', balance: null }])
  })

  it('shiftMonth', () => {
    expect(shiftMonth('2026-01', -1)).toBe('2025-12')
    expect(shiftMonth('2026-12', 1)).toBe('2027-01')
  })
})

const stmt = (id: string, amount: string, extra: Partial<StatementRow> = {}): StatementRow => ({
  id, date: '2026-01-05', description: `S${id}`, reference: '', amount, balance: null, imported: true, match: null, ...extra,
})
const book = (entry: string, amount: string, extra: Partial<BookRow> = {}): BookRow => ({
  entry_id: entry, line_no: 1, entry_no: `GEN-${entry}`, date: '2026-01-05', reference: '', description: `B${entry}`, amount, reversal_of_id: null, match: null, ...extra,
})
const totals = {
  statement_balance: '9962', book_balance: '9000', deposits_in_transit: '2000', outstanding_payments: '3000', bank_credits: '12', bank_debits: '50',
  adjusted_statement: '8962', adjusted_book: '8962', difference: '0',
}
const account = { id: 'acc', code: 'BANK', name: 'ธนาคาร', bank_name: 'KBANK', account_no: '111' }

function workspace(over: Partial<Workspace> = {}): Workspace {
  return {
    cash_account: account,
    period: '2026-01',
    end_date: '2026-01-31',
    latest: null,
    last_imported_balance: '9962',
    totals,
    statement: [stmt('s1', '2000'), stmt('s2', '-50', { imported: false }), stmt('s3', '12', { match: { id: 'm9', date: '2026-02-03' } })],
    book: [book('e1', '2000'), book('e2', '-3000')],
    matches: [],
    ...over,
  }
}

describe('กระทบยอดธนาคาร', () => {
  it('เมนู + สิทธิ์', () => {
    expect(findApp('finance')!.menu.find((m) => m.path === 'reconciliations')?.permission).toBe('finance.reconciliation:read')
    expect(texts.apps.finance.menu.reconciliations).toBe('กระทบยอดธนาคาร')
    expect(can(['finance.reconciliation:read'], 'finance.reconciliation:read')).toBe(true)
  })

  it('canMatch: อย่างน้อย 2 บรรทัดและยอดสองฝั่งเท่ากัน (ฝั่งเดียวที่หักล้างเป็น 0 ได้)', () => {
    expect(canMatch([stmt('a', '100')], [book('b', '100')])).toBe(true)
    expect(canMatch([stmt('a', '100')], [book('b', '90')])).toBe(false)
    expect(canMatch([], [book('b', '500'), book('c', '-500')])).toBe(true)
    expect(canMatch([stmt('a', '100')], [])).toBe(false)
  })

  it('สรุปยอดสองฝั่ง + ผลต่าง', () => {
    render(<ReconSummaryPanel totals={{ ...totals, difference: '-10' }} />)
    expect(screen.getByText(t.summary.adjustedStatement).nextSibling?.textContent).toBe('8,962.00')
    expect(screen.getByText('(10.00)')).toBeInTheDocument()
  })

  it('เลือกบรรทัด → ยอดที่เลือก → จับคู่ส่งทั้งสองฝั่ง; บรรทัดที่จับคู่ในเดือนหลังเลือกไม่ได้', async () => {
    const fetch = vi.fn(async () => new Response(JSON.stringify({ data: { id: 'm1' } }), { status: 201, headers: { 'Content-Type': 'application/json' } }))
    vi.stubGlobal('fetch', fetch)
    const user = userEvent.setup()
    render(<ReconWorkspace companyId="c1" data={workspace()} canManage importHref="/import" docBase="/docs" />)
    const stmtTable = screen.getByRole('region', { name: t.statement })
    expect(within(stmtTable).getAllByRole('checkbox')).toHaveLength(2)
    expect(within(stmtTable).getByText(/จับคู่ 3 ก.พ./)).toBeInTheDocument()
    await user.click(within(stmtTable).getAllByRole('checkbox')[0]!)
    const match = () => screen.getByRole('button', { name: t.actions.match })
    expect(match()).toBeDisabled()
    await user.click(within(screen.getByRole('region', { name: t.book })).getAllByRole('checkbox')[0]!)
    expect(screen.getByRole('status')).toHaveTextContent(/เลือก 2 รายการ/)
    await user.click(match())
    const [url, init] = fetch.mock.calls[0] as unknown as [string, RequestInit]
    expect(url).toContain('/companies/c1/bank-matches')
    expect(JSON.parse(String(init.body))).toEqual({ cash_account_id: 'acc', statement_line_ids: ['s1'], book_lines: [{ entry_id: 'e1', line_no: 1 }], opening_item_ids: [] })
    expect(refresh).toHaveBeenCalled()
  })

  it('บันทึกบัญชีจากรายการธนาคาร: บรรทัดเริ่มต้นฝั่งตรงข้าม, ผลต่าง, body', () => {
    expect(initialPostLine('-50')).toMatchObject({ account: null, debit: '50', credit: '' })
    expect(initialPostLine('99')).toMatchObject({ debit: '', credit: '99' })
    const acc = (id: string) => ({ id, code: id, name: id })
    // ดอกเบี้ย 100 ถูกหัก 1 → ธนาคารรับ 99
    const lines = [{ key: 'a', account: acc('int'), debit: '', credit: '100' }, { key: 'b', account: acc('wht'), debit: '1', credit: '' }]
    expect(postDifference('99', lines)).toBe(0n)
    expect(postDifference('99', lines.slice(0, 1))).not.toBe(0n)
    expect(postLineValid({ key: 'x', account: null, debit: '5', credit: '5' })).toEqual({ account: false, amount: false })
    expect(postLineValid(lines[1]!)).toEqual({ account: true, amount: true })
    expect(postBody(' ดอกเบี้ย ', lines)).toEqual({
      description: 'ดอกเบี้ย',
      lines: [{ account_id: 'int', debit: null, credit: '100' }, { account_id: 'wht', debit: '1', credit: null }],
    })
  })

  it('ปุ่มบันทึกบัญชีเฉพาะบรรทัดที่ยังไม่จับคู่; ยังไม่เลือกบัญชีไม่ส่ง; ยกเลิกจับคู่ของรายการที่สร้างถามเรื่องกลับรายการ', async () => {
    const fetch = vi.fn(async () => new Response(null, { status: 204 }))
    vi.stubGlobal('fetch', fetch)
    const confirm = vi.spyOn(window, 'confirm').mockReturnValue(false)
    const user = userEvent.setup()
    const entryMatch = { id: 'm1', date: '2026-01-31', auto: false, entry: true, statement: [stmt('s9', '-10')], book: [book('e9', '-10')], created_at: '' }
    render(<ReconWorkspace companyId="c1" data={workspace({ matches: [entryMatch] })} canManage importHref="/import" docBase="/docs" />)
    const stmtTable = screen.getByRole('region', { name: t.statement })
    expect(within(stmtTable).getAllByRole('button', { name: new RegExp(t.actions.post) })).toHaveLength(2)
    await user.click(within(stmtTable).getByRole('button', { name: new RegExp(`${t.actions.post} .*\(50\.00\)`) }))
    const form = screen.getByRole('region', { name: t.post.title })
    expect(within(form).getByRole('textbox', { name: `${t.post.debit} บรรทัด 1` })).toHaveValue('50')
    await user.click(within(form).getByRole('button', { name: t.post.submit }))
    expect(within(form).getByText(t.post.accountRequired)).toBeInTheDocument()
    expect(fetch).not.toHaveBeenCalled()
    await user.click(within(form).getAllByRole('button', { name: t.post.cancel })[0]!)
    expect(screen.queryByRole('region', { name: t.post.title })).toBeNull()

    expect(screen.getByText(t.matches.entry)).toBeInTheDocument()
    await user.click(screen.getByText(t.matches.title))
    await user.click(screen.getByRole('button', { name: t.actions.unmatch }))
    expect(confirm).toHaveBeenCalledWith(t.confirm.unmatchEntry)
  })

  it('บัญชีเริ่มต้น: เงินออก = ค่าธรรมเนียม, เงินเข้า = ดอกเบี้ยรับ; บรรทัดสำเร็จรูปเติมยอดที่ทำให้สมดุล', async () => {
    const acc = (id: string) => ({ id, code: id, name: id })
    const defaults = { fee: acc('fee'), interest: acc('int'), whtReceived: acc('wht') }
    expect(initialPostLine('-50', 'l1', defaults).account?.id).toBe('fee')
    expect(initialPostLine('99', 'l1', defaults).account?.id).toBe('int')
    expect(initialPostLine('99', 'l1', { ...defaults, interest: null }).account).toBeNull()
    expect(presetLine('k', acc('wht'), -1_000_000n)).toMatchObject({ debit: '1', credit: '' })
    expect(presetLine('k', acc('int'), 500_000n)).toMatchObject({ debit: '', credit: '0.5' })
    expect(presetLine('k', acc('x'), 0n)).toMatchObject({ debit: '', credit: '' })

    // ดอกเบี้ย 100 ถูกหัก 1 → ธนาคารรับ 99: แก้ดอกเบี้ยเป็น 100 แล้วกด "ภาษีถูกหัก" = เดบิต 1
    const user = userEvent.setup()
    render(<ReconWorkspace companyId="c1" data={workspace({ statement: [stmt('s5', '99')] })} canManage importHref="/import" docBase="/docs" postDefaults={defaults} />)
    await user.click(within(screen.getByRole('region', { name: t.statement })).getByRole('button', { name: new RegExp(t.actions.post) }))
    const form = screen.getByRole('region', { name: t.post.title })
    expect(within(form).getByRole('button', { name: `${t.post.account} บรรทัด 1` })).toHaveTextContent('int')
    const credit = within(form).getByRole('textbox', { name: `${t.post.credit} บรรทัด 1` })
    await user.clear(credit)
    await user.type(credit, '100')
    await user.click(within(form).getByRole('button', { name: t.post.presets.whtReceived }))
    expect(within(form).getByRole('textbox', { name: `${t.post.debit} บรรทัด 2` })).toHaveValue('1')
    expect(within(form).getByRole('button', { name: t.post.presets.fee })).toBeInTheDocument()
  })

  it('อ่านอย่างเดียว: ไม่มีช่องเลือก / ปุ่มจับคู่อัตโนมัติ / ปิดกระทบยอด', () => {
    render(<ReconWorkspace companyId="c1" data={workspace()} canManage={false} importHref="/import" docBase="/docs" />)
    expect(screen.queryAllByRole('checkbox')).toHaveLength(0)
    expect(screen.queryByRole('button', { name: t.actions.autoMatch })).toBeNull()
    expect(screen.queryByRole('button', { name: t.actions.close })).toBeNull()
    expect(screen.queryByRole('button', { name: new RegExp(t.actions.post) })).toBeNull()
  })
})
