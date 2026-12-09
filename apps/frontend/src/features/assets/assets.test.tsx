import { render, screen } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { afterEach, describe, expect, it, vi } from 'vitest'
import { texts } from '@/config'
import { visibleApps } from '@/config/apps'
import { AssetActions, ConfirmActions } from './Actions'
import { AssetForm, CategoryForm, sourceLabel } from './Forms'
import { nextPeriod, periodText, sourceDefaults, yearOptions, type Asset, type Category, type SourceLine } from './types'

const refresh = vi.fn()
const push = vi.fn()
vi.mock('next/navigation', () => ({ useRouter: () => ({ push, replace: vi.fn(), refresh }) }))

afterEach(() => {
  refresh.mockReset()
  push.mockReset()
  vi.unstubAllGlobals()
  vi.restoreAllMocks()
})

const t = texts.assets.assets
const ref = (id: string, code: string, name: string) => ({ id, code, name })
const ok = (data: unknown = {}) => new Response(JSON.stringify({ data }), { status: 200, headers: { 'Content-Type': 'application/json' } })

const category: Category = {
  id: 'c1',
  code: 'EQUIPMENT',
  name: 'อุปกรณ์สำนักงาน',
  cost_account: ref('a1', '1206030000', 'อุปกรณ์สำนักงาน'),
  depreciable: true,
  accumulated_account: ref('a2', '1206060000', 'ค่าเสื่อมสะสม-อุปกรณ์'),
  expense_account: ref('a3', '5311020000', 'ค่าเสื่อมราคา-อุปกรณ์'),
  useful_life_months: 60,
  status: 'active',
  asset_count: 1,
  updated_at: '2026-12-01T00:00:00Z',
}

const asset = (p: Partial<Asset> = {}): Asset => ({
  id: 'x1',
  asset_no: 'FA-0001',
  name: 'โน้ตบุ๊ก',
  category: ref('c1', 'EQUIPMENT', 'อุปกรณ์สำนักงาน'),
  acquired_on: '2026-01-15',
  cost: '36000',
  accumulated_depreciation: '0',
  book_value: '36000',
  department: null,
  location: '',
  status: 'active',
  in_service_on: '2026-01-15',
  salvage_value: '0',
  useful_life_months: 36,
  depreciable: true,
  cost_account: category.cost_account,
  accumulated_account: category.accumulated_account,
  expense_account: category.expense_account,
  note: '',
  source: { kind: 'opening', entry_id: null, entry_no: '', line_no: 0, opening_as_of: '2025-12-31', opening_accumulated: '0' },
  monthly_depreciation: '1000',
  fully_depreciated_on: '2029-01-14',
  has_depreciation: false,
  disposal: null,
  depreciation: [],
  transfers: [],
  ...p,
})

describe('งวดค่าเสื่อม', () => {
  it('งวดถัดไป = เดือนถัดจากงวดล่าสุด (ข้ามปี)', () => {
    expect(nextPeriod({ year: 2026, month: 5 }, '2026-12-07')).toEqual({ year: 2026, month: 6 })
    expect(nextPeriod({ year: 2026, month: 12 }, '2027-02-01')).toEqual({ year: 2027, month: 1 })
  })
  it('ยังไม่มีงวด = เดือนก่อนของวันนี้', () => {
    expect(nextPeriod(null, '2026-12-07')).toEqual({ year: 2026, month: 11 })
    expect(nextPeriod(null, '2027-01-10')).toEqual({ year: 2026, month: 12 })
  })
  it('แสดงเป็นชื่อเดือนและปี พ.ศ.', () => {
    expect(periodText(2026, 1)).toBe('มกราคม 2569')
    expect(yearOptions(2026, 1, 1)).toEqual([
      { value: '2027', label: '2570' },
      { value: '2026', label: '2569' },
      { value: '2025', label: '2568' },
    ])
  })
})

