<script setup lang="ts">
import { computed, onMounted, reactive, ref } from 'vue'
import { useRouter } from 'vue-router'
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
  useMessage
} from 'naive-ui'
import { requestJSON } from '@/shared/api/http'
import { useAuthStore } from '@/stores/auth'
import type { Appeal, AppealDetail, AppealReport, CallRecord } from '@/shared/types/domain'

const auth = useAuthStore()
const router = useRouter()
const message = useMessage()

const activeTab = ref<'list' | 'triage' | 'report'>('list')
const loading = ref(false)
const items = ref<Appeal[]>([])
const total = ref(0)

const filters = reactive({
  q: '',
  status: null as string | null,
  initiative: null as string | null,
  initial_channel: null as string | null,
  outcome: null as string | null
})

const statusOptions = [
  { label: 'Новое', value: 'new' },
  { label: 'В работе', value: 'in_progress' },
  { label: 'Закрыто', value: 'closed' }
]

const initiativeOptions = [
  { label: 'Клиент', value: 'client' },
  { label: 'Компания', value: 'company' }
]

const channelOptions = [
  { label: 'Телефон', value: 'phone' },
  { label: 'Сайт', value: 'site' },
  { label: 'Авито', value: 'avito' },
  { label: 'ВК', value: 'vk' },
  { label: 'Чат', value: 'chat' },
  { label: 'Личный визит', value: 'visit' },
  { label: 'Другое', value: 'other' }
]

const outcomeOptions = [
  { label: 'Выполнено', value: 'completed' },
  { label: 'Консультация', value: 'consultation' },
  { label: 'Не дошло до выполнения', value: 'not_completed' },
  { label: 'Не удалось связаться', value: 'no_contact' }
]

const lossReasonOptions = [
  { label: 'Цена', value: 'price' },
  { label: 'Неподходящее время', value: 'time' },
  { label: 'Территория вне обслуживания', value: 'territory' },
  { label: 'Отказ клиента', value: 'client_refusal' },
  { label: 'Другое', value: 'other' }
]

const statusLabel = (s: string) =>
  ({ new: 'Новое', in_progress: 'В работе', closed: 'Закрыто' }[s] ?? s)
const statusType = (s: string): 'info' | 'warning' | 'success' | 'default' =>
  ({ new: 'info', in_progress: 'warning', closed: 'success' }[s] as 'info' | 'warning' | 'success') ?? 'default'
const outcomeLabel = (o: string) =>
  ({
    completed: 'Выполнено',
    consultation: 'Консультация',
    not_completed: 'Не дошло до выполнения',
    no_contact: 'Не удалось связаться'
  }[o] ?? '—')
const channelLabel = (c: string) =>
  channelOptions.find((o) => o.value === c)?.label ?? c

async function loadAppeals() {
  loading.value = true
  try {
    const qs = new URLSearchParams()
    if (filters.q.trim()) qs.set('q', filters.q.trim())
    if (filters.status) qs.set('status', filters.status)
    if (filters.initiative) qs.set('initiative', filters.initiative)
    if (filters.initial_channel) qs.set('initial_channel', filters.initial_channel)
    if (filters.outcome) qs.set('outcome', filters.outcome)
    const res = await requestJSON<{ items: Appeal[]; total: number }>(`/api/v1/crm/appeals?${qs.toString()}`)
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
  initiative: 'client',
  initial_channel: 'phone',
  next_action: ''
})

