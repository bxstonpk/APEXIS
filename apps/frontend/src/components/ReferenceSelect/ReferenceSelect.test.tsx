import { act, fireEvent, render, screen, within } from '@testing-library/react'
import { afterEach, beforeAll, beforeEach, describe, expect, it, vi } from 'vitest'
import { ReferenceSelect } from './ReferenceSelect'

const texts = {
  placeholder: '— เลือก —',
  searching: 'กำลังค้นหา',
  noResults: 'ไม่พบ',
  clear: 'ล้างค่า{label}',
  search: 'ค้นหา',
  loadMore: 'แสดงเพิ่ม',
  cancel: 'ปิด',
  pick: 'เลือก{label}',
}
const rows = [
  { id: 'b1', code: 'HQ', name: 'สำนักงานใหญ่', status: 'active' },
  { id: 'b2', code: 'CNX', name: 'เชียงใหม่', status: 'active' },
]

function json(body: unknown) {
  return new Response(JSON.stringify(body), { status: 200, headers: { 'Content-Type': 'application/json' } })
}

// jsdom ยังไม่มี showModal / close ของ <dialog>
beforeAll(() => {
  HTMLDialogElement.prototype.showModal ??= function (this: HTMLDialogElement) {
    this.setAttribute('open', '')
  }
  HTMLDialogElement.prototype.close ??= function (this: HTMLDialogElement) {
    this.removeAttribute('open')
  }
})
beforeEach(() => vi.useFakeTimers())
afterEach(() => vi.useRealTimers())

async function flush() {
  await act(async () => {
    await vi.advanceTimersByTimeAsync(300)
  })
}

describe('ReferenceSelect (modal)', () => {
  it('กดช่อง = เปิดหน้าต่าง โหลดรายการ; พิมพ์ค้นหาส่ง q + params + page + page_size และตัด excludeId', async () => {
    const fetch = vi.spyOn(globalThis, 'fetch').mockImplementation(() => Promise.resolve(json({ data: rows })))
    render(<ReferenceSelect label="สาขา" source="/companies/c1/branches" params={{ status: 'active' }} excludeId="b2" texts={texts} />)
    fireEvent.click(screen.getByRole('button', { name: 'สาขา' }))
    await flush()
    expect(screen.getByRole('dialog', { name: 'เลือกสาขา' })).toBeInTheDocument()

    fireEvent.change(screen.getByRole('combobox', { name: 'ค้นหา' }), { target: { value: 'hq' } })
    await flush()
    const url = String(fetch.mock.calls.at(-1)![0])
    expect(url).toContain('/api/v1/companies/c1/branches?')
    expect(url).toContain('status=active')
    expect(url).toContain('page=1')
    expect(url).toContain('page_size=20')
    expect(url).toContain('q=hq')
    expect(screen.getAllByRole('option')).toHaveLength(1)
  })

  it('เลือกด้วยคีย์บอร์ด → ปิดหน้าต่าง, ส่ง id ใน hidden input, แสดง "รหัส · ชื่อ"; ปุ่มล้างค่า', async () => {
    vi.spyOn(globalThis, 'fetch').mockImplementation(() => Promise.resolve(json({ data: rows })))
    const onChange = vi.fn()
    const { container } = render(<ReferenceSelect label="สาขา" name="branch_id" source="/x" onChange={onChange} texts={texts} />)
    const trigger = screen.getByRole('button', { name: 'สาขา' })
    fireEvent.keyDown(trigger, { key: 'ArrowDown' })
    await flush()
    const search = screen.getByRole('combobox', { name: 'ค้นหา' })
    fireEvent.keyDown(search, { key: 'ArrowDown' })
    fireEvent.keyDown(search, { key: 'Enter' })

    expect(onChange).toHaveBeenCalledWith({ id: 'b2', code: 'CNX', name: 'เชียงใหม่' })
    expect(trigger).toHaveTextContent('CNX · เชียงใหม่')
    expect(container.querySelector('input[type=hidden]')).toHaveValue('b2')
    expect(screen.queryByRole('listbox')).toBeNull()

    fireEvent.click(screen.getByRole('button', { name: 'ล้างค่าสาขา' }))
    expect(onChange).toHaveBeenLastCalledWith(null)
    expect(container.querySelector('input[type=hidden]')).toHaveValue('')
  })

  it('ไม่พบรายการ / ค่าเริ่มต้น / แสดงเพิ่มเมื่อครบหน้า / ปิดด้วยปุ่มปิด', async () => {
    const page = Array.from({ length: 20 }, (_, i) => ({ id: `d${i}`, code: `D${i}`, name: `แผนก ${i}` }))
    const fetch = vi.spyOn(globalThis, 'fetch').mockResolvedValueOnce(json({ data: page })).mockResolvedValueOnce(json({ data: [{ id: 'z', code: 'Z', name: 'สุดท้าย' }] }))
    render(<ReferenceSelect label="แผนก" source="/x" defaultValue={{ id: 'd1', code: 'ACC', name: 'บัญชี' }} texts={texts} />)
    const trigger = screen.getByRole('button', { name: 'แผนก' })
    expect(trigger).toHaveTextContent('ACC · บัญชี')
    fireEvent.click(trigger)
    await flush()
    const dialog = screen.getByRole('dialog')
    fireEvent.click(within(dialog).getByRole('button', { name: 'แสดงเพิ่ม' }))
    await flush()
    expect(String(fetch.mock.calls.at(-1)![0])).toContain('page=2')
    expect(within(dialog).getAllByRole('option')).toHaveLength(21)
    expect(within(dialog).queryByRole('button', { name: 'แสดงเพิ่ม' })).toBeNull()
    fireEvent.click(within(dialog).getAllByRole('button', { name: 'ปิด' })[0]!)
    expect(screen.queryByRole('listbox')).toBeNull()

    vi.spyOn(globalThis, 'fetch').mockImplementation(() => Promise.resolve(json({ data: [] })))
    fireEvent.click(trigger)
    await flush()
    expect(screen.getByText('ไม่พบ')).toBeInTheDocument()
  })
})
