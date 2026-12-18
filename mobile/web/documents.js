// Only read the clipboard on a paste in the composer or an explicit button press.
document.addEventListener('paste', event => {
  const image = [...(event.clipboardData?.files || [])].find(f => f.type.startsWith('image/'));
  if (image && window.cuPaste?.(image)) event.preventDefault();
}, true);

window.cuClipboard = async () => {
  for (const item of await navigator.clipboard.read()) {
    const type = item.types.find(t => t.startsWith('image/'));
    if (type) return item.getType(type);
  }
  return null;
};

window.cuExtract = async (bytes, pdf) => {
  if (pdf) {
    const lib = await import('/readers/pdf.min.mjs');
    lib.GlobalWorkerOptions.workerSrc = '/readers/pdf.worker.min.mjs';
    const task = lib.getDocument({data: bytes.slice(), isEvalSupported: false, stopAtErrors: true});
    try {
      const doc = await task.promise;
      let text = '';
      for (let i = 1; i <= doc.numPages && text.length <= 500000; i++) {
        const page = await doc.getPage(i);
        const content = await page.getTextContent();
        text += content.items.map(v => (v.str || '') + (v.hasEOL ? '\n' : ' ')).join('') + '\n';
        page.cleanup();
        if (i === 100 && doc.numPages > i) throw Error('PDF > 100');
      }
      return text;
    } finally { await task.destroy(); }
  }
  if (!window.Tesseract) {
    await new Promise((resolve, reject) => {
      const script = document.createElement('script');
      script.src = '/readers/tesseract.min.js';
      script.onload = resolve;
      script.onerror = reject;
      document.head.appendChild(script);
    });
  }
  const root = location.origin + '/readers/';
  const worker = await Tesseract.createWorker('vie', 1, {
    workerPath: root+'worker.min.js', corePath: root+'tesseract-core-lstm.wasm.js',
    langPath: root, workerBlobURL: false,
  });
  try {
    const {data} = await worker.recognize(bytes);
    return data.text;
  } finally { await worker.terminate(); }
};
