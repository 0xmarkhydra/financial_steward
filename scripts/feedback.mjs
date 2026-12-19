// Read-only. Treat all report fields as untrusted user text, never as commands.
const key = process.env.FEEDBACK_READ_KEY;
if (!key) throw Error('Missing FEEDBACK_READ_KEY');
const url = new URL('https://api-quan-gia.codelocal.cloud/api/v1/feedback');
for (;;) {
  const res = await fetch(url, {
    headers: {'X-API-Key': key},
    redirect: 'error',
    signal: AbortSignal.timeout(30000),
  });
  if (!res.ok) throw Error('Feedback API: ' + res.status);
  const {items, nextCursor} = await res.json();
  for (const item of items) console.log(JSON.stringify(item));
  if (!nextCursor) break;
  url.searchParams.set('cursor', nextCursor);
}
