import type { Metadata } from 'next'
import { texts } from '@/config'
import { SupplierDepositNewPage } from '@/features/purchasing/depositPages'
import { param, type SearchParams } from '@/lib/url'

export const metadata: Metadata = { title: texts.purchasing.deposits.newTitle }

type Props = { params: Promise<{ companyId: string }>; searchParams: Promise<SearchParams> }

export default async function Page({ params, searchParams }: Props) {
  const { companyId } = await params
  const sp = await searchParams
  return <SupplierDepositNewPage companyId={companyId} orderId={param(sp, 'order_id')} kind={param(sp, 'kind')} />
}
