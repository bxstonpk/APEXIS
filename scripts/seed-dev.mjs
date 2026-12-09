#!/usr/bin/env node
// ข้อมูลตัวอย่างสำหรับทดสอบบน dev — บริษัทตัวอย่าง 4 ประเภทธุรกิจ พร้อมทะเบียนและเอกสารครบวงจร
//
//   node scripts/seed-dev.mjs            (backend ต้องรันอยู่ — พอร์ตตาม HTTP_ADDR ใน .env)
//   API_URL=http://host:port node scripts/seed-dev.mjs
//
// - ล็อกอินด้วย INITIAL_ADMIN_USERNAME / INITIAL_ADMIN_PASSWORD จาก .env (ไม่พิมพ์ค่าออกหน้าจอ)
// - ทุกอย่างทำผ่าน API (กฎธุรกิจ / ลงบัญชี / สต็อกเหมือนใช้งานจริง)
// - รันซ้ำได้: บริษัทที่มีรหัสอยู่แล้วจะข้าม — ต้องการเริ่มใหม่ให้ล้างฐานข้อมูล dev แล้วรันใหม่
import { readFileSync } from 'node:fs'
import { dirname, join } from 'node:path'
import { fileURLToPath } from 'node:url'

const root = join(dirname(fileURLToPath(import.meta.url)), '..')
const env = Object.fromEntries(
  readFileSync(join(root, '.env'), 'utf8')
    .split(/\r?\n/)
    .filter((l) => /^[A-Z_]+=/.test(l))
    .map((l) => [l.slice(0, l.indexOf('=')), l.slice(l.indexOf('=') + 1).replace(/^"|"$/g, '')]),
)
// พอร์ตตาม HTTP_ADDR ใน .env (เช่น :18090)
const API = `${process.env.API_URL || `http://127.0.0.1${(env.HTTP_ADDR || ':18080').replace(/^[^:]*/, '')}`}/api/v1`
let token = ''

async function req(method, path, body) {
  const r = await fetch(API + path, {
    method,
    headers: { 'Content-Type': 'application/json', ...(token ? { Authorization: `Bearer ${token}` } : {}) },
    body: body === undefined ? undefined : JSON.stringify(body),
  })
  const text = await r.text()
  const json = text ? JSON.parse(text) : {}
  if (!r.ok) throw new Error(`${method} ${path} → ${r.status} ${JSON.stringify(json.error ?? json).slice(0, 300)}`)
  return json.data ?? json
}
const list = (x) => (Array.isArray(x) ? x : (x.data ?? x.rows ?? []))

const login = await req('POST', '/auth/tokens', { email: env.INITIAL_ADMIN_USERNAME, password: env.INITIAL_ADMIN_PASSWORD })
token = login.access_token ?? login.token
if (!token) throw new Error('login: ไม่พบ access_token')

const addr = (house_no, street, sub_district, district, province, postal_code) => ({ house_no, street, sub_district, district, province, postal_code })
const BKK = addr('99/1', 'สีลม', 'สีลม', 'บางรัก', 'กรุงเทพมหานคร', '10500')
const NBI = addr('55', 'แจ้งวัฒนะ', 'ปากเกร็ด', 'ปากเกร็ด', 'นนทบุรี', '11120')
const SPK = addr('120', 'เทพารักษ์', 'บางพลีใหญ่', 'บางพลี', 'สมุทรปราการ', '10540')

const day = (d) => `2026-11-${String(d).padStart(2, '0')}`

// ---------- ส่วนร่วมของทุกบริษัท ----------
async function base(code, name, businessType, taxId, legal) {
  const mine = list(await req('GET', `/me/companies?q=${code}&page_size=50`))
  if (mine.some((c) => c.code === code)) {
    console.log(`- ${code} มีอยู่แล้ว ข้าม`)
    return null
  }
  const co = await req('POST', '/companies', { code, name, business_type: businessType, tax_id: taxId })
  const C = `/companies/${co.id}`
  await req('PUT', C, {
    name, tax_id: taxId, legal_name_th: legal, legal_name_en: '', business_type: businessType,
    address: { line: '88 อาคารเอเพ็กซ์ ชั้น 12 ถนนพระราม 9', sub_district: 'ห้วยขวาง', district: 'ห้วยขวาง', province: 'กรุงเทพมหานคร', postal_code: '10310', country: 'TH' },
    phone: '02-000-1234', email: 'contact@example.com', website: '', base_currency: 'THB', fiscal_year_start_month: 1,
    amount_decimals: 2, quantity_decimals: 2, status: 'active',
  })
  await req('POST', `${C}/fiscal-years`, { year: 2026, start_date: '2026-01-01' })
  const glCode = async (c) => list(await req('GET', `${C}/accounts?q=${c}&page_size=5`)).find((a) => a.code === c)
  const cash = await req('POST', `${C}/cash-accounts`, { code: 'CASH', name: 'เงินสดในมือ', type: 'cash', gl_account_id: (await glCode('1101010100')).id, status: 'active' })
  const bank = await req('POST', `${C}/cash-accounts`, {
    code: 'KBANK', name: 'กสิกรไทย ออมทรัพย์', type: 'bank', bank_name: 'กสิกรไทย', account_no: '123-4-56789-0',
    gl_account_id: (await glCode('1101030100')).id, status: 'active',
  })
  const wht = await req('POST', `${C}/withholding-tax-types`, { code: 'SVC3', name: 'ค่าบริการ 3%', rate: '3', income_type: '3_tres', status: 'active' })
  const uom = {}
  for (const [k, n] of [['EA', 'ชิ้น'], ['SET', 'ชุด'], ['HR', 'ชั่วโมง'], ['JOB', 'งาน'], ['BAG', 'ถุง']]) uom[k] = await req('POST', `${C}/uoms`, { code: k, name: n, status: 'active' })
  const wh = await req('POST', `${C}/warehouses`, { code: 'WH-MAIN', name: 'คลังหลัก', status: 'active' })
  const customers = [
    await req('POST', `${C}/customers`, { code: 'C001', name: 'บริษัท สยามรีเทล จำกัด', tax_id: '0105561000011', branch_no: '00000', tax_type: 'juristic', address_detail: BKK, payment_term_days: 30, credit_limit: '500000', status: 'active' }),
    await req('POST', `${C}/customers`, { code: 'C002', name: 'บริษัท นนทบุรีเทรดดิ้ง จำกัด', tax_id: '0125562000022', branch_no: '00000', tax_type: 'juristic', address_detail: NBI, payment_term_days: 15, status: 'active' }),
  ]
  const suppliers = [
    await req('POST', `${C}/suppliers`, { code: 'S001', name: 'บริษัท ซัพพลายเออร์ไทย จำกัด', tax_id: '0115563000033', branch_no: '00000', tax_type: 'juristic', vat_registered: true, address_detail: SPK, payment_term_days: 30, status: 'active' }),
    await req('POST', `${C}/suppliers`, { code: 'S002', name: 'นายสมชาย บริการดี', tax_id: '3100500000004', branch_no: '00000', tax_type: 'individual', vat_registered: false, address_detail: NBI, payment_term_days: 0, status: 'active' }),
  ]
  const item = (code, name, type, u) => req('POST', `${C}/items`, { code, name, type, uom_id: uom[u].id, status: 'active' })
  return { co, C, cash, bank, wht, uom, wh, customers, suppliers, item }
}

// ซื้อเข้า: ใบสั่งซื้อ → อนุมัติ → รับสินค้า → ใบแจ้งหนี้ผู้ขาย → จ่ายเงิน (การเงิน)
async function purchase(b, supplier, date, lines, { pay = true, invNo } = {}) {
  const po = await req('POST', `${b.C}/purchase-orders`, { supplier_id: supplier.id, date, delivery_date: date, price_includes_vat: false, lines })
  await req('PATCH', `${b.C}/purchase-orders/${po.id}`, { status: 'approved' })
  const ol = lines.map((l, i) => ({ order_line_no: i + 1, quantity: l.quantity }))
  await req('POST', `${b.C}/goods-receipts`, { order_id: po.id, date, warehouse_id: b.wh.id, lines: ol })
  const inv = await req('POST', `${b.C}/supplier-invoices`, { order_id: po.id, supplier_invoice_no: invNo, date, lines: ol })
  if (pay) {
    await req('POST', `${b.C}/payments`, {
      kind: 'supplier', supplier_id: supplier.id, date, lines: [{ invoice_id: inv.id, amount: inv.totals.gross }],
      methods: [{ cash_account_id: b.bank.id, amount: inv.totals.gross, reference: 'โอนผ่านธนาคาร' }],
    })
  }
  return inv
}

