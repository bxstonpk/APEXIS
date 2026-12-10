import type { Metadata } from 'next'
import Form from 'next/form'
import { Alert, Button, SelectField } from '@/components'
import { texts } from '@/config'
import { BankOpeningForm } from '@/features/finance/BankOpening'
import { reconApi, reconPage, reconPerms, type BankOpening } from '@/features/finance/reconcile'
import { bankOptions, loadBankAccounts } from '@/features/finance/reconcileServer'
import { FormPage } from '@/features/organization/pages'
import { MessagePanel } from '@/features/shell'
import { today } from '@/lib/format'
import { errorMessage } from '@/lib/http'
import { can } from '@/lib/permissions'
import { backendGet } from '@/lib/server/backend'
import { getCompanyContext } from '@/lib/server/company'
import { param, type SearchParams } from '@/lib/url'

export const metadata: Metadata = { title: texts.finance.reconcile.opening.title }

type Props = { params: Promise<{ companyId: string }>; searchParams: Promise<SearchParams> }

/** ยอดยกมาสำหรับกระทบยอดของบัญชีธนาคาร (?cash_account_id=) */
export default async function Page({ params, searchParams }: Props) {
  const { companyId } = await params
  const sp = await searchParams
  const ctx = await getCompanyContext(companyId)
  if (!ctx) return null
  const t = texts.finance.reconcile
  const base = reconPage(companyId)
  const accounts = await loadBankAccounts(companyId)
  if (accounts.length === 0) return <MessagePanel title={t.noBankAccounts} />
  const account = accounts.find((a) => a.id === param(sp, 'cash_account_id'))?.id ?? accounts[0]!.id
  const api = reconApi.openings(companyId, account)
  const res = await backendGet<BankOpening | null>(api).then(
    (r) => ({ data: r.data }),
    (err: unknown) => ({ error: errorMessage(err) }),
  )
  return (
    <FormPage crumb={{ app: texts.apps.finance.name, label: t.history, href: base }} title={t.opening.title}>
      <div className="flex flex-col gap-5">
        <Form action="" className="flex flex-wrap items-end gap-2">
          <SelectField name="cash_account_id" label={t.account} defaultValue={account} options={bankOptions(accounts)} />
          <Button type="submit" variant="secondary">
            {t.show}
          </Button>
        </Form>
        {'error' in res ? (
          <Alert tone="error">{res.error}</Alert>
        ) : (
          <BankOpeningForm key={`${account}:${res.data?.id ?? ''}`} api={api} opening={res.data} canManage={can(ctx.permissions, reconPerms.manage)} today={today()} />
        )}
      </div>
    </FormPage>
  )
}
