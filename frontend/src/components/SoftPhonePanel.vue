<script setup lang="ts">
import { computed, ref, watch, onUnmounted } from 'vue'
import { NModal, NSpace, NInput, NButton, NAlert, NText } from 'naive-ui'
import { useRealtimeStore } from '@/stores/realtime'
import { useSoftPhone } from '@/shared/composables/useSoftPhone'
import { ApiError, requestJSON } from '@/shared/api/http'

const show = defineModel<boolean>('show', { default: false })
const realtime = useRealtimeStore()
const phone = useSoftPhone()
const { registered, status, error, incoming, peer, session, remoteAudio } = phone
const number = ref('')
const callbackLoading = ref(false)
const callbackError = ref('')
const callbackSuccess = ref('')

const hasWebRTC = computed(() => {
  const c = realtime.softPhone
  return Boolean(c.enabled && c.ws_url && c.login && c.domain && c.password)
})
const canCallback = computed(() => Boolean(realtime.softPhone.callback_enabled))

watch(() => JSON.stringify(realtime.softPhone), () => {
  const config = realtime.softPhone
  if (hasWebRTC.value) phone.connect(config)
  else phone.disconnect()
}, { immediate: true })
watch(incoming, value => { if (value) show.value = true })
onUnmounted(phone.disconnect)

async function callViaVpbx(): Promise<void> {
  const target = number.value.trim()
  if (!target || callbackLoading.value) return
  callbackLoading.value = true
  callbackError.value = ''
  callbackSuccess.value = ''
  try {
    await requestJSON<{ status: string; command_id: string }>('/api/v1/crm/calls/callback', {
      method: 'POST',
      body: JSON.stringify({ to_number: target })
    })
    callbackSuccess.value = `Вызов отправлен в ВАТС. Примите входящий на вн. ${realtime.softPhone.abonent_id || 'линии'}, затем пойдёт соединение с ${target}.`
  } catch (err) {
    callbackError.value = err instanceof ApiError ? err.message : 'Не удалось инициировать звонок через ВАТС'
  } finally {
    callbackLoading.value = false
  }
}
</script>

<template>
  <NModal v-model:show="show" preset="card" title="Телефон" style="width: 460px">
    <NSpace vertical>
      <div v-if="hasWebRTC">{{ status }}<span v-if="peer"> — {{ peer }}</span></div>
      <NText v-else-if="canCallback" depth="3">
        Режим звонка через ВАТС MANGO (вн. {{ realtime.softPhone.abonent_id }}): сначала зазвонит ваш телефон, затем пойдёт соединение с абонентом.
      </NText>
      <div v-else>{{ status }}</div>
      <NAlert v-if="error && hasWebRTC" type="error">{{ error }}</NAlert>
      <NAlert v-if="callbackError" type="error">{{ callbackError }}</NAlert>
      <NAlert v-if="callbackSuccess" type="success">{{ callbackSuccess }}</NAlert>
      <NInput
        v-model:value="number"
        placeholder="Телефон (+79...) или внутренний номер"
        :disabled="!!session || callbackLoading"
        @keyup.enter="canCallback && !registered ? callViaVpbx() : phone.call(number)"
      />
      <NSpace>
        <NButton
          v-if="canCallback"
          type="primary"
          :loading="callbackLoading"
          :disabled="!number.trim() || !!session"
          @click="callViaVpbx"
        >
          Позвонить через ВАТС
        </NButton>
        <template v-if="hasWebRTC">
          <NButton v-if="!registered" @click="phone.connect(realtime.softPhone)">Подключить SIP</NButton>
          <NButton :disabled="!registered || !!session" @click="phone.call(number)">Позвонить (SIP)</NButton>
          <NButton v-if="incoming" type="primary" @click="phone.answer">Ответить</NButton>
          <NButton v-if="session" type="error" @click="phone.hangup">Завершить</NButton>
          <NButton v-if="registered && !session" @click="phone.disconnect">Отключить</NButton>
        </template>
      </NSpace>
    </NSpace>
  </NModal>
  <!-- Плеер остаётся смонтированным при закрытии окна во время разговора. -->
  <audio ref="remoteAudio" autoplay controls v-show="!!session" aria-label="Звук звонка" />
</template>
