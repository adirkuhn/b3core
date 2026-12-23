<script lang="ts">
	import { afterNavigate, goto } from '$app/navigation';
	import { page } from '$app/state';
	import Pager from '#lib/components/Pager.svelte';
	import {
		formatCompactMoney,
		formatDay,
		formatDecimal,
		formatPercent,
		formatPrice
	} from '#lib/i18n/format.ts';
	import { i18n, t } from '#lib/i18n/i18n.svelte.ts';
	import CriterionValue from '#lib/screener/CriterionValue.svelte';
	import ScoreBadge from '#lib/screener/ScoreBadge.svelte';
	import {
		choices,
		criteria,
		fractions,
		fromQuery,
		limits,
		limitsOf,
		presetOf,
		presets,
		shown,
		sorts,
		toQuery,
		type Choice,
		type Filters,
		type Limit,
		type Mode,
		type Preset
	} from '#lib/screener/screener.ts';
	import type { PageProps } from './$types';

	let { data }: PageProps = $props();
	// The settings, without the limits of this screen: what the form calls default.
	const th = $derived(data.page.defaults);
	const decimal = $derived(i18n.locale === 'pt-BR' ? ',' : '.');
	const settingOf = (l: Limit) => limits.find(([field]) => field === l)!;
	/** The form with the settings written in the limits left blank, so that every value in force shows. */
	function filled(query: Pick<URLSearchParams, 'get'>): Filters {
		const f = fromQuery(query, decimal);
		for (const [field, name, unit] of limits) if (f[field] === '') f[field] = shown(th[name], unit, decimal);
		return f;
	}
	let filters: Filters = $state(filled(page.url.searchParams));
	// The form follows the address, also after the clear link, a preset or going back.
	afterNavigate(() => (filters = filled(page.url.searchParams)));
	const isDefault = (l: Limit) => {
		const [, name, unit] = settingOf(l);
		return Number(filters[l].replace(',', '.')) === Number((th[name] / unit).toPrecision(12));
	};
	const active = $derived(choices(page.url.searchParams, th));
	const preset = $derived(presetOf(page.url.searchParams));
	const ignored = $derived(
		new Set(criteria.filter((c) => fromQuery(page.url.searchParams).modes[c] === 'ignored'))
	);
	const modes: Mode[] = ['required', 'scored', 'ignored'];
	// Phones start with the panel closed, so that the results come first.
	let open = $state(!globalThis.matchMedia?.('(max-width: 40rem)').matches);

	function screen(event: SubmitEvent) {
		event.preventDefault();
		const query = toQuery(filters, th).toString();
		return goto(query ? `?${query}` : page.url.pathname, { reset: false });
	}

	const value = (l: Limit, n: number) =>
		fractions.has(limitCriterion(l)) ? formatPercent(n) : formatDecimal(n);
	const limitCriterion = (l: Limit) => criteria.find((c) => limitsOf[c].includes(l))!;
	function describe(c: Choice): string {
		switch (c.kind) {
			case 'sector':
				return t('screener.choice_sector', { sector: c.sector });
			case 'liquidity':
				return t('screener.choice_liquidity', { amount: formatCompactMoney(c.value) });
			case 'ignored':
				return t('screener.choice_ignored', { criterion: t(`screener.criterion_${c.criterion}`) });
			case 'min_score':
				return t(`screener.choice_min_score_${c.score}`);
			case 'sort':
				return t('screener.choice_sort', { sort: t(`screener.sort_${c.sort}`) });
			case 'limit': {
				const [first, last = first] = [c.limits[0], c.limits[c.limits.length - 1]];
				const rule = t(`screener.choice_rule_${c.criterion}`, {
					min: first ? value(...first) : '',
					max: last ? value(...last) : ''
				});
				const text = `${t(`screener.criterion_${c.criterion}`)} ${rule}`;
				return c.mode === 'required' ? t('screener.choice_required', { rule: text }) : text;
			}
		}
	}
</script>

<svelte:head><title>{t('screener.title')} | b3core</title></svelte:head>

