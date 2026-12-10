import type { Metadata } from 'next'
import { texts } from '@/config'
import { OpeningImportPage } from '@/features/purchasing/openingPages'

export const metadata: Metadata = { title: texts.purchasing.openings.importTitle }

type Props = { params: Promise<{ companyId: string }> }

export default async function Page({ params }: Props) {
  const { companyId } = await params
  return <OpeningImportPage companyId={companyId} />
}
