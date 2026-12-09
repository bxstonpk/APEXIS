import type { Metadata } from 'next'
import { texts } from '@/config'
import { SupplierDepositListPage } from '@/features/purchasing/depositPages'
import type { SearchParams } from '@/lib/url'

export const metadata: Metadata = { title: texts.purchasing.deposits.pageTitle }

type Props = { params: Promise<{ companyId: string }>; searchParams: Promise<SearchParams> }

export default async function Page({ params, searchParams }: Props) {
  const { companyId } = await params
  return <SupplierDepositListPage companyId={companyId} sp={await searchParams} />
}
