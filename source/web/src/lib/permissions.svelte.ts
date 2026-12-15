import { api } from '#lib/api.ts';

// Izin efektif pengguna di perusahaan aktif (hanya untuk menyembunyikan UI; server tetap memeriksa).
export const perms = $state<{ role: string; has: Record<string, true>; ready: boolean; operator: boolean }>({ role: '', has: {}, ready: false, operator: false });

export const can = (module: string, action = 'view') => !!perms.has[`${module}:${action}`];

export async function loadPerms() {
	const r = await api<{ role: string; operator: boolean; permissions: { module: string; action: string }[] }>('/api/me/permissions');
	perms.role = r.role;
	perms.has = Object.fromEntries(r.permissions.map((p) => [`${p.module}:${p.action}`, true as const]));
	perms.operator = r.operator;
	perms.ready = true;
}

export function resetPerms() {
	perms.role = '';
	perms.has = {};
	perms.ready = false;
	perms.operator = false;
}