// จ้างบริการ (ทุกประเภทธุรกิจ): ใบสั่งจ้าง → ตรวจรับงาน → ซื้อบริการ (ยังไม่ได้ใบกำกับ = ภาษีซื้อยังไม่ถึงกำหนด)
// → จ่ายเงิน (การเงิน หัก ณ ที่จ่าย 3%) → บันทึกใบกำกับภาษีที่ได้รับ; + ซื้อบริการตรงที่ยังรอใบกำกับ 1 ใบ และที่ได้ใบกำกับพร้อมใบแจ้งหนี้ 1 ใบ
async function servicePurchases(b) {
  const clean = await b.item('PS-CLEAN', 'ค่าบริการทำความสะอาดสำนักงาน', 'service', 'JOB')
  const air = await b.item('PS-AIR', 'ค่าบำรุงรักษาเครื่องปรับอากาศ', 'service', 'JOB')
  const s = b.suppliers[0]
  const wo = await req('POST', `${b.C}/work-orders`, { supplier_id: s.id, date: day(5), delivery_date: day(10), price_includes_vat: false, description: 'จ้างทำความสะอาดสำนักงานเดือนพฤศจิกายน', lines: [{ item_id: clean.id, quantity: '1', unit_price: '20000' }] })
  await req('PATCH', `${b.C}/work-orders/${wo.id}`, { status: 'approved' })
  await req('POST', `${b.C}/service-acceptances`, { order_id: wo.id, date: day(10), lines: [{ order_line_no: 1, quantity: '1' }] })
  const si = await req('POST', `${b.C}/supplier-service-invoices`, { order_id: wo.id, supplier_invoice_no: 'SV-2611-001', invoice_date: day(10), date: day(10), lines: [{ order_line_no: 1, quantity: '1' }] })
  const wht = (Number(si.totals.net) * 0.03).toFixed(2)
  await req('POST', `${b.C}/payments`, {
    kind: 'supplier', supplier_id: s.id, date: day(18), lines: [{ invoice_id: si.id, amount: si.totals.gross, wht_type_id: b.wht.id }],
    methods: [{ cash_account_id: b.bank.id, amount: (Number(si.totals.gross) - Number(wht)).toFixed(2), reference: 'โอนผ่านธนาคาร' }],
  })
  await req('POST', `${b.C}/supplier-service-invoices/${si.id}/tax-invoices`, { tax_invoice_no: 'TX-2611-001', tax_invoice_date: day(18), date: day(18) })
  // ซื้อบริการตรง ยังไม่ได้ใบกำกับ (ภาษีซื้อยังไม่ถึงกำหนด)
  await req('POST', `${b.C}/supplier-service-invoices`, { supplier_id: s.id, supplier_invoice_no: 'SV-2611-002', invoice_date: day(24), date: day(24), price_includes_vat: false, lines: [{ item_id: air.id, quantity: '4', unit_price: '2000' }] })
  // ซื้อบริการตรง ได้ใบกำกับพร้อมใบแจ้งหนี้ (ภาษีซื้อเกิดทันที)
  await req('POST', `${b.C}/supplier-service-invoices`, { supplier_id: s.id, supplier_invoice_no: 'SV-2611-003', invoice_date: day(26), date: day(26), tax_invoice_no: 'TX-2611-003', tax_invoice_date: day(26), price_includes_vat: false, lines: [{ item_id: air.id, quantity: '2', unit_price: '2000' }] })
}

// รับเงิน (การเงิน) — amount รวม wht แล้ว
const receive = (b, customer, date, lines, cashAccount = b.bank) => {
  const net = lines.reduce((s, l) => s + Number(l.amount) - Number(l.wht ?? 0), 0).toFixed(2)
  return req('POST', `${b.C}/receipts`, { kind: 'customer', customer_id: customer.id, date, lines, methods: [{ cash_account_id: cashAccount.id, amount: net, reference: '' }] })
}

// ---------- ธุรกิจซื้อขายสินค้า ----------
async function trading() {
  const b = await base('DEMO-TRD', 'เดโม ซื้อขายสินค้า', 'trading', '0105566000101', 'บริษัท เดโม เทรดดิ้ง จำกัด')
  if (!b) return
  const [c1, c2] = b.customers
  const nb = await b.item('NB-14', 'โน้ตบุ๊ก 14 นิ้ว', 'stock', 'EA')
  const ms = await b.item('MS-01', 'เมาส์ไร้สาย', 'stock', 'EA')
  const mn = await b.item('MN-27', 'จอมอนิเตอร์ 27 นิ้ว', 'stock', 'EA')
  const inst = await b.item('SV-INST', 'ค่าติดตั้งและตั้งค่าเครื่อง', 'service', 'JOB')
  await purchase(b, b.suppliers[0], day(2), [
    { item_id: nb.id, quantity: '20', unit_price: '18000' },
    { item_id: ms.id, quantity: '100', unit_price: '250' },
    { item_id: mn.id, quantity: '15', unit_price: '5500' },
  ], { invNo: 'SUP-2611-001' })

  const qt = await req('POST', `${b.C}/quotations`, { customer_id: c1.id, date: day(5), valid_until: day(30), price_includes_vat: false, lines: [{ item_id: nb.id, quantity: '5', unit_price: '24900' }, { item_id: ms.id, quantity: '5', unit_price: '490' }, { item_id: inst.id, quantity: '5', unit_price: '500' }] })
  await req('PATCH', `${b.C}/quotations/${qt.id}`, { status: 'sent' })
  await req('PATCH', `${b.C}/quotations/${qt.id}`, { status: 'accepted' })
  const so = await req('POST', `${b.C}/sales-orders`, { quotation_id: qt.id, date: day(6) })
  await req('PATCH', `${b.C}/sales-orders/${so.id}`, { status: 'approved' })
  const dp = await req('POST', `${b.C}/sales-deposits`, { customer_id: c1.id, order_id: so.id, date: day(6), description: 'มัดจำ 20% ตามใบสั่งขาย', amount: '25000', price_includes_vat: false })
  await receive(b, c1, day(6), [{ invoice_id: dp.id, amount: dp.totals.gross }])
  const iv1 = await req('POST', `${b.C}/sales-invoices`, { order_id: so.id, date: day(10), warehouse_id: b.wh.id, lines: [{ order_line_no: 1, quantity: '5' }, { order_line_no: 2, quantity: '5' }, { order_line_no: 3, quantity: '5' }], deposits: [{ deposit_id: dp.id, amount: '25000' }] })
  await receive(b, c1, day(20), [{ invoice_id: iv1.id, amount: iv1.outstanding }])
  const iv2 = await req('POST', `${b.C}/sales-invoices`, { customer_id: c2.id, date: day(15), warehouse_id: b.wh.id, price_includes_vat: false, lines: [{ item_id: mn.id, quantity: '4', unit_price: '7900' }, { item_id: ms.id, quantity: '10', unit_price: '490' }] })
  const iv3 = await req('POST', `${b.C}/sales-invoices`, { customer_id: c2.id, date: day(22), warehouse_id: b.wh.id, price_includes_vat: false, lines: [{ item_id: nb.id, quantity: '2', unit_price: '24900' }] })
  await req('POST', `${b.C}/billing-notes`, { customer_id: c2.id, date: day(25), due_date: '2026-12-10', invoice_ids: [iv2.id, iv3.id], description: 'วางบิลประจำเดือนพฤศจิกายน' })
  await req('POST', `${b.C}/sales-credit-notes`, { invoice_id: iv2.id, date: day(24), kind: 'return', reason: 'เมาส์ชำรุด 1 ชิ้น', warehouse_id: b.wh.id, lines: [{ invoice_line_no: 2, quantity: '1' }] })
  await req('POST', `${b.C}/quotations`, { customer_id: c2.id, date: day(26), valid_until: '2026-12-26', price_includes_vat: false, lines: [{ item_id: mn.id, quantity: '10', unit_price: '7500' }] })
  await servicePurchases(b)
  console.log('✓ DEMO-TRD ธุรกิจซื้อขายสินค้า')
}

