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
	import { criteria, type Criterion } from '#lib/screener/screener.ts';
	import type { PageProps } from './$types';

	let { data }: PageProps = $props();
	const f = $derived(data.fundamentals);
	const th = $derived(f.thresholds);

	function rule(c: Criterion): string {
		const pct = formatPercent;
		switch (c) {
			case 'dividend_yield':
				return t('screener.rule_dividend_yield', { min: pct(th.min_dividend_yield) });
			case 'price_earnings':
				return t('screener.rule_price_earnings', {
					min: formatDecimal(th.min_price_earnings),
					max: formatDecimal(th.max_price_earnings)
				});
			case 'return_on_equity':
				return t('screener.rule_return_on_equity', { min: pct(th.min_return_on_equity) });
			case 'net_margin':
				return t('screener.rule_net_margin', { min: pct(th.min_net_margin) });
			case 'net_debt_to_ebitda':
				return t('screener.rule_net_debt_to_ebitda', { max: formatDecimal(th.max_net_debt_to_ebitda) });
			case 'profit_growth':
				return t('screener.rule_profit_growth', { min: pct(0), years: th.growth_years });
		}
	}
	const amount = (n: number) => formatCompactMoney(n);
	// Figures of the statement of value added are absent where it was not filed.
	const known = (n: number | undefined) => (n === undefined ? '–' : amount(n));
	const payout = (p: Schemas['StatementPeriod']) =>
		p.interest_on_equity === undefined || p.dividends === undefined
			? undefined
			: p.interest_on_equity + p.dividends;
	const span = (p: Schemas['StatementPeriod']) => `${formatDay(p.start)} – ${formatDay(p.end)}`;
	const rows = $derived([
		...(f.trailing ? [{ label: t('screener.trailing'), period: f.trailing, key: 'ttm' }] : []),
		...f.periods.map((p) => ({ label: span(p), period: p, key: `${p.start}/${p.end}` }))
	]);
</script>

<svelte:head><title>{t('screener.company_title', { ticker: data.ticker })} | b3core</title></svelte:head>

<p><a href="/screener">{t('screener.back')}</a></p>
<h1>{t('screener.company_title', { ticker: data.ticker })}</h1>
<p class="lead">
	<strong>{f.company.name}</strong>
	<span class="hint">{f.company.sector}</span>
