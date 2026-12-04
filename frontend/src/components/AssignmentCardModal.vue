<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { NAlert, NButton, NInput, NModal, NPopconfirm, NSpace, NSpin, NTag, useMessage } from 'naive-ui'
import { ApiError } from '@/shared/api/http'
import { completeAssignment, deleteAssignment, getAssignment, startAssignment } from '@/shared/api/assignments'
import { assignmentStatusLabel, assignmentStatusTag, deadlineState, priorityMeta } from '@/shared/utils/assignments'
import { formatDateTime } from '@/shared/utils/format'
import { useAuthStore } from '@/stores/auth'
import { useAssignmentsStore } from '@/stores/assignments'
import type { Assignment } from '@/shared/types/domain'

// Мини-карточка задачи поверх любого экрана: чтение и смена статуса исполнителем.
const auth = useAuthStore()
const store = useAssignmentsStore()
const message = useMessage()

const item = ref<Assignment | null>(null)
const loading = ref(false)
const busy = ref(false)
const error = ref('')
const result = ref('')

const show = computed(() => store.cardId !== null)
const myId = computed(() => auth.user?.id ?? 0)
const isAssignee = computed(() => item.value?.assigned_user_id === myId.value)
const canEdit = computed(
  () =>
    !!item.value &&
    item.value.status !== 3 &&
    (item.value.created_by === myId.value || auth.hasPerm('crm.assignment.manage'))
)
const canDelete = computed(
  () =>
    !!item.value &&
    (auth.hasPerm('crm.assignment.manage') || (item.value.created_by === myId.value && item.value.status === 1))
)
const prio = computed(() => priorityMeta(item.value?.priority ?? 2))
const due = computed(() => (item.value ? deadlineState(item.value) : null))

async function load(id: number) {
  loading.value = true
  error.value = ''
  result.value = ''
  try {
    item.value = await getAssignment(id)
  } catch (err) {
    item.value = null
    error.value = err instanceof ApiError ? err.message : 'Не удалось открыть задачу'
  } finally {
    loading.value = false
  }
}

watch(
  () => store.cardId,
  (id) => {
    if (id) void load(id)
  },
  { immediate: true }
)

// Если задачу изменили в другом окне или по WS — перечитываем открытую карточку.
watch(
  () => store.revision,
  () => {
    if (store.cardId && !busy.value) void load(store.cardId)
  }
)

async function run(action: () => Promise<Assignment | void>, okText: string) {
  busy.value = true
  error.value = ''
  try {
    const out = await action()
    if (out) item.value = out
    message.success(okText)
    store.changed()
  } catch (err) {
    error.value = err instanceof ApiError ? err.message : 'Не удалось выполнить действие'
  } finally {
    busy.value = false
  }
}

function start() {
  if (item.value) void run(() => startAssignment(item.value!.id), 'Задача взята в работу')
}

function complete() {
  if (item.value && result.value.trim()) {
    void run(() => completeAssignment(item.value!.id, result.value.trim()), 'Задача выполнена')
  }
}

async function remove() {
  if (!item.value) return
  await run(() => deleteAssignment(item.value!.id), 'Задача удалена')
  if (!error.value) store.closeCard()
}

function edit() {
  if (!item.value) return
  store.openForm(item.value)
  store.closeCard()
}
</script>

