import { defineStore } from 'pinia'
import { ref } from 'vue'
import { getAssignmentSummary, listAssignments } from '@/shared/api/assignments'
import type { Assignment, AssignmentCounts } from '@/shared/types/domain'
import type { WSMessage } from '@/shared/composables/useWebSocket'

export interface AssignmentAlert {
  seq: number
  kind: 'assigned' | 'reminder'
  assignment: Assignment
}

// Задачник в шапке: счётчики, мои активные задачи, открытая мини-карточка и форма постановки.
export const useAssignmentsStore = defineStore('assignments', () => {
  const counts = ref<AssignmentCounts>({ active: 0, planned: 0, urgent: 0, overdue: 0 })
  const myActive = ref<Assignment[]>([])
  const cardId = ref<number | null>(null)
  const formOpen = ref(false)
  const editing = ref<Assignment | null>(null)
  // revision растёт при любом изменении задач, чтобы открытый журнал перечитал данные.
  const revision = ref(0)
  const alert = ref<AssignmentAlert | null>(null)
  let alertSeq = 0
  let userId = 0

  async function refresh(currentUserId?: number): Promise<void> {
    if (currentUserId) userId = currentUserId
    const [summary, mine] = await Promise.allSettled([
      getAssignmentSummary(),
      userId ? listAssignments({ statuses: [1, 2], assigned_user_id: userId, limit: 30 }) : Promise.resolve([])
    ])
    if (summary.status === 'fulfilled' && summary.value) counts.value = summary.value
    if (mine.status === 'fulfilled') myActive.value = mine.value ?? []
  }

  function openCard(id: number): void {
    cardId.value = id
  }

  function closeCard(): void {
    cardId.value = null
  }

  function openForm(item: Assignment | null = null): void {
    editing.value = item
    formOpen.value = true
  }

  function changed(): void {
    revision.value++
    void refresh()
  }

  function handleWsEvent(msg: WSMessage): void {
    switch (msg.type) {
      case 'assignment:assigned':
      case 'assignment:reminder': {
        alert.value = {
          seq: ++alertSeq,
          kind: msg.type === 'assignment:assigned' ? 'assigned' : 'reminder',
          assignment: msg.payload as Assignment
        }
        changed()
        break
      }
      case 'assignment:changed':
        changed()
        break
    }
  }

  return {
    counts,
    myActive,
    cardId,
    formOpen,
    editing,
    revision,
    alert,
    refresh,
    openCard,
    closeCard,
    openForm,
    changed,
    handleWsEvent
  }
})
