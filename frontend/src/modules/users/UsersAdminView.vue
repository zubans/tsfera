<script setup lang="ts">
import { ref, computed, onMounted, h } from 'vue'
import {
  NTabs,
  NTabPane,
  NDataTable,
  NButton,
  NSpace,
  NModal,
  NForm,
  NFormItem,
  NInput,
  NColorPicker,
  NInputNumber,
  NSelect,
  NSwitch,
  NRadioGroup,
  NRadio,
  NCheckboxGroup,
  NCheckbox,
  NTag,
  NAlert,
  NDivider,
  NPopconfirm,
  useMessage,
  type DataTableColumns
} from 'naive-ui'
import { requestJSON, ApiError } from '@/shared/api/http'
import { formatDateTime } from '@/shared/utils/format'
import { useAuthStore } from '@/stores/auth'
import CrmCatalogsPanel from '@/modules/crm/CrmCatalogsPanel.vue'
import RoleEditorModal from './RoleEditorModal.vue'
import type {
  User,
  Role,
  PermissionDef,
  APIToken,
  LoginEvent,
  InventoryItem,
  Subdivision,
  SpaceSummary
} from '@/shared/types/domain'

const auth = useAuthStore()
const users = ref<User[]>([])
const roles = ref<Role[]>([])
const perms = ref<PermissionDef[]>([])
const tokens = ref<APIToken[]>([])
const loginEvents = ref<LoginEvent[]>([])
const inventoryItems = ref<InventoryItem[]>([])
const subdivisions = ref<Subdivision[]>([])
const docSpaces = ref<SpaceSummary[]>([])
const errorMsg = ref('')

const inventoryCategory = ref<'work_clothes' | 'instrument' | 'engineer_equipment'>('work_clothes')
const newInventoryName = ref('')

const pwdModalOpen = ref(false)
const pwdUserId = ref<number | null>(null)
const newPassword = ref('')

const userModalOpen = ref(false)
const editUserId = ref<number | null>(null)
const userForm = ref({
  username: '',
  password: '',
  email: '' as string | null,
  first_name: '',
  second_name: '',
  last_name: '',
  subdivision_id: null as number | null,
  corporate_phone_number: '',
  color: '#3b82f6',
  is_engineer: false,
  is_dispatcher: false,
  office_equipment: '',
  training: '',
  car_rubber: '',
  car_model: '',
  car_fuel_card_number: '',
  car_government_number: '',
  car_sts_number: '',
  car_contract_number: '',
  work_clothes: [] as string[],
  instruments: [] as string[],
  equipments: [] as string[],
  avatar_path: '',
  roles: [] as string[],
  active: true
})

const tokenModalOpen = ref(false)
const newTokenName = ref('')
const newTokenLevel = ref<'ask_only' | 'read' | 'write'>('read')
const newTokenSpaces = ref<string[]>([])
const newTokenTTLDays = ref<number | null>(90)
const createdPlainToken = ref('')
const copiedNotice = ref('')

const mcpEndpointUrl = computed(() => `${window.location.origin}/mcp`)
const agentGuideUrl = computed(() => `${window.location.origin}/api/agent-guide.md`)
const mcpConnectCommand = computed(() => {
  const tokenPlaceholder = createdPlainToken.value || '<токен>'
  return `claude mcp add --transport http tsfera ${mcpEndpointUrl.value} --header "Authorization: Bearer ${tokenPlaceholder}"`
})
const spaceOptions = computed(() =>
  docSpaces.value.map((s) => ({ label: `${s.space} (${s.count})`, value: s.space }))
)

async function copyText(text: string, label: string) {
  try {
    await navigator.clipboard.writeText(text)
    copiedNotice.value = label
    setTimeout(() => {
      if (copiedNotice.value === label) copiedNotice.value = ''
    }, 2000)
  } catch {
    errorMsg.value = 'Не удалось скопировать в буфер обмена'
  }
}

