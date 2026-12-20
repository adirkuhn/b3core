<script lang="ts">
	import type { Schemas } from '#lib/api/client.ts';
	import { formatPercent, formatPrice, formatShare, regimes, words } from '#lib/market/format.ts';

	let { analysis }: { analysis: Schemas['Analysis'] } = $props();
	const chart = $derived(analysis.chart);
	const inSessions = (n: number) => (n === 0 ? 'that day' : `in ${n} ${n === 1 ? 'session' : 'sessions'}`);
	const occasions = $derived(
		(['holiday_eve', 'carnival', 'year_end'] as const).filter((key) => analysis.calendar[key]).map(words)
	);
</script>

<aside class="stack">
	{#if chart}
		<div>
			<h2>{regimes[chart.regime]}</h2>
			<ul>
				{#each chart.checks as check (check.name)}
					<li class={{ against: !check.supports }}>
						<span aria-hidden="true">{check.supports ? '✓' : '✗'}</span>
						{words(check.name)}<span class="reader">: {check.supports ? 'yes' : 'no'}</span>
					</li>
				{/each}
			</ul>
		</div>
	{:else}
		<div>
			<h2>Too few sessions</h2>
			<p>The chart needs 60 sessions and has {analysis.sessions} since the last corporate action.</p>
		</div>
	{/if}
	<dl>
		{#if analysis.volatility !== undefined}
			<dt>Implied volatility</dt>
			<dd>{formatPercent(analysis.volatility)}</dd>
		{/if}
		{#if analysis.volatility_rank}
			<dt>IV Rank</dt>
			<dd>{formatShare(analysis.volatility_rank.value)} of {analysis.volatility_rank.sessions} sessions</dd>
		{/if}
		{#if chart}
			{#if chart.indicators.rsi !== undefined}<dt>RSI</dt>
				<dd>{chart.indicators.rsi.toFixed(0)}</dd>{/if}
			{#if chart.indicators.adx !== undefined}<dt>ADX</dt>
				<dd>{chart.indicators.adx.toFixed(0)}</dd>{/if}
			{#if chart.indicators.atr !== undefined}<dt>ATR</dt>
				<dd>{formatPrice(chart.indicators.atr)}</dd>{/if}
			<dt>Support</dt>
			<dd>{formatPrice(chart.support)}</dd>
			<dt>Resistance</dt>
			<dd>{formatPrice(chart.resistance)}</dd>
			{#if chart.candle}<dt>Last candle</dt>
				<dd>{words(chart.candle)}</dd>{/if}
		{/if}
		<dt>Monthly expiry</dt>
		<dd>{inSessions(analysis.calendar.sessions_to_expiry)}</dd>
		{#if analysis.calendar.sessions_to_copom !== undefined}
			<dt>Copom</dt>
			<dd>{inSessions(analysis.calendar.sessions_to_copom)}</dd>
		{/if}
		{#if occasions.length}<dt>Season</dt>
			<dd>{occasions.join(', ')}</dd>{/if}
	</dl>
</aside>

<style>
	ul {
		margin: 0.5rem 0 0;
		padding: 0;
		list-style: none;
	}
	.against {
		color: var(--muted);
	}
	dl {
		grid-template-columns: max-content 1fr;
		gap: 0.4rem 1.5rem;
	}
	dd {
		margin-bottom: 0;
	}
	.reader {
		position: absolute;
		clip-path: inset(50%);
	}
</style>
