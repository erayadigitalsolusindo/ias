import { expect, test } from 'bun:test';
import { grouped, lastYear, pair, prevPeriod, sum, type Acc } from './statement.ts';

const acc = (code: string, amount: string, group = '1100'): Acc => ({ account_id: code, code, name: `Akun ${code}`, group_code: group, group_name: group && `Grup ${group}`, amount });

test('pembanding digabung per akun, urut kode, nol di keduanya dilewati', () => {
	const p = pair([acc('1102', '5.00'), acc('1101', '10.50'), acc('1109', '0.00')], [acc('1103', '2.00'), acc('1101', '-1.00')]);
	expect(p.map((x) => [x.code, x.amt, x.prev])).toEqual([['1101', 1050, -100], ['1102', 500, 0], ['1103', 0, 200]]);
	expect(sum(p)).toEqual({ amt: 1550, prev: 100 });
});

test('kelompok: rinci punya jumlah bila lebih dari satu akun, ringkas hanya jumlah, tanpa kelompok tampil langsung', () => {
	const p = pair([acc('1101', '1.00'), acc('1102', '2.00'), acc('1201', '4.00', '1200'), acc('3101', '8.00', '')], undefined);
	expect(grouped(p, false, 'Jumlah').map((l) => l.kind)).toEqual(['group', 'row', 'row', 'groupTotal', 'group', 'row', 'row']);
	expect(grouped(p.slice(0, 2), false, 'Jumlah').map((l) => l.kind)).toEqual(['group', 'row', 'row']); // satu kelompok saja: cukup jumlah bagiannya
	expect(grouped(p, true, 'Jumlah').map((l) => [l.label, l.amt])).toEqual([['Grup 1100', 300], ['Grup 1200', 400], ['Akun 3101', 800]]);
});

test('periode pembanding', () => {
	expect(lastYear('2026-02-15')).toBe('2025-02-15');
	expect(lastYear('2024-02-29')).toBe('2023-02-28');
	expect(lastYear('2025-02-28')).toBe('2024-02-29');
	expect(prevPeriod('2026-01-01', '2026-03-31')).toEqual({ from: '2025-10-01', to: '2025-12-31' });
	expect(prevPeriod('2026-03-01', '2026-03-31')).toEqual({ from: '2026-02-01', to: '2026-02-28' });
	expect(prevPeriod('2026-03-11', '2026-03-20')).toEqual({ from: '2026-03-01', to: '2026-03-10' });
});