describe('แอปทรัพย์สิน', () => {
  it('เห็นได้ทุกประเภทธุรกิจ', () => {
    for (const type of ['service', 'trading', 'manufacturing', 'construction'] as const) {
      expect(visibleApps(['*'], type).map((a) => a.key)).toContain('assets')
    }
  })
  it('เมนูตามสิทธิ์', () => {
    const app = visibleApps(['assets.asset:read']).find((a) => a.key === 'assets')
    expect(app?.menu.map((m) => m.path)).toEqual(['assets', 'depreciation', 'categories'])
    const manager = visibleApps(['assets.asset:read', 'assets.asset:manage']).find((a) => a.key === 'assets')
    expect(manager?.menu.map((m) => m.path)).toContain('pending')
    expect(visibleApps(['finance.payment:read']).map((a) => a.key)).not.toContain('assets')
  })
})

describe('sourceLabel', () => {
  it('เลขที่รายการ #บรรทัด · วันที่ · คำอธิบาย · คงเหลือ', () => {
    const line: SourceLine = {
      entry_id: 'e1',
      entry_no: 'JV-0001',
      line_no: 2,
      date: '2026-03-01',
      reference: 'PI-0009',
      description: '',
      account: category.cost_account,
      category: ref('c1', 'EQUIPMENT', 'อุปกรณ์'),
      amount: '50000',
      registered: '20000',
      remaining: '30000',
      department: null,
      document: null,
    }
    const label = sourceLabel(line)
    expect(label).toContain('JV-0001 #2')
    expect(label).toContain('PI-0009')
    expect(label).toContain('30,000.00')
  })
})

const notebooks: SourceLine = {
  entry_id: 'e9',
  entry_no: 'JV-0009',
  line_no: 1,
  date: '2026-11-05',
  reference: 'RC2026-000004',
  description: 'Goods receipt',
  account: category.cost_account,
  category: ref('c1', 'EQUIPMENT', 'อุปกรณ์'),
  amount: '90000',
  registered: '30000',
  remaining: '60000',
  department: ref('d1', 'ADM', 'บริหาร'),
  document: {
    type: 'goods_receipt',
    id: 'r1',
    document_no: 'RC2026-000004',
    supplier: ref('s1', 'S001', 'บริษัท ไอทีซัพพลาย จำกัด'),
    items: [{ item: ref('i1', 'FA-NB', 'โน้ตบุ๊ก'), description: '', quantity: '3', amount: '90000' }],
  },
}

describe('sourceDefaults', () => {
  it('สินค้าเดียวหลายชิ้น = ชื่อสินค้า + ราคาต่อชิ้น; หลายสินค้า / ไม่มีเอกสาร = คำอธิบาย + คงเหลือ', () => {
    expect(sourceDefaults(notebooks)).toEqual({ name: 'โน้ตบุ๊ก', cost: '30000' })
    expect(sourceLabel(notebooks)).toContain('บริษัท ไอทีซัพพลาย จำกัด RC2026-000004')
    const two = { ...notebooks, document: { ...notebooks.document!, items: [...notebooks.document!.items, notebooks.document!.items[0]!] } }
    expect(sourceDefaults(two)).toEqual({ name: 'Goods receipt', cost: '60000' })
    expect(sourceDefaults({ ...notebooks, document: null })).toEqual({ name: 'Goods receipt', cost: '60000' })
    const last = { ...notebooks, remaining: '20000' }
    expect(sourceDefaults(last).cost).toBe('20000')
  })
})

