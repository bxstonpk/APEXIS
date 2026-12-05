'use client'

import { Check, Search, X } from 'lucide-react'
import { useEffect, useId, useRef, useState, type KeyboardEvent } from 'react'
import { apiRequest } from '@/lib/http'
import { cx } from '@/lib/cx'
import { errorClass, FieldLabel, fieldFrameClass, inputTextClass } from '../TextField/TextField'

export type RefOption = { id: string; code: string; name: string }

export type ReferenceSelectProps = {
  label: string
  /** API ที่ค้นหา (ต่อจาก /api/v1) เช่น /companies/{id}/departments — ส่ง ?q=&page=&page_size= ให้เอง */
  source?: string
  /** รายการที่โหลดมาแล้วในหน้า (เช่น พนักงานในงวด) — ค้นหาในเครื่องแทนการเรียก API */
  items?: readonly RefOption[]
  /** query เพิ่มเติม เช่น { status: 'active' } */
  params?: Record<string, string>
  /** ค่าเริ่มต้น (ไม่ควบคุม) หรือค่าปัจจุบัน (ควบคุม — ใช้คู่กับ onChange) */
  defaultValue?: RefOption | null
  value?: RefOption | null
  onChange?: (value: RefOption | null) => void
  /** มีค่า = ส่งค่า id ในฟอร์ม (เช่น ตัวกรองใน URL ?branch_id=) */
  name?: string
  /** ไม่แสดง id นี้ในตัวเลือก (เช่น เลือกหน่วยแม่ห้ามเลือกตัวเอง) */
  excludeId?: string
  disabled?: boolean
  error?: string
  hideLabel?: boolean
  required?: boolean
  className?: string
  /** ข้อความจาก config (texts.reference) */
  texts: { placeholder: string; searching: string; noResults: string; clear: string; search: string; loadMore: string; cancel: string; pick: string }
}

const PAGE_SIZE = 20
const DEBOUNCE_MS = 250

export function refLabel(r: RefOption): string {
  return r.code ? `${r.code} · ${r.name}` : r.name
}

/**
 * ช่องเลือกข้อมูลอ้างอิง: กดแล้วเปิดหน้าต่าง (modal, <dialog>) ค้นหาจาก API — ไม่ถูกตัดโดยกล่อง / ตารางที่ overflow
 * ค้นหาใน DB ด้วย ?q= ทีละ PAGE_SIZE รายการ + "แสดงเพิ่ม" (?page=) จึงใช้กับข้อมูลจำนวนมากได้
 * คีย์บอร์ด: Enter / Space / ↓ ที่ช่อง = เปิด; ในหน้าต่าง ↑ ↓ เลือก, Enter ยืนยัน, Esc ปิด (โฟกัสกลับที่ช่อง)
 */
