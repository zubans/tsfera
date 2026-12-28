<script setup lang="ts">
import { ref, computed, watch } from 'vue'
import {
  NModal,
  NCard,
  NDescriptions,
  NDescriptionsItem,
  NTag,
  NSpace,
  NButton,
  NSpin,
  NAlert,
  NEmpty
} from 'naive-ui'
import { requestJSON, ApiError } from '@/shared/api/http'
import { openPrintTab } from '@/shared/api/download'
import { formatDateTime, formatMoneyRUB } from '@/shared/utils/format'
import type { Certificate, CRMEnums } from '@/shared/types/domain'

const props = defineProps<{
  show: boolean
  certificateId: number | null
  enums?: CRMEnums
}>()

const emit = defineEmits<{
  (e: 'update:show', value: boolean): void
}>()

const loading = ref(false)
const errorMsg = ref('')
const cert = ref<Certificate | null>(null)

watch(
  () => [props.show, props.certificateId] as const,
  async ([visible, id]) => {
    if (!visible || !id) return
    loading.value = true
    errorMsg.value = ''
    cert.value = null
    try {
      cert.value = await requestJSON<Certificate>(`/api/v1/crm/certificates/${id}`)
    } catch (err) {
      errorMsg.value = err instanceof ApiError ? err.message : 'Не удалось загрузить акт'
    } finally {
      loading.value = false
    }
  },
  { immediate: true }
)

const statusLabel = computed(() => {
  const st = cert.value?.status
  if (!st) return '—'
  return props.enums?.document_statuses?.find((s) => s.id === st)?.label || `Статус ${st}`
})

const paymentLabel = computed(() => {
  const pm = cert.value?.payment_method
  if (!pm) return '—'
  return props.enums?.payment_options?.find((p) => p.key === pm)?.label || pm
})

const legacyPartsText = computed(() => {
  const raw = cert.value?.source_data?.parts
  return typeof raw === 'string' && raw.trim() ? raw.trim() : ''
})

