<script lang="ts">
	import type { Schemas } from '#lib/api/client.ts';
	import { formatCompactMoney, formatPercent, formatPrice } from '#lib/i18n/format.ts';
	import { t } from '#lib/i18n/i18n.svelte.ts';
	import { averageVolume, dayRange, placeIn, yearRange, type Range } from './overview.ts';

	type Props = {
		bars: Schemas['Bar'][];
		price: number;
		/** The delayed quote while it is of the last session. */
		quote?: Schemas['DelayedQuote'] | undefined;
		evaluation?: Schemas['Evaluation'] | undefined;
	};
	let { bars, price, quote, evaluation }: Props = $props();

	const last = $derived(bars.at(-1));
	const day = $derived(last ? dayRange(last, quote) : undefined);
	const year = $derived(yearRange(bars));
	const volume = $derived(averageVolume(bars, 21));
	const dy = $derived(evaluation?.criteria.dividend_yield.value);
</script>

{#snippet range(name: string, r: Range)}
	<div class="stat">
		<dt>{name}</dt>
		<dd>
			<span class="ends">
				<span>{formatPrice(r.low)}</span>
				<span>{formatPrice(r.high)}</span>
			</span>
			<span
				class="track"
				role="img"
				aria-label={t('overview.range', {
					low: formatPrice(r.low),
					high: formatPrice(r.high),
					price: formatPrice(price)
				})}
			>
				<span class="dot" style:left="{placeIn(r, price) * 100}%"></span>
			</span>
		</dd>
	</div>
{/snippet}

<dl class="overview">
	{#if day}{@render range(t('overview.day'), day)}{/if}
	{#if year}{@render range(t('overview.year'), year)}{/if}
	{#if volume !== undefined}
		<div class="stat">
			<dt>{t('overview.volume')}</dt>
			<dd class="figure">{formatCompactMoney(volume)}</dd>
		</div>
	{/if}
	{#if evaluation?.market_cap !== undefined}
		<div class="stat">
			<dt>{t('screener.market_cap')}</dt>
			<dd class="figure">{formatCompactMoney(evaluation.market_cap)}</dd>
		</div>
	{/if}
	{#if dy !== undefined}
		<div class="stat">
			<dt>{t('fund.dy5')}</dt>
			<dd class="figure">{formatPercent(dy)}</dd>
		</div>
	{/if}
</dl>

<style>
	.overview {
		display: flex;
		flex-wrap: wrap;
		gap: 0.75rem 2rem;
		margin: 0;
	}
	.stat {
		display: grid;
		gap: 0.15rem;
		min-width: 9rem;
	}
	dt {
		color: var(--muted);
		font-size: 0.8rem;
	}
	dd {
		margin: 0;
	}
	.figure {
		font-weight: 600;
	}
	.ends {
		display: flex;
		justify-content: space-between;
		gap: 1rem;
		font-size: 0.85rem;
	}
	.track {
		position: relative;
		display: block;
		height: 4px;
		margin-top: 0.3rem;
		border-radius: 2px;
		background: var(--line);
	}
	.dot {
		position: absolute;
		top: 50%;
		width: 10px;
		height: 10px;
		border: 2px solid var(--surface);
		border-radius: 50%;
		background: var(--ink);
		transform: translate(-50%, -50%);
	}
</style>
