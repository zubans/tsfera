<script setup lang="ts">
import { onMounted, ref } from 'vue'
import { NAlert, NButton, NCheckbox, NInputNumber, NSpace } from 'naive-ui'
import { requestJSON } from '@/shared/api/http'
import type { Subdivision } from '@/shared/types/domain'

defineProps<{ works: string[], subdivisions: Subdivision[] }>()
type Office = { id: number, lat: number | null, lon: number | null }
type Tariff = {
  enabled: boolean, fixed: number, prices: Record<string, number | null>,
  travel: boolean, round_trip: boolean, charge_fuel: boolean,
  fuel_price?: number, consumption?: number, offices: Office[]
}
const path = '/api/v1/crm/app-settings/app.estimate'
const config = ref<Tariff>()
const message = ref('')
const error = ref('')
const saving = ref(false)
onMounted(async () => {
  try {
    config.value = (await requestJSON<{data: Tariff}>(path)).data
  } catch {
    error.value = 'Не удалось загрузить прайс. Проверьте права и миграции CRM.'
  }
})
function toggle(id: number, on: boolean) {
  if (!config.value) return
  const list = config.value.offices.filter(o => o.id !== id)
  if (on) list.push({ id, lat: null, lon: null })
  config.value.offices = list
}
async function locate(office: Office, address: string) {
  error.value = message.value = ''
  try {
    const [point] = await requestJSON<{geo_lat?: string, geo_lon?: string, value: string, qc_geo?: string}[]>(
      '/api/v1/crm/addresses/suggest?count=1&query=' + encodeURIComponent(address))
    if (!point?.geo_lat || !point.geo_lon || !['0','1'].includes(point.qc_geo ?? '')) throw new Error()
    office.lat = Number(point.geo_lat)
    office.lon = Number(point.geo_lon)
    message.value = (point.qc_geo === '1' ? 'Координаты соседнего дома. Проверьте точку выезда — ' : 'Проверьте адрес — ') + point.value
  } catch {
    error.value = 'Не удалось определить дом. Введите координаты офиса вручную.'
  }
}
async function save() {
  const t = config.value
  if (!t) return
  message.value = error.value = ''
  if (t.fixed == null || (t.enabled && t.travel && t.offices.some(o => o.lat == null || o.lon == null))) {
    error.value = 'Укажите фиксированную оплату и координаты выбранных офисов.'
    return
  }
  const prices = Object.fromEntries(Object.entries(t.prices).filter(([,v]) => v != null))
  saving.value = true
  try {
    await requestJSON(path, { method: 'PUT', body: JSON.stringify({ name: 'Прайс и выезд', data: {...t, prices} }) })
    message.value = 'Настройки сохранены. Суммы ранее созданных заявок сохранены без изменений.'
  } catch (e) {
    error.value = e instanceof Error ? e.message : 'Ошибка сохранения'
  } finally {
    saving.value = false
  }
}
</script>

<template>
  <NSpace vertical>
    <template v-if="config">
      <NCheckbox v-model:checked="config.enabled">Автоматически считать плановую сумму новых заявок</NCheckbox>
      <div class="prices">
        <label>Фиксированная оплата за заявку, ₽
          <NInputNumber v-model:value="config.fixed" :min="0" :precision="2" />
        </label>
        <label v-for="w in works" :key="w">{{ w }}, ₽
          <NInputNumber v-model:value="config.prices[w]" :min="0" :precision="2" placeholder="Нет цены" clearable />
        </label>
      </div>
      <small>Пустая цена требует ручного расчёта. Для бесплатной работы укажите 0.</small>
      <NCheckbox v-model:checked="config.travel">Рассчитывать расходы на бензин</NCheckbox>
      <template v-if="config.travel">
        <div class="prices">
          <label>Цена бензина, ₽/л<NInputNumber v-model:value="config.fuel_price" :min="0.01" :precision="2" /></label>
          <label>Расход, л/100 км<NInputNumber v-model:value="config.consumption" :min="0.01" :precision="2" /></label>
        </div>
        <NCheckbox v-model:checked="config.round_trip">Включать обратный путь до офиса</NCheckbox>
        <NCheckbox v-model:checked="config.charge_fuel">Добавлять бензин к сумме для клиента</NCheckbox>
        <strong>Офисы выезда</strong>
        <div v-for="s in subdivisions" :key="s.id">
          <NCheckbox :checked="config.offices.some(o => o.id === s.id)" @update:checked="toggle(s.id, $event)">
            {{ s.name }} · {{ s.address }}
          </NCheckbox>
        </div>
        <div v-for="office in config.offices" :key="office.id" class="prices">
          <div>{{ subdivisions.find(s => s.id === office.id)?.name ?? 'Недоступный офис №' + office.id }}
            <NSpace>
              <NButton size="small" @click="locate(office, subdivisions.find(s => s.id === office.id)?.address ?? '')">По адресу</NButton>
              <NButton size="small" @click="toggle(office.id, false)">Убрать</NButton>
            </NSpace>
          </div>
          <label>Широта<NInputNumber v-model:value="office.lat" :min="-90" :max="90" :show-button="false" /></label>
          <label>Долгота<NInputNumber v-model:value="office.lon" :min="-180" :max="180" :show-button="false" /></label>
        </div>
      </template>
      <NButton type="primary" :loading="saving" @click="save">Сохранить прайс и выезд</NButton>
    </template>
    <NAlert v-if="error" type="error">{{ error }}</NAlert>
    <NAlert v-if="message" type="success">{{ message }}</NAlert>
  </NSpace>
</template>

<style scoped>
.prices { display: grid; grid-template-columns: repeat(auto-fit,minmax(min(100%,220px),1fr)); gap: 12px; max-width: 900px; }
</style>
