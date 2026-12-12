import type { FinanceData, PhuongGroup } from './types';
import { addMonths, daysUntil, localISO, money, total } from './finance';

export const phuongDate=(g:PhuongGroup,round:number)=>{
 const [y,m,d]=g.startDate.split('-').map(Number);
 const days=g.intervalDays||(!g.intervalMonths&&(g.cycle==='daily'?1:g.cycle==='weekly'?7:0))||0;
 if(days){
  const date=new Date(Date.UTC(y,m-1,d+(round-1)*days));
  return date.toISOString().slice(0,10);
 }
 const first=new Date(Date.UTC(y,m-1,1));
 const target=new Date(Date.UTC(first.getUTCFullYear(),first.getUTCMonth()+(round-1)*(g.intervalMonths||1)+1,0));
 return target.toISOString().slice(0,7)+'-'+String(Math.min(d,target.getUTCDate())).padStart(2,'0');
};
export const phuongCycleLabel=(g:PhuongGroup)=>g.intervalDays?'Mỗi '+g.intervalDays+' ngày':g.intervalMonths?'Mỗi '+g.intervalMonths+' tháng':g.cycle==='daily'?'Hằng ngày':g.cycle==='weekly'?'Hàng tuần':'Hàng tháng';
export const phuongRoundAmount=(data:FinanceData,g:PhuongGroup,round:number)=>g.contribution*(g.shareCount||1)+total((data.phuongEntries||[]).filter(e=>e.groupId===g.id&&e.kind==='payout'&&e.round<round).map(e=>e.postPayoutIncrement||0));
export const phuongRoundRemaining=(data:FinanceData,g:PhuongGroup,round:number)=>Math.max(0,phuongRoundAmount(data,g,round)-total((data.phuongEntries||[]).filter(e=>e.groupId===g.id&&e.round===round).map(e=>e.kind==='contribution'?e.amount:e.kind==='payout'?(e.withheldContribution||0):0)));
export interface PhuongDue {id:string;groupId:string;round:number;kind:'contribution'|'payout';date:string;amount:number;days:number;}
export function phuongDues(data:FinanceData,asOf=localISO()):PhuongDue[]{
 const dues:PhuongDue[]=[];
 for(const g of data.phuongGroups||[]){
  if(g.status!=='active')continue;
  for(let round=1;round<=g.rounds;round++){
   const date=phuongDate(g,round),days=daysUntil(date,asOf);
   if(days>30)break;
   const entries=(data.phuongEntries||[]).filter(e=>e.groupId===g.id&&e.round===round);
   const remaining=phuongRoundRemaining(data,g,round);
   if(remaining>0 && days>=-30)dues.push({id:g.id+':contribution:'+round,groupId:g.id,round,kind:'contribution',date,amount:remaining,days});
   if(g.payoutRound===round && !entries.some(e=>e.kind==='payout') && days>=-30)dues.push({id:g.id+':payout:'+round,groupId:g.id,round,kind:'payout',date,amount:g.payoutExpected||0,days});
  }
 }
 return dues.sort((a,b)=>a.date.localeCompare(b.date)||a.round-b.round);
}
export function phuongMonthlyCommitment(data:FinanceData,month:string){
 let amount=0;
 for(const g of data.phuongGroups||[]){
  if(g.status!=='active')continue;
  for(let round=1;round<=g.rounds;round++){
   const date=phuongDate(g,round);
   if(date.slice(0,7)>month)break;
   if(date.slice(0,7)===month)amount+=phuongRoundAmount(data,g,round);
  }
 }
 return amount;
}
export function phuongTotals(data:FinanceData,group:PhuongGroup){
 const events=(data.phuongEntries||[]).filter(e=>e.groupId===group.id);
 const contributed=total(events.filter(e=>e.kind==='contribution').map(e=>e.amount));
 const received=total(events.filter(e=>e.kind==='payout').map(e=>e.amount));
 const fees=total(events.filter(e=>e.kind==='fee').map(e=>e.amount));
 const remainingNominal=total(Array.from({length:group.rounds},(_,i)=>phuongRoundRemaining(data,group,i+1)));
 const withdrawnShares=Math.min(group.shareCount||1,new Set(events.filter(e=>e.kind==='payout').map(e=>e.shareIndex||1)).size);
 return {contributed,received,fees,remainingNominal,withdrawnShares,remainingShares:(group.shareCount||1)-withdrawnShares,endDate:phuongDate(group,group.rounds),netCash:received-contributed-fees};
}
export function phuongAssessment(data:FinanceData,asOf=localISO()){
 const due=phuongDues(data,asOf).filter(d=>d.kind==='contribution'&&d.days>=0&&d.days<=7);
 const obligations=total(due.map(d=>d.amount));
 const groups=(data.phuongGroups||[]).filter(g=>g.status==='active');
 const totalOutstanding=total(groups.map(g=>phuongTotals(data,g).remainingNominal));
 const payoutExpected=total(groups.filter(g=>g.payoutRound && !data.phuongEntries?.some(e=>e.groupId===g.id&&e.kind==='payout')).map(g=>g.payoutExpected||0));
 return {obligations,totalOutstanding,payoutExpected,activeGroups:groups.length,warning:groups.some(g=>g.payoutRound===undefined)?'Một số dây chưa có kỳ lĩnh, chưa thể tính đầy đủ dự kiến nhận tiền.':null};
}