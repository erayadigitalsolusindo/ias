import { id } from './id';
import { en } from './en';

export type Key = keyof typeof id;
export type Locale = 'id' | 'en';

const dicts: Record<Locale, Record<Key, string>> = { id, en };
const stored = typeof localStorage !== 'undefined' ? localStorage.getItem('locale') : null;

export const i18n = $state<{ locale: Locale }>({ locale: stored === 'en' ? 'en' : 'id' });

export function setLocale(l: Locale) {
	i18n.locale = l;
	localStorage.setItem('locale', l);
	document.documentElement.lang = l;
}

export const t = (key: Key): string => dicts[i18n.locale][key];

// Kunci dinamis (kode error dari server); jatuh ke kunci mentah bila tak dikenal.
export const te = (key: string): string => dicts[i18n.locale][key as Key] ?? key;
