import type { Metadata } from 'next'
import { Alert, PageHeader } from '@/components'
import { texts } from '@/config'
import { IncomeTypesEditor } from '@/features/payroll/Forms'
import { payrollApi, payrollPerms, type IncomeType } from '@/features/payroll/types'
import { errorMessage } from '@/lib/http'
import { can } from '@/lib/permissions'
import { backendGet } from '@/lib/server/backend'
import { getCompanyContext } from '@/lib/server/company'

export const metadata: Metadata = { title: texts.payroll.incomeTypes.pageTitle }

export default async function Page({ params }: { params: Promise<{ companyId: string }> }) {
  const { companyId } = await params
  const ctx = await getCompanyContext(companyId)
  if (!ctx) return null
  const res = await backendGet<IncomeType[]>(payrollApi.incomeTypes(companyId)).then(
    (r) => r.data,
    (err: unknown) => ({ error: errorMessage(err) }),
  )
  return (
    <div className="flex flex-col gap-5">
      <PageHeader title={texts.payroll.incomeTypes.heading} />
      {'error' in res ? (
        <Alert tone="error">{res.error}</Alert>
      ) : (
        <IncomeTypesEditor apiPath={payrollApi.incomeTypes(companyId)} accountsApi={payrollApi.accounts(companyId)}
          canManage={can(ctx.permissions, payrollPerms.settingsManage)} initial={res} />
      )}
    </div>
  )
}