const executorsText = computed(() => {
  const c = cert.value
  if (!c) return '—'
  if (c.executors && c.executors.length > 0) {
    return c.executors
      .map((ex) => `${ex.full_name || `#${ex.user_id}`} (${formatMoneyRUB(ex.sum)})`)
      .join(', ')
  }
  return c.engineer_name || (c.engineer_id ? `#${c.engineer_id}` : '—')
})

const equipmentList = computed(() => {
  const list = cert.value?.equipments ?? []
  return list.map((eq) => ({
    ...eq,
    equipment_name: (eq as { equipment_name?: string }).equipment_name || `#${eq.equipment_id}`
  }))
})

const telemetryRows = computed(() => {
  const r = cert.value?.results
  if (!r) return []
  return [
    { label: 'Разрежение дымохода', value: r.smoke_channel_vacuum },
    { label: 'Давление газа в магистрали', value: r.gas_pressure_in_the_pipeline },
    { label: 'Давление газа на горелке', value: r.burner_gas_pressure },
    { label: 'Рабочее давление', value: r.working_pressure },
    { label: 'Давление РБ отопления', value: r.heating_expansion_tank_pressure },
    { label: 'Давление РБ ГВС', value: r.DHW_expansion_tank_pressure },
    { label: 'Расход ГВС', value: r.DHW_flow },
    { label: 'Настройка частичной нагрузки', value: r.partial_heat_setting },
    { label: 'Напряжение сети', value: r.voltage },
    { label: 'Тип теплоносителя', value: r.type_of_coolant },
    { label: 'Параметры теплоносителя', value: r.coolant_parameters }
  ]
})

function close() {
  emit('update:show', false)
}
</script>

<template>
  <NModal
    :show="show"
    preset="card"
    :title="cert ? `Акт выполненных работ №${cert.id}` : 'Акт выполненных работ'"
    style="width: min(860px, 95vw)"
    :bordered="false"
    @update:show="(v) => emit('update:show', v)"
  >
    <template #header-extra>
      <NButton
        v-if="cert"
        size="small"
        type="primary"
        secondary
        @click="openPrintTab(`/api/v1/crm/certificates/${cert.id}/print`)"
      >
        Печать
      </NButton>
    </template>

    <NSpin :show="loading">
      <NAlert v-if="errorMsg" type="error" style="margin-bottom: 12px">{{ errorMsg }}</NAlert>
      <div v-else-if="cert" class="cert-view-sections">
        <NCard size="small" title="Основная информация">
          <NDescriptions :column="1" label-placement="left" bordered size="small">
            <NDescriptionsItem label="Контрагент">
              {{ cert.contractor_name || `#${cert.contractor_id}` }}
            </NDescriptionsItem>
            <NDescriptionsItem label="Адрес">
              {{ cert.address_text || `#${cert.address_id}` }}
            </NDescriptionsItem>
            <NDescriptionsItem label="Договор ТО">
              {{
                cert.without_maintenance_contract
                  ? 'Без договора ТО'
                  : cert.maintenance_contract_id
                    ? `№${cert.maintenance_contract_id}`
                    : '—'
              }}
            </NDescriptionsItem>
            <NDescriptionsItem label="Виды работ">
              <NSpace v-if="(cert.work_types ?? []).length" :size="4" wrap>
                <NTag v-for="wt in cert.work_types" :key="wt" size="small" :bordered="false">
                  {{ wt.trim() }}
                </NTag>
              </NSpace>
              <span v-else>—</span>
            </NDescriptionsItem>
            <NDescriptionsItem label="Исполнитель">
              {{ executorsText }}
            </NDescriptionsItem>
            <NDescriptionsItem label="Дата работ">
              {{ formatDateTime(cert.work_date) }}
            </NDescriptionsItem>
            <NDescriptionsItem label="Комментарий">
              <span class="pre-wrap">{{ cert.comment || '—' }}</span>
            </NDescriptionsItem>
            <NDescriptionsItem label="Запчасти">
              <div v-if="(cert.spare_parts ?? []).length">
                <div v-for="(sp, idx) in cert.spare_parts" :key="idx">
                  {{ sp.name }} — {{ sp.quantity }} × {{ formatMoneyRUB(sp.price) }}
                </div>
              </div>
              <span v-if="legacyPartsText" class="pre-wrap">{{ legacyPartsText }}</span>
              <span v-if="!(cert.spare_parts ?? []).length && !legacyPartsText">—</span>
            </NDescriptionsItem>
            <NDescriptionsItem label="Стоимость запчастей">
              {{ formatMoneyRUB(cert.cost_of_parts || 0) }}
            </NDescriptionsItem>
            <NDescriptionsItem label="Сумма / Оплачено">
              <strong>{{ formatMoneyRUB(cert.total_amount) }}</strong>
              <span v-if="cert.paid_amount !== cert.total_amount">
                (оплачено: {{ formatMoneyRUB(cert.paid_amount) }})
              </span>
            </NDescriptionsItem>
            <NDescriptionsItem label="Статус">
              {{ statusLabel }}
            </NDescriptionsItem>
            <NDescriptionsItem label="Номер квитанции">
              {{ cert.receipt_number || '—' }}
            </NDescriptionsItem>
            <NDescriptionsItem label="Способ оплаты">
              {{ paymentLabel }}
            </NDescriptionsItem>
            <NDescriptionsItem label="Особые отметки">
              <span class="pre-wrap">{{ cert.special_notes || '—' }}</span>
            </NDescriptionsItem>
            <NDescriptionsItem label="Прочие отметки">
              <span class="pre-wrap">{{ cert.other_note || '—' }}</span>
            </NDescriptionsItem>
          </NDescriptions>
        </NCard>

        <NCard size="small" title="Оборудование клиента">
          <NSpace v-if="equipmentList.length" :size="8" wrap>
            <div v-for="eq in equipmentList" :key="eq.id" class="eq-card">
              <div><strong>Наименование:</strong> {{ eq.equipment_name || 'Не указано' }}</div>
              <div><strong>Серийный номер:</strong> {{ eq.serial_number || 'Не указан' }}</div>
            </div>
          </NSpace>
          <NEmpty v-else size="small" description="Не указано" />
        </NCard>

        <NCard size="small" title="Результаты испытаний">
          <NDescriptions :column="2" label-placement="left" bordered size="small">
            <NDescriptionsItem v-for="row in telemetryRows" :key="row.label" :label="row.label">
              {{ row.value || 'Не указано' }}
            </NDescriptionsItem>
          </NDescriptions>
        </NCard>

        <NCard size="small" title="Рекомендации">
          <span class="pre-wrap">{{ cert.recommendation || 'Не указано' }}</span>
        </NCard>
      </div>
    </NSpin>

    <template #footer>
      <NSpace justify="end">
        <NButton @click="close">Закрыть</NButton>
      </NSpace>
    </template>
  </NModal>
</template>

<style scoped>
.cert-view-sections {
  display: flex;
  flex-direction: column;
  gap: 12px;
}
.pre-wrap {
  white-space: pre-wrap;
}
.eq-card {
  border: 1px solid #e2e8f0;
  border-radius: 6px;
  padding: 8px 12px;
  font-size: 13px;
  min-width: 220px;
}
</style>
