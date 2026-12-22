<script setup lang="ts">
import { computed, onMounted, reactive, ref } from 'vue'
import AppealLink from './AppealLink.vue'
import AppealPicker from './AppealPicker.vue'
import { useRouter, useRoute } from 'vue-router'
import {
  NButton,
  NCard,
  NDrawer,
  NDrawerContent,
  NEmpty,
  NForm,
  NFormItem,
  NInput,
  NModal,
  NSelect,
  NSpace,
  NStatistic,
  NTabPane,
  NTabs,
  NTag,
  NTimeline,
  NTimelineItem,
  useMessage,
} from 'naive-ui'
import { requestJSON } from '@/shared/api/http'
import { useAuthStore } from '@/stores/auth'
import type { Appeal, AppealDetail, AppealReport, CallRecord } from '@/shared/types/domain'

const auth = useAuthStore()
const router = useRouter()
const route = useRoute()
const since = ref(''),
  until = ref(''),
  division = ref(''),
  owner = ref('')
const editing = ref(false)
const form = reactive({ subject: '', description: '', next_action: '', due: '', direction: '' })
function editCard() {
  const a = detail.value
  if (!a) return
  const due = a.next_action_due_at ? new Date(a.next_action_due_at) : null
  Object.assign(form, {
    subject: a.subject,
    description: a.description,
    next_action: a.next_action,
    direction: a.direction,
    due: due ? new Date(due.getTime() - due.getTimezoneOffset() * 60000).toISOString().slice(0, 16) : '',
  })
  editing.value = true
}
async function saveCard() {
  const a = detail.value
  if (!a) return
  const { due, ...fields } = form
  try {
    await requestJSON('/api/v1/crm/appeals/' + a.id, {
      method: 'PUT',
      body: JSON.stringify({
        ...fields,
        version: a.version,
        next_action_due_at: due ? new Date(due).toISOString() : null,
        clear_next_action_due_at: !due,
      }),
    })
    editing.value = false
    await openDetail(a.id)
    await loadAppeals()
  } catch (e) {
    message.error(e instanceof Error ? e.message : 'Не удалось сохранить')
  }
}
const startDate = ref('')
const moveTo = ref<number | null>(null),
  moveReason = ref('')
const excluded = ref('Спам')
const contactURL=ref('')
const newContact = reactive({ source: 'site', external_id: '', summary: '' })
const timeline = computed(() => {
  const a = detail.value
  if (!a) return []
  return [
    ...a.calls.map((c) => ({
      date: c.started_at,
      label: 'Звонок №' + c.id + ' · ' + c.status + ' ' + (c.comment || ''),
      url: '/crm/calls?callId=' + c.id,
    })),
    ...a.contacts.map((c) => ({
      date: c.contacted_at,
      label: channelLabel(c.source) + ' · ' + c.summary,
      url: typeof c.payload?.url === 'string' && /^https?:\/\//i.test(c.payload.url) ? c.payload.url : '',
    })),
    ...a.applications.map((x) => ({
      date: x.plan_datetime_from,
      label: 'Заявка №' + x.id + ' · ' + (x.is_complete ? 'Завершена' : 'В работе'),
      url: '/crm/applications?documentId=' + x.id,
    })),
    ...a.certificates.map((c) => ({
      date: c.work_date,
      label: 'Акт №' + c.id + ' · ' + c.total_amount + ' ₽',
      url: '/crm/applications?tab=certificates&documentId=' + c.id,
    })),
    ...a.tasks.map((t) => ({
      date: String(t.created_at),
      label: 'Задача №' + t.id + ' · ' + t.title,
      url: '/crm/tasks?taskId=' + t.id,
    })),
  ].sort((a, b) => Date.parse(a.date) - Date.parse(b.date))
})
function query() {
  const q = new URLSearchParams()
  for (const [k, v] of Object.entries({
    ...filters,
    from: since.value,
    to: until.value,
    subdivision_id: division.value,
    responsible_user_id: owner.value,
    contractor_id: route.query.contractor_id,
  }))
    if (v) q.set(k, String(v))
  return q.toString()
}
async function operation(url: string, data: unknown) {
  try {
    await requestJSON('/api/v1/crm/' + url, { method: 'POST', body: JSON.stringify(data) })
    message.success('Готово')
    if (detailDrawer.value && detail.value) await openDetail(detail.value.id)
    await loadAppeals()
    return true
  } catch (e) {
    message.error(e instanceof Error ? e.message : 'Ошибка операции')
    return false
  }
}
async function move(kind: string, id: number) {
  if (!detail.value || !moveTo.value || !moveReason.value.trim()) return
  if (
    await operation('appeals/relink', {
      entity_type: kind,
      entity_id: id,
      from_appeal_id: detail.value.id,
      to_appeal_id: moveTo.value,
      reason: moveReason.value,
    })
  ) {
    moveTo.value = null
    moveReason.value = ''
  }
}
async function addContact() {
  if (!detail.value) return
  if (
    await operation('appeals/' + detail.value.id + '/contacts', {
      ...newContact,
      payload: contactURL.value ? {url:contactURL.value}:undefined,
      phone: detail.value.phone,
      contractor_id: detail.value.contractor_id,
    })
  ) {
    contactURL.value=''
    newContact.external_id = ''
    newContact.summary = ''
  }
}
const message = useMessage()

