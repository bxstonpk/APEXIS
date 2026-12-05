import type { Metadata } from 'next'
import { Alert } from '@/components'
import { texts } from '@/config'
import { FormPage } from '@/features/organization/pages'
import { PayrollSettingsForm } from '@/features/payroll/Forms'
import { payrollApi, payrollPerms, type PayrollSettings } from '@/features/payroll/types'
import { errorMessage } from '@/lib/http'
import { can } from '@/lib/permissions'
import { backendGet } from '@/lib/server/backend'
import { getCompanyContext } from '@/lib/server/company'

export const metadata: Metadata = { title: texts.payroll.settings.pageTitle }

/** ค่าตั้งเงินเดือน — backend คืนรหัส / ชื่อบัญชีมาในคำขอเดียว */
export default async function Page({ params }: { params: Promise<{ companyId: string }> }) {
  const { companyId } = await params
  const ctx = await getCompanyContext(companyId)
  if (!ctx) return null
  const res = await backendGet<PayrollSettings>(payrollApi.settings(companyId)).then(
    (r) => r.data,
    (err: unknown) => ({ error: errorMessage(err) }),
  )
  if ('error' in res) return <Alert tone="error">{res.error}</Alert>
  return (
    <FormPage title={texts.payroll.settings.heading}>
      <PayrollSettingsForm apiPath={payrollApi.settings(companyId)} accountsApi={payrollApi.accounts(companyId)}
        canManage={can(ctx.permissions, payrollPerms.settingsManage)} initial={res} />
    </FormPage>
  )
}
