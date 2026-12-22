<script setup lang="ts">
import { ref } from 'vue'
import { NButton, NSpace, NInput, useMessage } from 'naive-ui'
import { useRouter } from 'vue-router'
import { requestJSON } from '@/shared/api/http'
import { useAuthStore } from '@/stores/auth'
import type { CallRecord, Appeal } from '@/shared/types/domain'
import AppealPicker from './AppealPicker.vue'
const props = defineProps<{ call?: CallRecord; task?: number; contractor?: number | null }>()
const emit = defineEmits(['linked'])
const auth = useAuthStore(),
  router = useRouter(),
  message = useMessage()
const selected = ref<number | null>(null),
  subject = ref(''),
  busy = ref(false)
const phone = props.call?.direction === 'outbound' ? props.call.callee_phone : props.call?.caller_phone
async function save(create = false) {
  if (busy.value) return
  busy.value = true
  try {
    const c = props.call
    if (create) {
      const a = await requestJSON<Appeal>('/api/v1/crm/appeals', {
        method: 'POST',
        body: JSON.stringify({
          subject: subject.value,
          phone,
          contractor_id: props.contractor || undefined,
          started_at: c?.started_at ?? new Date().toISOString(),
          task_id: props.task,
          initial_channel: c ? 'phone' : 'other',
          initiative: c?.direction === 'inbound' ? 'client' : 'company',
          call_ids: c ? [c.id] : [],
        }),
      })
      selected.value = a.id
    }
    if (!selected.value) return
    if (!create)
      await requestJSON(
        '/api/v1/crm/appeals/' + selected.value + (props.task ? '/tasks/' + props.task : '/calls/' + c!.id),
        { method: 'POST' }
      )
    message.success('Связано с обращением №' + selected.value)
    subject.value = ''
    emit('linked')
  } catch (e) {
    message.error(e instanceof Error ? e.message : 'Ошибка привязки')
  } finally {
    busy.value = false
  }
}
</script>
<template>
  <section v-if="auth.hasPerm('crm.appeal.view')" style="margin: 12px 0">
    <strong>Обращение клиента</strong>
    <AppealPicker v-model="selected" :phone="phone" :contractor="contractor" closed />
    <NSpace style="margin: 8px 0">
      <NButton v-if="auth.hasPerm('crm.appeal.update')" size="small" :disabled="!selected || busy" @click="save()"
        >Привязать</NButton
      >
      <NButton v-if="selected" size="small" @click="router.push({ path: '/crm/appeals', query: { id: selected } })"
        >Открыть №{{ selected }}</NButton
      >
    </NSpace>
    <NSpace v-if="auth.hasPerm('crm.appeal.create')">
      <NInput v-model:value="subject" placeholder="Новая потребность" />
      <NButton :disabled="!subject.trim() || busy" @click="save(true)">Создать и связать</NButton>
    </NSpace>
  </section>
</template>
