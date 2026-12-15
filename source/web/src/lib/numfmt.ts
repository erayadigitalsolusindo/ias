// Isian angka (input[inputmode=decimal]) tampil berformat ribuan Indonesia (1.234.567,50), tetapi nilai yang dibaca
// halaman (bind:value, FormData) tetap string desimal bertitik ("1234567.50"). Properti `value` elemen ditimpa:
// getter mengembalikan nilai mentah, setter menampilkan versi berformat.
const native = (globalThis.HTMLInputElement ? Object.getOwnPropertyDescriptor(HTMLInputElement.prototype, 'value') : undefined)!; // tanpa DOM (uji unit) hanya fmtInput/parseInput yang dipakai
/** Teks yang benar-benar tampil (berformat), untuk dibandingkan dengan posisi kursor. */
export const shownText = (el: HTMLInputElement): string => native.get!.call(el);
type Num = HTMLInputElement & { _raw?: string };
const SEL = 'input[inputmode="decimal"]';

export function fmtInput(raw: string): string {
	const m = /^(-?)(\d*)(?:\.(\d*))?$/.exec(raw);
	if (!m) return raw;
	const [, neg, int, frac] = m;
	return neg + int.replace(/\B(?=(\d{3})+(?!\d))/g, '.') + (frac === undefined ? '' : ',' + frac);
}

/** Teks ketikan -> nilai mentah. Titik = pemisah ribuan, koma = desimal; titik yang baru diketik tanpa koma dianggap desimal. */
export function parseInput(text: string): string {
	const neg = text.trim().startsWith('-');
	const s = text.replace(/[^\d,]/g, '');
	const i = s.indexOf(',');
	return (neg ? '-' : '') + (i < 0 ? s : s.slice(0, i) + '.' + s.slice(i + 1).replace(/,/g, ''));
}

function patch(el: Num) {
	if (el._raw !== undefined) return;
	el._raw = native.get!.call(el);
	Object.defineProperty(el, 'value', {
		configurable: true,
		get() { return (this as Num)._raw; },
		set(v) { const raw = ((this as Num)._raw = String(v ?? '')); native.set!.call(this, fmtInput(raw)); }
	});
	native.set!.call(el, fmtInput(el._raw ?? ''));
}

function onInput(e: Event) {
	const el = e.target as Num;
	if (!(el instanceof HTMLInputElement) || !el.matches(SEL)) return;
	patch(el);
	let text = native.get!.call(el) as string, caret = el.selectionStart ?? text.length;
	if ((e as InputEvent).data === '.' && !text.includes(',')) text = text.slice(0, caret - 1) + ',' + text.slice(caret);
	const left = text.slice(0, caret).replace(/[^\d,]/g, '').length;
	el._raw = parseInput(text);
	const shown = fmtInput(el._raw);
	native.set!.call(el, shown);
	let n = 0, pos = 0;
	while (pos < shown.length && n < left) if (/[\d,]/.test(shown[pos++])) n++;
	el.setSelectionRange(pos, pos);
}

// Saat fokus hilang: nilai berisi dilengkapi ,00 (hanya tampilan; nilai mentah tidak diubah).
function onBlur(e: Event) {
	const el = e.target as Num;
	if (!(el instanceof HTMLInputElement) || !el.matches(SEL) || el._raw === undefined || !/^-?\d+(\.\d*)?$/.test(el._raw)) return;
	const [i, f = ''] = el._raw.split('.');
	native.set!.call(el, fmtInput(`${i}.${f.padEnd(2, '0')}`));
}

/** Pasang pemformat pada semua isian angka yang ada; panggil lagi setiap DOM berubah. */
export function formatNumberInputs() {
	for (const el of document.querySelectorAll<Num>(SEL)) patch(el);
}

export function startNumfmt() {
	document.addEventListener('input', onInput, true);
	document.addEventListener('focusout', onBlur, true);
	return () => { document.removeEventListener('input', onInput, true); document.removeEventListener('focusout', onBlur, true); };
}
