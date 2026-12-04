import type { PermissionDef } from '@/shared/types/domain'

// Порядок разделов редактора ролей совпадает с реестром прав на сервере.
export const PERMISSION_SECTION_ORDER = [
  'Календарь и расписание',
  'Заявки',
  'Акты',
  'Контрагенты и адреса',
  'Договоры ТО',
  'Задачи',
  'Звонки',
  'Отчёты и аналитика',
  'Табель и план',
  'Справочники и администрирование',
  'Документация',
  'ИИ и чат'
]

export type PermissionKind = 'view' | 'create' | 'update' | 'delete' | 'scope'

export const PERMISSION_KINDS: { kind: PermissionKind; label: string }[] = [
  { kind: 'view', label: 'Просмотр' },
  { kind: 'create', label: 'Создание' },
  { kind: 'update', label: 'Редактирование' },
  { kind: 'delete', label: 'Удаление' },
  { kind: 'scope', label: 'Все подразделения' }
]

const SCOPE_ACTIONS = ['allow_select_subdivision', 'select_subdivision', 'without_subdivision', 'view_all', 'select_user']
const UPDATE_ACTIONS = ['update', 'manage', 'execute', 'close', 'rating', 'admin']

// permissionKind относит право к колонке тумблеров по последнему сегменту ключа.
export function permissionKind(key: string): PermissionKind {
  const action = key.split('.').pop() ?? ''
  if (SCOPE_ACTIONS.includes(action)) return 'scope'
  if (action === 'delete') return 'delete'
  if (action === 'create') return 'create'
  if (UPDATE_ACTIONS.includes(action) || action.startsWith('update')) return 'update'
  return 'view'
}

export interface PermissionSection {
  title: string
  items: PermissionDef[]
}

// groupPermissions раскладывает права по разделам и отфильтровывает их по строке поиска
// (ищем и по русскому названию, и по техническому ключу).
export function groupPermissions(perms: PermissionDef[], query = ''): PermissionSection[] {
  const q = query.trim().toLowerCase()
  const byGroup = new Map<string, PermissionDef[]>()
  for (const p of perms) {
    if (q && !p.description.toLowerCase().includes(q) && !p.key.toLowerCase().includes(q) && !p.group.toLowerCase().includes(q)) {
      continue
    }
    const title = p.group || 'Прочее'
    if (!byGroup.has(title)) byGroup.set(title, [])
    byGroup.get(title)!.push(p)
  }
  const order = (title: string) => {
    const i = PERMISSION_SECTION_ORDER.indexOf(title)
    return i === -1 ? PERMISSION_SECTION_ORDER.length : i
  }
  return [...byGroup.entries()]
    .sort(([a], [b]) => order(a) - order(b) || a.localeCompare(b, 'ru'))
    .map(([title, items]) => ({
      title,
      items: [...items].sort((a, b) => a.description.localeCompare(b.description, 'ru'))
    }))
}

// toggleKeys включает или выключает набор прав, не трогая остальные выбранные.
export function toggleKeys(selected: string[], keys: string[], on: boolean): string[] {
  const set = new Set(selected)
  for (const k of keys) {
    if (on) set.add(k)
    else set.delete(k)
  }
  return [...set].sort()
}

// suggestCloneName подбирает свободное имя для копии роли.
export function suggestCloneName(name: string, existing: string[]): string {
  const base = `${name} (копия)`
  if (!existing.includes(base)) return base
  for (let i = 2; ; i++) {
    const candidate = `${name} (копия ${i})`
    if (!existing.includes(candidate)) return candidate
  }
}