const message = useMessage()
const userSearch = ref('')
const userStatusFilter = ref<'active' | 'inactive' | 'all'>('active')
const userSubdivisionFilter = ref<number | null>(null)
const userRoleFilter = ref<string | null>(null)
const userStatusOptions = [
  { label: 'Активные', value: 'active' },
  { label: 'Отключённые', value: 'inactive' },
  { label: 'Все', value: 'all' }
]
const subdivisionOptions = computed(() => subdivisions.value.map((s) => ({ label: s.name, value: s.id })))
const roleOptions = computed(() => roles.value.map((r) => ({ label: r.name, value: r.name })))
const visibleUsers = computed(() => {
  const q = userSearch.value.trim().toLowerCase()
  return users.value.filter((u) => {
    if (userStatusFilter.value === 'active' && !u.active) return false
    if (userStatusFilter.value === 'inactive' && u.active) return false
    if (userSubdivisionFilter.value !== null && u.subdivision_id !== userSubdivisionFilter.value) return false
    if (userRoleFilter.value !== null && !(u.roles || []).includes(userRoleFilter.value)) return false
    if (!q) return true
    return (
      (u.full_name || '').toLowerCase().includes(q) ||
      (u.username || '').toLowerCase().includes(q) ||
      (u.email || '').toLowerCase().includes(q) ||
      (u.corporate_phone_number || '').toLowerCase().includes(q) ||
      String(u.id) === q
    )
  })
})

const roleModalOpen = ref(false)
const roleEditorMode = ref<'create' | 'clone' | 'edit'>('edit')
const roleEditorRole = ref<Role | null>(null)
const roleSearch = ref('')
const roleNames = computed(() => roles.value.map((r) => r.name))
const permTitles = computed(() => new Map(perms.value.map((p) => [p.key, p.description])))
const visibleRoles = computed(() => {
  const q = roleSearch.value.trim().toLowerCase()
  if (!q) return roles.value
  return roles.value.filter((r) => r.name.toLowerCase().includes(q) || (r.description || '').toLowerCase().includes(q))
})

const workClothesOptions = computed(() =>
  inventoryItems.value
    .filter((i) => i.category === 'work_clothes')
    .map((i) => ({ label: i.name, value: i.name }))
)
const instrumentOptions = computed(() =>
  inventoryItems.value
    .filter((i) => i.category === 'instrument')
    .map((i) => ({ label: i.name, value: i.name }))
)
const engineerEquipmentOptions = computed(() =>
  inventoryItems.value
    .filter((i) => i.category === 'engineer_equipment')
    .map((i) => ({ label: i.name, value: i.name }))
)
const filteredInventory = computed(() =>
  inventoryItems.value.filter((i) => i.category === inventoryCategory.value)
)

async function loadAll() {
  const [u, r, p, t, l, inv, sub, sp] = await Promise.allSettled([
    requestJSON<User[]>('/api/v1/admin/users'),
    requestJSON<Role[]>('/api/v1/admin/roles'),
    requestJSON<PermissionDef[]>('/api/v1/admin/permissions'),
    requestJSON<APIToken[]>('/api/v1/tokens'),
    requestJSON<LoginEvent[]>('/api/v1/admin/logins?limit=50'),
    requestJSON<InventoryItem[]>('/api/v1/admin/inventory'),
    requestJSON<Subdivision[]>('/api/v1/crm/subdivisions'),
    requestJSON<SpaceSummary[]>('/api/v1/docs/spaces')
  ])
  if (u.status === 'fulfilled') users.value = u.value ?? []
  if (r.status === 'fulfilled') roles.value = r.value ?? []
  if (p.status === 'fulfilled') perms.value = p.value ?? []
  if (t.status === 'fulfilled') tokens.value = t.value ?? []
  if (l.status === 'fulfilled') loginEvents.value = l.value ?? []
  if (inv.status === 'fulfilled') inventoryItems.value = inv.value ?? []
  if (sub.status === 'fulfilled') subdivisions.value = sub.value ?? []
  if (sp.status === 'fulfilled') docSpaces.value = sp.value ?? []
}

