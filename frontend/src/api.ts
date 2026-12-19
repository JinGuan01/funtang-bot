import type { ViewState } from './types';

let token = '';

export function initToken(): string {
  const params = new URLSearchParams(window.location.search);
  const t = params.get('t');
  if (t) {
    token = t;
    sessionStorage.setItem('funtang_token', t);
    // Remove token from URL bar for screenshot safety
    window.history.replaceState({}, document.title, window.location.pathname);
  } else {
    token = sessionStorage.getItem('funtang_token') || '';
  }
  return token;
}

export function getToken(): string {
  return token;
}

export async function apiGet(path: string): Promise<ViewState> {
  const res = await fetch(path, {
    method: 'GET',
    headers: { 'X-Token': token },
  });
  const data = await res.json();
  if (!res.ok) {
    throw new Error(data.error || `HTTP ${res.status}`);
  }
  return data as ViewState;
}

export async function apiPost(path: string, body: Record<string, unknown> = {}): Promise<ViewState> {
  const res = await fetch(path, {
    method: 'POST',
    headers: {
      'Content-Type': 'application/json',
      'X-Token': token,
    },
    body: JSON.stringify(body),
  });
  const data = await res.json();
  if (!res.ok) {
    throw new Error(data.error || `HTTP ${res.status}`);
  }
  return data as ViewState;
}

export function shortAddr(addr?: string): string {
  if (!addr) return '—';
  if (addr.length <= 12) return addr;
  return `${addr.slice(0, 6)}…${addr.slice(-5)}`;
}

export function formatCountdown(seconds: number): string {
  const s = Math.max(0, Math.floor(seconds));
  const h = Math.floor(s / 3600);
  const m = Math.floor((s % 3600) / 60);
  return `${h} 时 ${String(m).padStart(2, '0')} 分`;
}
