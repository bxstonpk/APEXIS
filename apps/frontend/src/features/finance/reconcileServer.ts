import { backendGet } from '@/lib/server/backend'
import { reconApi } from './reconcile'
import type { CashAccount } from './types'

/** บัญชีธนาคารที่ใช้งานอยู่ (ตัวเลือกบัญชีของหน้ากระทบยอด / นำเข้า) */
export async function loadBankAccounts(companyId: string): Promise<CashAccount[]> {
  const res = await backendGet<CashAccount[]>(reconApi.cashAccounts(companyId), new URLSearchParams({ type: 'bank', status: 'active', sort: 'code', page_size: '100' }))
  return res.data
}

export const bankOptions = (accounts: readonly CashAccount[]) =>
  accounts.map((a) => ({ value: a.id, label: [a.code, a.name, `${a.bank_name} ${a.account_no}`].join(' · ') }))