onMounted(loadAll)

function openCreateUser() {
  editUserId.value = null
  userForm.value = {
    username: '',
    password: '',
    email: null,
    first_name: '',
    second_name: '',
    last_name: '',
    subdivision_id: auth.user?.subdivision_id ?? null,
    corporate_phone_number: '',
    color: '#3b82f6',
    is_engineer: false,
    is_dispatcher: false,
    office_equipment: '',
    training: '',
    car_rubber: '',
    car_model: '',
    car_fuel_card_number: '',
    car_government_number: '',
    car_sts_number: '',
    car_contract_number: '',
    work_clothes: [],
    instruments: [],
    equipments: [],
    avatar_path: '',
    roles: [],
    active: true
  }
  userModalOpen.value = true
}

function openEditUser(u: User) {
  editUserId.value = u.id
  userForm.value = {
    username: u.username,
    password: '',
    email: u.email ?? null,
    first_name: u.first_name,
    second_name: u.second_name,
    last_name: u.last_name,
    subdivision_id: u.subdivision_id ?? null,
    corporate_phone_number: u.corporate_phone_number,
    color: u.color || '#3b82f6',
    is_engineer: u.is_engineer,
    is_dispatcher: u.is_dispatcher,
    office_equipment: u.office_equipment || '',
    training: u.training || '',
    car_rubber: u.car_rubber || '',
    car_model: u.car_model || '',
    car_fuel_card_number: u.car_fuel_card_number || '',
    car_government_number: u.car_government_number || '',
    car_sts_number: u.car_sts_number || '',
    car_contract_number: u.car_contract_number || '',
    work_clothes: [...(u.work_clothes || [])],
    instruments: [...(u.instruments || [])],
    equipments: [...(u.equipments || [])],
    avatar_path: u.avatar_path || '',
    roles: [...(u.roles || [])],
    active: u.active
  }
  userModalOpen.value = true
}

async function saveUser() {
  errorMsg.value = ''
  try {
    const payload = {
      ...userForm.value,
      color: userForm.value.color || '',
      email: userForm.value.email?.trim() ? userForm.value.email.trim() : null
    }
    if (editUserId.value) {
      await requestJSON(`/api/v1/admin/users/${editUserId.value}`, {
        method: 'PUT',
        body: JSON.stringify(payload)
      })
    } else {
      await requestJSON('/api/v1/admin/users', {
        method: 'POST',
        body: JSON.stringify(payload)
      })
    }
    userModalOpen.value = false
    await loadAll()
  } catch (e) {
    errorMsg.value = e instanceof ApiError ? e.message : 'Ошибка сохранения пользователя'
  }
}

async function changeUserPassword() {
  if (!pwdUserId.value || !newPassword.value) return
  try {
    await requestJSON(`/api/v1/admin/users/${pwdUserId.value}/password`, {
      method: 'POST',
      body: JSON.stringify({ password: newPassword.value })
    })
    pwdModalOpen.value = false
    newPassword.value = ''
  } catch (e) {
    errorMsg.value = e instanceof ApiError ? e.message : 'Ошибка смены пароля'
  }
}

async function createInventoryItem() {
  if (!newInventoryName.value.trim()) return
  await requestJSON('/api/v1/admin/inventory', {
    method: 'POST',
    body: JSON.stringify({ category: inventoryCategory.value, name: newInventoryName.value.trim() })
  })
  newInventoryName.value = ''
  await loadAll()
}

async function deleteInventoryItem(id: number) {
  await requestJSON(`/api/v1/admin/inventory/${id}`, { method: 'DELETE' })
  await loadAll()
}

