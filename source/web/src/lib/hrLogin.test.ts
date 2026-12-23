import { expect, test } from 'bun:test';
import { autoHr } from './hrLogin.ts';

const at = { loggedOut: false, framed: false, invited: false };
test('halaman login diteruskan ke HR kecuali ada alasan tetap di IAS', () => {
	expect(autoHr(new URLSearchParams(''), at)).toBe(true);
	for (const q of ['error=access_denied', 'error=', 'lokal=1', 'lokal']) expect(autoHr(new URLSearchParams(q), at)).toBe(false);
	for (const k of ['loggedOut', 'framed', 'invited']) expect(autoHr(new URLSearchParams(''), { ...at, [k]: true })).toBe(false);
});
