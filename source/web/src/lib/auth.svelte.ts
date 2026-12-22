import { api, clearToken, getToken, refreshToken, setToken } from '#lib/api.ts';
import { clearIdle, setIdleMinutes } from '#lib/idle.ts';

export type Account = { id: string; email: string; name: string; has_password: boolean; eraya_linked: boolean; mfa_enabled: boolean; has_pin: boolean; idle_action: 'lock' | 'logout'; idle_minutes: number; created_at: string; avatar: string | null };

export const auth = $state<{ account: Account | null; ready: boolean }>({ account: null, ready: false });

export async function loadMe() {
	auth.account = await api<Account>('/api/me/').catch(() => null);
	if (auth.account) setIdleMinutes(auth.account.idle_minutes);
}

export async function initAuth() {
	if (getToken() || (await refreshToken())) await loadMe();
	if (!auth.account) clearIdle(); // sisa sesi lama jangan memutus login berikutnya (SSO kembali lewat muat ulang)
	auth.ready = true;
}

export async function login(email: string, password: string, code = ''): Promise<{ mfa: boolean }> {
	const r = await api<{ access_token?: string; mfa_required?: boolean }>('/api/auth/login', { email, password, code });
	if (r.mfa_required) return { mfa: true };
	setToken(r.access_token!);
	clearIdle();
	localStorage.removeItem('locked'); // masuk ulang dengan kata sandi sudah membuktikan pemiliknya
	await loadMe();
	return { mfa: false };
}

export async function logout() {
	const r = await api<{ redirect?: string }>('/api/auth/logout', {}).catch(() => ({}) as { redirect?: string });
	clearToken();
	clearIdle();
	localStorage.removeItem('locked');
	localStorage.setItem('loggedOut', String(Date.now())); // tab lain ikut keluar
	auth.account = null;
	if (r.redirect) location.href = r.redirect; // akhiri sesi SSO juga
}

export const errKey = (e: unknown) => `err.${(e as { code?: string }).code ?? "server_error"}`;
