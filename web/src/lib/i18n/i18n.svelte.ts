import { messages, type MessageKey } from './messages.ts';

export type Locale = 'pt-BR' | 'en';
export const locales: { value: Locale; label: string }[] = [
	{ value: 'pt-BR', label: 'Português' },
	{ value: 'en', label: 'English' }
];

// Only the choice of language is kept, never anything about the session.
const storageKey = 'b3core.language';

/** The stored choice wins; otherwise the first language of the browser that the app speaks. */
export function chooseLocale(stored: string | null, browser: readonly string[]): Locale {
	const known = locales.find((l) => l.value === stored);
	if (known) return known.value;
	for (const language of browser) {
		if (language.toLowerCase().startsWith('pt')) return 'pt-BR';
		if (language.toLowerCase().startsWith('en')) return 'en';
	}
	return 'en';
}

function stored(): string | null {
	try {
		return globalThis.localStorage?.getItem(storageKey) ?? null;
	} catch {
		return null;
	}
}

class I18n {
	locale = $state<Locale>(chooseLocale(stored(), globalThis.navigator?.languages ?? []));

	constructor() {
		this.#mark();
	}

	set(locale: Locale) {
		this.locale = locale;
		try {
			globalThis.localStorage?.setItem(storageKey, locale);
		} catch {
			// A browser that refuses storage still switches for this visit.
		}
		this.#mark();
	}

	#mark() {
		if (globalThis.document) document.documentElement.lang = this.locale;
	}
}

export const i18n = new I18n();

export type Params = Record<string, string | number>;

/** The text of a key in the language of the reader, with {name} replaced by its value. */
export function t(key: MessageKey, params: Params = {}): string {
	// An unknown key, such as a new code of the API, shows as itself.
	const text: string = messages[i18n.locale === 'pt-BR' ? 'pt' : 'en'][key] ?? key;
	return text.replace(/\{(\w+)\}/g, (all, name: string) => (name in params ? String(params[name]) : all));
}

/** Whether a string is a known key, for codes that come from the API. */
export function isKey(key: string): key is MessageKey {
	return key in messages.en;
}
