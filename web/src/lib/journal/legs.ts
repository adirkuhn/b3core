import type { Schemas } from '#lib/api/client.ts';

/** Today in São Paulo, as B3 counts its sessions. */
export const today = () => new Date().toLocaleDateString('en-CA', { timeZone: 'America/Sao_Paulo' });

/** An option can be recorded as worthless ("virou pó") from its expiry on. */
export const canDust = (leg: Schemas['TradeLeg'], day: string) =>
	leg.instrument !== 'stock' && leg.exit_day === undefined && day >= leg.expiry;
