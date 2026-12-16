import { describe, expect, test } from 'bun:test';
import { fmtCents, fmtMoney, fmtWhole, toCents } from './money.ts';

describe('toCents', () => {
	test('reads decimal strings', () => {
		expect(toCents('0.00')).toBe(0);
		expect(toCents('1234.56')).toBe(123456);
		expect(toCents('7')).toBe(700);
		expect(toCents('0.5')).toBe(50);
		expect(toCents('')).toBe(0);
	});

	test('reads negative decimal strings', () => {
		expect(toCents('-1500000.00')).toBe(-150000000);
		expect(toCents('-0.01')).toBe(-1);
		expect(toCents('-1.2')).toBe(-120);
	});

	test('rejects bad input', () => {
		expect(toCents('abc')).toBeNaN();
		expect(toCents('1.234')).toBeNaN();
		expect(toCents('-1.234')).toBeNaN();
		expect(toCents('--1')).toBeNaN();
	});
});

describe('formatting', () => {
	test('negative amounts use parentheses', () => {
		expect(fmtMoney('-1500000.00', 'id-ID')).toBe('(1.500.000,00)');
		expect(fmtMoney('-1500000.00', 'en-US')).toBe('(1,500,000.00)');
		expect(fmtMoney('1500000.00', 'id-ID')).toBe('1.500.000,00');
		expect(fmtMoney('0.00', 'id-ID')).toBe('0,00');
		expect(fmtMoney('-0.05', 'id-ID')).toBe('(0,05)');
	});

	test('NaN is visible, not silent zero', () => {
		expect(fmtCents(NaN)).toBe('NaN');
	});
});

test('rupiah penuh: bulat, negatif dalam kurung', () => {
	expect(fmtWhole('1234567.50')).toBe('1.234.568');
	expect(fmtWhole('-2000.00')).toBe('(2.000)');
});
