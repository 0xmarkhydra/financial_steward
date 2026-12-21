import { useEffect, useMemo, useRef, useState } from 'react';
import type { FormEvent, ReactNode } from 'react';
import {
  Eye, EyeOff, Activity, ArrowDownLeft, ArrowLeftRight, ArrowRight, ArrowUpRight,
  Bell, BookOpen, CalendarDays, Check, CheckCircle2, ChevronRight, CircleAlert,
  CreditCard, Download, FileClock, HandCoins, Landmark, LayoutDashboard, Menu,
  Pencil, PiggyBank, Plus, ReceiptText, Search, Settings2, ShieldCheck,
  Sparkles, Target, Trash2, TrendingDown, Upload, Wallet, X,
  Link2, NotebookPen, Utensils, House, Car, ShoppingBag, Users,
  GraduationCap, Gamepad2, Tag, BriefcaseBusiness, Store, Laptop, TrendingUp,
  Gift, Heart, Bot, Coins, Coffee, ShoppingCart, Shirt,
  Baby, Sprout, Lightbulb, Plane, Banknote,
  Bitcoin, BookMarked, Brush, CalendarClock, CarTaxiFront,
  ChartColumn, Clapperboard, Croissant, CupSoda, Droplet, Dumbbell, Flame,
  Flower, Flower2, Footprints, Fuel, Gem, Glasses, Globe,
  Hammer, HandHeart, Handshake, Hospital, KeyRound, Medal, Milk,
  Phone, Pill, Popcorn, Puzzle, Sandwich, Smartphone, Sofa,
  Soup, SquareParking, Stethoscope, ToyBrick, TreePalm, Tv, UtensilsCrossed,
  Wrench, Zap
} from 'lucide-react';
import { Area, AreaChart, Bar, BarChart, CartesianGrid, Cell, Pie, PieChart, ResponsiveContainer, Tooltip, XAxis, YAxis } from 'recharts';
import type { Debt, DebtKind, DebtOrigin, RepaymentType, EntryType, FinanceData, Transaction } from './types';
import { DEBT_KINDS, EMPTY_DATA, EXPENSE_CATEGORIES, INCOME_CATEGORIES } from './types';
import { closedPeriod, loansThrough, annualLabel, annualRate, addMonths, currentCash, dateLabel, debtOrder, debtPeriod, forecast, lastMonths, localISO, money, monthStats, shortMoney, spendByCategory, thisMonth, total } from './finance';
import { exportData, parseData } from './storage';
import RolloverPage from './RolloverPage';
import ChatAgent from './ChatAgent';
import PhuongPage from './PhuongPage';
import {agentTurn,commitProposal} from './agentConversation';
import type {Draft} from './agentConversation';
import MCPPage from './MCPPage';
import SpendingCoachPage from './SpendingCoachPage';
import DebtCommandPage from './DebtCommandPage';
import {financeReminders} from './debtCommand';
import FinanceCalendarPage from './FinanceCalendarPage';
import {calendarTodaysEvents,calendarTotals} from './financeCalendar';
import type {CashPlan} from './types';
import { analyzeSpending } from './spendingCoach';

