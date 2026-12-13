// Replace only the retired React root worker, if it was installed previously.
if ('serviceWorker' in navigator) {
  navigator.serviceWorker.getRegistration('/').then(reg => {
    if (reg && [reg.active, reg.waiting, reg.installing].some(worker =>
      worker && new URL(worker.scriptURL).pathname === '/sw.js')) {
      return reg.update();
    }
  }).catch(() => {});
}
