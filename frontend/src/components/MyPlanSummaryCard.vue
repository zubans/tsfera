<script setup lang="ts">
import { computed, onMounted, ref, watch } from 'vue'
import { NAlert, NButton, NProgress, NSpin } from 'naive-ui'
import { ApiError } from '@/shared/api/http'
import { getMyPlanSummary } from '@/shared/api/assignments'
import { useRealtimeStore } from '@/stores/realtime'
import type { MyPlanSummary, PlanPeriodSummary } from '@/shared/types/domain'

// Личный план инженера: норма на сегодня и на месяц против оплаченной выработки по актам.
const props = defineProps<{ compact?: boolean }>()

const realtime = useRealtimeStore()
const data = ref<MyPlanSummary | null>(null)
const loading = ref(false)
const error = ref('')

const money = new Intl.NumberFormat('ru-RU', { maximumFractionDigits: 0 })
function rub(v: number): string {
  return `${money.format(Math.round(v || 0))} ₽`
}

function percent(p: PlanPeriodSummary): number {
  if (p.percent != null) return Math.round(p.percent)
  return p.plan_amount > 0 ? Math.round((p.fact_amount / p.plan_amount) * 100) : 0
}

function barStatus(p: PlanPeriodSummary): 'success' | 'warning' | 'default' {
  const v = percent(p)
  if (v >= 100) return 'success'
  return v >= 50 ? 'default' : 'warning'
}

const rateLabel = computed(() => {
  const r = data.value?.plan_rate ?? 1
  return r === 1 ? '' : `ставка ${String(r).replace('.', ',')}`
})

async function load() {
  loading.value = true
  error.value = ''
  try {
    data.value = await getMyPlanSummary()
  } catch (err) {
    error.value = err instanceof ApiError ? err.message : 'Не удалось загрузить план'
  } finally {
    loading.value = false
  }
}

onMounted(load)
// Акты и заявки меняют факт: обновляем сводку вместе с календарём.
watch(() => realtime.calendarRevision, () => void load())
</script>

<template>
  <NSpin :show="loading" size="small">
    <NAlert v-if="error" type="warning" :bordered="false">
      {{ error }}
      <NButton text size="tiny" type="primary" style="margin-left: 6px" @click="load">Повторить</NButton>
    </NAlert>
    <div v-else-if="data && !data.has_plan" class="empty">
      План не задан: нет рабочих смен в табеле или норматива подразделения.
    </div>
    <div v-else-if="data" class="plan" :class="{ compact: props.compact }">
      <div class="plan-card" data-test="plan-today">
        <div class="plan-head">
          <span class="plan-title">Сегодня</span>
          <span v-if="rateLabel" class="plan-rate">{{ rateLabel }}</span>
        </div>
        <template v-if="data.today.plan_days > 0">
          <div class="plan-line">
            План: <b>{{ rub(data.today.plan_amount) }}</b> · Выполнено: <b>{{ rub(data.today.fact_amount) }}</b> ·
            Осталось: <b>{{ rub(data.today.remaining) }}</b>
          </div>
          <NProgress
            type="line"
            :percentage="Math.min(100, percent(data.today))"
            :status="barStatus(data.today)"
            :height="10"
            indicator-placement="inside"
          />
        </template>
        <div v-else class="plan-line">
          Сегодня нет смены по табелю<template v-if="data.today.fact_amount > 0"> · выполнено {{ rub(data.today.fact_amount) }}</template>
        </div>
      </div>
      <div class="plan-card" data-test="plan-month">
        <div class="plan-head">
          <span class="plan-title">Месяц</span>
          <span class="plan-percent">{{ percent(data.month) }}%</span>
        </div>
        <div class="plan-line">
          Смен: <b>{{ data.month.plan_days }}</b> · План: <b>{{ rub(data.month.plan_amount) }}</b> · Факт:
          <b>{{ rub(data.month.fact_amount) }}</b>
        </div>
        <NProgress
          type="line"
          :percentage="Math.min(100, percent(data.month))"
          :status="barStatus(data.month)"
          :height="10"
          indicator-placement="inside"
        />
        <div class="plan-sub">Осталось до плана: {{ rub(data.month.remaining) }}</div>
      </div>
    </div>
  </NSpin>
</template>

<style scoped>
.plan {
  display: grid;
  grid-template-columns: repeat(auto-fit, minmax(280px, 1fr));
  gap: 12px;
}
.plan.compact {
  grid-template-columns: 1fr;
  gap: 8px;
}
.plan-card {
  background: #fff;
  border: 1px solid #e2e8f0;
  border-radius: 8px;
  padding: 10px 12px;
}
.plan-head {
  display: flex;
  justify-content: space-between;
  align-items: baseline;
  margin-bottom: 4px;
}
.plan-title {
  font-weight: 700;
}
.plan-rate,
.plan-sub {
  font-size: 12px;
  color: #64748b;
}
.plan-percent {
  font-weight: 700;
  color: #0f172a;
}
.plan-line {
  font-size: 13px;
  margin-bottom: 6px;
}
.plan-sub {
  margin-top: 4px;
}
.empty {
  font-size: 13px;
  color: #64748b;
}
</style>
