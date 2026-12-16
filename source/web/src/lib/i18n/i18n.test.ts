import { expect, test } from 'bun:test';
import { Glob } from 'bun';
import { parse } from 'svelte/compiler';
import { en } from './en';
import { id } from './id';
import { ja } from './ja';
import { ko } from './ko';
import { zh } from './zh';

const src = `${import.meta.dir}/../../`;
const keys = Object.keys(id);

test('kelima bahasa punya kunci yang sama dan tidak ada yang kosong', () => {
	for (const [lang, d] of Object.entries({ id, en, ja, ko, zh } as Record<string, Record<string, string>>)) {
		expect({ lang, missing: keys.filter((k) => !d[k]?.trim()), extra: Object.keys(d).filter((k) => !keys.includes(k)) }).toEqual({ lang, missing: [], extra: [] });
	}
});

// Singkatan resmi, istilah teknis, dan contoh isian yang sama di semua bahasa.
const SAME = /\b(?:CSV|IDR|NPWP|NIK|NSFP|NTPN|PTKP|TER|DPP|PPN|PKP|PPh(?: final)?|FIFO|WIB|HTTPS?|https|IP|OK|USD|REST|API|JSON|NET|Node|Tab|Ctrl|Del|Enter|Esc|Rupiah|Intelligent|Accounting System|ias|audit(?:\.log)?|error|accepted|rejected|system|live|tidak aktif|BP|PPH23_JASA|x+)\b/g;
const word = (s: string) => /\p{L}{2,}/u.test(s.replace(/0100x+/, '').replace(SAME, ''));
const ATTR = ['title', 'placeholder', 'aria-label', 'alt', 'label'];

test('tidak ada teks UI yang ditulis langsung di halaman (pakai kamus)', async () => {
	const bad: string[] = [];
	for (const file of new Glob('**/*.svelte').scanSync(src)) {
		const code = await Bun.file(src + file).text();
		const at = (n: { start: number }) => `${file}:${code.slice(0, n.start).split('\n').length}`;
		// expr = di dalam ekspresi yang hasilnya dibaca pengguna ({…}, atribut, judul kolom CSV)
		const walk = (n: any, where: '' | 'skip' | 'expr') => {
			if (!n || typeof n !== 'object') return;
			if (Array.isArray(n)) return n.forEach((x) => walk(x, where));
			if (n.type === 'Text' && where !== 'skip' && word(n.data)) bad.push(`${at(n)} ${n.data.trim()}`);
			if (n.type === 'Literal' && typeof n.value === 'string' && where === 'expr' && word(n.value)) bad.push(`${at(n)} ${n.value}`);
			if (n.type === 'Attribute') where = ATTR.includes(n.name) ? 'expr' : 'skip';
			if (n.type === 'ExpressionTag' && where === '') where = 'expr';
			if (n.type === 'BinaryExpression' && where === 'expr') return; // status === 'posted'
			if (n.type === 'CallExpression') {
				if (n.callee.name === 'downloadCsv' && !/^.{0,3}(1721-A1|activity)-/.test(code.slice(n.arguments[0].start, n.arguments[0].end))) walk(n.arguments[1], 'expr'); // 1721-A1 dan log: nama kolom teknis
				else if (where === 'expr') return; // t('kunci')
			}
			for (const [k, v] of Object.entries(n)) if (k !== 'metadata' && v && typeof v === 'object') walk(v, where);
		};
		const ast = parse(code, { modern: true });
		walk(ast.instance, '');
		walk(ast.fragment, '');
	}
	expect(bad).toEqual([]);
});