</p>
{#if f.company.basis === 'individual'}<p class="intro hint">{t('screener.individual')}</p>{/if}
{#if f.company.activity}<p class="intro hint">{f.company.activity}</p>{/if}

<div class="summary">
	<ScoreBadge evaluation={f.evaluation} />
	{#if f.evaluation.as_of}<span class="hint">
			{t('screener.as_of', { day: formatDay(f.evaluation.as_of) })}
		</span>{/if}
	{#if f.evaluation.market_cap !== undefined}
		<span>{t('screener.market_cap')}: {amount(f.evaluation.market_cap)}</span>
	{/if}
</div>

<h2>{t('screener.criteria')}</h2>
<table class="criteria">
	<thead>
		<tr>
			<th>{t('screener.criterion')}</th>
			<th class="number">{t('screener.value')}</th>
			<th>{t('screener.rule')}</th>
		</tr>
	</thead>
	<tbody>
		{#each criteria as c (c)}
			<tr>
				<th scope="row">{t(`screener.criterion_${c}`)}</th>
				<td class="number"><CriterionValue criterion={c} result={f.evaluation.criteria[c]} /></td>
				<td class="hint">
					{f.evaluation.criteria[c].status === 'not_applicable'
						? t('screener.status_not_applicable')
						: rule(c)}
				</td>
			</tr>
		{/each}
	</tbody>
</table>

<h2>{t('screener.tickers')}</h2>
<ul class="tickers">
	{#each f.tickers as s (s.ticker)}
		<li>
			<a href="/assets/{s.ticker}">{s.ticker}</a>
			<span class="hint">{s.class === 'ON' ? t('screener.ordinary') : t('screener.preferred')}</span>
			{#if s.close !== undefined && s.close_day}
				{formatPrice(s.close)}
				<span class="hint">{t('screener.delayed', { day: formatDay(s.close_day) })}</span>
			{/if}
		</li>
	{/each}
</ul>

<h2>{t('screener.periods')}</h2>
<!-- svelte-ignore a11y_no_noninteractive_tabindex -->
<div class="scroll" role="region" aria-label={t('screener.periods')} tabindex="0">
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
			{#each rows as r (r.key)}
				<tr class={{ ttm: r.key === 'ttm' }}>
					<th scope="row" class="day">{r.label}</th>
					<td class="number">{amount(r.period.revenue)}</td>
					<td class="number">{amount(r.period.ebit)}</td>
					<td class="number">{amount(r.period.net_income)}</td>
					<td class="number">{amount(r.period.controller_income)}</td>
					<td class="number">{known(r.period.d_and_a)}</td>
					<td class="number">{known(payout(r.period))}</td>
					<td class="number">{r.period.eps === undefined ? '–' : formatPrice(r.period.eps)}</td>
				</tr>
			{/each}
		</tbody>
	</table>
</div>

<div class="sheets">
	{#if f.balance}
		<section>
			<h2>{t('screener.balance', { day: formatDay(f.balance.end) })}</h2>
			<dl>
				{#if !f.company.financial}
					<dt>{t('screener.cash')}</dt>
					<dd>{amount(f.balance.cash)}</dd>
					<dt>{t('screener.investments')}</dt>
					<dd>{amount(f.balance.investments)}</dd>
					<dt>{t('screener.short_debt')}</dt>
					<dd>{amount(f.balance.short_debt)}</dd>
					<dt>{t('screener.long_debt')}</dt>
					<dd>{amount(f.balance.long_debt)}</dd>
				{/if}
				<dt>{t('screener.equity')}</dt>
				<dd>{amount(f.balance.equity)}</dd>
				<dt>{t('screener.minority')}</dt>
				<dd>{amount(f.balance.minority)}</dd>
			</dl>
		</section>
	{/if}
	{#if f.shares}
		<section>
			<h2>{t('screener.shares', { day: formatDay(f.shares.end) })}</h2>
			<dl>
				<dt>{t('screener.ordinary')}</dt>
				<dd>{formatWhole(f.shares.ordinary)}</dd>
				<dt>{t('screener.preferred')}</dt>
				<dd>{formatWhole(f.shares.preferred)}</dd>
			</dl>
			{#if !f.shares.verified}<p class="hint">{t('screener.shares_unverified')}</p>{/if}
			{#if f.shares.split}<p class="hint">{t('screener.shares_split')}</p>{/if}
			{#if f.shares.jump}<p class="hint">{t('screener.shares_jump')}</p>{/if}
		</section>
	{/if}
</div>

<p class="intro hint">{t('screener.source', { cnpj: f.company.cnpj })}</p>
<p class="intro hint">{t('screener.not_advice')}</p>

<style>
	.intro {
		max-width: 70ch;
	}
	.hint {
		color: var(--muted);
		font-size: 0.9rem;
	}
	.lead {
		display: flex;
		flex-wrap: wrap;
		gap: 0.5rem 1rem;
		align-items: baseline;
	}
	.summary {
		display: flex;
		flex-wrap: wrap;
		gap: 0.5rem 1.5rem;
		align-items: center;
	}
	table {
		border-collapse: collapse;
		width: 100%;
	}
	.criteria {
		max-width: 44rem;
	}
	th,
	td {
		padding: 0.45rem 0.75rem 0.45rem 0;
		text-align: left;
		font-weight: normal;
		border-bottom: 1px solid var(--line);
	}
	thead th {
		color: var(--muted);
		font-size: 0.85rem;
	}
	.number {
		text-align: right;
		font-variant-numeric: tabular-nums;
	}
	.day {
		white-space: nowrap;
	}
	.ttm th,
	.ttm td {
		font-weight: 600;
	}
	.tickers {
		list-style: none;
		padding: 0;
		display: flex;
		flex-wrap: wrap;
		gap: 0.5rem 2rem;
	}
	.tickers a {
		font-weight: 600;
	}
	.sheets {
		display: grid;
		grid-template-columns: repeat(auto-fit, minmax(16rem, 1fr));
		gap: 1rem 2rem;
	}
	.sheets h2 {
		margin-bottom: 0.5rem;
	}
	dl {
		margin: 0;
		display: grid;
		grid-template-columns: 1fr auto;
		gap: 0.35rem 1rem;
		max-width: 24rem;
	}
	dd {
		margin: 0;
		text-align: right;
		font-variant-numeric: tabular-nums;
	}
</style>