<h1>{t('screener.title')}</h1>
<p class="intro">{t('screener.intro')}</p>

<nav class="presets" aria-label={t('screener.presets')}>
	<span class="hint">{t('screener.presets')}</span>
	{#each Object.keys(presets) as Preset[] as p (p)}
		<a
			href="?{presets[p]}"
			aria-current={preset === p ? 'true' : undefined}
			title={t(`screener.preset_${p}_help`)}
		>
			{t(`screener.preset_${p}`)}
		</a>
	{/each}
</nav>

<details class="panel" bind:open>
	<summary>
		<strong>{t('screener.criteria')}</strong>
		{#if active.length}
			<ul class="chips" aria-label={t('screener.active')}>
				{#each active as c, i (i)}<li class={c.kind === 'limit' && c.mode === 'required' ? 'required' : ''}>
						{describe(c)}
					</li>{/each}
			</ul>
		{:else}
			<span class="hint">{t('screener.no_changes')}</span>
		{/if}
	</summary>
	<form onsubmit={screen} aria-label={t('screener.filters')}>
		<div class="row">
			<label>
				{t('screener.sector')}
				<select bind:value={filters.sector}>
					<option value="">{t('screener.all_sectors')}</option>
					{#each data.page.sectors as s (s)}<option value={s}>{s}</option>{/each}
					{#if filters.sector && !data.page.sectors.includes(filters.sector)}
						<option value={filters.sector}>{filters.sector}</option>
					{/if}
				</select>
			</label>
			<div class="labelled">
				<label for="min-liquidity">{t('screener.min_liquidity')}</label>
				<span class="field">
					<input id="min-liquidity" inputmode="decimal" bind:value={filters.minLiquidity} />
					<span class="unit">{t('screener.unit_million')}</span>
					{#if isDefault('minLiquidity')}<span class="default">{t('screener.default')}</span>{/if}
				</span>
			</div>
		</div>

		<table class="criteria">
			<thead>
				<tr>
					<th scope="col">{t('screener.criterion')}</th>
					<th scope="col">{t('screener.limit')}</th>
					<th scope="col">{t('screener.mode')}</th>
				</tr>
			</thead>
			<tbody>
				{#each criteria as c (c)}
					<tr class={filters.modes[c]}>
						<th scope="row">{t(`screener.criterion_${c}`)}</th>
						<td>
							<span class="limits">
								{#each limitsOf[c] as l (l)}
									<label class="field">
										<span class="prefix">{t(`screener.limit_${l}`)}</span>
										<input
											inputmode="decimal"
											bind:value={filters[l]}
											disabled={filters.modes[c] === 'ignored'}
											aria-label={`${t(`screener.criterion_${c}`)} ${t(`screener.limit_${l}`)}`}
										/>
										<span class="unit">{fractions.has(c) ? '%' : '×'}</span>
									</label>
								{/each}
								{#if limitsOf[c].every(isDefault)}<span class="default">{t('screener.default')}</span>{/if}
							</span>
						</td>
						<td>
							<fieldset class="modes">
								<legend class="reader">
									{t('screener.mode_of', { criterion: t(`screener.criterion_${c}`) })}
								</legend>
								{#each modes as m (m)}
									<label>
										<input type="radio" name="mode-{c}" value={m} bind:group={filters.modes[c]} />
										<span>{t(`screener.mode_${m}`)}</span>
									</label>
								{/each}
							</fieldset>
						</td>
					</tr>
				{/each}
			</tbody>
		</table>

		<div class="row">
			<label>
				{t('screener.min_score')}
				<select bind:value={filters.minScore}>
					<option value="">{t('screener.min_score_any')}</option>
					<option value="fair">{t('screener.min_score_fair')}</option>
					<option value="good">{t('screener.min_score_good')}</option>
				</select>
			</label>
			<label>
				{t('screener.sort')}
				<select bind:value={filters.sort}>
					{#each sorts as s (s)}<option value={s === 'rank' ? '' : s}>
							{t(`screener.sort_${s}`)}
						</option>{/each}
				</select>
			</label>
			<div class="actions">
				<button type="submit">{t('screener.apply')}</button>
				{#if page.url.search}<a href={page.url.pathname}>{t('screener.reset')}</a>{/if}
			</div>
		</div>
		<p class="hint">{t('screener.thresholds', { sessions: th.liquidity_sessions })}</p>
	</form>
</details>

{#if data.page.items.length}
	<p class="hint">
		{t('screener.count', { n: data.page.total })}
		{#if data.page.unknown_left_out}{t('screener.unknown_left_out', { n: data.page.unknown_left_out })}{/if}
	</p>
	<table class="results">
		<thead>
			<tr>
				<th class="number">{t('screener.position')}</th>
				<th>{t('screener.share')}</th>
				<th class="number">{t('screener.close')}</th>
				<th>{t('screener.score')}</th>
				{#each criteria as c (c)}
					<th class={['number', ignored.has(c) && 'ignored']}>
						{t(`screener.criterion_${c}`)}
						{#if ignored.has(c)}<small>{t('screener.ignored')}</small>{/if}
					</th>
				{/each}
				<th class="number">{t('screener.rank')}</th>
			</tr>
		</thead>
		<tbody>
			{#each data.page.items as row (row.ticker)}
				<tr>
					<td class="number position">{row.position}</td>
					<th scope="row">
						<a href="/screener/{row.ticker}">{row.ticker}</a>
						<small>{row.company.name}</small>
						<small>{row.company.sector}</small>
					</th>
					<td class="number" data-label={t('screener.close')}>
						{formatPrice(row.close)}
						<small>{t('screener.delayed', { day: formatDay(row.close_day) })}</small>
						<small>{t('screener.traded', { amount: formatCompactMoney(row.liquidity) })}</small>
					</td>
					<td data-label={t('screener.score')}><ScoreBadge evaluation={row.evaluation} /></td>
					{#each criteria as c (c)}
						<td class={['number', ignored.has(c) && 'ignored']} data-label={t(`screener.criterion_${c}`)}>
							<CriterionValue criterion={c} result={row.evaluation.criteria[c]} />
						</td>
					{/each}
					<td class="number" data-label={t('screener.rank')}>{t('screener.rank_sum', { rank: row.rank })}</td>
				</tr>
			{/each}
		</tbody>
	</table>
	<Pager next={data.page.next_cursor} />
{:else if data.page.sectors.length || page.url.search}
	<p>{t('screener.empty')}</p>
	{#if data.page.unknown_left_out}<p class="hint">
			{t('screener.unknown_left_out', { n: data.page.unknown_left_out })}
		</p>{/if}
{:else}
	<p>{t('screener.no_data')}</p>
{/if}
<p class="intro hint">{t('screener.not_advice')}</p>

<style>
	.intro {
		max-width: 70ch;
	}
	.hint,
	small {
		color: var(--muted);
		font-size: 0.85rem;
	}
	small {
		display: block;
		font-weight: normal;
	}
	.reader {
		position: absolute;
		width: 1px;
		height: 1px;
		overflow: hidden;
		clip-path: inset(50%);
	}
	.presets {
		display: flex;
		flex-wrap: wrap;
		gap: 0.5rem 1rem;
		align-items: baseline;
		margin: 1rem 0;
	}
	.presets a[aria-current] {
		font-weight: 600;
		text-decoration-thickness: 2px;
	}
	.panel {
		border: 1px solid var(--line);
		border-radius: 6px;
		margin-bottom: 1.5rem;
	}
	.panel > summary {
		display: flex;
		flex-wrap: wrap;
		gap: 0.5rem 1rem;
		align-items: baseline;
		padding: 0.75rem 1rem;
		cursor: pointer;
	}
	.chips {
		display: flex;
		flex-wrap: wrap;
		gap: 0.4rem;
		margin: 0;
		padding: 0;
		list-style: none;
		font-size: 0.85rem;
	}
	.chips li {
		padding: 0.1rem 0.5rem;
		border: 1px solid var(--line);
		border-radius: 999px;
	}
	.chips li.required {
		border-color: var(--ink);
		font-weight: 600;
	}
	form {
		display: grid;
		gap: 1rem;
		padding: 0 1rem 1rem;
	}
	.row {
		display: flex;
		flex-wrap: wrap;
		gap: 0.75rem 1.5rem;
		align-items: end;
	}
	label,
	.labelled {
		display: grid;
		gap: 0.25rem;
		font-size: 0.9rem;
	}
	.field {
		display: inline-flex;
		gap: 0.35rem;
		align-items: center;
	}
	.field input {
		width: 5.5rem;
		text-align: right;
		font-variant-numeric: tabular-nums;
	}
	.prefix,
	.unit {
		color: var(--muted);
		font-size: 0.85rem;
	}
	.limits {
		display: flex;
		flex-wrap: wrap;
		gap: 0.5rem 1rem;
		align-items: center;
	}
	.default {
		color: var(--muted);
		font-size: 0.75rem;
		padding: 0 0.4rem;
		border: 1px dashed var(--line);
		border-radius: 999px;
	}
	.modes {
		display: inline-flex;
		border: 1px solid var(--line);
		border-radius: 6px;
		padding: 0;
		margin: 0;
		overflow: hidden;
	}
	.modes label {
		display: block;
		position: relative;
	}
	.modes input {
		position: absolute;
		opacity: 0;
		inset: 0;
		cursor: pointer;
	}
	.modes span {
		display: block;
		padding: 0.3rem 0.65rem;
		font-size: 0.85rem;
		border-left: 1px solid var(--line);
	}
	.modes label:first-of-type span {
		border-left: 0;
	}
	.modes input:checked + span {
		background: var(--ink);
		color: var(--surface);
	}
	.modes input:focus-visible + span {
		outline: 2px solid var(--accent);
		outline-offset: -2px;
	}
	.criteria tr.ignored th,
	.criteria tr.ignored .limits,
	.results .ignored {
		opacity: 0.45;
	}
	.actions {
		display: flex;
		gap: 1rem;
		align-items: center;
	}
	form .hint {
		margin: 0;
	}
	table {
		width: 100%;
		border-collapse: collapse;
	}
	th,
	td {
		padding: 0.45rem 0.6rem;
		text-align: left;
		font-weight: normal;
		vertical-align: top;
		border-bottom: 1px solid var(--line);
	}
	.criteria td,
	.criteria th {
		vertical-align: middle;
	}
	thead th {
		color: var(--muted);
		font-size: 0.85rem;
	}
	th[scope='row'] a {
		font-weight: 600;
	}
	.number {
		text-align: right;
		font-variant-numeric: tabular-nums;
	}
	.position {
		color: var(--muted);
	}
	/* The criteria stack on a phone: name, then limits, then how it counts. */
	@media (max-width: 40rem) {
		.criteria thead {
			position: absolute;
			width: 1px;
			height: 1px;
			overflow: hidden;
			clip-path: inset(50%);
		}
		.criteria tr {
			display: grid;
			gap: 0.4rem;
			padding: 0.6rem 0;
			border-bottom: 1px solid var(--line);
		}
		.criteria th,
		.criteria td {
			border: 0;
			padding: 0;
		}
		.criteria th {
			font-weight: 600;
		}
	}
	/* Twelve columns do not fit a phone: each share becomes a card. */
	@media (max-width: 64rem) {
		.results thead {
			position: absolute;
			width: 1px;
			height: 1px;
			overflow: hidden;
			clip-path: inset(50%);
		}
		.results tr {
			display: grid;
			grid-template-columns: repeat(auto-fill, minmax(9rem, 1fr));
			gap: 0.5rem 1rem;
			padding: 0.75rem 0;
			border-bottom: 1px solid var(--line);
		}
		.results th,
		.results td,
		.results .number {
			border: 0;
			padding: 0;
			text-align: left;
		}
		.results .position {
			display: none;
		}
		.results th[scope='row'] {
			grid-column: 1 / -1;
		}
		.results td[data-label]::before {
			content: attr(data-label);
			display: block;
			color: var(--muted);
			font-size: 0.8rem;
		}
	}
</style>
