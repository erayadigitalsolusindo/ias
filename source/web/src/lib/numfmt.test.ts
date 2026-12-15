import { expect, test } from 'bun:test';
import { fmtInput, parseInput } from './numfmt.ts';

test('fmtInput: ribuan titik, desimal koma', () => {
	expect(fmtInput('1234567.5')).toBe('1.234.567,5');
	expect(fmtInput('-1000')).toBe('-1.000');
	expect(fmtInput('12.')).toBe('12,');
	expect(fmtInput('')).toBe('');
});
test('parseInput: kebalikan fmtInput', () => {
	expect(parseInput('1.234.567,50')).toBe('1234567.50');
	expect(parseInput('-1.000')).toBe('-1000');
	expect(parseInput('12,')).toBe('12.');
	expect(parseInput('abc')).toBe('');
});
