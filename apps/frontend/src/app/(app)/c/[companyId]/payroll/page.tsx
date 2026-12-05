import { redirectToFirstMenu } from '@/features/shell/appRoutes'

export default async function PayrollIndexPage({ params }: { params: Promise<{ companyId: string }> }) {
  return redirectToFirstMenu((await params).companyId, 'payroll')
}
