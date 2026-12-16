/** Kode bawaan dari nama; sama dengan initials() di backend company/service.go. */
export function initials(name: string): string {
	let words = name.split(/[^\p{L}\p{Nd}]+/u).filter(Boolean);
	if (words.length > 1 && /^(PT|CV|UD|PD|Fa)$/i.test(words[0])) words = words.slice(1);
	return words.slice(0, 10).map((w) => [...w][0].toUpperCase()).join('');
}

export const npwpOk = (s: string) => [0, 15, 16].includes(s.replace(/\D/g, '').length);

/** Tahun buku yang memuat `now`: bulan pertama dan terakhirnya (sama dengan period.FiscalYearOf di backend). */
export function fiscalYear(month: number, now: Date): [Date, Date] {
	const y = now.getMonth() + 1 >= month ? now.getFullYear() : now.getFullYear() - 1;
	return [new Date(y, month - 1, 1), new Date(y, month + 10, 1)];
}
