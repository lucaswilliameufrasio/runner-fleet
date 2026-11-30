import { browser } from '$app/environment';
import { setCSRF, type Row } from '$lib/api';

export const ssr = false;

export type PanelData = {
  auth?: Row;
  state?: Row;
  settings?: Row;
  loadError?: string;
};

function isRecord(value: unknown): value is Row {
  return typeof value === 'object' && value !== null && !Array.isArray(value);
}

async function readRecord(response: Response): Promise<Row | undefined> {
  const body: unknown = await response.json();
  if (!isRecord(body)) {
    return undefined;
  }
  return body;
}

export async function load({ fetch }: { fetch: typeof globalThis.fetch }): Promise<PanelData> {
  if (!browser) {
    return {};
  }
  try {
    const authResponse = await fetch('/api/auth/status');
    if (!authResponse.ok) {
      return { loadError: 'Não consegui confirmar a sessão. Recarregue a página.' };
    }
    const auth = await readRecord(authResponse);
    if (!auth) {
      return { loadError: 'Não consegui confirmar a sessão. Recarregue a página.' };
    }
    const csrf = auth.csrf;
    if (typeof csrf === 'string') {
      setCSRF(csrf);
    } else {
      setCSRF('');
    }
    if (auth.authenticated !== true) {
      return { auth, state: {}, settings: {} };
    }
    const [stateResponse, settingsResponse] = await Promise.all([
      fetch('/api/state'),
      fetch('/api/settings'),
    ]);
    if (!stateResponse.ok || !settingsResponse.ok) {
      return { auth, loadError: 'Não consegui carregar os dados do painel. Recarregue a página.' };
    }
    const state = await readRecord(stateResponse);
    const settings = await readRecord(settingsResponse);
    if (!state || !settings) {
      return { auth, loadError: 'Não consegui carregar os dados do painel. Recarregue a página.' };
    }
    return { auth, state, settings };
  } catch {
    return { loadError: 'Não consegui carregar os dados do painel. Recarregue a página.' };
  }
}
