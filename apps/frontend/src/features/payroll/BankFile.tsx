'use client'

import { Download } from 'lucide-react'
import { Button } from '@/components'
import { texts } from '@/config'
import { downloadCsv } from '@/features/accounting/csv'
import { plainAmount } from '@/features/accounting/money'
import { bankRows, type PayrollSlip } from './types'

/** ไฟล์โอนเงินเดือน (CSV) — 1 แถวต่อพนักงานที่สุทธิ > 0 */
export function BankFileButton({ slips, filename }: { slips: PayrollSlip[]; filename: string }) {
  const c = texts.payroll.runs.bankCsv
  const rows = bankRows(slips)
  return (
    <Button variant="secondary" disabled={rows.length === 0}
      onClick={() =>
        downloadCsv(filename, [
          [c.code, c.name, c.bank, c.accountNo, c.accountName, c.amount],
          ...rows.map((r) => [r.code, r.name, r.bank, r.accountNo, r.accountName, plainAmount(r.amount)]),
        ])
      }>
      <Download aria-hidden />
      {texts.payroll.runs.actions.bankFile}
    </Button>
  )
}
