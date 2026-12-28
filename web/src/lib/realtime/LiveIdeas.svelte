<script lang="ts">
	import type { Schemas } from '#lib/api/client.ts';
	import { t } from '#lib/i18n/i18n.svelte.ts';
	import { formatTime } from '#lib/i18n/format.ts';
	import { formatPercent } from '#lib/i18n/format.ts';
	import { formatDay, formatPrice, formatShare, scopeName, structureName } from '#lib/market/format.ts';
	import { illiquid } from './live';

	let {
		ideas,
		spreads
	}: {
		ideas: Schemas['LiveIdeas'];
		/** The spreads of the options over the minutes kept, to tell a thin book. */
		spreads?: Map<string, Schemas['SpreadStat']>;
	} = $props();
</script>

<section class="live" aria-labelledby="live-ideas">
	<h3 id="live-ideas">{t('live.title', { time: formatTime(ideas.quoted_at) })}</h3>
	<p class="hint">{t('live.hint', { spot: formatPrice(ideas.spot) })}</p>
	{#each ideas.items as idea, i (i)}
		<article>
			<h4>{structureName(idea.structure)} · {formatDay(idea.expiry)}</h4>
			<table>
				<tbody>
					{#each idea.legs as leg, j (j)}
						{@render legRow(leg, idea.priced[j])}
					{/each}
				</tbody>
			</table>
			<p>
				{t(idea.cost < 0 ? 'idea.receive' : 'idea.pay')}
				<strong>{formatPrice(Math.abs(idea.cost))}</strong>
				{#if idea.max_profit !== undefined}· {t('idea.max_profit')} {formatPrice(idea.max_profit)}{/if}
				{#if idea.max_loss !== undefined}· {t('idea.max_loss')} {formatPrice(idea.max_loss)}{/if}
			</p>
			<div class="odds" role="group" aria-label={t('idea.measures')}>
				<div><strong>{formatShare(idea.prob_chart)}</strong> <span>{t('idea.chart')}</span></div>
				<div><strong>{formatShare(idea.prob_theoretical)}</strong> <span>{t('idea.theoretical')}</span></div>
				<div>
					{#if idea.prob_historical}
						<strong>{formatShare(idea.prob_historical.rate)}</strong>
						<span>
							{t('idea.historical', {
								cases: idea.prob_historical.cases,
								scope: scopeName(idea.prob_historical.scope)
							})}
						</span>
					{:else}
						<strong>—</strong> <span>{t('idea.few_cases')}</span>
					{/if}
				</div>
			</div>
		</article>
	{:else}
		<p>{t('live.none')}</p>
	{/each}
</section>

{#snippet legRow(leg: Schemas['Leg'], priced: Schemas['LiveLegPrice'] | undefined)}
	<tr>
		<td>{t(leg.side === 'buy' ? 'idea.side_buy' : 'idea.side_sell')}</td>
		<td>{leg.ticker}</td>
		<td class={['number', { profit: priced?.priced === 'profit' }]}>{formatPrice(leg.price)}</td>
		<td class="muted">
			{#if illiquid(spreads?.get(leg.ticker))}
				<span class="thin">
					{t('live.illiquid', { value: formatPercent(spreads?.get(leg.ticker)?.median ?? 0) })}
				</span>
			{/if}
			{#if priced?.priced === 'profit' && priced.quoted_at}
				{t('live.priced_profit', { time: formatTime(priced.quoted_at) })}
			{:else}
				{t('live.priced_close')}
			{/if}
		</td>
	</tr>
{/snippet}

<style>
	.live {
		display: grid;
		gap: 1rem;
	}
	article {
		padding: 0.8rem 1rem;
		border: 1px solid var(--line);
		border-radius: 0.5rem;
	}
	td {
		padding: 0.2rem 0.6rem 0.2rem 0;
	}
	.profit {
		font-weight: 600;
		color: var(--ink);
	}
	.muted {
		color: var(--muted);
	}
	.thin {
		margin-right: 0.5rem;
		color: var(--fall-text);
	}
	.odds {
		display: flex;
		flex-wrap: wrap;
		gap: 0.5rem 1.5rem;
	}
</style>
