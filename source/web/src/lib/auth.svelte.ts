import { api, clearToken, getToken, refreshToken, setToken } from '#lib/api.ts';
import { brand } from '#lib/brand.svelte.ts';
import { te } from '#lib/i18n/index.svelte.ts';
import { clearIdle, setIdleMinutes, startSession } from '#lib/idle.ts';
import { autoHr } from '#lib/hrLogin.ts';

export type Account = { id: string; email: string; name: string; has_password: boolean; eraya_linked: boolean; mfa_enabled: boolean; hr_managed?: boolean; has_pin: boolean; idle_action: 'lock' | 'logout'; idle_minutes: number; created_at: string; avatar: string | null };

export const auth = $state<{ account: Account | null; ready: boolean }>({ account: null, ready: false });

export async function loadMe() {
	const me = await api<Account>('/api/me/').catch(() => null);
	if (me) {
		setIdleMinutes(me.idle_minutes);
		startSession(me, getToken()); // sebelum auth.account terisi: hitungan sesi lama jangan sempat mengeluarkan akun ini
	}
	auth.account = me;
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

let loggedOut = false; // keluar di halaman ini: jangan mendahului logout HR, dan jangan langsung masuk lagi
export async function logout() {
	loggedOut = true;
	const r = await api<{ redirect?: string }>('/api/auth/logout', {}).catch(() => ({}) as { redirect?: string });
	clearToken();
	clearIdle();
	localStorage.removeItem('locked');
	localStorage.setItem('loggedOut', String(Date.now())); // tab lain ikut keluar
	auth.account = null;
	if (r.redirect) location.href = r.redirect; // akhiri sesi SSO juga
}

// Login SSO instalasi ini. hr = server SSO-nya Eraya HR (SSO_PROVIDER=hr).
const sso = $state({ on: false, hr: false, portal: '' });
export const loadSso = () => api<{ eraya: boolean; provider?: string; portal_url?: string }>('/api/auth/config').then((c) => { sso.on = c.eraya; sso.hr = c.provider === 'hr'; sso.portal = c.portal_url ?? ''; }, () => {});
export const isHr = () => sso.hr;
/** Halaman pilih aplikasi di Eraya HR; kosong = instalasi ini tidak memakai HR. */
export const portalUrl = () => sso.portal;
/** Halaman perusahaan di Eraya HR: perusahaan ditambah dan diubah di sana. Kosong = instalasi ini tidak memakai HR. */
export const hrCompanies = (add = false) => sso.portal && sso.portal.replace(/\/portal$/, `/companies${add ? '?new=1' : ''}`);
/** Halaman whitelabel di Eraya HR; kosong = instalasi ini tidak memakai HR. */
export const hrBrand = () => sso.portal && sso.portal.replace(/\/portal$/, '/settings/whitelabel');
/** Meneruskan halaman login ke Eraya HR; true = halaman sedang ditinggalkan. */
export function goHr(q: Pick<URLSearchParams, 'has'>) {
	if (!sso.on || !sso.hr || !autoHr(q, { loggedOut, framed: window.parent !== window, invited: !!sessionStorage.getItem('pendingInvite') })) return false;
	location.replace('/auth/eraya/start');
	return true;
}
/** Opsi whitelabel "sembunyikan SSO" tidak berlaku untuk Eraya HR: anggota tidak punya cara masuk lain. */
export const ssoShown = () => sso.on && (sso.hr || !brand.hide_sso);
/** Teks yang menyebut Eraya/Eraya SSO, disesuaikan dengan server SSO-nya. */
export const ssoText = (key: string) => (sso.hr ? te(key).replace(/Eraya(?: SSO)?/g, 'Eraya HR') : te(key));

export const errKey = (e: unknown) => `err.${(e as { code?: string }).code ?? "server_error"}`;
