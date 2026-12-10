// UI language. Messages live in one dictionary per language: en.ts is the
// source, every other one has the same keys (svelte-check fails
// otherwise). Templates read them through `m`, e.g. {m.nav.now}.
//
// Adding a language: copy en.ts, translate it, add it to `dictionaries`
// and `locales`.
import { en, type Messages } from './en';
import { de } from './de';

export type Locale = 'en' | 'de';

export const locales: { code: Locale; label: string }[] = [
	{ code: 'en', label: 'English' },
	{ code: 'de', label: 'Deutsch' }
];

const dictionaries: Record<Locale, Messages> = { en, de };
const storageKey = 'sendeplan.locale';

function isLocale(v: unknown): v is Locale {
	return typeof v === 'string' && v in dictionaries;
}

// The saved choice, else the browser's language, else English.
function detect(): Locale {
	try {
		const saved = localStorage.getItem(storageKey);
		if (isLocale(saved)) return saved;
	} catch {
		// storage blocked
	}
	for (const tag of globalThis.navigator?.languages ?? []) {
		const code = tag.slice(0, 2).toLowerCase();
		if (isLocale(code)) return code;
	}
	return 'en';
}

export const i18n = $state<{ locale: Locale }>({ locale: detect() });

if (typeof document !== 'undefined') document.documentElement.lang = i18n.locale;

export function setLocale(locale: Locale) {
	i18n.locale = locale;
	document.documentElement.lang = locale;
	try {
		localStorage.setItem(storageKey, locale);
	} catch {
		// only this visit then
	}
}

// The messages of the current language.
export const m: Messages = new Proxy({} as Messages, {
	get: (_, key) => dictionaries[i18n.locale][key as keyof Messages]
});
