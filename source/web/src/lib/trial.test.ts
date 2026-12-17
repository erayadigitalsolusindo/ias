import { expect, test } from 'bun:test';
import { addSix, byClass, type TrialRow } from './trial.ts';

const row = (code: string, cls: string, opening: string, debit: string, credit: string, closing: string): TrialRow => ({ account_id: code, code, name: code, class: cls, opening, debit, credit, closing });

test('saldo bertanda dipisah ke sisi debit/kredit dan tiap pasang kolom seimbang', () => {
	const g = byClass([
		row('1101', 'asset', '100.00', '50.00', '170.00', '-20.00'), // kas menjadi minus: pindah ke sisi kredit
		row('3101', 'equity', '-100.00', '0.00', '0.00', '-100.00'),
		row('5101', 'expense', '0.00', '170.00', '50.00', '120.00')
	]);
	expect(g.map((x) => x.cls)).toEqual(['asset', 'equity', 'expense']);
	expect(g[0].sum).toEqual([10000, 0, 5000, 17000, 0, 2000]);
	expect(addSix(g.map((x) => x.sum))).toEqual([10000, 10000, 22000, 22000, 12000, 12000]);
});
