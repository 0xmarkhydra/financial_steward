import {cardMinimumRemaining,cardRolloverFeeRemaining} from './cardStatements';
import { loansThrough, cashTransactions, spending, debtPeriod, addMonths, localISO, monthKey, total } from './finance';
import type { FinanceData, Transaction } from './types';
import { phuongMonthlyCommitment } from './phuong';

export interface CategoryGuidance {
  category: string;
  historicalAverage: number;
  suggestedLimit: number;
  actualThisMonth: number;
  userLimit?: number;
}
export interface SpendingAdvice {
  month: string;
  configured: boolean;
  monthlyIncome: number;
  minimumDebt: number;
  debtBudget: number;
  planShortfall: number;
  phuongCommitment: number;
  reserve: number;
  essentialsPlan: number;
  monthlyLivingCap: number;
  flexibleCap: number;
  currentEssential: number;
  currentFlexibleOrUnclassified: number;
  freeFlexible: number;
  dailyFlexible: number;
  daysLeft: number;
  impulseTotal: number;
  behavioralRecords: number;
  totalExpenseRecords: number;
  previousMonths: number;
  paceForecast: number;
  categoryGuidance: CategoryGuidance[];
  alerts: { level: 'high' | 'medium' | 'info'; title: string; detail: string }[];
}

