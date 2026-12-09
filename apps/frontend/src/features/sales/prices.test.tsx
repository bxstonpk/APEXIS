import { render, screen } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { afterEach, describe, expect, it, vi } from 'vitest'
import { texts } from '@/config'
import { visibleApps } from '@/config/apps'
import { PriceForm, PriceGroupForm } from './PriceForms'
import type { Price, PriceGroup } from './types'

const refresh = vi.fn()
const push = vi.fn()
vi.mock('next/navigation', () => ({ useRouter: () => ({ push, replace: vi.fn(), refresh }) }))

afterEach(() => {
  refresh.mockReset()
  push.mockReset()
  vi.unstubAllGlobals()
  vi.restoreAllMocks()
})

const t = texts.sales.prices
const ok = (data: unknown = {}) => new Response(JSON.stringify({ data }), { status: 200, headers: { 'Content-Type': 'application/json' } })
const body = (fetch: ReturnType<typeof vi.fn>) => JSON.parse(String(((fetch.mock.calls.at(-1) as unknown[])[1] as RequestInit).body)) as Record<string, unknown>
const ref = (id: string, code: string, name: string) => ({ id, code, name })

const props = { apiPath: '/prices', itemsApi: '/items', groupsApi: '/groups', customersApi: '/customers', listHref: '/l', canManage: true }

describe('กลุ่มราคา', () => {
  it('ตรวจรหัส / ชื่อ แล้วส่งรหัสตัวพิมพ์ใหญ่', async () => {
    const fetch = vi.fn(async () => ok())
    vi.stubGlobal('fetch', fetch)
    render(<PriceGroupForm apiPath="/groups" listHref="/l" canManage />)
    await userEvent.click(screen.getByRole('button', { name: texts.common.save }))
    expect(fetch).not.toHaveBeenCalled()
    await userEvent.type(screen.getByLabelText(new RegExp(texts.sales.priceGroups.fields.code)), 'vip')
    await userEvent.type(screen.getByLabelText(new RegExp(texts.sales.priceGroups.fields.name)), 'ลูกค้า VIP')
    await userEvent.click(screen.getByRole('button', { name: texts.common.save }))
    expect(body(fetch)).toEqual({ code: 'VIP', name: 'ลูกค้า VIP', status: 'active' })
  })

  it('ลบไม่ได้เมื่อยังมีลูกค้าในกลุ่ม', () => {
    const g: PriceGroup = { id: 'g1', code: 'VIP', name: 'VIP', status: 'active', customer_count: 2, price_count: 1 }
    render(<PriceGroupForm apiPath="/groups" listHref="/l" canManage item={g} />)
    expect(screen.queryByRole('button', { name: texts.common.delete })).not.toBeInTheDocument()
  })
})

describe('ราคาขาย', () => {
  it('สร้างจากกลุ่มที่ตั้งไว้ และตรวจช่วงวันที่', async () => {
    const fetch = vi.fn(async () => ok())
    vi.stubGlobal('fetch', fetch)
    render(<PriceForm {...props} preset={{ item: ref('i1', 'A', 'สินค้า A'), group: ref('g1', 'VIP', 'VIP') }} />)
    await userEvent.type(screen.getByLabelText(new RegExp(t.fields.unitPrice)), '1,250.50')
    await userEvent.clear(screen.getByLabelText(new RegExp(t.fields.validFrom)))
    await userEvent.type(screen.getByLabelText(new RegExp(t.fields.validFrom)), '2026-12-01')
    await userEvent.type(screen.getByLabelText(new RegExp(t.fields.validTo)), '2026-11-01')
    await userEvent.click(screen.getByRole('button', { name: texts.common.save }))
    expect(screen.getByText(t.errors.period)).toBeInTheDocument()
    expect(fetch).not.toHaveBeenCalled()
    await userEvent.clear(screen.getByLabelText(new RegExp(t.fields.validTo)))
    await userEvent.click(screen.getByLabelText(t.fields.includesVat))
    await userEvent.click(screen.getByRole('button', { name: texts.common.save }))
    expect(body(fetch)).toEqual({ unit_price: '1250.5', price_includes_vat: true, valid_from: '2026-12-01', valid_to: null, item_id: 'i1', price_group_id: 'g1' })
  })

  it('ลูกค้าต้องเลือกเมื่อใช้กับลูกค้า', async () => {
    const fetch = vi.fn(async () => ok({ data: [] }))
    vi.stubGlobal('fetch', fetch)
    render(<PriceForm {...props} preset={{ item: ref('i1', 'A', 'สินค้า A') }} />)
    await userEvent.selectOptions(screen.getByLabelText(t.fields.target), 'customer')
    await userEvent.type(screen.getByLabelText(new RegExp(t.fields.unitPrice)), '10')
    await userEvent.click(screen.getByRole('button', { name: texts.common.save }))
    expect(screen.getByText(t.errors.customer)).toBeInTheDocument()
  })

  it('แก้ไขส่งเฉพาะราคาและช่วงวันที่', async () => {
    const fetch = vi.fn(async () => ok())
    vi.stubGlobal('fetch', fetch)
    const p: Price = {
      id: 'p1', item: ref('i1', 'A', 'สินค้า A'), price_group: null, customer: ref('c1', 'C1', 'ลูกค้า'),
      unit_price: '90', price_includes_vat: false, valid_from: '2026-01-01', valid_to: null,
    }
    render(<PriceForm {...props} item={p} />)
    expect(screen.getByLabelText(t.fields.target)).toBeDisabled()
    await userEvent.click(screen.getByRole('button', { name: texts.common.save }))
    expect(String((fetch.mock.calls[0] as unknown[])[0])).toContain('/prices/p1')
    expect(body(fetch)).toEqual({ unit_price: '90', price_includes_vat: false, valid_from: '2026-01-01', valid_to: null })
  })
})

describe('เมนู', () => {
  it('กลุ่มราคา / ราคาขาย แสดงเมื่อมีสิทธิ์ดูราคา', () => {
    const menus = (perms: string[]) => visibleApps(perms).find((a) => a.key === 'sales')?.menu.map((m) => m.path) ?? []
    expect(menus(['sales.customer:read', 'sales.price:read'])).toEqual(expect.arrayContaining(['price-groups', 'prices']))
    expect(menus(['sales.customer:read'])).not.toContain('prices')
  })
})
