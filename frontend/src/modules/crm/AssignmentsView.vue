<script setup lang="ts">
import { computed, h, onMounted, ref, watch } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import {
  NAlert,
  NButton,
  NCard,
  NDataTable,
  NDatePicker,
  NInput,
  NRadioButton,
  NRadioGroup,
  NSelect,
  NSpace,
  NSwitch,
  NTag,
  type DataTableColumns
} from 'naive-ui'
import { ApiError, requestJSON } from '@/shared/api/http'
import { listAssignments, type AssignmentQuery } from '@/shared/api/assignments'
import { formatDateTime } from '@/shared/utils/format'
import {
  ASSIGNMENT_PRIORITIES,
  ASSIGNMENT_STATUSES,
  assignmentStatusLabel,
  assignmentStatusTag,
  deadlineState,
  priorityMeta
} from '@/shared/utils/assignments'
import { useAuthStore } from '@/stores/auth'
import { useAssignmentsStore } from '@/stores/assignments'
import type { Assignment, UserBrief } from '@/shared/types/domain'

type Scope = 'open' | 'done' | 'all'

const auth = useAuthStore()
const store = useAssignmentsStore()
const route = useRoute()
const router = useRouter()

// Руководитель видит журнал всех задач и фильтры по людям; исполнитель — только свои задачи.
const isManager = computed(() => auth.hasPerm('crm.assignment.view_all'))
const canCreate = computed(() => auth.hasPerm('crm.assignment.create'))

const scope = ref<Scope>((route.query.scope as Scope) || 'open')
const search = ref('')
const statuses = ref<number[]>([])
const priorities = ref<number[]>(route.query.urgent === '1' ? [3] : [])
const assignee = ref<number | null>(route.query.assignee ? Number(route.query.assignee) : null)
const author = ref<number | null>(null)
const onlyLate = ref(route.query.late === '1')
const dateBy = ref<'created' | 'deadline' | 'completed'>('created')
const period = ref<[number, number] | null>(null)

// Журнал грузится страницами с сервера: в «Все» и «Выполнены» со временем накапливаются тысячи задач.
const PAGE_SIZE = 200
const items = ref<Assignment[]>([])
const hasMore = ref(false)
const loadingMore = ref(false)
const loading = ref(false)
const error = ref('')
const users = ref<UserBrief[]>([])

const userOptions = computed(() =>
  users.value.map((u) => ({ label: u.full_name || u.username, value: u.id }))
)
const statusOptions = computed(() =>
  ASSIGNMENT_STATUSES.filter((s) => (scope.value === 'open' ? s.value !== 3 : scope.value === 'done' ? s.value === 3 : true)).map(
    (s) => ({ label: s.label, value: s.value })
  )
)
const priorityOptions = ASSIGNMENT_PRIORITIES.map((p) => ({ label: p.label, value: p.value }))
const dateByOptions = [
  { label: 'по дате постановки', value: 'created' },
  { label: 'по сроку', value: 'deadline' },
  { label: 'по дате выполнения', value: 'completed' }
]

function ymd(ts: number): string {
  const d = new Date(ts)
  const pad = (n: number) => String(n).padStart(2, '0')
  return `${d.getFullYear()}-${pad(d.getMonth() + 1)}-${pad(d.getDate())}`
}

function buildQuery(): AssignmentQuery {
  let st = statuses.value
  if (!st.length) st = scope.value === 'open' ? [1, 2] : scope.value === 'done' ? [3] : []
  return {
    q: search.value,
    statuses: st,
    priorities: priorities.value,
    assigned_user_id: isManager.value ? assignee.value : null,
    created_by: isManager.value ? author.value : null,
    overdue: onlyLate.value,
    date_by: period.value ? dateBy.value : undefined,
    from: period.value ? ymd(period.value[0]) : undefined,
    to: period.value ? ymd(period.value[1]) : undefined,
    limit: PAGE_SIZE
  }
}

async function load() {
  loading.value = true
  error.value = ''
  try {
    const page = await listAssignments(buildQuery())
    items.value = page
    hasMore.value = page.length === PAGE_SIZE
  } catch (err) {
    error.value = err instanceof ApiError ? err.message : 'Не удалось загрузить задачи'
  } finally {
    loading.value = false
  }
}

async function loadMore() {
  loadingMore.value = true
  error.value = ''
  try {
    const page = await listAssignments({ ...buildQuery(), offset: items.value.length })
    const seen = new Set(items.value.map((a) => a.id))
    items.value = [...items.value, ...page.filter((a) => !seen.has(a.id))]
    hasMore.value = page.length === PAGE_SIZE
  } catch (err) {
    error.value = err instanceof ApiError ? err.message : 'Не удалось загрузить задачи'
  } finally {
    loadingMore.value = false
  }
}

watch(scope, (v) => {
  statuses.value = []
  void router.replace({ query: { ...route.query, scope: v } })
})
watch([scope, statuses, priorities, assignee, author, onlyLate, dateBy, period], () => void load())
watch(() => store.revision, () => void load())

onMounted(async () => {
  void load()
  if (isManager.value) {
    try {
      users.value = (await requestJSON<UserBrief[]>('/api/v1/users')) ?? []
    } catch {
      users.value = []
    }
  }
})

const counters = computed(() => ({
  total: items.value.length,
  urgent: items.value.filter((a) => a.priority === 3 && a.status !== 3).length,
  late: items.value.filter((a) => a.overdue || a.on_time === false).length
}))

