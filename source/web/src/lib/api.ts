// Klien API. Access token hanya di memori; refresh token = cookie httpOnly yang dikelola server.
// Jendela (iframe) memakai token induk agar tidak berebut refresh-cookie.
let access: string = (() => { try { return window.parent !== window ? (window.parent as any).__siakToken?.() ?? '' : ''; } catch { return ''; } })();
let refreshing: Promise<boolean> | null = null;

export class ApiError extends Error {
	constructor(
		public status: number,
		public code: string
	) {
		super(code);
	}
}

export const getToken = () => access;
export const clearToken = () => (access = '');

export function refreshToken(): Promise<boolean> {
	refreshing ??= fetch('/api/auth/refresh', { method: 'POST' })
		.then(async (r) => {
			if (!r.ok) return false;
			access = (await r.json()).access_token;
			return true;
		})
		.catch(() => false)
		.finally(() => (refreshing = null));
	return refreshing;
}

export function setToken(t: string) {
	access = t;
}

// Idempotency-Key: kiriman yang belum pasti nasibnya (jaringan putus, 5xx) memakai kunci yang sama saat isinya dikirim ulang,
// begitu juga klik ganda. Setelah ada jawaban pasti, kiriman berikutnya dianggap baru walau isinya sama.
const unsure = new Map<string, string>();
const newKey = () => [...crypto.getRandomValues(new Uint8Array(16))].map((b) => b.toString(16).padStart(2, '0')).join(''); // randomUUID tidak ada di http biasa
const settled = (status: number, code = '') => status < 500 && code !== 'IDEMPOTENCY_PENDING';

export async function api<T = unknown>(path: string, body?: unknown, method = body === undefined ? 'GET' : 'POST'): Promise<T> {
	const sent = method === 'POST' ? `${path}\n${JSON.stringify(body)}` : '';
	const key = sent && (unsure.get(sent) ?? newKey());
	if (key) unsure.set(sent, key);
	const go = () =>
		fetch(path, {
			method,
			headers: { ...(body !== undefined && { 'Content-Type': 'application/json' }), ...(key && { 'Idempotency-Key': key }), ...(access && { Authorization: `Bearer ${access}` }) },
			body: body === undefined ? undefined : JSON.stringify(body)
		});
	let r = await go();
	if (r.status === 401 && access && (await refreshToken())) r = await go();
	const code = r.ok ? '' : ((await r.json().catch(() => ({}))).error ?? 'server_error');
	if (settled(r.status, code)) unsure.delete(sent);
	if (!r.ok) throw new ApiError(r.status, code);
	return r.status === 204 || r.status === 202 ? (undefined as T) : r.json();
}
