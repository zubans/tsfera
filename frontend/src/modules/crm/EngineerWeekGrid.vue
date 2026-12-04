<script setup lang="ts">
import { computed, ref } from 'vue'
import { NTag } from 'naive-ui'
import type { CalendarEvent, UserBrief } from '@/shared/types/domain'

// Недельная почасовая сетка по каждому инженеру (по 2 карточки в ряд):
// позволяет сразу видеть свободные окна нескольких инженеров на всю неделю.

const props = defineProps<{
  engineers: UserBrief[]
  days: Date[]
  events: CalendarEvent[]
  canCreate: boolean
  canUpdate: boolean
}>()

const emit = defineEmits<{
  (e: 'open', ev: CalendarEvent): void
  (e: 'create', payload: { engineerId: number; start: Date; end: Date }): void
  (e: 'move', payload: { ev: CalendarEvent; engineerId: number; start: Date; end: Date }): void
}>()

const HOUR_PX = 38
const SNAP_MIN = 15

function toISODate(d: Date): string {
  const pad = (n: number) => String(n).padStart(2, '0')
  return `${d.getFullYear()}-${pad(d.getMonth() + 1)}-${pad(d.getDate())}`
}

function eventDateKey(iso: string): string {
  const d = new Date(iso)
  return Number.isNaN(d.getTime()) ? iso.slice(0, 10) : toISODate(d)
}

const todayISO = computed(() => {
  // Привязываемся к обновляемому списку дней, чтобы подсветка «сегодня» не устаревала при открытой вкладке.
  void props.days.length
  return toISODate(new Date())
})

const dayKeys = computed(() => props.days.map((d) => toISODate(d)))

// Границы сетки: 08:00–20:00 по умолчанию, расширяются, если есть более ранние или поздние заявки (включая конец в 00:00).
const gridBounds = computed(() => {
  let minHour = 8
  let maxHour = 20
  for (const ev of props.events) {
    const s = new Date(ev.start)
    const e = new Date(ev.end)
    if (!Number.isNaN(s.getTime())) minHour = Math.min(minHour, s.getHours())
    if (!Number.isNaN(e.getTime())) {
      if (!Number.isNaN(s.getTime()) && e > s && toISODate(e) !== toISODate(s)) {
        maxHour = 24
      } else {
        const endHour = e.getHours() + (e.getMinutes() > 0 ? 1 : 0)
        if (endHour > 0) maxHour = Math.max(maxHour, Math.min(24, endHour))
      }
    }
  }
  return { fromMin: minHour * 60, toMin: Math.max(maxHour, minHour + 1) * 60 }
})

const hours = computed(() => {
  const out: number[] = []
  for (let m = gridBounds.value.fromMin; m < gridBounds.value.toMin; m += 60) {
    out.push(m)
  }
  return out
})

const gridHeight = computed(
  () => ((gridBounds.value.toMin - gridBounds.value.fromMin) / 60) * HOUR_PX
)

const weekRangeLabel = computed(() => {
  if (props.days.length === 0) return ''
  const first = props.days[0]
  const last = props.days[props.days.length - 1]
  const fmt = (d: Date) => d.toLocaleDateString('ru-RU', { day: 'numeric', month: 'short' })
  return `${fmt(first)} – ${fmt(last)}`
})

function hhmm(iso: string): string {
  const d = new Date(iso)
  if (Number.isNaN(d.getTime())) return '--:--'
  return d.toLocaleTimeString('ru-RU', { hour: '2-digit', minute: '2-digit' })
}

function dayHeaderLabel(d: Date): string {
  return d.toLocaleDateString('ru-RU', { weekday: 'short', day: '2-digit', month: '2-digit' })
}

interface PlacedWeekEvent {
  ev: CalendarEvent
  secondary: boolean
  overlap: boolean
  style: { top: string; height: string; backgroundColor: string }
}

function minutesInDay(iso: string, day: Date): number {
  const d = new Date(iso)
  const dayStart = new Date(day)
  dayStart.setHours(0, 0, 0, 0)
  return (d.getTime() - dayStart.getTime()) / 60000
}

