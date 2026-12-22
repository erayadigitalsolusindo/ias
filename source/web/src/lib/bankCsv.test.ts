import { expect, test } from 'bun:test';
import { bankCents, endingBalance, matchStatement, parseStatement, type StatementFormat } from './bankCsv.ts';

const split: StatementFormat = { delimiter: ';', header_rows: 1, date_format: 'dmy', date_col: 0, desc_col: 1, debit_col: 2, credit_col: 3, amount_col: null, balance_col: 4 };

test('bankCents: gaya Indonesia, Inggris, dan penanda debit', () => {
	expect(['1.234.567,89', '1,234,567.89', '1.500', '1.500,5', '(500)', '-2,000.00', '1,000.00 DB', '1,000.00 CR', '', '-'].map(bankCents))
		.toEqual([123456789, 123456789, 150000, 150050, -50000, -200000, -100000, 100000, 0, 0]);
});

test('parseStatement: kutip, baris sampah dilewati, saldo akhir', () => {
	const { rows, skipped } = parseStatement('\uFEFFTgl;Ket;Debet;Kredit;Saldo\r\n03/01/2026;"Setor; ""tunai""";0,00;1.000,00;1.000,00\r\n05/01/26;Biaya admin;15,00;;985,00\r\n;Saldo akhir;;;985,00\r\n\r\n', split, '2026');
	expect(rows).toEqual([{ date: '2026-01-03', desc: 'Setor; "tunai"', amount: 100000, balance: 100000 }, { date: '2026-01-05', desc: 'Biaya admin', amount: -1500, balance: 98500 }]);
	expect(skipped).toBe(1);
	expect(endingBalance(rows)).toBe(98500);
	expect(endingBalance(rows.toReversed())).toBe(98500);
});

test('parseStatement: satu kolom bertanda dan tanggal tanpa tahun', () => {
	const f = { ...split, delimiter: ',', header_rows: 0, debit_col: null, credit_col: null, amount_col: 2, balance_col: null };
	expect(parseStatement('31/01,Transfer,"2,500.00 DB"', f, '2026').rows).toEqual([{ date: '2026-01-31', desc: 'Transfer', amount: -250000, balance: null }]);
});

test('matchStatement: satu baris jurnal dipakai sekali, tanggal terdekat dulu, lebih dari 5 hari tidak cocok', () => {
	const line = (journal_id: string, date: string, debit: string, credit = '0.00') => ({ journal_id, date, debit, credit });
	const row = (date: string, amount: number) => ({ date, desc: '', amount, balance: null });
	const r = matchStatement([row('2026-01-10', 10000), row('2026-01-11', 10000), row('2026-01-12', 10000), row('2026-01-20', -500), row('2026-01-25', 700)],
		[line('a', '2026-01-08', '100.00'), line('b', '2026-01-10', '100.00'), line('c', '2026-01-20', '0.00', '5.00'), line('d', '2026-01-05', '7.00')]);
	expect(r.matched).toEqual(['b', 'a', 'c']);
	expect(r.missing).toEqual([row('2026-01-12', 10000), row('2026-01-25', 700)]);
});
