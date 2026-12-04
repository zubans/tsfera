import { describe, it, expect, beforeEach, vi } from 'vitest'
import { mount, flushPromises } from '@vue/test-utils'
import { createPinia, setActivePinia } from 'pinia'
import { h } from 'vue'
import { NMessageProvider, NSelect } from 'naive-ui'
import { useAuthStore } from '@/stores/auth'
import { useAssignmentsStore } from '@/stores/assignments'
import AssignmentCardModal from '@/components/AssignmentCardModal.vue'
import AssignmentFormModal from '@/components/AssignmentFormModal.vue'
import AssignmentsView from '@/modules/crm/AssignmentsView.vue'
import { createRouter, createMemoryHistory } from 'vue-router'
import MyPlanSummaryCard from '@/components/MyPlanSummaryCard.vue'
import RoleEditorModal from '@/modules/users/RoleEditorModal.vue'
import { assignmentQueryString } from '@/shared/api/assignments'
import { deadlineState, firstLineTitle, formatLateness, priorityMeta } from '@/shared/utils/assignments'
import { groupPermissions, permissionKind, suggestCloneName, toggleKeys } from '@/shared/utils/permissions'
import type { Assignment, PermissionDef } from '@/shared/types/domain'

function jsonResp(data: unknown, status = 200) {
  return new Response(JSON.stringify(data), { status, headers: { 'Content-Type': 'application/json' } })
}

function assignment(over: Partial<Assignment> = {}): Assignment {
  return {
    id: 7,
    title: 'Перезвонить Иванову',
    description: 'Перезвонить Иванову\nпо поводу ТО',
    result: '',
    status: 1,
    priority: 3,
    created_by: 1,
    created_by_name: 'Руководитель',
    assigned_user_id: 10,
    assigned_name: 'Петров',
    deadline: '2026-12-04T12:00:00Z',
    overdue: false,
    created_at: '2026-12-04T09:00:00Z',
    updated_at: '2026-12-04T09:00:00Z',
    ...over
  }
}

function signIn(id: number, permissions: string[], isEngineer = false) {
  const auth = useAuthStore()
  auth.initialized = true
  auth.user = {
    id,
    username: `u${id}`,
    first_name: '',
    second_name: '',
    last_name: '',
    full_name: `Сотрудник ${id}`,
    is_engineer: isEngineer,
    is_dispatcher: false,
    color: '#000',
    corporate_phone_number: '',
    active: true,
    roles: ['manager']
  }
  auth.permissions = permissions
}

describe('assignment helpers', () => {
  it('builds titles, lateness and deadline badges', () => {
    expect(firstLineTitle('  Перезвонить   Иванову\nподробности')).toBe('Перезвонить Иванову')
    expect(formatLateness(45)).toBe('45 мин')
    expect(formatLateness(135)).toBe('2 ч 15 мин')
    expect(formatLateness(1440 * 3 + 240)).toBe('3 дн 4 ч')
    expect(priorityMeta(3).label).toBe('Срочно')
    expect(deadlineState(assignment({ status: 3, on_time: false, late_minutes: 30 }))).toEqual({
      text: 'Позже срока на 30 мин',
      type: 'error'
    })
    expect(deadlineState(assignment({ status: 3, on_time: true }))?.text).toBe('В срок')
    expect(deadlineState(assignment({ overdue: true }))?.text).toBe('Просрочена')
  })

  it('serializes journal filters', () => {
    expect(assignmentQueryString({ statuses: [1, 2], priorities: [3], assigned_user_id: 5, overdue: true, q: ' №7 ' })).toBe(
      'q=%E2%84%967&statuses=1%2C2&priorities=3&assigned_user_id=5&overdue=true'
    )
  })
})