type Page='calendar'|'phuong'|'command'|'overview'|'debts'|'rollovers'|'agent'|'coach'|'mcp'|'transactions'|'budgets'|'plan'|'settings';
type Modal='cash'|'debt'|'transaction'|'payment'|'budget'|'account'|null;
const NAV: {id:Page; label:string; icon:typeof LayoutDashboard}[]=[
  {id:'overview',label:'Tổng quan',icon:LayoutDashboard},
  {id:'command',label:'Trung tâm quản trị nợ',icon:Bell},
  {id:'calendar',label:'Lịch tài chính',icon:CalendarDays},
  {id:'debts',label:'Khoản nợ',icon:CreditCard},
  {id:'rollovers',label:'Đáo hạn thẻ & nợ',icon:CalendarDays},
  {id:'phuong',label:'Phường ngày · Họ/Hụi',icon:Wallet},
  {id:'agent',label:'Trợ lý AI',icon:Sparkles},
  {id:'coach',label:'Thói quen chi tiêu',icon:NotebookPen},
  {id:'mcp',label:'Kết nối ChatGPT',icon:Link2},
  {id:'transactions',label:'Thu & chi',icon:ArrowLeftRight},
  {id:'budgets',label:'Ngân sách',icon:PiggyBank},
  {id:'plan',label:'Kế hoạch trả nợ',icon:Target},
  {id:'settings',label:'Dữ liệu & cài đặt',icon:Settings2},
];
const COLORS=['#18b69a','#6173da','#f4ac5b','#6b9fcd','#e48c9c','#8c7ac6','#8dbc83','#e4c06d','#8cabb6','#aab7c5'];
const categoryIcons = new Map([
  ['ăn uống', Utensils], ['cà phê', Coffee], ['cafe', Coffee],
  ['đi chợ/siêu thị', ShoppingCart], ['nhà ở', House], ['nhà cửa', House],
  ['đi lại', Car], ['mua sắm', ShoppingBag], ['trang phục', Shirt],
  ['sức khỏe', Stethoscope], ['gia đình', Users], ['con cái', Baby],
  ['người yêu', Heart], ['học tập', BookOpen], ['học phí', GraduationCap],
  ['phát triển bản thân', Sprout], ['giải trí', Gamepad2], ['hưởng thụ', TreePalm],
  ['du lịch', Plane], ['hiếu hỉ', Flower2], ['hóa đơn', ReceiptText],
  ['dịch vụ sinh hoạt', Lightbulb], ['ngân hàng', Landmark], ['lương', Banknote],
  ['kinh doanh', Store], ['dự án', Laptop], ['đầu tư', ChartColumn],
  ['thưởng', Medal], ['công việc', BriefcaseBusiness], ['công cụ ai', Bot],
  ['crypto', Bitcoin], ['lãi tiết kiệm', PiggyBank], ['trả nợ', ArrowUpRight],
  ['thu nợ', ArrowDownLeft], ['ăn tiệm', UtensilsCrossed], ['ăn sáng', Croissant],
  ['ăn trưa', Sandwich], ['ăn tối', Soup], ['đồ uống', CupSoda],
  ['ăn vặt', Popcorn], ['internet', Globe], ['nước', Droplet],
  ['điện', Zap], ['điện thoại di động', Smartphone], ['gas', Flame],
  ['thuê người giúp việc', Brush], ['truyền hình', Tv], ['điện thoại cố định', Phone],
  ['xăng xe', Fuel], ['xăng', Fuel], ['bảo hiểm xe', ShieldCheck],
  ['gửi xe', SquareParking], ['rửa xe', Droplet], ['sửa chữa, bảo dưỡng', Wrench],
  ['taxi/thuê xe', CarTaxiFront], ['taxi', CarTaxiFront], ['quần áo', ShoppingBag],
  ['giày dép', Footprints], ['phụ kiện khác', Glasses], ['vui chơi giải trí', Gamepad2],
  ['làm đẹp', Sparkles], ['mỹ phẩm', Brush], ['phim ảnh ca nhạc', Clapperboard],
  ['sách vở', BookMarked], ['sữa', Milk], ['tiền tiêu vặt', Coins],
  ['đồ chơi', ToyBrick], ['biếu tặng', Gift], ['cưới xin', Gem],
  ['ma chay', Flower], ['thăm hỏi', HandHeart], ['phí chuyển khoản', CreditCard],
  ['phí chuyển tiền', CreditCard], ['thanh toán trả góp', CalendarClock], ['mua sắm đồ đạc', Sofa],
  ['sửa chữa nhà cửa', Hammer], ['thuê nhà', KeyRound], ['giao lưu, quan hệ', Handshake],
  ['học hành', BookOpen], ['khám chữa bệnh', Hospital], ['thuốc men', Pill],
  ['thể thao', Dumbbell], ['tiền ra', ArrowUpRight], ['tiền lãi', TrendingUp],
  ['tiền vào', ArrowDownLeft], ['được cho/tặng', Gift], ['khác', Puzzle],
  ['cho vay', HandCoins], ['đi vay', Wallet], ['lương nhân viên', Users],
  ['chưa phân loại', Tag],
]);
function CategoryIcon({name}: {name: string}) {
  const Icon = name.normalize().toLowerCase().split('>').reverse()
    .map(part => part.trim().startsWith('tiền ăn ') ? Sandwich : categoryIcons.get(part.trim())).find(Boolean) ?? Tag;
  return <Icon size={19} aria-hidden="true"/>;
}
const n=(form:FormData,key:string)=>Number(form.get(key));
const s=(form:FormData,key:string)=>String(form.get(key)||'').trim();
const percent=(a:number,b:number)=>b>0?Math.max(0,Math.min(100,a/b*100)):0;
function SectionHeading({eyebrow,title,action}:{eyebrow?:string;title:string;action?:ReactNode}){return <div className="section-heading"><div>{eyebrow&&<div className="eyebrow">{eyebrow}</div>}<h2>{title}</h2></div>{action}</div>;}
function EmptyState({icon,heading,description,action}:{icon:ReactNode;heading:string;description:string;action?:ReactNode}){return <div className="empty-state"><div className="empty-symbol">{icon}</div><strong>{heading}</strong><p>{description}</p>{action}</div>;}
function StatCard({icon,label,value,detail,tone='blue'}:{icon:ReactNode;label:string;value:string;detail:string;tone?:string}){return <div className="stat-card"><div className="stat-line"><span>{label}</span><span className={'stat-icon '+tone}>{icon}</span></div><strong title={value}>{value}</strong><small>{detail}</small></div>;}
function Field({label,children,hint}:{label:string;children:ReactNode;hint?:string}){return <label className="field"><span>{label}</span>{children}{hint&&<small>{hint}</small>}</label>;}
function CurrencyInput({name,defaultValue,min=0,required=true}:{name:string;defaultValue?:number;min?:number;required?:boolean}){return <div className="unit-input"><input name={name} type="number" step="1" min={min} defaultValue={defaultValue} placeholder="0" required={required}/><span>VNĐ</span></div>;}
function DashboardTooltip({active,payload,label}:{active?:boolean;payload?:{name?:string;value?:number;color?:string}[];label?:string}){if(!active||!payload?.length)return null;return <div className="chart-tooltip"><b>{label}</b>{payload.map((p,i)=><div key={i}><span style={{color:p.color}}>●</span> {p.name}: <strong>{money(Number(p.value||0))}</strong></div>)}</div>;}
export default function App({initialData,persist,accountEmail,onLogout,onDeleteAccount}:{initialData:FinanceData;persist:(data:FinanceData)=>void;accountEmail:string;onLogout:()=>void;onDeleteAccount:(password:string)=>Promise<void>}){
  const [data,setData]=useState<FinanceData>(initialData);
  const initialDataRef=useRef(initialData);
  const dataRef=useRef(initialData);
  const [page,setPage]=useState<Page>('overview');
  const [month,setMonth]=useState(thisMonth);
  const [today,setToday]=useState(localISO);
  const [modal,setModal]=useState<Modal>(null);
  const [transactionDate,setTransactionDate]=useState(localISO);
  const [editId,setEditId]=useState<string|null>(null);
  const [filter,setFilter]=useState<'all'|EntryType>('all');
  const [query,setQuery]=useState('');
  const [transType,setTransType]=useState<EntryType>('expense');
  const [selectedDebt,setSelectedDebt]=useState('');
  const [sideOpen,setSideOpen]=useState(false);
  const [toast,setToast]=useState('');
  const [chatDockOpen,setChatDockOpen]=useState(false);
  const [agentDraft,setAgentDraft]=useState<Draft|null>(null);
  const [showBalances,setShowBalances]=useState(true);
  const fileInput=useRef<HTMLInputElement>(null);
  useEffect(()=>{dataRef.current=data;if(data!==initialDataRef.current)persist(data);},[data,persist]);
  useEffect(()=>{if(!toast)return;const t=setTimeout(()=>setToast(''),4500);return()=>clearTimeout(t);},[toast]);
  useEffect(()=>{const refresh=()=>setToday(localISO());const timer=window.setInterval(refresh,60000);document.addEventListener('visibilitychange',refresh);return()=>{window.clearInterval(timer);document.removeEventListener('visibilitychange',refresh)}},[]);
  useEffect(()=>{const fn=(e:KeyboardEvent)=>{if(e.key==='Escape'){setModal(null);setSideOpen(false);}};window.addEventListener('keydown',fn);return()=>window.removeEventListener('keydown',fn);},[]);
  const settled=useMemo(()=>loansThrough(data,today),[data,today]);
  const stats=useMemo(()=>monthStats(settled,month,today),[settled,month,today]);
  const reminders=useMemo(()=>financeReminders(data,today),[data,today]);
  const todayCash=useMemo(()=>calendarTotals(calendarTodaysEvents(data,today)),[data,today]);
  const spendingAdvice=useMemo(()=>analyzeSpending(settled,today),[settled,today]);
  const cashNow=useMemo(()=>currentCash(data,today),[data,today]);
  const debtTotal=total(settled.debts.map(d=>d.balance));
  const principal=(d:Debt)=>d.kind==='card'?d.balance+total(settled.payments.filter(p=>p.debtId===d.id).map(p=>p.principal)):d.original;
  const originalTotal=total(settled.debts.map(principal));
  const minTotal=total(settled.debts.filter(d=>d.balance>0).map(d=>debtPeriod(settled,d,today.slice(0,7)).due));
  const chartData=useMemo(()=>lastMonths(settled,month),[settled,month,today]);
  const byCategory=useMemo(()=>spendByCategory(settled,month,today),[settled,month,today]);
  const prefs=data.preferences;
  const projected=useMemo(()=>forecast(settled.debts,prefs.monthlyIncome,prefs.essentials,prefs.reserve,prefs.strategy,settled.payments,today.slice(0,7)),[settled.debts,settled.payments,prefs,today]);
  const budgetAvailable=Math.max(0,prefs.monthlyIncome-prefs.essentials-prefs.reserve);
  const allEmpty=!settled.debts.length&&!data.transactions.length&&!settled.payments.length;
  const editingDebt=settled.debts.find(d=>d.id===editId);
  const editingTransaction=data.transactions.find(t=>t.id===editId);
  const refund=editingTransaction?.refundOf;
  const linkedRefunds=editingTransaction?data.transactions.filter(t=>t.refundOf===(refund||editingTransaction.id)&&t.id!==editingTransaction.id):[];
  const filteredTransactions=data.transactions.filter(t=>(filter==='all'||t.type===filter)&&(t.date.slice(0,7)===month)&&[t.note,t.category].join(' ').toLocaleLowerCase('vi').includes(query.toLocaleLowerCase('vi'))).sort((a,b)=>b.date.localeCompare(a.date)||b.id.localeCompare(a.id));
  const thisMonthPayments=data.payments.filter(p=>p.date.slice(0,7)===month).sort((a,b)=>b.date.localeCompare(a.date));
  const activeDebts=settled.debts.filter(d=>d.balance>0);
  const paymentDebt=activeDebts.find(d=>d.id===selectedDebt);
  const upcoming=reminders.filter(r=>r.debtId&&r.date&&r.amount).sort((a,b)=>a.days!-b.days!);
  const nearest=upcoming.slice(0,4);
  const dueLabel=(days:number)=>days<0?'Qua ngày dự kiến':days===0?'Đến hạn hôm nay':'Còn '+days+' ngày';
  const displayMoney=(value:number)=>showBalances?money(value):'••••••';
  const goto=(id:Page)=>{setPage(id);setSideOpen(false);window.scrollTo({top:0,behavior:'smooth'});};
  const open=(m:Modal,id?:string)=>{if(m==='transaction')setTransactionDate(localISO());setEditId(id||null);setSelectedDebt(id||settled.debts.find(d=>d.balance>0)?.id||'');setTransType(id&&m==='transaction'?data.transactions.find(t=>t.id===id)?.type||'expense':'expense');setModal(m);};
  const success=(message:string)=>{setModal(null);setEditId(null);setToast(message);};
  function onDebtSubmit(e:FormEvent<HTMLFormElement>){
    e.preventDefault();const fd=new FormData(e.currentTarget);
    const balance=n(fd,'balance'),apr=n(fd,'apr'),minimum=n(fd,'minimum'),dueDay=n(fd,'dueDay');
    const interestDueDay=n(fd,'interestDueDay'),interestExpected=n(fd,'interestExpected');
    if(!Number.isFinite(balance)||balance<0||!Number.isFinite(apr)||apr<0||apr>1000||minimum<0||!Number.isFinite(minimum)||dueDay<1||dueDay>31||!Number.isSafeInteger(interestDueDay)||interestDueDay<0||interestDueDay>31||!Number.isSafeInteger(interestExpected)||interestExpected<0){setToast('Thông tin khoản nợ không hợp lệ.');return;}
    const base={name:s(fd,'name'),lender:s(fd,'lender'),kind:s(fd,'kind') as DebtKind,apr,minimum,dueDay,
      interestDueDay:interestDueDay||undefined,interestExpected:interestExpected||undefined,note:s(fd,'note')};
    const origin=(s(fd,'origin')||undefined) as DebtOrigin|undefined;
    const cashReceived=editingDebt?.origin==='new_cash'?editingDebt.cashReceived:n(fd,'cashReceived')||undefined;
    const repaymentType=(s(fd,'repaymentType')||undefined) as RepaymentType|undefined;
    const effectiveOrigin=editingDebt?.origin==='new_cash'?'new_cash':origin;
    if(effectiveOrigin==='new_cash'?(!cashReceived||!Number.isSafeInteger(cashReceived)||cashReceived>(editingDebt?editingDebt.original+balance-editingDebt.balance:balance)):!!cashReceived){setToast('Tiền giải ngân phải hợp lệ và chỉ dành cho khoản vay mới.');return;}
    const terms={origin:effectiveOrigin,cashReceived,repaymentType};
    if(!base.name){setToast('Cần nhập tên khoản nợ.');return;}
    if(editingDebt){
      const delta=balance-editingDebt.balance;
      if(data.debts.some(d=>d.id===editingDebt.id&&d.balance+delta<0)){setToast('Hãy đối chiếu lần trả ghi ngày tương lai trước khi giảm dư nợ.');return;}
      if((data.transactions.some(t=>t.cardId===editingDebt.id)||data.receivables?.some(l=>l.cardId===editingDebt.id))&&(delta||base.kind!=='card')){setToast('Hãy đối chiếu các giao dịch thẻ trước khi sửa dư nợ.');return;}
      setData(prev=>({...prev,debts:prev.debts.map(d=>d.id===editingDebt.id?{...d,...base,...terms,balance:d.balance+delta,original:d.original+delta}:d)}));
    }else{
      const debt:Debt={id:crypto.randomUUID(),...base,...terms,original:balance,balance,createdAt:localISO()};
      setData(prev=>({...prev,debts:[...prev.debts,debt]}));
    }
    success(editingDebt?'Đã cập nhật khoản nợ.':'Đã thêm khoản nợ.');
  }
  function onCashOpening(e:FormEvent<HTMLFormElement>){
    e.preventDefault();const fd=new FormData(e.currentTarget),date=s(fd,'date'),amount=n(fd,'amount');
    if(!date||date>today||!Number.isSafeInteger(amount)||amount<0||amount>1e15){setToast('Số dư đầu ngày không hợp lệ.');return;}
    if(data.cashOpening&&!window.confirm('Thay thế mốc đối chiếu số dư? Các giao dịch vẫn được giữ nguyên.'))return;
    setData(prev=>({...prev,cashOpening:{date,amount}}));success('Đã lưu mốc số dư tiền đầu ngày.');
  }
  function onTransactionSubmit(e:FormEvent<HTMLFormElement>){
    e.preventDefault();const fd=new FormData(e.currentTarget);
    const amount=n(fd,'amount'),date=s(fd,'date');
    if(!Number.isFinite(amount)||amount<=0||!date){setToast('Vui lòng nhập số tiền và ngày hợp lệ.');return;}
    const type=refund?'income':s(fd,'type') as EntryType;
    const source=refund?data.transactions.find(t=>t.id===refund):{type,date,amount};
    if(refund||linkedRefunds.length){
      if(!source||source.type!=='expense'||(refund&&date<source.date)||linkedRefunds.some(t=>t.date<source.date)){setToast('Ngày hoàn tiền phải từ ngày chi trở đi.');return;}
      if(total(linkedRefunds.map(t=>t.amount))+(refund?amount:0)>source.amount){setToast('Tổng hoàn vượt số tiền đã chi.');return;}
    }
    const delta=(amount-(editingTransaction?.amount??0))*(refund?-1:1);
    if(editingTransaction&&data.receivables?.some(l=>l.billId===editingTransaction.id)){
      if(data.receivables.some(l=>l.billId===editingTransaction.id&&(l.receipts.some(r=>r.date<date)||(l.dueDate&&l.dueDate<date)))){setToast('Ngày hóa đơn phải trước hoặc trùng ngày thu tiền và hạn trả.');return;}
      if(type!=='expense'){setToast('Hóa đơn đã chia phải là khoản chi.');return;}
      if(!window.confirm('Sửa phần cá nhân thành '+money(amount)+' và cập nhật ngày, danh mục cho cả hóa đơn? Phần của người khác giữ nguyên.'))return;
    }
    const need=s(fd,'need'),trigger=s(fd,'trigger');
    if(editingTransaction?.cardId&&((!refund&&type!=='expense')||!data.debts.some(d=>d.id===editingTransaction.cardId&&d.createdAt<=date&&d.balance+delta>=0))){setToast('Kiểm tra ngày, loại giao dịch và dư nợ thẻ.');return;}
    const entry:Transaction=refund&&editingTransaction?{...editingTransaction,date,amount,note:s(fd,'note')}:{...editingTransaction,need:undefined,trigger:undefined,id:editingTransaction?.id||crypto.randomUUID(),type,amount,category:s(fd,'category'),date,note:s(fd,'note'),
      ...(type==='expense'&&['essential','flexible'].includes(need)?{need:need as NonNullable<Transaction['need']>}:{}),
      ...(type==='expense'&&['planned','impulse','promotion','emotion','social'].includes(trigger)?{trigger:trigger as NonNullable<Transaction['trigger']>}:{})};
    setData(prev=>({...prev,receivables:prev.receivables?.map(l=>l.billId===entry.id?{...l,date,note:'Chia hóa đơn · '+entry.category}:l),debts:prev.debts.map(d=>d.id===entry.cardId?{...d,balance:d.balance+delta}:d),transactions:editingTransaction?prev.transactions.map(t=>t.id===editingTransaction.id?entry:t.refundOf===entry.id?{...t,category:entry.category,need:entry.need,trigger:entry.trigger}:t):[...prev.transactions,entry]}));
    success(editingTransaction?'Đã cập nhật giao dịch.':'Đã thêm giao dịch.');
  }
  function onPaymentSubmit(e:FormEvent<HTMLFormElement>){
    e.preventDefault();const fd=new FormData(e.currentTarget);
    const debtId=s(fd,'debtId'),principal=n(fd,'principal'),interest=n(fd,'interest'),fee=n(fd,'fee');
    const debt=data.debts.find(d=>d.id===debtId);
    if(debt&&principal>debt.balance&&data.payments.some(p=>p.debtId===debtId&&p.date>today&&p.principal>0)){
      setToast('Hãy kiểm tra lần trả gốc ghi ngày tương lai trong lịch sử trước khi ghi thêm.');return;
    }
    if(!debt||![principal,interest,fee].every(v=>Number.isFinite(v)&&v>=0)||principal+interest+fee<=0||principal>debt.balance){setToast('Khoản thanh toán không hợp lệ hoặc gốc vượt dư nợ.');return;}
    const payment={id:crypto.randomUUID(),debtId,principal,interest,fee,date:s(fd,'date'),period:s(fd,'period'),note:s(fd,'note')};
    if(!payment.date||payment.date>today||payment.date<debt.createdAt){setToast('Ngày thực trả phải từ ngày vay đến hôm nay.');return;}
    if(closedPeriod(debt,payment)){setToast('Kỳ này đã chốt khi đổi lịch trả góp. Hãy chọn kỳ thuộc lịch mới.');return;}
    if(debt.interestFree&&interest>0){setToast('Khoản này không tính lãi. Hãy kiểm tra lại tiền phí.');return;}
    setData(prev=>({...prev,payments:[...prev.payments,payment],debts:prev.debts.map(d=>d.id===debtId?{...d,balance:d.balance-principal}:d)}));
    success('Đã ghi thanh toán và cập nhật dư nợ gốc.');
  }
  function onAgentMessage(text:string){
    const reply=agentTurn(text,agentDraft,data,today);
    setAgentDraft(reply.draft);
    const createdAt=today;
    setData(prev=>{
      const next=reply.proposal?commitProposal(prev,reply.proposal):prev;
      const messages=[...(prev.agentChat||[]),
        {id:crypto.randomUUID(),role:'user' as const,content:text.slice(0,1200),createdAt},
        {id:crypto.randomUUID(),role:'assistant' as const,content:reply.text.slice(0,1200),createdAt}].slice(-120);
      return {...next,agentChat:messages};
    });
    if(reply.proposal)setToast('Đã thêm bản ghi tại ứng dụng. Kiểm tra trạng thái đồng bộ máy chủ.');
  }
  function addCashPlan(plan:CashPlan){
    setData(prev=>({...prev,cashPlans:[...(prev.cashPlans||[]),plan]}));
    setToast('Đã thêm lịch '+(plan.direction==='in'?'cần thu':'cần chi')+'.');
  }
  function completeCashPlan(plan:CashPlan){
    if(plan.status!=='planned'||!window.confirm('Xác nhận đã '+(plan.direction==='in'?'thu':'chi')+' '+money(plan.amount)+' hôm nay cho "'+plan.title+'"? Quản gia sẽ tạo một giao dịch thực tế và đánh dấu lịch đã xử lý.'))return;
    const paidAt=localISO(),transactionId=crypto.randomUUID();
    setData(prev=>{
      const current=(prev.cashPlans||[]).find(p=>p.id===plan.id);
      if(!current||current.status!=='planned')return prev;
      const entry:Transaction={id:transactionId,type:current.direction==='in'?'income':'expense',
        amount:current.amount,category:'Khác',date:paidAt,note:'Theo lịch: '+current.title};
      return {...prev,transactions:[...prev.transactions,entry],
        cashPlans:(prev.cashPlans||[]).map(p=>p.id===plan.id?{...p,status:'completed' as const,completedAt:paidAt,linkedTransactionId:transactionId}:p)};
    });
    setToast('Đã ghi tiền thực tế và đánh dấu lịch đã hoàn thành.');
  }
  function cancelCashPlan(plan:CashPlan){
    if(!window.confirm('Hủy lịch "'+plan.title+'"? Giao dịch tiền đã ghi (nếu có) sẽ không bị xóa.'))return;
    setData(prev=>({...prev,cashPlans:(prev.cashPlans||[]).map(p=>p.id===plan.id&&p.status==='planned'?{...p,status:'cancelled' as const}:p)}));
    setToast('Đã hủy khoản dự kiến.');
  }
  function applySuggestedBudget(category:string,limit:number){
    setData(prev=>({...prev,budgets:[...prev.budgets.filter(b=>b.category!==category),{category,limit}]}));
    setToast('Đã lưu hạn mức '+category+'.');
  }
  function onBudgetSubmit(e:FormEvent<HTMLFormElement>){
    e.preventDefault();const fd=new FormData(e.currentTarget);const category=s(fd,'category'),limit=n(fd,'limit');
    if(!Number.isFinite(limit)||limit<0){setToast('Hạn mức không hợp lệ.');return;}
    setData(prev=>({...prev,budgets:[...prev.budgets.filter(b=>b.category!==category),{category,limit}]}));success('Đã lưu ngân sách.');
  }
  function removeDebt(d:Debt){if(data.transactions.some(t=>t.cardId===d.id)||data.receivables?.some(l=>l.cardId===d.id)){setToast('Thẻ còn giao dịch liên kết.');return;}if(!window.confirm('Xóa khoản nợ "'+d.name+'" và toàn bộ lịch sử thanh toán của khoản này? Không thể hoàn tác.'))return;setData(prev=>({...prev,debts:prev.debts.filter(x=>x.id!==d.id),payments:prev.payments.filter(p=>p.debtId!==d.id),rollovers:(prev.rollovers||[]).filter(r=>r.debtId!==d.id)}));setToast('Đã xóa khoản nợ.');}
  function removeTransaction(t:Transaction){if(data.transactions.some(x=>x.refundOf===t.id)){setToast('Cần xóa khoản hoàn liên kết trước.');return;}const shares=data.receivables?.filter(l=>l.billId===t.id)??[];
    if(shares.some(l=>l.receipts.length)){setToast('Hóa đơn đã có tiền thu lại. Hãy đối chiếu trước khi xóa.');return;}
    const gross=t.amount+total(shares.map(l=>l.amount));
    const delta=t.refundOf?t.amount:-gross;if(t.cardId&&data.debts.some(d=>d.id===t.cardId&&d.balance+delta<0)){setToast('Hãy đối chiếu dư nợ thẻ trước khi xóa.');return;}if(!window.confirm(shares.length?'Xóa cả hóa đơn '+t.category+' ngày '+t.date+' tổng '+money(gross)+' và các khoản phải thu: '+shares.map(l=>l.borrower+' '+money(l.amount)).join(', ')+'?':'Xóa '+(t.refundOf?'khoản hoàn ':'')+t.category+' ngày '+dateLabel(t.date)+' · '+money(t.amount)+'?'))return;setData(prev=>({...prev,receivables:prev.receivables?.filter(l=>l.billId!==t.id),debts:prev.debts.map(d=>d.id===t.cardId?{...d,balance:d.balance+delta}:d),transactions:prev.transactions.filter(x=>x.id!==t.id)}));setToast('Đã xóa giao dịch.');}
  function removePayment(id:string){const p=data.payments.find(p=>p.id===id);if(!p)return;
    const debt=data.debts.find(d=>d.id===p.debtId);
    if(debt&&closedPeriod(debt,p)){setToast('Khoản trả đã chốt trong lịch cũ. Cần đối chiếu lại lịch mới trước khi xóa.');return;}
    if(!window.confirm(p.date>today?'Xóa lần trả ngày tương lai? Dư nợ hôm nay không đổi.':'Xóa thanh toán này? Phần gốc sẽ được cộng lại vào dư nợ.'))return;setData(prev=>({...prev,payments:prev.payments.filter(x=>x.id!==id),debts:prev.debts.map(d=>d.id===p.debtId?{...d,balance:d.balance+p.principal}:d)}));setToast('Đã hoàn tác thanh toán.');}
  async function importBackup(file:File|undefined){
    if(!file)return;
    if(file.size>10*1024*1024){setToast('Tệp sao lưu không được vượt 10 MB.');return;}
    try{const parsed=parseData(JSON.parse(await file.text()),dataRef.current);if(!window.confirm('Nhập bản sao lưu sẽ thay thế dữ liệu tài chính hiện tại. Lời nhắc và nhật ký máy chủ không nằm trong tệp. Tiếp tục?'))return;setData(parsed);setToast('Đã áp dụng bản sao lưu cục bộ. Hãy kiểm tra trạng thái đồng bộ.');}
    catch(e){setToast(e instanceof Error?e.message:'Không thể đọc tệp sao lưu.');}
    finally{if(fileInput.current)fileInput.current.value='';}
  }
  function removeAll(){if(window.confirm('Xóa TOÀN BỘ khoản nợ, giao dịch, thanh toán và ngân sách của tài khoản trên máy chủ?')&&window.confirm('Xác nhận lần cuối: dữ liệu sẽ không thể phục hồi nếu chưa sao lưu.')){setData(structuredClone(EMPTY_DATA));setToast('Đã xóa dữ liệu cục bộ.');}}
  const btnAddTransaction=<button className="btn primary" onClick={()=>open('transaction')}><Plus size={17}/> Thêm giao dịch</button>;
  return <div className="app-shell">
    <aside className={'sidebar '+(sideOpen?'sidebar-open':'')}>
      <div className="brand"><img className="brand-mark" src="/icons/icon-192.png" alt=""/><div><strong>Cú Quản Gia Thu Chi</strong><small>QUẢN GIA TÀI CHÍNH</small></div><button className="mobile-only nav-close icon-btn" onClick={()=>setSideOpen(false)} aria-label="Đóng menu"><X size={20}/></button></div>
      <div className="nav-label">KHÔNG GIAN CỦA BẠN</div>
      <nav className="sidebar-nav" aria-label="Điều hướng chính">{NAV.map(item=>{const Icon=item.icon;return <button key={item.id} className={'nav-item '+(page===item.id?'active':'')} onClick={()=>goto(item.id)}><Icon size={19}/><span>{item.label}</span>{page===item.id&&<span className="nav-selected-dot"/>}</button>})}</nav>
      <div className="sidebar-bottom"><div className="privacy-mini"><ShieldCheck size={18}/><span><strong>Dữ liệu riêng tư</strong><small>Đồng bộ với tài khoản</small></span></div><div className="sidebar-version">Financial Steward · v0.1</div></div>
    </aside>
    {sideOpen&&<button aria-label="Đóng menu" className="sidebar-scrim" onClick={()=>setSideOpen(false)}/>}
    <div className="main-wrap">
      <header className="topbar"><div className="top-left"><button aria-label="Mở menu" className="icon-btn mobile-only" onClick={()=>setSideOpen(true)}><Menu size={22}/></button><div className="breadcrumb"><span>Không gian tài chính</span><ChevronRight size={15}/><strong>{NAV.find(v=>v.id===page)?.label}</strong></div></div><div className="top-actions"><button className="icon-btn" title="Ẩn/hiện số tiền" aria-label="Ẩn hoặc hiện số tiền" onClick={()=>setShowBalances(v=>!v)}>{showBalances?<Eye size={18}/>:<EyeOff size={18}/>}</button><div className="month-select"><CalendarDays size={16}/><input aria-label="Chọn tháng" type="month" value={month} onChange={e=>setMonth(e.target.value||thisMonth())}/></div><button className="header-add" onClick={()=>open('transaction')}><Plus size={18}/><span>Ghi giao dịch</span></button></div></header>
      <main className="content">
      {window.location.hostname.includes('staging')&&<div className="staging-app-banner" role="note"><CircleAlert size={15}/> Môi trường thử nghiệm — không nhập dữ liệu tài chính thật hoặc thông tin nhạy cảm.</div>}
      {page==='overview'&&<>
        <div className="welcome-row"><div><div className="eyebrow">BẢNG ĐIỀU KHIỂN CỦA BẠN</div><h1>Tổng quan tài chính <Sparkles className="wave" size={21} aria-hidden="true"/></h1><p>Theo dõi dòng tiền, kiểm soát các khoản nợ và chủ động từng quyết định.</p></div><button className="btn outline desktop-action" onClick={()=>goto('plan')}><Target size={17}/> Lập kế hoạch trả nợ <ChevronRight size={15}/></button></div>
        {allEmpty&&<div className="start-banner"><div className="start-icon"><Sparkles size={22}/></div><div><strong>Bắt đầu từ bức tranh tài chính hiện tại</strong><p>Thêm các khoản nợ và thu chi đầu tiên. Ứng dụng sẽ tự tính toán tổng hợp và gợi ý kế hoạch thanh toán.</p></div><div className="start-buttons"><button className="btn light" onClick={()=>open('debt')}><Plus size={16}/> Thêm khoản nợ</button><button className="btn ghost-light" onClick={()=>open('transaction')}>Ghi thu chi <ArrowRight size={16}/></button></div></div>}
        <section className="panel snapshot-panel"><SectionHeading eyebrow="SỐ DƯ HIỆN TẠI · KHÔNG PHỤ THUỘC THÁNG ĐANG XEM" title="Tiền thực có theo sổ" action={<button className="btn outline" onClick={()=>open('cash')}><Pencil size={16}/> {data.cashOpening?'Đối chiếu số dư':'Nhập số dư đầu ngày'}</button>}/><div className={'net-box '+(cashNow!==null&&cashNow<0?'negative':'positive')}><span>Tiền mặt + ngân hàng + ví</span><strong>{cashNow===null?'Chưa xác nhận':displayMoney(cashNow)}</strong><span className="net-sub">{cashNow===null?'Chưa có số dư đầu ngày; không được suy ra từ thu chi tháng.':cashNow<0?'Sổ đang âm: hãy đối chiếu giao dịch hoặc số dư.':'Tính từ mốc '+dateLabel(data.cashOpening!.date)+' và giao dịch đã ghi, chưa xác minh với ngân hàng.'}</span></div><div className="snapshot-row"><span>Người khác còn nợ mình</span><strong>{displayMoney(stats.receivableBalance)}</strong></div><div className="snapshot-row"><span>Nghĩa vụ trả định kỳ / tháng (tham khảo)</span><strong>{displayMoney(minTotal)}</strong></div></section>
        <button type="button" className="dashboard-calendar-link" onClick={()=>goto('calendar')}><CalendarDays size={21}/><span><strong>Hôm nay · Lịch thu chi của bạn</strong><small>Cần chi "+money(todayCash.plannedOut)+" · Dự kiến thu "+money(todayCash.plannedIn)+" · Đã chi "+money(todayCash.actualOut)+" · Đã thu "+money(todayCash.actualIn)+"</small></span><ChevronRight size={19}/></button>
        <button type="button" className="dashboard-obligation-link" onClick={()=>goto('command')}><Bell size={21}/><span><strong>{reminders.some(r=>r.severity==='overdue')?'Có nghĩa vụ quá hạn cần kiểm tra':reminders.length?'Quản gia đang theo dõi '+reminders.length+' nghĩa vụ / cảnh báo':'Trung tâm nhắc nợ, đóng lãi và đáo thẻ'}</strong><small>{reminders.length?reminders.slice(0,2).map(r=>r.title).join(' · '):'Xem lịch nghĩa vụ, sổ giao dịch và đánh giá hành vi tài chính.'}</small></span><ChevronRight size={19}/></button>
        <button type="button" className="dashboard-coach-link" onClick={()=>goto('coach')}><NotebookPen size={20}/><span><strong>Quản gia gợi ý mức chi phù hợp</strong><small>{spendingAdvice.configured?'Hạn mức linh hoạt còn lại: '+displayMoney(spendingAdvice.freeFlexible)+' · mức tham khảo/ngày: '+displayMoney(spendingAdvice.dailyFlexible):'Hãy thiết lập thu nhập và ghi thói quen mua sắm để nhận hạn mức chi tiêu.'}</small></span><ChevronRight size={19}/></button>
        <div className="stats-grid">
          <StatCard icon={<CreditCard size={19}/>} label="Tổng dư nợ hiện tại" value={displayMoney(debtTotal)} detail={activeDebts.length+' khoản đang cần thanh toán'} tone="red"/>
          <StatCard icon={<ArrowDownLeft size={19}/>} label="Thu nhập trong tháng" value={displayMoney(stats.income)} detail="Dòng tiền thực tế đã ghi" tone="green"/>
          <StatCard icon={<ArrowUpRight size={19}/>} label="Chi tiêu sinh hoạt" value={displayMoney(stats.expense)} detail="Không bao gồm tiền trả nợ" tone="orange"/>
          <StatCard icon={<HandCoins size={19}/>} label="Đã thanh toán nợ" value={displayMoney(stats.debtPaid)} detail={'Gốc '+displayMoney(stats.principalPaid)+' · Lãi '+displayMoney(stats.interestPaid)+' · Phí '+displayMoney(stats.feesPaid)} tone="violet"/>
        </div>
        <div className="dashboard-grid">
          <section className="panel span-2"><SectionHeading eyebrow="DÒNG TIỀN" title="Thu nhập & chi tiêu" action={<span className="panel-info">6 tháng gần nhất</span>}/><div className="legend"><span><i className="dot green-dot"/>Thu nhập</span><span><i className="dot orange-dot"/>Sinh hoạt</span><span><i className="dot purple-dot"/>Trả nợ</span></div><div className="chart-box">{chartData.every(p=>!p.income&&!p.expense&&!p.debtPaid)?<EmptyState icon={<Activity size={28}/>} heading="Chưa có giao dịch" description="Ghi nhận thu chi để xem biểu đồ dòng tiền." action={<button className="text-button" onClick={()=>open('transaction')}>Ghi giao dịch đầu tiên <ArrowRight size={15}/></button>}/>:<ResponsiveContainer width="100%" height="100%"><BarChart data={chartData} barGap={3} barCategoryGap="26%"><CartesianGrid vertical={false} stroke="#edf1f5" strokeDasharray="3 5"/><XAxis dataKey="label" tickLine={false} axisLine={false} tick={{fill:'#8a99a9',fontSize:12}} dy={8}/><YAxis hide/><Tooltip content={<DashboardTooltip/>}/><Bar name="Thu nhập" dataKey="income" fill="#21b89e" radius={[5,5,0,0]} maxBarSize={24}/><Bar name="Sinh hoạt" dataKey="expense" fill="#f1a85d" radius={[5,5,0,0]} maxBarSize={24}/><Bar name="Trả nợ" dataKey="debtPaid" fill="#8d8ded" radius={[5,5,0,0]} maxBarSize={24}/></BarChart></ResponsiveContainer>}</div></section>
          <section className="panel snapshot-panel"><SectionHeading eyebrow="SỨC KHỎE TÀI CHÍNH" title="Dòng tiền ròng" /><div className={'net-box '+(stats.remaining<0?'negative':'positive')}><span>Chênh lệch dòng tiền tháng</span><strong>{displayMoney(stats.remaining)}</strong><span className="net-sub">Bao gồm vay mới thực nhận, thu chi, trả nợ, phường và cho vay / thu hồi gốc</span></div><div className="snapshot-row"><span>Tiền vay mới thực nhận trong tháng</span><strong>{displayMoney(stats.borrowed)}</strong></div><div className="snapshot-row"><span>Khoản phải thu còn lại</span><strong>{displayMoney(stats.receivableBalance)}</strong></div><div className="snapshot-row"><span>Trả nợ tối thiểu / tháng</span><strong>{displayMoney(minTotal)}</strong></div><div className="snapshot-row"><span>Đã giảm dư nợ gốc</span><strong>{displayMoney(total(data.payments.map(p=>p.principal)))}</strong></div><div className="snapshot-row"><span>Phần dư nợ còn lại</span><strong>{originalTotal?Math.round(percent(debtTotal,originalTotal))+'%':'—'}</strong></div><div className="snapshot-foot"><CircleAlert size={16}/> Dòng tiền dựa trên các giao dịch đã nhập, không phải số dư ngân hàng.</div></section>
        </div>
        <div className="dashboard-grid lower-grid">
          <section className="panel"><SectionHeading eyebrow="CẦN CHÚ Ý" title="Lịch trả nợ" action={<button className="text-button" onClick={()=>goto('debts')}>Xem tất cả <ChevronRight size={16}/></button>}/>{nearest.length?<div className="due-list">{nearest.map(status=>{const debt=activeDebts.find(d=>d.id===status.debtId);return <div className="due-item" key={status.id}><div className="due-calendar"><span>{status.date!.slice(8)}</span><small>TH {Number(status.date!.slice(5,7))}</small></div><div className="due-details"><strong>{status.title}</strong><span>{dueLabel(status.days!)} · {displayMoney(status.amount!)}{debt&&' · '+annualLabel(debt)}</span></div><button className="mini-arrow" aria-label={'Thanh toán '+status.title} onClick={()=>open('payment',status.debtId)}><ChevronRight size={19}/></button></div>})}</div>:<EmptyState icon={<CalendarDays size={26}/>} heading="Chưa có lịch đến hạn" description="Thêm khoản nợ để nhắc lịch trả định kỳ." action={<button className="text-button" onClick={()=>open('debt')}>Thêm khoản nợ <ArrowRight size={15}/></button>}/>}</section>
          <section className="panel"><SectionHeading eyebrow="CHI TIÊU" title="Phân bổ theo nhóm" action={<button className="text-button" onClick={()=>goto('budgets')}>Ngân sách <ChevronRight size={16}/></button>}/>{byCategory.length?<div className="category-overview"><div className="donut-wrap"><ResponsiveContainer width="100%" height="100%"><PieChart><Pie data={byCategory} dataKey="value" innerRadius={53} outerRadius={76} paddingAngle={3} stroke="none">{byCategory.map((_,i)=><Cell key={i} fill={COLORS[i%COLORS.length]}/>)}</Pie><Tooltip formatter={v=>money(Number(v||0))}/></PieChart></ResponsiveContainer><div className="donut-center"><small>Tổng chi</small><strong>{shortMoney(stats.expense)}</strong></div></div><div className="category-legend">{byCategory.slice(0,5).map((row,i)=><div key={row.name}><span><i className="dot" style={{background:COLORS[i%COLORS.length]}}/>{row.name}</span><strong>{Math.round(row.value/stats.expense*100)}%</strong></div>)}</div></div>:<EmptyState icon={<ReceiptText size={27}/>} heading="Chưa có khoản chi" description="Phân bổ chi tiêu sẽ xuất hiện sau khi bạn ghi chép."/>}</section>
        </div>
        <section className="panel recent-panel"><SectionHeading eyebrow="HOẠT ĐỘNG" title="Giao dịch gần đây" action={<button className="text-button" onClick={()=>goto('transactions')}>Xem chi tiết <ChevronRight size={16}/></button>}/><TransactionList transactions={[...settled.transactions].sort((a,b)=>b.date.localeCompare(a.date)).slice(0,5)} onEdit={t=>open('transaction',t.id)} onRemove={removeTransaction} displayMoney={displayMoney}/></section>
      </>}
      {page==='command'&&<DebtCommandPage data={data} asOf={today} onNavigate={goto}/>}
      {page==='calendar'&&<FinanceCalendarPage data={data} asOf={today}
        onAddPlan={addCashPlan} onSettlePlan={completeCashPlan} onCancelPlan={cancelCashPlan}
        onNavigate={goto} onRecord={date=>{open('transaction');setTransactionDate(date)}} onChat={()=>{goto('agent');setChatDockOpen(false)}}/>}
      {page==='rollovers'&&<RolloverPage data={data} onChange={setData}/>}
      {page==='agent'&&<ChatAgent history={data.agentChat||[]} onSend={onAgentMessage}/>}
      {page==='phuong'&&<PhuongPage data={data} onChat={()=>{setPage('agent');setChatDockOpen(false);}}/>}
      {page==='coach'&&<SpendingCoachPage data={data} onRecord={()=>open('transaction')} onSettings={()=>goto('settings')} onApplyBudget={applySuggestedBudget}/>}
      {page==='mcp'&&<MCPPage/>}
      {page==='debts'&&<>
        <div className="page-heading"><div><div className="eyebrow">QUẢN LÝ CÔNG NỢ</div><h1>Tất cả khoản nợ</h1><p>Ghi lại từng khoản vay, theo dõi dư nợ và thanh toán đúng hạn.</p></div><button className="btn primary" onClick={()=>open('debt')}><Plus size={17}/> Thêm khoản nợ</button></div>
        <div className="stats-grid triple"><StatCard icon={<Wallet size={19}/>} label="Tổng dư nợ" value={displayMoney(debtTotal)} detail={activeDebts.length+' khoản đang có dư nợ'} tone="red"/><StatCard icon={<CalendarDays size={19}/>} label="Thanh toán tối thiểu" value={displayMoney(minTotal)} detail="Tổng các khoản mỗi tháng" tone="orange"/><StatCard icon={<CheckCircle2 size={19}/>} label="Đã trả vào gốc" value={displayMoney(total(data.payments.map(p=>p.principal)))} detail="Tích lũy từ khi ghi nhận" tone="green"/></div>
        {data.debts.length?<div className="debt-list">{[...settled.debts].sort((a,b)=>b.balance-a.balance).map(d=>{const next=upcoming.find(r=>r.debtId===d.id);const paid=principal(d)-d.balance;return <article className="debt-card" key={d.id}><div className="debt-main"><div className="debt-icon"><Landmark size={22}/></div><div className="debt-title"><div className="debt-title-row"><h3>{d.name}</h3>{d.balance===0?<span className="status good"><Check size={12}/> Đã tất toán</span>:<span className={'status '+(next&&next.days!<0?'danger':next&&next.days!<=7?'warn':'neutral')}>{next?dueLabel(next.days!):!d.dueDay?'Trả linh hoạt':'Không có hạn trong 30 ngày'}</span>}</div><div className="meta">{DEBT_KINDS[d.kind]} {d.lender?'· '+d.lender:''} · {d.origin==='opening_spent'?'Nợ cũ · đã tiêu hết':d.origin==='opening_remaining'?'Nợ cũ · còn tiền':d.origin==='new_cash'?'Vay mới':d.origin==='non_cash'?'Nợ phi tiền mặt':'Chưa phân loại'}{d.repaymentType==='interest_only'?' · Chỉ trả lãi':''}</div></div><div className="debt-total"><small>Dư nợ hiện tại</small><strong>{displayMoney(d.balance)}</strong></div></div><div className="debt-progress"><div className="progress-track"><div style={{width:percent(paid,principal(d))+'%'}}/></div><div className="progress-label"><span>Đã trả {principal(d)?Math.round(percent(paid,principal(d))):100}% gốc</span><span>Ban đầu {displayMoney(d.original)}</span></div></div><div className="debt-footer"><div className="debt-meta-grid"><div><span>Lãi suất năm</span><strong style={(annualRate(d)??0)>=20?{color:'#bf2845'}:undefined}>{annualLabel(d)}</strong></div><div><span>Thanh toán tối thiểu</span><strong>{displayMoney(d.minimum)}</strong></div><div><span>Ngày đến hạn mỗi tháng</span><strong>{d.dueDay?'Ngày '+d.dueDay:'Linh hoạt'}</strong></div></div><div className="debt-actions">{d.balance>0&&<button className="btn pay-btn" onClick={()=>open('payment',d.id)}><HandCoins size={16}/> Ghi trả nợ</button>}<button className="icon-btn border-btn" title="Chỉnh sửa" aria-label={'Chỉnh sửa '+d.name} onClick={()=>open('debt',d.id)}><Pencil size={16}/></button><button className="icon-btn border-btn danger-hover" title="Xóa" aria-label={'Xóa '+d.name} onClick={()=>removeDebt(d)}><Trash2 size={16}/></button></div></div></article>})}</div>:<div className="panel"><EmptyState icon={<CreditCard size={32}/>} heading="Chưa có khoản nợ nào" description="Thêm các khoản vay ngân hàng, thẻ tín dụng hoặc vay cá nhân. Bạn có thể ghi số dư đang nợ tại thời điểm bắt đầu." action={<button className="btn primary" onClick={()=>open('debt')}><Plus size={16}/> Thêm khoản nợ đầu tiên</button>}/></div>}
        <section className="panel payment-history"><SectionHeading eyebrow="LỊCH SỬ THANH TOÁN" title="Lịch sử thanh toán" action={<span className="panel-info">Tháng {month.slice(5)}/{month.slice(0,4)}</span>}/>{thisMonthPayments.length?<div className="rows">{thisMonthPayments.map(p=>{const debt=settled.debts.find(d=>d.id===p.debtId);return <div className="data-row" key={p.id}><div className="transaction-icon transfer"><HandCoins size={18}/></div><div className="row-name"><strong>{debt?.name||'Khoản nợ'}{debt&&' · '+annualLabel(debt)}</strong><span>{dateLabel(p.date)}{p.date>today?' · Chưa tính vào dư nợ hôm nay':''} · Gốc: {displayMoney(p.principal)} · Lãi: {displayMoney(p.interest)} · Phí: {displayMoney(p.fee)}</span>{p.note&&<small>{p.note}</small>}</div><strong className="amount neutral-amount">{displayMoney(p.principal+p.interest+p.fee)}</strong><button className="icon-btn danger-hover" title="Hoàn tác thanh toán" aria-label="Xóa thanh toán" onClick={()=>removePayment(p.id)}><Trash2 size={17}/></button></div>})}</div>:<EmptyState icon={<FileClock size={27}/>} heading="Chưa ghi thanh toán tháng này" description="Mỗi lần thanh toán sẽ lưu riêng phần gốc, lãi và phí."/>}</section>
      </>}
      {page==='transactions'&&<>
        <div className="page-heading"><div><div className="eyebrow">SỔ THU CHI</div><h1>Giao dịch của bạn</h1><p>Biết chính xác tiền đến từ đâu và được sử dụng vào việc gì.</p></div>{btnAddTransaction}</div>
        <div className="stats-grid triple"><StatCard icon={<ArrowDownLeft size={19}/>} label="Tổng thu trong tháng" value={displayMoney(stats.income)} detail="Giao dịch tiền vào" tone="green"/><StatCard icon={<ArrowUpRight size={19}/>} label="Tổng chi sinh hoạt" value={displayMoney(stats.expense)} detail="Không bao gồm trả nợ" tone="orange"/><StatCard icon={<Wallet size={19}/>} label="Chênh lệch thu & chi" value={displayMoney(stats.income-stats.expense)} detail="Trước khi trả các khoản nợ" tone="blue"/></div>
        <section className="panel transaction-panel"><div className="section-heading wrap-section"><div><div className="eyebrow">NHẬT KÝ TÀI CHÍNH</div><h2>Danh sách giao dịch</h2></div><div className="transaction-filters"><div className="search-input"><Search size={17}/><input aria-label="Tìm giao dịch" placeholder="Tìm ghi chú, danh mục..." value={query} onChange={e=>setQuery(e.target.value)}/></div><div className="segmented">{([{id:'all',label:'Tất cả'},{id:'income',label:'Khoản thu'},{id:'expense',label:'Khoản chi'}] as const).map(x=><button className={filter===x.id?'on':''} onClick={()=>setFilter(x.id)} key={x.id}>{x.label}</button>)}</div></div></div><div className="finance-tip"><CircleAlert size={17}/> Tiền trả nợ được ghi ở mục <button onClick={()=>goto('debts')}>Khoản nợ</button>, không nhập lại ở mục chi tiêu.</div><TransactionList transactions={filteredTransactions} onEdit={t=>open('transaction',t.id)} onRemove={removeTransaction} displayMoney={displayMoney}/></section>
      </>}
      {page==='budgets'&&<>
        <div className="page-heading"><div><div className="eyebrow">KIỂM SOÁT CHI TIÊU</div><h1>Ngân sách hàng tháng</h1><p>Đặt hạn mức để đảm bảo còn tiền cho những ưu tiên quan trọng.</p></div><button className="btn primary" onClick={()=>open('budget')}><Plus size={17}/> Thiết lập hạn mức</button></div>
        <div className="stats-grid triple"><StatCard icon={<PiggyBank size={19}/>} label="Tổng ngân sách đã đặt" value={displayMoney(total(data.budgets.map(b=>b.limit)))} detail={data.budgets.length+' nhóm đã có hạn mức'} tone="blue"/><StatCard icon={<ReceiptText size={19}/>} label="Đã chi trong tháng" value={displayMoney(stats.expense)} detail="Tất cả danh mục chi tiêu" tone="orange"/><StatCard icon={<Wallet size={19}/>} label="Còn trong hạn mức đã đặt" value={displayMoney(total(data.budgets.map(b=>b.limit))-total(data.transactions.filter(t=>t.type==='expense'&&t.date.startsWith(month)&&data.budgets.some(b=>b.category===t.category)).map(t=>t.amount)))} detail="Chỉ tính nhóm đã đặt ngân sách" tone="green"/></div>
        <section className="panel budget-panel"><SectionHeading eyebrow="HẠN MỨC CHI TIÊU" title="Theo từng danh mục"/><div className="budget-grid">{EXPENSE_CATEGORIES.map((cat,i)=>{const limit=data.budgets.find(b=>b.category===cat)?.limit;const spent=byCategory.find(x=>x.name===cat)?.value||0;const ratio=limit&&limit>0?spent/limit*100:0;return <div key={cat} className="budget-item"><div className="budget-top"><div className="budget-category"><span className="category-icon"><CategoryIcon name={cat}/></span><div><strong>{cat}</strong><small>{limit===undefined?'Chưa đặt hạn mức':spent>limit?'Vượt ngân sách':ratio>=80?'Sắp chạm hạn mức':'Trong ngân sách'}</small></div></div><button className="icon-btn border-btn" aria-label={'Thiết lập ngân sách '+cat} onClick={()=>open('budget',cat)}><Pencil size={15}/></button></div><div className="budget-money"><strong>{displayMoney(spent)}</strong><span>/ {limit===undefined?'Chưa đặt':displayMoney(limit)}</span></div><div className="progress-track budget-track"><div style={{width:(limit===undefined?0:limit===0?(spent>0?100:0):Math.min(100,ratio))+'%',background:limit!==undefined&&spent>limit?'#eb687b':COLORS[i%COLORS.length]}}/></div></div>})}</div></section>
      </>}
      {page==='plan'&&<>
        <div className="page-heading"><div><div className="eyebrow">LỘ TRÌNH TÀI CHÍNH</div><h1>Kế hoạch trả nợ</h1><p>Thiết lập số tiền khả dụng và xem phương án thanh toán theo từng tháng.</p></div><button className="btn outline" onClick={()=>goto('debts')}><CreditCard size={17}/> Xem khoản nợ</button></div>
        <div className="plan-layout"><section className="panel plan-settings"><SectionHeading eyebrow="BƯỚC 1" title="Nguồn tiền hàng tháng"/><form onSubmit={e=>{e.preventDefault();const fd=new FormData(e.currentTarget);const monthlyIncome=n(fd,'monthlyIncome'),essentials=n(fd,'essentials'),reserve=n(fd,'reserve');if(![monthlyIncome,essentials,reserve].every(v=>Number.isFinite(v)&&v>=0)){setToast('Giá trị kế hoạch không hợp lệ.');return;}setData(prev=>({...prev,preferences:{...prev.preferences,monthlyIncome,essentials,reserve,planConfigured:true}}));setToast('Đã lưu kế hoạch dòng tiền.');}}><Field label="Thu nhập dự kiến mỗi tháng"><CurrencyInput name="monthlyIncome" defaultValue={prefs.monthlyIncome} /></Field><Field label="Chi phí sinh hoạt thiết yếu"><CurrencyInput name="essentials" defaultValue={prefs.essentials}/></Field><Field label="Tiền dự phòng cần giữ lại"><CurrencyInput name="reserve" defaultValue={prefs.reserve}/></Field><div className="plan-result"><span>Ngân sách có thể trả nợ</span><strong>{displayMoney(budgetAvailable)}</strong><small>Thu nhập − Sinh hoạt − Dự phòng</small></div><button className="btn primary full" type="submit"><Check size={16}/> Lưu kế hoạch</button></form></section>
        <section className="panel plan-settings"><SectionHeading eyebrow="BƯỚC 2" title="Chọn chiến lược trả nợ"/><div className="strategy-options"><button onClick={()=>setData(p=>({...p,preferences:{...p.preferences,strategy:'avalanche'}}))} className={'strategy-choice '+(prefs.strategy==='avalanche'?'selected':'')}><div className="strategy-icon"><TrendingDown size={20}/></div><div><strong>Lãi cao trước</strong><span>Ưu tiên khoản có lãi suất cao nhất, thường giảm tổng tiền lãi.</span></div><span className="radio-dot"/></button><button onClick={()=>setData(p=>({...p,preferences:{...p.preferences,strategy:'snowball'}}))} className={'strategy-choice '+(prefs.strategy==='snowball'?'selected':'')}><div className="strategy-icon purple"><Target size={20}/></div><div><strong>Nợ nhỏ trước</strong><span>Ưu tiên trả dứt điểm khoản nhỏ, tạo động lực duy trì.</span></div><span className="radio-dot"/></button></div><div className="priority-heading"><h3>Thứ tự ưu tiên đề xuất</h3><small>{activeDebts.length} khoản cần xử lý</small></div>{activeDebts.length?<div className="priority-list">{debtOrder(settled.debts,prefs.strategy).map((d,i)=><div key={d.id} className="priority-item"><div className="rank">{i+1}</div><div><strong>{d.name}</strong><small>{annualLabel(d)} · {displayMoney(d.balance)}</small></div></div>)}</div>:<div className="muted-note">Thêm khoản nợ để sắp xếp thứ tự ưu tiên.</div>}</section></div>
        <section className="panel plan-projection"><SectionHeading eyebrow="BƯỚC 3" title="Mô phỏng hành trình hết nợ"/><div className="plan-summary"><div><small>Thời gian dự kiến</small><strong>{!activeDebts.length?'Chưa có khoản nợ':projected.shortfall>0?'Ngân sách chưa đủ':projected.months===null?'Chưa thể ước tính':projected.months+' tháng'}</strong></div><div><small>Tổng lãi ước tính</small><strong>{projected.months!==null&&projected.shortfall===0?displayMoney(projected.interest):'—'}</strong></div><div><small>Thanh toán tối thiểu</small><strong>{displayMoney(minTotal)}/tháng</strong></div></div>
        {projected.reason&&<div className="warning-box"><CircleAlert size={19}/> {projected.reason} {projected.shortfall>0&&<b>Thiếu {displayMoney(projected.shortfall)}.</b>}</div>}
        {projected.months!==null&&activeDebts.some(d=>d.fixedPlan||d.installments?.length)&&<p>Giữ nguyên lịch trả góp. Nghĩa vụ còn lại gồm cả lãi và phí theo lịch.</p>}
        {projected.schedule.length>0&&<div className="plan-chart"><ResponsiveContainer width="100%" height="100%"><AreaChart data={projected.schedule.filter((_,i)=>i%Math.max(1,Math.floor(projected.schedule.length/50))===0||i===projected.schedule.length-1)}><defs><linearGradient id="debtGradient" x1="0" y1="0" x2="0" y2="1"><stop offset="0%" stopColor="#20b89b" stopOpacity=".22"/><stop offset="100%" stopColor="#20b89b" stopOpacity="0"/></linearGradient></defs><CartesianGrid vertical={false} stroke="#edf1f5" strokeDasharray="3 5"/><XAxis dataKey="month" tickLine={false} axisLine={false} tick={{fill:'#8a99a9',fontSize:12}} tickFormatter={v=>'T'+v}/><YAxis hide/><Tooltip content={<DashboardTooltip/>}/><Area type="monotone" dataKey="remaining" name="Nghĩa vụ còn lại" stroke="#20b89b" strokeWidth={3} fill="url(#debtGradient)"/></AreaChart></ResponsiveContainer></div>}
        {!activeDebts.length&&<EmptyState icon={<Target size={28}/>} heading="Chưa có dữ liệu trả nợ" description="Thêm dư nợ và thiết lập khả năng tài chính để xem mô phỏng." action={<button className="btn primary" onClick={()=>open('debt')}><Plus size={16}/> Thêm khoản nợ</button>}/>}
        {activeDebts.length>0&&budgetAvailable<=0&&<div className="muted-note">Hãy nhập thu nhập, sinh hoạt và quỹ dự phòng ở Bước 1 để bắt đầu mô phỏng.</div>}
        <div className="projection-disclaimer"><CircleAlert size={17}/> Đây là mô phỏng tham khảo, tính lãi theo tháng với lãi suất cố định. Không thay thế lịch trả nợ, sao kê hoặc điều khoản thực tế của ngân hàng; chưa tính lãi phạt, thay đổi lãi suất hay các khoản vay mới.</div></section>
      </>}
      {page==='settings'&&<>
        <div className="page-heading"><div><div className="eyebrow">TRUNG TÂM DỮ LIỆU</div><h1>Dữ liệu & bảo mật</h1><p>Quản lý tài khoản và thông tin đã đồng bộ trên máy chủ.</p></div></div>
        <div className="settings-grid"><section className="panel settings-card"><div className="setting-symbol green"><ShieldCheck size={23}/></div><h2>Riêng tư trên thiết bị</h2><p>Dữ liệu được đồng bộ qua API tới PostgreSQL, giới hạn theo tài khoản. Đăng nhập bằng HTTPS và luôn bảo vệ mật khẩu của bạn.</p><div className="settings-kv"><span>Tài khoản</span><strong>{accountEmail}</strong></div><div className="settings-kv"><span>Phương thức lưu trữ</span><strong>Máy chủ PostgreSQL</strong></div><div className="settings-kv"><span>Đồng bộ đa thiết bị</span><strong>Có · Khi trực tuyến</strong></div></section><section className="panel settings-card"><div className="setting-symbol blue"><Download size={23}/></div><h2>Sao lưu & khôi phục</h2><p>Xuất dữ liệu tài chính ra tệp JSON; không gồm lời nhắc hoặc nhật ký máy chủ. Tệp thiếu nhóm dữ liệu hiện có sẽ bị từ chối khi nhập.</p><div className="setting-actions"><button className="btn primary" onClick={()=>{exportData(data);setToast('Đã tạo tệp sao lưu JSON.');}}><Download size={17}/> Xuất sao lưu</button><button className="btn outline" onClick={()=>fileInput.current?.click()}><Upload size={17}/> Nhập bản sao lưu</button><input ref={fileInput} hidden type="file" accept=".json,application/json" onChange={e=>void importBackup(e.currentTarget.files?.[0])}/></div></section><section className="panel settings-card"><div className="setting-symbol red"><Trash2 size={23}/></div><h2>Xóa dữ liệu</h2><p>Xóa mọi khoản nợ, thanh toán, giao dịch và hạn mức của tài khoản trên máy chủ. Hành động không thể hoàn tác nếu chưa sao lưu.</p><button className="btn danger-outline" onClick={removeAll}><Trash2 size={17}/> Xóa toàn bộ dữ liệu</button></section><section className="panel settings-card"><div className="setting-symbol amber"><BookOpen size={23}/></div><h2>Thông tin dữ liệu</h2><p>Thống kê số lượng bản ghi hiện có. Bạn có thể xuất sao lưu để chuyển sang trình duyệt hoặc thiết bị khác.</p><div className="settings-kv"><span>Khoản nợ</span><strong>{data.debts.length}</strong></div><div className="settings-kv"><span>Giao dịch thu chi</span><strong>{data.transactions.length}</strong></div><div className="settings-kv"><span>Thanh toán nợ</span><strong>{data.payments.length}</strong></div><div className="settings-kv"><span>Ngân sách</span><strong>{data.budgets.length}</strong></div></section></div>
        <section className="panel settings-card account-card"><div className="setting-symbol blue"><ShieldCheck size={23}/></div><h2>Tài khoản & quyền riêng tư</h2><p>Đăng nhập bằng {accountEmail}. Khi đăng xuất, bạn cần đăng nhập lại để truy cập dữ liệu.</p><div className="setting-actions"><button className="btn outline" onClick={onLogout}>Đăng xuất</button><button className="btn danger-outline" onClick={()=>open('account')}>Xóa tài khoản vĩnh viễn</button></div></section><div className="security-warning"><CircleAlert size={20}/><div><strong>Lưu ý trước khi nhập thông tin nhạy cảm</strong><p>Không lưu mật khẩu, số thẻ, mã OTP hay số định danh trong ghi chú. Ứng dụng cần kết nối Internet để đồng bộ. Trên Web, phiên đăng nhập chỉ tồn tại trong phiên trình duyệt; trên iOS/Android, token được cất trong Keychain/Keystore. Hãy sao lưu trước khi xóa hoặc đổi tài khoản.</p></div></div>
      </>}
      <footer className="main-footer">Financial Steward <span>·</span> Từng quyết định nhỏ, một tương lai tài chính vững hơn. <span>·</span> Dữ liệu đồng bộ tài khoản</footer>
      </main>
    </div>
    <nav className="mobile-bottom-nav" aria-label="Điều hướng nhanh">{NAV.filter(item=>['overview','calendar','command','transactions','phuong'].includes(item.id)).map(item=>{const Icon=item.icon;return <button key={item.id} className={page===item.id?'active':''} onClick={()=>goto(item.id)}><Icon size={20}/><span>{item.id==='transactions'?'Thu chi':item.id==='overview'?'Tổng quan':item.id==='debts'?'Nợ':item.id==='command'?'Nhắc nợ':item.id==='calendar'?'Lịch':item.id==='phuong'?'Phường':'Thu chi'}</span></button>})}</nav>
    {page!=='agent'&&<div className="agent-dock">{chatDockOpen?<ChatAgent history={data.agentChat||[]} onSend={onAgentMessage} compact onClose={()=>setChatDockOpen(false)}/>:<button type="button" className="agent-dock-trigger" onClick={()=>setChatDockOpen(true)} aria-label="Trò chuyện với Quản gia"><Sparkles size={23}/><span>Hỏi Quản gia</span></button>}</div>}
    {toast&&<div className="toast" role="status"><CheckCircle2 size={18}/>{toast}<button onClick={()=>setToast('')} aria-label="Đóng thông báo"><X size={15}/></button></div>}
    {modal&&<div className="modal-backdrop" onMouseDown={e=>{if(e.target===e.currentTarget)setModal(null)}}><div className="modal" role="dialog" aria-modal="true" aria-label={modal==='debt'?'Khoản nợ':modal==='transaction'?'Giao dịch':modal==='payment'?'Thanh toán':modal==='cash'?'Đối chiếu số dư':modal==='account'?'Xóa tài khoản':'Ngân sách'}><div className="modal-header"><div><div className="eyebrow">{modal==='debt'?'DỮ LIỆU KHOẢN NỢ':modal==='transaction'?'SỔ THU CHI':modal==='payment'?'TRẢ NỢ':modal==='cash'?'Đối chiếu số dư':modal==='account'?'BẢO MẬT TÀI KHOẢN':'QUẢN LÝ NGÂN SÁCH'}</div><h2>{modal==='debt'?(editingDebt?'Chỉnh sửa khoản nợ':'Thêm khoản nợ mới'):modal==='transaction'?(editingTransaction?'Sửa giao dịch':'Ghi giao dịch mới'):modal==='payment'?'Ghi nhận thanh toán':modal==='cash'?'Đối chiếu số dư':modal==='account'?'Xóa tài khoản':'Thiết lập ngân sách'}</h2></div><button className="icon-btn" onClick={()=>setModal(null)} aria-label="Đóng"><X size={22}/></button></div>
    {modal==='cash'&&<form className="modal-form" onSubmit={onCashOpening}><Field label="Ngày bắt đầu đối chiếu" hint="Mốc đầu ngày, trước tất cả giao dịch trong ngày đó."><input name="date" type="date" required max={today} defaultValue={data.cashOpening?.date||today}/></Field><Field label="Tổng tiền thực có đầu ngày" hint="Cộng tiền mặt, ngân hàng và ví; không cộng khoản phải thu hay hạn mức thẻ. Nếu không còn tiền, nhập 0."><CurrencyInput name="amount" defaultValue={data.cashOpening?.amount}/></Field><div className="modal-tip"><CircleAlert size={17}/> Giao dịch từ ngày này trở đi được tự động cộng/trừ; các khoản nợ cũ không tạo tiền vào.</div><div className="modal-actions"><button type="button" className="btn outline" onClick={()=>setModal(null)}>Hủy</button><button type="submit" className="btn primary">Lưu số dư</button></div></form>}
    {modal==='debt'&&<form className="modal-form" onSubmit={onDebtSubmit} key={editingDebt?.id||'new'}><Field label="Tên khoản nợ"><input name="name" autoFocus required maxLength={140} defaultValue={editingDebt?.name} placeholder="VD: Vay ngân hàng, thẻ tín dụng..."/></Field><div className="form-two"><Field label="Nhóm nợ"><select name="kind" defaultValue={editingDebt?.kind||'bank'}>{Object.entries(DEBT_KINDS).map(([k,v])=><option key={k} value={k}>{v}</option>)}</select></Field><Field label="Người / tổ chức cho vay"><input name="lender" maxLength={140} defaultValue={editingDebt?.lender} placeholder="VD: Ngân hàng ABC"/></Field></div><Field label="Nguồn gốc khoản nợ" hint="Nợ cũ không phát sinh tiền mặt; khoản tiền còn giữ đã nằm trong số dư đối chiếu."><select name="origin" disabled={editingDebt?.origin==='new_cash'} defaultValue={editingDebt?.origin|| (editingDebt?'':'opening_spent')}><option value="">Chưa xác định</option><option value="opening_spent">Nợ cũ – đã vay và tiêu hết</option><option value="opening_remaining">Nợ cũ – còn giữ một phần</option>{(!editingDebt||editingDebt.origin==='new_cash')&&<option value="new_cash">Khoản vay mới – thực nhận tiền hôm nay</option>}<option value="non_cash">Nợ không nhận tiền mặt</option></select></Field>{!editingDebt&&<Field label="Tiền thực nhận (chỉ khoản vay mới)" hint="Sau phí khấu trừ; không nhập lại vào thu nhập."><CurrencyInput name="cashReceived" defaultValue={0}/></Field>}<Field label="Hình thức thanh toán"><select name="repaymentType" defaultValue={editingDebt?.repaymentType||''}><option value="">Chưa xác định</option><option value="interest_only">Chỉ trả lãi định kỳ</option><option value="installment">Trả góp gốc và lãi</option><option value="flexible">Trả gốc theo thỏa thuận</option></select></Field><Field label="Dư nợ gốc hiện tại" hint="Số dư đang nợ tại thời điểm nhập. Khi ghi trả gốc, dư nợ sẽ tự giảm."><CurrencyInput name="balance" defaultValue={editingDebt?.balance}/></Field><div className="form-two"><Field label="Lãi suất (% / năm)"><input type="number" name="apr" min="0" max="1000" step="0.01" required defaultValue={editingDebt?.apr||0}/></Field><Field label="Thanh toán tối thiểu / tháng"><CurrencyInput name="minimum" defaultValue={editingDebt?.minimum||0}/></Field></div><Field label="Ngày đến hạn mỗi tháng"><select name="dueDay" defaultValue={editingDebt?.dueDay||10}>{Array.from({length:31},(_,i)=><option value={i+1} key={i}>Ngày {i+1}</option>)}</select></Field><div className="form-two"><Field label="Ngày đóng lãi mỗi tháng (nếu riêng)"><select name="interestDueDay" defaultValue={editingDebt?.interestDueDay||0}><option value="0">Không theo dõi riêng</option>{Array.from({length:31},(_,i)=><option key={i+1} value={i+1}>Ngày {i+1}</option>)}</select></Field><Field label="Tiền lãi dự kiến / tháng (VNĐ)"><CurrencyInput name="interestExpected" required={false} defaultValue={editingDebt?.interestExpected||0}/></Field></div><div className="modal-tip"><CircleAlert size={17}/> Chỉ khai báo lãi nếu có ngày đóng lãi riêng. Lãi dự kiến có thể đã nằm trong mức trả tối thiểu, không được cộng hai khoản để tính tổng tiền phải trả.</div><Field label="Ghi chú (không nhập thông tin tài khoản nhạy cảm)"><textarea name="note" rows={2} maxLength={2000} defaultValue={editingDebt?.note} placeholder="Thông tin bổ sung..."/></Field><div className="modal-actions"><button type="button" className="btn outline" onClick={()=>setModal(null)}>Hủy</button><button type="submit" className="btn primary"><Check size={17}/>{editingDebt?'Lưu thay đổi':'Thêm khoản nợ'}</button></div></form>}
    {modal==='transaction'&&<form className="modal-form" onSubmit={onTransactionSubmit} key={editingTransaction?.id||'new'}>{refund?<strong>Hoàn tiền · {editingTransaction?.category}</strong>:<div className="type-chooser"><label className={transType==='expense'?'active expense-type':''}><input type="radio" name="type" value="expense" checked={transType==='expense'} onChange={()=>setTransType('expense')}/><ArrowUpRight size={19}/> Khoản chi</label><label className={transType==='income'?'active income-type':''}><input type="radio" name="type" value="income" disabled={!!linkedRefunds.length||!!editingTransaction?.cardId} checked={transType==='income'} onChange={()=>setTransType('income')}/><ArrowDownLeft size={19}/> Khoản thu</label></div>}<Field label="Số tiền"><CurrencyInput name="amount" defaultValue={editingTransaction?.amount}/></Field><div className="form-two">{!refund&&<Field label="Danh mục"><select key={transType} name="category" defaultValue={editingTransaction?.type===transType?editingTransaction.category:undefined}>{[...new Set([...(editingTransaction?.type===transType?[editingTransaction.category]:[]),...(transType==='expense'?EXPENSE_CATEGORIES:INCOME_CATEGORIES)])].map(c=><option key={c} value={c}>{c}</option>)}</select></Field>}<Field label="Ngày giao dịch"><input name="date" type="date" max="2100-12-31" required defaultValue={editingTransaction?.date||transactionDate}/></Field></div>{transType==='expense'&&<div className="spending-behavior-fields"><div className="spending-behavior-intro"><NotebookPen size={18}/><div><strong>Nhật ký thói quen chi tiêu</strong><small>Gắn nhãn để Quản gia hiểu mục đích mua sắm. Có thể bỏ trống nếu chưa chắc.</small></div></div><div className="form-two"><Field label="Mục đích chi"><select name="need" defaultValue={editingTransaction?.need||''}><option value="">Chưa phân loại</option><option value="essential">Thiết yếu / bắt buộc</option><option value="flexible">Có thể cân nhắc / linh hoạt</option></select></Field><Field label="Lý do phát sinh"><select name="trigger" defaultValue={editingTransaction?.trigger||''}><option value="">Chưa ghi</option><option value="planned">Đã lên kế hoạch</option><option value="impulse">Mua bốc đồng</option><option value="promotion">Bị hấp dẫn bởi khuyến mãi</option><option value="emotion">Do cảm xúc</option><option value="social">Gặp gỡ, giao tiếp</option></select></Field></div></div>}<Field label="Ghi chú"><textarea name="note" rows={3} maxLength={2000} defaultValue={editingTransaction?.note||''} placeholder="VD: Tiền ăn trưa, thanh toán hợp đồng..."/></Field><div className="modal-tip"><CircleAlert size={17}/> Khoản trả nợ cần ghi ở màn hình Khoản nợ để cập nhật dư nợ và tránh tính trùng.</div><div className="modal-actions"><button type="button" className="btn outline" onClick={()=>setModal(null)}>Hủy</button><button className="btn primary" type="submit"><Check size={17}/> Lưu giao dịch</button></div></form>}
    {modal==='payment'&&<form className="modal-form" onSubmit={onPaymentSubmit}><Field label="Khoản nợ cần thanh toán"><select name="debtId" required value={selectedDebt} onChange={e=>setSelectedDebt(e.target.value)}>{activeDebts.map(d=><option value={d.id} key={d.id}>{d.name} — {displayMoney(d.balance)}</option>)}</select></Field><div className="payment-balance"><span>Dư nợ gốc đang ghi nhận</span><strong>{displayMoney(paymentDebt?.balance||0)}</strong></div>{paymentDebt&&<div className="payment-balance"><span>Lãi suất</span><strong>{annualLabel(paymentDebt)}</strong></div>}<Field label="Phần tiền trả vào gốc"><CurrencyInput name="principal" defaultValue={0}/></Field><div className="form-two"><Field label="Tiền lãi kỳ này"><CurrencyInput name="interest" defaultValue={0}/></Field><Field label="Phí phát sinh"><CurrencyInput name="fee" defaultValue={0}/></Field></div><div className="form-two"><Field label="Ngày thực trả"><input type="date" name="date" required max={today} defaultValue={today}/></Field><Field label="Áp dụng cho kỳ tháng"><input type="month" name="period" required defaultValue={thisMonth()}/></Field></div><Field label="Ghi chú"><textarea name="note" rows={2} maxLength={2000} placeholder="VD: Chuyển khoản kỳ tháng này"/></Field><div className="modal-tip"><CircleAlert size={17}/> Chọn đúng kỳ thanh toán (kể cả trả trễ cho tháng trước). Chỉ gốc làm giảm dư nợ; tiền gốc + lãi + phí ghi nhận chi vào ngày thực trả.</div><div className="modal-actions"><button type="button" className="btn outline" onClick={()=>setModal(null)}>Hủy</button><button className="btn primary" type="submit"><Check size={17}/> Ghi thanh toán</button></div></form>}
    {modal==='account'&&<form className="modal-form" onSubmit={async e=>{e.preventDefault();const fd=new FormData(e.currentTarget);const password=s(fd,'password');if(!window.confirm('Xóa vĩnh viễn tài khoản và TOÀN BỘ dữ liệu tài chính trên máy chủ?'))return;try{await onDeleteAccount(password)}catch(err){setToast(err instanceof Error?err.message:'Không thể xóa tài khoản.')}}}><p className="modal-account-warning">Bạn sẽ mất quyền truy cập toàn bộ khoản nợ, giao dịch và lịch sử thanh toán. Vui lòng xuất sao lưu JSON trước khi xác nhận. Hành động không thể hoàn tác.</p><Field label="Nhập mật khẩu để xác nhận"><input name="password" type="password" autoComplete="current-password" required minLength={1}/></Field><div className="modal-actions"><button type="button" className="btn outline" onClick={()=>setModal(null)}>Hủy</button><button type="submit" className="btn danger-outline">Xóa tài khoản vĩnh viễn</button></div></form>}{modal==='budget'&&<form className="modal-form" onSubmit={onBudgetSubmit}><Field label="Danh mục chi tiêu"><select name="category" defaultValue={editId||EXPENSE_CATEGORIES[0]}>{EXPENSE_CATEGORIES.map(cat=><option key={cat}>{cat}</option>)}</select></Field><Field label="Hạn mức mỗi tháng"><CurrencyInput name="limit" defaultValue={data.budgets.find(b=>b.category===(editId||EXPENSE_CATEGORIES[0]))?.limit||0}/></Field><div className="modal-tip"><CircleAlert size={17}/> Ngân sách dùng chung cho các tháng. Chỉ áp dụng cho khoản chi sinh hoạt, không bao gồm thanh toán nợ.</div><div className="modal-actions"><button type="button" className="btn outline" onClick={()=>setModal(null)}>Hủy</button><button className="btn primary" type="submit"><Check size={17}/> Lưu hạn mức</button></div></form>}
    </div></div>}
  </div>;
}
function TransactionList({transactions,onEdit,onRemove,displayMoney}:{transactions:Transaction[];onEdit:(t:Transaction)=>void;onRemove:(t:Transaction)=>void;displayMoney:(n:number)=>string}){
  if(!transactions.length)return <EmptyState icon={<ReceiptText size={29}/>} heading="Chưa có giao dịch nào" description="Ghi lại khoản thu hoặc chi để bắt đầu theo dõi dòng tiền."/>;
  return <div className="rows">{transactions.map(t=><div className="data-row" key={t.id}><div className={'transaction-icon '+t.type}><CategoryIcon name={t.category}/></div><div className="row-name"><strong>{t.refundOf?'Hoàn tiền · ':''}{t.category}</strong><span>{t.date>localISO()?'Chưa đến ngày · ':''}{dateLabel(t.date)}{t.note?' · '+t.note:''}</span></div><strong className={'amount '+(t.type==='income'?'positive-amount':'negative-amount')}>{t.type==='income'?'+':'−'}{displayMoney(t.amount)}</strong><div className="row-actions"><button className="icon-btn" title="Sửa giao dịch" aria-label="Sửa giao dịch" onClick={()=>onEdit(t)}><Pencil size={16}/></button><button className="icon-btn danger-hover" title="Xóa giao dịch" aria-label="Xóa giao dịch" onClick={()=>onRemove(t)}><Trash2 size={16}/></button></div></div>)}</div>;
}
