import { describe, it, expect, beforeEach, vi } from 'vitest'
import { mount, flushPromises } from '@vue/test-utils'
import { createPinia, setActivePinia } from 'pinia'
import { createRouter, createMemoryHistory } from 'vue-router'
import { NPopconfirm, NSelect } from 'naive-ui'
import { useAuthStore } from '@/stores/auth'
import AiSettingsAndComposeView from '@/modules/ai/AiSettingsAndComposeView.vue'

function jsonResp(data: unknown, status = 200) {
  if (status === 204) {
    return new Response(null, { status: 204 })
  }
  return new Response(JSON.stringify(data), {
    status,
    headers: { 'Content-Type': 'application/json' }
  })
}

describe('AiSettingsAndComposeView', () => {
  beforeEach(() => {
    setActivePinia(createPinia())
    vi.restoreAllMocks()
    const auth = useAuthStore()
    auth.initialized = true
    auth.user = {
      id: 1,
      username: 'admin',
      first_name: 'Админ',
      second_name: '',
      last_name: '',
      full_name: 'Админ',
      is_engineer: false,
      is_dispatcher: true,
      color: '#2563eb',
      corporate_phone_number: '',
      active: true,
      roles: ['superadmin']
    }
    auth.permissions = ['*']
  })

  it('allows cli_gateway embedding models in task selector, edits and deletes providers', async () => {
    let providersData = [
      {
        id: 10,
        name: 'Шлюз agy',
        kind: 'cli_gateway',
        base_url: 'http://host.docker.internal:7070',
        has_api_key: true,
        active: true,
        is_default: true,
        timeout_seconds: 300
      },
      {
        id: 20,
        name: 'Claude CLI',
        kind: 'claude_cli',
        base_url: '',
        has_api_key: false,
        active: true,
        is_default: false,
        timeout_seconds: 300
      }
    ]
    const modelsData = [
      {
        id: 101,
        provider_id: 10,
        provider_name: 'Шлюз agy',
        name: 'Шлюз agy · Qwen3 Embedding 4B',
        model_id: 'local/qwen3-embedding:4b',
        capability: 'embedding',
        context_window: 8192,
        is_default: false,
        open_to_all: true,
        active: true
      },
      {
        id: 201,
        provider_id: 20,
        provider_name: 'Claude CLI',
        name: 'Claude CLI · bad-embed',
        model_id: 'bad-embed',
        capability: 'embedding',
        context_window: 8192,
        is_default: false,
        open_to_all: true,
        active: true
      }
    ]
    const tasksData = [
      { task: 'chat', model_id: null, capability: 'chat', effective_model_id: null, effective_model_name: '' },
      { task: 'embedding', model_id: null, capability: 'embedding', effective_model_id: null, effective_model_name: '' }
    ]

    const calls: Array<{ url: string; method: string; body?: string }> = []
    vi.spyOn(globalThis, 'fetch').mockImplementation(async (input, init) => {
      const url = String(input)
      const method = (init?.method ?? 'GET').toUpperCase()
      calls.push({ url, method, body: init?.body ? String(init.body) : undefined })

      if (url.endsWith('/api/v1/ai/providers') && method === 'GET') {
        return jsonResp(providersData)
      }
      if (url.endsWith('/api/v1/ai/providers') && method === 'POST') {
        const payload = JSON.parse(String(init?.body ?? '{}'))
        providersData = providersData.map((p) => (p.id === payload.id ? { ...p, ...payload } : p))
        return jsonResp(payload)
      }
      if (url.includes('/api/v1/ai/providers/') && method === 'DELETE') {
        const id = Number(url.split('/').pop())
        providersData = providersData.filter((p) => p.id !== id)
        return jsonResp(null, 204)
      }
      if (url.endsWith('/api/v1/ai/models')) return jsonResp(modelsData)
      if (url.endsWith('/api/v1/ai/tasks')) return jsonResp(tasksData)
      if (url.includes('/api/v1/ai/usage')) return jsonResp([])
      if (url.endsWith('/api/v1/admin/model-access')) return jsonResp([])
      if (url.endsWith('/api/v1/crm/workers')) return jsonResp([])
      return jsonResp({})
    })

    const router = createRouter({
      history: createMemoryHistory(),
      routes: [{ path: '/ai', component: AiSettingsAndComposeView }]
    })
    await router.push('/ai')
    await router.isReady()

    const wrapper = mount(AiSettingsAndComposeView, { global: { plugins: [router] } })
    await flushPromises()

    // Переключаемся на вкладку «Провайдеры и Модели»
    const adminTab = wrapper.findAll('.n-tabs-tab').find((el) => el.text().includes('Провайдеры и Модели'))
    expect(adminTab).toBeTruthy()
    await adminTab!.trigger('click')
    await flushPromises()

    // Проверяем опции селекта задачи embedding: модель cli_gateway доступна, модель claude_cli отфильтрована
    const selects = wrapper.findAllComponents(NSelect)
    const embeddingSelect = selects.find((s) => {
      const opts = (s.props('options') as Array<{ label: string; value: number }>) ?? []
      return opts.some((o) => o.value === 101)
    })
    expect(embeddingSelect).toBeTruthy()
    const embedOpts = embeddingSelect!.props('options') as Array<{ label: string; value: number }>
    expect(embedOpts.map((o) => o.value)).toEqual([101])

    // Проверяем редактирование провайдера по кнопке «Изменить»
    const editBtn = wrapper.findAll('button').find((b) => b.text().trim() === 'Изменить')
    expect(editBtn).toBeTruthy()
    await editBtn!.trigger('click')
    await flushPromises()

    const updateBtn = wrapper.findAll('button').find((b) => b.text().includes('Обновить провайдера'))
    expect(updateBtn).toBeTruthy()
    await updateBtn!.trigger('click')
    await flushPromises()

    const postCall = calls.find((c) => c.url.endsWith('/api/v1/ai/providers') && c.method === 'POST')
    expect(postCall).toBeTruthy()
    expect(JSON.parse(postCall!.body!).id).toBe(10)

    // Проверяем удаление провайдера через NPopconfirm
    const popconfirms = wrapper.findAllComponents(NPopconfirm)
    expect(popconfirms.length).toBe(2)
    popconfirms[0].vm.$emit('positive-click')
    await flushPromises()

    expect(calls.some((c) => c.url.endsWith('/api/v1/ai/providers/10') && c.method === 'DELETE')).toBe(true)
    expect(wrapper.text()).toContain('Провайдер «Шлюз agy» удалён')
  })
})