// ---------- ธุรกิจบริการทั่วไป ----------
async function service() {
  const b = await base('DEMO-SVC', 'เดโม บริการ', 'service', '0105566000202', 'บริษัท เดโม เซอร์วิส จำกัด')
  if (!b) return
  const [c1, c2] = b.customers
  const cons = await b.item('CS-HR', 'ที่ปรึกษาระบบบัญชี (รายชั่วโมง)', 'service', 'HR')
  const ma = await b.item('MA-MONTH', 'บริการดูแลระบบรายเดือน', 'service', 'JOB')
  const impl = await b.item('IMPL', 'ค่าติดตั้งและฝึกอบรมระบบ', 'service', 'JOB')
  // ใบแจ้งหนี้ 1: รับครบ (ลูกค้าหัก ณ ที่จ่าย 3%) → ภาษีขายเกิดทั้งใบ
  const sv1 = await req('POST', `${b.C}/service-invoices`, { customer_id: c1.id, date: day(3), price_includes_vat: false, lines: [{ item_id: impl.id, quantity: '1', unit_price: '50000' }] })
  await receive(b, c1, day(12), [{ invoice_id: sv1.id, amount: sv1.totals.gross, wht: '1500' }])
  // ใบแจ้งหนี้ 2: รับบางส่วน → ภาษีเกิดตามสัดส่วน ที่เหลือยังไม่ถึงกำหนด
  const sv2 = await req('POST', `${b.C}/service-invoices`, { customer_id: c1.id, date: day(10), price_includes_vat: false, lines: [{ item_id: cons.id, quantity: '40', unit_price: '1500' }] })
  await receive(b, c1, day(25), [{ invoice_id: sv2.id, amount: '32100', wht: '900' }])
  // ใบแจ้งหนี้ 3: ลูกค้าขอใบกำกับภาษีก่อนจ่าย
  const sv3 = await req('POST', `${b.C}/service-invoices`, { customer_id: c2.id, date: day(15), price_includes_vat: false, lines: [{ item_id: ma.id, quantity: '1', unit_price: '12000' }] })
  await req('POST', `${b.C}/service-invoices/${sv3.id}/tax-invoice`, { date: day(16) })
  // ใบแจ้งหนี้ 4 + ใบวางบิล: ยังไม่รับเงิน
  const sv4 = await req('POST', `${b.C}/service-invoices`, { customer_id: c2.id, date: day(25), price_includes_vat: false, lines: [{ item_id: ma.id, quantity: '1', unit_price: '12000' }, { item_id: cons.id, quantity: '6', unit_price: '1500' }] })
  await req('POST', `${b.C}/billing-notes`, { customer_id: c2.id, date: day(26), due_date: '2026-12-15', invoice_ids: [sv3.id, sv4.id], description: 'วางบิลค่าบริการเดือนพฤศจิกายน' })
  // มัดจำโครงการใหม่ (ยังไม่รับเงิน — รอการเงินยืนยัน)
  await req('POST', `${b.C}/sales-deposits`, { customer_id: c1.id, date: day(27), description: 'มัดจำโครงการ Phase 2', amount: '30000', price_includes_vat: false })
  // ค่าใช้จ่าย: จ้างผู้รับจ้างบุคคล หัก ณ ที่จ่าย 3%
  const exp = list(await req('GET', `${b.C}/accounts?q=5103000000&page_size=5`)).find((a) => a.code === '5103000000')
  await req('POST', `${b.C}/payments`, {
    kind: 'other', date: day(20), payee: { name: b.suppliers[1].name, tax_id: '3100500000004', tax_type: 'individual' },
    lines: [{ account_id: exp.id, description: 'ค่าจ้างผู้รับเหมาช่วงงานติดตั้ง', amount: '10000', wht_type_id: b.wht.id }],
    methods: [{ cash_account_id: b.bank.id, amount: '9700', reference: '' }],
  })
  await servicePurchases(b)
  console.log('✓ DEMO-SVC ธุรกิจบริการทั่วไป')
}

// ---------- ธุรกิจผลิตสินค้า ----------
async function manufacturing() {
  const b = await base('DEMO-MFG', 'เดโม ผลิตเฟอร์นิเจอร์', 'manufacturing', '0105566000303', 'บริษัท เดโม เฟอร์นิเจอร์ จำกัด')
  if (!b) return
  const [c1, c2] = b.customers
  const wood = await b.item('RM-WOOD', 'ไม้ยางพาราแปรรูป', 'stock', 'EA')
  const screw = await b.item('RM-SCREW', 'สกรูเกลียวปล่อย', 'stock', 'EA')
  const paint = await b.item('RM-PAINT', 'สีเคลือบเงา', 'stock', 'EA')
  const chair = await b.item('FG-CHAIR', 'เก้าอี้ไม้ยางพารา', 'stock', 'EA')
  const table = await b.item('FG-TABLE', 'โต๊ะทำงานไม้ยางพารา', 'stock', 'EA')
  await purchase(b, b.suppliers[0], day(2), [
    { item_id: wood.id, quantity: '500', unit_price: '120' },
    { item_id: screw.id, quantity: '5000', unit_price: '1.5' },
    { item_id: paint.id, quantity: '60', unit_price: '350' },
  ], { invNo: 'RM-2611-01' })
  const acct = list(await req('GET', `${b.C}/accounts?q=5065000000&page_size=5`)).find((a) => a.code === '5065000000')
  const bomChair = await req('POST', `${b.C}/boms`, {
    code: 'BOM-CHAIR', name: 'สูตรเก้าอี้ไม้', item_id: chair.id, output_quantity: '1', status: 'active', is_default: true,
    components: [{ item_id: wood.id, quantity: '4', scrap_percent: '5' }, { item_id: screw.id, quantity: '16', scrap_percent: '0' }, { item_id: paint.id, quantity: '0.2', scrap_percent: '0' }],
    conversion_costs: [{ description: 'ค่าแรงประกอบ', account_id: acct.id, amount: '150' }, { description: 'โสหุ้ยการผลิต', account_id: acct.id, amount: '40' }],
  })
  const bomTable = await req('POST', `${b.C}/boms`, {
    code: 'BOM-TABLE', name: 'สูตรโต๊ะทำงาน', item_id: table.id, output_quantity: '1', status: 'active', is_default: true,
    components: [{ item_id: wood.id, quantity: '10', scrap_percent: '5' }, { item_id: screw.id, quantity: '30', scrap_percent: '0' }, { item_id: paint.id, quantity: '0.5', scrap_percent: '0' }],
    conversion_costs: [{ description: 'ค่าแรงประกอบ', account_id: acct.id, amount: '350' }],
  })
  // ใบสั่งผลิต 1: ผลิตเสร็จ
  const mo1 = await req('POST', `${b.C}/production-orders`, { date: day(5), item_id: chair.id, bom_id: bomChair.id, quantity: '40', warehouse_id: b.wh.id, planned_start: day(5), planned_end: day(9), description: 'ล็อตเก้าอี้ส่งลูกค้า C001' })
  await req('POST', `${b.C}/production-orders/${mo1.id}/release`, {})
  const full1 = await req('GET', `${b.C}/production-orders/${mo1.id}`)
  await req('POST', `${b.C}/production-orders/${mo1.id}/issue`, { date: day(6), lines: full1.materials.map((m) => ({ item_id: m.item.id, quantity: m.required_quantity })) })
  await req('POST', `${b.C}/production-orders/${mo1.id}/complete`, { date: day(9), completed_quantity: '40' })
  // ใบสั่งผลิต 2: กำลังผลิต (เบิกวัตถุดิบบางส่วน)
  const mo2 = await req('POST', `${b.C}/production-orders`, { date: day(20), item_id: table.id, bom_id: bomTable.id, quantity: '10', warehouse_id: b.wh.id, planned_start: day(21), planned_end: day(30), description: 'โต๊ะทำงานสต็อก' })
  await req('POST', `${b.C}/production-orders/${mo2.id}/release`, {})
  const full2 = await req('GET', `${b.C}/production-orders/${mo2.id}`)
  await req('POST', `${b.C}/production-orders/${mo2.id}/issue`, { date: day(21), lines: [{ item_id: full2.materials[0].item.id, quantity: '60' }] })
  // ใบสั่งผลิต 3: ร่าง
  await req('POST', `${b.C}/production-orders`, { date: day(26), item_id: chair.id, bom_id: bomChair.id, quantity: '20', warehouse_id: b.wh.id, description: 'แผนผลิตเดือนธันวาคม' })
  // ขายสินค้าสำเร็จรูป
  const iv = await req('POST', `${b.C}/sales-invoices`, { customer_id: c1.id, date: day(12), warehouse_id: b.wh.id, price_includes_vat: false, lines: [{ item_id: chair.id, quantity: '30', unit_price: '1890' }] })
  await receive(b, c1, day(26), [{ invoice_id: iv.id, amount: iv.totals.gross }])
  await req('POST', `${b.C}/sales-invoices`, { customer_id: c2.id, date: day(24), warehouse_id: b.wh.id, price_includes_vat: false, lines: [{ item_id: chair.id, quantity: '8', unit_price: '1950' }] })
  await servicePurchases(b)
  console.log('✓ DEMO-MFG ธุรกิจผลิตสินค้า')
}

