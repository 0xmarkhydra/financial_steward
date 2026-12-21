import {describe,it,expect} from 'vitest';
import { annualLabel,currentCash,debtOrder,forecast,monthStats,dueDate,daysUntil } from './finance';
import {parseData} from './storage';
import { analyzeFinance } from './AgentPage';
import { localISO } from './finance';
import type {Debt,FinanceData} from './types';
import {EMPTY_DATA} from './types';
const debt=(id:string,balance:number,apr:number,minimum=200000):Debt=>({id,name:id,lender:'',kind:'bank',original:balance,balance,apr,minimum,dueDay:31,createdAt:'2026-01-01',note:''});
describe('financial accounting',()=>{
 it('distinguishes a monthly minimum from yearly interest',()=>{
  const loan=debt('Shinhan',50000000,0,2000000);
  expect(annualLabel(loan)).toBe('Chưa rõ lãi suất (%/năm)');
  expect(annualLabel({...loan,interestFree:true})).toBe('0%/năm');
  const fixedPlan={months:30,lastPayment:2000000,fees:0,estimatedAnnualRate:14.63};
  expect(annualLabel({...loan,fixedPlan})).toBe('≈ 14,63%/năm');
  expect(annualLabel({...loan,fixedPlan,apr:12.5})).toBe('12,5%/năm');
  const card:Debt={...loan,kind:'card',original:1000000,interestExpected:50000};
  expect(annualLabel(card)).toBe('Chưa rõ lãi suất (%/năm)');
  expect(forecast([card],3000000,'avalanche').months).toBeNull();
  expect(annualLabel({...card,apr:24})).toBe('24%/năm');
 });
 it('counts a card purchase on purchase date and cash only on repayment',()=>{
  const date='2026-12-01';
  const d=parseData({...structuredClone(EMPTY_DATA),cashOpening:{date,amount:5000000},
   debts:[{...debt('c',0,0,0),kind:'card',balance:50000}],
   transactions:[{id:'buy',type:'expense',amount:150000,category:'Sách',date,note:'',cardId:'c'}],
   payments:[{id:'pay',debtId:'c',principal:100000,interest:0,fee:0,date:'2026-12-02',note:''}]
  },structuredClone(EMPTY_DATA));
  expect(currentCash(d,date)).toBe(5000000);
  expect(monthStats(d,'2026-12')).toMatchObject({expense:150000,remaining:-100000});
 });
 it('preserves internal transfers and counts only the fee',()=>{
  const date='2026-12-01';
  const load=(to:string)=>parseData({...structuredClone(EMPTY_DATA),cashOpening:{date,amount:5000000},transfers:[
   {id:'a',date,amount:2000000,from:'Bank',to,fee:3000}
  ]},structuredClone(EMPTY_DATA));
  const d=load('Ví');
  expect(d.transfers?.[0].amount).toBe(2000000);
  expect(currentCash(d,date)).toBe(4997000);
  expect(monthStats(d,'2026-12')).toMatchObject({income:0,expense:3000,remaining:-3000});
  expect(()=>load('bank')).toThrow();
 });
 it('refunds reverse spending without creating income or losing links on restore',()=>{
  const date='2026-12-01';
  const buy={id:'a',date,amount:90000,type:'expense',category:'Giày',note:''};
  const refund={...buy,id:'b',type:'income',refundOf:'a',amount:40000};
  const load=(amount:number)=>parseData({...structuredClone(EMPTY_DATA),transactions:[{...refund,amount},buy]},structuredClone(EMPTY_DATA));
  expect(monthStats(load(40000),'2026-12')).toMatchObject({income:0,expense:50000,remaining:-50000});
  expect(()=>load(90001)).toThrow();
 });
 it('counts loan interest once and only principal against the loan',()=>{
  const date='2026-10-01';
  const data=parseData({...structuredClone(EMPTY_DATA),cashOpening:{date,amount:0},receivables:[
   {id:'a',amount:3000000,date:'2026-09-01',borrower:'Tú',note:'',receipts:[
    {id:'b',amount:1000000,interest:50000,date},{id:'c',amount:0,interest:10000,date}
   ]}
  ]},structuredClone(EMPTY_DATA));
  expect(monthStats(data,'2026-10')).toMatchObject({income:60000,remaining:1060000,receivableBalance:2000000});
  expect(currentCash(data,date)).toBe(1060000);
 });
 it('separates debt repayments from living expenses',()=>{
 const data:FinanceData={...structuredClone(EMPTY_DATA),transactions:[{id:'t',type:'income',amount:10000000,category:'Lương',date:'2026-10-02',note:''},{id:'e',type:'expense',amount:2500000,category:'Ăn uống',date:'2026-10-03',note:''}],payments:[{id:'p',debtId:'d',date:'2026-10-04',principal:1800000,interest:200000,fee:0,note:''}]};
 expect(monthStats(data,'2026-10')).toMatchObject({income:10000000,expense:2500000,debtPaid:2000000,remaining:5500000,principalPaid:1800000,interestPaid:200000});
 });
 it('orders high APR or small balance first',()=>{
 const debts=[debt('a',5000000,10),debt('b',1000000,5)];
 expect(debtOrder(debts,'avalanche').map(x=>x.id)).toEqual(['a','b']);
 expect(debtOrder(debts,'snowball').map(x=>x.id)).toEqual(['b','a']);
 });
 it('forecasts interest-free payoff',()=>{
 const loan=debt('a',1200000,0,0);
 expect(forecast([loan],600000,'avalanche').months).toBeNull();
 expect(forecast([{...loan,interestFree:true}],600000,'avalanche').months).toBe(2);
 });
 it('keeps the agreed term and subtracts prior payments, including fees',()=>{
   const loan={...debt('Shinhan',50000000,0,2000000),
    fixedPlan:{firstDueDate:'2026-01-31',months:30,lastPayment:2000000,fees:0,estimatedAnnualRate:14.63}};
   expect(forecast([loan],3000000,'avalanche',[],'2026-01')).toMatchObject({months:30,interest:10000000,paid:60000000});
   expect(forecast([loan],3000000,'avalanche',[],'2026-02').reason).toContain('đối chiếu');
   const first={id:'first',debtId:loan.id,date:'2026-01-31',principal:1400000,interest:550000,fee:50000,note:''};
   const rest={...loan,balance:48600000,fixedPlan:{...loan.fixedPlan,fees:500000,lastPayment:1500000}};
   expect(forecast([rest],2000000,'avalanche',[first],'2026-02')).toMatchObject({months:29,interest:8450000,paid:57500000});
   expect(forecast([rest],1900000,'avalanche',[first],'2026-02').shortfall).toBe(100000);
 });
 it('uses only the unspent portion of the first month for another loan',()=>{
   const other={...debt('other',1800000,0,500000),interestFree:true};
   const paid={id:'pay',debtId:'closed',date:'2026-12-02',principal:800000,interest:80000,fee:20000,note:''};
   expect(forecast([other],1500000,'avalanche',[paid],'2026-12').schedule[0].paid).toBe(600000);
   expect(forecast([other],1200000,'avalanche',[paid],'2026-12').shortfall).toBe(200000);
 });
 it('reserves scheduled payments before spending extra on flexible debt',()=>{
   const plan={...debt('fixed',1000000,0,0),installments:[{date:'2026-02-28',principal:1000000,interest:10000,fee:20000}]};
   const loan={...debt('other',2000000,0,0),interestFree:true};
   expect(forecast([plan,loan],1500000,'avalanche',[],'2026-01')).toMatchObject({months:3,interest:10000,paid:3030000});
 });
 it('restores a renewed loan and charges only open periods, even when prepaid',()=>{
   const priorPaid={principal:1000000,interest:120000,fee:30000};
   const loan:Debt={...debt('renewed',3000000,0,1100000),balance:1000000,repaymentType:'installment',
     fixedPlan:{firstDueDate:'2026-02-28',months:2,lastPayment:1100000,fees:20000,estimatedAnnualRate:71.31,priorPaid}};
   const old={id:'old',debtId:loan.id,date:'2026-01-10',note:'',...priorPaid};
   const early={...old,id:'early',date:'2026-01-30',period:'2026-02',interest:90000,fee:10000};
   const finance={...structuredClone(EMPTY_DATA),cashOpening:null,rollovers:[],debts:[loan],payments:[old,early]};
   const backup={format:'financial-steward-finance',version:2,finance};
   const restored=parseData(backup,EMPTY_DATA);
   expect(restored.debts[0].fixedPlan?.priorPaid).toEqual(priorPaid);
   expect(forecast(restored.debts,1100000,'avalanche',restored.payments,'2026-03'))
     .toMatchObject({months:1,interest:90000,paid:1100000});
   expect(forecast([loan],1100000,'avalanche',[early],'2026-03').reason).toContain('đối chiếu');
   for(const key of ['principal','interest','fee'] as const){
     expect(()=>parseData({...backup,finance:{...finance,payments:[{...old,[key]:old[key]+1},early]}},EMPTY_DATA)).toThrow('lịch cũ');
   }
 });
 it('reports a minimum payment shortfall',()=>{expect(forecast([debt('a',1200000,0,1000000)],400000,'avalanche').shortfall).toBe(600000)});
 it('handles month-end due date correctly',()=>{expect(dueDate(debt('a',10000,0),'2026-02-20')).toBe('2026-02-28');expect(daysUntil('2026-03-01','2026-02-28')).toBe(1)});
 it('rejects malformed backup and invalid debt references',()=>{
 expect(()=>parseData({version:2})).toThrow();
 expect(()=>parseData({...structuredClone(EMPTY_DATA),payments:[{id:'p',debtId:'missing',date:'2026-10-04',principal:1,interest:0,fee:0,note:''}]})).toThrow();
 });
});
describe('agent and rollover business cases',()=>{
 it('warns about monthly minimum debt shortfall and due rollover',()=>{
  const data:FinanceData={...structuredClone(EMPTY_DATA),
   debts:[debt('card',5000000,24,3000000)],
   preferences:{monthlyIncome:4000000,essentials:2000000,reserve:1000000,strategy:'avalanche'},
   rollovers:[{id:'rollover',debtId:'card',kind:'card',dueDate:localISO(),amount:2000000,fee:150000,funding:'own',status:'planned',completedAt:'',note:''}]
  };
  const warnings=analyzeFinance(data).map(x=>x.title);
  expect(warnings).toContain('Thiếu ngân sách trả nợ tối thiểu');
  expect(warnings.some(x=>x.includes('Đáo hạn'))).toBe(true);
  expect(warnings).toContain('Ngân sách chi tiêu linh hoạt');
 });
 it('does not promise a payoff when bills and a goal leave less than the minimum',()=>{
  const today=localISO();
  const data:FinanceData={...structuredClone(EMPTY_DATA),
   debts:[debt('card',5000000,24,3000000)],
   preferences:{monthlyIncome:10000000,essentials:3000000,reserve:1000000,strategy:'avalanche'},
   cashPlans:[{id:'rent',title:'Rent',direction:'out',status:'planned',dueDate:today,amount:2000000,note:''}],
   savingsGoals:[{id:'school',name:'School',target:2000000,saved:0,dueDate:today}]
  };
  const findings=analyzeFinance(data);
  expect(findings.find(x=>x.title==='Ngân sách chi tiêu linh hoạt')?.detail).toContain('thiếu 1.000.000 ₫');
  expect(findings.some(x=>x.title==='Mô phỏng trả hết nợ')).toBe(false);
  data.savingsGoals=[];
  expect(analyzeFinance(data).find(x=>x.title==='Ngân sách chi tiêu linh hoạt')?.detail).toContain('Còn 1.000.000 ₫');
 });
 it('validates a rollover debt reference',()=>{
  const record={id:'rollover',debtId:'missing',kind:'card',dueDate:'2026-10-10',amount:100000,fee:0,funding:'own',status:'planned',completedAt:'',note:''};
  expect(()=>parseData({...structuredClone(EMPTY_DATA),rollovers:[record]})).toThrow(/đáo hạn/);
 });
});