async function createToken() {
  errorMsg.value = ''
  try {
    const isAskOnly = newTokenLevel.value === 'ask_only'
    const canWrite = newTokenLevel.value === 'write'
    const res = await requestJSON<{ token: APIToken; secret: string }>('/api/v1/tokens', {
      method: 'POST',
      body: JSON.stringify({
        name: newTokenName.value.trim(),
        ask_only: isAskOnly,
        can_read: !isAskOnly,
        can_write: canWrite,
        allowed_spaces: newTokenSpaces.value,
        ttl_days: newTokenTTLDays.value || 0
      })
    })
    createdPlainToken.value = res.secret
    newTokenName.value = ''
    newTokenLevel.value = 'read'
    newTokenSpaces.value = []
    newTokenTTLDays.value = 90
    tokenModalOpen.value = false
    await loadAll()
  } catch (e) {
    errorMsg.value = e instanceof ApiError ? e.message : 'Ошибка выпуска токена'
  }
}

async function deleteToken(id: number) {
  await requestJSON(`/api/v1/tokens/${id}`, { method: 'DELETE' })
  await loadAll()
}

function openRoleEditor(mode: 'create' | 'clone' | 'edit', r: Role | null = null) {
  roleEditorMode.value = mode
  roleEditorRole.value = r
  roleModalOpen.value = true
}

async function onRoleSaved(name: string) {
  message.success(`Роль «${name}» сохранена`)
  await loadAll()
}

async function deleteRole(r: Role) {
  try {
    await requestJSON(`/api/v1/admin/roles/${encodeURIComponent(r.name)}`, { method: 'DELETE' })
    message.success(`Роль «${r.name}» удалена`)
    await loadAll()
  } catch (err) {
    message.error(err instanceof ApiError ? err.message : 'Не удалось удалить роль')
  }
}

function canDeleteRole(r: Role): boolean {
  return auth.hasPerm('admin.role.delete') && r.name !== 'superadmin' && !r.is_system
}

// Первые права роли русскими названиями — чтобы по карточке было понятно, что умеет роль.
function rolePreview(r: Role): string {
  const titles = (r.permissions || []).map((k) => permTitles.value.get(k) || k)
  return titles.length > 3 ? `${titles.slice(0, 3).join(', ')} и ещё ${titles.length - 3}` : titles.join(', ')
}

const userColumns: DataTableColumns<User> = [
  { title: 'ID', key: 'id', width: 60 },
  { title: 'Логин', key: 'username' },
  { title: 'ФИО', key: 'full_name' },
  {
    title: 'Профиль',
    key: 'flags',
    render: (u) =>
      h(NSpace, { size: 4 }, () => [
        u.is_engineer ? h(NTag, { size: 'small', type: 'info' }, () => 'Инженер') : null,
        u.is_dispatcher ? h(NTag, { size: 'small', type: 'warning' }, () => 'Диспетчер') : null,
        !u.active ? h(NTag, { size: 'small', type: 'error' }, () => 'Отключён') : null
      ])
  },
  {
    title: 'Роли',
    key: 'roles',
    render: (u) => (u.roles || []).join(', ')
  },
  { title: 'Последний вход', key: 'last_login_at', render: (u) => formatDateTime(u.last_login_at) },
  {
    title: 'Действия',
    key: 'actions',
    width: 210,
    render: (u) =>
      h(NSpace, { size: 6 }, () => [
        auth.hasPerm('admin.user.update') &&
          h(NButton, { size: 'tiny', onClick: () => openEditUser(u) }, () => 'Редактировать'),
        auth.hasPerm('admin.user.change_password') &&
          h(
            NButton,
            {
              size: 'tiny',
              secondary: true,
              onClick: () => {
                pwdUserId.value = u.id
                newPassword.value = ''
                pwdModalOpen.value = true
              }
            },
            () => 'Пароль'
          )
      ])
  }
]
</script>

