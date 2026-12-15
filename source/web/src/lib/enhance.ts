// Peningkatan UI global tanpa menyentuh tiap halaman:
//  1) tombol/tautan-tombol yang belum punya ikon diberi ikon sesuai kata aksinya;
//  2) tabel data diberi bilah filter (cari + satu pilihan per kolom berisi sedikit nilai).
// Tabel dengan isian (input/select) atau atribut data-nofilter dilewati.
import { t } from '#lib/i18n/index.svelte.ts';
import { formatNumberInputs, startNumfmt } from '#lib/numfmt.ts';

const ICONS: [RegExp, string][] = [
	[/^(tambah|add|new|baru|buat|create)\b|^\+/i, 'plus'],
	[/^(ubah|edit|ganti|rename)\b/i, 'pencil'],
	[/^(hapus|delete|remove|buang)\b/i, 'trash-2'],
	[/^(simpan|save)\b/i, 'save'],
	[/^(batalkan|void|reverse|balik)/i, 'undo-2'],
	[/^(batal|cancel|tutup|close)\b/i, 'x'],
	[/^(ekspor|export|unduh|download)\b/i, 'download'],
	[/^(impor|import|unggah|upload)\b/i, 'upload'],
	[/^(cetak|print)\b/i, 'printer'],
	[/^(kirim|send)\b/i, 'send'],
	[/^(posting|post|setuju|approve|konfirmasi|confirm|bayar|pay|terima|receive|selesai|done)\b/i, 'check'],
	[/^(tampilkan|muat|refresh|segarkan|terapkan|apply|hitung|calculate|jalankan|run|proses|process|generate)\b/i, 'refresh-cw'],
	[/^(lihat|view|detail|buka|open)\b/i, 'eye'],
	[/^(salin|copy|duplikat|duplicate)\b/i, 'copy'],
	[/^(cari|search)\b/i, 'search'],
	[/^(kembali|back)\b/i, 'chevron-left'],
];
const SKIP = '[class*="icon-"], svg, img, .ic, [data-noicon]';

function iconize() {
	for (const b of document.querySelectorAll<HTMLElement>('button, a[class*="rounded"][class*="px-"]')) {
		if (b.querySelector(SKIP) || b.closest('[popover], thead')) continue;
		const text = (b.textContent ?? '').trim();
		if (!text || text.length > 32) continue;
		const hit = ICONS.find(([re]) => re.test(text));
		if (!hit) continue;
		const i = document.createElement('i');
		i.className = `icon-${hit[1]} mr-1.5 align-[-1px]`;
		i.setAttribute('aria-hidden', 'true');
		b.prepend(i);
		if (getComputedStyle(b).display === 'inline') b.style.display = 'inline-flex', b.style.alignItems = 'center';
	}
}

type Bar = HTMLElement & { _t?: HTMLTableElement };
const cellText = (c: Element) => (c.textContent ?? '').replace(/\s+/g, ' ').trim();
const numeric = /^[\d.,\-\s()%+/:Rp]*$/;

function filterable(tb: HTMLTableElement) {
	if (tb.hasAttribute('data-nofilter') || tb.closest('[popover], [data-nofilter]') || tb.querySelector('table')) return null;
	const body = tb.tBodies[0];
	if (!body || body.rows.length < 6 || body.querySelector('input, select, textarea')) return null;
	return body;
}

function bar(tb: HTMLTableElement): Bar {
	let el = tb.previousElementSibling as Bar | null;
	if (el?._t === tb) return el;
	el = document.createElement('div') as Bar;
	el._t = tb;
	el.className = 'tf';
	el.innerHTML = '<div class="tf-s"><i class="icon-search"></i><input type="search" /></div><span class="tf-sel"></span><button type="button" class="tf-x" data-noicon></button><span class="tf-n"></span>';
	const input = el.querySelector('input')!;
	input.addEventListener('input', () => apply(tb));
	el.querySelector('.tf-x')!.addEventListener('click', () => { input.value = ''; el!.querySelectorAll('select').forEach((s) => (s.value = '')); apply(tb); });
	tb.before(el);
	return el;
}

