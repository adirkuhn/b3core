<script lang="ts">
	import type { Schemas } from '#lib/api/client.ts';
	import Info from '#lib/components/Info.svelte';
	import { t } from '#lib/i18n/i18n.svelte.ts';
	import { formatDay, formatPercent, formatPrice, formatShare, formatWhole } from '#lib/i18n/format.ts';
	import {
		candleName,
		checkNotes,
		combined,
		indicatorNotes,
		regimeName,
		sessionsAway
	} from '#lib/market/explain.ts';

	let { analysis, bars, close }: { analysis: Schemas['Analysis']; bars: Schemas['Bar'][]; close: number } =
		$props();
	const chart = $derived(analysis.chart);
	const checks = $derived(chart ? checkNotes(chart, close) : []);
	const notes = $derived(chart ? indicatorNotes(chart, close) : []);
	const occasions = $derived(
		(['holiday_eve', 'carnival', 'year_end'] as const)
			.filter((key) => analysis.calendar[key])
			.map((key) => t(`page.${key}`))
	);
</script>

<div class="details">
	{#if chart}
		<section aria-labelledby="checks">
			<h3 id="checks">{t('page.checks', { regime: regimeName(chart.regime).toLowerCase() })}</h3>
			<ul class="checks">
				{#each checks as check (check.name)}
					<li class={{ against: !check.supports }}>
						<span class="mark" aria-hidden="true">{check.supports ? '✓' : '✗'}</span>
						<span>
							<b>{check.label}</b><span class="reader">: {check.supports ? '✓' : '✗'}</span>
							<br />{check.text}
						</span>
					</li>
				{/each}
			</ul>
			<p class="together">{combined(chart)}</p>
		</section>

		<section aria-labelledby="indicators">
			<h3 id="indicators">{t('page.indicators')}</h3>
			<dl>
				{#each notes as note (note.key)}
					<div>
						<dt>
							{note.label}
							<Info label={t('page.info', { name: note.label })}>
								<b>{note.label}.</b>
								{note.what}
							</Info>
						</dt>
						<dd>
							{#if note.value && !note.now.includes(note.value)}<b>{note.value}</b>{/if}
							{note.now}
						</dd>
					</div>
				{/each}
				{#if chart.candle}
					<div>
						<dt>{t('page.last_mark')}</dt>
						<dd><b>{candleName(chart.candle)}</b></dd>
					</div>
				{/if}
			</dl>
		</section>
	{/if}

	<section aria-labelledby="calendar">
		<h3 id="calendar">{t('page.calendar')}</h3>
		<dl>
			{#if analysis.volatility !== undefined}
				<div>
					<dt>{t('page.iv')}</dt>
					<dd><b>{formatPercent(analysis.volatility)}</b></dd>
				</div>
			{/if}
			{#if analysis.volatility_rank}
				<div>
					<dt>{t('page.iv_rank')}</dt>
					<dd>
						<b>
							{t('page.iv_rank_value', {
								value: formatShare(analysis.volatility_rank.value),
								sessions: analysis.volatility_rank.sessions
							})}
						</b>
					</dd>
				</div>
				<div>
					<dt>{t('page.iv_percentile')}</dt>
					<dd><b>{formatShare(analysis.volatility_rank.percentile)}</b></dd>
				</div>
			{/if}
			<div>
				<dt>{t('page.expiry')}</dt>
				<dd><b>{sessionsAway(analysis.calendar.sessions_to_expiry)}</b></dd>
			</div>
			{#if analysis.calendar.sessions_to_copom !== undefined}
				<div>
					<dt>{t('page.copom')}</dt>
					<dd><b>{sessionsAway(analysis.calendar.sessions_to_copom)}</b></dd>
				</div>
			{/if}
			{#if occasions.length}
				<div>
					<dt>{t('page.season')}</dt>
					<dd><b>{occasions.join(', ')}</b></dd>
				</div>
			{/if}
		</dl>
	</section>

	<details class="history">
		<summary>{t('page.history')}</summary>
		<!-- svelte-ignore a11y_no_noninteractive_tabindex -->
		<div class="scroll" role="region" aria-label={t('page.history')} tabindex="0">
			<table>
				<thead>
					<tr>
						<th>{t('page.session')}</th>
						<th class="number">{t('chart.open')}</th>
						<th class="number">{t('chart.high')}</th>
						<th class="number">{t('chart.low')}</th>
						<th class="number">{t('chart.close')}</th>
						<th class="number">{t('page.trades')}</th>
					</tr>
				</thead>
				<tbody>
					{#each bars.toReversed() as bar (bar.date)}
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

<style>
	.details {
		display: grid;
		grid-template-columns: repeat(auto-fit, minmax(min(100%, 30rem), 1fr));
		gap: 2rem 3rem;
		align-items: start;
	}
	section {
		display: grid;
		gap: 0.9rem;
	}
	.checks {
		display: grid;
		gap: 0.75rem;
		margin: 0;
		padding: 0;
		list-style: none;
	}
	.checks li {
		display: grid;
		grid-template-columns: 1.5rem 1fr;
		gap: 0.25rem;
	}
	.mark {
		color: var(--rise-text);
		font-weight: 700;
	}
	.against .mark {
		color: var(--fall-text);
	}
	.together {
		padding: 0.8rem 1rem;
		border-left: 4px solid var(--accent);
		background: var(--band);
		border-radius: 0 6px 6px 0;
	}
	dl {
		display: grid;
		grid-template-columns: 1fr;
		gap: 0.9rem;
		margin: 0;
	}
	dl div {
		display: grid;
		grid-template-columns: minmax(10rem, 14rem) 1fr;
		gap: 0.25rem 1.25rem;
	}
	dt {
		display: flex;
		align-items: start;
		gap: 0.4rem;
		color: var(--muted);
	}
	dd {
		margin: 0;
	}
	.history {
		grid-column: 1 / -1;
	}
	.history summary {
		color: var(--accent);
		cursor: pointer;
	}
	.history .scroll {
		max-height: 26rem;
		margin-top: 0.75rem;
	}
	table {
		width: 100%;
		border-collapse: collapse;
	}
	th,
	td {
		padding: 0.4rem 0.75rem;
		border-bottom: 1px solid var(--line);
	}
	.reader {
		position: absolute;
		clip-path: inset(50%);
	}
	@media (max-width: 40rem) {
		dl div {
			grid-template-columns: 1fr;
		}
	}
</style>
