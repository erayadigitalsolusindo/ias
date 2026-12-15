import { api, setToken } from '#lib/api.ts';

export type Company = { id: string; name: string; code?: string; npwp: string | null; is_pkp: boolean; fiscal_year_start_month: number; tax_enabled?: boolean; role?: string; organization_id?: string; company_type?: 'single' | 'group'; group_company_name?: string | null };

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

export function resetCompanies() {
	co.list = [];
	co.active = '';
	co.ready = false;
}
