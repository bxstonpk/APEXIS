import { describe, expect, it } from 'vitest'
import { parseDate, parseOpeningCsv } from './csv'

describe('parseDate', () => {
  it('YYYY-MM-DD / D/M/YYYY (พ.ศ. แปลงเป็น ค.ศ.) / วันที่ไม่มีจริง', () => {
    expect(parseDate('2025-11-30')).toBe('2025-11-30')
    expect(parseDate('5/1/2026')).toBe('2026-01-05')
    expect(parseDate('30/11/2568')).toBe('2025-11-30')
    expect(parseDate('31/02/2026')).toBeNull()
    expect(parseDate('2026/01/05')).toBeNull()
  })
})

describe('parseOpeningCsv', () => {
  it('ข้ามหัวตาราง, อ่านยอด / ภาษี (ว่าง = 0), เก็บเลขแถวที่ผิด', () => {
    const text = '﻿รหัส,เลขที่,ครบกำหนด,ยอดค้าง,ภาษี,รายละเอียด\r\n' +
      'C001,INV-1,30/11/2568,"5,350.00",350,ค่าบริการ\r\n' +
      'C002,INV-2,2026-01-15,1000,,\r\n' +
      ',INV-3,2026-01-15,1000,,\r\n' +
      'C004,INV-4,2026-01-15,100,100,\r\n' +
      'C005,INV-5,xx,100,,\r\n'
    const r = parseOpeningCsv(text)
    expect(r.rows).toEqual([
      { line: 2, code: 'C001', reference: 'INV-1', dueDate: '2025-11-30', amount: '5350', undueVat: '350', description: 'ค่าบริการ' },
      { line: 3, code: 'C002', reference: 'INV-2', dueDate: '2026-01-15', amount: '1000', undueVat: '0', description: '' },
    ])
    expect(r.invalid).toEqual([4, 5, 6])
  })

  it('คั่นด้วย ; ได้ และไม่มีหัวตาราง', () => {
    expect(parseOpeningCsv('S1;A;2026-02-01;250.5;;').rows).toEqual([
      { line: 1, code: 'S1', reference: 'A', dueDate: '2026-02-01', amount: '250.5', undueVat: '0', description: '' },
    ])
  })
})