describe('assignment card', () => {
  beforeEach(() => {
    setActivePinia(createPinia())
    vi.restoreAllMocks()
    document.body.innerHTML = ''
  })

  it('lets the assignee take the task and finish it only with a result', async () => {
    signIn(10, ['crm.assignment.view'])
    const calls: string[] = []
    let current = assignment()
    vi.spyOn(globalThis, 'fetch').mockImplementation(async (input, init) => {
      const url = String(input)
      calls.push(`${init?.method ?? 'GET'} ${url}`)
      if (url.endsWith('/start')) current = assignment({ status: 2, started_at: '2026-12-04T10:00:00Z' })
      if (url.endsWith('/complete')) {
        expect(JSON.parse(String(init?.body))).toEqual({ result: 'Договорились на пятницу' })
        current = assignment({ status: 3, result: 'Договорились на пятницу', completed_at: '2026-12-04T11:00:00Z', on_time: true })
      }
      if (url.includes('/assignments/summary')) return jsonResp({ active: 0, planned: 0, urgent: 0, overdue: 0 })
      if (url.includes('/assignments?')) return jsonResp([])
      return jsonResp(current)
    })
    const store = useAssignmentsStore()
    store.openCard(7)
    const wrapper = mount(() => h(NMessageProvider, () => h(AssignmentCardModal)), { attachTo: document.body })
    await flushPromises()

    const startBtn = document.querySelector('[data-test="assignment-start"]') as HTMLElement
    expect(startBtn).toBeTruthy()
    startBtn.click()
    await flushPromises()
    expect(calls).toContain('POST /api/v1/crm/assignments/7/start')

    const completeBtn = document.querySelector('[data-test="assignment-complete"]') as HTMLButtonElement
    expect(completeBtn.disabled).toBe(true)
    const textarea = document.querySelector('[data-test="assignment-result"] textarea') as HTMLTextAreaElement
    textarea.value = 'Договорились на пятницу'
    textarea.dispatchEvent(new Event('input'))
    await flushPromises()
    ;(document.querySelector('[data-test="assignment-complete"]') as HTMLButtonElement).click()
    await flushPromises()
    expect(calls).toContain('POST /api/v1/crm/assignments/7/complete')
    expect(document.body.textContent).toContain('В срок')
    wrapper.unmount()
  })

  it('hides status actions from someone who is not the assignee', async () => {
    signIn(1, ['crm.assignment.view', 'crm.assignment.view_all'])
    vi.spyOn(globalThis, 'fetch').mockImplementation(async () => jsonResp(assignment()))
    useAssignmentsStore().openCard(7)
    const wrapper = mount(() => h(NMessageProvider, () => h(AssignmentCardModal)), { attachTo: document.body })
    await flushPromises()
    expect(document.querySelector('[data-test="assignment-start"]')).toBeNull()
    expect(document.body.textContent).toContain('Изменить')
    wrapper.unmount()
  })

  it('keeps the assignee when a manager edits a task without choosing a new one', async () => {
    signIn(1, ['crm.assignment.view', 'crm.assignment.create', 'crm.assignment.manage'])
    let body: Record<string, unknown> | null = null
    vi.spyOn(globalThis, 'fetch').mockImplementation(async (input, init) => {
      const url = String(input)
      if (init?.method === 'PUT') {
        body = JSON.parse(String(init.body))
        return jsonResp(assignment())
      }
      if (url.includes('/api/v1/users')) return jsonResp([])
      return jsonResp(url.includes('summary') ? { active: 0, planned: 0, urgent: 0, overdue: 0 } : [])
    })
    const wrapper = mount(() => h(NMessageProvider, () => h(AssignmentFormModal)), { attachTo: document.body })
    const store = useAssignmentsStore()
    store.openForm(assignment({ status: 2 }))
    await flushPromises()
    // В режиме правки поле «Кому» нельзя очистить, а сохранение без выбора оставляет прежнего исполнителя.
    expect(wrapper.findComponent(NSelect).props('clearable')).toBe(false)
    ;(document.querySelector('[data-test="assignment-submit"]') as HTMLElement).click()
    await flushPromises()
    expect(body).not.toBeNull()
    expect(body!.assigned_user_id).toBe(10)
    wrapper.unmount()
  })

  it('loads the journal page by page from the server', async () => {
    signIn(10, ['crm.assignment.view'])
    const urls: string[] = []
    vi.spyOn(globalThis, 'fetch').mockImplementation(async (input) => {
      const url = String(input)
      urls.push(url)
      const offset = Number(new URL(url, 'http://x').searchParams.get('offset') || 0)
      const size = offset === 0 ? 200 : 3
      return jsonResp(Array.from({ length: size }, (_, i) => assignment({ id: offset + i + 1 })))
    })
    const router = createRouter({ history: createMemoryHistory(), routes: [{ path: '/crm/assignments', component: AssignmentsView }] })
    await router.push('/crm/assignments')
    const wrapper = mount(() => h(NMessageProvider, () => h(AssignmentsView)), { global: { plugins: [router] } })
    await flushPromises()
    expect(urls[0]).toContain('limit=200')
    expect(wrapper.text()).toContain('Загружено: 200')
    await wrapper.find('[data-test="assignments-more"]').trigger('click')
    await flushPromises()
    expect(urls.some((u) => u.includes('offset=200'))).toBe(true)
    expect(wrapper.text()).toContain('Найдено: 203')
    expect(wrapper.find('[data-test="assignments-more"]').exists()).toBe(false)
  })

  it('shows a toast-ready alert and refreshes counters on WS events', async () => {
    signIn(10, ['crm.assignment.view'])
    vi.spyOn(globalThis, 'fetch').mockImplementation(async (input) =>
      String(input).includes('summary') ? jsonResp({ active: 2, planned: 1, urgent: 1, overdue: 0 }) : jsonResp([])
    )
    const store = useAssignmentsStore()
    await store.refresh(10)
    store.handleWsEvent({ type: 'assignment:assigned', payload: assignment() })
    await flushPromises()
    expect(store.alert?.kind).toBe('assigned')
    expect(store.counts.urgent).toBe(1)
    expect(store.revision).toBe(1)
  })
})

