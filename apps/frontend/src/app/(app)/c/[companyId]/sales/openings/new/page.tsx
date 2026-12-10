import type { Metadata } from 'next'
import { texts } from '@/config'
import { OpeningNewPage } from '@/features/sales/openingPages'

export const metadata: Metadata = { title: texts.sales.openings.newTitle }

type Props = { params: Promise<{ companyId: string }> }

export default async function Page({ params }: Props) {
  const { companyId } = await params
  return <OpeningNewPage companyId={companyId} />
}
