import type { Metadata } from 'next'
import { Alert } from '@/components'
import { texts } from '@/config'
import { SettingsForm } from '@/features/assets/Forms'
import { faApi, faPerms, type Settings } from '@/features/assets/types'
import { FormPage } from '@/features/organization/pages'
import { errorMessage } from '@/lib/http'
import { can } from '@/lib/permissions'
import { backendGet } from '@/lib/server/backend'
import { getCompanyContext } from '@/lib/server/company'

export const metadata: Metadata = { title: texts.assets.settings.pageTitle }

export default async function Page({ params }: { params: Promise<{ companyId: string }> }) {
  const { companyId } = await params
  const ctx = await getCompanyContext(companyId)
  if (!ctx) return null
  const t = texts.assets.settings
  const res = await backendGet<Settings>(faApi.settings(companyId)).then(
    (r) => ({ settings: r.data }),
    (err: unknown) => ({ error: errorMessage(err) }),
  )
  return (
    <FormPage title={t.heading}>
      {'error' in res ? (
        <Alert tone="error">{res.error}</Alert>
      ) : (
        <SettingsForm apiPath={faApi.settings(companyId)} journalsApi={faApi.journals(companyId)} accountsApi={faApi.accounts(companyId)}
          canManage={can(ctx.permissions, faPerms.settingsManage)} settings={res.settings} />
      )}
    </FormPage>
  )
}
