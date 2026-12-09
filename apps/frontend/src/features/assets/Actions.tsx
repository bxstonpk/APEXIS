'use client'

import { useRouter } from 'next/navigation'
import { useState } from 'react'
import { Alert, Button } from '@/components'
import { format, texts } from '@/config'
import { formatAmount } from '@/features/accounting/money'
import { apiRequest, errorMessage } from '@/lib/http'
import { showToast } from '@/lib/toast'
import { DisposeForm, TransferForm } from './Forms'
import { periodText, type Ref } from './types'

/** POST {apiPath}/{path} หลังยืนยัน — ปุ่มอันตรายอยู่ซ้าย, ปุ่มอื่นอยู่ขวา */
export type ConfirmAction = { path: string; label: string; confirm: string; danger?: boolean; primary?: boolean }

function useConfirmAction(apiPath: string, docNo: string) {
  const router = useRouter()
  const [busy, setBusy] = useState<string | null>(null)
  const [error, setError] = useState<string | null>(null)
  async function run(a: ConfirmAction) {
    if (!window.confirm(format(a.confirm, { no: docNo }))) return
    setBusy(a.label)
    setError(null)
    try {
      await apiRequest(`${apiPath}/${a.path}`, { method: 'POST', body: {} })
      showToast(texts.common.toast.saved)
      router.refresh()
    } catch (err) {
      setError(errorMessage(err))
    } finally {
      setBusy(null)
    }
  }
  return { busy, error, run }
}

const bar = 'flex flex-wrap items-center gap-2 rounded-(--radius-panel) border border-line bg-surface px-4 py-3 shadow-card'

/** แถบการกระทำของรายการค่าเสื่อม (ยกเลิก) */
export function ConfirmActions({ apiPath, docNo, actions }: { apiPath: string; docNo: string; actions: ConfirmAction[] }) {
  const { busy, error, run } = useConfirmAction(apiPath, docNo)
  if (!actions.length) return null
  const button = (a: ConfirmAction) => (
    <Button key={a.label} variant={a.danger ? 'danger' : a.primary ? 'primary' : 'secondary'} loading={busy === a.label}
      loadingText={texts.assets.working} disabled={busy !== null} onClick={() => void run(a)}>
      {a.label}
    </Button>
  )
  return (
    <div className="flex flex-col gap-3">
      {error && <Alert tone="error">{error}</Alert>}
      <div className={bar}>
        {actions.filter((a) => a.danger).map(button)}
        <div className="ml-auto flex flex-wrap gap-2">{actions.filter((a) => !a.danger).map(button)}</div>
      </div>
    </div>
  )
}

/**
 * การกระทำของทรัพย์สิน:
 * ใช้งาน — [ยกเลิกการขึ้นทะเบียน (ยังไม่มีค่าเสื่อม)] ... [โอนย้าย] [จำหน่าย]
 * จำหน่ายแล้ว — [ยกเลิกการจำหน่าย]
 */
export function AssetActions({ apiPath, departmentsApi, asset, canManage, canDispose }: {
  apiPath: string
  departmentsApi: string
  asset: { asset_no: string; status: string; has_depreciation: boolean; department: Ref | null; location: string }
  canManage: boolean
  canDispose: boolean
}) {
  const t = texts.assets.assets
  const router = useRouter()
  const [open, setOpen] = useState<'transfer' | 'dispose' | null>(null)
  const { busy, error, run } = useConfirmAction(apiPath, asset.asset_no)
  const active = asset.status === 'active'
  const confirms: ConfirmAction[] = []
  if (active && canManage && !asset.has_depreciation) confirms.push({ path: 'cancel', label: t.actions.cancel, confirm: t.confirm.cancel, danger: true })
  if (asset.status === 'disposed' && canDispose) {
    confirms.push({ path: 'cancel-disposal', label: t.actions.cancelDisposal, confirm: t.confirm.cancelDisposal, danger: true })
  }
  const canTransfer = active && canManage
  const canDisposeNow = active && canDispose
  if (!confirms.length && !canTransfer && !canDisposeNow) return null
  const done = () => {
    setOpen(null)
    router.refresh()
  }
  const disabled = busy !== null || open !== null
  return (
    <div className="flex flex-col gap-3">
      {error && <Alert tone="error">{error}</Alert>}
      <div className={bar}>
        {confirms.map((a) => (
          <Button key={a.path} variant="danger" loading={busy === a.label} loadingText={texts.assets.working} disabled={disabled} onClick={() => void run(a)}>
            {a.label}
          </Button>
        ))}
        <div className="ml-auto flex flex-wrap gap-2">
          {canTransfer && (
            <Button variant="secondary" disabled={disabled} aria-expanded={open === 'transfer'} onClick={() => setOpen('transfer')}>
              {t.actions.transfer}
            </Button>
          )}
          {canDisposeNow && (
            <Button disabled={disabled} aria-expanded={open === 'dispose'} onClick={() => setOpen('dispose')}>
              {t.actions.dispose}
            </Button>
          )}
        </div>
      </div>
      {open === 'transfer' && (
        <TransferForm apiPath={apiPath} departmentsApi={departmentsApi} current={asset} onClose={() => setOpen(null)} onDone={done} />
      )}
      {open === 'dispose' && <DisposeForm apiPath={apiPath} assetNo={asset.asset_no} onClose={() => setOpen(null)} onDone={done} />}
    </div>
  )
}

/** ลงบัญชีค่าเสื่อมของงวดที่แสดงตัวอย่าง — สำเร็จแล้วไปหน้ารายการค่าเสื่อมที่สร้าง */
export function PostRunButton({ apiPath, runsPath, year, month, total }: { apiPath: string; runsPath: string; year: number; month: number; total: string }) {
  const t = texts.assets.runs
  const router = useRouter()
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState<string | null>(null)

  async function post() {
    if (!window.confirm(format(t.confirm.post, { period: periodText(year, month), amount: formatAmount(total) }))) return
    setBusy(true)
    setError(null)
    try {
      const res = await apiRequest<{ data: { id: string } }>(apiPath, { method: 'POST', body: { year, month } })
      showToast(texts.common.toast.created)
      router.push(`${runsPath}/${res.data.id}`)
      router.refresh()
    } catch (err) {
      setError(errorMessage(err))
      setBusy(false)
    }
  }

  return (
    <div className="flex flex-col gap-3">
      {error && <Alert tone="error">{error}</Alert>}
      <div className={bar}>
        <div className="ml-auto">
          <Button loading={busy} loadingText={texts.assets.working} onClick={() => void post()}>
            {t.post}
          </Button>
        </div>
      </div>
    </div>
  )
}
