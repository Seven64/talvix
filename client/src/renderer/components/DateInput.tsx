// Datumsfeld in der Sprache der App. <input type="date"> folgt der Systemsprache und lässt sich
// nicht umschalten. Angezeigt wird TT.MM.JJJJ, gemeldet JJJJMMTT; Unvollständiges bleibt als Text
// stehen und sperrt das Absenden über die Gültigkeit des Feldes.
import React, { useEffect, useRef, useState } from 'react'
import { useUiStore } from '../stores/uiStore'
import { useT } from '../i18n'
import { matches } from '../shortcuts'
import { asText, dateText, filterDate, isoDate, realDate } from './format'
import { Icon } from './Icon'

interface DateInputProps extends Omit<React.InputHTMLAttributes<HTMLInputElement>, 'type' | 'value' | 'onChange' | 'maxLength'> {
  value: unknown
  onChange: (value: string) => void
}

const iso = (d: Date) => `${String(d.getFullYear()).padStart(4, '0')}-${String(d.getMonth() + 1).padStart(2, '0')}-${String(d.getDate()).padStart(2, '0')}`
const day = (text: string) => { const [y, m, d] = text.split('-').map(Number); return new Date(y, m - 1, d) }

export const DateInput: React.FC<DateInputProps> = ({ value, onChange, readOnly, onKeyDown, ...rest }) => {
  const t = useT()
  const locale = useUiStore((s) => s.language) === 'de' ? 'de-DE' : 'en-GB'
  const input = useRef<HTMLInputElement>(null)
  const popup = useRef<HTMLDivElement>(null)
  // Tag mit Fokus im Kalender; null = geschlossen
  const [cursor, setCursor] = useState<string | null>(null)

  const current = isoDate(value)
  const text = current ? dateText(current) : asText(value)
  const invalid = text !== '' && !realDate(current)
  useEffect(() => { input.current?.setCustomValidity(invalid ? t('dateInvalid') : '') }, [invalid, t])

  useEffect(() => {
    if (cursor === null) return
    const box = popup.current
    const field = input.current?.getBoundingClientRect()
    if (!box || !field) return
    if (!box.matches(':popover-open')) box.showPopover?.()
    const { height, width } = box.getBoundingClientRect()
    const below = field.bottom + 4
    box.style.top = `${below + height > window.innerHeight ? Math.max(4, field.top - height - 4) : below}px`
    box.style.left = `${Math.max(4, Math.min(field.left, window.innerWidth - width - 4))}px`
    box.querySelector<HTMLElement>('[tabindex="0"]')?.focus()
  }, [cursor])

  // Ein Klick daneben schließt das Popover ohne Zutun von React.
  const isOpen = cursor !== null
  useEffect(() => {
    const box = popup.current
    if (!isOpen || !box) return
    const onToggle = (e: Event) => { if ((e as ToggleEvent).newState === 'closed') setCursor(null) }
    box.addEventListener('toggle', onToggle)
    return () => box.removeEventListener('toggle', onToggle)
  }, [isOpen])

  const close = () => { popup.current?.hidePopover?.(); setCursor(null); input.current?.focus() }
  const pick = (date: string) => { onChange(date.replace(/-/g, '')); close() }
  const open = () => setCursor(realDate(current) ? current : iso(new Date()))
  const move = (days: number, months = 0) => {
    if (cursor === null) return
    const d = day(cursor)
    if (months) {
      const last = new Date(d.getFullYear(), d.getMonth() + months + 1, 0).getDate()
      setCursor(iso(new Date(d.getFullYear(), d.getMonth() + months, Math.min(d.getDate(), last))))
    } else setCursor(iso(new Date(d.getFullYear(), d.getMonth(), d.getDate() + days)))
  }

  const onCalendarKey = (e: React.KeyboardEvent) => {
    const steps: Record<string, () => void> = {
      ArrowLeft: () => move(-1), ArrowRight: () => move(1), ArrowUp: () => move(-7), ArrowDown: () => move(7),
      PageUp: () => move(0, -1), PageDown: () => move(0, 1), Escape: close,
    }
    if (!steps[e.key]) return
    e.preventDefault()
    e.stopPropagation()
    steps[e.key]()
  }

  const month = cursor === null ? null : day(cursor)
  const first = month && new Date(month.getFullYear(), month.getMonth(), 1)
  const offset = first ? (first.getDay() + 6) % 7 : 0 // Woche beginnt am Montag
  const days = first ? Array.from({ length: 42 }, (_, i) => new Date(first.getFullYear(), first.getMonth(), 1 - offset + i)) : []

  return (
    <>
      <input
        autoComplete="off"
        {...rest}
        ref={input}
        type="text"
        inputMode="numeric"
        data-date=""
        placeholder={t('datePlaceholder')}
        readOnly={readOnly}
        value={text}
        onChange={(e) => {
          const next = filterDate(e.target.value, text)
          const date = isoDate(next)
          onChange(realDate(date) ? date.replace(/-/g, '') : next)
        }}
        onKeyDown={(e) => {
          if (((e.key === 'ArrowDown' && e.altKey) || matches('valueHelp', e)) && !readOnly) { e.preventDefault(); open() } else onKeyDown?.(e)
        }}
      />
      {!readOnly && (
        <button type="button" className="sap-f4-btn" tabIndex={-1} onClick={open} aria-label={t('openCalendar')} title={t('openCalendar')}>
          <Icon name="calendar" />
        </button>
      )}
      {month && (
        <div
          ref={popup}
          {...{ popover: 'auto' } /* kennt React 18 noch nicht */}
          className="sap-calendar"
          role="dialog"
          aria-label={t('calendar')}
          onKeyDown={onCalendarKey}
        >
          <div className="sap-calendar-head">
            <button type="button" className="sap-f4-btn" tabIndex={-1} onClick={() => move(0, -1)} aria-label={t('previousMonth')} title={t('previousMonth')}><Icon name="back" /></button>
            <strong aria-live="polite">{month.toLocaleDateString(locale, { month: 'long', year: 'numeric' })}</strong>
            <button type="button" className="sap-f4-btn" tabIndex={-1} onClick={() => move(0, 1)} aria-label={t('nextMonth')} title={t('nextMonth')}><Icon name="chevron-right" /></button>
          </div>
          <div className="sap-calendar-grid">
            {days.slice(0, 7).map((d) => <span key={d.getDay()} aria-hidden="true">{d.toLocaleDateString(locale, { weekday: 'short' })}</span>)}
            {days.map((d) => {
              const key = iso(d)
              return (
                <button
                  key={key}
                  type="button"
                  tabIndex={key === cursor ? 0 : -1}
                  aria-pressed={key === current}
                  aria-label={d.toLocaleDateString(locale, { dateStyle: 'full' })}
                  data-outside={d.getMonth() !== month.getMonth() || undefined}
                  data-today={key === iso(new Date()) || undefined}
                  onClick={() => pick(key)}
                >
                  {d.getDate()}
                </button>
              )
            })}
          </div>
        </div>
      )}
    </>
  )
}
