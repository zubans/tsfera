import type { Assignment, AssignmentPriority, AssignmentStatus } from '@/shared/types/domain'

export interface PriorityMeta {
  value: AssignmentPriority
  label: string
  short: string
  color: string
  background: string
  tag: 'success' | 'warning' | 'error'
}

// Срочность задачи: цвет бейджа и мягкая подсветка строки журнала.
export const ASSIGNMENT_PRIORITIES: PriorityMeta[] = [
  { value: 1, label: 'Не срочно', short: 'Не срочно', color: '#16a34a', background: '', tag: 'success' },
  { value: 2, label: 'Умеренно срочно', short: 'Умеренно', color: '#d97706', background: '', tag: 'warning' },
  { value: 3, label: 'Срочно', short: 'Срочно', color: '#dc2626', background: '#fef2f2', tag: 'error' }
]

export function priorityMeta(priority: number): PriorityMeta {
  return ASSIGNMENT_PRIORITIES.find((p) => p.value === priority) ?? ASSIGNMENT_PRIORITIES[1]
}

export const ASSIGNMENT_STATUSES: { value: AssignmentStatus; label: string }[] = [
  { value: 1, label: 'Запланирована' },
  { value: 2, label: 'В работе' },
  { value: 3, label: 'Выполнена' }
]

export function assignmentStatusLabel(status: number): string {
  return ASSIGNMENT_STATUSES.find((s) => s.value === status)?.label ?? '—'
}

export function assignmentStatusTag(status: number): 'default' | 'info' | 'success' {
  if (status === 2) return 'info'
  if (status === 3) return 'success'
  return 'default'
}

// formatLateness переводит опоздание в минутах в короткий текст: «2 ч 15 мин», «3 дн 4 ч».
export function formatLateness(minutes: number): string {
  const m = Math.max(0, Math.round(minutes))
  if (m < 60) return `${m} мин`
  const days = Math.floor(m / 1440)
  const hours = Math.floor((m % 1440) / 60)
  const mins = m % 60
  if (days > 0) return hours > 0 ? `${days} дн ${hours} ч` : `${days} дн`
  return mins > 0 ? `${hours} ч ${mins} мин` : `${hours} ч`
}

// deadlineState — плашка срока для карточки и журнала.
export function deadlineState(a: Assignment): { text: string; type: 'success' | 'error' | 'warning' | 'default' } | null {
  if (a.status === 3) {
    if (a.on_time === true) return { text: 'В срок', type: 'success' }
    if (a.on_time === false) return { text: `Позже срока на ${formatLateness(a.late_minutes ?? 0)}`, type: 'error' }
    return null
  }
  if (a.overdue) return { text: 'Просрочена', type: 'error' }
  return null
}

// firstLineTitle повторяет серверное правило автозаголовка, чтобы показать его в форме до сохранения.
export function firstLineTitle(text: string, maxRunes = 80): string {
  const line = (text.trim().split('\n')[0] ?? '').split(/\s+/).filter(Boolean).join(' ')
  const runes = Array.from(line)
  return runes.length <= maxRunes ? line : `${runes.slice(0, maxRunes).join('')}…`
}
