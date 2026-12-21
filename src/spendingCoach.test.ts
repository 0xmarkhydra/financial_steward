import { describe, expect, it } from 'vitest';
import { analyzeSpending } from './spendingCoach';
import { parseData } from './storage';
import { EMPTY_DATA } from './types';
import type { FinanceData, Transaction } from './types';
function tx(id:string,amount:number,date:string,need?:Transaction['need'],trigger?:Transaction['trigger'],category='Ăn uống'):Transaction {
 return { id,type:'expense',amount,date,category,note:'',...(need?{need}:{}),...(trigger?{trigger}:{}) };
}
function scenario():FinanceData {
 return {...structuredClone(EMPTY_DATA),preferences:{monthlyIncome:20000000,essentials:7000000,reserve:3000000,strategy:'avalanche'},
  debts:[{id:'loan',name:'Loan',lender:'bank',kind:'bank',original:12000000,balance:12000000,apr:10,minimum:4000000,dueDay:25,createdAt:'2026-01-01',note:''}]};
}
describe('financial spending coach',()=>{
 it('reserves debt, essentials, emergency fund and calculates cautious daily allowance',()=>{
  const d=scenario();
  d.transactions=[tx('food',2000000,'2026-10-03','essential','planned'),tx('shopping',2000000,'2026-10-07','flexible','impulse')];
  const v=analyzeSpending(d,'2026-10-11');
  expect(v.monthlyLivingCap).toBe(13000000);
  expect(v.flexibleCap).toBe(6000000);
  expect(v.currentEssential).toBe(2000000);
  expect(v.currentFlexibleOrUnclassified).toBe(2000000);
  expect(v.freeFlexible).toBe(4000000);
  expect(v.dailyFlexible).toBe(Math.floor(4000000/21));
  expect(v.impulseTotal).toBe(2000000);
  expect(v.alerts.some(a=>a.title.includes('cảm xúc'))).toBe(true);
 });
 it('holds unpaid bills through month end without counting paid or future bills',()=>{
  const d=scenario();
  const bill={id:'rent',title:'Rent',direction:'out',status:'planned',dueDate:'2026-10-31',amount:4000000,note:''} as const;
  d.cashPlans=[bill,{...bill,id:'late',dueDate:'2026-09-30',amount:1000000},
   {...bill,id:'next',dueDate:'2026-11-01'},{...bill,id:'paid',status:'completed'},{...bill,id:'salary',direction:'in'}];
  expect(analyzeSpending(d,'2026-10-11').flexibleCap).toBe(1000000);
 });
 it('reserves the monthly share of goals and excludes paid bills from recommendations',()=>{
  const d=scenario();
  d.transactions=[tx('rent',1000000,'2026-10-01'),tx('coffee',4000000,'2026-09-01','flexible',undefined,'Cafe')];
  d.cashPlans=[{id:'paid',title:'Rent',direction:'out',dueDate:'2026-10-01',amount:1000000,note:'',status:'completed',linkedTransactionId:'rent'}];
  d.savingsGoals=[{id:'g',name:'Study',saved:1000000,target:9000000,dueDate:'2026-11-01'}];
  const v=analyzeSpending(d,'2026-10-31');
  expect(v.freeFlexible).toBe(1000000);
  expect(v.categoryGuidance[0].suggestedLimit).toBe(1000000);
  expect(v.currentFlexibleOrUnclassified).toBe(0);
 });
 it('keeps a closed loan in the payment month without counting the next card statement',()=>{
  const d=scenario();
  d.debts[0].balance=0;
  d.payments=[{id:'paid',debtId:'loan',date:'2026-10-05',period:'2026-09',principal:3000000,interest:80000,fee:20000,note:''}];
  d.debts.push({...d.debts[0],id:'card',kind:'card',balance:5000000,cardStatements:[
   {period:'2026-10',dueDate:'2026-10-25',statementBalance:5000000,minimumDue:500000,method:'rollover',rolloverFee:100000}
  ]});
  expect(analyzeSpending(d,'2026-10-11').flexibleCap).toBe(6800000);
  d.payments.push({id:'fee',debtId:'card',date:'2026-10-10',period:'2026-10',cardMethod:'rollover',principal:0,interest:0,fee:60000,note:''});
  expect(analyzeSpending(d,'2026-10-11').flexibleCap).toBe(6800000);
  d.payments.push({id:'final',debtId:'card',date:'2026-11-01',principal:5000000,interest:120000,fee:30000,note:''});
  d.debts[1].balance=0;
  expect(analyzeSpending(d,'2026-11-01').flexibleCap).toBe(9850000);
 });
 it('keeps prior refunds out of current room and caps suggestions at observed spending',()=>{
  const d=scenario();
  const old=tx('old',2000000,'2026-09-01');
  const coffee=tx('coffee',80000,'2026-10-02');
  d.transactions=[old,coffee,{...old,type:'income',id:'r1',refundOf:'old',date:'2026-10-01'},
    {...coffee,type:'income',id:'r2',refundOf:'coffee',date:'2026-10-03',amount:20000}];
  const v=analyzeSpending(d,'2026-10-02');
  expect(v.freeFlexible).toBe(5920000);
  expect(v.totalExpenseRecords).toBe(1);
  expect(v.categoryGuidance[0].suggestedLimit).toBe(80000);
  expect(analyzeSpending(d,'2026-10-03').freeFlexible).toBe(5940000);
 });
 it('reserves the settled part of a bill outside essential living costs',()=>{
  const d=scenario();
  d.transactions=[tx('rent',1000000,'2026-10-01','essential')];
  const bill={id:'paid',title:'Rent',direction:'out',dueDate:'2026-10-01',amount:1000000,note:''} as const;
  d.cashPlans=[{...bill,status:'completed',linkedTransactionId:'rent'},{...bill,id:'rest',amount:3000000,status:'planned'}];
  expect(analyzeSpending(d,'2026-10-11').freeFlexible).toBe(2000000);
 });
 it('protects against essential overrun and does not recommend extra borrowing',()=>{
  const d=scenario();
  d.transactions=[tx('over',8500000,'2026-10-02','essential','planned'),tx('other',5000000,'2026-10-10','flexible','social')];
  const v=analyzeSpending(d,'2026-10-11');
  expect(v.freeFlexible).toBe(0);
  expect(v.alerts.some(a=>a.title.includes('vượt mức'))).toBe(true);
 });
 it('never suggests a budget without configured income',()=>{
  const d=structuredClone(EMPTY_DATA);
  d.transactions=[tx('purchase',700000,'2026-10-07')];
  const v=analyzeSpending(d,'2026-10-11');
  expect(v.configured).toBe(false);
  expect(v.dailyFlexible).toBe(0);
  expect(v.alerts.some(a=>a.title.includes('Thiết lập thu nhập'))).toBe(true);
 });
 it('estimates category distribution from completed months only',()=>{
  const d=scenario();
  d.transactions=[tx('a',1000000,'2026-08-03','flexible','planned','Ăn uống'),
  tx('b',3000000,'2026-09-12','flexible','planned','Mua sắm'),
  tx('c',100000,'2026-10-11','flexible','planned','Sức khỏe')];
  const v=analyzeSpending(d,'2026-10-11');
  expect(v.previousMonths).toBe(2);
  expect(v.categoryGuidance.length).toBe(2);
  expect(v.categoryGuidance.find(c=>c.category==='Mua sắm')?.historicalAverage).toBe(1500000);
  expect(v.categoryGuidance.reduce((sum,c)=>sum+c.suggestedLimit,0)).toBeLessThanOrEqual(v.flexibleCap);
 });
 it('preserves historic transactions and rejects malformed behavior metadata',()=>{
  const d=structuredClone(EMPTY_DATA);
  d.transactions=[tx('legacy',100000,'2026-10-02')];
  expect(parseData(d).transactions[0].need).toBeUndefined();
  expect(()=>parseData({...d,transactions:[{...d.transactions[0],need:'unsafe'}]})).toThrow();
  expect(()=>parseData({...d,transactions:[{...d.transactions[0],trigger:'bogus'}]})).toThrow();
  expect(()=>parseData({...d,transactions:[{...d.transactions[0],type:'income',need:'essential'}]})).toThrow();
 });
 it('considers legacy unclassified purchases as reducing safe discretionary room',()=>{
  const d=scenario(); d.transactions=[tx('untagged',1000000,'2026-10-04')];
  const v=analyzeSpending(d,'2026-10-11');
  expect(v.freeFlexible).toBe(5000000);
  expect(v.behavioralRecords).toBe(0);
  expect(v.alerts.some(a=>a.title.includes('Gắn nhãn'))).toBe(true);
 });
});
