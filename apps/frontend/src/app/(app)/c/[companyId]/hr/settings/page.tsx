import type { Metadata } from 'next'
import { Alert } from '@/components'
import { texts } from '@/config'
import { HrSettingsForm, type HrSettingsRefs } from '@/features/hr/Forms'
import { hrApi, hrPerms } from '@/features/hr/types'
import { FormPage } from '@/features/organization/pages'
import { errorMessage } from '@/lib/http'
import { can } from '@/lib/permissions'
import { backendGet } from '@/lib/server/backend'
import { getCompanyContext } from '@/lib/server/company'

export const metadata: Metadata = { title: texts.hr.settings.pageTitle }

/** ค่าตั้งการลงบัญชีค่าแรง — backend คืนรหัส / ชื่อของสมุดและบัญชีมาในคำขอเดียว */
export default async function Page({ params }: { params: Promise<{ companyId: string }> }) {
  const { companyId } = await params
  const ctx = await getCompanyContext(companyId)
  if (!ctx) return null
  const res = await backendGet<HrSettingsRefs>(hrApi.settings(companyId)).then(
    (r) => r.data,
    (err: unknown) => ({ error: errorMessage(err) }),
  )
  if ('error' in res) return <Alert tone="error">{res.error}</Alert>
  return (
    <FormPage title={texts.hr.settings.heading}>
      <HrSettingsForm apiPath={hrApi.settings(companyId)} journalsApi={hrApi.journals(companyId)} accountsApi={hrApi.accounts(companyId)}
        canManage={can(ctx.permissions, hrPerms.settingsManage)} refs={res} />
    </FormPage>
  )
}
