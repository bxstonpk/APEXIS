import type { Metadata } from 'next'
import { texts } from '@/config'
import { OpeningImportPage } from '@/features/sales/openingPages'

export const metadata: Metadata = { title: texts.sales.openings.importTitle }

type Props = { params: Promise<{ companyId: string }> }

export default async function Page({ params }: Props) {
  const { companyId } = await params
  return <OpeningImportPage companyId={companyId} />
}
