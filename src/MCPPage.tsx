import { useEffect, useState } from 'react';
import { AlertTriangle, BookOpen, CheckCircle2, Clipboard, Code2, ExternalLink, Link2, LockKeyhole, RefreshCw, ShieldCheck } from 'lucide-react';
import { request } from './api';

type Tool = { name: string; description: string; inputSchema: unknown };
type MCPResult = { result?: {tools?: Tool[]}; error?: {message?: string} };
type OAuthStatus={configured:boolean;endpoint:string;oauthIssuer:string;authorizedConnections:number};

const TOOLS = [
  {
    name: 'query_savings_goals',
    title: 'Tiến độ tiết kiệm',
    detail: 'Xem số đã dành, còn thiếu và mức cần góp mỗi ngày.',
    example: 'Xem mục tiêu tiết kiệm.',
  },
  {
    name: 'manage_savings_goal',
    title: 'Quản lý mục tiêu',
    detail: 'Tạo, sửa, góp thêm, rút bớt hoặc xác nhận xóa mục tiêu. Không chuyển tiền.',
    example: 'Tạo mục tiêu Du lịch 10 triệu, đã dành 2 triệu.',
  },
  {
    name: 'query_net_worth',
    title: 'Tài sản ròng theo sổ',
    detail: 'Tiền hiện có cộng gốc còn phải thu, trừ dư nợ vay và thẻ. Chưa tính giá trị các tài sản khác.',
    example: 'Tài sản ròng của tôi là bao nhiêu?',
  },
  {
    name: 'get_financial_summary',
    title: 'Tổng quan tài chính',
    detail: 'Dư nợ, thu nhập, chi tiêu, số tiền đã trả nợ và dòng tiền ròng trong tháng.',
    example: 'Tổng hợp tình hình tài chính tháng này cho tôi.',
  },
  {
    name: 'list_upcoming_payments',
    title: 'Lịch nợ và đáo hạn',
    detail: 'Các lịch trả nợ, đáo thẻ và đáo hạn trong 30 ngày tiếp theo (ngày dự kiến).',
    example: '30 ngày tới có những khoản nợ nào cần chuẩn bị?',
  },
  {
    name: 'suggest_spending_budget',
    title: 'Gợi ý ngân sách',
    detail: 'Ước lượng khoản có thể chi tiêu từ thu nhập, sinh hoạt thiết yếu, dự phòng và trả nợ tối thiểu.',
    example: 'Tôi được phép chi tiêu thêm bao nhiêu trong tháng?',
  },
  {
    name: 'analyze_spending_behavior',
    title: 'Phân tích hành vi chi tiêu',
    detail: 'Phân tích chi thiết yếu, chi linh hoạt, khoản mua bốc đồng và gợi ý mức chi tháng/ngày dựa trên dữ liệu đã gắn nhãn.',
    example: 'Tôi đang có thói quen chi tiêu nào cần điều chỉnh?',
  },
  {name:'list_financial_records',title:'Tra cứu bản ghi',detail:'Tìm ID khoản nợ, khoản phải thu và giao dịch để thao tác chính xác.',example:'Ai đang nợ tôi?'},
  {name:'record_transaction',title:'Ghi thu chi',detail:'Ghi giao dịch đã phát sinh.',example:'Hôm nay ăn sáng 50 nghìn.'},
  {name:'record_shared_expense',title:'Chia hóa đơn',detail:'Chỉ tính phần của bạn vào chi tiêu, theo dõi riêng số tiền bạn bè cần trả lại.',example:'Tôi trả cả bữa tối 600k, chia đều với An và Bình. Hai bạn chưa trả.'},
  {name:'record_loan_given',title:'Cho vay',detail:'Theo dõi khoản phải thu, không tính vào chi sinh hoạt.',example:'Cho bạn vay 3 triệu.'},
  {name:'record_loan_repayment',title:'Thu hồi khoản vay',detail:'Ghi nhận tiền gốc đã nhận, hỗ trợ trả từng phần.',example:'Bạn vừa trả 1 triệu tiền vay.'},
  {name:'record_debt',title:'Ghi khoản nợ',detail:'Tạo khoản nợ phải trả.',example:'Tôi nợ ngân hàng 10 triệu, hạn ngày 15.'},
  {name:'record_debt_payment',title:'Trả nợ',detail:'Ghi gốc, lãi và phí riêng.',example:'Trả gốc 2 triệu, lãi 100 nghìn.'},
  {name:'create_cash_plan',title:'Lịch thu chi',detail:'Lập lịch dự kiến, không phải tiền thực nhận.',example:'Ngày 20 cần đóng 3 triệu.'},
  {name:'set_budget',title:'Hạn mức',detail:'Cập nhật ngân sách theo nhóm.',example:'Giới hạn ăn uống 3 triệu mỗi tháng.'},
  {name:'record_phuong_entry',title:'Góp / lĩnh phường',detail:'Ghi khoản đã phát sinh theo kỳ và dây phường.',example:'Đóng phường kỳ 3, 500 nghìn.'},
  {name:'create_phuong_group',title:'Tạo dây phường',detail:'Thiết lập kỳ góp và số kỳ.',example:'Chơi phường ngày 200 nghìn, 30 kỳ.'},
  {name:'create_rollover',title:'Lịch đáo hạn',detail:'Ghi mốc đáo hạn của khoản nợ.',example:'Ngày 20 đáo thẻ 10 triệu.'},
  {name:'update_rollover_status',title:'Cập nhật đáo hạn',detail:'Đánh dấu hoàn thành hoặc hủy lịch.',example:'Đã xử lý đáo thẻ.'},
  {name:'settle_cash_plan',title:'Xác nhận thu chi',detail:'Chuyển lịch dự kiến thành giao dịch đã phát sinh.',example:'Đã nhận khoản tiền dự kiến.'},
  {name:'cancel_cash_plan',title:'Hủy lịch thu chi',detail:'Hủy khoản chưa phát sinh.',example:'Hủy lịch thanh toán ngày 20.'},
  {name:'set_loan_due_date',title:'Hẹn trả khoản vay',detail:'Ghi hạn trả đã thống nhất.',example:'Bạn hẹn trả nợ ngày 25.'},
  {name:'update_financial_preferences',title:'Cấu hình tài chính',detail:'Đặt hoặc bỏ ví mặc định, cập nhật thu nhập, thiết yếu và dự phòng.',example:'Thu nhập tháng 30 triệu.'},
  {name:'correct_transaction',title:'Sửa giao dịch',detail:'Chỉ sửa khi người dùng xác nhận.',example:'Sửa khoản ăn sáng thành 45 nghìn.'},
  {name:'void_financial_record',title:'Hủy bản ghi sai',detail:'Yêu cầu xác nhận, ghi nhật ký và hoàn nguyên dư nợ nếu cần.',example:'Hủy giao dịch nhập nhầm.'},
];
const HELP = 'https://help.openai.com/en/articles/12584461-developer-mode-and-mcp-apps-in-chatgpt';

