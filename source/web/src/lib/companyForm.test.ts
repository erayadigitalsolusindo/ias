import { expect, test } from 'bun:test';
import { fiscalYear, initials, npwpOk } from './companyForm.ts';

test('initials sama dengan backend', () => {
	for (const [name, code] of Object.entries({ 'PT Nusantara Niaga Sejahtera': 'NNS', 'CV. Maju-Jaya': 'MJ', PT: 'P', 'toko 99': 'T9', 'PTerang Abadi': 'PA', '': '' })) expect(initials(name)).toBe(code);
});

test('NPWP kosong, 15, atau 16 digit', () => {
	expect(['', '01.234.567.8-901.000', '1234567890123456', '123'].map(npwpOk)).toEqual([true, true, true, false]);
});

test('tahun buku memuat hari ini', () => {
	const f = (m: number) => fiscalYear(m, new Date(2026, 5, 15)).map((d) => `${d.getFullYear()}-${d.getMonth() + 1}`);
	expect(f(1)).toEqual(['2026-1', '2026-12']);
	expect(f(6)).toEqual(['2026-6', '2027-5']);
	expect(f(7)).toEqual(['2025-7', '2026-6']);
});
