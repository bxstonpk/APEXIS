'use client'

import { History, X } from 'lucide-react'
import { usePathname } from 'next/navigation'
import { useEffect, useId, useRef, useState } from 'react'
import { Alert, Button } from '@/components'
import { texts } from '@/config'
import { errorMessage, apiRequest } from '@/lib/http'
import { AuditEventList } from './AuditEventList'
import { entityIdFromPath, type AuditEvent } from './types'

const t = texts.audit
const PAGE_SIZE = 30

/**
 * ปุ่ม "ประวัติ" ในแถบแอป — แสดงเฉพาะหน้ารายละเอียดของรายการ (URL มี id) และผู้ใช้มีสิทธิ์ audit.log:read
 * กดแล้วเปิดหน้าต่างด้านขวา (<dialog>) โหลดประวัติของรายการนั้น ล่าสุดก่อน
 */
export function HistoryButton({ companyId }: { companyId: string }) {
  const pathname = usePathname()
  const entityId = entityIdFromPath(pathname)
  const dialog = useRef<HTMLDialogElement>(null)
  const trigger = useRef<HTMLButtonElement>(null)
  const abort = useRef<AbortController | null>(null)
  const titleId = useId()
  const [open, setOpen] = useState(false)
  const [events, setEvents] = useState<AuditEvent[]>([])
  const [page, setPage] = useState(1)
  const [more, setMore] = useState(false)
  const [loading, setLoading] = useState(false)
  const [error, setError] = useState<string | null>(null)

  // เปลี่ยนหน้า = ปิดหน้าต่าง (ประวัติเป็นของรายการเดิม)
  useEffect(() => {
    abort.current?.abort()
    if (dialog.current?.open) dialog.current.close?.()
    setOpen(false)
  }, [pathname])

  if (!entityId) return null

  async function load(p: number) {
    abort.current?.abort()
    const ctrl = new AbortController()
    abort.current = ctrl
    setLoading(true)
    setError(null)
    try {
      const q = new URLSearchParams({ entity_id: entityId!, page: String(p), page_size: String(PAGE_SIZE) })
      const rows = await apiRequest<AuditEvent[]>(`/companies/${companyId}/audit-events?${q}`, { signal: ctrl.signal })
      setEvents((prev) => (p === 1 ? rows : [...prev, ...rows]))
      setPage(p)
      setMore(rows.length === PAGE_SIZE)
    } catch (err) {
      if (err instanceof DOMException && err.name === 'AbortError') return
      setError(errorMessage(err))
    } finally {
      if (abort.current === ctrl) setLoading(false)
    }
  }

  function show() {
    setOpen(true)
    setEvents([])
    dialog.current?.showModal?.()
    void load(1)
  }

  function close() {
    abort.current?.abort()
    setLoading(false)
    setOpen(false)
    if (dialog.current?.open) dialog.current.close?.()
    trigger.current?.focus()
  }

  return (
    <>
      <button
        ref={trigger}
        type="button"
        onClick={show}
        aria-haspopup="dialog"
        aria-expanded={open}
        title={t.history}
        aria-label={t.history}
        className="inline-flex h-8 shrink-0 cursor-pointer items-center gap-1.5 rounded-md px-2 text-[13px] text-white/70 outline-none hover:bg-nav-hover hover:text-white focus-visible:ring-2 focus-visible:ring-white/40"
      >
        <History aria-hidden className="size-4" />
        <span aria-hidden className="hidden sm:inline">
          {t.history}
        </span>
      </button>
      <dialog
        ref={dialog}
        aria-labelledby={titleId}
        onCancel={(e) => {
          e.preventDefault()
          close()
        }}
        onClick={(e) => e.target === dialog.current && close()}
        className="my-0 mr-0 ml-auto h-dvh max-h-none w-[min(30rem,100vw)] max-w-none border-l border-line bg-surface p-0 text-ink shadow-pop backdrop:bg-ink/40 motion-safe:open:animate-[drawer-in_200ms_ease-out]"
      >
        {open && (
          <div className="flex h-full flex-col">
            <div className="flex items-center justify-between gap-3 border-b border-line px-4 py-3">
              <h2 id={titleId} className="flex items-center gap-2 text-[15px] font-semibold">
                <History aria-hidden className="size-4 text-ink-muted" />
                {t.history}
              </h2>
              <button
                type="button"
                aria-label={t.close}
                onClick={close}
                className="inline-flex size-9 cursor-pointer items-center justify-center rounded-md text-ink-muted hover:bg-neutral-soft hover:text-ink"
              >
                <X aria-hidden className="size-4" />
              </button>
            </div>
            <div className="flex-1 overflow-y-auto" aria-busy={loading}>
              {error && (
                <div className="p-4">
                  <Alert tone="error">{error}</Alert>
                </div>
              )}
              {events.length > 0 && <AuditEventList events={events} />}
              {loading ? (
                <p className="px-4 py-6 text-center text-sm text-ink-muted">{t.loading}</p>
              ) : (
                !error && events.length === 0 && <p className="px-4 py-10 text-center text-sm text-ink-muted">{t.empty}</p>
              )}
              {more && !loading && (
                <div className="flex justify-center p-4">
                  <Button variant="secondary" size="sm" onClick={() => void load(page + 1)}>
                    {t.more}
                  </Button>
                </div>
              )}
            </div>
          </div>
        )}
      </dialog>
    </>
  )
}