async function submitCreate() {
  try {
    const created = await requestJSON<Appeal>('/api/v1/crm/appeals', {
      method: 'POST',
      body: JSON.stringify(createForm)
    })
    createModal.value = false
    Object.assign(createForm, {
      phone: '',
      subject: '',
      description: '',
      direction: '',
      initiative: 'client',
      initial_channel: 'phone',
      next_action: ''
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
      body: JSON.stringify({ version: detail.value.version })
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
        version: detail.value.version
      })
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
      body: JSON.stringify({ reason: reopenReason.value, version: detail.value.version })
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

function goCreateApplication() {
  if (!detail.value) return
  router.push({ path: '/crm/calendar', query: { appeal_id: String(detail.value.id) } })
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
      body: JSON.stringify({ triage_status: 'excluded', triage_reason: 'Спам / ошибка номера' })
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
    report.value = await requestJSON<AppealReport>('/api/v1/crm/appeals/report')
  } catch (e: unknown) {
    message.error(e instanceof Error ? e.message : 'Ошибка загрузки отчёта')
  }
}

onMounted(() => {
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

    <NTabs v-model:value="activeTab" type="line">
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
            <NSelect v-model:value="filters.status" :options="statusOptions" clearable placeholder="Статус" style="width: 150px" />
            <NSelect v-model:value="filters.initiative" :options="initiativeOptions" clearable placeholder="Инициатива" style="width: 140px" />
            <NSelect v-model:value="filters.initial_channel" :options="channelOptions" clearable placeholder="Канал" style="width: 150px" />
            <NSelect v-model:value="filters.outcome" :options="outcomeOptions" clearable placeholder="Итог" style="width: 190px" />
            <NButton type="primary" ghost :loading="loading" @click="loadAppeals">Найти</NButton>
          </NSpace>
        </NCard>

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
              <span>Звонков: {{ ap.calls_count ?? 0 }} · Заявок: {{ ap.applications_count ?? 0 }} · Актов: {{ ap.certificates_count ?? 0 }}</span>
            </div>
          </NCard>
        </div>
      </NTabPane>

      <NTabPane v-if="auth.hasPerm('crm.call.view')" name="triage" :tab="`На разбор (${triageTotal})`">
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
                <NButton size="tiny" type="warning" ghost @click="excludeCallSpam(cl.id)">Спам / исключить</NButton>
              </NSpace>
            </div>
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
      </NTabPane>
    </NTabs>

    <NModal v-model:show="createModal" preset="card" title="Новое обращение клиента" style="max-width: 560px">
      <NForm label-placement="top">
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
          <NButton type="primary" @click="submitCreate">Создать</NButton>
        </NSpace>
      </NForm>
    </NModal>

    <NDrawer v-model:show="detailDrawer" :width="640" placement="right">
      <NDrawerContent v-if="detail" :title="`Обращение #${detail.id} — ${detail.subject || 'Без темы'}`" closable>
        <NSpace style="margin-bottom: 12px" wrap>
          <NTag :type="statusType(detail.status)">{{ statusLabel(detail.status) }}</NTag>
          <NTag v-if="detail.outcome">{{ outcomeLabel(detail.outcome) }}</NTag>
          <NTag :bordered="false">Канал: {{ channelLabel(detail.initial_channel) }}</NTag>
        </NSpace>

        <NSpace style="margin-bottom: 16px" wrap>
          <NButton v-if="detail.status === 'new' && auth.hasPerm('crm.appeal.update')" size="small" type="primary" @click="takeAppeal">
            Взять в работу
          </NButton>
          <NButton v-if="detail.status !== 'closed' && auth.hasPerm('crm.appeal.close')" size="small" type="success" @click="openCloseModal">
            Закрыть
          </NButton>
          <NButton v-if="detail.status === 'closed' && auth.hasPerm('crm.appeal.reopen')" size="small" type="warning" @click="reopenModal = true">
            Переоткрыть (гарантия)
          </NButton>
          <NButton v-if="auth.hasPerm('crm.application.create')" size="small" ghost @click="goCreateApplication">
            Создать заявку в календаре
          </NButton>
        </NSpace>

        <p><strong>Телефон:</strong> {{ detail.phone || '—' }}</p>
        <p><strong>Клиент:</strong> {{ detail.contractor_name || '—' }}</p>
        <p><strong>Ответственный:</strong> {{ detail.responsible_name || '—' }}</p>
        <p v-if="detail.description"><strong>Описание:</strong> {{ detail.description }}</p>

        <h4 style="margin-top: 16px">Связанные сущности</h4>
        <p>
          Звонков: {{ detail.calls.length }} · Заявок: {{ detail.applications.length }} ·
          Актов: {{ detail.certificates.length }} · Задач: {{ detail.tasks.length }}
        </p>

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

    <NModal v-model:show="closeModal" preset="card" title="Закрытие обращения" style="max-width: 460px" @after-leave="resetCloseForm">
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
          <NButton @click="closeModal = false; resetCloseForm()">Отмена</NButton>
          <NButton type="primary" @click="submitClose">Закрыть обращение</NButton>
        </NSpace>
      </NForm>
    </NModal>

    <NModal v-model:show="reopenModal" preset="card" title="Переоткрытие обращения (гарантия / доделка)" style="max-width: 460px">
      <NForm label-placement="top">
        <NFormItem label="Причина переоткрытия">
          <NInput v-model:value="reopenReason" type="textarea" :rows="3" placeholder="Опишите причину возврата в работу" />
        </NFormItem>
        <NSpace justify="end">
          <NButton @click="reopenModal = false">Отмена</NButton>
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
