import { describe, expect, it, vi, afterEach } from 'vitest'
import { mount, flushPromises } from '@vue/test-utils'
import { createRouter, createMemoryHistory } from 'vue-router'
import { h } from 'vue'
import { NMessageProvider } from 'naive-ui'
import AppealLink from '@/modules/crm/AppealLink.vue'
import AppealsView from '@/modules/crm/AppealsView.vue'
import { requestJSON } from '@/shared/api/http'

vi.mock('@/stores/auth',()=>({useAuthStore:()=>({hasPerm:()=>true})}))
vi.mock('@/shared/api/http',()=>({requestJSON:vi.fn()}))
afterEach(()=>vi.resetAllMocks())
describe('Обращения',()=>{
 it('передаёт исходный контакт и не привязывает звонок вторично',async()=>{
 const router=createRouter({history:createMemoryHistory(),routes:[{path:'/',component:AppealLink}]})
 await router.push('/')
 const api=vi.mocked(requestJSON)
 api.mockResolvedValueOnce({items:[]}).mockResolvedValueOnce({id:31})
 const call={id:7,external_call_id:'c',direction:'inbound',status:'missed',caller_phone:'1234567890',callee_phone:'101',started_at:'2026-12-01T12:00:00Z',duration_sec:0}
 const w=mount({render:()=>h(NMessageProvider,null,{default:()=>h(AppealLink,{call})})},{global:{plugins:[router]}})
 await flushPromises()
 await w.find('input[placeholder="Новая потребность"]').setValue('Ремонт')
 await w.findAll('button').find(b=>b.text().includes('Создать и связать'))!.trigger('click')
 await flushPromises()
 const posts=api.mock.calls.filter(c=>c[1]?.method==='POST')
 expect(posts).toHaveLength(1)
 expect(JSON.parse(String(posts[0][1]?.body))).toMatchObject({call_ids:[7],initiative:'client',initial_channel:'phone',started_at:call.started_at,phone:call.caller_phone})
 w.unmount()
 })
 it('запрашивает воронку и показывает список из API',async()=>{
 const router=createRouter({history:createMemoryHistory(),routes:[{path:'/',component:AppealsView}]})
 await router.push('/')
 vi.mocked(requestJSON).mockImplementation(async(url)=>url.includes('/report')?{rows:[],total_amount:0,conversion_rate:null}:{items:[{id:33,subject:'Диагностика',status:'new',started_at:'2026-12-01'}],total:1})
 const w=mount({render:()=>h(NMessageProvider,null,{default:()=>h(AppealsView)})},{global:{plugins:[router]}})
 await flushPromises()
 expect(w.text()).toContain('Диагностика')
 expect(requestJSON).toHaveBeenCalledWith(expect.stringContaining('/appeals/report?'))
 w.unmount()
 })
})
