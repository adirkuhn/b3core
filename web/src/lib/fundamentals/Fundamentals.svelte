<script lang="ts">
	import type { Schemas } from '#lib/api/client.ts';
	import {
		formatCompactMoney,
		formatDay,
		formatDecimal,
		formatPercent,
		formatPrice,
		formatWhole
	} from '#lib/i18n/format.ts';
	import { t } from '#lib/i18n/i18n.svelte.ts';
	import CriterionValue from '#lib/screener/CriterionValue.svelte';
	import ScoreBadge from '#lib/screener/ScoreBadge.svelte';
	import type { Criterion } from '#lib/screener/screener.ts';
	import HistoryChart from './HistoryChart.svelte';
	import { quarters, years, type Row } from './history.ts';

	type Props = { fundamentals: Schemas['Fundamentals'] };
	let { fundamentals: f }: Props = $props();
	const e = $derived(f.evaluation);

	// help is shown under the figure; a note only on hover, so that the cards keep one height.
	type Named = { name: string; help?: string; note?: string };
	type Card =
		| (Named & { kind: 'criterion'; criterion: Criterion })
		| (Named & { kind: 'figure'; value: number | undefined; format: 'percent' | 'times' });
	const cards = $derived<Card[]>([
		{ kind: 'criterion', criterion: 'dividend_yield', name: t('fund.dy5'), help: t('fund.dy5_help') },
		{ kind: 'figure', name: t('fund.dy12'), value: e.trailing_yield, format: 'percent' },
		{ kind: 'criterion', criterion: 'price_earnings', name: t('screener.criterion_price_earnings') },
		{
			kind: 'figure',
			name: t('fund.pe5'),
			value: e.price_earnings_5y,
			format: 'times',
			note: t('fund.pe5_help')
		},
		{ kind: 'figure', name: t('fund.pb'), value: e.price_to_book, format: 'times', note: t('fund.pb_help') },
		{ kind: 'criterion', criterion: 'return_on_equity', name: t('screener.criterion_return_on_equity') },
		{ kind: 'criterion', criterion: 'net_margin', name: t('screener.criterion_net_margin') },
		{ kind: 'criterion', criterion: 'net_debt_to_ebitda', name: t('screener.criterion_net_debt_to_ebitda') },
		{ kind: 'criterion', criterion: 'profit_growth', name: t('screener.criterion_profit_growth') },
		{
			kind: 'figure',
			name: t('fund.payout'),
			value: e.payout,
			format: 'percent',
			note: t('fund.payout_help')
		},
		{ kind: 'figure', name: t('fund.payout5'), value: e.payout_5y, format: 'percent' }
	]);
	const figure = (value: number | undefined, format: 'percent' | 'times') =>
		value === undefined
			? '—'
			: format === 'percent'
				? formatPercent(value)
				: t('screener.times', { n: formatDecimal(value) });

	type Measure = 'revenue' | 'income' | 'dividends' | 'margin' | 'payout';
	const measures: Measure[] = ['revenue', 'income', 'dividends', 'margin', 'payout'];
	const names: Record<Measure, () => string> = {
		revenue: () => t('fund.revenue'),
		income: () => t('fund.income'),
		dividends: () => t('fund.dividends'),
		margin: () => t('fund.margin'),
		payout: () => t('fund.payout_short')
	};
	let quarterly = $state(false);
	let measure = $state<Measure>('income');
	const fraction = (m: Measure) => m === 'margin' || m === 'payout';
	const show = (m: Measure, v: number | undefined) =>
		v === undefined ? t('fund.unknown') : fraction(m) ? formatPercent(v) : formatCompactMoney(v);
	const label = (r: Row) =>
		r.quarter
			? t('fund.quarter', { quarter: r.quarter, year: String(r.year % 100).padStart(2, '0') })
			: String(r.year);
	const rows = $derived(quarterly ? quarters(f.periods).slice(-20) : years(f.periods));
	const bars = $derived(
		rows.map((r) => ({ key: label(r), label: label(r), value: r[measure], text: show(measure, r[measure]) }))
	);
	const money = (n: number | undefined) => (n === undefined ? '—' : formatCompactMoney(n));
	const span = (p: Schemas['StatementPeriod']) => `${formatDay(p.start)} – ${formatDay(p.end)}`;
	const paid = (p: Schemas['StatementPeriod']) =>
		p.interest_on_equity === undefined || p.dividends === undefined
			? undefined
			: p.interest_on_equity + p.dividends;
</script>

