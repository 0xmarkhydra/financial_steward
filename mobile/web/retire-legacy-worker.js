// Replace only the retired React root worker, if it was installed previously.
if ('serviceWorker' in navigator) {
  navigator.serviceWorker.getRegistration('/').then(reg => {
    if (reg && [reg.active, reg.waiting, reg.installing].some(worker =>
      worker && new URL(worker.scriptURL).pathname === '/sw.js')) {
      return reg.update();
    }
  }).catch(() => {});
}

// iOS may resume a standalone window without navigating to the server.
const boot = document.querySelector('script[src^="flutter_bootstrap.js"]');
let checking = false;
async function checkRelease() {
  if (document.hidden || checking || !boot || document.getElementById('update-app')) return;
  checking = true;
  try {
    const response = await fetch('/', {cache: 'no-store', credentials: 'omit'});
    if (!response.ok) return;
    const next = (await response.text()).match(/src="(flutter_bootstrap\.js\?v=[a-f0-9]{16})"/);
    if (!next || next[1] === boot.getAttribute('src')) return;
    const button = document.createElement('button');
    button.id = 'update-app';
    button.textContent = 'Có bản mới · Tải lại';
    button.style.cssText = 'position:fixed;top:calc(env(safe-area-inset-top,0px) + 8px);left:50%;transform:translateX(-50%);z-index:2147483647;border:0;border-radius:24px;background:#076d64;color:white;padding:13px 18px;font:600 15px system-ui;white-space:nowrap;cursor:pointer';
    button.onclick = () => location.reload();
    document.body.append(button);
  } catch {
    // Keep the current session usable while offline.
  } finally {
    checking = false;
  }
}
document.addEventListener('visibilitychange', checkRelease);
window.addEventListener('pageshow', event => { if (event.persisted) checkRelease(); });
