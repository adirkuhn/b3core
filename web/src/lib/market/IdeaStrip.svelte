<script lang="ts">
	import type { Schemas } from '#lib/api/client.ts';
	import { t } from '#lib/i18n/i18n.svelte.ts';
	import { formatDay, formatPrice, formatShare, scopeName, structureName } from './format.ts';
	import { outlookLines } from './outlook.ts';

	type Props = { suggestion: Schemas['Suggestion']; onclose: () => void };
	let { suggestion, onclose }: Props = $props();

	const levels = $derived(suggestion.levels);
	const outlook = $derived(suggestion.outlook && outlookLines(suggestion.outlook));
	const history = $derived(suggestion.prob_historical);
	const name = $derived(structureName(suggestion.structure));
	const marks = $derived(
		[
			{ name: t('chart.entry'), price: levels.entry },
			{ name: t('chart.stop'), price: levels.stop_lower },
			{ name: t('chart.stop'), price: levels.stop_upper },
			{ name: t('chart.target'), price: levels.target_lower },
			{ name: t('chart.target'), price: levels.target_upper }
		].filter((m): m is { name: string; price: number } => m.price !== undefined)
	);
</script>

<!-- What the chart above draws for the idea chosen. -->
<section class="strip" aria-label={t('idea.strip', { name })}>
	<div class="what">
		<strong>{name}</strong>
		<span>{t('idea.expires', { day: formatDay(suggestion.expiry) })}</span>
		<span>
			{`${t(suggestion.cost < 0 ? 'idea.receive' : 'idea.pay')} ${formatPrice(Math.abs(suggestion.cost))}`}
		</span>
	</div>
	{#if outlook}<p class="when">{outlook.aim}. {outlook.timing}</p>{/if}
	<ul class="marks">
		{#each marks as mark, i (i)}<li>{mark.name} {formatPrice(mark.price)}</li>{/each}
	</ul>
	<dl class="odds">
		<div>
			<dt>{t('idea.chart')}</dt>
			<dd>{formatShare(suggestion.prob_chart)}</dd>
		</div>
		<div>
			<dt>{t('idea.theoretical')}</dt>
			<dd>{formatShare(suggestion.prob_theoretical)}</dd>
		</div>
		<div>
			{#if history}
				<dt>{t('idea.historical', { cases: history.cases, scope: scopeName(history.scope) })}</dt>
				<dd>{formatShare(history.rate)}</dd>
			{:else}
				<dt>{t('idea.few_cases')}</dt>
				<dd>—</dd>
			{/if}
		</div>
	</dl>
	<button type="button" onclick={onclose}>{t('idea.hide')}</button>
</section>

<style>
	.strip {
		display: flex;
		flex-wrap: wrap;
		align-items: center;
		gap: 0.5rem 1.5rem;
		padding: 0.6rem 1rem;
		border-left: 6px solid var(--accent);
		border-radius: var(--radius);
		background: var(--surface);
	}
	.what {
		display: flex;
		flex-wrap: wrap;
		gap: 0.25rem 0.75rem;
		align-items: baseline;
	}
	.marks {
		display: flex;
		flex-wrap: wrap;
		gap: 0.25rem 1rem;
		margin: 0;
		padding: 0;
		list-style: none;
		font-weight: 600;
	}
	.odds {
		display: flex;
		flex-wrap: wrap;
		gap: 0.25rem 1.25rem;
		margin: 0;
	}
	.odds div {
		display: flex;
		flex-direction: row-reverse;
		gap: 0.35rem;
		align-items: baseline;
	}
	.odds dt {
		color: var(--muted);
		font-size: 0.875rem;
	}
	.odds dd {
		margin: 0;
		font-weight: 600;
	}
	button {
		margin-left: auto;
	}
	.when {
		flex-basis: 100%;
		margin: 0;
	}
</style>
