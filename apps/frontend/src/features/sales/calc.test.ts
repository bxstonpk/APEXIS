import { describe, expect, it } from 'vitest'
import { toUnits } from '@/features/accounting/money'
import { allocateDiscount, bahtText, lineAmounts, priceLines } from './calc'

const u = (s: string) => toUnits(s)

describe('lineAmounts (สูตรเดียวกับ backend)', () => {
  it('ราคาแยก VAT: VAT = ฐาน × 7%', () => {
    expect(lineAmounts('3', '100', '7', false)).toEqual({ net: u('300'), vat: u('21'), gross: u('321') })
  })
  it('ราคารวม VAT: VAT = ฐาน × 7 / 107 (ปัด 2 ตำแหน่ง)', () => {
    expect(lineAmounts('1', '1070', '7', true)).toEqual({ net: u('1000'), vat: u('70'), gross: u('1070') })
    expect(lineAmounts('1', '100', '7', true)).toEqual({ net: u('93.46'), vat: u('6.54'), gross: u('100') })
  })
  it('ไม่จด VAT: ไม่มีภาษี', () => {
    expect(lineAmounts('2', '50.5', '0', false)).toEqual({ net: u('101'), vat: 0n, gross: u('101') })
  })
})

describe('bahtText', () => {
  it.each([
    ['0', 'ศูนย์บาทถ้วน'],
    ['1', 'หนึ่งบาทถ้วน'],
    ['11', 'สิบเอ็ดบาทถ้วน'],
    ['21.50', 'ยี่สิบเอ็ดบาทห้าสิบสตางค์'],
    ['1070', 'หนึ่งพันเจ็ดสิบบาทถ้วน'],
    ['1000001', 'หนึ่งล้านเอ็ดบาทถ้วน'],
    ['2500000.25', 'สองล้านห้าแสนบาทยี่สิบห้าสตางค์'],
  ])('%s → %s', (n, words) => {
    expect(bahtText(n)).toBe(words)
  })
})

describe('ส่วนลดท้ายบิล (สูตรเดียวกับ backend)', () => {
  it('ยอดเงิน: กระจายตามสัดส่วน เศษไปบรรทัดแรก', () => {
    expect(allocateDiscount([u('100'), u('100'), u('100')], { kind: 'amount', value: '10' })).toEqual({ lines: [u('3.34'), u('3.33'), u('3.33')], total: u('10') })
  })
  it('ร้อยละ: ภาษีคิดจากยอดหลังหักส่วนลดต่อบรรทัด', () => {
    const p = priceLines([{ quantity: '3', unitPrice: '100' }, { quantity: '1', unitPrice: '100' }], { kind: 'percent', value: '10' }, '7', false)
    expect(p.discount).toBe(u('40'))
    expect(p.discounts).toEqual([u('30'), u('10')])
    expect(p.total).toEqual({ net: u('360'), vat: u('25.2'), gross: u('385.2') })
  })
  it('ส่วนลดเกินยอดรวม', () => {
    expect(allocateDiscount([u('100')], { kind: 'amount', value: '100.01' })).toBeNull()
    expect(priceLines([{ quantity: '1', unitPrice: '100' }], { kind: 'amount', value: '101' }, '7', false).exceeds).toBe(true)
  })
})