<template>
  <NModal
    :show="show"
    preset="card"
    style="width: 520px"
    :title="item ? `Задача №${item.id}` : 'Задача'"
    @update:show="(v: boolean) => (v ? null : store.closeCard())"
  >
    <NSpin :show="loading">
      <NAlert v-if="error" type="error" style="margin-bottom: 10px">{{ error }}</NAlert>
      <div v-if="item" class="card" :style="{ borderLeftColor: prio.color }">
        <NSpace align="center" :size="6" style="margin-bottom: 6px">
          <NTag size="small" :type="prio.tag" round>{{ prio.label }}</NTag>
          <NTag size="small" :type="assignmentStatusTag(item.status)">{{ assignmentStatusLabel(item.status) }}</NTag>
          <NTag v-if="due" size="small" :type="due.type">{{ due.text }}</NTag>
        </NSpace>
        <div class="title">{{ item.title }}</div>
        <div v-if="item.description && item.description !== item.title" class="description">{{ item.description }}</div>

        <dl class="meta">
          <dt>Поставил</dt>
          <dd>{{ item.created_by_name || '—' }} · {{ formatDateTime(item.created_at) }}</dd>
          <dt>Исполнитель</dt>
          <dd>{{ item.assigned_name || '—' }}</dd>
          <dt>Срок</dt>
          <dd>{{ item.deadline ? formatDateTime(item.deadline) : 'не задан' }}</dd>
          <template v-if="item.remind_at">
            <dt>Напоминание</dt>
            <dd>{{ formatDateTime(item.remind_at) }}{{ item.reminded_at ? ' · отправлено' : '' }}</dd>
          </template>
          <template v-if="item.started_at">
            <dt>Взята в работу</dt>
            <dd>{{ formatDateTime(item.started_at) }}</dd>
          </template>
        </dl>

        <template v-if="item.status === 3">
          <div class="result">
            <div class="result-label">Результат</div>
            <div class="result-text">{{ item.result }}</div>
            <div class="stamp">
              Выполнено {{ formatDateTime(item.completed_at) }}
              <NTag v-if="due" size="small" :type="due.type" style="margin-left: 6px">{{ due.text }}</NTag>
            </div>
          </div>
        </template>

        <template v-else-if="isAssignee">
          <NButton
            v-if="item.status === 1"
            type="primary"
            size="large"
            block
            :loading="busy"
            data-test="assignment-start"
            @click="start"
          >
            Взять в работу
          </NButton>
          <template v-else>
            <NInput
              v-model:value="result"
              type="textarea"
              :autosize="{ minRows: 3, maxRows: 8 }"
              placeholder="Результат выполнения: что сделано, чем закончилось"
              data-test="assignment-result"
            />
            <NButton
              type="success"
              size="large"
              block
              style="margin-top: 8px"
              :disabled="!result.trim()"
              :loading="busy"
              data-test="assignment-complete"
              @click="complete"
            >
              Выполнено
            </NButton>
          </template>
        </template>

        <NSpace v-if="canEdit || canDelete" justify="end" style="margin-top: 12px">
          <NButton v-if="canEdit" size="small" secondary @click="edit">Изменить</NButton>
          <NPopconfirm v-if="canDelete" positive-text="Удалить" negative-text="Отмена" @positive-click="remove">
            <template #trigger>
              <NButton size="small" type="error" secondary>Удалить</NButton>
            </template>
            Удалить задачу №{{ item.id }}?
          </NPopconfirm>
        </NSpace>
      </div>
    </NSpin>
  </NModal>
</template>

<style scoped>
.card {
  border-left: 4px solid #d97706;
  padding-left: 12px;
}
.title {
  font-size: 16px;
  font-weight: 600;
  margin-bottom: 4px;
}
.description {
  white-space: pre-wrap;
  font-size: 14px;
  color: #334155;
  margin-bottom: 8px;
}
.meta {
  display: grid;
  grid-template-columns: 130px 1fr;
  gap: 4px 8px;
  font-size: 13px;
  margin: 10px 0 14px;
}
.meta dt {
  color: #64748b;
}
.meta dd {
  margin: 0;
}
.result {
  background: #f8fafc;
  border-radius: 6px;
  padding: 10px 12px;
}
.result-label {
  font-size: 12px;
  color: #64748b;
}
.result-text {
  white-space: pre-wrap;
  margin: 4px 0 8px;
}
.stamp {
  font-size: 13px;
  font-weight: 600;
  color: #0f172a;
}
</style>