describe('my plan summary', () => {
  beforeEach(() => {
    setActivePinia(createPinia())
    vi.restoreAllMocks()
  })

  it('renders today and month plan with remaining amount', async () => {
    signIn(10, ['crm.plan.view_own'], true)
    vi.spyOn(globalThis, 'fetch').mockResolvedValue(
      jsonResp({
        has_plan: true,
        plan_rate: 1,
        today: { from: '2026-12-04', to: '2026-12-04', plan_days: 1, plan_amount: 17000, fact_amount: 11500, remaining: 5500, percent: 67.6 },
        month: { from: '2026-12-01', to: '2026-12-31', plan_days: 18, plan_amount: 306000, fact_amount: 214000, remaining: 92000, percent: 69.9 }
      })
    )
    const wrapper = mount(MyPlanSummaryCard)
    await flushPromises()
    const today = wrapper.find('[data-test="plan-today"]').text().replace(/\s/g, ' ')
    expect(today).toContain('17 000 ₽')
    expect(today).toContain('5 500 ₽')
    const month = wrapper.find('[data-test="plan-month"]').text().replace(/\s/g, ' ')
    expect(month).toContain('Смен: 18')
    expect(month).toContain('70%')
  })
})

const PERMS: PermissionDef[] = [
  { key: 'crm.certificate.view', group: 'Акты', resource: 'certificate', action: 'view', description: 'Просмотр актов выполненных работ' },
  { key: 'crm.certificate.delete', group: 'Акты', resource: 'certificate', action: 'delete', description: 'Удаление актов' },
  { key: 'crm.report.engineers.view', group: 'Отчёты и аналитика', resource: 'report.engineers', action: 'view', description: 'Отчёт по инженерам' },
  {
    key: 'crm.report.engineers.allow_select_subdivision',
    group: 'Отчёты и аналитика',
    resource: 'report.engineers',
    action: 'allow_select_subdivision',
    description: 'Отчёт по инженерам: все подразделения'
  },
  { key: 'crm.calendar.view', group: 'Календарь и расписание', resource: 'calendar', action: 'view', description: 'Просмотр календаря заявок' }
]

describe('role editor', () => {
  beforeEach(() => {
    setActivePinia(createPinia())
    vi.restoreAllMocks()
    document.body.innerHTML = ''
  })

  it('classifies and groups permissions in section order with search', () => {
    expect(permissionKind('crm.report.engineers.allow_select_subdivision')).toBe('scope')
    expect(permissionKind('crm.certificate.update_executor')).toBe('update')
    expect(permissionKind('crm.contract.export')).toBe('view')
    expect(groupPermissions(PERMS).map((s) => s.title)).toEqual(['Календарь и расписание', 'Акты', 'Отчёты и аналитика'])
    expect(groupPermissions(PERMS, 'удаление').flatMap((s) => s.items.map((i) => i.key))).toEqual(['crm.certificate.delete'])
    expect(toggleKeys(['a', 'b'], ['b', 'c'], true)).toEqual(['a', 'b', 'c'])
    expect(toggleKeys(['a', 'b'], ['b'], false)).toEqual(['a'])
    expect(suggestCloneName('Менеджер', ['Менеджер', 'Менеджер (копия)'])).toBe('Менеджер (копия 2)')
  })

  it('clones a role under a free name and toggles a whole action column', async () => {
    let saved: { url: string; body: unknown } | null = null
    vi.spyOn(globalThis, 'fetch').mockImplementation(async (input, init) => {
      saved = { url: String(input), body: JSON.parse(String(init?.body)) }
      return jsonResp({})
    })
    const wrapper = mount(
      () =>
        h(NMessageProvider, () =>
          h(RoleEditorModal, {
            show: true,
            mode: 'clone',
            role: { name: 'Менеджер', description: 'Офис', is_system: false, permissions: ['crm.certificate.view'] },
            perms: PERMS,
            existingNames: ['Менеджер']
          })
        ),
      { attachTo: document.body }
    )
    await flushPromises()
    const nameInput = document.querySelector('[data-test="role-name"] input') as HTMLInputElement
    expect(nameInput.value).toBe('Менеджер (копия)')

    const search = document.querySelector('[data-test="role-search"] input') as HTMLInputElement
    search.value = 'акт'
    search.dispatchEvent(new Event('input'))
    await flushPromises()
    ;(document.querySelector('[data-test="toggle-delete"]') as HTMLElement).click()
    await flushPromises()
    ;(document.querySelector('[data-test="role-save"]') as HTMLElement).click()
    await flushPromises()

    expect(saved).not.toBeNull()
    expect(saved!.url).toBe(`/api/v1/admin/roles/${encodeURIComponent('Менеджер (копия)')}`)
    expect(saved!.body).toEqual({ description: 'Офис', permissions: ['crm.certificate.delete', 'crm.certificate.view'] })
    wrapper.unmount()
  })
})
