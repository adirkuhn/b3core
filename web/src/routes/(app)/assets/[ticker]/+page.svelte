<script lang="ts">
	import { goto } from '$app/navigation';
	import { page } from '$app/state';
	import { Action } from '#lib/api/action.svelte.ts';
	import { api, call, type Schemas } from '#lib/api/client.ts';
	import Notice from '#lib/components/Notice.svelte';
	import Time from '#lib/components/Time.svelte';
	import { formatDay, formatPercent, formatPrice, formatWhole } from '#lib/market/format.ts';
	import PriceChart from '#lib/market/PriceChart.svelte';
	import SuggestionCard from '#lib/market/SuggestionCard.svelte';
	import { formatChange, strikeInterest, summary } from '#lib/market/workspace.ts';
	import Analysis from './Analysis.svelte';
	import OptionChain from './OptionChain.svelte';
	import type { PageProps } from './$types';

	let { data }: PageProps = $props();
	const asset = $derived(data.detail.asset);
	const quote = $derived(data.detail.delayed_quote);
	const previous = $derived(data.bars.at(-2)?.close);
	const change = $derived(previous ? asset.last_bar.close / previous - 1 : undefined);
	const strikes = $derived(strikeInterest(data.chain.options, asset.last_bar.close));
	const action = new Action();
	let suggestions = $state<Schemas['Suggestion'][]>();
	let chosen = $state<string>();
	const levels = $derived(suggestions?.find((s) => s.id === chosen)?.levels);

	// Another asset starts without ideas.
	$effect(() => {
		void asset.ticker;
		suggestions = undefined;
		chosen = undefined;
	});

	// Keeps the order of the asset list.
	function chooseExpiry(expiry: string) {
		const query = new URLSearchParams(page.url.search);
		query.set('expiry', expiry);
		void goto(`?${query}`, { reset: false });
	}

	const suggest = () =>
		action.run(async () => {
			const path = { ticker: asset.ticker };
			suggestions = (await call(api.POST('/api/v1/assets/{ticker}/suggestions', { params: { path } }))).items;
			chosen = suggestions[0]?.id;
		});
</script>

<svelte:head><title>{asset.ticker} | b3core</title></svelte:head>

<div class="desk">
	<div class="work stack">
		<div class="title">
			<h1>{asset.ticker}</h1>
			<p class="name">{asset.name} {asset.class}</p>
			<p class="price">
				<strong>{formatPrice(asset.last_bar.close)}</strong>
				{#if change !== undefined}
					<span class={change < 0 ? 'fall' : change > 0 ? 'rise' : ''}>{formatChange(change)}</span>
				{/if}
				<span class="muted">close of {formatDay(asset.last_bar.date)}</span>
			</p>
			{#if quote}
				<p class="muted">
					Delayed {quote.delay_minutes} minutes: <strong>{formatPrice(quote.price)}</strong>
					({formatChange(quote.change)}), <Time at={quote.fetched_at} />
				</p>
			{/if}
		</div>
		<p class="summary">{summary(data.analysis)}</p>
		<details class="details">
			<summary>Details of the chart and the calendar</summary>
			<Analysis analysis={data.analysis} />
		</details>

		<PriceChart bars={data.bars} {levels} {strikes} />

		<section class="stack" aria-labelledby="options">
			<div class="row">
				<h2 id="options">Options</h2>
				{#if data.chain.expiry}
					<label for="expiry" class="reader">Expiry</label>
					<select id="expiry" value={data.chain.expiry} onchange={(e) => chooseExpiry(e.currentTarget.value)}>
						{#each data.chain.expiries as expiry (expiry)}
							<option value={expiry}>Expiry {formatDay(expiry)}</option>
						{/each}
					</select>
				{/if}
			</div>
			{#if data.chain.expiry}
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
							<th>Session</th><th class="number">Open</th><th class="number">High</th><th class="number">
								Low
							</th>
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
	</div>

	<section class="ideas stack" aria-labelledby="ideas">
		<h2 id="ideas">Ideas</h2>
		{#if suggestions?.length}
			<p class="hint">
				For information only, not investment advice. Choose one to see its levels in the chart.
			</p>
			{#each suggestions as suggestion (suggestion.id)}
				<SuggestionCard
					{suggestion}
					chosen={chosen === suggestion.id}
					onchoose={() => (chosen = suggestion.id)}
				/>
			{/each}
		{:else if suggestions}
			<p>
				No position fits the last session. This happens when prices move sideways with low volatility and no
				Copom meeting comes before the expiry, with fewer than 60 sessions of prices, or with too few options
				with 5 trades.
			</p>
		{:else}
			<p class="hint">Positions that fit the chart, the volatility and the calendar of {asset.ticker}.</p>
			<div><button type="button" onclick={suggest} disabled={action.busy}>Find ideas</button></div>
		{/if}
		<Notice error={action.error} />
		{#if data.analysis.volatility !== undefined}
			<p class="hint">Implied volatility at the money: {formatPercent(data.analysis.volatility)}</p>
		{/if}
	</section>
</div>

<style>
	.desk {
		display: grid;
		grid-template-columns: minmax(0, 1fr) 22rem;
		min-height: 0;
	}
	.work {
		align-content: start;
		gap: 1rem;
		padding: 1rem 1.25rem 3rem;
		overflow-y: auto;
		--chart-height: clamp(16rem, calc(100dvh - 26rem), 30rem);
	}
	.ideas {
		align-content: start;
		gap: 1rem;
		padding: 1rem 1.25rem 3rem;
		overflow-y: auto;
		background: var(--surface);
		border-left: 1px solid var(--line);
	}
	.title {
		display: flex;
		flex-wrap: wrap;
		align-items: baseline;
		gap: 0.25rem 1rem;
	}
	.title p {
		margin: 0;
	}
	.name,
	.muted {
		color: var(--muted);
	}
	.price strong {
		font-size: 1.35rem;
	}
	.rise {
		color: var(--rise);
		font-weight: 600;
	}
	.fall {
		color: var(--fall);
		font-weight: 600;
	}
	.summary {
		margin: 0;
		font-size: 1.1rem;
		max-width: 60rem;
	}
	.row {
		display: flex;
		flex-wrap: wrap;
		align-items: center;
		gap: 0.5rem 1rem;
	}
	#expiry {
		width: auto;
	}
	.history {
		max-height: 24rem;
		margin-top: 0.75rem;
	}
	summary {
		cursor: pointer;
		color: var(--accent);
	}
	.details :global(aside) {
		margin-top: 0.75rem;
	}
	@media (max-width: 75rem) {
		.desk {
			display: block;
		}
		.work,
		.ideas {
			overflow: visible;
		}
		.ideas {
			border-left: 0;
			border-top: 1px solid var(--line);
		}
	}
</style>
