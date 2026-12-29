<script lang="ts">
	import { goto } from '$app/navigation';
	import { page } from '$app/state';
	import { Action } from '#lib/api/action.svelte.ts';
	import { api, call, type Schemas } from '#lib/api/client.ts';
	import Notice from '#lib/components/Notice.svelte';
	import { t } from '#lib/i18n/i18n.svelte.ts';
	import {
		formatChange,
		formatDay,
		formatMarketMoment,
		formatPercent,
		formatPrice,
		formatTime
	} from '#lib/i18n/format.ts';
	import { decisionText } from '#lib/market/explain.ts';
	import WatchPlan from '#lib/market/WatchPlan.svelte';
	import { watchLine } from '#lib/market/watchLine.ts';
	import Distances from '#lib/market/Distances.svelte';
	import MarketChart from '#lib/market/MarketChart.svelte';
	import SuggestionCard from '#lib/market/SuggestionCard.svelte';
	import IdeaStrip from '#lib/market/IdeaStrip.svelte';
	import OddsSort from '#lib/market/OddsSort.svelte';
	import { sortByOdds, type Odds } from '#lib/market/ideas.ts';
	import { freshQuote } from '#lib/market/today.ts';
	import { headline, strikeInterest, summary } from '#lib/market/workspace.ts';
	import Backtest from '#lib/backtest/Backtest.svelte';
	import RateTrades from '#lib/rates/RateTrades.svelte';
	import FarPuts from '#lib/rates/FarPuts.svelte';
	import Fundamentals from '#lib/fundamentals/Fundamentals.svelte';
	import Overview from '#lib/market/Overview.svelte';
	import Builder from './Builder.svelte';
	import Details from './Details.svelte';
	import Gamma from './Gamma.svelte';
	import Horizons from './Horizons.svelte';
	import OptionChain from './OptionChain.svelte';
	import { LiveFamily } from '#lib/realtime/family.svelte.ts';
	import {
		buildLiveIdeas,
		markFocus,
		priceLiveIdeas,
		readFamily,
		readLiveChain,
		readStats
	} from '#lib/realtime/read.ts';
	import { keepFocus, LiveIdeasFeed } from '#lib/realtime/ideas.svelte.ts';
	import { poll } from '#lib/realtime/poll.ts';
	import { liveCandle, livePoll } from '#lib/realtime/live.ts';
	import LiveIdeas from '#lib/realtime/LiveIdeas.svelte';
	import { liveOf } from '#lib/watch/watch.ts';
	import Ranges from './Ranges.svelte';
	import type { PageProps } from './$types';

	let { data }: PageProps = $props();
	const asset = $derived(data.detail.asset);
	// The quotes of Profit of the share and its options, read again while the page is shown.
	const family = new LiveFamily((share) => readFamily(share));
	$effect.pre(() => family.seed(data.family));
	$effect(() => family.start(asset.ticker));
	// While the page is shown, the collector follows the share and its chain every few seconds.
	$effect(() => keepFocus(asset.ticker, markFocus));
	const live = $derived(liveOf(data.bars5, family.quotes.get(asset.ticker), new Date()) ?? data.live);
	const profit = $derived(live?.source === 'profit' ? family.quotes.get(asset.ticker) : undefined);
	const candle = $derived(liveCandle(data.bars, profit, new Date()));
	// The minutes kept of the share and its options, read once the share is live.
	let stats = $state.raw<Awaited<ReturnType<typeof readStats>>>();
	$effect(() => {
		if (!liveShare) return;
		const ticker = asset.ticker;
		readStats(ticker)
			.then((s) => (stats = s))
			.catch(() => (stats = undefined));
	});
	// While the options are shown and the share is live, their IV and delta at the live spot.
	let valued = $state.raw<Map<string, Schemas['LiveOption']>>();
	const liveShare = $derived(!!profit);
	$effect(() => {
		valued = undefined;
		if (tab !== 'options' || !liveShare || !data.chain.expiry) return;
		const [ticker, expiry] = [asset.ticker, data.chain.expiry];
		return poll(
			() => readLiveChain(ticker, expiry),
			(v) => (valued = v),
			{ now: true, every: livePoll }
		);
	});
	const quote = $derived(data.detail.delayed_quote);
	const fresh = $derived(freshQuote(quote, asset.last_bar.date));
	const close = $derived(asset.last_bar.close);
	const previous = $derived(data.bars.at(-2)?.close);
	const main = $derived(headline(data.analysis.outdated, asset.last_bar, quote));
	// Over an outdated close the quote changes from a close long gone, so its own change is told.
	const change = $derived(
		profit?.last && profit.previous_close
			? profit.last / profit.previous_close - 1
			: main.source === 'quote'
				? quote?.change
				: previous
					? close / previous - 1
					: undefined
	);
	const outdated = $derived(data.analysis.outdated);
	const strikes = $derived(strikeInterest(data.chain.options, main.price, 0.15));
	// Sessions are missing: the chart shows its prices, but no reading of them.
	const shown = $derived(
		outdated ? { ...data.analysis, chart: undefined, horizons: [], agreement: undefined } : data.analysis
	);
	const chart = $derived(shown.chart);
	const decision = $derived(chart ? decisionText(chart.decision, chart) : undefined);
	const action = new Action();
	let suggestions = $state<Schemas['Suggestion'][]>();
	let chosen = $state<string>();
	let odds = $state<Odds>('theoretical');
	const listed = $derived(suggestions && sortByOdds(suggestions, odds));
	let liveChosen = $state<Schemas['Suggestion']>();
	const picked = $derived(
		liveChosen && liveChosen.id === chosen ? liveChosen : suggestions?.find((s) => s.id === chosen)
	);
	const idea = $derived(picked?.levels);
	let drawing = $state<HTMLElement>();

	// The chart draws the idea; it is brought into view, with the idea below it.
	function show(id: string) {
		chosen = id;
		const still = matchMedia('(prefers-reduced-motion: reduce)').matches;
		drawing?.scrollIntoView({ behavior: still ? 'auto' : 'smooth', block: 'start' });
	}

	type Tab = 'ideas' | 'build' | 'options' | 'rates' | 'far_puts' | 'backtest' | 'details';
	let tab = $state<Tab>('ideas');
	const tabs: { value: Tab; label: () => string }[] = [
		{ value: 'ideas', label: () => t('page.tab.ideas') },
		{ value: 'build', label: () => t('page.tab.build') },
		{ value: 'options', label: () => t('page.tab.options') },
		{ value: 'rates', label: () => t('page.tab.rates') },
		{ value: 'far_puts', label: () => t('page.tab.far_puts') },
		{ value: 'backtest', label: () => t('page.tab.backtest') },
		{ value: 'details', label: () => t('page.tab.details') }
	];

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

	function keys(event: KeyboardEvent, i: number) {
		const step = event.key === 'ArrowRight' ? 1 : event.key === 'ArrowLeft' ? -1 : 0;
		if (!step) return;
		const next = tabs[(i + step + tabs.length) % tabs.length];
		if (!next) return;
		tab = next.value;
		document.getElementById(`tab-${next.value}`)?.focus();
	}

	const liveAction = new Action();
	// On the ideas tab of a live share, the ideas are built every minute and priced every 5 seconds.
	const liveFeed = new LiveIdeasFeed(buildLiveIdeas, priceLiveIdeas);
	const liveIdeas = $derived(liveFeed.ideas?.ticker === asset.ticker ? liveFeed.ideas : undefined);
	$effect(() => {
		if (tab !== 'ideas' || !liveShare) return;
		return liveFeed.start(asset.ticker);
	});
	const suggestLive = () =>
		liveAction.run(async () => {
			liveFeed.set(await buildLiveIdeas(asset.ticker));
		});

	const suggest = () =>
		action.run(async () => {
			const path = { ticker: asset.ticker };
			suggestions = (await call(api.POST('/api/v1/assets/{ticker}/suggestions', { params: { path } }))).items;
			chosen = undefined;
		});
