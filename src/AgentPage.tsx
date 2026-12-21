import { useMemo, useState } from 'react';
import { Bot, ShieldCheck, AlertTriangle, TrendingDown } from 'lucide-react';
import type { FinanceData } from './types';
import { financeReminders } from './debtCommand';
import { analyzeSpending } from './spendingCoach';
import { loansThrough, annualLabel, daysUntil, debtOrder, forecast, localISO, money, monthStats, thisMonth } from './finance';
type Finding={level:'high'|'medium'|'info';title:string;detail:string};
export function analyzeFinance(data:FinanceData):Finding[]{
 data=loansThrough(data);
 const today=localISO(), month=thisMonth(), stats=monthStats(data,month);
 const active=data.debts.filter(d=>d.balance>0);
 const findings:Finding[]=[];
 const coach=analyzeSpending(data,today);
 for(const item of coach.alerts){findings.push({level:item.level,title:item.title,detail:item.detail});}
 if(coach.configured)findings.push({level:'info',title:'Hạn mức chi linh hoạt mỗi ngày',detail:'Để bảo vệ quỹ dự phòng và nghĩa vụ trả nợ, tham khảo mức '+money(coach.dailyFlexible)+'/ngày trong '+coach.daysLeft+' ngày còn lại của tháng. Số liệu dựa trên thu chi bạn tự nhập.'});
 if(coach.configured)findings.push({
  level:coach.planShortfall?'high':'info',title:'Ngân sách chi tiêu linh hoạt',
  detail:coach.planShortfall?'Kế hoạch tháng này thiếu '+money(coach.planShortfall)+'. Kiểm tra các khoản đến hạn trước khi chi thêm.':
    'Hạn mức cả tháng '+money(coach.flexibleCap)+'. Còn '+money(coach.freeFlexible)+' theo kế hoạch sau các khoản đã chi. Đây không phải số dư tài khoản.'
 });
 for(const r of financeReminders(data,today)){
  if(r.debtId&&r.days!==undefined&&r.days>=0&&r.days<=3&&r.amount)
   findings.push({level:'medium',title:'Sắp đến hạn · '+r.title,detail:r.date+' · Còn '+money(r.amount)+'. '+r.detail});
 }
 if(!data.transactions.length)findings.push({level:'medium',title:'Chưa có lịch sử thu chi',detail:'Chưa thể dự báo dòng tiền thực tế. Hãy ghi lại thu nhập và chi tiêu để Agent đưa ra hạn mức chính xác hơn.'});
 if(!active.length){findings.push({level:'info',title:'Chưa có khoản nợ',detail:'Bạn có thể theo dõi chi tiêu và ngân sách; thêm khoản nợ nếu có để được cảnh báo ngày trả.'});return findings;}
 if(coach.configured && coach.minimumDebt>coach.debtBudget)findings.push({level:'high',title:'Thiếu ngân sách trả nợ tối thiểu',detail:'Thiếu '+money(coach.minimumDebt-coach.debtBudget)+' tháng này so với mức trả tối thiểu đã khai báo. Hãy xem lại ngân sách hoặc liên hệ tổ chức cho vay để trao đổi phương án hợp lệ.'});
 const due=(data.rollovers||[]).filter(r=>r.status==='planned'&&daysUntil(r.dueDate,today)<=7);
 for(const r of due){const d=data.debts.find(x=>x.id===r.debtId);findings.push({level:daysUntil(r.dueDate,today)<0?'high':'medium',title:'Đáo hạn: '+(d?.name||'Khoản vay'),detail:(daysUntil(r.dueDate,today)<0?'Đã quá hạn':'Sắp đến hạn')+' '+r.dueDate+' · '+money(r.amount)+' · phí dự kiến '+money(r.fee)+'. Cần xác minh nguồn tiền và điều khoản ngân hàng.'});}
 const repeats=new Map<string,number>();
 for(const r of data.rollovers||[]){if(r.status!=='cancelled')repeats.set(r.debtId,(repeats.get(r.debtId)||0)+1);}
 for(const [id,count]of repeats){if(count>=3)findings.push({level:'medium',title:'Đảo nợ nhiều lần',detail:(data.debts.find(d=>d.id===id)?.name||'Khoản vay')+' đã có '+count+' lần lên lịch đáo hạn. Cần xem xét tổng phí và khả năng giảm nợ gốc thực tế.'});}
 if(stats.remaining<0)findings.push({level:'high',title:'Dòng tiền tháng này âm',detail:'Thu nhập trừ sinh hoạt và trả nợ đang âm '+money(-stats.remaining)+'. Tránh dùng khoản vay mới để che thiếu hụt mà không có kế hoạch trả rõ ràng.'});
 const priority=debtOrder(active,data.preferences.strategy)[0];
 if(priority)findings.push({level:'info',title:'Ưu tiên theo chiến lược đã chọn',detail:priority.name+' ('+annualLabel(priority)+', dư nợ '+money(priority.balance)+') đứng đầu danh sách theo '+(data.preferences.strategy==='avalanche'?'lãi suất cao':'dư nợ nhỏ')+'. Đây là gợi ý, không thay thế điều khoản thực tế.'});
 if(!coach.configured)return findings;
 const projection=forecast(data.debts,coach.debtBudget,data.preferences.strategy,data.payments);
 if(projection.reason)findings.push({level:'medium',title:'Cần kiểm tra kế hoạch trả nợ',detail:projection.reason});
 if(projection.months!==null&&projection.shortfall===0)findings.push({level:'info',title:'Mô phỏng trả hết nợ',detail:'Theo giả định lãi suất cố định và giữ nguyên ngân sách trả nợ tháng này, ước tính '+projection.months+' tháng. Kết quả không phải cam kết từ ngân hàng.'});
 return findings;
}
export default function AgentPage({data}:{data:FinanceData}){
 const findings=useMemo(()=>analyzeFinance(data),[data]);
 const [question,setQuestion]=useState('');
 const [answer,setAnswer]=useState('');
 function ask(){const q=question.toLocaleLowerCase('vi');const selected=q.includes('đáo')||q.includes('thẻ')?findings.filter(f=>f.title.toLowerCase().includes('đáo')||f.title.includes('Đảo')):q.includes('trả')||q.includes('nợ')?findings.filter(f=>f.title.includes('nợ')||f.title.includes('trả')):findings;setAnswer((selected.length?selected:findings).map(f=>f.title+': '+f.detail).join('\n\n'));}
 return <><div className="page-heading"><div><div className="eyebrow">AI FINANCIAL AGENT · BẢN PHÂN TÍCH NỘI BỘ</div><h1>Trợ lý quản gia tài chính</h1><p>Phân tích dữ liệu tài chính bạn đã nhập, phát hiện rủi ro và đề xuất bước tiếp theo.</p></div></div>
 <section className="panel" style={{marginBottom:20}}><div style={{display:'flex',alignItems:'center',gap:12,marginBottom:14}}><Bot size={26}/><div><h2>Những việc cần chú ý</h2><small>Được tính từ dữ liệu hiện tại, không gửi dữ liệu tới mô hình AI bên ngoài</small></div></div><div style={{display:'grid',gap:12}}>{findings.map((f,i)=><div key={i} style={{padding:16,border:'1px solid #e7edf2',borderRadius:12,display:'flex',alignItems:'flex-start',gap:12}}>{f.level==='high'?<AlertTriangle color="#d24d57" size={21}/>:f.level==='medium'?<TrendingDown color="#c88730" size={21}/>:<ShieldCheck color="#1a9c83" size={21}/>}<div><strong>{f.title}</strong><p style={{marginTop:5,color:'#64748b',lineHeight:1.7}}>{f.detail}</p></div></div>)}</div></section>
 <section className="panel"><h2 style={{marginBottom:12}}>Hỏi trợ lý về dữ liệu của bạn</h2><p style={{color:'#64748b',marginBottom:16}}>Ví dụ: “Khoản nào nên trả trước?”, “Lịch đáo hạn có rủi ro gì?”, “Dòng tiền tháng này thế nào?”</p><form onSubmit={e=>{e.preventDefault();ask()}} style={{display:'flex',gap:10,flexWrap:'wrap'}}><input style={{flex:'1 1 260px',padding:12,border:'1px solid #d8e2e9',borderRadius:10}} value={question} onChange={e=>setQuestion(e.target.value)} maxLength={500} placeholder="Nhập câu hỏi về tài chính..." required/><button className="btn primary">Phân tích</button></form>{answer&&<div style={{whiteSpace:'pre-line',marginTop:18,padding:16,background:'#f6f9fb',borderRadius:12,lineHeight:1.8}}>{answer}</div>}</section><p className="projection-disclaimer">Phiên bản này là agent phân tích dựa trên quy tắc, chưa kết nối LLM hoặc tự gọi công cụ. Không tự tạo khoản vay, thanh toán hay sửa dữ liệu. Không nhập mật khẩu, OTP hoặc thông tin thẻ.</p></>;
}