const sum=(xs:Transaction[])=>total(xs.map(spending));
const rounded=(n:number)=>n<=0?0:Math.floor(n/10000)*10000;
export function analyzeSpending(data:FinanceData, asOf=localISO()):SpendingAdvice {
  data=loansThrough(data,asOf);
  const month=monthKey(asOf);
  const day=Number(asOf.slice(8));
  const [year,m]=month.split('-').map(Number);
  const daysInMonth=new Date(Date.UTC(year,m,0)).getUTCDate();
  const daysLeft=daysInMonth-day+1;
  // Attribute refunds to the purchase for planning, not to the month cash arrived.
  const refunds=new Map<string,number>();
  for(const t of data.transactions)if(t.refundOf)refunds.set(t.refundOf,(refunds.get(t.refundOf)??0)+t.amount);
  const purchases=cashTransactions(data).filter(t=>t.type==='expense')
    .map(t=>refunds.has(t.id)?{...t,amount:t.amount-refunds.get(t.id)!}:t);
  const current=purchases.filter(t=>monthKey(t.date)===month);
  const essential=current.filter(t=>t.need==='essential');
  // Untagged legacy records conservatively reduce discretionary room until classified.
  const cards=new Set(data.debts.filter(d=>d.kind==='card').map(d=>d.id));
  const paidThisMonth=total(data.payments.filter(p=>monthKey(p.date)===month).map(p=>(cards.has(p.debtId)?0:p.principal)+p.interest+p.fee));
  let minimumDebt=0, debtAllocation=paidThisMonth;
  for(const d of data.debts){
    if(d.balance<=0)continue;
    const {due,paid}=debtPeriod(data,d,month);
    if(d.kind==='card'){
      const statement=d.cardStatements?.find(s=>s.period===month);
      const planned=statement?(statement.method==='rollover'?statement.rolloverFee??0:statement.minimumDue):d.cardStatements?.length?0:due;
      minimumDebt+=planned;
      debtAllocation+=statement
        ? (statement.method==='rollover'?cardRolloverFeeRemaining(data,d,statement):cardMinimumRemaining(data,d,statement))
        : Math.max(0,planned-paid);
    }else{
      minimumDebt+=due;
      debtAllocation+=Math.max(0,due-paid);
    }
  }
  const {monthlyIncome,essentials,reserve}=data.preferences;
  const phuongCommitment=phuongMonthlyCommitment(data,month,asOf);
  const configured=monthlyIncome>0 || data.preferences.planConfigured===true;
  const bills=total((data.cashPlans??[]).filter(p=>p.status==='planned' && p.direction==='out' && monthKey(p.dueDate)<=month).map(p=>p.amount));
  const settled=new Set((data.cashPlans??[]).filter(p=>p.status==='completed' && p.direction==='out').map(p=>p.linkedTransactionId));
  const flexible=current.filter(t=>t.need!=='essential' && !settled.has(t.id));
  const paidBills=sum(current.filter(t=>settled.has(t.id)));
  const goals=total((data.savingsGoals??[]).map(g=>{
    if(!g.dueDate || g.dueDate<asOf || g.saved>=g.target)return 0;
    const days=1+(Date.parse(g.dueDate)-Date.parse(asOf))/86400000;
    return Math.ceil((g.target-g.saved)*Math.min(daysLeft,days)/days);
  }));
  const beforeDebt=monthlyIncome-essentials-reserve-phuongCommitment-bills-paidBills-goals;
  const debtBudget=Math.max(0,beforeDebt);
  const planShortfall=Math.max(0,debtAllocation-beforeDebt);
  const monthlyLivingCap=Math.max(0,beforeDebt+essentials-debtAllocation);
  const flexibleCap=Math.max(0,monthlyLivingCap-essentials);
  // Essential overspend must reduce the remaining flexible allowance as well.
  const excessEssential=Math.max(0,sum(essential.filter(t=>!settled.has(t.id)))-essentials);
  const freeFlexible=Math.max(0,flexibleCap-sum(flexible)-excessEssential);
  const triggerRecords=current.filter(t=>Boolean(t.need)&&Boolean(t.trigger));
  const impulseTotal=sum(current.filter(t=>t.trigger==='impulse'||t.trigger==='promotion'||t.trigger==='emotion'));
  const historicalMonths=[addMonths(month,-3),addMonths(month,-2),addMonths(month,-1)];
  const historical=purchases.filter(t=>historicalMonths.includes(monthKey(t.date)));
  const categories=new Map<string,number>();
  function collect(rows:Transaction[]) {
    for(const t of rows)if(!settled.has(t.id) && t.need!=='essential' && t.amount>0)
      categories.set(t.category,(categories.get(t.category)??0)+t.amount);
  }
  collect(historical);
  const completedMonths=categories.size?new Set(historical.map(t=>monthKey(t.date))).size:0;
  if(!completedMonths)collect(current);
  const count=completedMonths||1;
  const totalHistory=total([...categories.values()]);
  const categoryGuidance=[...categories.entries()]
    .sort((a,b)=>b[1]-a[1])
    .slice(0,6)
    .map(([category,amount])=>{
      const existing=data.budgets.find(b=>b.category===category);
      return {
        category, historicalAverage:completedMonths?Math.round(amount/count):0,
        suggestedLimit:totalHistory>0?rounded(Math.min(amount/count,flexibleCap*amount/totalHistory)):0,
        actualThisMonth:sum(flexible.filter(t=>t.category===category)),
        ...(existing?{userLimit:existing.limit}:{})
      };
    });
  const alerts:SpendingAdvice['alerts']=[];
  if(!configured)alerts.push({level:'medium',title:'Thiết lập thu nhập để tính hạn mức',detail:'Điền thu nhập tháng, chi thiết yếu và quỹ dự phòng trong Cài đặt. Quản gia chưa thể đề xuất một mức chi an toàn khi thiếu thu nhập.'});
  if(configured && planShortfall>0)alerts.push({level:'high',title:'Thu nhập chưa đủ các khoản ưu tiên',detail:'Dự phòng, sinh hoạt, hóa đơn, góp mục tiêu, trả nợ tối thiểu và cam kết góp phường vượt thu nhập dự kiến. Chưa nên tăng khoản chi không bắt buộc.'});
  if(configured && sum(flexible)+excessEssential>flexibleCap)alerts.push({level:'high',title:'Đã vượt mức chi linh hoạt',detail:'Chi vượt hạn mức an toàn theo số liệu khai báo. Rà soát các khoản có thể hoãn trong phần nhật ký chi tiêu.'});
  const paceForecast=Math.round(sum(flexible)*daysInMonth/Math.max(1,day));
  if(configured && flexibleCap>0 && paceForecast>flexibleCap && sum(flexible)<=flexibleCap)alerts.push({level:'medium',title:'Tốc độ chi đang nhanh',detail:'Nếu duy trì mức chi từ đầu tháng, chi linh hoạt có thể vượt hạn mức trước cuối tháng. Đây là ước tính theo nhịp chi hiện tại.'});
  if(impulseTotal>0)alerts.push({level:'medium',title:'Chi theo cảm xúc hoặc khuyến mãi',detail:'Đã ghi nhận các khoản chi do bốc đồng, cảm xúc hoặc khuyến mãi. Thử chờ 24 giờ trước một khoản mua không thiết yếu.'});
  if(!completedMonths)alerts.push({level:'info',title:'Chưa đủ dữ liệu để học thói quen dài hạn',detail:'Ghi chép đều đặn trong 2–3 tháng để đề xuất theo danh mục đáng tin cậy hơn. Mức ước tính hiện dựa trên tháng đang chạy, không phải xu hướng dài hạn.'});
  else if(completedMonths<2)alerts.push({level:'info',title:'Dữ liệu lịch sử còn ít',detail:'Gợi ý danh mục dựa trên một tháng có phát sinh chi, chưa phản ánh đầy đủ biến động.'});
  if(current.length && triggerRecords.length<current.length)alerts.push({level:'info',title:'Gắn nhãn hành vi để tư vấn chính xác',detail:'Một số khoản chưa có mục đích hoặc bối cảnh chi tiêu. Quản gia tạm coi khoản chưa phân loại là chi linh hoạt để tránh gợi ý chi quá tay.'});
  const currentBudgetAlerts=categoryGuidance.filter(c=>c.userLimit!==undefined&&c.actualThisMonth>c.userLimit);
  for(const c of currentBudgetAlerts)alerts.push({level:'medium',title:'Vượt ngân sách: '+c.category,detail:'Khoản chi danh mục này đã vượt hạn mức bạn tự thiết lập. Cân nhắc giảm chi trong phần còn lại của tháng.'});
  return {
    month, configured, monthlyIncome, minimumDebt, debtBudget, planShortfall, phuongCommitment, reserve, essentialsPlan:essentials,
    monthlyLivingCap, flexibleCap, currentEssential:sum(essential),
    currentFlexibleOrUnclassified:sum(flexible), freeFlexible:configured?freeFlexible:0,
    dailyFlexible:configured?Math.floor(freeFlexible/Math.max(1,daysLeft)):0,
    daysLeft, impulseTotal, behavioralRecords:triggerRecords.length,
    totalExpenseRecords:current.length, previousMonths:completedMonths,
    paceForecast, categoryGuidance, alerts
  };
}