function placedFor(eng: UserBrief, day: Date, dayKey: string): PlacedWeekEvent[] {
  const mine = props.events
    .filter(
      (ev) =>
        eventDateKey(ev.start) === dayKey &&
        (ev.engineer_id === eng.id || (ev.executor_ids ?? []).includes(eng.id))
    )
    .sort((a, b) => a.start.localeCompare(b.start))

  const { fromMin, toMin } = gridBounds.value
  const out: PlacedWeekEvent[] = []
  mine.forEach((ev, idx) => {
    const startMin = Math.max(minutesInDay(ev.start, day), fromMin)
    const endMin = Math.min(minutesInDay(ev.end, day), toMin)
    if (endMin <= startMin) return
    const overlap = mine.some(
      (o, j) =>
        j !== idx &&
        !o.is_duty &&
        !ev.is_duty &&
        new Date(o.start) < new Date(ev.end) &&
        new Date(o.end) > new Date(ev.start)
    )
    out.push({
      ev,
      secondary: ev.engineer_id !== eng.id,
      overlap,
      style: {
        top: `${((startMin - fromMin) / 60) * HOUR_PX}px`,
        height: `${Math.max(((endMin - startMin) / 60) * HOUR_PX, 20)}px`,
        backgroundColor: ev.color || eng.color || '#2563eb'
      }
    })
  })
  return out
}

function countWeekEvents(engId: number): number {
  const keys = new Set(dayKeys.value)
  return props.events.filter(
    (ev) =>
      keys.has(eventDateKey(ev.start)) &&
      (ev.engineer_id === engId || (ev.executor_ids ?? []).includes(engId))
  ).length
}

const nowLineTop = computed(() => {
  const now = new Date()
  const mins = now.getHours() * 60 + now.getMinutes()
  const { fromMin, toMin } = gridBounds.value
  if (mins < fromMin || mins > toMin) return null
  return `${((mins - fromMin) / 60) * HOUR_PX}px`
})

function clickedDate(day: Date, e: MouseEvent | DragEvent): Date {
  const el = e.currentTarget as HTMLElement
  const rect = el.getBoundingClientRect()
  const offsetPx = rect.height > 0 ? Math.max(0, e.clientY - rect.top) : 0
  const rawMin = gridBounds.value.fromMin + (offsetPx / HOUR_PX) * 60
  const snapped = Math.floor(rawMin / SNAP_MIN) * SNAP_MIN
  const d = new Date(day)
  d.setHours(0, 0, 0, 0)
  return new Date(d.getTime() + snapped * 60000)
}

function onCellClick(eng: UserBrief, day: Date, e: MouseEvent) {
  if (!props.canCreate) return
  const start = clickedDate(day, e)
  const end = new Date(start.getTime() + 60 * 60000)
  emit('create', { engineerId: eng.id, start, end })
}

const dragging = ref<CalendarEvent | null>(null)

function onDragStart(ev: CalendarEvent, e: DragEvent) {
  if (!props.canUpdate) return
  dragging.value = ev
  e.dataTransfer?.setData('text/plain', String(ev.id))
}

function onDropCell(eng: UserBrief, day: Date, e: DragEvent) {
  const ev = dragging.value
  dragging.value = null
  if (!ev || !props.canUpdate) return
  const oldStart = new Date(ev.start)
  const oldEnd = new Date(ev.end)
  const durMs = Math.max(oldEnd.getTime() - oldStart.getTime(), 30 * 60000)
  const start = clickedDate(day, e)
  emit('move', { ev, engineerId: eng.id, start, end: new Date(start.getTime() + durMs) })
}

function eventTooltip(ev: CalendarEvent): string {
  const parts = [`${hhmm(ev.start)}–${hhmm(ev.end)} · ${ev.contractor_name}`]
  if (ev.address_text) parts.push(ev.address_text)
  if (ev.work_types?.length) parts.push(`Работы: ${ev.work_types.join(', ')}`)
  if (ev.special_notes) parts.push(`Примечания: ${ev.special_notes}`)
  return parts.join('\n')
}
</script>