const columns = computed<DataTableColumns<Assignment>>(() => {
  const cols: DataTableColumns<Assignment> = [
    { title: '№', key: 'id', width: 70 },
    {
      title: 'Срочность',
      key: 'priority',
      width: 130,
      render: (row) => {
        const p = priorityMeta(row.priority)
        return h(NTag, { size: 'small', type: p.tag, round: true }, { default: () => p.short })
      }
    },
    {
      title: 'Задача',
      key: 'title',
      minWidth: 260,
      render: (row) =>
        h('div', [
          h('div', { style: 'font-weight: 600' }, row.title),
          row.description && row.description !== row.title
            ? h('div', { class: 'snippet' }, row.description.split('\n').slice(1).join(' ').slice(0, 160))
            : null
        ])
    }
  ]
  if (isManager.value) {
    cols.push({ title: 'Исполнитель', key: 'assigned_name', width: 170 })
  }
  cols.push(
    { title: 'Поставил', key: 'created_by_name', width: 170 },
    { title: 'Поставлена', key: 'created_at', width: 140, render: (row) => formatDateTime(row.created_at) },
    {
      title: 'Срок',
      key: 'deadline',
      width: 150,
      render: (row) => {
        const due = deadlineState(row)
        return h('div', [
          h('div', row.deadline ? formatDateTime(row.deadline) : '—'),
          due && row.status !== 3 ? h(NTag, { size: 'tiny', type: due.type }, { default: () => due.text }) : null
        ])
      }
    },
    {
      title: 'Статус',
      key: 'status',
      width: 130,
      render: (row) => h(NTag, { size: 'small', type: assignmentStatusTag(row.status) }, { default: () => assignmentStatusLabel(row.status) })
    },
    {
      title: 'Выполнено',
      key: 'completed_at',
      minWidth: 200,
      render: (row) => {
        if (row.status !== 3) return '—'
        const due = deadlineState(row)
        return h('div', [
          h('div', formatDateTime(row.completed_at)),
          due ? h(NTag, { size: 'tiny', type: due.type }, { default: () => due.text }) : null,
          row.result ? h('div', { class: 'snippet' }, row.result.slice(0, 160)) : null
        ])
      }
    }
  )
  return cols
})

function rowProps(row: Assignment) {
  return { style: 'cursor: pointer', onClick: () => store.openCard(row.id) }
}

function rowClassName(row: Assignment) {
  return row.priority === 3 && row.status !== 3 ? 'row-urgent' : ''
}

function resetFilters() {
  search.value = ''
  statuses.value = []
  priorities.value = []
  assignee.value = null
  author.value = null
  onlyLate.value = false
  period.value = null
  void load()
}
</script>

<template>
  <NCard :title="isManager ? 'Журнал задач' : 'Мои задачи'" size="small">
    <template #header-extra>
      <NSpace :size="8">
        <NButton v-if="canCreate" type="primary" size="small" @click="store.openForm()">+ Задача</NButton>
      </NSpace>
    </template>

    <NSpace vertical :size="10">
      <NSpace align="center" :size="10" wrap>
        <NRadioGroup v-model:value="scope" size="small">
          <NRadioButton value="open">Не выполнены</NRadioButton>
          <NRadioButton value="done">Выполнены</NRadioButton>
          <NRadioButton value="all">Все</NRadioButton>
        </NRadioGroup>
        <NInput
          v-model:value="search"
          size="small"
          clearable
          placeholder="Поиск: №, текст, результат"
          style="width: 240px"
          @keyup.enter="load"
          @clear="load"
        />
        <NSelect v-model:value="statuses" size="small" multiple clearable :options="statusOptions" placeholder="Статус" style="width: 200px" />
        <NSelect v-model:value="priorities" size="small" multiple clearable :options="priorityOptions" placeholder="Срочность" style="width: 200px" />
      </NSpace>

      <NSpace align="center" :size="10" wrap>
        <NSelect v-model:value="dateBy" size="small" :options="dateByOptions" style="width: 190px" />
        <NDatePicker v-model:value="period" size="small" type="daterange" clearable format="dd.MM.yyyy" />
        <template v-if="isManager">
          <NSelect v-model:value="assignee" size="small" filterable clearable :options="userOptions" placeholder="Исполнитель" style="width: 210px" />
          <NSelect v-model:value="author" size="small" filterable clearable :options="userOptions" placeholder="Поставил" style="width: 210px" />
        </template>
        <NSpace align="center" :size="6">
          <NSwitch v-model:value="onlyLate" size="small" />
          <span style="font-size: 13px">С опозданием</span>
        </NSpace>
        <NButton size="small" tertiary @click="resetFilters">Сбросить</NButton>
      </NSpace>

      <NSpace :size="8">
        <NTag size="small">{{ hasMore ? 'Загружено' : 'Найдено' }}: {{ counters.total }}</NTag>
        <NTag v-if="counters.urgent" size="small" type="error">Срочных: {{ counters.urgent }}</NTag>
        <NTag v-if="counters.late" size="small" type="warning">С опозданием: {{ counters.late }}</NTag>
      </NSpace>

      <NAlert v-if="error" type="error">{{ error }}</NAlert>

      <NDataTable
        :columns="columns"
        :data="items"
        :loading="loading"
        :row-key="(row: Assignment) => row.id"
        :row-props="rowProps"
        :row-class-name="rowClassName"
        size="small"
        :scroll-x="1200"
        :pagination="{ pageSize: 50 }"
      />
      <NButton v-if="hasMore" block secondary :loading="loadingMore" data-test="assignments-more" @click="loadMore">
        Загрузить ещё
      </NButton>
    </NSpace>
  </NCard>
</template>

<style scoped>
:deep(.row-urgent td) {
  background: #fef2f2 !important;
}
:deep(.snippet) {
  font-size: 12px;
  color: #64748b;
  margin-top: 2px;
}
</style>
