'use client'

import { Maximize2, MoveHorizontal, ZoomIn } from 'lucide-react'
import { useEffect, useRef, useState } from 'react'
import { texts } from '@/config'
import { cx } from '@/lib/cx'
import type { Paper } from './types'

const MM = 96 / 25.4
/** ขนาดกระดาษ (มม.) — ตรงกับ PAGE ใน engine.ts */
const SIZE: Record<Paper, [number, number]> = { a4_portrait: [210, 297], a4_landscape: [297, 210], a5_portrait: [148, 210] }
const PAD = 24 // ระยะขอบรอบกระดาษในกรอบตัวอย่าง (px)

type Zoom = 'width' | 'page' | 'actual'

/**
 * ตัวอย่างกระดาษ: iframe sandbox ขนาดกระดาษจริง แล้วย่อ / ขยายด้วย transform ให้เห็นเต็มหน้า
 * พอดีความกว้าง (ค่าเริ่มต้น) / ทั้งหน้า / 100% — วัดความสูงเนื้อหาหลังโหลดทุกครั้ง (หลายหน้า = เลื่อนดูต่อ)
 */
export function PaperPreview({ html, paper, title, className }: { html: string; paper: Paper; title: string; className?: string }) {
  const t = texts.printTemplates.editor
  const box = useRef<HTMLDivElement>(null)
  const frame = useRef<HTMLIFrameElement>(null)
  const [zoom, setZoom] = useState<Zoom>('width')
  const [area, setArea] = useState({ w: 0, h: 0 })
  const [pw, ph] = SIZE[paper] ?? SIZE.a4_portrait
  const pageW = Math.round(pw * MM)
  const pageH = Math.round(ph * MM)
  const [contentH, setContentH] = useState(pageH)

  useEffect(() => {
    const el = box.current
    if (!el || typeof ResizeObserver === 'undefined') return
    const ro = new ResizeObserver(([e]) => e && setArea({ w: e.contentRect.width, h: e.contentRect.height }))
    ro.observe(el)
    return () => ro.disconnect()
  }, [])

  const measure = () => {
    // ความสูงของเนื้อหาจริง (body ไม่ยืดตาม iframe) — กันค่าค้างจากรอบก่อนที่ iframe สูงกว่า
    const body = frame.current?.contentDocument?.body
    if (body) setContentH(Math.max(Math.ceil(body.getBoundingClientRect().height), pageH))
  }
  useEffect(() => setContentH(pageH), [pageH])

  const fitW = area.w > 0 ? (area.w - PAD * 2) / pageW : 1
  const fitP = area.h > 0 ? Math.min(fitW, (area.h - PAD * 2) / pageH) : fitW
  const scale = Math.max(0.2, zoom === 'actual' ? 1 : zoom === 'page' ? fitP : fitW)

  const modes: { key: Zoom; label: string; icon: typeof ZoomIn }[] = [
    { key: 'width', label: t.fitWidth, icon: MoveHorizontal },
    { key: 'page', label: t.fitPage, icon: Maximize2 },
    { key: 'actual', label: t.actualSize, icon: ZoomIn },
  ]

  return (
    <div className={cx('flex min-h-0 flex-col overflow-hidden rounded-(--radius-panel) border border-line bg-[#e9ecf1]', className)}>
      <div className="flex items-center justify-between gap-2 border-b border-line bg-surface px-3 py-2">
        <div role="group" aria-label={t.zoom} className="inline-flex rounded-(--radius-control) border border-line p-0.5">
          {modes.map(({ key, label, icon: Icon }) => (
            <button
              key={key}
              type="button"
              aria-pressed={zoom === key}
              onClick={() => setZoom(key)}
              className={cx(
                'inline-flex h-8 cursor-pointer items-center gap-1.5 rounded-[calc(var(--radius-control)-2px)] px-2.5 text-[13px] font-medium transition-colors focus-visible:ring-2 focus-visible:ring-primary focus-visible:outline-none',
                zoom === key ? 'bg-primary-soft text-primary' : 'text-ink-muted hover:bg-subtle hover:text-ink',
              )}
            >
              <Icon aria-hidden className="size-3.5" />
              {label}
            </button>
          ))}
        </div>
        <span className="text-[13px] text-ink-muted tabular-nums" aria-live="polite">
          {Math.round(scale * 100)}%
        </span>
      </div>
      <div ref={box} className="min-h-0 flex-1 overflow-auto">
        <div style={{ width: pageW * scale + PAD * 2, height: contentH * scale + PAD * 2, padding: PAD }} className="mx-auto">
          <div style={{ width: pageW * scale, height: contentH * scale }} className="relative overflow-hidden">
            <iframe
              ref={frame}
              title={title}
              sandbox="allow-same-origin"
              srcDoc={html}
              onLoad={measure}
              style={{ width: pageW, height: contentH, transform: `scale(${scale})`, transformOrigin: '0 0' }}
              className="absolute top-0 left-0 block border-0 bg-transparent"
            />
          </div>
        </div>
      </div>
    </div>
  )
}