// ---------- ธุรกิจรับเหมาก่อสร้าง ----------
async function construction() {
  const b = await base('DEMO-CON', 'เดโม รับเหมาก่อสร้าง', 'construction', '0105566000404', 'บริษัท เดโม คอนสตรัคชั่น จำกัด')
  if (!b) return
  const [c1] = b.customers
  const cement = await b.item('MT-CEMENT', 'ปูนซีเมนต์ปอร์ตแลนด์ 50 กก.', 'stock', 'BAG')
  const steel = await b.item('MT-STEEL', 'เหล็กเส้น DB16', 'stock', 'EA')
  const prog = await b.item('CON-PROG', 'ค่างานก่อสร้างตามงวดงาน', 'service', 'JOB')
  const extra = await b.item('CON-VO', 'ค่างานเพิ่ม (Variation Order)', 'service', 'JOB')
  await purchase(b, b.suppliers[0], day(3), [{ item_id: cement.id, quantity: '400', unit_price: '145' }, { item_id: steel.id, quantity: '300', unit_price: '420' }], { invNo: 'MAT-2611-01' })
  // เบิกวัสดุเข้าหน้างาน
  await req('POST', `${b.C}/stock-documents`, { type: 'issue', date: day(8), warehouse_id: b.wh.id, status: 'posted', reference: 'โครงการอาคารสำนักงาน 3 ชั้น', lines: [{ item_id: cement.id, quantity: '250' }, { item_id: steel.id, quantity: '180' }] })
  // มัดจำ / เงินรับล่วงหน้าตามสัญญา 10%
  const dp = await req('POST', `${b.C}/sales-deposits`, { customer_id: c1.id, date: day(2), description: 'เงินรับล่วงหน้า 10% สัญญาก่อสร้างอาคาร 3 ชั้น', amount: '300000', price_includes_vat: false })
  await receive(b, c1, day(4), [{ invoice_id: dp.id, amount: dp.totals.gross, wht: '9000' }])
  // งวดงานที่ 1: หักเงินรับล่วงหน้าตามสัดส่วน รับเงินแล้ว (หัก ณ ที่จ่าย 3%)
  const sv1 = await req('POST', `${b.C}/service-invoices`, { customer_id: c1.id, date: day(15), price_includes_vat: false, description: 'เบิกงวดงานที่ 1 — งานฐานรากและเสาชั้น 1', lines: [{ item_id: prog.id, quantity: '1', unit_price: '900000' }], deposits: [{ deposit_id: dp.id, amount: '90000' }] })
  await receive(b, c1, day(28), [{ invoice_id: sv1.id, amount: sv1.outstanding, wht: '24300' }])
  // งวดงานที่ 2 + งานเพิ่ม: ยังไม่รับเงิน (ภาษียังไม่ถึงกำหนด)
  const sv2 = await req('POST', `${b.C}/service-invoices`, { customer_id: c1.id, date: day(28), price_includes_vat: false, description: 'เบิกงวดงานที่ 2 — งานโครงสร้างชั้น 2', lines: [{ item_id: prog.id, quantity: '1', unit_price: '750000' }, { item_id: extra.id, quantity: '1', unit_price: '45000' }], deposits: [{ deposit_id: dp.id, amount: '75000' }] })
  await req('POST', `${b.C}/billing-notes`, { customer_id: c1.id, date: day(29), due_date: '2026-12-29', invoice_ids: [sv2.id], description: 'วางบิลงวดงานที่ 2' })
  await servicePurchases(b)
  console.log('✓ DEMO-CON ธุรกิจรับเหมาก่อสร้าง')
}

// ---------- เงินสดย่อย (ทุกบริษัทตัวอย่าง — เพิ่มให้บริษัทที่มีอยู่แล้วได้ ข้ามถ้ามีกองทุน PC-HO แล้ว) ----------
// ตั้งกองทุน → ขอตั้งวงเงิน → การเงินจ่าย → ใบสำคัญจ่าย 3 ใบ (มีใบกำกับภาษี 1 ใบ) → ขอเบิกชดเชย → การเงินจ่าย
// → ใบสำคัญจ่ายที่อนุมัติแล้วแต่ยังไม่ได้ขอเบิกอีก 1 ใบ
async function pettyCash(code) {
  const co = list(await req('GET', `/me/companies?q=${code}&page_size=50`)).find((c) => c.code === code)
  if (!co) return
  const C = `/companies/${co.id}`
  if (list(await req('GET', `${C}/petty-cash-funds?q=PC-HO&page_size=5`)).some((f) => f.code === 'PC-HO')) {
    console.log(`- ${code} เงินสดย่อยมีอยู่แล้ว ข้าม`)
    return
  }
  const me = await req('GET', '/me')
  const gl = async (c) => list(await req('GET', `${C}/accounts?q=${c}&page_size=5`)).find((a) => a.code === c)
  const bank = list(await req('GET', `${C}/cash-accounts?q=KBANK&page_size=5`)).find((a) => a.code === 'KBANK')
  const [postage, travel, supplies] = [await gl('5309080000'), await gl('5308020000'), await gl('5309050000')]
  const fund = await req('POST', `${C}/petty-cash-funds`, { code: 'PC-HO', name: 'เงินสดย่อยสำนักงานใหญ่', custodian_user_id: me.id, imprest_amount: '20000', status: 'active' })
  const payRequest = (r, date) =>
    req('POST', `${C}/payments`, { kind: 'petty_cash', petty_cash_request_id: r.id, date, methods: [{ cash_account_id: bank.id, amount: r.amount, reference: 'โอนเข้าบัญชีผู้ถือเงินสดย่อย' }] })
  const est = await req('POST', `${C}/petty-cash-replenishments`, { fund_id: fund.id, kind: 'establish', date: day(1), description: 'ตั้งวงเงินสดย่อยสำนักงานใหญ่' })
  await payRequest(est, day(2))
  const voucher = async (date, payee, description, lines, vat) => {
    const v = await req('POST', `${C}/petty-cash-vouchers`, {
      fund_id: fund.id, date, payee, description, lines,
      vat_rate: vat ? '7' : '0', price_includes_vat: true, tax_invoice: vat ?? null,
    })
    await req('POST', `${C}/petty-cash-vouchers/${v.id}/approve`, {})
    return v
  }
  await voucher(day(4), { name: 'ไปรษณีย์ไทย สาขาห้วยขวาง' }, 'ส่งเอกสารวางบิลลูกค้า', [{ account_id: postage.id, description: 'ค่าส่ง EMS 6 ฉบับ', amount: '384' }])
  await voucher(day(7), { name: 'นายวิชัย ขับดี' }, 'ค่าแท็กซี่ไปพบลูกค้า', [{ account_id: travel.id, description: 'แท็กซี่ ไป-กลับ สีลม', amount: '420' }])
  await voucher(day(10), { name: 'บริษัท ออฟฟิศเมท จำกัด', tax_id: '0105560000555', branch_no: '00000' }, 'วัสดุสำนักงานประจำเดือน', [
    { account_id: supplies.id, description: 'กระดาษ A4 5 รีม', amount: '650' },
    { account_id: supplies.id, description: 'หมึกพิมพ์', amount: '1490' },
  ], { no: 'IV6611-0042', date: day(10) })
  const rep = await req('POST', `${C}/petty-cash-replenishments`, { fund_id: fund.id, kind: 'replenish', date: day(14), description: 'เบิกชดเชยรอบครึ่งเดือนแรก', voucher_ids: list(await req('GET', `${C}/petty-cash-vouchers?fund_id=${fund.id}&unrequested=true&page_size=50`)).map((v) => v.id) })
  await payRequest(rep, day(15))
  await voucher(day(18), { name: 'ร้านเครื่องเขียนสยาม' }, 'วัสดุสิ้นเปลืองเพิ่มเติม', [{ account_id: supplies.id, description: 'แฟ้มและปากกา', amount: '275' }])
  console.log(`✓ ${code} เงินสดย่อย`)
}

