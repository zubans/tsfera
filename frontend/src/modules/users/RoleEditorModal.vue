<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import {
  NAlert,
  NButton,
  NCheckbox,
  NCollapse,
  NCollapseItem,
  NForm,
  NFormItem,
  NInput,
  NModal,
  NSpace,
  NSwitch,
  NTag
} from 'naive-ui'
import { ApiError, requestJSON } from '@/shared/api/http'
import {
  PERMISSION_KINDS,
  groupPermissions,
  permissionKind,
  suggestCloneName,
  toggleKeys,
  type PermissionKind
} from '@/shared/utils/permissions'
import type { PermissionDef, Role } from '@/shared/types/domain'

// Редактор роли: права по разделам с поиском и тумблерами по видам действий вместо списка кодов.
const props = defineProps<{
  show: boolean
  // mode: create — новая роль, clone — копия существующей, edit — правка существующей.
  mode: 'create' | 'clone' | 'edit'
  role: Role | null
  perms: PermissionDef[]
  existingNames: string[]
}>()
const emit = defineEmits<{ (e: 'update:show', v: boolean): void; (e: 'saved', name: string): void }>()

const name = ref('')
const description = ref('')
const selected = ref<string[]>([])
const search = ref('')
const onlySelected = ref(false)
const expanded = ref<string[]>([])
const saving = ref(false)
const error = ref('')

const nameEditable = computed(() => props.mode !== 'edit')
const title = computed(() => {
  if (props.mode === 'edit') return `Роль: ${props.role?.name ?? ''}`
  return props.mode === 'clone' ? `Копия роли «${props.role?.name ?? ''}»` : 'Новая роль'
})

watch(
  () => props.show,
  (open) => {
    if (!open) return
    error.value = ''
    search.value = ''
    onlySelected.value = false
    const r = props.role
    name.value =
      props.mode === 'edit' ? (r?.name ?? '') : props.mode === 'clone' ? suggestCloneName(r?.name ?? 'Роль', props.existingNames) : ''
    description.value = r?.description ?? ''
    selected.value = [...(r?.permissions ?? [])].sort()
    expanded.value = []
  },
  { immediate: true }
)

const selectedSet = computed(() => new Set(selected.value))
const sections = computed(() => {
  const source = onlySelected.value ? props.perms.filter((p) => selectedSet.value.has(p.key)) : props.perms
  return groupPermissions(source, search.value)
})
// При поиске раскрываем все найденные разделы, чтобы результаты были видны сразу.
const expandedNames = computed(() => (search.value.trim() || onlySelected.value ? sections.value.map((s) => s.title) : expanded.value))

function sectionKeys(items: PermissionDef[], kind?: PermissionKind): string[] {
  return items.filter((p) => !kind || permissionKind(p.key) === kind).map((p) => p.key)
}

function countSelected(keys: string[]): number {
  return keys.filter((k) => selectedSet.value.has(k)).length
}

function kindState(items: PermissionDef[], kind?: PermissionKind): 'all' | 'some' | 'none' | 'empty' {
  const keys = sectionKeys(items, kind)
  if (!keys.length) return 'empty'
  const n = countSelected(keys)
  return n === 0 ? 'none' : n === keys.length ? 'all' : 'some'
}

function toggleKind(items: PermissionDef[], kind?: PermissionKind) {
  const keys = sectionKeys(items, kind)
  selected.value = toggleKeys(selected.value, keys, kindState(items, kind) !== 'all')
}

function togglePerm(key: string, on: boolean) {
  selected.value = toggleKeys(selected.value, [key], on)
}

async function save() {
  const roleName = name.value.trim()
  if (!roleName) {
    error.value = 'Укажите название роли'
    return
  }
  if (nameEditable.value && props.existingNames.includes(roleName)) {
    error.value = `Роль «${roleName}» уже есть — выберите другое название`
    return
  }
  saving.value = true
  error.value = ''
  try {
    await requestJSON(`/api/v1/admin/roles/${encodeURIComponent(roleName)}`, {
      method: 'PUT',
      body: JSON.stringify({ description: description.value.trim(), permissions: selected.value })
    })
    emit('saved', roleName)
    emit('update:show', false)
  } catch (err) {
    error.value = err instanceof ApiError ? err.message : 'Не удалось сохранить роль'
  } finally {
    saving.value = false
  }
}
</script>

