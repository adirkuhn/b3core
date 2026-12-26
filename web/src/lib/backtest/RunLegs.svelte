<script lang="ts">
	import type { Schemas } from '#lib/api/client.ts';
	import { formatPrice } from '#lib/i18n/format.ts';
	import { t } from '#lib/i18n/i18n.svelte.ts';

	type Props = {
		legs: Schemas['Leg'][];
		/** The close of the share on the session of the entry. */
		spot?: number | undefined;
		exit: Schemas['BacktestExit'];
		hold?: Schemas['BacktestSettlement'] | undefined;
		fates?: Schemas['HistoryRun']['fates'];
	};
	let { legs, spot, exit, hold, fates }: Props = $props();

	const share = $derived(
		[
			spot === undefined ? undefined : t('run_legs.at_entry', { price: formatPrice(spot) }),
			exit.spot === undefined ? undefined : t('run_legs.at_exit', { price: formatPrice(exit.spot) }),
			hold?.spot === undefined || exit.reason === 'expiry'
				? undefined
				: t('run_legs.at_expiry', { price: formatPrice(hold.spot) })
		].filter(Boolean)
	);
	const dividends = $derived(
		[
			exit.dividends ? t('run_legs.dividends_exit', { amount: formatPrice(exit.dividends) }) : undefined,
			hold?.dividends && exit.reason !== 'expiry'
				? t('run_legs.dividends_expiry', { amount: formatPrice(hold.dividends) })
				: undefined
		].filter(Boolean)
	);
	const price = (n: number | undefined) => (n === undefined ? '—' : formatPrice(n));
	/** The price at the exit, told as an estimate when the leg had no trade that day. */
	function atExit(i: number): string {
		const p = price(exit.leg_prices?.[i]);
		return exit.untraded_legs?.[i] ? t('run_legs.untraded', { price: p }) : p;
	}

	function fate(i: number): string {
		const f = fates?.[i];
		if (!f) return '—';
		if (f === 'exercised') return t('run_legs.exercised', { value: price(hold?.leg_prices?.[i]) });
		return t(f === 'share' ? 'run_legs.share_leg' : `run_legs.${f}`);
	}
</script>

{#if share.length}<p>{t('run_legs.share', { prices: share.join(', ') })}</p>{/if}
{#if dividends.length}<p>{t('run_legs.dividends', { amounts: dividends.join(', ') })}</p>{/if}
<table>
	<thead>
		<tr>
			<th scope="col">{t('run_legs.leg')}</th>
			<th scope="col" class="number">{t('run_legs.strike')}</th>
			<th scope="col" class="number">{t('run_legs.entry')}</th>
			<th scope="col" class="number">{t('run_legs.exit')}</th>
			<th scope="col">{t('run_legs.expiry')}</th>
		</tr>
	</thead>
	<tbody>
		{#each legs as leg, i (i)}
			<tr>
				<th scope="row">{t(`run_legs.${leg.side}_${leg.instrument}`)} {leg.ticker}</th>
				<td class="number">{price(leg.strike)}</td>
				<td class="number">{formatPrice(leg.price)}</td>
				<td class="number">{atExit(i)}</td>
				<td>{fate(i)}</td>
			</tr>
		{/each}
	</tbody>
</table>

<style>
	p {
		margin: 0 0 0.25rem;
	}
	table {
		font-size: 0.875rem;
	}
	.number {
		text-align: right;
		font-variant-numeric: tabular-nums;
	}
</style>