// ---------- ยื่นภาษี ต.ค. 2569 (ทุกบริษัทตัวอย่าง — ข้ามถ้าบันทึกการยื่นของ ต.ค. มีอยู่แล้ว) ----------
// จ่ายค่าบริการ ต.ค. ที่หัก ณ ที่จ่าย (ภ.ง.ด.53 นิติบุคคล / ภ.ง.ด.3 บุคคลธรรมดา) → บันทึกการยื่น ภ.ง.ด.3 / 53 / ภ.พ.30 ของ ต.ค.
// (ยอดจากแบบยื่นของระบบ; ภ.พ.30 ชำระเกิน = ยกไปเดือน พ.ย.) — ของ พ.ย. ยังไม่ยื่น ให้ทดลองบันทึกเอง
async function taxFilings(code) {
  const co = list(await req('GET', `/me/companies?q=${code}&page_size=50`)).find((c) => c.code === code)
  if (!co) return
  const C = `/companies/${co.id}`
  if (list(await req('GET', `${C}/tax-filings?year=2026&status=filed`)).some((f) => f.month === '2026-10')) {
    console.log(`- ${code} ยื่นภาษี ต.ค. มีอยู่แล้ว ข้าม`)
    return
  }
  const gl = async (c) => list(await req('GET', `${C}/accounts?q=${c}&page_size=5`)).find((a) => a.code === c)
  const bank = list(await req('GET', `${C}/cash-accounts?q=KBANK&page_size=5`)).find((a) => a.code === 'KBANK')
  const wht = list(await req('GET', `${C}/withholding-tax-types?q=SVC3&page_size=5`)).find((w) => w.code === 'SVC3')
  const [security, bookkeeping] = [await gl('5313000000'), await gl('5310020000')]
  const pay = (date, payee, account, description, amount, tax) =>
    req('POST', `${C}/payments`, {
      kind: 'other', date, payee, lines: [{ account_id: account.id, description, amount, wht_type_id: wht.id }],
      methods: [{ cash_account_id: bank.id, amount: (Number(amount) - Number(tax)).toFixed(2), reference: 'โอนผ่านธนาคาร' }],
    })
  await pay('2026-10-05', { name: 'บริษัท รักษาความปลอดภัยไทย จำกัด', tax_id: '0105557000777', tax_type: 'juristic', address: '12 ถนนรัชดาภิเษก ดินแดง กรุงเทพฯ 10400' },
    security, 'ค่าบริการรักษาความปลอดภัย ต.ค.', '15000', '450')
  await pay('2026-10-25', { name: 'นางสาวสุดา ทำบัญชี', tax_id: '3101200000123', tax_type: 'individual', address: '45 ซอยลาดพร้าว 10 จตุจักร กรุงเทพฯ 10900' },
    bookkeeping, 'ค่าทำบัญชี ต.ค.', '8000', '240')
  for (const form of ['pnd53', 'pnd3']) {
    const f = await req('GET', `${C}/tax-forms/withholding?form=${form}&month=2026-10`)
    await req('POST', `${C}/tax-filings`, { form, month: '2026-10', filed_date: '2026-11-07', amount: f.summary.wht, reference: `RD-${form.toUpperCase()}-6910` })
  }
  const pp30 = await req('GET', `${C}/tax-forms/pp30?month=2026-10`)
  await req('POST', `${C}/tax-filings`, { form: 'pp30', month: '2026-10', filed_date: '2026-11-15', amount: pp30.payable, carry_forward: pp30.overpaid, reference: 'RD-PP30-6910' })
  console.log(`✓ ${code} ยื่นภาษี ต.ค.`)
}

// ---------- บุคคล: ผู้รับเหมา (ทุกบริษัทตัวอย่าง — ข้ามถ้ามีใบสรุปค่าแรงแล้ว; แต่ละขั้นใช้ของที่มีอยู่ซ้ำ จึงรันต่อได้ถ้าค้างกลางทาง) ----------
// โครงการ 2 แห่ง → ผู้รับเหมา 6 ราย + อัตรา → ลงงานรายวัน 1 พ.ย. – 3 ธ.ค. (ทำงาน / ครึ่งวัน / OT / ลา / ขาด, อาทิตย์หยุด)
// → งานเหมา 2 งาน → เบิกเงิน 3 ใบ (จ่ายจากเงินสดย่อย) → ใบสรุปค่าแรง 1–15 พ.ย. (อนุมัติ + จ่ายครบ),
// 16–30 พ.ย. (อนุมัติ + จ่ายบางคน), 1–15 ธ.ค. (ร่าง)
async function hr(code) {
  const co = list(await req('GET', `/me/companies?q=${code}&page_size=50`)).find((c) => c.code === code)
  if (!co) return
  const C = `/companies/${co.id}`
  if (list(await req('GET', `${C}/hr-pay-runs?page_size=5`)).length > 0) {
    console.log(`- ${code} บุคคลมีอยู่แล้ว ข้าม`)
    return
  }
  const project = async (pcode, name, start) =>
    list(await req('GET', `${C}/project-sites?q=${pcode}&page_size=5`)).find((p) => p.code === pcode) ??
    (await req('POST', `${C}/project-sites`, { code: pcode, name, start_date: start, status: 'active' }))
  const office = await project('PRJ-OFFICE', 'อาคารสำนักงาน 3 ชั้น ถนนพระราม 9', '2026-10-01')
  const house = await project('PRJ-HOUSE', 'บ้านพักอาศัย หมู่บ้านสุขใจ', '2026-11-01')

  const people = [
    ['CT001', 'นายสมศักดิ์ ใจดี', 'individual', '3100100000011', 'ช่างปูน', '500', '90'],
    ['CT002', 'นายบุญมี แข็งแรง', 'individual', '3100100000022', 'กรรมกร', '400', '70'],
    ['CT003', 'นายประยุทธ ขยันงาน', 'individual', '3100100000033', 'ช่างเหล็ก', '550', '100'],
    ['CT004', 'นางสาวมาลี สุขใจ', 'individual', '3100100000044', 'กรรมกร', '380', '65'],
    ['CT005', 'นายเอกชัย ไฟฟ้า', 'individual', '3100100000055', 'ช่างไฟฟ้า', '650', '110'],
    ['CT006', 'บริษัท แรงงานไทย จำกัด', 'juristic', '0105559000066', 'ทีมช่างกระเบื้อง 3 คน', '1500', '250'],
  ]
  const ct = Object.fromEntries(list(await req('GET', `${C}/hr-contractors?page_size=100`)).map((c) => [c.code, c]))
  for (const [cc, name, taxType, taxId, note, daily, ot] of people) {
    if (ct[cc]) continue
    ct[cc] = await req('POST', `${C}/hr-contractors`, {
      code: cc, name, tax_type: taxType, tax_id: taxId, phone: '08-1234-5678', note, wht_rate: '3',
      bank: { bank_name: 'กสิกรไทย', account_no: `0${cc.slice(2)}-2-34567-8`, account_name: name },
    })
    await req('POST', `${C}/hr-contractors/${ct[cc].id}/rates`, { effective_from: '2026-10-01', daily_rate: daily, ot_hourly_rate: ot })
  }
  // ช่างเหล็กได้ค่าแรงสูงกว่าที่บ้านพัก (อัตราเฉพาะโครงการ)
  if (!list(await req('GET', `${C}/hr-contractors/${ct.CT003.id}/rates`)).some((r) => r.project?.id === house.id)) await req('POST', `${C}/hr-contractors/${ct.CT003.id}/rates`, { project_site_id: house.id, effective_from: '2026-11-01', daily_rate: '600', ot_hourly_rate: '110', note: 'งานบ้านพัก' })

  // ---------- ลงงานรายวัน ----------
  const special = {
    '2026-11-10': { CT002: { kind: 'leave', note: 'ลากิจ' } },
    '2026-11-18': { CT004: { kind: 'leave', note: 'ลาป่วย' } },
    '2026-11-24': { CT002: { kind: 'absent' } },
    '2026-12-02': { CT001: { kind: 'absent' } },
  }
  const dates = []
  for (let d = new Date('2026-11-01T00:00:00Z'); d <= new Date('2026-12-03T00:00:00Z'); d.setUTCDate(d.getUTCDate() + 1)) dates.push(d.toISOString().slice(0, 10))
  for (const date of dates) {
    const wd = new Date(`${date}T00:00:00Z`).getUTCDay()
    if (wd === 0) continue // อาทิตย์หยุด
    const dom = Number(date.slice(8))
    const sat = wd === 6
    const week = Math.floor((dom - 1) / 7)
    const plan = {
      CT001: office,
      CT002: office,
      CT003: week % 2 === 0 ? office : house,
      CT004: house,
      CT005: wd % 2 === 1 ? office : house,
      CT006: house,
    }
    const entries = Object.entries(plan).map(([cc, p]) => {
      const sp = special[date]?.[cc]
      if (sp) return { contractor_id: ct[cc].id, ...sp }
      return {
        contractor_id: ct[cc].id, kind: 'work', project_site_id: p.id,
        days: sat && cc !== 'CT006' ? '0.5' : '1',
        ot_hours: !sat && (cc === 'CT001' || cc === 'CT003') && dom % 3 === 0 ? '2' : '0',
      }
    })
    await req('PUT', `${C}/hr-day-sheets`, { date, entries })
  }

  // ---------- งานเหมา ----------
  if (list(await req('GET', `${C}/hr-jobs?page_size=5`)).length === 0) await req('POST', `${C}/hr-jobs`, { contractor_id: ct.CT006.id, project_site_id: house.id, date: '2026-11-14', description: 'ปูกระเบื้องพื้นชั้น 1', quantity: '85', unit: 'ตร.ม.', unit_price: '120' })
  if (list(await req('GET', `${C}/hr-jobs?page_size=5`)).length === 1) await req('POST', `${C}/hr-jobs`, { contractor_id: ct.CT003.id, project_site_id: office.id, date: '2026-11-27', description: 'ผูกเหล็กคานชั้น 2', quantity: '1', unit: 'งาน', unit_price: '8500' })

  // ---------- เบิกเงิน (จ่ายจากเงินสดย่อย PC-HO) ----------
  const fund = list(await req('GET', `${C}/petty-cash-funds?q=PC-HO&page_size=5`)).find((f) => f.code === 'PC-HO')
  const hasAdvances = list(await req('GET', `${C}/hr-advances?page_size=5`)).length > 0
  for (const [cc, date, amount, note] of hasAdvances ? [] : [['CT002', '2026-11-08', '1000', 'ค่ารถกลับบ้าน'], ['CT004', '2026-11-20', '500', 'ค่ายา'], ['CT001', '2026-12-01', '800', 'ค่าเช่าห้อง']]) {
    await req('POST', `${C}/hr-advances`, { contractor_id: ct[cc].id, fund_id: fund.id, date, amount, note })
  }

  // ---------- ใบสรุปค่าแรง + จ่ายที่การเงิน ----------
  const types = Object.fromEntries(list(await req('GET', `${C}/hr-adjustment-types?page_size=50`)).map((t) => [t.code, t.id]))
  const bank = list(await req('GET', `${C}/cash-accounts?q=KBANK&page_size=5`)).find((a) => a.code === 'KBANK')
  const wht = list(await req('GET', `${C}/withholding-tax-types?q=SVC3&page_size=5`)).find((w) => w.code === 'SVC3')
  const payWages = async (contractor, date) => {
    const slips = list(await req('GET', `${C}/payments/open-pay-slips?contractor_id=${contractor.id}`))
    if (!slips.length) return
    const lines = slips.map((s) => ({ invoice_id: s.id, amount: s.outstanding, wht_type_id: wht.id }))
    const gross = slips.reduce((a, s) => a + Number(s.outstanding), 0)
    const tax = slips.reduce((a, s) => a + Math.round(Number(s.outstanding) * 3) / 100, 0)
    await req('POST', `${C}/payments`, { kind: 'contractor', contractor_id: contractor.id, date, lines,
      methods: [{ cash_account_id: bank.id, amount: (gross - tax).toFixed(2), reference: `โอนค่าแรง ${contractor.code}` }] })
  }
  const r1 = await req('POST', `${C}/hr-pay-runs`, { period_start: '2026-11-01', description: 'ค่าแรงผู้รับเหมา 1–15 พ.ย.' })
  await req('PUT', `${C}/hr-pay-runs/${r1.id}`, { description: 'ค่าแรงผู้รับเหมา 1–15 พ.ย.', adjustments: [
    { contractor_id: ct.CT001.id, type_id: types.TRAVEL, amount: '200', note: 'ค่าเดินทางไปรับวัสดุ' },
  ] })
  await req('POST', `${C}/hr-pay-runs/${r1.id}/approve`, {})
  for (const cc of Object.keys(ct)) await payWages(ct[cc], '2026-11-16')

  const r2 = await req('POST', `${C}/hr-pay-runs`, { period_start: '2026-11-16', description: 'ค่าแรงผู้รับเหมา 16–30 พ.ย.' })
  await req('PUT', `${C}/hr-pay-runs/${r2.id}`, { description: 'ค่าแรงผู้รับเหมา 16–30 พ.ย.', adjustments: [
    { contractor_id: ct.CT002.id, type_id: types.FINE, amount: '150', note: 'ทำเครื่องมือเสียหาย' },
    { contractor_id: ct.CT005.id, type_id: types.TRAVEL, amount: '300', note: 'เบี้ยเลี้ยงทำงานต่างพื้นที่' },
  ] })
  await req('POST', `${C}/hr-pay-runs/${r2.id}/approve`, {})
  for (const cc of ['CT001', 'CT006']) await payWages(ct[cc], '2026-12-01')

  await req('POST', `${C}/hr-pay-runs`, { period_start: '2026-12-01', description: 'ค่าแรงผู้รับเหมา 1–15 ธ.ค.' })
  console.log(`✓ ${code} บุคคล (ผู้รับเหมา / ลงงาน / เบิกเงิน / ใบสรุปค่าแรง)`)
}