</script>

<svelte:head><title>{asset.ticker} | b3core</title></svelte:head>

<div class="page">
	<section class="asset" aria-labelledby="ticker">
		<div class="who">
			<h1 id="ticker">
				{asset.ticker}
				<small>
					{data.fundamentals?.company.name ?? asset.name}
					{asset.class}{#if data.fundamentals?.company.sector}
						<span class="sector">{data.fundamentals.company.sector}</span>{/if}
				</small>
			</h1>
			<p class="price">
				<strong class={{ moved: family.moved.has(asset.ticker) }}>
					{formatPrice(profit?.last ?? main.price)}
				</strong>
				{#if change !== undefined}
					<span class={change < 0 ? 'fall' : change > 0 ? 'rise' : ''}>{formatChange(change)}</span>
				{/if}
				{#if profit && live}
					<span class="muted">{t('watch.live_profit', { time: formatTime(live.at) })}</span>
				{:else if main.source === 'quote' && quote}
					<span class="muted">
						{t('page.delayed_main', {
							minutes: quote.delay_minutes,
							at: formatMarketMoment(quote.fetched_at)
						})}
					</span>
				{:else}
					<span class="muted">{t('common.close_of', { day: formatDay(asset.last_bar.date) })}</span>
				{/if}
			</p>
			{#if profit && stats?.volatility !== undefined}
				<p class="muted">{t('live.realized', { value: formatPercent(stats.volatility) })}</p>
			{/if}
			{#if live && !profit}
				<p class="muted">
					{formatPrice(live.price)}
					{t('watch.live', { time: formatTime(live.at) })}
				</p>
			{/if}
			{#if quote && main.source === 'close'}
				<p class="muted">
					{t('page.delayed', {
						minutes: quote.delay_minutes,
						price: formatPrice(quote.price),
						change: formatChange(quote.change),
						at: formatMarketMoment(quote.fetched_at)
					})}
				</p>
			{/if}
			<Overview
				bars={data.bars}
				price={main.price}
				quote={fresh}
				evaluation={data.fundamentals?.evaluation}
			/>
			{#if outdated}
				<!-- One line; the reason is a click away. -->
				<details class="outdated" role="alert">
					<summary>{t('page.outdated_title', { day: formatDay(main.closeDay) })}</summary>
					<p>{t('page.outdated_body')}</p>
				</details>
			{:else}
				<p class="sentence">{summary(data.analysis)}</p>
			{/if}
		</div>
	</section>

	<div class="drawing" bind:this={drawing}>
		<MarketChart
			ticker={asset.ticker}
			daily={data.bars}
			analysis={shown}
			{strikes}
			expiry={data.chain.expiry}
			{idea}
			quote={fresh}
			gamma={outdated ? undefined : data.gamma.levels}
			session={candle}
		/>
		{#if picked}<IdeaStrip suggestion={picked} onclose={() => (chosen = undefined)} />{/if}
	</div>

	{#if chart && decision}
		<div
			class={['decision', chart.decision.action, chart.decision.direction]}
			role="status"
			aria-label={t('page.decision')}
		>
			<p class="headline">
				<strong>{decision.title}</strong>
				{#if data.analysis.watch && chart.decision.direction}
					<span>{watchLine(data.analysis.watch, chart.decision.direction)}</span>
				{/if}
			</p>
			<details>
				<summary>{t('decision.more')}</summary>
				<p>{decision.reason}</p>
				{#if data.analysis.watch && chart.decision.direction}
					<WatchPlan
						watch={data.analysis.watch}
						direction={chart.decision.direction}
						close={data.analysis.close}
					/>
				{:else if decision.against}<p class="against">{decision.against}</p>{/if}
				{#if fresh}
					<Distances
						quote={fresh}
						levels={[
							{
								// The trigger is the stop of an entry, or the price that would allow one.
								name: t(chart.decision.action === 'enter' ? 'chart.stop' : 'chart.entry'),
								price: chart.decision.trigger
							}
						]}
					/>
				{/if}
			</details>
		</div>
	{/if}

	<div class="tabs" role="tablist" aria-label={asset.ticker}>
		{#each tabs as item, i (item.value)}
			<button
				type="button"
				role="tab"
				id="tab-{item.value}"
				aria-selected={tab === item.value}
				aria-controls="panel"
				tabindex={tab === item.value ? 0 : -1}
				onclick={() => (tab = item.value)}
				onkeydown={(e) => keys(e, i)}
			>
				{item.label()}
				{#if item.value === 'ideas' && suggestions?.length}<span class="count">
						{suggestions.length}
					</span>{/if}
			</button>
		{/each}
	</div>

	<div id="panel" class="panel" role="tabpanel" aria-labelledby="tab-{tab}" tabindex="0">
		{#if outdated && (tab === 'ideas' || tab === 'build' || tab === 'rates' || tab === 'far_puts' || tab === 'details')}
			<p class="hint">{t('page.outdated_tab')}</p>
		{:else if tab === 'ideas'}
			{#if profit}
				<div class="row">
					<button type="button" onclick={suggestLive} disabled={liveAction.busy}>{t('live.find')}</button>
				</div>
				<Notice error={liveAction.error} />
				{#if liveIdeas}
					<LiveIdeas
						ideas={liveIdeas}
						spreads={stats?.spreads}
						quote={fresh}
						{chosen}
						onchoose={(card) => {
							liveChosen = card;
							show(card.id);
						}}
					/>
				{/if}
			{/if}
			{#if suggestions?.length}
				<div class="row">
					<p class="hint">{t('page.ideas_advice')}</p>
					<OddsSort
						id="asset-sort"
						value={odds}
						options={['theoretical', 'historical', 'chart']}
						onchange={(o) => (odds = o)}
					/>
				</div>
				<div class="ideas">
					{#each listed ?? [] as suggestion (suggestion.id)}
						<SuggestionCard
							{suggestion}
							quote={fresh}
							chosen={chosen === suggestion.id}
							onchoose={() => show(suggestion.id)}
						/>
					{/each}
				</div>
			{:else if suggestions}
				<p>{t('page.no_ideas')}</p>
			{:else}
				<p class="hint">{t('page.ideas_hint', { ticker: asset.ticker })}</p>
				<div>
					<button type="button" onclick={suggest} disabled={action.busy}>{t('page.find_ideas')}</button>
				</div>
			{/if}
			<Notice error={action.error} />
		{:else if tab === 'build'}
			<Builder ticker={asset.ticker} spot={close} options={data.chain.options} />
		{:else if tab === 'options'}
			<div class="row">
				<h2>{t('page.options')}</h2>
				{#if data.chain.expiry}
					<label for="expiry" class="reader">{t('page.expiry_label')}</label>
					<select id="expiry" value={data.chain.expiry} onchange={(e) => chooseExpiry(e.currentTarget.value)}>
						{#each data.chain.expiries as expiry (expiry)}
							<option value={expiry}>{t('page.expiry_option', { day: formatDay(expiry) })}</option>
						{/each}
					</select>
				{/if}
			</div>
			{#if data.chain.expiry}
				<OptionChain options={data.chain.options} spot={close} {family} {valued} spreads={stats?.spreads} />
			{:else}
				<p>{t('page.no_options')}</p>
			{/if}
		{:else if tab === 'rates'}
			<RateTrades ticker={asset.ticker} />
		{:else if tab === 'far_puts'}
			<FarPuts ticker={asset.ticker} />
		{:else if tab === 'backtest'}
			<Backtest ticker={asset.ticker} />
		{:else}
			<Details analysis={data.analysis} bars={data.bars} {close} />
		{/if}
	</div>

	{#if data.fundamentals}<Fundamentals fundamentals={data.fundamentals} />{/if}

	{#if !outdated}
		<Horizons analysis={data.analysis} />
		{#if chart}<Ranges analysis={data.analysis} ranges={chart.ranges} />{/if}
		<Gamma reading={data.gamma} {close} />
	{/if}
</div>

<style>
	.outdated {
		margin: 0.5rem 0 0;
		padding: 0.4rem 0.75rem;
		border-left: 4px solid var(--fall);
		border-radius: var(--radius);
		background: var(--surface);
		font-size: 0.9rem;
	}
	.outdated summary {
		cursor: pointer;
		font-weight: 600;
	}
	.outdated p {
		margin: 0.25rem 0 0;
		max-width: 60rem;
	}
	.drawing {
		display: grid;
		gap: 0.75rem;
		scroll-margin-top: 1rem;
	}
	.sector {
		margin-left: 0.5rem;
		padding: 0.05rem 0.5rem;
		border-radius: 9px;
		background: var(--band);
		font-size: 0.8rem;
	}
	.page {
		display: grid;
		gap: 1.5rem;
		max-width: 96rem;
		margin: 0 auto;
		padding: 1.5rem 1.5rem 4rem;
	}
	/* Wide tables and toolbars scroll inside their box, not the page. */
	.page > :global(*) {
		min-width: 0;
	}
	.asset {
		display: grid;
		gap: 1rem;
	}
	.who {
		display: grid;
		gap: 0.35rem;
	}
	h1 {
		display: flex;
		flex-wrap: wrap;
		align-items: baseline;
		gap: 0.25rem 0.9rem;
		font-size: 2rem;
	}
	h1 small {
		color: var(--muted);
		font-size: 1rem;
		font-weight: 400;
	}
	.price {
		display: flex;
		flex-wrap: wrap;
		align-items: baseline;
		gap: 0.25rem 1rem;
	}
	.price strong {
		font-size: 1.6rem;
	}
	.moved {
		animation: moved 1.5s ease-out;
	}
	@keyframes moved {
		from {
			background: var(--band);
		}
	}
	@media (prefers-reduced-motion: reduce) {
		.moved {
			animation: none;
		}
	}
	.price span:not(.muted) {
		font-size: 1.1rem;
		font-weight: 600;
	}
	.muted {
		color: var(--muted);
	}
	.rise {
		color: var(--rise-text);
	}
	.fall {
		color: var(--fall-text);
	}
	.sentence {
		max-width: 62rem;
		font-size: 1.1rem;
	}
	.decision {
		display: grid;
		gap: 0.4rem;
		padding: 0.6rem 1rem;
		border: 1px solid var(--warn);
		border-left-width: 6px;
		border-radius: 6px;
		background: var(--warn-tint);
	}
	.decision.enter.bullish {
		border-color: var(--rise);
		background: var(--good-tint);
	}
	.decision.enter.bearish {
		border-color: var(--fall);
		background: var(--bad-tint);
	}
	.headline {
		display: flex;
		flex-wrap: wrap;
		gap: 0.25rem 0.75rem;
		align-items: baseline;
		margin: 0;
	}
	.headline strong {
		font-size: 1.1rem;
	}
	.decision summary {
		cursor: pointer;
		color: var(--muted);
	}
	.decision details[open] {
		display: grid;
		gap: 0.4rem;
	}
	.against {
		color: var(--muted);
	}
	.tabs {
		margin-bottom: -1.5rem;
	}
	.count {
		margin-left: 0.4rem;
		padding: 0 0.45rem;
		border-radius: 9px;
		background: var(--band);
		font-size: 0.8rem;
	}
	.panel {
		display: grid;
		gap: 1.25rem;
		align-content: start;
		padding-top: 1.5rem;
	}
	.ideas {
		display: grid;
		grid-template-columns: repeat(auto-fit, minmax(min(100%, 32rem), 1fr));
		gap: 1.25rem;
	}
	.hint {
		color: var(--muted);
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
	@media (max-width: 62rem) {
		.page {
			padding: 1rem 1rem 3rem;
		}
	}
</style>
