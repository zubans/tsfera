<script setup lang="ts">
import { ref, watch } from 'vue'
import { NSelect, useMessage } from 'naive-ui'
import { requestJSON } from '@/shared/api/http'
import type { Appeal } from '@/shared/types/domain'
const props = defineProps<{ contractor?: number | null; phone?: string; closed?: boolean }>()
const model = defineModel<number | null>({ required: true })
const options = ref<{ label: string; value: number }[]>([])
const message = useMessage()
let serial = 0
async function search(q = '') {
  const current = ++serial
  const params = new URLSearchParams({ limit: '50' })
  if (props.contractor) params.set('contractor_id', String(props.contractor))
  if (q) params.set('q', q)
  const byPhone = !q && props.phone && !props.contractor
  if (byPhone) {
    params.set('phone', props.phone!)
    params.set('include_closed', String(!!props.closed))
  }
  try {
    const data = await requestJSON<{ items: Appeal[] }>(
      '/api/v1/crm/appeals' + (byPhone ? '/candidates' : '') + '?' + params
    )
    if (current !== serial) return
    options.value = (data.items ?? [])
      .filter((a) => props.closed || a.status !== 'closed')
      .map((a) => ({
        value: a.id,
        label: [
          `#${a.id}`,
          a.subject,
          a.contractor_name,
          a.address_text,
          a.equipment_name,
          a.status === 'closed' ? 'Закрыто' : '',
        ]
          .filter(Boolean)
          .join(' · '),
      }))
  } catch (e) {
    message.error(e instanceof Error ? e.message : 'Ошибка поиска')
  }
}
watch(
  () => [props.contractor, props.phone, props.closed],
  (_, old) => {
    if (old) model.value = null
    void search()
  },
  { immediate: true }
)
</script>
<template>
  <NSelect
    v-model:value="model"
    remote
    filterable
    clearable
    :options="options"
    placeholder="Номер, тема, клиент или телефон"
    @search="search"
  />
</template>