const activeTab = ref<'list' | 'triage' | 'report' | 'intake'>('list')
const loading = ref(false)
const items = ref<Appeal[]>([])
const total = ref(0)
const offset = ref(0)

const filters = reactive({
  q: '',
  status: null as string | null,
  initiative: null as string | null,
  initial_channel: null as string | null,
  outcome: null as string | null,
})

const statusOptions = [
  { label: 'Новое', value: 'new' },
  { label: 'В работе', value: 'in_progress' },
  { label: 'Закрыто', value: 'closed' },
]

const initiativeOptions = [
  { label: 'Не определено', value: 'unknown' },
  { label: 'Клиент', value: 'client' },
  { label: 'Компания', value: 'company' },
]

const channelOptions = [
  { label: 'Телефон', value: 'phone' },
  { label: 'Сайт', value: 'site' },
  { label: 'Авито', value: 'avito' },
  { label: 'ВК', value: 'vk' },
  { label: 'Чат', value: 'chat' },
  { label: 'Личный визит', value: 'visit' },
  { label: 'Другое', value: 'other' },
]

const outcomeOptions = [
  { label: 'Выполнено', value: 'completed' },
  { label: 'Консультация', value: 'consultation' },
  { label: 'Не дошло до выполнения', value: 'not_completed' },
  { label: 'Не удалось связаться', value: 'no_contact' },
]

const lossReasonOptions = [
  { label: 'Цена', value: 'price' },
  { label: 'Неподходящее время', value: 'time' },
  { label: 'Территория вне обслуживания', value: 'territory' },
  { label: 'Отказ клиента', value: 'client_refusal' },
  { label: 'Другое', value: 'other' },
]

const statusLabel = (s: string) => ({ new: 'Новое', in_progress: 'В работе', closed: 'Закрыто' }[s] ?? s)
const statusType = (s: string): 'info' | 'warning' | 'success' | 'default' =>
  (({ new: 'info', in_progress: 'warning', closed: 'success' }[s] as 'info' | 'warning' | 'success') ?? 'default')
const outcomeLabel = (o: string) =>
  ({
    completed: 'Выполнено',
    consultation: 'Консультация',
    not_completed: 'Не дошло до выполнения',
    no_contact: 'Не удалось связаться',
  }[o] ?? '—')
const channelLabel = (c: string) => channelOptions.find((o) => o.value === c)?.label ?? c

async function loadAppeals() {
  loading.value = true
  try {
    const res = await requestJSON<{ items: Appeal[]; total: number }>(
      '/api/v1/crm/appeals?' + query() + '&limit=50&offset=' + offset.value
    )
    items.value = res.items ?? []
    total.value = res.total ?? 0
  } catch (e: unknown) {
    message.error(e instanceof Error ? e.message : 'Не удалось загрузить обращения')
  } finally {
    loading.value = false
  }
}