<template>
  <NSpace vertical :size="12">
    <div style="display: flex; justify-content: space-between; align-items: center">
      <h2 style="margin: 0">Пользователи, роли и права</h2>
      <NSpace>
        <NButton type="primary" @click="openCreateUser">+ Новый сотрудник</NButton>
        <NButton secondary @click="tokenModalOpen = true">+ API-токен</NButton>
      </NSpace>
    </div>

    <NAlert v-if="errorMsg" type="error" closable @close="errorMsg = ''">{{ errorMsg }}</NAlert>

    <NTabs type="line" animated>
      <NTabPane name="users" tab="Сотрудники">
        <NSpace vertical :size="12">
          <NSpace align="center" wrap :size="8">
            <NInput
              v-model:value="userSearch"
              clearable
              size="small"
              placeholder="Поиск по ФИО, логину, телефону, email"
              style="width: 280px"
              data-test="user-search"
            />
            <NSelect
              v-model:value="userStatusFilter"
              size="small"
              :options="userStatusOptions"
              style="width: 150px"
              data-test="user-status-filter"
            />
            <NSelect
              v-model:value="userSubdivisionFilter"
              clearable
              size="small"
              placeholder="Подразделение"
              :options="subdivisionOptions"
              style="width: 200px"
              data-test="user-subdivision-filter"
            />
            <NSelect
              v-model:value="userRoleFilter"
              clearable
              size="small"
              placeholder="Роль"
              :options="roleOptions"
              style="width: 180px"
              data-test="user-role-filter"
            />
            <span style="font-size: 12px; color: #64748b">
              Показано: {{ visibleUsers.length }} из {{ users.length }}
            </span>
          </NSpace>
          <NDataTable :columns="userColumns" :data="visibleUsers" :pagination="{ pageSize: 20 }" />
        </NSpace>
      </NTabPane>

      <NTabPane name="roles" tab="Роли и права">
        <NSpace vertical>
          <NSpace align="center" justify="space-between">
            <NInput v-model:value="roleSearch" clearable size="small" placeholder="Поиск роли" style="width: 260px" />
            <NButton v-if="auth.hasPerm('admin.role.create')" type="primary" size="small" data-test="role-create" @click="openRoleEditor('create')">
              + Новая роль
            </NButton>
          </NSpace>
          <div style="display: grid; grid-template-columns: repeat(auto-fill, minmax(300px, 1fr)); gap: 12px">
            <div v-for="r in visibleRoles" :key="r.name" class="role-card" data-test="role-card">
              <div style="display: flex; justify-content: space-between; align-items: center; gap: 8px">
                <strong>{{ r.name }}</strong>
                <NSpace :size="4">
                  <NTag v-if="r.name === 'superadmin'" type="error" size="small">Защищена</NTag>
                  <NTag v-else-if="r.is_system" size="small">Системная</NTag>
                  <NTag size="small" type="info">Сотрудников: {{ r.users_count ?? 0 }}</NTag>
                </NSpace>
              </div>
              <div style="font-size: 12px; color: #64748b; margin-top: 4px">{{ r.description }}</div>
              <div v-if="r.name !== 'superadmin'" style="font-size: 12px; color: #334155; margin-top: 6px">
                Прав: {{ r.permissions?.length || 0 }}<template v-if="r.permissions?.length"> — {{ rolePreview(r) }}</template>
              </div>
              <NSpace :size="6" style="margin-top: 10px">
                <NButton
                  v-if="r.name !== 'superadmin' && auth.hasPerm('admin.role.update')"
                  size="tiny"
                  @click="openRoleEditor('edit', r)"
                >
                  Изменить
                </NButton>
                <NButton v-if="auth.hasPerm('admin.role.create')" size="tiny" secondary @click="openRoleEditor('clone', r)">
                  Клонировать
                </NButton>
                <NPopconfirm v-if="canDeleteRole(r)" positive-text="Удалить" negative-text="Отмена" @positive-click="deleteRole(r)">
                  <template #trigger>
                    <NButton size="tiny" type="error" secondary :disabled="(r.users_count ?? 0) > 0">Удалить</NButton>
                  </template>
                  Удалить роль «{{ r.name }}»?
                </NPopconfirm>
              </NSpace>
              <div v-if="canDeleteRole(r) && (r.users_count ?? 0) > 0" style="font-size: 11px; color: #94a3b8; margin-top: 4px">
                Удалить можно после снятия роли со всех сотрудников
              </div>
            </div>
          </div>
        </NSpace>
      </NTabPane>

      <NTabPane name="tokens" tab="API-токены">
        <NSpace vertical :size="12">
          <NAlert type="info" title="Подключение ИИ-моделей (MCP) к документации">
            <NSpace vertical :size="6">
              <div>
                MCP-сервер (Streamable HTTP): <code>{{ mcpEndpointUrl }}</code> · Справка для агента:
                <a :href="agentGuideUrl" target="_blank" rel="noopener">{{ agentGuideUrl }}</a>
              </div>
              <div style="display: flex; align-items: center; gap: 8px; flex-wrap: wrap">
                <code style="background: #f1f5f9; padding: 4px 8px; border-radius: 4px; word-break: break-all">
                  {{ mcpConnectCommand }}
                </code>
                <NButton size="tiny" secondary @click="copyText(mcpConnectCommand, 'Команда скопирована')">
                  Копировать команду
                </NButton>
                <span v-if="copiedNotice" style="font-size: 12px; color: #16a34a">{{ copiedNotice }}</span>
              </div>
            </NSpace>
          </NAlert>
          <NAlert v-if="createdPlainToken" type="success" closable @close="createdPlainToken = ''">
            <NSpace vertical :size="6">
              <div>
                Сохраните токен сейчас (показывается 1 раз): <code>{{ createdPlainToken }}</code>
                <NButton size="tiny" style="margin-left: 8px" @click="copyText(createdPlainToken, 'Токен скопирован')">
                  Копировать токен
                </NButton>
              </div>
            </NSpace>
          </NAlert>
          <NDataTable
            :data="tokens"
            :columns="[
              { title: 'Название', key: 'name' },
              {
                title: 'Уровень доступа',
                key: 'level',
                render: (t: APIToken) => {
                  if (t.ask_only) return h(NTag, { size: 'small', type: 'warning' }, () => 'Только вопросы')
                  if (t.can_write) return h(NTag, { size: 'small', type: 'success' }, () => 'Чтение и запись')
                  return h(NTag, { size: 'small', type: 'info' }, () => 'Только чтение')
                }
              },
              {
                title: 'Пространства',
                key: 'allowed_spaces',
                render: (t: APIToken) =>
                  t.allowed_spaces && t.allowed_spaces.length > 0
                    ? h(
                        NSpace,
                        { size: 4 },
                        () => t.allowed_spaces!.map((sp) => h(NTag, { size: 'tiny' }, () => sp))
                      )
                    : 'Все'
              },
              { title: 'Использован', key: 'last_used_at', render: (t: APIToken) => formatDateTime(t.last_used_at) },
              { title: 'Истекает', key: 'expires_at', render: (t: APIToken) => formatDateTime(t.expires_at) },
              {
                title: 'Действия',
                key: 'act',
                render: (t: APIToken) => h(NButton, { size: 'tiny', type: 'error', onClick: () => deleteToken(t.id) }, () => 'Отозвать')
              }
            ]"
          />
        </NSpace>
      </NTabPane>

      <NTabPane name="audit" tab="Аудит входов">
        <NDataTable
          :data="loginEvents"
          :columns="[
            { title: 'Событие', key: 'event' },
            { title: 'Пользователь', key: 'username' },
            { title: 'IP', key: 'ip' },
            { title: 'Причина', key: 'reason' },
            { title: 'Время', key: 'created_at', render: (e: LoginEvent) => formatDateTime(e.created_at) }
          ]"
        />
      </NTabPane>

      <NTabPane name="inventory" tab="Справочник оснащения">
        <NSpace justify="space-between" style="margin-bottom: 12px">
          <NSelect
            v-model:value="inventoryCategory"
            style="width: 260px"
            :options="[
              { label: 'Спецодежда', value: 'work_clothes' },
              { label: 'Инструмент', value: 'instrument' },
              { label: 'Оборудование инженера', value: 'engineer_equipment' }
            ]"
          />
          <NSpace v-if="auth.hasPerm(`admin.inventory.${inventoryCategory}.create`)">
            <NInput v-model:value="newInventoryName" placeholder="Наименование..." style="width: 240px" @keyup.enter="createInventoryItem" />
            <NButton type="primary" @click="createInventoryItem">Добавить</NButton>
          </NSpace>
        </NSpace>
        <NDataTable
          :data="filteredInventory"
          :row-key="(i: InventoryItem) => i.id"
          :columns="[
            { title: 'ID', key: 'id', width: 70 },
            { title: 'Наименование', key: 'name' },
            {
              title: '',
              key: 'del',
              width: 100,
              render: (i: InventoryItem) =>
                auth.hasPerm(`admin.inventory.${i.category}.delete`)
                  ? h(NButton, { size: 'tiny', type: 'error', ghost: true, onClick: () => void deleteInventoryItem(i.id) }, () => 'Удалить')
                  : '—'
            }
          ]"
        />
      </NTabPane>

      <NTabPane name="crm-catalogs" tab="Источники трафика, Анкеты и Баннеры">
        <CrmCatalogsPanel />
      </NTabPane>
    </NTabs>

    <NModal v-model:show="userModalOpen" preset="card" :title="editUserId ? 'Редактирование сотрудника' : 'Новый сотрудник'" style="width: 720px; max-width: 96vw">
      <NForm label-placement="left" label-width="190">
        <NFormItem v-if="!editUserId" label="Логин"><NInput v-model:value="userForm.username" /></NFormItem>
        <NFormItem v-if="!editUserId" label="Пароль"><NInput v-model:value="userForm.password" type="password" /></NFormItem>
        <NFormItem label="Email"><NInput v-model:value="userForm.email" placeholder="user@teplosfera.local" /></NFormItem>
        <NFormItem label="Фамилия"><NInput v-model:value="userForm.last_name" /></NFormItem>
        <NFormItem label="Имя"><NInput v-model:value="userForm.first_name" /></NFormItem>
        <NFormItem label="Отчество"><NInput v-model:value="userForm.second_name" /></NFormItem>
        <NFormItem label="Подразделение">
          <NSelect
            v-model:value="userForm.subdivision_id"
            clearable
            :options="subdivisions.map((s) => ({ label: s.name, value: s.id }))"
          />
        </NFormItem>
        <NFormItem label="Корп. телефон"><NInput v-model:value="userForm.corporate_phone_number" /></NFormItem>
        <NFormItem label="Путь к аватару"><NInput v-model:value="userForm.avatar_path" placeholder="/uploads/avatars/..." /></NFormItem>
        <NFormItem label="Цвет в календаре">
          <NColorPicker
            v-model:value="userForm.color"
            :modes="['hex']"
            :show-alpha="false"
            :actions="['clear']"
            :swatches="['#2cd8c4', '#18a058', '#2080f0', '#f0a020', '#d03050', '#8a2be2', '#00bcd4', '#ff7043', '#607d8b']"
          />
        </NFormItem>
        <NFormItem label="Инженер / Диспетчер">
          <NSpace>
            <NSwitch v-model:value="userForm.is_engineer" /> Инженер
            <NSwitch v-model:value="userForm.is_dispatcher" /> Диспетчер
            <NSwitch v-model:value="userForm.active" /> Активен
          </NSpace>
        </NFormItem>
        <NDivider>Служебный транспорт и допуски</NDivider>
        <NFormItem label="Авто (модель / госномер)">
          <NSpace>
            <NInput v-model:value="userForm.car_model" placeholder="Модель" />
            <NInput v-model:value="userForm.car_government_number" placeholder="А123БВ77" />
          </NSpace>
        </NFormItem>
        <NFormItem label="Резина / Топл. карта">
          <NSpace>
            <NInput v-model:value="userForm.car_rubber" placeholder="Шины/размер" />
            <NInput v-model:value="userForm.car_fuel_card_number" placeholder="№ топл. карты" />
          </NSpace>
        </NFormItem>
        <NFormItem label="СТС / Договор авто">
          <NSpace>
            <NInput v-model:value="userForm.car_sts_number" placeholder="СТС" />
            <NInput v-model:value="userForm.car_contract_number" placeholder="№ договора" />
          </NSpace>
        </NFormItem>
        <NFormItem label="Оргтехника"><NInput v-model:value="userForm.office_equipment" /></NFormItem>
        <NFormItem label="Обучение / Медкомиссия"><NInput v-model:value="userForm.training" /></NFormItem>
        <NFormItem label="Спецодежда">
          <NSelect v-model:value="userForm.work_clothes" multiple tag filterable :options="workClothesOptions" />
        </NFormItem>
        <NFormItem label="Инструмент">
          <NSelect v-model:value="userForm.instruments" multiple tag filterable :options="instrumentOptions" />
        </NFormItem>
        <NFormItem label="Оборудование инженера">
          <NSelect v-model:value="userForm.equipments" multiple tag filterable :options="engineerEquipmentOptions" />
        </NFormItem>
        <NFormItem label="Роли">
          <NCheckboxGroup v-model:value="userForm.roles">
            <NSpace>
              <NCheckbox v-for="r in roles" :key="r.name" :value="r.name" :label="r.name" />
            </NSpace>
          </NCheckboxGroup>
        </NFormItem>
        <NSpace justify="end">
          <NButton @click="userModalOpen = false">Отмена</NButton>
          <NButton type="primary" @click="saveUser">Сохранить</NButton>
        </NSpace>
      </NForm>
    </NModal>

    <NModal v-model:show="pwdModalOpen" preset="card" title="Смена пароля сотрудника" style="width: 380px">
      <NForm>
        <NFormItem label="Новый пароль"><NInput v-model:value="newPassword" type="password" /></NFormItem>
        <NSpace justify="end">
          <NButton @click="pwdModalOpen = false">Отмена</NButton>
          <NButton type="primary" @click="changeUserPassword">Сменить</NButton>
        </NSpace>
      </NForm>
    </NModal>

    <NModal v-model:show="tokenModalOpen" preset="card" title="Выпустить API-токен для ИИ-агента" style="width: 480px; max-width: 96vw">
      <NForm>
        <NFormItem label="Название"><NInput v-model:value="newTokenName" placeholder="Claude Code / Внешний ИИ-агент" /></NFormItem>
        <NFormItem label="Уровень доступа">
          <NRadioGroup v-model:value="newTokenLevel">
            <NSpace vertical :size="6">
              <NRadio value="ask_only">Только вопросы (MCP: ask, list_spaces, log_result; REST закрыт)</NRadio>
              <NRadio value="read">Только чтение (поиск, документы, схемы, вложения, ask)</NRadio>
              <NRadio value="write">Чтение и запись (создание, правка с версиями, примечания; без удаления)</NRadio>
            </NSpace>
          </NRadioGroup>
        </NFormItem>
        <NFormItem label="Ограничить пространствами (пусто — все)">
          <NSelect
            v-model:value="newTokenSpaces"
            multiple
            filterable
            tag
            clearable
            placeholder="Все доступные пространства"
            :options="spaceOptions"
          />
        </NFormItem>
        <NFormItem label="Срок действия (дней, 0 — бессрочно)">
          <NInputNumber v-model:value="newTokenTTLDays" :min="0" :max="3650" style="width: 100%" />
        </NFormItem>
        <NButton type="primary" block :disabled="!newTokenName.trim()" @click="createToken">Выпустить</NButton>
      </NForm>
    </NModal>

    <RoleEditorModal
      v-model:show="roleModalOpen"
      :mode="roleEditorMode"
      :role="roleEditorRole"
      :perms="perms"
      :existing-names="roleNames"
      @saved="onRoleSaved"
    />
  </NSpace>
</template>

<style scoped>
.role-card {
  background: #fff;
  border: 1px solid #e2e8f0;
  border-radius: 8px;
  padding: 12px;
}
</style>
