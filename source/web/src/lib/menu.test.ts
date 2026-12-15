import { expect, test } from 'bun:test';
import { readFileSync } from 'node:fs';
import { id } from './i18n/id';
import { menu } from './menu';

const css = readFileSync(`${import.meta.dir}/../../static/template/dreams.css`, 'utf8');

test('tiap menu punya keterangan, ikon yang ada, dan alamat unik', () => {
	const items = menu.flatMap((g) => g.items);
	for (const x of [...menu, ...items]) {
		expect(id).toHaveProperty([`d.${x.label}`]);
		expect(css).toContain(`.icon-${x.icon}:before`);
	}
	expect(new Set(items.map((i) => i.href)).size).toBe(items.length);
});
