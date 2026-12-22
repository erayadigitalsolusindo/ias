// Mata uang tampilan: angka rupiah di Beranda dan laporan dibagi kurs terbaru. Pembukuan, isian, CSV, dan halaman
// transaksi/pajak tetap rupiah. Pilihan disimpan per perangkat, seperti bahasa dan tema.
import { page } from '$app/state';
import { api } from '#lib/api.ts';
import { i18n, t } from '#lib/i18n/index.svelte.ts';
import { setViewRate } from '#lib/money.ts';

export const viewCodes = ['IDR', 'USD', 'EUR', 'SGD', 'JPY', 'MYR', 'CNY', 'GBP', 'AUD', 'SAR'];
const valid = (c: string | null) => (c && viewCodes.includes(c) ? c : 'IDR');

export const view = $state<{ code: string; rate: number; date: string; failed: boolean }>({ code: valid(localStorage.getItem('viewCurrency')), rate: 0, date: '', failed: false });

// Halaman baca saja. Yang berisi isian rupiah (anggaran), valas asli, atau angka pajak tidak ikut.
const eligible = $derived(/^\/(reports\/(?!(fx|budget|tax-recap|withholding)(\/|$)).*)?$/.test(page.url?.pathname ?? ''));
export const viewActive = () => eligible && view.code !== 'IDR' && view.rate > 0;
export const viewFailed = () => eligible && view.code !== 'IDR' && view.failed;
export const viewNote = () => `${t('cur.shown')} ${view.code} · 1 ${view.code} = Rp${view.rate.toLocaleString(i18n.locale, { maximumFractionDigits: 2 })} (${view.date})`;
setViewRate(() => (viewActive() ? view.rate : 0));

export function applyViewCurrency(code: string | null) {
	view.code = valid(code);
	view.rate = 0;
	view.failed = false;
}
export function setViewCurrency(code: string) {
	localStorage.setItem('viewCurrency', code);
	applyViewCurrency(code);
}

export async function loadViewRate() {
	const code = view.code;
	if (code === 'IDR') return;
	try {
		const r = await api<{ rate: string; rate_date: string }>(`/api/fx/rate?currency=${code}`);
		if (code !== view.code) return; // sudah diganti selagi menunggu
		view.rate = Number(r.rate);
		view.date = r.rate_date;
		view.failed = false;
	} catch {
		if (code === view.code && !view.rate) view.failed = true; // kurs yang sudah tampil tetap dipakai
	}
}
