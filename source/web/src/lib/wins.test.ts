import { expect, test } from 'bun:test';
import { restoreWins } from './wins.ts';

const items = [{ href: '/journals', label: 'nav.journals' as const, icon: 'new' }];
const win = { id: 7, href: '/journals', src: '/journals/abc', label: 'nav.bank', icon: 'old', min: true, max: false, pin: false, x: 0.1, y: 0.2, z: 3 };

test('jendela dipulihkan dengan halaman terakhir dan judul terkini', () => {
	const s = restoreWins(JSON.stringify({ cid: 'c1', activeId: 7, mode: 'two', wins: [win, { ...win, id: 8, href: '/hilang' }] }), items);
	expect(s).toEqual({ cid: 'c1', activeId: 7, mode: 'two', wins: [{ ...win, label: 'nav.journals', icon: 'new' }] } as any);
});
test('simpanan kosong atau rusak diabaikan', () => {
	for (const raw of [null, '', '{', '{}', '[]']) expect(restoreWins(raw, items)).toBeNull();
});
