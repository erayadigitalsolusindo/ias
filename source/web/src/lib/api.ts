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

export async function api<T = unknown>(path: string, body?: unknown, method = body === undefined ? 'GET' : 'POST'): Promise<T> {
	const go = () =>
		fetch(path, {
			method,
			headers: { ...(body !== undefined && { 'Content-Type': 'application/json' }), ...(access && { Authorization: `Bearer ${access}` }) },
			body: body === undefined ? undefined : JSON.stringify(body)
		});
	let r = await go();
	if (r.status === 401 && access && (await refreshToken())) r = await go();
	if (!r.ok) throw new ApiError(r.status, (await r.json().catch(() => ({}))).error ?? 'server_error');
	return r.status === 204 || r.status === 202 ? (undefined as T) : r.json();
}