describe('AssetActions', () => {
  const props = { apiPath: '/fa/x1', departmentsApi: '/d', canManage: true, canDispose: true }

  it('ใช้งาน ยังไม่มีค่าเสื่อม: ยกเลิก / โอนย้าย / จำหน่าย', () => {
    render(<AssetActions {...props} asset={asset()} />)
    expect(screen.getByRole('button', { name: t.actions.cancel })).toBeInTheDocument()
    expect(screen.getByRole('button', { name: t.actions.transfer })).toBeInTheDocument()
    expect(screen.getByRole('button', { name: t.actions.dispose })).toBeInTheDocument()
  })

  it('มีค่าเสื่อมแล้ว = ยกเลิกการขึ้นทะเบียนไม่ได้', () => {
    render(<AssetActions {...props} asset={asset({ has_depreciation: true })} />)
    expect(screen.queryByRole('button', { name: t.actions.cancel })).not.toBeInTheDocument()
  })

  it('จำหน่ายแล้ว = ยกเลิกการจำหน่ายได้อย่างเดียว', () => {
    render(<AssetActions {...props} asset={asset({ status: 'disposed' })} />)
    expect(screen.getByRole('button', { name: t.actions.cancelDisposal })).toBeInTheDocument()
    expect(screen.queryByRole('button', { name: t.actions.transfer })).not.toBeInTheDocument()
  })

  it('ไม่มีสิทธิ์ = ไม่แสดงแถบ', () => {
    const { container } = render(<AssetActions {...props} canManage={false} canDispose={false} asset={asset()} />)
    expect(container).toBeEmptyDOMElement()
  })

  it('จำหน่าย: ยืนยันแล้ว POST dispose พร้อมวิธี / วันที่', async () => {
    const fetch = vi.fn().mockResolvedValue(ok())
    vi.stubGlobal('fetch', fetch)
    vi.spyOn(window, 'confirm').mockReturnValue(true)
    render(<AssetActions {...props} asset={asset()} />)
    await userEvent.click(screen.getByRole('button', { name: t.actions.dispose }))
    await userEvent.selectOptions(screen.getByLabelText(t.disposal.kind), 'write_off')
    await userEvent.type(screen.getByLabelText(t.disposal.reference), 'WO-1')
    await userEvent.click(screen.getByRole('button', { name: t.actions.submitDispose }))
    const [url, init] = fetch.mock.calls[0] as [string, RequestInit]
    expect(url).toContain('/fa/x1/dispose')
    expect(JSON.parse(init.body as string)).toMatchObject({ kind: 'write_off', reference: 'WO-1' })
    expect(refresh).toHaveBeenCalled()
  })
})

describe('ConfirmActions', () => {
  it('ไม่ยืนยัน = ไม่เรียก API', async () => {
    const fetch = vi.fn()
    vi.stubGlobal('fetch', fetch)
    vi.spyOn(window, 'confirm').mockReturnValue(false)
    const r = texts.assets.runs
    render(<ConfirmActions apiPath="/runs/r1" docNo="DEP-0001" actions={[{ path: 'cancel', label: r.cancel, confirm: r.confirm.cancel, danger: true }]} />)
    await userEvent.click(screen.getByRole('button', { name: r.cancel }))
    expect(window.confirm).toHaveBeenCalledWith(expect.stringContaining('DEP-0001'))
    expect(fetch).not.toHaveBeenCalled()
  })
})

describe('CategoryForm', () => {
  it('ข้อมูลไม่ครบ = แสดงข้อผิดพลาด ไม่เรียก API', async () => {
    const fetch = vi.fn()
    vi.stubGlobal('fetch', fetch)
    render(<CategoryForm apiPath="/cat" accountsApi="/acc" listHref="/list" canManage />)
    await userEvent.click(screen.getByRole('button', { name: texts.common.save }))
    expect(screen.getByText(texts.assets.categories.errors.costAccountRequired)).toBeInTheDocument()
    expect(fetch).not.toHaveBeenCalled()
  })

  it('แก้ไขหมวด: บันทึกส่งบัญชีและอายุ (PUT)', async () => {
    const fetch = vi.fn().mockResolvedValue(ok())
    vi.stubGlobal('fetch', fetch)
    render(<CategoryForm apiPath="/cat" accountsApi="/acc" listHref="/list" canManage item={category} />)
    await userEvent.click(screen.getByRole('button', { name: texts.common.save }))
    const [url, init] = fetch.mock.calls[0] as [string, RequestInit]
    expect(url).toContain('/cat/c1')
    expect(init.method).toBe('PUT')
    expect(JSON.parse(init.body as string)).toEqual({
      code: 'EQUIPMENT',
      name: 'อุปกรณ์สำนักงาน',
      cost_account_id: 'a1',
      depreciable: true,
      accumulated_account_id: 'a2',
      expense_account_id: 'a3',
      useful_life_months: 60,
      status: 'active',
    })
  })

  it('ไม่คิดค่าเสื่อม = ไม่ส่งบัญชีค่าเสื่อม อายุ 0', async () => {
    const fetch = vi.fn().mockResolvedValue(ok())
    vi.stubGlobal('fetch', fetch)
    render(<CategoryForm apiPath="/cat" accountsApi="/acc" listHref="/list" canManage item={category} />)
    await userEvent.click(screen.getByRole('checkbox', { name: texts.assets.categories.fields.depreciable }))
    await userEvent.click(screen.getByRole('button', { name: texts.common.save }))
    const body = JSON.parse((fetch.mock.calls[0] as [string, RequestInit])[1].body as string)
    expect(body).toMatchObject({ depreciable: false, accumulated_account_id: null, expense_account_id: null, useful_life_months: 0 })
  })
})

