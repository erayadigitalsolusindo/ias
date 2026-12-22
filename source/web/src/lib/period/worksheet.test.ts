import { expect, test } from 'bun:test';
import { worksheet } from './worksheet.ts';

const tb = [
	{ account_id: 'kas', code: '1101', name: 'Kas', opening: '100.00', debit: '50.00', credit: '180.00', adj_debit: '0.00', adj_credit: '0.00' },
	{ account_id: 'beban', code: '5201', name: 'Beban', opening: '0.00', debit: '30.00', credit: '0.00', adj_debit: '10.00', adj_credit: '0.00' }
];

test('neraca lajur: mutasi tanpa penyesuaian, saldo pindah sisi saat minus', () => {
	const s = worksheet(tb, [], {});
	expect(s.rows[0].cols).toEqual([10000, 0, 5000, 18000, 0, 3000, 0, 0, 0, 3000]);
	expect(s.rows[1].cols).toEqual([0, 0, 2000, 0, 2000, 0, 1000, 0, 3000, 0]);
	expect(s.ok).toBe(false); // belum ada isian
});

test('isian penyesuaian: akun tambahan urut kode, seimbang baru boleh diposting', () => {
	const akum = { id: 'akum', code: '1509', name: 'Akumulasi' };
	const s = worksheet(tb, [akum], { beban: { d: '5.00', c: '' }, akum: { d: '', c: '5.00' } });
	expect(s.rows.map((r) => r.id)).toEqual(['kas', 'akum', 'beban']);
	expect(s.rows[1].cols.slice(6)).toEqual([0, 500, 0, 500]);
	expect(s.rows[2].cols.slice(6)).toEqual([1500, 0, 3500, 0]);
	expect([s.ok, s.lines.length]).toEqual([true, 2]);
	expect(worksheet(tb, [akum], { beban: { d: '5.00', c: '' }, akum: { d: '', c: '4.00' } }).diff).toBe(100);
	expect(worksheet(tb, [], { beban: { d: '1.234', c: '' } }).bad).toBe(true);
});