<template>
  <NModal :show="show" preset="card" :title="title" style="width: 860px; max-width: 96vw" @update:show="(v: boolean) => emit('update:show', v)">
    <NAlert v-if="error" type="error" style="margin-bottom: 10px">{{ error }}</NAlert>
    <NForm label-placement="top" :show-feedback="false">
      <div style="display: flex; gap: 10px">
        <NFormItem label="Название роли" style="flex: 1">
          <NInput v-model:value="name" :disabled="!nameEditable" maxlength="64" placeholder="Например: Старший менеджер" data-test="role-name" />
        </NFormItem>
        <NFormItem label="Описание" style="flex: 2">
          <NInput v-model:value="description" placeholder="Кому и для чего нужна роль" />
        </NFormItem>
      </div>
    </NForm>

    <NSpace align="center" justify="space-between" style="margin: 12px 0 8px">
      <NInput v-model:value="search" clearable placeholder="Поиск права: «удаление актов», «отчёт», crm.report…" style="width: 380px" data-test="role-search" />
      <NSpace align="center" :size="8">
        <NSwitch v-model:value="onlySelected" size="small" />
        <span style="font-size: 13px">Только выбранные</span>
        <NTag size="small" type="info">Выбрано: {{ selected.length }} из {{ perms.length }}</NTag>
      </NSpace>
    </NSpace>

    <div style="max-height: 56vh; overflow: auto; padding-right: 4px">
      <NCollapse :expanded-names="expandedNames" @update:expanded-names="(v: Array<string | number>) => (expanded = v.map(String))">
        <NCollapseItem v-for="s in sections" :key="s.title" :name="s.title">
          <template #header>
            <span style="font-weight: 600">{{ s.title }}</span>
          </template>
          <template #header-extra>
            <NSpace :size="6" align="center" @click.stop>
              <NTag size="small" :type="countSelected(sectionKeys(s.items)) ? 'success' : 'default'">
                {{ countSelected(sectionKeys(s.items)) }}/{{ s.items.length }}
              </NTag>
              <NButton size="tiny" :type="kindState(s.items) === 'all' ? 'primary' : 'default'" secondary @click="toggleKind(s.items)">
                Все
              </NButton>
            </NSpace>
          </template>

          <NSpace :size="6" style="margin-bottom: 8px">
            <template v-for="k in PERMISSION_KINDS" :key="k.kind">
              <NButton
                v-if="kindState(s.items, k.kind) !== 'empty'"
                size="tiny"
                :type="kindState(s.items, k.kind) === 'all' ? 'primary' : kindState(s.items, k.kind) === 'some' ? 'info' : 'default'"
                :secondary="kindState(s.items, k.kind) !== 'all'"
                :data-test="`toggle-${k.kind}`"
                @click="toggleKind(s.items, k.kind)"
              >
                {{ k.label }}
              </NButton>
            </template>
          </NSpace>

          <div class="perm-grid">
            <div v-for="p in s.items" :key="p.key" class="perm-item" :class="{ on: selectedSet.has(p.key) }">
              <NCheckbox :checked="selectedSet.has(p.key)" @update:checked="(v: boolean) => togglePerm(p.key, v)">
                <span class="perm-title">{{ p.description }}</span>
                <span class="perm-key">{{ p.key }}</span>
              </NCheckbox>
            </div>
          </div>
        </NCollapseItem>
      </NCollapse>
      <div v-if="!sections.length" style="color: #64748b; padding: 12px 0">Ничего не найдено</div>
    </div>

    <NSpace justify="end" style="margin-top: 12px">
      <NButton @click="emit('update:show', false)">Отмена</NButton>
      <NButton type="primary" :loading="saving" data-test="role-save" @click="save">
        {{ mode === 'edit' ? 'Сохранить роль' : 'Создать роль' }}
      </NButton>
    </NSpace>
  </NModal>
</template>

<style scoped>
.perm-grid {
  display: grid;
  grid-template-columns: repeat(auto-fill, minmax(300px, 1fr));
  gap: 4px 12px;
}
.perm-item {
  display: flex;
  gap: 8px;
  padding: 4px 6px;
  border-radius: 6px;
}
.perm-item.on {
  background: #f0fdf4;
}
.perm-title {
  display: block;
  font-size: 13px;
}
.perm-key {
  display: block;
  font-size: 11px;
  color: #94a3b8;
}
</style>
