import { requestJSON } from './http'
import type { Assignment, AssignmentCounts, AssignmentInput, MyPlanSummary } from '@/shared/types/domain'

export interface AssignmentQuery {
  q?: string
  statuses?: number[]
  priorities?: number[]
  assigned_user_id?: number | null
  created_by?: number | null
  date_by?: 'created' | 'deadline' | 'completed'
  from?: string
  to?: string
  overdue?: boolean
  limit?: number
  offset?: number
}

export function assignmentQueryString(q: AssignmentQuery): string {
  const params = new URLSearchParams()
  if (q.q?.trim()) params.set('q', q.q.trim())
  if (q.statuses?.length) params.set('statuses', q.statuses.join(','))
  if (q.priorities?.length) params.set('priorities', q.priorities.join(','))
  if (q.assigned_user_id) params.set('assigned_user_id', String(q.assigned_user_id))
  if (q.created_by) params.set('created_by', String(q.created_by))
  if (q.date_by) params.set('date_by', q.date_by)
  if (q.from) params.set('from', q.from)
  if (q.to) params.set('to', q.to)
  if (q.overdue) params.set('overdue', 'true')
  if (q.limit) params.set('limit', String(q.limit))
  if (q.offset) params.set('offset', String(q.offset))
  return params.toString()
}

export function listAssignments(q: AssignmentQuery): Promise<Assignment[]> {
  const qs = assignmentQueryString(q)
  return requestJSON<Assignment[]>(`/api/v1/crm/assignments${qs ? `?${qs}` : ''}`)
}

export function getAssignment(id: number): Promise<Assignment> {
  return requestJSON<Assignment>(`/api/v1/crm/assignments/${id}`)
}

export function getAssignmentSummary(): Promise<AssignmentCounts> {
  return requestJSON<AssignmentCounts>('/api/v1/crm/assignments/summary')
}

export function createAssignment(input: AssignmentInput): Promise<Assignment> {
  return requestJSON<Assignment>('/api/v1/crm/assignments', { method: 'POST', body: JSON.stringify(input) })
}

export function updateAssignment(id: number, input: AssignmentInput): Promise<Assignment> {
  return requestJSON<Assignment>(`/api/v1/crm/assignments/${id}`, { method: 'PUT', body: JSON.stringify(input) })
}

export function deleteAssignment(id: number): Promise<void> {
  return requestJSON<void>(`/api/v1/crm/assignments/${id}`, { method: 'DELETE' })
}

export function startAssignment(id: number): Promise<Assignment> {
  return requestJSON<Assignment>(`/api/v1/crm/assignments/${id}/start`, { method: 'POST' })
}

export function completeAssignment(id: number, result: string): Promise<Assignment> {
  return requestJSON<Assignment>(`/api/v1/crm/assignments/${id}/complete`, {
    method: 'POST',
    body: JSON.stringify({ result })
  })
}

export function getMyPlanSummary(): Promise<MyPlanSummary> {
  return requestJSON<MyPlanSummary>('/api/v1/crm/my-plan-summary')
}