// Создание обращения
const createModal = ref(false)
const createForm = reactive({
  phone: '',
  subject: '',
  description: '',
  direction: '',
  initiative: 'unknown',
  initial_channel: 'other',
  next_action: '',
})

async function submitCreate() {
  try {
    const created = await requestJSON<Appeal>('/api/v1/crm/appeals', {
      method: 'POST',
      body: JSON.stringify({
        ...createForm,
        contractor_id: Number(route.query.contractor_id) || undefined,
        started_at: new Date(startDate.value).toISOString(),
      }),
    })
    createModal.value = false
    startDate.value = ''
    Object.assign(createForm, {
      phone: '',
      subject: '',
      description: '',
      direction: '',
      initiative: 'unknown',
      initial_channel: 'other',
      next_action: '',
    })
    message.success(`Обращение #${created.id} создано`)
    await loadAppeals()
    await openDetail(created.id)
  } catch (e: unknown) {
    message.error(e instanceof Error ? e.message : 'Ошибка создания обращения')
  }
}

// Карточка обращения
const detailDrawer = ref(false)
const detail = ref<AppealDetail | null>(null)
const closeModal = ref(false)
const closeForm = reactive({ outcome: 'consultation', loss_reason: '', loss_comment: '' })
const reopenModal = ref(false)
const reopenReason = ref('')

function resetCloseForm() {
  closeForm.outcome = 'consultation'
  closeForm.loss_reason = ''
  closeForm.loss_comment = ''
}

function openCloseModal() {
  resetCloseForm()
  closeModal.value = true
}

function onCloseOutcomeChange(val: string) {
  closeForm.outcome = val
  if (val !== 'not_completed') {
    closeForm.loss_reason = ''
  }
}

async function openDetail(id: number) {
  if (detail.value?.id !== id) {
    moveTo.value = null
    moveReason.value = ''
    contactURL.value=''
    newContact.external_id = ''
    newContact.summary = ''
  }
  try {
    detail.value = await requestJSON<AppealDetail>(`/api/v1/crm/appeals/${id}`)
    detailDrawer.value = true
  } catch (e: unknown) {
    message.error(e instanceof Error ? e.message : 'Не удалось открыть обращение')
  }
}

async function takeAppeal() {
  if (!detail.value) return
  try {
    await requestJSON(`/api/v1/crm/appeals/${detail.value.id}/take`, {
      method: 'POST',
      body: JSON.stringify({ version: detail.value.version }),
    })
    message.success('Обращение взято в работу')
    await openDetail(detail.value.id)
    await loadAppeals()
  } catch (e: unknown) {
    message.error(e instanceof Error ? e.message : 'Ошибка перевода в работу')
  }
}

async function submitClose() {
  if (!detail.value) return
  try {
    await requestJSON(`/api/v1/crm/appeals/${detail.value.id}/close`, {
      method: 'POST',
      body: JSON.stringify({
        outcome: closeForm.outcome,
        loss_reason: closeForm.outcome === 'not_completed' ? closeForm.loss_reason : '',
        loss_comment: closeForm.loss_comment,
        version: detail.value.version,
      }),
    })
    closeModal.value = false
    resetCloseForm()
    message.success('Обращение закрыто')
    await openDetail(detail.value.id)
    await loadAppeals()
  } catch (e: unknown) {
    message.error(e instanceof Error ? e.message : 'Ошибка закрытия')
  }
}

async function submitReopen() {
  if (!detail.value) return
  try {
    await requestJSON(`/api/v1/crm/appeals/${detail.value.id}/reopen`, {
      method: 'POST',
      body: JSON.stringify({ reason: reopenReason.value, version: detail.value.version }),
    })
    reopenModal.value = false
    reopenReason.value = ''
    message.success('Обращение возвращено в работу')
    await openDetail(detail.value.id)
    await loadAppeals()
  } catch (e: unknown) {
    message.error(e instanceof Error ? e.message : 'Ошибка переоткрытия')
  }
}

