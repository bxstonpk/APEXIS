import { render, screen, waitFor, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { afterEach, beforeAll, describe, expect, it, vi } from 'vitest'
import { AuditEventList, formatValue } from './AuditEventList'
import { HistoryButton } from './HistoryButton'
import { entityIdFromPath, type AuditEvent } from './types'

let pathname = '/c/0195f0a0-0000-7000-8000-000000000001/accounting/entries/0195f0a0-0000-7000-8000-0000000000aa'
vi.mock('next/navigation', () => ({ usePathname: () => pathname }))

// jsdom ยังไม่มี showModal / close ของ <dialog>
beforeAll(() => {
  HTMLDialogElement.prototype.showModal ??= function (this: HTMLDialogElement) {
    this.setAttribute('open', '')
  }
  HTMLDialogElement.prototype.close ??= function (this: HTMLDialogElement) {
    this.removeAttribute('open')
  }
})

const company = '0195f0a0-0000-7000-8000-000000000001'
const entry = '0195f0a0-0000-7000-8000-0000000000aa'

const created: AuditEvent = {
  at: '2026-01-15T03:00:00Z',
  user: { id: 'u1', name: 'สมชาย' },
  module: 'ledger',
  entity_type: 'ledger_journal_entries',
  entity_id: entry,
  label: '',
  action: 'create',
  changes: [
    { field: 'description', before: null, after: 'ซื้อคอมพิวเตอร์' },
    { field: 'status', before: null, after: 'draft' },
  ],
  lines: [{ table: 'ledger_journal_lines', key: '1', action: 'create', changes: [{ field: 'debit', before: null, after: 1000 }] }],
}
const posted: AuditEvent = {
  ...created,
  at: '2026-01-16T03:00:00Z',
  label: 'GEN2026-000001',
  action: 'status',
  changes: [
    { field: 'status', before: 'draft', after: 'posted' },
    { field: 'posted_at', before: null, after: '2026-01-16T03:00:00.12+00:00' },
  ],
  lines: [],
}

describe('entityIdFromPath', () => {
  it('id ของรายการจาก segment ท้าย (ข้าม /edit) — ไม่นับ id บริษัท', () => {
    expect(entityIdFromPath(`/c/${company}/accounting/entries/${entry}`)).toBe(entry)
    expect(entityIdFromPath(`/c/${company}/sales/invoices/${entry}/edit`)).toBe(entry)
    expect(entityIdFromPath(`/c/${company}/accounting/entries`)).toBeNull()
    expect(entityIdFromPath(`/c/${company}/organization/company`)).toBeNull()
  })
})

describe('formatValue', () => {
  it('แสดงค่าที่อ่านได้', () => {
    expect(formatValue(null)).toBe('–')
    expect(formatValue(true)).toBe('ใช่')
    expect(formatValue('posted')).toBe('ผ่านรายการแล้ว')
    expect(formatValue('2026-01-15')).toBe('15 ม.ค. 2569')
    expect(formatValue('0195f0a0-0000-7000-8000-0000000000aa')).toBe('#000000aa')
    expect(formatValue('ข้อความ')).toBe('ข้อความ')
  })
})

describe('AuditEventList', () => {
  it('การกระทำ / ผู้ใช้ / ค่าเดิม → ใหม่ / บรรทัด; หน้ารวมมีลิงก์กรองตามรายการ', () => {
    render(<AuditEventList events={[posted, created]} showEntity entityHref={(e) => `/audit?entity_id=${e.entity_id}`} userHref={() => '/audit?user_id=u1'} />)
    const [first, second] = screen.getAllByRole('listitem')
    expect(within(first!).getByText('เปลี่ยนสถานะ')).toBeInTheDocument()
    expect(within(first!).getByRole('link', { name: 'GEN2026-000001' })).toHaveAttribute('href', `/audit?entity_id=${entry}`)
    expect(within(first!).getByText('ร่าง').tagName).toBe('DEL')
    expect(within(first!).getByText('ผ่านรายการแล้ว').tagName).toBe('INS')
    expect(within(first!).getByRole('link', { name: 'สมชาย' })).toHaveAttribute('href', '/audit?user_id=u1')
    expect(within(second!).getAllByText('สร้าง')).toHaveLength(2)
    expect(within(second!).getByText('บรรทัด 1')).toBeInTheDocument()
    expect(within(second!).getByText('1,000')).toBeInTheDocument()
    expect(within(second!).queryByText('→')).toBeNull()
  })

  it('ไม่มีผู้ใช้ = ระบบ', () => {
    render(<AuditEventList events={[{ ...created, user: null, lines: [] }]} />)
    expect(screen.getByText('ระบบ')).toBeInTheDocument()
  })
})

describe('HistoryButton', () => {
  afterEach(() => vi.restoreAllMocks())

  it('เปิดหน้าต่างแล้วโหลดประวัติของรายการในหน้านี้', async () => {
    const fetchMock = vi.spyOn(globalThis, 'fetch').mockResolvedValue(new Response(JSON.stringify({ data: [posted, created], meta: { page: 1, page_size: 30, total: 2 } })))
    render(<HistoryButton companyId={company} />)
    await userEvent.click(screen.getByRole('button', { name: 'ประวัติ' }))
    const dialog = screen.getByRole('dialog', { hidden: true })
    await waitFor(() => expect(within(dialog).getAllByRole('listitem', { hidden: true })).toHaveLength(2))
    const url = String(fetchMock.mock.calls[0]![0])
    expect(url).toContain(`/companies/${company}/audit-events?`)
    expect(url).toContain(`entity_id=${entry}`)
    await userEvent.click(within(dialog).getByRole('button', { name: 'ปิด', hidden: true }))
    expect(dialog).not.toHaveAttribute('open')
  })

  it('ไม่ใช่หน้ารายการ = ไม่แสดงปุ่ม', () => {
    pathname = `/c/${company}/accounting/entries`
    const { container } = render(<HistoryButton companyId={company} />)
    expect(container).toBeEmptyDOMElement()
  })
})
