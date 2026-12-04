<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { NAlert, NButton, NDatePicker, NForm, NFormItem, NInput, NModal, NSelect, NSpace, useMessage } from 'naive-ui'
import { ApiError, requestJSON } from '@/shared/api/http'
import { createAssignment, updateAssignment } from '@/shared/api/assignments'
import { ASSIGNMENT_PRIORITIES, firstLineTitle } from '@/shared/utils/assignments'
import { useAuthStore } from '@/stores/auth'
import { useAssignmentsStore } from '@/stores/assignments'
import type { AssignmentPriority, UserBrief } from '@/shared/types/domain'

// Быстрая постановка задачи из шапки на любом экране и правка условий автором или руководителем.
const auth = useAuthStore()
const store = useAssignmentsStore()
const message = useMessage()

const text = ref('')
const assignee = ref<number | null>(null)
const priority = ref<AssignmentPriority>(2)
const deadline = ref<number | null>(null)
const remindAt = ref<number | null>(null)
const saving = ref(false)
const error = ref('')
const users = ref<UserBrief[]>([])

const isEdit = computed(() => store.editing !== null)
const myId = computed(() => auth.user?.id ?? 0)
const autoTitle = computed(() => firstLineTitle(text.value))
const userOptions = computed(() =>
  users.value
    .filter((u) => u.active !== false)
    .map((u) => ({ label: u.id === myId.value ? `${u.full_name || u.username} (я)` : u.full_name || u.username, value: u.id }))
)

async function loadUsers() {
  if (users.value.length) return
  try {
    users.value = (await requestJSON<UserBrief[]>('/api/v1/users')) ?? []
  } catch {
    users.value = []
  }
}

watch(
  () => store.formOpen,
  (open) => {
    if (!open) return
    error.value = ''
    void loadUsers()
    const a = store.editing
    if (a) {
      // Форма работает одним полем: название — первая строка текста, как при постановке.
      text.value = a.description || a.title
      assignee.value = a.assigned_user_id
      priority.value = a.priority
      deadline.value = a.deadline ? new Date(a.deadline).getTime() : null
      remindAt.value = a.remind_at ? new Date(a.remind_at).getTime() : null
    } else {
      text.value = ''
      assignee.value = null
      priority.value = 2
      deadline.value = null
      remindAt.value = null
    }
  }
)

function close() {
  store.formOpen = false
  store.editing = null
}

async function submit() {
  if (!text.value.trim()) {
    error.value = 'Введите текст задачи'
    return
  }
  if (deadline.value && remindAt.value && remindAt.value > deadline.value) {
    error.value = 'Напоминание не может быть позже срока'
    return
  }
  saving.value = true
  error.value = ''
  const input = {
    description: text.value.trim(),
    // При правке пустое поле не переназначает задачу: остаётся прежний исполнитель.
    assigned_user_id: assignee.value ?? store.editing?.assigned_user_id ?? myId.value,
    priority: priority.value,
    deadline: deadline.value ? new Date(deadline.value).toISOString() : null,
    remind_at: remindAt.value ? new Date(remindAt.value).toISOString() : null
  }
  try {
    const saved = store.editing ? await updateAssignment(store.editing.id, input) : await createAssignment(input)
    message.success(isEdit.value ? `Задача №${saved.id} сохранена` : `Задача №${saved.id} поставлена`)
    store.changed()
    close()
  } catch (err) {
    error.value = err instanceof ApiError ? err.message : 'Не удалось сохранить задачу'
  } finally {
    saving.value = false
  }
}

function onKeydown(e: KeyboardEvent) {
  if (e.key === 'Enter' && (e.ctrlKey || e.metaKey)) {
    e.preventDefault()
    void submit()
  }
}
</script>

<template>
  <NModal
    :show="store.formOpen"
    preset="card"
    :title="isEdit ? `Задача №${store.editing?.id}` : 'Новая задача'"
    style="width: 520px"
    @update:show="(v: boolean) => (v ? null : close())"
  >
    <div @keydown="onKeydown">
      <NAlert v-if="error" type="error" style="margin-bottom: 10px">{{ error }}</NAlert>
      <NForm label-placement="top" :show-feedback="false">
        <NFormItem label="Что сделать">
          <NInput
            v-model:value="text"
            type="textarea"
            :autosize="{ minRows: 3, maxRows: 8 }"
            placeholder="Первая строка станет названием задачи"
            autofocus
            data-test="assignment-text"
          />
        </NFormItem>
        <div v-if="autoTitle" class="hint">Название: {{ autoTitle }}</div>

        <NFormItem label="Кому" style="margin-top: 10px">
          <div style="display: flex; gap: 8px; width: 100%">
            <NSelect
              v-model:value="assignee"
              :options="userOptions"
              filterable
              :clearable="!isEdit"
              placeholder="Поиск по ФИО (по умолчанию — себе)"
              data-test="assignment-assignee"
            />
            <NButton secondary @click="assignee = myId">Себе</NButton>
          </div>
        </NFormItem>

        <NFormItem label="Срочность" style="margin-top: 10px">
          <div class="priority-row">
            <button
              v-for="p in ASSIGNMENT_PRIORITIES"
              :key="p.value"
              type="button"
              class="priority-btn"
              :class="{ active: priority === p.value }"
              :style="{ '--accent': p.color }"
              :data-test="`priority-${p.value}`"
              @click="priority = p.value"
            >
              <span class="dot" />{{ p.label }}
            </button>
          </div>
        </NFormItem>

        <div style="display: flex; gap: 10px; margin-top: 10px">
          <NFormItem label="Срок (необязательно)" style="flex: 1">
            <NDatePicker v-model:value="deadline" type="datetime" clearable format="dd.MM.yyyy HH:mm" style="width: 100%" />
          </NFormItem>
          <NFormItem label="Напомнить" style="flex: 1">
            <NDatePicker v-model:value="remindAt" type="datetime" clearable format="dd.MM.yyyy HH:mm" style="width: 100%" />
          </NFormItem>
        </div>
      </NForm>
      <NSpace justify="space-between" align="center" style="margin-top: 14px">
        <span class="hint">Ctrl+Enter — {{ isEdit ? 'сохранить' : 'поставить' }}</span>
        <NSpace>
          <NButton @click="close">Отмена</NButton>
          <NButton type="primary" :loading="saving" data-test="assignment-submit" @click="submit">
            {{ isEdit ? 'Сохранить' : 'Поставить' }}
          </NButton>
        </NSpace>
      </NSpace>
    </div>
  </NModal>
</template>

<style scoped>
.hint {
  font-size: 12px;
  color: #64748b;
}
.priority-row {
  display: flex;
  gap: 8px;
  flex-wrap: wrap;
}
.priority-btn {
  display: inline-flex;
  align-items: center;
  gap: 6px;
  padding: 6px 12px;
  border-radius: 6px;
  border: 1px solid #e2e8f0;
  background: #fff;
  cursor: pointer;
  font-size: 13px;
  color: #334155;
}
.priority-btn.active {
  border-color: var(--accent);
  box-shadow: 0 0 0 1px var(--accent);
  color: #0f172a;
  font-weight: 600;
}
.priority-btn .dot {
  width: 10px;
  height: 10px;
  border-radius: 50%;
  background: var(--accent);
}
</style>