<template>
  <div v-if="engineers.length === 0" class="week-empty">
    Нет инженеров для отображения — измените фильтр подразделений или исполнителей.
  </div>
  <div v-else class="week-engineers-grid" :class="{ single: engineers.length === 1 }">
    <div v-for="eng in engineers" :key="eng.id" class="eng-week-card">
      <div class="eng-week-head">
        <div class="eng-week-title">
          <span class="dot" :style="{ background: eng.color || '#2563eb' }" />
          <strong>{{ eng.full_name || eng.username }}</strong>
          <span class="muted range-lbl">{{ weekRangeLabel }}</span>
        </div>
        <NTag size="small" :bordered="false">{{ countWeekEvents(eng.id) }} заявок</NTag>
      </div>

      <div class="eng-week-scroll">
        <div class="eng-week-table">
          <div class="corner" />
          <div
            v-for="(day, idx) in days"
            :key="dayKeys[idx]"
            class="day-head"
            :class="{
              today: dayKeys[idx] === todayISO,
              weekend: day.getDay() === 0 || day.getDay() === 6
            }"
          >
            {{ dayHeaderLabel(day) }}
          </div>

          <div class="time-col" :style="{ height: `${gridHeight}px` }">
            <div
              v-for="m in hours"
              :key="m"
              class="hour-lbl"
              :style="{ top: `${((m - gridBounds.fromMin) / 60) * HOUR_PX}px` }"
            >
              {{ String(Math.floor(m / 60)).padStart(2, '0') }}
            </div>
          </div>

          <div
            v-for="(day, idx) in days"
            :key="`col-${eng.id}-${dayKeys[idx]}`"
            class="day-col"
            :class="{
              today: dayKeys[idx] === todayISO,
              weekend: day.getDay() === 0 || day.getDay() === 6,
              clickable: canCreate
            }"
            :style="{ height: `${gridHeight}px` }"
            @click="onCellClick(eng, day, $event)"
            @dragover.prevent
            @drop.prevent="onDropCell(eng, day, $event)"
          >
            <div
              v-for="m in hours"
              :key="m"
              class="hour-line"
              :style="{ top: `${((m - gridBounds.fromMin) / 60) * HOUR_PX}px` }"
            />
            <div
              v-if="dayKeys[idx] === todayISO && nowLineTop"
              class="now-line"
              :style="{ top: nowLineTop }"
            />

            <div
              v-for="item in placedFor(eng, day, dayKeys[idx])"
              :key="item.ev.id"
              class="week-ev"
              :class="{
                done: item.ev.is_complete || item.ev.status === 2,
                secondary: item.secondary,
                overlap: item.overlap
              }"
              :style="item.style"
              :draggable="canUpdate"
              :title="eventTooltip(item.ev)"
              @dragstart.stop="onDragStart(item.ev, $event)"
              @click.stop="emit('open', item.ev)"
            >
              <div class="week-ev-time">
                <span v-if="item.ev.is_complete || item.ev.status === 2">✓ </span>
                {{ hhmm(item.ev.start) }}–{{ hhmm(item.ev.end) }}
                <span v-if="item.ev.is_duty" class="duty-pill">Дежурная</span>
              </div>
              <div class="week-ev-text">{{ item.ev.address_text || item.ev.contractor_name }}</div>
              <div v-if="item.ev.address_text" class="week-ev-sub">{{ item.ev.contractor_name }}</div>
              <div v-if="item.ev.special_notes && !item.ev.notes_viewed" class="week-ev-unread">
                Особые заметки не просмотрены
              </div>
            </div>
          </div>
        </div>
      </div>
    </div>
  </div>
</template>

