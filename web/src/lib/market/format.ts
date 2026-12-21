import type { Schemas } from '#lib/api/client.ts';
import { t } from '#lib/i18n/i18n.svelte.ts';
import { formatPrice } from '#lib/i18n/format.ts';

export {
	formatDay,
	formatMoney,
	formatPercent,
	formatPrice,
	formatShare,
	formatWhole
} from '#lib/i18n/format.ts';

/** A net price is positive when paid and negative when received. */
export const formatNet = (n: number) =>
	t(n < 0 ? 'common.received' : 'common.paid', { amount: formatPrice(Math.abs(n)) });

export const structureName = (s: Schemas['Structure']) => t(`structure.${s}`);

export const scopeName = (s: Schemas['HistoricalRate']['scope']) => t(`scope.${s}`);