function apply(tb: HTMLTableElement) {
	const body = tb.tBodies[0], el = tb.previousElementSibling as Bar;
	const words = el.querySelector('input')!.value.toLowerCase().split(/\s+/).filter(Boolean);
	const sels = [...el.querySelectorAll('select')].map((s) => [Number(s.dataset.col), s.value] as const).filter(([, v]) => v);
	let shown = 0;
	for (const r of body.rows) {
		const txt = r.textContent!.toLowerCase();
		const ok = words.every((w) => txt.includes(w)) && sels.every(([c, v]) => r.cells[c] && cellText(r.cells[c]) === v);
		const d = ok ? '' : 'none';
		if (r.style.display !== d) r.style.display = d;
		if (ok) shown++;
	}
	const n = `${shown} ${t('tf.of')} ${body.rows.length} ${t('tf.rows')}`;
	const span = el.querySelector<HTMLElement>('.tf-n')!;
	if (span.textContent !== n) span.textContent = n;
}

function filters() {
	const live = new Set<Element>();
	for (const tb of document.querySelectorAll<HTMLTableElement>('main table')) {
		const body = filterable(tb);
		if (!body) continue;
		const el = bar(tb);
		live.add(el);
		const head = tb.tHead?.rows[tb.tHead.rows.length - 1];
		const input = el.querySelector('input')!;
		if (input.placeholder !== t('tf.search')) input.placeholder = t('tf.search');
		const x = el.querySelector<HTMLElement>('.tf-x')!;
		if (x.textContent !== t('tf.reset')) x.textContent = t('tf.reset');
		// satu <select> per kolom yang isinya 2–8 nilai pendek non-angka
		const box = el.querySelector('.tf-sel')!;
		const want: { col: number; label: string; vals: string[] }[] = [];
		if (head && head.cells.length === body.rows[0]?.cells.length) {
			for (let c = 0; c < head.cells.length; c++) {
				const label = cellText(head.cells[c]);
				if (!label) continue;
				const vals = new Set<string>();
				for (const r of body.rows) { const v = r.cells[c] ? cellText(r.cells[c]) : ''; if (v) vals.add(v); if (vals.size > 8) break; }
				const arr = [...vals];
				if (arr.length >= 2 && arr.length <= 8 && arr.every((v) => v.length <= 28 && !numeric.test(v))) want.push({ col: c, label, vals: arr.sort() });
			}
		}
		const sig = want.map((w) => `${w.col}:${w.vals.join('|')}`).join(';') + t('tf.all');
		if (box.getAttribute('data-sig') !== sig) {
			const prev = new Map([...box.querySelectorAll('select')].map((s) => [s.dataset.col, s.value]));
			box.replaceChildren(...want.map((w) => {
				const s = document.createElement('select');
				s.dataset.col = String(w.col);
				s.title = w.label;
				s.append(new Option(`${w.label}: ${t('tf.all')}`, ''), ...w.vals.map((v) => new Option(v, v)));
				s.value = w.vals.includes(prev.get(String(w.col)) ?? '') ? prev.get(String(w.col))! : '';
				s.addEventListener('change', () => apply(tb));
				return s;
			}));
			box.setAttribute('data-sig', sig);
		}
		apply(tb);
	}
	for (const el of document.querySelectorAll<Bar>('.tf')) if (!live.has(el)) el.remove();
}

export function startEnhance() {
	let raf = 0;
	const run = () => { cancelAnimationFrame(raf); raf = requestAnimationFrame(() => { iconize(); filters(); formatNumberInputs(); }); };
	const stopNum = startNumfmt();
	const mo = new MutationObserver((muts) => {
		// abaikan perubahan yang berasal dari bilah filter sendiri
		if (muts.every((m) => (m.target as Element).closest?.('.tf'))) return;
		run();
	});
	mo.observe(document.body, { childList: true, subtree: true, characterData: true });
	run();
	return () => { mo.disconnect(); stopNum(); cancelAnimationFrame(raf); };
}
