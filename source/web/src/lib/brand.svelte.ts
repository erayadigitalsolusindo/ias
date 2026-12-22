import { api } from '#lib/api.ts';
import { t } from '#lib/i18n/index.svelte.ts';

// Whitelabel: merek instalasi ini. Isian kosong = tampilan bawaan. Disimpan di peramban supaya langsung tampil saat dimuat;
// jendela (iframe) hanya membaca simpanan itu, dan ikut berganti lewat event storage (+layout.svelte).
export type Brand = { name: string; color: string; headline: string; tagline: string; logo: string; favicon: string };
export const brand = $state<Brand>({ name: '', color: '', headline: '', tagline: '', logo: '', favicon: '' });

export const appName = () => brand.name || t('app.name');

function apply(b: Partial<Brand>) {
	Object.assign(brand, b);
	document.documentElement.toggleAttribute('data-brand', !!brand.color); // skala warnanya di app.css
	document.documentElement.style.setProperty('--brand', brand.color);
}

/** true bila peramban ini sudah pernah menyimpan merek. */
export function applyCachedBrand() {
	try {
		const b = JSON.parse(localStorage.getItem('brand') ?? 'null');
		if (b) apply(b);
		return !!b;
	} catch { return false; }
}

export function setBrand(b: Brand) {
	apply(b);
	localStorage.setItem('brand', JSON.stringify(b));
}

export const loadBrand = () => api<Brand>('/api/brand').then(setBrand, () => {}); // gagal: pakai simpanan atau bawaan

/** Gambar apa pun (termasuk SVG) digambar ulang jadi PNG base64 di dalam kotak w×h; square = kanvas selalu penuh w×h. */
export async function toPng(file: File, w: number, h: number, square = false): Promise<string> {
	const url = URL.createObjectURL(file);
	try {
		const img = new Image();
		img.src = url;
		await img.decode();
		const k = Math.min(1, w / img.naturalWidth, h / img.naturalHeight), iw = Math.max(1, Math.round(img.naturalWidth * k)), ih = Math.max(1, Math.round(img.naturalHeight * k));
		const c = document.createElement('canvas');
		c.width = square ? w : iw; c.height = square ? h : ih;
		const g = c.getContext('2d')!;
		g.imageSmoothingQuality = 'high';
		g.drawImage(img, (c.width - iw) / 2, (c.height - ih) / 2, iw, ih);
		return c.toDataURL('image/png').split(',')[1];
	} finally { URL.revokeObjectURL(url); }
}