export default function MCPPage() {
  const [available, setAvailable] = useState<string[] | null>(null);
  const [error, setError] = useState('');
  const [loading, setLoading] = useState(false);
  const [copied, setCopied] = useState(false);
  const [oauthStatus,setOAuthStatus]=useState<OAuthStatus|null>(null);
  const [oauthError,setOAuthError]=useState('');
  const [revoking,setRevoking]=useState(false);
  const [oauthMessage,setOAuthMessage]=useState('');
  useEffect(()=>{let active=true;void request<OAuthStatus>('/api/v1/mcp/status').then(v=>{if(active)setOAuthStatus(v)}).catch(e=>{if(active)setOAuthError(e instanceof Error?e.message:'Lỗi đọc trạng thái OAuth')});return()=>{active=false}},[]);
  const endpoint = oauthStatus?.endpoint || (import.meta.env.VITE_API_URL || window.location.origin).replace(/\/$/, '') + '/mcp';
  async function revokeAccess(){
    if(revoking||!window.confirm('Thu hồi TẤT CẢ quyền MCP đã cấp cho các ứng dụng ngoài, bao gồm ChatGPT? Các phiên này sẽ không đọc được dữ liệu nữa.'))return;
    setRevoking(true);setOAuthMessage('');
    try{await request<{revoked:boolean}>('/api/v1/mcp/revoke','POST');
      setOAuthMessage('Đã thu hồi tất cả các phiên OAuth của tài khoản.');setOAuthStatus(old=>old?{...old,authorizedConnections:0}:old);
    }catch(e){setOAuthMessage(e instanceof Error?e.message:'Không thể thu hồi quyền.')}finally{setRevoking(false)}
  }
  async function testTools() {
    if (loading) return;
    setLoading(true);
    setError('');
    setAvailable(null);
    try {
      const data = await request<MCPResult>('/mcp', 'POST', { jsonrpc: '2.0', id: 1, method: 'tools/list', params: {} });
      if (data.error || !Array.isArray(data.result?.tools)) {
        throw new Error(data.error?.message || 'MCP không trả về danh sách công cụ hợp lệ.');
      }
      setAvailable(data.result.tools.map(t => t.name));
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Không thể kiểm tra MCP.');
    } finally {
      setLoading(false);
    }
  }
  async function copyEndpoint() {
    try {
      await navigator.clipboard.writeText(endpoint);
      setCopied(true);
    } catch {
      setError('Không thể sao chép. Vui lòng chọn và sao chép địa chỉ thủ công.');
    }
  }

  return <>
    <div className="page-heading">
      <div>
        <div className="eyebrow">TÍCH HỢP TRỢ LÝ · MODEL CONTEXT PROTOCOL</div>
        <h1>Kết nối ChatGPT qua MCP</h1>
        <p>Giúp trợ lý AI đọc và ghi số liệu tài chính theo quyền bạn cấp, không cần nhập tay.</p>
      </div>
    </div>

    <section className="panel mcp-status" aria-label="Trạng thái tích hợp MCP">
      <div className="mcp-status-icon"><LockKeyhole size={22}/></div>
      <div>
        <strong>{oauthStatus?.configured?'OAuth MCP đã được cấu hình — thử kết nối ChatGPT':'Chưa xác nhận máy chủ OAuth đã sẵn sàng'}</strong>
        <p>{oauthStatus?.configured?'Máy chủ công bố OAuth metadata, đăng nhập + cấp quyền đọc và ghi riêng và hỗ trợ PKCE/refresh token. Bạn vẫn cần thử đăng nhập và quét công cụ trên ChatGPT; kiểm tra cấu hình DNS của tên miền và đúng URL MCP.':'Cần thiết lập MCP_PUBLIC_ORIGIN trên Go API và xác nhận DNS hoạt động. Không nhập Client ID / Client Secret tự chế vào ChatGPT khi OAuth discovery chưa hoạt động.'}</p>
        {oauthStatus&&<p><strong>Phiên kết nối còn hiệu lực: {oauthStatus.authorizedConnections}</strong></p>}
        {oauthStatus?.authorizedConnections ? <button type="button" className="btn outline" disabled={revoking} onClick={()=>void revokeAccess()}><LockKeyhole size={15}/>{revoking?'Đang thu hồi...':'Ngắt tất cả kết nối MCP'}</button>:null}
        {oauthMessage&&<small role="status">{oauthMessage}</small>}
        {oauthError&&<small role="alert">{oauthError}</small>}
        <small>Không sao chép access token, mật khẩu ngân hàng, số thẻ hay OTP sang ChatGPT hoặc cấu hình của bên thứ ba.</small>
      </div>
    </section>

    <section className="panel mcp-panel">
      <div className="mcp-panel-heading">
        <div><div className="eyebrow">CÔNG CỤ ĐÃ TRIỂN KHAI</div><h2>{TOOLS.length} chức năng MCP</h2></div>
        <button className="btn outline" type="button" disabled={loading} onClick={() => void testTools()}><RefreshCw size={16}/>{loading ? 'Đang kiểm tra...' : 'Kiểm tra MCP'}</button>
      </div>
      <div className="mcp-tool-grid">
        {TOOLS.map(tool => <div className="mcp-tool" key={tool.name}>
          <div className="mcp-tool-title">
            <ShieldCheck size={18}/>
            <strong>{tool.title}</strong>
            {available?.includes(tool.name) && <span className="mcp-tool-ready"><CheckCircle2 size={14}/> API OK</span>}
          </div>
          <code>{tool.name}</code>
          <p>{tool.detail}</p>
          <small>Ví dụ: “{tool.example}”</small>
        </div>)}
      </div>
      {available && <p className="mcp-check-good" role="status"><CheckCircle2 size={16}/> MCP trên máy chủ đã trả về {available.length} công cụ. Đây chỉ là kiểm tra API nội bộ, chưa xác nhận ChatGPT kết nối thành công.</p>}
      {error && <p className="mcp-check-error" role="alert"><AlertTriangle size={16}/>{error}</p>}
    </section>

    <section className="panel mcp-panel">
      <div className="mcp-panel-heading"><div><div className="eyebrow">HƯỚNG DẪN</div><h2>Kiểm tra và kết nối OAuth với ChatGPT</h2></div><BookOpen size={22}/></div>
      <ol className="mcp-steps">
        <li><strong>Đăng nhập Quản gia</strong><p>Dùng tài khoản của chính bạn khi trang Quản gia mở màn hình cấp quyền. Cấp quyền đọc hoặc đọc và ghi theo màn hình đồng ý; có thể thu hồi ngay tại trang này.</p></li>
        <li><strong>Mở ChatGPT trên trình duyệt web</strong><p>Trong tài khoản hoặc workspace được hỗ trợ, vào Settings → Apps, bật Developer mode nếu có quyền. Vị trí tùy chọn có thể khác nhau theo gói.</p></li>
        <li><strong>Tạo ứng dụng MCP tùy chỉnh</strong><p>Chọn Create, nhập đúng URL MCP bên dưới, chọn OAuth → Scan Tools. ChatGPT phải đọc được metadata trên chính tên miền này. Nếu báo không tự phát hiện OAuth, hãy kiểm tra DNS/CNAME và trạng thái máy chủ trước, không tự đoán Client ID.</p></li>
        <li><strong>Kiểm tra và sử dụng</strong><p>Chọn ứng dụng Quản gia trong cuộc trò chuyện và hỏi về thu chi, lịch trả nợ hoặc ngân sách. Chỉ sử dụng sau khi kết nối đã vượt qua kiểm thử bảo mật.</p></li>
      </ol>
      <a className="mcp-doc-link" href={HELP} target="_blank" rel="noopener noreferrer"><ExternalLink size={16}/> Xem tài liệu kết nối ứng dụng MCP của OpenAI</a>
    </section>

    <section className="panel mcp-panel">
      <div className="mcp-panel-heading"><div><div className="eyebrow">DÀNH CHO LẬP TRÌNH VIÊN</div><h2>Endpoint thử nghiệm</h2></div><Code2 size={22}/></div>
      <p className="mcp-endpoint-note">Địa chỉ OAuth MCP hiện tại. <strong>Chỉ kết nối khi đã xác nhận DNS, HTTPS và trạng thái OAuth công bố được metadata.</strong> Đừng nhập dữ liệu tài chính thật lên staging.</p>
      <div className="mcp-endpoint"><Link2 size={17}/><code>{endpoint}</code><button type="button" onClick={() => void copyEndpoint()} aria-label="Sao chép địa chỉ MCP"><Clipboard size={17}/> {copied ? 'Đã sao chép' : 'Sao chép'}</button></div>
      <p className="mcp-endpoint-note">Quyền ghi cho phép ghi nhận dữ liệu tài chính; không có công cụ tự chuyển tiền hoặc thanh toán thật. Kết nối cũ cần cấp lại quyền ghi. Các số liệu dựa vào thông tin người dùng nhập, không phải số dư ngân hàng đã được xác minh.</p>
    </section>
  </>;
}