// ยอดยกมา ม.ค.–ต.ค. (เริ่มใช้ระบบเดือน พ.ย.): เงินได้ / ประกันสังคม / กองทุน 10 เดือน + ภาษีประมาณการ (สูตรเดียวกับระบบ)
// รหัส: [เงินได้ต่อเดือน (รวมค่าตำแหน่ง), % กองทุน, เงินเดือนที่คิดกองทุน]
const PEOPLE_PAY = { EM001: ['50000', '5', '45000'], EM002: ['26000', '0', '26000'], EM003: ['18000', '0', '18000'], EM004: ['22000', '3', '22000'], EM005: ['12000', '0', '12000'] }
const ALLOW = { EM001: { spouse: true, children: 2, parents: 0, life_insurance: '30000', health_insurance: '0', home_loan_interest: '60000', other: '0' } }
function incomeTax(net) {
  const brackets = [[150000, 0], [300000, 5], [500000, 10], [750000, 15], [1000000, 20], [2000000, 25], [5000000, 30], [Infinity, 35]]
  let tax = 0
  let lower = 0
  for (const [upTo, rate] of brackets) {
    if (net <= lower) break
    tax += ((Math.min(net, upTo) - lower) * rate) / 100
    lower = upTo
  }
  return tax
}
function opening(ec) {
  const [monthly, pfRate, pfBase] = PEOPLE_PAY[ec]
  const income = Number(monthly)
  const sso = Math.round(Math.min(Math.max(income, 1650), 17500) * 0.05)
  const pf = (Number(pfBase) * Number(pfRate)) / 100
  const a = ALLOW[ec] ?? {}
  const year = income * 12
  const allow = 60000 + (a.spouse ? 60000 : 0) + 30000 * (a.children ?? 0) + Math.min(Number(a.life_insurance ?? 0), 100000) +
    Math.min(Number(a.home_loan_interest ?? 0), 100000) + sso * 12 + Math.min(pf * 12, year * 0.15, 500000)
  const monthTax = incomeTax(Math.max(year - Math.min(year / 2, 100000) - allow, 0)) / 12
  return { month: 10, income: String(income * 10), tax: (monthTax * 10).toFixed(2), sso: String(sso * 10), pf: (pf * 10).toFixed(2) }
}
async function openings(C, em) {
  for (const ec of Object.keys(PEOPLE_PAY)) {
    if (!em[ec]) continue
    const a = ALLOW[ec] ?? { spouse: false, children: 0, parents: 0, life_insurance: '0', health_insurance: '0', home_loan_interest: '0', other: '0' }
    await req('PUT', `${C}/hr-employees/${em[ec].id}/allowances/2026`, { ...a, opening: opening(ec) })
  }
}