<style scoped>
.week-empty {
  padding: 32px;
  text-align: center;
  color: #64748b;
  background: #fff;
  border: 1px solid #e2e8f0;
  border-radius: 10px;
}
.week-engineers-grid {
  display: grid;
  grid-template-columns: repeat(2, minmax(0, 1fr));
  gap: 12px;
}
.week-engineers-grid.single {
  grid-template-columns: 1fr;
}
@media (max-width: 1180px) {
  .week-engineers-grid {
    grid-template-columns: 1fr;
  }
}
.eng-week-card {
  background: #fff;
  border: 1px solid #e2e8f0;
  border-radius: 10px;
  overflow: hidden;
  display: flex;
  flex-direction: column;
}
.eng-week-head {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 8px;
  padding: 8px 12px;
  background: #f8fafc;
  border-bottom: 1px solid #e2e8f0;
}
.eng-week-title {
  display: flex;
  align-items: center;
  gap: 8px;
  min-width: 0;
  font-size: 13px;
}
.eng-week-title strong {
  white-space: nowrap;
  overflow: hidden;
  text-overflow: ellipsis;
}
.range-lbl {
  font-size: 11px;
  white-space: nowrap;
}
.muted {
  color: #64748b;
}
.dot {
  width: 10px;
  height: 10px;
  border-radius: 50%;
  flex-shrink: 0;
}
.eng-week-scroll {
  overflow-x: auto;
}
.eng-week-table {
  display: grid;
  grid-template-columns: 32px repeat(7, minmax(74px, 1fr));
}
.corner {
  border-bottom: 1px solid #e2e8f0;
  border-right: 1px solid #e2e8f0;
  background: #f8fafc;
}
.day-head {
  font-size: 11px;
  font-weight: 600;
  text-align: center;
  padding: 5px 2px;
  border-bottom: 1px solid #e2e8f0;
  border-right: 1px solid #f1f5f9;
  background: #f8fafc;
  color: #334155;
  white-space: nowrap;
}
.day-head.weekend {
  background: #f1f5f9;
  color: #64748b;
}
.day-head.today {
  background: #fef9c3;
  color: #854d0e;
}
.time-col {
  position: relative;
  border-right: 1px solid #e2e8f0;
  background: #f8fafc;
}
.hour-lbl {
  position: absolute;
  right: 4px;
  font-size: 10px;
  color: #64748b;
  line-height: 1;
  transform: translateY(-2px);
}
.day-col {
  position: relative;
  border-right: 1px solid #f1f5f9;
  background: #fff;
}
.day-col.weekend {
  background: #f8fafc;
}
.day-col.today {
  background: #fefce8;
}
.day-col.clickable {
  cursor: crosshair;
}
.hour-line {
  position: absolute;
  left: 0;
  right: 0;
  border-top: 1px solid #f1f5f9;
  pointer-events: none;
}
.now-line {
  position: absolute;
  left: 0;
  right: 0;
  border-top: 2px solid #ef4444;
  z-index: 3;
  pointer-events: none;
}
.week-ev {
  position: absolute;
  left: 2px;
  right: 2px;
  border-radius: 5px;
  padding: 2px 4px;
  color: #fff;
  font-size: 10px;
  line-height: 1.2;
  overflow: hidden;
  cursor: pointer;
  z-index: 2;
  box-shadow: 0 1px 2px rgba(15, 23, 42, 0.15);
}
.week-ev:hover {
  filter: brightness(0.95);
  z-index: 4;
}
.week-ev.done {
  opacity: 0.85;
}
.week-ev.secondary {
  border: 1.5px dashed #fff;
}
.week-ev.overlap {
  left: 8px;
  outline: 2px solid #f97316;
}
.week-ev-time {
  font-weight: 700;
  white-space: nowrap;
  overflow: hidden;
  text-overflow: ellipsis;
}
.duty-pill {
  margin-left: 3px;
  padding: 0 3px;
  border-radius: 3px;
  background: rgba(254, 243, 199, 0.9);
  color: #92400e;
  font-size: 9px;
}
.week-ev-text {
  overflow: hidden;
  display: -webkit-box;
  -webkit-line-clamp: 2;
  -webkit-box-orient: vertical;
}
.week-ev-sub {
  opacity: 0.9;
  white-space: nowrap;
  overflow: hidden;
  text-overflow: ellipsis;
}
.week-ev-unread {
  margin-top: 1px;
  font-size: 9px;
  font-weight: 600;
  background: rgba(185, 28, 28, 0.85);
  border-radius: 3px;
  padding: 0 3px;
}
</style>
