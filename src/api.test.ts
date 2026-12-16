import { afterEach, describe, expect, it, vi } from 'vitest';
import { EMPTY_DATA } from './types';
import type { FinanceData } from './types';

const storage = vi.hoisted(() => ({ get: vi.fn() }));
vi.mock('@capacitor/core', () => ({ Capacitor: { isNativePlatform: () => true } }));
vi.mock('@aparajita/capacitor-secure-storage', () => ({ SecureStorage: storage }));

afterEach(() => {
  vi.unstubAllGlobals();
  vi.unstubAllEnvs();
  vi.resetModules();
});

describe('session-bound saves', () => {
  it('does not send account A data with a later account B token', async () => {
    vi.stubEnv('VITE_API_URL', 'https://fake.invalid');
    let release!: (token: string) => void;
    storage.get.mockImplementation(() => new Promise<string>(resolve => { release = resolve; }));
    let received: { authorization: string; body: unknown } | undefined;
    vi.stubGlobal('fetch', async (_url: string, options: RequestInit) => {
      received = {
        authorization: (options.headers as Record<string, string>).Authorization,
        body: JSON.parse(options.body as string),
      };
      return new Response(JSON.stringify({ revision: 2 }), { status: 200 });
    });
    const api = await import('./api');
    const saveForSession = api.saveState as (data: FinanceData, revision: number, token: string) => Promise<{revision: number}>;
    const data = { ...structuredClone(EMPTY_DATA), cashOpening: { date: '2026-01-01', amount: 100 } };
    const pending = saveForSession(data, 1, 'token-a');
    if (release) release('token-b');
    await pending;
    expect(received).toEqual({ authorization: 'Bearer token-a', body: { data, revision: 1 } });
  });
});
