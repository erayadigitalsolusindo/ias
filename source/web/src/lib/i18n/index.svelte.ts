import { id } from './id';
import { en } from './en';
import { ja } from './ja';
import { ko } from './ko';
import { zh } from './zh';

export type Key = keyof typeof id;
export const locales = ['id', 'en', 'ja', 'ko', 'zh'] as const;
export type Locale = (typeof locales)[number];
export const localeNames: Record<Locale, string> = { id: 'Indonesia', en: 'English', ja: '日本語', ko: '한국어', zh: '中文' };

// Kelima bahasa wajib lengkap: kunci yang kurang gagal di svelte-check dan i18n.test.ts.
const dicts: Record<Locale, Record<Key, string>> = { id, en, ja, ko, zh };
const stored = typeof localStorage !== 'undefined' ? localStorage.getItem('locale') : null;

export const i18n = $state<{ locale: Locale }>({ locale: (locales as readonly string[]).includes(stored ?? '') ? (stored as Locale) : 'id' });

export function setLocale(l: Locale) {
	i18n.locale = l;
	localStorage.setItem('locale', l);
	document.documentElement.lang = l;
}

export const t = (key: Key): string => dicts[i18n.locale][key];

// Kunci dinamis (kode error dari server); jatuh ke kunci mentah bila tak dikenal.
export const te = (key: string): string => dicts[i18n.locale][key as Key] || key;
