import { ChevronLeft, ChevronRight, FileCheck2, Flag } from 'lucide-react'
import type { Metadata } from 'next'
import Form from 'next/form'
import { Alert, Button, ButtonLink, SelectField, TextField } from '@/components'
import { texts } from '@/config'
import { ReconWorkspace } from '@/features/finance/ReconWorkspace'
import { reconApi, reconPage, reconPerms, shiftMonth, workspaceHref, type PostDefaults, type Workspace } from '@/features/finance/reconcile'
import { financeApi, type FinanceSettings } from '@/features/finance/types'
import { bankOptions, loadBankAccounts } from '@/features/finance/reconcileServer'
import { isMonth, monthLabel } from '@/features/finance/tax'
import { FormPage } from '@/features/organization/pages'
import { MessagePanel } from '@/features/shell'
import { errorMessage } from '@/lib/http'
import { can } from '@/lib/permissions'
import { backendGet } from '@/lib/server/backend'
import { getCompanyContext } from '@/lib/server/company'
import { loadRef } from '@/lib/server/list'
import { param, type SearchParams } from '@/lib/url'

export const metadata: Metadata = { title: texts.finance.reconcile.pageTitle }

/** บัญชีเริ่มต้นของการบันทึกบัญชีจากรายการธนาคาร — อ่านค่าตั้งไม่ได้ (ไม่มีสิทธิ์) = ไม่มีค่าเริ่มต้น */
async function loadPostDefaults(companyId: string): Promise<PostDefaults | undefined> {
  const s = await backendGet<FinanceSettings>(financeApi.settings(companyId)).then(
    (r) => r.data,
    () => null,
  )
  if (!s) return undefined
  const accounts = financeApi.accounts(companyId)
  const [fee, interest, whtReceived] = await Promise.all([
    loadRef(accounts, s.bank_fee_account_id ?? ''),
    loadRef(accounts, s.interest_income_account_id ?? ''),
    loadRef(accounts, s.wht_received_account_id ?? ''),
  ])
  return { fee, interest, whtReceived }
}

type Props = { params: Promise<{ companyId: string }>; searchParams: Promise<SearchParams> }

/** หน้ากระทบยอดของบัญชีธนาคาร (?cash_account_id=&period=YYYY-MM — ไม่ระบุเดือน = เดือนถัดจากเดือนที่ปิดล่าสุด) */
export default async function Page({ params, searchParams }: Props) {
  const { companyId } = await params
  const sp = await searchParams
  const ctx = await getCompanyContext(companyId)
  if (!ctx) return null
  const t = texts.finance.reconcile
  const base = reconPage(companyId)
  const crumb = { app: texts.apps.finance.name, label: t.history, href: base }
  const accounts = await loadBankAccounts(companyId)
  if (accounts.length === 0) return <MessagePanel title={t.noBankAccounts} />
  const account = accounts.find((a) => a.id === param(sp, 'cash_account_id'))?.id ?? accounts[0]!.id
  const rawPeriod = param(sp, 'period')
  const query = new URLSearchParams({ cash_account_id: account })
  if (isMonth(rawPeriod)) query.set('period', rawPeriod)
  const canManage = can(ctx.permissions, reconPerms.manage)
  const [res, postDefaults] = await Promise.all([
    backendGet<Workspace>(reconApi.workspace(companyId), query).then(
      (r) => ({ data: r.data }),
      (err: unknown) => ({ error: errorMessage(err) }),
    ),
    canManage ? loadPostDefaults(companyId) : undefined,
  ])
  const period = 'data' in res ? res.data.period : isMonth(rawPeriod) ? rawPeriod : ''

  return (
    <FormPage crumb={crumb} title={t.heading} description={period ? monthLabel(period) : undefined} wide>
      <div className="flex flex-col gap-5">
        <div className="flex flex-wrap items-end justify-between gap-3 print:hidden">
          <Form action="" className="flex flex-wrap items-end gap-2">
            <SelectField name="cash_account_id" label={t.account} defaultValue={account} options={bankOptions(accounts)} />
            <TextField name="period" type="month" label={t.period} defaultValue={period} className="w-44" />
            <Button type="submit" variant="secondary">
              {t.show}
            </Button>
          </Form>
          <div className="flex flex-wrap gap-2">
            <ButtonLink href={`${base}/opening?${new URLSearchParams({ cash_account_id: account })}`} variant="secondary">
              <Flag aria-hidden />
              {t.opening.action}
            </ButtonLink>
            {period && (
              <>
                <ButtonLink href={workspaceHref(companyId, account, shiftMonth(period, -1))} variant="secondary" aria-label={t.actions.prev}>
                  <ChevronLeft aria-hidden />
                </ButtonLink>
                <ButtonLink href={workspaceHref(companyId, account, shiftMonth(period, 1))} variant="secondary" aria-label={t.actions.next}>
                  <ChevronRight aria-hidden />
                </ButtonLink>
              </>
            )}
            {'data' in res && res.data.latest && (
              <ButtonLink href={`${base}/${res.data.latest.id}`} variant="secondary">
                <FileCheck2 aria-hidden />
                {t.actions.latest} · {monthLabel(res.data.latest.period)}
              </ButtonLink>
            )}
          </div>
        </div>
        {'error' in res ? (
          <Alert tone="error">{res.error}</Alert>
        ) : (
          <ReconWorkspace companyId={companyId} data={res.data} canManage={canManage} docBase={base} postDefaults={postDefaults}
            importHref={`${base}/import?${new URLSearchParams({ cash_account_id: account })}`} />
        )}
      </div>
    </FormPage>
  )
}