// ---------- เงินเดือนพนักงานประจำ (ทุกบริษัทตัวอย่าง — ข้ามถ้ามีงวดเงินเดือนแล้ว; ใช้แผนก / พนักงานที่มีอยู่ซ้ำ จึงรันต่อได้ถ้าค้างกลางทาง) ----------
// แผนก 2 แห่ง → พนักงาน 5 คน (เดือนละครั้ง 3 / เดือนละ 2 รอบ 2) + เงินเดือน + ค่าลดหย่อน / ยอดยกมา ม.ค.–ต.ค. → ลงเวลา 2 พ.ย. – 3 ธ.ค. (จ.–ศ., สาย / OT)
// → ลา (ป่วย / ไม่รับค่าจ้าง / พักร้อน) → เงินกู้ 1 ใบ (จ่ายจากเงินสดย่อย ผ่อน 3 งวด)
// → งวด พ.ย. เดือนละครั้ง (อนุมัติ + จ่าย), 1–15 พ.ย. / 16–30 พ.ย. (อนุมัติ; จ่ายรอบแรก), 1–15 ธ.ค. (ร่าง)
async function payroll(code) {
  const co = list(await req('GET', `/me/companies?q=${code}&page_size=50`)).find((c) => c.code === code)
  if (!co) return
  const C = `/companies/${co.id}`
  if (list(await req('GET', `${C}/hr-payrolls?page_size=5`)).length > 0) {
    // ยอดยกมาเพิ่มภายหลัง (PUT ซ้ำได้) — งวดที่อนุมัติแล้วไม่เปลี่ยน, งวดร่างคำนวณใหม่
    await openings(C, Object.fromEntries(list(await req('GET', `${C}/hr-employees?page_size=100`)).map((e) => [e.code, e])))
    console.log(`- ${code} เงินเดือนมีอยู่แล้ว ข้าม (ตั้งยอดยกมาแล้ว)`)
    return
  }
  const dept = async (dcode, name) =>
    list(await req('GET', `${C}/departments?q=${dcode}&page_size=20`)).find((d) => d.code === dcode) ??
    (await req('POST', `${C}/departments`, { code: dcode, name, status: 'active' }))
  const adm = await dept('ADM', 'บริหารและบัญชี')
  const ops = await dept('OPS', 'ปฏิบัติการ')

  const people = [
    // code, title, first, last, national id, dept, position, schedule, salary, pf
    ['EM001', 'นาย', 'วิชัย', 'มั่นคง', '1100500000011', adm, 'ผู้จัดการทั่วไป', 'monthly', '45000', '5'],
    ['EM002', 'นางสาว', 'สุนิสา', 'รักบัญชี', '1100500000022', adm, 'เจ้าหน้าที่บัญชี', 'monthly', '26000', '0'],
    ['EM003', 'นาง', 'พรทิพย์', 'ใจเย็น', '1100500000033', adm, 'ธุรการ', 'monthly', '18000', '0'],
    ['EM004', 'นาย', 'ธนพล', 'ขยันยิ่ง', '1100500000044', ops, 'หัวหน้างาน', 'semimonthly', '22000', '3'],
    ['EM005', 'นาย', 'สมพงษ์', 'ทำดี', '1100500000055', ops, 'พนักงานปฏิบัติการ', 'semimonthly', '12000', '0'],
  ]
  const em = Object.fromEntries(list(await req('GET', `${C}/hr-employees?page_size=100`)).map((e) => [e.code, e]))
  for (const [ec, title, first, last, nid, d, position, schedule, salary, pf] of people) {
    if (em[ec]) continue
    em[ec] = await req('POST', `${C}/hr-employees`, {
      code: ec, title, first_name: first, last_name: last, national_id: nid, department_id: d.id, position, start_date: '2025-06-01',
      schedule, sso_enrolled: true, pf_rate: pf, pf_employer: pf, phone: '08-1234-5678', address: 'กรุงเทพมหานคร',
      bank: { bank_name: 'กสิกรไทย', account_no: `123-4-${nid.slice(-5)}-0`, account_name: `${title}${first} ${last}` },
    })
    await req('POST', `${C}/hr-employees/${em[ec].id}/salaries`, { effective_from: '2025-06-01', amount: salary })
  }
  if (list(await req('GET', `${C}/hr-employees/${em.EM002.id}/salaries`)).length === 1) {
    await req('POST', `${C}/hr-employees/${em.EM002.id}/salaries`, { effective_from: '2026-11-01', amount: '28000', note: 'ปรับเงินเดือนประจำปี' })
  }
  await openings(C, em)

  // ---------- ลงเวลา (จ.–ศ.) ----------
  const days = []
  for (let d = new Date(Date.UTC(2026, 10, 2)); d <= new Date(Date.UTC(2026, 11, 3)); d.setUTCDate(d.getUTCDate() + 1)) {
    if (d.getUTCDay() >= 1 && d.getUTCDay() <= 5) days.push(d.toISOString().slice(0, 10))
  }
  const off = { EM003: ['2026-11-10', '2026-11-11'], EM005: ['2026-11-18'], EM004: ['2026-12-01'] }
  for (const [i, date] of days.entries()) {
    const entries = []
    for (const ec of Object.keys(em)) {
      if (off[ec]?.includes(date)) continue
      const late = (ec === 'EM005' && i % 4 === 0) || (ec === 'EM003' && i % 7 === 3)
      const ot = ec === 'EM004' && i % 3 === 0 ? '2' : ec === 'EM005' && i % 5 === 1 ? '3' : '0'
      entries.push({ employee_id: em[ec].id, check_in: late ? '08:50' : '08:20', check_out: ot !== '0' ? (ot === '3' ? '20:30' : '19:30') : '17:30', ot_hours: ot, ot_multiplier: '1.5' })
    }
    await req('PUT', `${C}/hr-time-sheets`, { date, entries })
  }

  // ---------- ลา ----------
  const lt = Object.fromEntries(list(await req('GET', `${C}/hr-leave-types`)).map((t) => [t.code, t.id]))
  if (list(await req('GET', `${C}/hr-leaves?page_size=5`)).length === 0) {
    for (const [ec, type, from, to, note] of [
      ['EM003', 'SICK', '2026-11-10', '2026-11-11', 'ไข้หวัด'],
      ['EM005', 'UNPAID', '2026-11-18', '2026-11-18', 'ธุระส่วนตัว (เกินสิทธิ์ลากิจ)'],
      ['EM004', 'VACATION', '2026-12-01', '2026-12-01', 'พักร้อน'],
    ]) await req('POST', `${C}/hr-leaves`, { employee_id: em[ec].id, type_id: lt[type], from, to, note })
  }

  // ---------- เงินกู้ (จ่ายจากเงินสดย่อย PC-HO) ----------
  const fund = list(await req('GET', `${C}/petty-cash-funds?q=PC-HO&page_size=5`)).find((f) => f.code === 'PC-HO')
  if (list(await req('GET', `${C}/hr-loans?page_size=5`)).length === 0) {
    await req('POST', `${C}/hr-loans`, { employee_id: em.EM005.id, fund_id: fund.id, date: '2026-11-05', amount: '3000', installment: '1000', note: 'ค่ารักษาพยาบาลบิดา' })
  }

  // ---------- งวดเงินเดือน + จ่ายทั้งงวดที่การเงิน ----------
  const it = Object.fromEntries(list(await req('GET', `${C}/hr-income-types`)).map((t) => [t.code, t.id]))
  const bank = list(await req('GET', `${C}/cash-accounts?q=KBANK&page_size=5`)).find((a) => a.code === 'KBANK')
  const run = async (schedule, start, description, lines = []) => {
    const r = await req('POST', `${C}/hr-payrolls`, { schedule, period_start: start, description })
    if (lines.length) await req('PUT', `${C}/hr-payrolls/${r.id}`, { description, lines })
    return r
  }
  const approve = (r) => req('POST', `${C}/hr-payrolls/${r.id}/approve`, {})
  const pay = async (r, date) => {
    const x = await req('GET', `${C}/hr-payrolls/${r.id}`)
    await req('POST', `${C}/payments`, { kind: 'payroll', date, description: x.description, lines: [{ invoice_id: x.id, amount: x.totals.net }],
      methods: [{ cash_account_id: bank.id, amount: x.totals.net, reference: `โอนเงินเดือน ${x.document_no}` }] })
  }
  const nov = await run('monthly', '2026-11-01', 'เงินเดือน พ.ย. 2569', [
    { employee_id: em.EM001.id, type_id: it.POSITION, amount: '5000' },
    { employee_id: em.EM002.id, type_id: it.DILIGENCE, amount: '500' },
    { employee_id: em.EM003.id, type_id: it.FINE, amount: '200', note: 'มาสายเกินกำหนด' },
  ])
  await approve(nov)
  await pay(nov, '2026-11-30')
  const h1 = await run('semimonthly', '2026-11-01', 'เงินเดือนรายครึ่งเดือน 1–15 พ.ย.')
  await approve(h1)
  await pay(h1, '2026-11-16')
  const h2 = await run('semimonthly', '2026-11-16', 'เงินเดือนรายครึ่งเดือน 16–30 พ.ย.', [
    { employee_id: em.EM004.id, type_id: it.COMMISSION, amount: '1500', note: 'ยอดงานเกินเป้า' },
  ])
  await approve(h2)
  await run('semimonthly', '2026-12-01', 'เงินเดือนรายครึ่งเดือน 1–15 ธ.ค.')
  console.log(`✓ ${code} เงินเดือน (พนักงาน / ลงเวลา / ลา / เงินกู้ / งวดเงินเดือน)`)
}

