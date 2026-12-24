export type Theme = 'system' | 'light' | 'dark';
export const themes: Theme[] = ['system', 'light', 'dark'];

// Only the choice of theme is kept, never anything about the session.
const storageKey = 'b3core.theme';

/** The stored choice, or the system's when there is none. */
export function chooseTheme(stored: string | null): Theme {
	return themes.find((t) => t === stored) ?? 'system';
}

/** Whether the page is dark under a choice. */
export function isDark(choice: Theme, systemDark: boolean): boolean {
	return choice === 'system' ? systemDark : choice === 'dark';
}

/** The color-scheme that the light-dark() colours of the page follow. */
export function schemeOf(choice: Theme): string {
	return choice === 'system' ? 'light dark' : choice;
}

function stored(): string | null {
	try {
		return globalThis.localStorage?.getItem(storageKey) ?? null;
	} catch {
		return null;
	}
}

const media = globalThis.matchMedia?.('(prefers-color-scheme: dark)');

class ThemeState {
	choice = $state<Theme>(chooseTheme(stored()));
	#systemDark = $state(media?.matches ?? false);
	readonly dark = $derived(isDark(this.choice, this.#systemDark));

	constructor() {
		media?.addEventListener('change', (e) => (this.#systemDark = e.matches));
		this.#apply();
	}

	set(choice: Theme) {
		this.choice = choice;
		try {
			globalThis.localStorage?.setItem(storageKey, choice);
		} catch {
			// A browser without storage keeps the choice for the visit.
		}
		this.#apply();
	}

	#apply() {
		globalThis.document?.documentElement.style.setProperty('color-scheme', schemeOf(this.choice));
	}
}

export const theme = new ThemeState();