type Intake = {
  id: number
  client: string
  payload: { contractor_id: number; comment: string; plan_datetime_from: string }
}
const pending = ref<Intake[]>([])
const choices = reactive<Record<number, number | null>>({})
const topics = reactive<Record<number, string>>({})
async function loadPending() {
  if (!auth.hasPerm('crm.application.create')) return
  try {
    pending.value = await requestJSON<Intake[]>('/api/v1/crm/appeals/intake')
  } catch {
    message.error('Не удалось загрузить входящие заявки')
  }
}
async function resolve(item: Intake) {
  const data = choices[item.id]
    ? { appeal_id: choices[item.id] }
    : { new_appeal: { subject: topics[item.id], initiative: 'unknown', initial_channel: 'other' } }
  if (await operation('appeals/intake/' + item.id, data)) await loadPending()
}
// Очередь разбора звонков
const triageCalls = ref<CallRecord[]>([])
const triageTotal = ref(0)

async function loadTriage() {
  try {
    const res = await requestJSON<{ items: CallRecord[]; total: number }>('/api/v1/crm/calls/triage')
    triageCalls.value = res.items ?? []
    triageTotal.value = res.total ?? 0
  } catch (e: unknown) {
    message.error(e instanceof Error ? e.message : 'Ошибка загрузки очереди разбора')
  }
}

async function excludeCallSpam(callId: number) {
  try {
    await requestJSON(`/api/v1/crm/calls/${callId}/triage`, {
      method: 'POST',
      body: JSON.stringify({ triage_status: 'excluded', triage_reason: excluded.value }),
    })
    message.success('Звонок снят с очереди')
    await loadTriage()
  } catch (e: unknown) {
    message.error(e instanceof Error ? e.message : 'Ошибка исключения звонка')
  }
}

// Отчёт и воронка
const report = ref<AppealReport | null>(null)
const conversionText = computed(() =>
  report.value?.conversion_rate != null ? `${report.value.conversion_rate}%` : '—'
)

async function loadReport() {
  if (!auth.hasPerm('crm.appeal.report')) return
  try {
    report.value = await requestJSON<AppealReport>('/api/v1/crm/appeals/report?' + query())
  } catch (e: unknown) {
    message.error(e instanceof Error ? e.message : 'Ошибка загрузки отчёта')
  }
}

onMounted(() => {
  if (route.query.id) void openDetail(Number(route.query.id))
  loadAppeals()
  if (auth.hasPerm('crm.call.view')) loadTriage()
  if (auth.hasPerm('crm.appeal.report')) loadReport()
})
</script>

