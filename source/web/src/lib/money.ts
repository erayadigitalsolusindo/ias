// Uang di klien: string desimal dari/ke server; hitung dalam sen agar tanpa galat pembulatan.
// Saldo bertanda: debit positif, kredit negatif (mis. "-1500000.00").
export function toCents(s: string): number {
	const v = s.trim().replace(/,/g, '');
	if (v === '') return 0;
	if (!/^-?\d+(\.\d{1,2})?$/.test(v)) return NaN;
	const neg = v.startsWith('-');
	const [w, f = ''] = (neg ? v.slice(1) : v).split('.');
	const c = Number(w) * 100 + Number((f + '00').slice(0, 2));
	return neg ? -c : c;
}

// Kurs mata uang tampilan (Rp per 1 unit; 0 = rupiah), dipasang viewCurrency.svelte.ts.
let viewRate = () => 0;
export const setViewRate = (fn: () => number) => { viewRate = fn; };
/** Sen rupiah -> sen mata uang tampilan. Hanya untuk ditampilkan. */
export const toView = (c: number) => { const r = viewRate(); return r ? Math.round(c / r) : c; };

// Gaya akuntansi: angka negatif ditulis dalam kurung, mis. (1.500.000,00).
export const fmtCents = (c: number, locale = 'id-ID') => {
	if (Number.isNaN(c)) return 'NaN';
	c = toView(c);
	const s = (Math.abs(c) / 100).toLocaleString(locale, { minimumFractionDigits: 2, maximumFractionDigits: 2 });
	return c < 0 ? `(${s})` : s;
};
export const fmtMoney = (s: string, locale = 'id-ID') => fmtCents(toCents(s), locale);
// Dibulatkan ke rupiah penuh, untuk tabel berkolom banyak. Mata uang tampilan lain tetap dengan sen.
export const fmtWhole = (s: string) => viewRate() ? fmtMoney(s) : fmtCents(Math.round(toCents(s) / 100) * 100).replace(',00', '');
