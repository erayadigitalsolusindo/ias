import { expect, test } from 'bun:test';
import { mmss, secondsLeft } from './idle';

test('hitung mundur sesi', () => {
	const full = 30 * 60, ms = full * 1000, t0 = 1_000_000;
	expect(secondsLeft(0, t0, full)).toBe(full); // belum ada catatan
	expect(secondsLeft(t0, t0, full)).toBe(full);
	expect(secondsLeft(t0, t0 + ms - 1, full)).toBe(1); // belum habis = belum nol
	expect(secondsLeft(t0, t0 + ms, full)).toBe(0);
	expect(secondsLeft(t0, t0 + 10 * ms, full)).toBe(0); // laptop bangun dari tidur
	expect(secondsLeft(t0 + 5000, t0, full)).toBe(full); // jam komputer mundur
	expect([mmss(900), mmss(61), mmss(0), mmss(28800)]).toEqual(['15:00', '01:01', '00:00', '480:00']);
});
