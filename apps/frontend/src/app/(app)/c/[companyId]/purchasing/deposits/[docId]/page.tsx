import type { Metadata } from 'next'
import { texts } from '@/config'
import { SupplierDepositViewPage } from '@/features/purchasing/depositPages'
import type { SearchParams } from '@/lib/url'

export const metadata: Metadata = { title: texts.purchasing.deposits.pageTitle }

type Props = { params: Promise<{ companyId: string; docId: string }>; searchParams: Promise<SearchParams> }

export default async function Page({ params, searchParams }: Props) {
  const { companyId, docId } = await params
  return <SupplierDepositViewPage companyId={companyId} docId={docId} sp={await searchParams} />
}
