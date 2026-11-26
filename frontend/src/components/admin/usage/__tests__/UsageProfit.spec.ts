import { mount } from '@vue/test-utils'
import { describe,expect,it } from 'vitest'
import { createI18n } from 'vue-i18n'
import UsageStatsCards from '../UsageStatsCards.vue'
describe('admin gross profit',()=>{for(const [revenue,cost,p,m] of [[10154.9855,8144.0514,'2010.9341','19.80%'],[4,8,'-4.0000','-100.00%'],[0,1,'-1.0000','—']] as const){it(String(revenue),()=>{const w=mount(UsageStatsCards,{props:{showProfit:true,stats:{total_actual_cost:revenue,total_account_cost:cost} as any},global:{plugins:[createI18n({legacy:false,locale:'en',missingWarn:false,fallbackWarn:false,messages:{en:{}}})]}});expect(w.text()).toContain(p);expect(w.text()).toContain(m)})}})