<section class="fundamentals" aria-labelledby="fundamentals">
	<header>
		<h2 id="fundamentals">{t('fund.title')}</h2>
		<ScoreBadge evaluation={e} />
		{#if e.as_of}<p class="muted">{t('fund.as_of', { day: formatDay(e.as_of) })}</p>{/if}
		{#if f.company.basis === 'individual'}<p class="muted">{t('fund.individual')}</p>{/if}
		{#if f.next_release}<p class="muted">{t('fund.next_release', { day: formatDay(f.next_release) })}</p>{/if}
	</header>

	{#if e.flags.length}
		<ul class="flags">
			{#each e.flags as flag (flag)}<li>{t(`fund.flag.${flag}`)}</li>{/each}
		</ul>
	{/if}

	<dl class="cards">
		{#each cards as card (card.name)}
			<div class="card" title={card.help ?? card.note}>
				<dt>{card.name}</dt>
				<dd>
					{#if card.kind === 'criterion'}
						<CriterionValue criterion={card.criterion} result={e.criteria[card.criterion]} />
					{:else}
						{figure(card.value, card.format)}
					{/if}
				</dd>
				{#if card.help}<dd class="help">{card.help}</dd>{/if}
			</div>
		{/each}
	</dl>

	<div class="history">
		<div class="bar">
			<h3>{t('fund.history')}</h3>
			<div class="switch" role="group" aria-label={t('fund.history')}>
				<button type="button" aria-pressed={!quarterly} onclick={() => (quarterly = false)}>
					{t('fund.yearly')}
				</button>
				<button type="button" aria-pressed={quarterly} onclick={() => (quarterly = true)}>
					{t('fund.quarterly')}
				</button>
			</div>
			<label>
				<span class="reader">{t('fund.measure')}</span>
				<select bind:value={measure}>
					{#each measures as m (m)}<option value={m}>{names[m]()}</option>{/each}
				</select>
			</label>
		</div>
		{#if rows.length}
			<HistoryChart {bars} label={t('fund.chart_label', { measure: names[measure]() })} />
			<!-- svelte-ignore a11y_no_noninteractive_tabindex -->
			<div class="scroll" role="region" aria-label={t('fund.history')} tabindex="0">
				<table>
					<thead>
						<tr>
							<th>{t('fund.period')}</th>
							{#each rows as r (label(r))}<th class="number">{label(r)}</th>{/each}
						</tr>
					</thead>
					<tbody>
						{#each measures as m (m)}
							<tr>
								<th scope="row">{names[m]()}</th>
								{#each rows as r (label(r))}<td class="number">{show(m, r[m])}</td>{/each}
							</tr>
						{/each}
					</tbody>
				</table>
			</div>
		{:else}
			<p class="muted">{t('fund.no_history')}</p>
		{/if}
	</div>

	<details>
		<summary>{t('fund.all_statements')}</summary>
		<!-- svelte-ignore a11y_no_noninteractive_tabindex -->
		<div class="scroll" role="region" aria-label={t('fund.all_statements')} tabindex="0">
			<table>
				<thead>
					<tr>
						<th>{t('screener.period')}</th>
						<th class="number">{t('screener.revenue')}</th>
						<th class="number">{t('screener.ebit')}</th>
						<th class="number">{t('screener.net_income')}</th>
						<th class="number">{t('screener.controller_income')}</th>
						<th class="number">{t('screener.d_and_a')}</th>
						<th class="number">{t('screener.payout')}</th>
						<th class="number">{t('screener.eps')}</th>
					</tr>
				</thead>
				<tbody>
					{#each f.periods as p (`${p.start}/${p.end}`)}
						<tr>
							<th scope="row" class="day">{span(p)}</th>
							<td class="number">{money(p.revenue)}</td>
							<td class="number">{money(p.ebit)}</td>
							<td class="number">{money(p.net_income)}</td>
							<td class="number">{money(p.controller_income)}</td>
							<td class="number">{money(p.d_and_a)}</td>
							<td class="number">{money(paid(p))}</td>
							<td class="number">{p.eps === undefined ? '—' : formatPrice(p.eps)}</td>
						</tr>
					{/each}
				</tbody>
			</table>
		</div>
		<div class="sheets">
			{#if f.balance}
				<section>
					<h3>{t('screener.balance', { day: formatDay(f.balance.end) })}</h3>
					<dl class="pairs">
						{#if !f.company.financial}
							<dt>{t('screener.cash')}</dt>
							<dd>{money(f.balance.cash)}</dd>
							<dt>{t('screener.investments')}</dt>
							<dd>{money(f.balance.investments)}</dd>
							<dt>{t('screener.short_debt')}</dt>
							<dd>{money(f.balance.short_debt)}</dd>
							<dt>{t('screener.long_debt')}</dt>
							<dd>{money(f.balance.long_debt)}</dd>
						{/if}
						<dt>{t('screener.equity')}</dt>
						<dd>{money(f.balance.equity)}</dd>
						<dt>{t('screener.minority')}</dt>
						<dd>{money(f.balance.minority)}</dd>
					</dl>
				</section>
			{/if}
			{#if f.shares}
				<section>
					<h3>{t('screener.shares', { day: formatDay(f.shares.end) })}</h3>
					<dl class="pairs">
						<dt>{t('screener.ordinary')}</dt>
						<dd>{formatWhole(f.shares.ordinary)}</dd>
						<dt>{t('screener.preferred')}</dt>
						<dd>{formatWhole(f.shares.preferred)}</dd>
					</dl>
					{#if !f.shares.verified}<p class="muted">{t('screener.shares_unverified')}</p>{/if}
					{#if f.shares.split}<p class="muted">{t('screener.shares_split')}</p>{/if}
					{#if f.shares.jump}<p class="muted">{t('screener.shares_jump')}</p>{/if}
				</section>
			{/if}
		</div>
		{#if f.company.activity}<p class="muted">{f.company.activity}</p>{/if}
	</details>
	<p class="muted small">{t('screener.source', { cnpj: f.company.cnpj })} {t('screener.not_advice')}</p>
</section>

<style>
	.fundamentals {
		display: grid;
		gap: 1.25rem;
	}
	header {
		display: flex;
		flex-wrap: wrap;
		align-items: center;
		gap: 0.5rem 1rem;
	}
	header p {
		flex-basis: 100%;
		margin: 0;
	}
	.muted,
	.help {
		color: var(--muted);
	}
	.flags {
		display: grid;
		gap: 0.4rem;
		margin: 0;
		padding: 0.75rem 1rem 0.75rem 2rem;
		border-left: 4px solid var(--warn);
		border-radius: var(--radius);
		background: var(--warn-tint);
	}
	.cards {
		display: grid;
		grid-template-columns: repeat(auto-fill, minmax(min(100%, 9.5rem), 1fr));
		gap: 0.75rem;
		margin: 0;
	}
	.card {
		display: grid;
		align-content: start;
		gap: 0.2rem;
		padding: 0.75rem 0.9rem;
		border: 1px solid var(--line);
		border-radius: var(--radius);
		background: var(--surface);
	}
	dt {
		color: var(--muted);
		font-size: 0.85rem;
	}
	dd {
		margin: 0;
		font-size: 1.25rem;
		font-weight: 650;
	}
	dd.help {
		font-size: 0.75rem;
		font-weight: 400;
		line-height: 1.35;
	}
	.history {
		display: grid;
		gap: 0.75rem;
		padding: 1rem;
		border: 1px solid var(--line);
		border-radius: var(--radius);
		background: var(--surface);
	}
	.bar {
		display: flex;
		flex-wrap: wrap;
		align-items: center;
		gap: 0.5rem 1rem;
	}
	h3 {
		margin: 0 auto 0 0;
		font-size: 1.05rem;
	}
	.switch {
		display: flex;
	}
	.switch button {
		border-radius: 0;
	}
	.switch button:first-child {
		border-radius: var(--radius) 0 0 var(--radius);
	}
	.switch button:last-child {
		border-radius: 0 var(--radius) var(--radius) 0;
	}
	select {
		width: auto;
	}
	.scroll {
		overflow-x: auto;
	}
	table {
		font-size: 0.85rem;
	}
	.number {
		text-align: right;
		white-space: nowrap;
	}
	.day {
		white-space: nowrap;
		font-weight: 400;
	}
	details {
		display: grid;
		gap: 1rem;
	}
	.sheets {
		display: grid;
		grid-template-columns: repeat(auto-fit, minmax(16rem, 1fr));
		gap: 1rem 2rem;
		margin-top: 1rem;
	}
	.pairs {
		display: grid;
		grid-template-columns: auto auto;
		justify-content: start;
		gap: 0.2rem 1.5rem;
	}
	.pairs dd {
		font-size: 0.95rem;
		font-weight: 600;
		text-align: right;
	}
	.small {
		font-size: 0.85rem;
	}
	summary {
		cursor: pointer;
		color: var(--accent);
	}
</style>
