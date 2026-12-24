import { api, refreshToken, setToken } from '#lib/api.ts';

export type Company = { id: string; name: string; code?: string; npwp: string | null; is_pkp: boolean; fiscal_year_start_month: number; tax_enabled?: boolean; role?: string; organization_id?: string; company_type?: 'single' | 'group'; group_company_name?: string | null; hr_managed?: boolean };

export const co = $state<{ list: Company[]; active: string; ready: boolean }>({ list: [], active: '', ready: false });

export async function loadCompanies() {
	const r = await api<{ companies: Company[]; active: string }>('/api/companies');
	co.list = r.companies;
	co.active = r.active;
	co.ready = true;
}

export async function switchCompany(id: string) {
	setToken((await api<{ access_token: string }>('/api/session/company', { company_id: id })).access_token);
	await loadCompanies();
}

export type SupportNotice = { id: number; email: string; name: string; reason: string; at: string; until: string; active: boolean };

// Token baru dari server jatuh ke perusahaan sendiri begitu keanggotaan sementara berakhir.
export async function leaveSupport() {
	await api('/api/support/leave', {});
	await refreshToken();
	await loadCompanies();
}

export function resetCompanies() {
	co.list = [];
	co.active = '';
	co.ready = false;
}