// ---------- ทรัพย์สินถาวร (ทุกบริษัทตัวอย่าง — ข้ามถ้ามีทรัพย์สินแล้ว) ----------
// ยอดยกมา: ที่ดิน + อาคารสำนักงาน (ค่าเสื่อมสะสมยกมา) → ซื้อโน้ตบุ๊ก 3 เครื่อง + เครื่องพิมพ์ (ใบสั่งซื้อ → รับ → แจ้งหนี้ → จ่าย)
//   (บริษัทที่ไม่มีบัญชี GR/IR เช่น ธุรกิจบริการ = บันทึกรายการบัญชีซื้อเอง — รอขึ้นทะเบียนแสดงเป็นรายการบัญชีที่ไม่มีเอกสารซื้อ)
// → ขึ้นทะเบียนโน้ตบุ๊ก 2 เครื่อง + เครื่องพิมพ์ (โน้ตบุ๊กเครื่องที่ 3 ค้างอยู่ใน "รอขึ้นทะเบียน") → ค่าเสื่อม ต.ค. 2569
// รันซ้ำได้: ข้ามขั้นที่ทำไปแล้ว (ดูจากชื่อทรัพย์สิน / รหัสสินค้า)
async function fixedAssets(code) {
  const co = list(await req('GET', `/me/companies?q=${code}&page_size=50`)).find((c) => c.code === code)
  if (!co) return
  const C = `/companies/${co.id}`
  const names = new Set(list(await req('GET', `${C}/fixed-assets?page_size=100`)).map((a) => a.name))
  if (names.has('เครื่องพิมพ์มัลติฟังก์ชัน')) {
    console.log(`- ${code} ทรัพย์สินมีอยู่แล้ว ข้าม`)
    return
  }
  const cats = Object.fromEntries(list(await req('GET', `${C}/fixed-asset-categories?page_size=50`)).map((c) => [c.code, c]))
  const find = async (path, code) => list(await req('GET', `${C}/${path}?q=${code}&page_size=5`)).find((x) => x.code === code)
  const [supplier, wh, bank, uom] = [await find('suppliers', 'S001'), await find('warehouses', 'WH-MAIN'), await find('cash-accounts', 'KBANK'), await find('uoms', 'EA')]
  const equipment = cats.EQUIPMENT
  // ยอดยกมา ณ 31 ธ.ค. 2568
  if (!names.has('ที่ดินสำนักงานใหญ่ 1 ไร่')) await req('POST', `${C}/fixed-assets`, { source: 'opening', opening_as_of: '2025-12-31', name: 'ที่ดินสำนักงานใหญ่ 1 ไร่', category_id: cats.LAND.id, acquired_on: '2020-01-15', cost: '3000000', salvage_value: '0', useful_life_months: 0, location: 'สำนักงานใหญ่' })
  if (!names.has('อาคารสำนักงาน 3 ชั้น')) await req('POST', `${C}/fixed-assets`, {
    source: 'opening', opening_as_of: '2025-12-31', opening_accumulated: '600000', name: 'อาคารสำนักงาน 3 ชั้น', category_id: cats.BUILDING.id,
    acquired_on: '2021-01-01', cost: '2400000', salvage_value: '0', useful_life_months: 240, location: 'สำนักงานใหญ่',
  })
  // ซื้อ: สินค้าไม่นับสต็อกที่บัญชีซื้อ = บัญชีราคาทุนของหมวดอุปกรณ์
  const grir = (await req('GET', `${C}/purchasing-settings`)).grir_account_id
  if (grir) {
    const item = async (c, name) => (await find('items', c)) ?? req('POST', `${C}/items`, { code: c, name, type: 'non_stock', uom_id: uom.id, purchase_account_id: equipment.cost_account.id, status: 'active' })
    const [nb, prn] = [await item('FA-NB', 'โน้ตบุ๊กสำนักงาน'), await item('FA-PRN', 'เครื่องพิมพ์มัลติฟังก์ชัน')]
    const lines = [{ item_id: nb.id, quantity: '3', unit_price: '28000' }, { item_id: prn.id, quantity: '1', unit_price: '15000' }]
    const po = await req('POST', `${C}/purchase-orders`, { supplier_id: supplier.id, date: day(5), delivery_date: day(5), price_includes_vat: false, description: 'ซื้ออุปกรณ์สำนักงาน', lines })
    await req('PATCH', `${C}/purchase-orders/${po.id}`, { status: 'approved' })
    const ol = lines.map((l, i) => ({ order_line_no: i + 1, quantity: l.quantity }))
    await req('POST', `${C}/goods-receipts`, { order_id: po.id, date: day(5), warehouse_id: wh.id, lines: ol })
    const inv = await req('POST', `${C}/supplier-invoices`, { order_id: po.id, supplier_invoice_no: `IT-${code}-01`, date: day(5), lines: ol })
    await req('POST', `${C}/payments`, {
      kind: 'supplier', supplier_id: supplier.id, date: day(12), lines: [{ invoice_id: inv.id, amount: inv.totals.gross }],
      methods: [{ cash_account_id: bank.id, amount: inv.totals.gross, reference: 'โอนผ่านธนาคาร' }],
    })
  } else {
    const gl = async (c) => list(await req('GET', `${C}/accounts?q=${c}&page_size=5`)).find((a) => a.code === c)
    const gen = list(await req('GET', `${C}/journals?page_size=50`)).find((j) => j.code === 'GEN')
    await req('POST', `${C}/journal-entries`, {
      journal_id: gen.id, date: day(5), description: 'ซื้ออุปกรณ์สำนักงาน (โอนเงิน)', reference: `IT-${code}-01`, status: 'posted', lines: [
        { account_id: equipment.cost_account.id, debit: '99000', credit: null, description: 'โน้ตบุ๊กสำนักงาน 3 เครื่อง + เครื่องพิมพ์มัลติฟังก์ชัน' },
        { account_id: (await gl('1101030100')).id, debit: null, credit: '99000' },
      ],
    })
  }
  const src = list(await req('GET', `${C}/fixed-asset-sources?category_id=${equipment.id}`)).find((s) => s.date === day(5) && Number(s.remaining) === 99000)
  if (!src) throw new Error('ไม่พบรายการซื้ออุปกรณ์ที่รอขึ้นทะเบียน')
  const register = (name, cost, location) =>
    req('POST', `${C}/fixed-assets`, { source: 'ledger', entry_id: src.entry_id, line_no: src.line_no, name, category_id: equipment.id, cost, salvage_value: '0', useful_life_months: 36, location })
  await register('โน้ตบุ๊กสำนักงาน #1', '28000', 'ฝ่ายบัญชี')
  await register('โน้ตบุ๊กสำนักงาน #2', '28000', 'ฝ่ายขาย')
  await register('เครื่องพิมพ์มัลติฟังก์ชัน', '15000', 'ห้องธุรการ')
  await req('POST', `${C}/depreciation-runs`, { year: 2026, month: 10 })
  console.log(`✓ ${code} ทรัพย์สินถาวร`)
}

for (const fn of [trading, service, manufacturing, construction]) {
  try {
    await fn()
  } catch (e) {
    console.error(`✗ ${fn.name}: ${e.message}`)
    process.exitCode = 1
  }
}

for (const code of ['DEMO-TRD', 'DEMO-SVC', 'DEMO-MFG', 'DEMO-CON']) {
  try {
    await pettyCash(code)
  } catch (e) {
    console.error(`✗ pettyCash ${code}: ${e.message}`)
    process.exitCode = 1
  }
  try {
    await taxFilings(code)
  } catch (e) {
    console.error(`✗ taxFilings ${code}: ${e.message}`)
    process.exitCode = 1
  }
  try {
    await fixedAssets(code)
  } catch (e) {
    console.error(`✗ fixedAssets ${code}: ${e.message}`)
    process.exitCode = 1
  }
}

for (const code of ['DEMO-CON', 'DEMO-SVC', 'DEMO-TRD', 'DEMO-MFG']) {
  try {
    await hr(code)
  } catch (e) {
    console.error(`✗ hr ${code}: ${e.message}`)
    process.exitCode = 1
  }
  try {
    await payroll(code)
  } catch (e) {
    console.error(`✗ payroll ${code}: ${e.message}`)
    process.exitCode = 1
  }
}
