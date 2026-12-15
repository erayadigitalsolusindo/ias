import { expect, test } from 'bun:test';
import { leavesCell } from './grid';

test('leavesCell', () => {
	expect(leavesCell(1, 0, 0, 0)).toBe(true); // kosong
	expect(leavesCell(-1, 0, 5, 5)).toBe(true); // semua terpilih
	expect(leavesCell(1, 2, 2, 5)).toBe(false); // di tengah teks: kursor biasa
	expect(leavesCell(1, 5, 5, 5)).toBe(true);
	expect(leavesCell(-1, 5, 5, 5)).toBe(false);
	expect(leavesCell(1, 1, 5, 5)).toBe(false); // sebagian terpilih
});
