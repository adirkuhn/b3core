<script lang="ts">
	import { goto } from '$app/navigation';
	import { Action } from '#lib/api/action.svelte.ts';
	import { api, call, type Schemas } from '#lib/api/client.ts';
	import Notice from '#lib/components/Notice.svelte';
	import Time from '#lib/components/Time.svelte';
	import { formatDay, formatPercent, formatPrice, formatWhole } from '#lib/market/format.ts';
	import PriceChart from '#lib/market/PriceChart.svelte';
	import SuggestionCard from '#lib/market/SuggestionCard.svelte';
	import Analysis from './Analysis.svelte';
	import OptionChain from './OptionChain.svelte';
	import type { PageProps } from './$types';

	let { data }: PageProps = $props();
	const asset = $derived(data.detail.asset);
	const quote = $derived(data.detail.delayed_quote);
	const action = new Action();
	let suggestions = $state<Schemas['Suggestion'][]>();
	let chosen = $state<string>();
	const levels = $derived(suggestions?.find((s) => s.id === chosen)?.levels);

	const suggest = () =>
		action.run(async () => {
			const path = { ticker: asset.ticker };
			suggestions = (await call(api.POST('/api/v1/assets/{ticker}/suggestions', { params: { path } }))).items;
			chosen = suggestions[0]?.id;
		});
</script>

<svelte:head><title>{asset.ticker} | b3core</title></svelte:head>

<div class="title">
	<h1>{asset.ticker}</h1>
	<p>{asset.name} {asset.class}</p>
	<p class="price">
		<strong>{formatPrice(asset.last_bar.close)}</strong> on {formatDay(asset.last_bar.date)}
	</p>
	{#if quote}
		<p>
			<strong>{formatPrice(quote.price)}</strong> ({formatPercent(quote.change)}), {quote.delay_minutes} minutes
			late,
			<Time at={quote.fetched_at} />
		</p>
	{/if}
</div>

<div class="desk">
	<PriceChart bars={data.bars} {levels} />
	<Analysis analysis={data.analysis} />
</div>

<section class="stack">
	<h2>Suggestions</h2>
	{#if suggestions?.length}
		<p class="hint">
			For information only, not investment advice. Choose one to see its levels in the chart.
		</p>
		<div class="cards">
			{#each suggestions as suggestion (suggestion.id)}
				<SuggestionCard
					{suggestion}
					chosen={chosen === suggestion.id}
					onchoose={() => (chosen = suggestion.id)}
				/>
			{/each}
		</div>
	{:else if suggestions}
		<p>
			No position fits the last session. This happens when prices move sideways with low volatility and no
			Copom meeting comes before the expiry. It also happens with fewer than 60 sessions of prices or too few
			options with 5 trades.
		</p>
	{:else}
		<div><button type="button" onclick={suggest} disabled={action.busy}>Suggest positions</button></div>
	{/if}
	<Notice error={action.error} />
</section>

<section class="stack">
	<h2>Options</h2>
	{#if data.chain.expiry}
		<div class="field expiry">
			<label for="expiry">Expiry</label>
			<select
				id="expiry"
				value={data.chain.expiry}
				onchange={(e) => goto(`?expiry=${e.currentTarget.value}`, { reset: false })}
			>
				{#each data.chain.expiries as expiry (expiry)}<option value={expiry}>
						{formatDay(expiry)}
					</option>{/each}
			</select>
		</div>
		<OptionChain options={data.chain.options} spot={asset.last_bar.close} />
	{:else}
		<p>No options of this asset were traded in the last session.</p>
	{/if}
</section>

<details>
	<summary>Price history as a table</summary>
	<!-- svelte-ignore a11y_no_noninteractive_tabindex -->
	<div class="scroll history" role="region" aria-label="Price history" tabindex="0">
		<table>
			<thead>
				<tr>
					<th>Session</th><th class="number">Open</th><th class="number">High</th><th class="number">Low</th>
					<th class="number">Close</th><th class="number">Trades</th>
				</tr>
			</thead>
			<tbody>
				{#each data.bars.toReversed() as bar (bar.date)}
					<tr>
						<td>{formatDay(bar.date)}</td>
						<td class="number">{formatPrice(bar.open)}</td>
						<td class="number">{formatPrice(bar.high)}</td>
						<td class="number">{formatPrice(bar.low)}</td>
						<td class="number">{formatPrice(bar.close)}</td>
						<td class="number">{formatWhole(bar.trades)}</td>
					</tr>
				{/each}
			</tbody>
		</table>
	</div>
</details>

<style>
	.title {
		display: flex;
		flex-wrap: wrap;
		align-items: baseline;
		gap: 0.25rem 1.5rem;
	}
	.price strong {
		font-size: 1.35rem;
	}
	.desk {
		display: grid;
		grid-template-columns: minmax(0, 1fr) 19rem;
		gap: 1.5rem;
		align-items: start;
	}
	.cards {
		display: grid;
		grid-template-columns: repeat(auto-fit, minmax(min(100%, 24rem), 1fr));
		gap: 1.25rem;
	}
	.expiry {
		width: 14rem;
	}
	.history {
		max-height: 24rem;
		margin-top: 0.75rem;
	}
	summary {
		cursor: pointer;
		color: var(--accent);
	}
	@media (max-width: 62rem) {
		.desk {
			grid-template-columns: minmax(0, 1fr);
		}
	}
</style>