<template>
  <div class="appeals-page">
    <div class="appeals-header">
      <h2>Обращения клиентов</h2>
      <NSpace>
        <NButton v-if="auth.hasPerm('crm.appeal.create')" type="primary" @click="createModal = true">
          Новое обращение
        </NButton>
      </NSpace>
    </div>

    <NSpace wrap v-if="activeTab !== 'triage'">
      <label>Начало с <input type="date" v-model="since" /></label>
      <label>по <input type="date" v-model="until" /></label>
      <NInput v-model:value="division" style="width: 165px" placeholder="№ подразделения" />
      <NInput v-model:value="owner" style="width: 165px" placeholder="№ ответственного" />
    </NSpace>
    <NTabs
      v-model:value="activeTab"
      type="line"
      @update:value="
        (tab) => {
          if (tab === 'report') loadReport()
          if (tab === 'triage') loadTriage()
          if (tab === 'intake') loadPending()
        }
      "
    >
      <NTabPane name="list" :tab="`Список (${total})`">
        <NCard size="small" class="filters-card">
          <NSpace wrap>
            <NInput
              v-model:value="filters.q"
              placeholder="Поиск по ID, клиенту, телефону, теме"
              clearable
              style="width: 260px"
              @keyup.enter="loadAppeals"
            />
            <NSelect
              v-model:value="filters.status"
              :options="statusOptions"
              clearable
              placeholder="Статус"
              style="width: 150px"
            />
            <NSelect
              v-model:value="filters.initiative"
              :options="initiativeOptions"
              clearable
              placeholder="Инициатива"
              style="width: 140px"
            />
            <NSelect
              v-model:value="filters.initial_channel"
              :options="channelOptions"
              clearable
              placeholder="Канал"
              style="width: 150px"
            />
            <NSelect
              v-model:value="filters.outcome"
              :options="outcomeOptions"
              clearable
              placeholder="Итог"
              style="width: 190px"
            />
            <NButton
              type="primary"
              ghost
              :loading="loading"
              @click="
                offset = 0;
                loadAppeals()
              "
              >Найти</NButton
            >
          </NSpace>
        </NCard>

        <NSpace v-if="total > 50 || offset > 0"
          ><NButton
            :disabled="!offset"
            @click="
              offset -= 50;
              loadAppeals()
            "
            >Назад</NButton
          >{{ offset + 1 }}–{{ offset + items.length }} из {{ total
          }}<NButton
            :disabled="offset + 50 >= total"
            @click="
              offset += 50;
              loadAppeals()
            "
            >Далее</NButton
          ></NSpace
        >
        <div v-if="items.length === 0 && !loading" style="margin-top: 24px">
          <NEmpty description="Обращений пока нет" />
        </div>

        <div v-else class="appeals-list">
          <NCard
            v-for="ap in items"
            :key="ap.id"
            size="small"
            hoverable
            class="appeal-row"
            @click="openDetail(ap.id)"
          >
            <div class="appeal-row-top">
              <div>
                <strong>#{{ ap.id }}</strong>
                <span style="margin-left: 8px">{{ ap.subject || 'Без темы' }}</span>
              </div>
              <NSpace size="small">
                <NTag size="small" :type="statusType(ap.status)">{{ statusLabel(ap.status) }}</NTag>
                <NTag v-if="ap.outcome" size="small">{{ outcomeLabel(ap.outcome) }}</NTag>
                <NTag size="small" :bordered="false">{{ channelLabel(ap.initial_channel) }}</NTag>
              </NSpace>
            </div>
            <div class="appeal-row-meta">
              <span>Клиент: {{ ap.contractor_name || 'не указан' }}</span>
              <span>Телефон: {{ ap.phone || '—' }}</span>
              <span>Ответственный: {{ ap.responsible_name || 'не назначен' }}</span>
              <span
                >Звонков: {{ ap.calls_count ?? 0 }} · Заявок: {{ ap.applications_count ?? 0 }} · Актов:
                {{ ap.certificates_count ?? 0 }}</span
              >
            </div>
          </NCard>
        </div>
      </NTabPane>

      <NTabPane v-if="auth.hasPerm('crm.application.create')" name="intake" tab="Входящие заявки">
        <NEmpty v-if="!pending.length" description="Нет заявок без обращения" />
        <NCard
          v-for="item in pending"
          :key="item.id"
          :title="item.client + ' · ' + new Date(item.payload.plan_datetime_from).toLocaleString('ru-RU')"
        >
          <p>{{ item.payload.comment }}</p>
          <AppealPicker v-model="choices[item.id]" :contractor="item.payload.contractor_id" />
          <NInput
            v-if="!choices[item.id]"
            v-model:value="topics[item.id]"
            placeholder="Или укажите тему нового обращения"
          />
          <NButton :disabled="!choices[item.id] && !topics[item.id]?.trim()" @click="resolve(item)"
            >Создать рабочую заявку</NButton
          >
        </NCard>
      </NTabPane>
      <NTabPane v-if="auth.hasPerm('crm.call.view')" name="triage" :tab="`На разбор (${triageTotal})`">
        <NSelect
          v-model:value="excluded"
          :options="['Спам', 'Ошибка номера', 'Внутренний звонок'].map((value) => ({ value, label: value }))"
        />
        <div v-if="triageCalls.length === 0">
          <NEmpty description="Очередь разбора пуста" />
        </div>
        <div v-else class="appeals-list">
          <NCard v-for="cl in triageCalls" :key="cl.id" size="small">
            <div class="appeal-row-top">
              <div>
                <strong>Звонок #{{ cl.id }}</strong> · {{ cl.caller_phone || cl.callee_phone || '—' }}
                <span style="margin-left: 8px; opacity: 0.7">{{ cl.direction }} / {{ cl.status }}</span>
              </div>
              <NSpace>
                <NButton size="tiny" @click="operation('calls/callback', { to_number: cl.caller_phone })"
                  >Перезвонить</NButton
                >
                <NButton
                  v-if="auth.hasPerm('crm.call.update')"
                  size="tiny"
                  type="warning"
                  ghost
                  @click="excludeCallSpam(cl.id)"
                  >Исключить</NButton
                >
              </NSpace>
            </div>
            <AppealLink :call="cl" :contractor="cl.contractor_id" @linked="loadTriage" />
          </NCard>
        </div>
      </NTabPane>

      <NTabPane v-if="auth.hasPerm('crm.appeal.report')" name="report" tab="Отчёт и воронка">
        <NSpace v-if="report" size="large" wrap style="margin-bottom: 16px">
          <NStatistic label="Всего обращений" :value="report.total_appeals" />
          <NStatistic label="С заявкой" :value="report.with_application" />
          <NStatistic label="С выполнением (акт)" :value="report.with_completed_cert" />
          <NStatistic label="Конверсия в заявку" :value="conversionText" />
          <NStatistic label="Уникальных звонков" :value="report.unique_calls_count" />
          <NStatistic label="Сумма по актам" :value="`${report.total_amount.toFixed(2)} ₽`" />
        </NSpace>
        <NButton size="small" @click="loadReport">Обновить отчёт</NButton>
        <NButton tag="a" :href="'/api/v1/crm/appeals/report/export.csv?' + query()">Скачать CSV</NButton>
        <template v-if="report">
          <h4>Закрыто без заявки</h4>
          <p v-for="(n, key) in report.closed_without_app_by_loss" :key="key">
            {{ lossReasonOptions.find((x) => x.value === key)?.label || outcomeLabel(String(key)) }} · {{ n }}
          </p>
          <p v-for="r in report.rows" :key="r.appeal_id">
            <NButton text @click="openDetail(r.appeal_id)"
              >№{{ r.appeal_id }} · {{ r.subject }} · {{ r.total_amount }} ₽</NButton
            >
          </p>
        </template>
      </NTabPane>
    </NTabs>

    <NModal v-model:show="createModal" preset="card" title="Новое обращение клиента" style="max-width: 560px">
      <NForm label-placement="top">
        <NFormItem label="Дата первого контакта"><input type="datetime-local" v-model="startDate" /></NFormItem>
        <NFormItem label="Направление"
          ><NInput v-model:value="createForm.direction" placeholder="Требует уточнения"
        /></NFormItem>
        <NFormItem label="Тема обращения">
          <NInput v-model:value="createForm.subject" placeholder="Например: Ремонт котла Baxi" />
        </NFormItem>
        <NFormItem label="Телефон">
          <NInput v-model:value="createForm.phone" placeholder="+7..." />
        </NFormItem>
        <NFormItem label="Инициатива">
          <NSelect v-model:value="createForm.initiative" :options="initiativeOptions" />
        </NFormItem>
        <NFormItem label="Первый канал">
          <NSelect v-model:value="createForm.initial_channel" :options="channelOptions" />
        </NFormItem>
        <NFormItem label="Описание">
          <NInput v-model:value="createForm.description" type="textarea" :rows="3" />
        </NFormItem>
        <NSpace justify="end">
          <NButton @click="createModal = false">Отмена</NButton>
          <NButton type="primary" :disabled="!startDate || !createForm.subject.trim()" @click="submitCreate"
            >Создать</NButton
          >
        </NSpace>
      </NForm>
    </NModal>

    <NDrawer v-model:show="detailDrawer" width="min(640px, 100vw)" placement="right">
      <NDrawerContent v-if="detail" :title="`Обращение #${detail.id} — ${detail.subject || 'Без темы'}`" closable>
        <NSpace style="margin-bottom: 12px" wrap>
          <NTag :type="statusType(detail.status)">{{ statusLabel(detail.status) }}</NTag>
          <NTag v-if="detail.outcome">{{ outcomeLabel(detail.outcome) }}</NTag>
          <NTag :bordered="false">Канал: {{ channelLabel(detail.initial_channel) }}</NTag>
        </NSpace>

        <NSpace style="margin-bottom: 16px" wrap>
          <NButton
            v-if="detail.status === 'new' && auth.hasPerm('crm.appeal.update')"
            size="small"
            type="primary"
            @click="takeAppeal"
          >
            Взять в работу
          </NButton>
          <NButton
            v-if="detail.status !== 'closed' && auth.hasPerm('crm.appeal.close')"
            size="small"
            type="success"
            @click="openCloseModal"
          >
            Закрыть
          </NButton>
          <NButton
            v-if="detail.status === 'closed' && auth.hasPerm('crm.appeal.reopen')"
            size="small"
            type="warning"
            @click="
              reopenReason = '';
              reopenModal = true
            "
          >
            Переоткрыть (гарантия)
          </NButton>
        </NSpace>

        <NButton v-if="auth.hasPerm('crm.appeal.update')" @click="editCard">Изменить карточку</NButton>
        <NModal
          v-model:show="editing"
          preset="card"
          title="Редактирование обращения"
          style="width: min(520px, 96vw)"
        >
          <NForm label-placement="top">
            <NFormItem label="Тема"><NInput v-model:value="form.subject" /></NFormItem>
            <NFormItem label="Направление"><NInput v-model:value="form.direction" /></NFormItem>
            <NFormItem label="Описание"><NInput type="textarea" v-model:value="form.description" /></NFormItem>
            <NFormItem label="Следующее действие"><NInput v-model:value="form.next_action" /></NFormItem>
            <NFormItem label="Срок"><input type="datetime-local" v-model="form.due" /></NFormItem>
            <NButton type="primary" @click="saveCard">Сохранить</NButton>
          </NForm></NModal
        >
        <p v-if="detail.next_action">
          {{ detail.next_action }}
          {{ detail.next_action_due_at ? new Date(detail.next_action_due_at).toLocaleString('ru-RU') : '' }}
        </p>
        <p><strong>Телефон:</strong> {{ detail.phone || '—' }}</p>
        <p><strong>Клиент:</strong> {{ detail.contractor_name || '—' }}</p>
        <p><strong>Ответственный:</strong> {{ detail.responsible_name || '—' }}</p>
        <p v-if="detail.description"><strong>Описание:</strong> {{ detail.description }}</p>

        <p>
          {{ detail.address_text }} · {{ detail.equipment_name }} · {{ channelLabel(detail.initial_channel) }} ·
          {{ initiativeOptions.find((i) => i.value === detail?.initiative)?.label }}
        </p>
        <p v-if="detail.outcome">
          {{ outcomeLabel(detail.outcome) }} · {{ detail.loss_reason }} {{ detail.loss_comment }}
        </p>
        <NButton
          v-if="detail.status !== 'closed' && auth.hasPerm('crm.application.create')"
          @click="
            router.push({
              path: '/crm/calendar',
              query: {
                appealId: detail.id,
                createContractorId: detail.contractor_id,
                addressId: detail.address_id,
              },
            })
          "
          >Создать заявку</NButton
        >
        <h4>Хронология</h4>
        <NTimeline>
          <NTimelineItem
            v-for="(item, i) in timeline"
            :key="i"
            :time="new Date(item.date).toLocaleString('ru-RU')"
          >
            <a v-if="item.url.startsWith('http')" :href="item.url" target="_blank" rel="noopener noreferrer">{{item.label}}</a>
            <RouterLink v-else-if="item.url" :to="item.url">{{ item.label }}</RouterLink
            ><span v-else>{{ item.label }}</span>
          </NTimelineItem>
        </NTimeline>
        <details v-if="auth.hasPerm('crm.appeal.update')">
          <summary>Добавить контакт</summary>
          <NSelect
            v-model:value="newContact.source"
            :options="channelOptions.filter((c) => c.value !== 'phone')"
          />
          <NInput v-model:value="newContact.external_id" placeholder="ID в источнике" />
          <NInput v-model:value="contactURL" placeholder="Ссылка на исходный контакт"/>
          <NInput v-model:value="newContact.summary" placeholder="Что сообщил клиент" />
          <NButton :disabled="!newContact.summary.trim()" @click="addContact">Сохранить контакт</NButton>
        </details>
        <details v-if="auth.hasPerm('crm.appeal.relink')">
          <summary>Исправить связь</summary>
          <AppealPicker v-model="moveTo" />
          <NInput v-model:value="moveReason" placeholder="Причина переноса" />
          <NSpace v-if="moveTo && moveReason.trim()">
            <NButton v-for="c in detail.calls" :key="'c' + c.id" @click="move('call', c.id)"
              >Перенести звонок №{{ c.id }}</NButton
            >
            <NButton v-for="a in detail.applications" :key="'a' + a.id" @click="move('application', a.id)"
              >Перенести заявку №{{ a.id }}</NButton
            >
          </NSpace>
        </details>
        <h4 style="margin-top: 16px">История и аудит</h4>
        <NTimeline>
          <NTimelineItem
            v-for="ev in detail.events"
            :key="ev.id"
            :title="ev.action"
            :content="ev.reason || ev.actor_name || ev.actor_source"
            :time="new Date(ev.created_at).toLocaleString('ru-RU')"
          />
        </NTimeline>
      </NDrawerContent>
    </NDrawer>

    <NModal
      v-model:show="closeModal"
      preset="card"
      title="Закрытие обращения"
      style="max-width: 460px"
      @after-leave="resetCloseForm"
    >
      <NForm label-placement="top">
        <NFormItem label="Итог">
          <NSelect :value="closeForm.outcome" :options="outcomeOptions" @update:value="onCloseOutcomeChange" />
        </NFormItem>
        <NFormItem v-if="closeForm.outcome === 'not_completed'" label="Причина отказа">
          <NSelect v-model:value="closeForm.loss_reason" :options="lossReasonOptions" />
        </NFormItem>
        <NFormItem label="Комментарий">
          <NInput v-model:value="closeForm.loss_comment" type="textarea" :rows="2" />
        </NFormItem>
        <NSpace justify="end">
          <NButton
            @click="
              closeModal = false;
              resetCloseForm()
            "
            >Отмена</NButton
          >
          <NButton type="primary" @click="submitClose">Закрыть обращение</NButton>
        </NSpace>
      </NForm>
    </NModal>

    <NModal
      v-model:show="reopenModal"
      preset="card"
      title="Переоткрытие обращения (гарантия / доделка)"
      style="max-width: 460px"
    >
      <NForm label-placement="top">
        <NFormItem label="Причина переоткрытия">
          <NInput
            v-model:value="reopenReason"
            type="textarea"
            :rows="3"
            placeholder="Опишите причину возврата в работу"
          />
        </NFormItem>
        <NSpace justify="end">
          <NButton
            @click="
              reopenReason = '';
              reopenModal = false
            "
            >Отмена</NButton
          >
          <NButton type="warning" @click="submitReopen">Вернуть в работу</NButton>
        </NSpace>
      </NForm>
    </NModal>
  </div>
</template>

<style scoped>
.appeals-page {
  padding: 16px;
}
.appeals-header {
  display: flex;
  align-items: center;
  justify-content: space-between;
  margin-bottom: 12px;
}
.filters-card {
  margin-bottom: 12px;
}
.appeals-list {
  display: flex;
  flex-direction: column;
  gap: 8px;
}
.appeal-row {
  cursor: pointer;
}
.appeal-row-top {
  display: flex;
  justify-content: space-between;
  align-items: center;
  gap: 8px;
  flex-wrap: wrap;
}
.appeal-row-meta {
  display: flex;
  gap: 16px;
  flex-wrap: wrap;
  margin-top: 6px;
  font-size: 12px;
  opacity: 0.8;
}
</style>
