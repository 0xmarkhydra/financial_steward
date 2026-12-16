import type {FinanceData,Debt,CardStatement} from './types';
const payments=(data:FinanceData,debt:Debt,s:CardStatement,asOf?:string)=>data.payments.filter(p=>p.debtId===debt.id&&(p.period||p.date.slice(0,7))===s.period&&(!asOf||p.date<=asOf));
export function cardMinimumRemaining(data:FinanceData,debt:Debt,s:CardStatement,asOf?:string){
 const paid=payments(data,debt,s,asOf).reduce((sum,p)=>sum+(p.cardMethod==='rollover'?0:p.principal+p.interest+(p.cardMethod==='minimum'?p.fee:0)),0);
 return Math.max(0,s.minimumDue-paid);
}
export function cardRolloverFeeRemaining(data:FinanceData,debt:Debt,s:CardStatement,asOf?:string){
 const paid=payments(data,debt,s,asOf).filter(p=>p.cardMethod==='rollover').reduce((sum,p)=>sum+p.fee,0);
 return Math.max(0,(s.rolloverFee||0)-paid);
}
