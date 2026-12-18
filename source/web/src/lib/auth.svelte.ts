import { api, clearToken, getToken, refreshToken, setToken } from '#lib/api.ts';

export type Account = { id: string; email: string; name: string; has_password: boolean; eraya_linked: boolean; mfa_enabled: boolean; has_pin: boolean; created_at: string; avatar: string | null };

export const auth = $state<{ account: Account | null; ready: boolean }>({ account: null, ready: false });

export async function loadMe() {
	auth.account = await api<Account>('/api/me/').catch(() => null);
}

export async function initAuth() {
	if (getToken() || (await refreshToken())) await loadMe();
	auth.ready = true;
}

export async function login(email: string, password: string, code = ''): Promise<{ mfa: boolean }> {
	const r = await api<{ access_token?: string; mfa_required?: boolean }>('/api/auth/login', { email, password, code });
	if (r.mfa_required) return { mfa: true };
	setToken(r.access_token!);
	localStorage.removeItem('locked'); // masuk ulang dengan kata sandi sudah membuktikan pemiliknya
	await loadMe();
	return { mfa: false };
}

export async function logout() {
	const r = await api<{ redirect?: string }>('/api/auth/logout', {}).catch(() => ({}) as { redirect?: string });
	clearToken();
	localStorage.removeItem('locked');
	auth.account = null;
	if (r.redirect) location.href = r.redirect; // akhiri sesi SSO juga
}

export const errKey = (e: unknown) => `err.${(e as { code?: string }).code ?? "server_error"}`;
