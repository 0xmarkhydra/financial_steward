// Run with Playwright installed locally or on NODE_PATH.
import {createRequire} from 'node:module'
import {readFile} from 'node:fs/promises'
import assert from 'node:assert/strict'
const {chromium} = createRequire(import.meta.url)('playwright')
const html = await readFile(new URL('../backend/cmd/server/finance_card.html',import.meta.url),'utf8')
const browser=await chromium.launch({headless:true})
try {
  const page=await browser.newPage()
  const errors=[]
  page.on('pageerror',e=>errors.push(e.message))
  page.on('request',req=>errors.push(req.url()))
  await page.setContent(`<style>body{margin:0}iframe{border:0;width:100%;height:600px}</style>
    <iframe sandbox="allow-scripts"></iframe><script>
    const frame=document.querySelector('iframe')
    window.send=msg=>frame.contentWindow.postMessage({jsonrpc:'2.0',...msg},'*')
    window.onmessage=e=>{
      if(e.data.method==='ui/initialize')send({id:1,result:{protocolVersion:'2026-01-26',hostContext:{theme:'light'}}})
      if(e.data.method==='ui/notifications/initialized')window.ready=true
    }
    </script>`)
  await page.evaluate(html=>document.querySelector('iframe').srcdoc=html,html)
  await page.waitForFunction(()=>window.ready,null,{timeout:4000})
  const view=page.frames()[1]
  const cases=[
    ...Object.entries({USD:'−$12.50',EUR:'−€12.50',CNY:'−¥12.50',RUB:'−12.50 ₽'}).map(([currency,expected])=>({type:'transaction',title:currency,currency,expected,status:'Đã ghi',amount:-12.5})),
    {type:'spendable',title:'Giá dự kiến',status:'Tính thử · Chưa ghi sổ',amount:650000,detail:'Đã giữ tiền trả đủ sao kê.',rows:[{label:'Trần chi một lần',amount:500000},{label:'Vượt trần',amount:150000,detail:'Không phải số tiền thiếu trong ví'},{label:'Chi chung mỗi ngày sau khi mua',amount:0,detail:'Kể cả hôm nay'}]},
    {type:'spendable',title:'Chi linh hoạt tối đa mỗi ngày',status:'Đến cuối tháng',amount:0,detail:'Ưu tiên chi thiết yếu và khoản đến hạn.',rows:[{label:'Tổng tiền còn thiếu',amount:1000000,detail:'Để giữ đủ các khoản dự trù'}]},
    {type:'debt',title:'Shinhan',amount:50000000,status:'Đã thêm khoản nợ',detail:'Tối thiểu: 2.000.000 ₫/tháng · ngày 25\nKhông tính lãi'},
    {type:'transaction',title:'Trà sữa',status:'Đã ghi',amount:-60000},
    {type:'spending',title:'Chi theo danh mục',status:'Tháng này',amount:1850000,rows:[{label:'Ăn uống',amount:950000},{label:'Di chuyển',amount:580000},{label:'Hiếu hỉ',amount:320000}]},
    {type:'deadlines',title:'Lịch 30 ngày',status:'Dự kiến',rows:[{label:'Thẻ tín dụng',detail:'2026-12-23 · Tối thiểu',amount:1500000}]},
    {type:'balance',title:'Số dư theo sổ',status:'Chưa có số dư đầu kỳ'},
    {type:'transaction',title:'<img src=x onerror=alert(1)>'+' Tên tiếng Việt rất dài'.repeat(4),status:'Đã xóa',amount:-9000000000000000}
  ]
  let checked=0
  for(const width of [320,390,768,1024,1440]){
    await page.setViewportSize({width,height:680})
    for(const theme of ['dark','light']){
      await page.evaluate(theme=>send({method:'ui/notifications/host-context-changed',params:{theme}}),theme)
      for(const c of cases){
        await page.evaluate(card=>send({method:'ui/notifications/tool-result',params:{structuredContent:{card}}}),{currency:'VND',...c,version:1,date:'2026-12-18'})
        await view.waitForFunction(title=>document.querySelector('h1')?.textContent===title,c.title,{timeout:2000})
        assert.equal(await view.evaluate(()=>document.documentElement.style.colorScheme),theme)
        assert(await view.evaluate(()=>document.body.scrollWidth<=innerWidth && !document.querySelector('img')))
        if(c.type==='debt'){
          assert.equal(await view.locator('.amount').innerText(),'50.000.000 ₫')
          assert.deepEqual(await view.locator('small').allTextContents(),c.detail.split('\n'))
        }
        if(c.type==='balance') assert.equal(await view.locator('.amount').count(),0)
        if(c.title==='Giá dự kiến'){
          assert.equal(await view.locator('.amount').innerText(),'650.000 ₫')
          assert.deepEqual(await view.locator('.row strong').allTextContents(),['500.000 ₫','150.000 ₫','0 ₫'])
        } else if(c.type==='spendable'){
          assert.equal(await view.locator('.amount').innerText(),'0 ₫')
          assert.equal(await view.locator('.row strong').innerText(),'1.000.000 ₫')
          assert.deepEqual(await view.locator('small').allTextContents(),[c.detail,c.rows[0].detail])
        }
        if(c.title==='Trà sữa') assert.equal(await view.locator('.amount').innerText(),'−60.000 ₫')
        if(c.expected) assert.equal(await view.locator('.amount').innerText(),c.expected)
        if(c.type==='spending') assert.equal(await view.locator('progress').count(),3)
        if(c.type==='deadlines') assert.match(await view.locator('.row').innerText(),/23\/12\/2026/)
        checked++
      }
    }
  }
  await page.evaluate(()=>send({method:'ui/notifications/tool-result',params:{isError:true}}))
  await view.waitForFunction(()=>document.body.innerText.includes('Chưa xác nhận'))
  assert.deepEqual(errors,[])
  console.log(checked,'card layouts passed, including sandbox handshake and error state')
} finally { await browser.close() }