describe('AssetForm', () => {
  const props = { apiPath: '/fa', sourcesApi: '/src', departmentsApi: '/d', listHref: '/list', categories: [category], canManage: true }

  it('มีค่าเสื่อมแล้ว = แก้ราคาทุน / อายุไม่ได้ แต่แก้ชื่อได้', () => {
    render(<AssetForm {...props} asset={asset({ has_depreciation: true })} />)
    expect(screen.getByLabelText(new RegExp(t.fields.cost))).toBeDisabled()
    expect(screen.getByLabelText(new RegExp(t.fields.life.replace(/[()]/g, '\\$&')))).toBeDisabled()
    expect(screen.getByLabelText(new RegExp(t.fields.name))).toBeEnabled()
  })

  it('มาจากรอขึ้นทะเบียน: เลือกหมวด + รายการซื้อ แล้วเติมชื่อ / ราคาต่อชิ้น / แผนก ให้ → POST', async () => {
    const fetch = vi.fn(async (url: string) => (String(url).includes('/src') ? ok([notebooks]) : ok({ id: 'x9' })))
    vi.stubGlobal('fetch', fetch)
    render(<AssetForm {...props} initialSource={{ categoryId: 'c1', entryId: 'e9', lineNo: 1 }} />)
    expect(await screen.findByDisplayValue('โน้ตบุ๊ก')).toBeInTheDocument()
    expect(screen.getByLabelText(new RegExp(t.fields.cost))).toHaveValue('30000')
    expect(screen.getByLabelText(new RegExp(t.fields.life.replace(/[()]/g, '\\$&')))).toHaveValue('60')
    await userEvent.click(screen.getByRole('button', { name: texts.common.save }))
    const post = (fetch.mock.calls as unknown as [string, RequestInit][]).find(([, i]) => i?.method === 'POST')!
    expect(JSON.parse(post[1].body as string)).toMatchObject({
      source: 'ledger', entry_id: 'e9', line_no: 1, category_id: 'c1', name: 'โน้ตบุ๊ก', cost: '30000', acquired_on: '2026-11-05', department_id: 'd1',
    })
  })

  it('แก้ไข: ส่งข้อมูลทรัพย์สิน (PUT)', async () => {
    const fetch = vi.fn().mockResolvedValue(ok())
    vi.stubGlobal('fetch', fetch)
    render(<AssetForm {...props} asset={asset()} />)
    await userEvent.click(screen.getByRole('button', { name: texts.common.save }))
    const [url, init] = fetch.mock.calls[0] as [string, RequestInit]
    expect(url).toContain('/fa/x1')
    expect(init.method).toBe('PUT')
    expect(JSON.parse(init.body as string)).toMatchObject({
      source: 'opening',
      category_id: 'c1',
      cost: '36000',
      salvage_value: '0',
      useful_life_months: 36,
      acquired_on: '2026-01-15',
    })
  })
})