export function ReferenceSelect({
  label,
  source,
  items,
  params,
  defaultValue = null,
  value,
  onChange,
  name,
  excludeId,
  disabled,
  error,
  hideLabel,
  required,
  className,
  texts,
}: ReferenceSelectProps) {
  const id = useId()
  const [internal, setInternal] = useState<RefOption | null>(defaultValue)
  const selected = value !== undefined ? value : internal
  const [open, setOpen] = useState(false)
  const [query, setQuery] = useState('')
  const [options, setOptions] = useState<RefOption[]>([])
  const [page, setPage] = useState(1)
  const [more, setMore] = useState(false)
  const [loading, setLoading] = useState(false)
  const [active, setActive] = useState(0)
  const dialog = useRef<HTMLDialogElement>(null)
  const trigger = useRef<HTMLButtonElement>(null)
  const listRef = useRef<HTMLUListElement>(null)
  const abort = useRef<AbortController | null>(null)
  const timer = useRef<ReturnType<typeof setTimeout> | null>(null)
  const paramsKey = JSON.stringify(params ?? {})

  useEffect(
    () => () => {
      abort.current?.abort()
      if (timer.current) clearTimeout(timer.current)
    },
    [],
  )

  async function load(q: string, p: number) {
    if (items || !source) {
      const t = q.trim().toLowerCase()
      setOptions(items?.filter((r) => r.id !== excludeId && (!t || `${r.code} ${r.name}`.toLowerCase().includes(t))) ?? [])
      setMore(false)
      setActive(0)
      return
    }
    abort.current?.abort()
    const ctrl = new AbortController()
    abort.current = ctrl
    setLoading(true)
    const qs = new URLSearchParams({ ...(JSON.parse(paramsKey) as Record<string, string>), page: String(p), page_size: String(PAGE_SIZE) })
    if (q.trim()) qs.set('q', q.trim())
    try {
      const rows = await apiRequest<RefOption[]>(`${source}?${qs}`, { signal: ctrl.signal })
      const picked = rows.filter((r) => r.id !== excludeId).map((r) => ({ id: r.id, code: r.code, name: r.name }))
      setOptions((prev) => (p === 1 ? picked : [...prev, ...picked]))
      setMore(rows.length === PAGE_SIZE)
      setPage(p)
      if (p === 1) setActive(0)
    } catch (err) {
      if (err instanceof DOMException && err.name === 'AbortError') return
      if (p === 1) setOptions([])
      setMore(false)
    } finally {
      if (abort.current === ctrl) setLoading(false)
    }
  }

  function search(q: string) {
    setQuery(q)
    if (timer.current) clearTimeout(timer.current)
    timer.current = setTimeout(() => void load(q, 1), items ? 0 : DEBOUNCE_MS)
  }

  function openPicker() {
    if (disabled) return
    setOpen(true)
    setQuery('')
    setOptions([])
    setMore(false)
    dialog.current?.showModal?.()
    void load('', 1)
  }

  function close() {
    abort.current?.abort()
    setLoading(false)
    setOpen(false)
    if (dialog.current?.open) dialog.current.close?.()
    trigger.current?.focus()
  }

  function choose(r: RefOption | null) {
    if (value === undefined) setInternal(r)
    onChange?.(r)
    close()
  }

  // เลื่อนรายการที่เลือกด้วยคีย์บอร์ดให้อยู่ในกรอบ
  useEffect(() => {
    if (!open) return
    listRef.current?.querySelector<HTMLElement>(`[data-index="${active}"]`)?.scrollIntoView?.({ block: 'nearest' })
  }, [active, open])

  function onSearchKey(e: KeyboardEvent<HTMLInputElement>) {
    const n = options.length
    if (e.key === 'ArrowDown' || e.key === 'ArrowUp') {
      e.preventDefault()
      if (n) setActive((i) => (e.key === 'ArrowDown' ? (i + 1) % n : (i - 1 + n) % n))
    } else if (e.key === 'Enter') {
      e.preventDefault()
      const r = options[active]
      if (r) choose(r)
    }
  }

  function onTriggerKey(e: KeyboardEvent<HTMLButtonElement>) {
    if (e.key === 'ArrowDown') {
      e.preventDefault()
      openPicker()
    } else if ((e.key === 'Delete' || e.key === 'Backspace') && selected && !disabled) {
      e.preventDefault()
      choose(null)
    }
  }

  const describedBy = error ? `${id}-error` : undefined
  const listId = `${id}-list`
  const activeId = options[active] ? `${id}-opt-${active}` : undefined
  const clearLabel = texts.clear.replace('{label}', label)

  return (
    <div className={cx('flex flex-col gap-1.5', className)}>
      <FieldLabel htmlFor={id} label={label} required={required} hidden={hideLabel} />
      {name && <input type="hidden" name={name} value={selected?.id ?? ''} />}
      <div className={fieldFrameClass(error, disabled)}>
        <button
          ref={trigger}
          id={id}
          type="button"
          aria-haspopup="dialog"
          aria-expanded={open}
          aria-invalid={error ? true : undefined}
          aria-required={required || undefined}
          aria-describedby={describedBy}
          disabled={disabled}
          onClick={openPicker}
          onKeyDown={onTriggerKey}
          className={cx(
            inputTextClass,
            'flex h-full min-w-0 flex-1 cursor-pointer items-center gap-2 bg-transparent px-3 text-left outline-none disabled:cursor-not-allowed disabled:text-ink-muted',
          )}
        >
          <span className={cx('min-w-0 flex-1 truncate', !selected && 'text-ink-subtle')} title={selected ? refLabel(selected) : undefined}>
            {selected ? refLabel(selected) : texts.placeholder}
          </span>
          {!disabled && <Search aria-hidden className="size-4 shrink-0 text-ink-subtle" />}
        </button>
        {selected && !disabled && (
          <button
            type="button"
            aria-label={clearLabel}
            title={clearLabel}
            onClick={() => {
              if (value === undefined) setInternal(null)
              onChange?.(null)
            }}
            className="mr-1 inline-flex size-7 shrink-0 cursor-pointer items-center justify-center rounded-md text-ink-subtle hover:bg-neutral-soft hover:text-ink"
          >
            <X aria-hidden className="size-4" />
          </button>
        )}
      </div>
      {error && (
        <p id={`${id}-error`} className={errorClass}>
          {error}
        </p>
      )}
      <dialog
        ref={dialog}
        aria-labelledby={`${id}-title`}
        onCancel={(e) => {
          e.preventDefault()
          close()
        }}
        onClick={(e) => e.target === dialog.current && close()}
        className="m-auto w-[min(36rem,calc(100vw-2rem))] max-w-none rounded-(--radius-panel) border border-line bg-surface p-0 text-ink shadow-pop backdrop:bg-ink/40"
      >
        {open && (
          <div className="flex max-h-[min(36rem,calc(100dvh-4rem))] flex-col">
            <div className="flex items-center justify-between gap-3 border-b border-line px-4 py-3">
              <h2 id={`${id}-title`} className="text-[15px] font-semibold">{texts.pick.replace('{label}', label)}</h2>
              <button type="button" aria-label={texts.cancel} onClick={close}
                className="inline-flex size-9 cursor-pointer items-center justify-center rounded-md text-ink-muted hover:bg-neutral-soft hover:text-ink">
                <X aria-hidden className="size-4" />
              </button>
            </div>
            <div className="border-b border-line p-3">
              <div className={fieldFrameClass(undefined, false)}>
                <Search aria-hidden className="ml-3 size-4 shrink-0 text-ink-subtle" />
                <input
                  autoFocus
                  type="search"
                  role="combobox"
                  aria-label={texts.search}
                  aria-expanded
                  aria-controls={listId}
                  aria-autocomplete="list"
                  aria-activedescendant={activeId}
                  autoComplete="off"
                  placeholder={texts.search}
                  value={query}
                  onChange={(e) => search(e.target.value)}
                  onKeyDown={onSearchKey}
                  className={cx(inputTextClass, 'h-full min-w-0 flex-1 bg-transparent px-2 outline-none placeholder:text-ink-subtle')}
                />
              </div>
            </div>
            <ul ref={listRef} id={listId} role="listbox" aria-label={label} aria-busy={loading} className="min-h-24 flex-1 overflow-y-auto p-2">
              {loading && options.length === 0 ? (
                <li className="px-3 py-2 text-sm text-ink-muted" role="presentation">{texts.searching}</li>
              ) : options.length === 0 ? (
                <li className="px-3 py-2 text-sm text-ink-muted" role="presentation">{texts.noResults}</li>
              ) : (
                options.map((r, i) => {
                  const isSelected = selected?.id === r.id
                  return (
                    <li
                      key={r.id}
                      id={`${id}-opt-${i}`}
                      data-index={i}
                      role="option"
                      aria-selected={isSelected}
                      onClick={() => choose(r)}
                      onMouseMove={() => setActive(i)}
                      className={cx(
                        'flex min-h-11 cursor-pointer items-center gap-3 rounded-(--radius-control) px-3 py-2 text-sm',
                        i === active && 'bg-primary-soft',
                        isSelected && 'font-medium',
                      )}
                    >
                      {r.code && <span className="w-28 shrink-0 truncate font-mono text-[13px] text-ink-muted">{r.code}</span>}
                      <span className="min-w-0 flex-1 [overflow-wrap:anywhere]">{r.name}</span>
                      {isSelected && <Check aria-hidden className="size-4 shrink-0 text-primary" />}
                    </li>
                  )
                })
              )}
            </ul>
            <div className="flex items-center justify-between gap-2 border-t border-line px-4 py-3">
              {more ? (
                <button type="button" disabled={loading} onClick={() => void load(query, page + 1)}
                  className="cursor-pointer rounded-(--radius-control) px-3 py-2 text-sm font-medium text-primary hover:bg-primary-soft disabled:cursor-wait disabled:opacity-50">
                  {loading ? texts.searching : texts.loadMore}
                </button>
              ) : (
                <span />
              )}
              <button type="button" onClick={close}
                className="h-10 cursor-pointer rounded-(--radius-control) border border-line-strong bg-surface px-4 text-sm font-medium hover:bg-subtle">
                {texts.cancel}
              </button>
            </div>
          </div>
        )}
      </dialog>
    </div>
  )
}
