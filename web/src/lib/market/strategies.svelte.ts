import { api, type Schemas } from '#lib/api/client.ts';
import { isKey, t } from '#lib/i18n/i18n.svelte.ts';

type Named = Schemas['StrategyName'];

/** The strategies admins built, by key: their names come from the server. */
const built = $state<{ names: Record<string, Named> }>({ names: {} });

/** Tells the key of a strategy an admin built. */
export const isCustom = (s: string) => /^custom_[a-z]{8}$/.test(s);

/** Keeps the names of the strategies admins built. */
export function rememberCustom(items: Named[]) {
	built.names = Object.fromEntries(items.map((n) => [n.structure, n]));
}

/** The keys of the strategies admins built, as the server listed them. */
export const customKeys = () => Object.keys(built.names);

/** Reads the names of the strategies admins built; a failure leaves the generic name. */
export async function loadCustomNames(fetch: typeof globalThis.fetch) {
	const { data } = await api.GET('/api/v1/strategies/custom', { fetch }).catch(() => ({ data: undefined }));
	if (data) rememberCustom(data.items);
}

/** The name of a structure in the language of the page, or the name an admin gave it. */
export function structureName(s: string): string {
	if (isCustom(s)) return built.names[s]?.name ?? t('structure.built');
	const key = `structure.${s}`;
	return isKey(key) ? t(key) : s;
}

/** What a structure is, for its help. */
export function structureHelp(s: string): string {
	if (isCustom(s)) return built.names[s]?.description || t('structure.built.help');
	const key = `structure.${s}.help`;
	return isKey(key) ? t(key) : '';
}
