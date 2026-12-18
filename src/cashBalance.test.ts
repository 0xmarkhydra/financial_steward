import {describe,it,expect} from 'vitest';
import {currentCash,monthStats} from './finance';
import {parseData} from './storage';
import {EMPTY_DATA} from './types';
import type {Debt} from './types';
const debt=(origin:Debt['origin'],cashReceived=0):Debt=>({id:origin||'legacy',name:'Test',lender:'',kind:'personal',original:50000000,balance:50000000,apr:36,minimum:1500000,dueDay:10,createdAt:'2026-12-12',note:'',origin,cashReceived});
describe('opening cash and debt origin',()=>{
 it('returns unknown without a confirmed opening balance',()=>expect(currentCash({...EMPTY_DATA,debts:[debt('opening_spent')]},'2026-12-12')).toBeNull());
 it('does not count old debt or non-cash debt as cash',()=>expect(currentCash({...EMPTY_DATA,cashOpening:{date:'2026-12-12',amount:0},debts:[debt('opening_spent'),debt('opening_remaining'),debt('non_cash'),debt(undefined)]},'2026-12-12')).toBe(0));
 it('counts actual new cash, not income; interest payment does not reduce principal',()=>{
 const d={...EMPTY_DATA,cashOpening:{date:'2026-12-12',amount:1000000},debts:[debt('opening_spent'),debt('new_cash',40000000)],payments:[{id:'p',debtId:'opening_spent',date:'2026-12-12',principal:0,interest:1500000,fee:0,note:''}]};
 expect(currentCash(d,'2026-12-12')).toBe(39500000);
 expect(monthStats(d,'2026-12').income).toBe(0);
 expect(monthStats(d,'2026-12').borrowed).toBe(40000000);
 });
 it('preserves a shared card purchase across restore without double counting cash',()=>{
 const date='2026-12-12';
 const d=parseData({...EMPTY_DATA,cashOpening:{date,amount:1000000},
 debts:[{...debt('opening_spent'),original:0,balance:400000,kind:'card'}],
 transactions:[{id:'personal',type:'expense',cardId:'opening_spent',category:'Taxi',date,amount:200000,note:''}],
 receivables:[{id:'other',borrower:'Lan',cardId:'opening_spent',amount:200000,date,note:'',receipts:[{id:'partial',amount:50000,date}]}]},EMPTY_DATA);
 expect(currentCash(d,date)).toBe(1050000);
 expect(monthStats(d,'2026-12')).toMatchObject({income:0,expense:200000,remaining:50000,receivableBalance:150000});
 expect(()=>parseData({...d,receivables:[{...d.receivables![0],wallet:'VCB'}]})).toThrow();
 });
 it('ignores events prior to snapshot and after today',()=>expect(currentCash({...EMPTY_DATA,cashOpening:{date:'2026-12-12',amount:1000},transactions:[{id:'a',type:'income',date:'2026-12-11',amount:900,category:'x',note:''},{id:'b',type:'expense',date:'2026-12-13',amount:500,category:'x',note:''}]},'2026-12-12')).toBe(1000));
});
