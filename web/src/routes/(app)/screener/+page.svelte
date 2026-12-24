<script lang="ts">
	import { afterNavigate, goto } from '$app/navigation';
	import { page } from '$app/state';
	import Pager from '#lib/components/Pager.svelte';
	import {
		formatChange,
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
		sortedBy,
		sorts,
		toQuery,
		without,
		type Choice,
		type Criterion,
		type Filters,
		type Limit,
		type Mode,
		type Preset,
		type Sort
	} from '#lib/screener/screener.ts';
	import type { Schemas } from '#lib/api/client.ts';
	import { sparkline } from '#lib/market/workspace.ts';
	import { chooseColumns, columns, columnsKey, sortOf, toggled, type Column } from '#lib/screener/columns.ts';
	import type { PageProps } from './$types';

	let { data }: PageProps = $props();

	// Which columns show is a choice of this browser, like the language.
	function storedColumns(): string | null {
		try {
			return globalThis.localStorage?.getItem(columnsKey) ?? null;
		} catch {
			return null;
		}
	}
	let shownColumns = $state<Column[]>(chooseColumns(storedColumns()));
	function toggleColumn(c: Column) {
		shownColumns = toggled(shownColumns, c);
		try {
			globalThis.localStorage?.setItem(columnsKey, JSON.stringify(shownColumns));
		} catch {
			// Without storage the choice lasts the visit.
		}
	}
	const isCriterion = (c: Column): c is Criterion => (criteria as readonly string[]).includes(c);
	const columnName = (c: Column) =>
		isCriterion(c) ? t(`screener.criterion_${c}`) : t(`screener.column_${c}`);
	const direction = (change: number | undefined) =>
		change === undefined || change === 0 ? '' : change > 0 ? 'rise' : 'fall';
	const trendOf = (closes: number[]) => direction((closes.at(-1) ?? 0) - (closes[0] ?? 0));
	// Most shares close on the same day: it is told once, and a share of another day in its row.
	const closeDay = $derived.by(() => {
		const count = new Map<string, number>();
		for (const r of data.page.items) count.set(r.close_day, (count.get(r.close_day) ?? 0) + 1);
		return [...count].sort((a, b) => b[1] - a[1])[0]?.[0];
	});
	const percentOr = (v: number | undefined) => (v === undefined ? '—' : formatPercent(v));
	const warning = (e: Schemas['Evaluation']) =>
		e.flags.includes('dividend_may_not_repeat')
			? t('fund.flag.dividend_may_not_repeat')
			: e.flags.includes('short_history')
				? t('fund.flag.short_history')
				: undefined;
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
	// The criteria wait in a drawer, so that the results come first.
	let drawer = $state<HTMLDialogElement>();
	const openDrawer = () => drawer?.showModal?.();
	const closeDrawer = () => drawer?.close?.();
	// The changed limits and modes, without sector and traded value, which the bar shows.
	const inDrawer = $derived(active.filter((c) => c.kind !== 'sector' && c.kind !== 'liquidity').length);

	function screen(event: SubmitEvent) {
		event.preventDefault();
		closeDrawer();
		const query = toQuery(filters, th).toString();
		return goto(query ? `?${query}` : page.url.pathname, { reset: false });
	}
	const link = (query: URLSearchParams) => (query.size ? `?${query}` : page.url.pathname);

	// Lower is better for these orders; the API sorts each the better first.
	const ascending = new Set<Sort>(['rank', 'price_earnings', 'net_debt_to_ebitda']);
	const sort = $derived(fromQuery(page.url.searchParams).sort || 'rank');
	const ariaSort = (s: Sort) => (sort === s ? (ascending.has(s) ? 'ascending' : 'descending') : undefined);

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

{#snippet head(c: Column, by: Sort | undefined)}
	<th
		scope="col"
		class={[c !== 'score' && c !== 'trend' && 'number', isCriterion(c) && ignored.has(c) && 'ignored']}
		aria-sort={by ? ariaSort(by) : undefined}
	>
		{#if by}
			<a href={link(sortedBy(page.url.searchParams, by))} data-sveltekit-reset="false">{columnName(c)}</a>
		{:else}
			{columnName(c)}
		{/if}
		{#if isCriterion(c) && ignored.has(c)}<small>{t('screener.ignored')}</small>{/if}
	</th>
{/snippet}

{#snippet cell(c: Column, row: Schemas['ScreenerRow'], e: Schemas['Evaluation'])}
	{#if c === 'change'}
		<td class={['number', direction(row.change)]} data-label={columnName(c)}>
			{row.change === undefined ? '—' : formatChange(row.change)}
		</td>
	{:else if c === 'trend'}
		<td class="trend" data-label={columnName(c)}>
			{#if (row.closes?.length ?? 0) > 1}
				<svg viewBox="0 0 64 20" width="64" height="20" aria-hidden="true">
					<polyline points={sparkline(row.closes ?? [], 64, 20)} class={trendOf(row.closes ?? [])} />
				</svg>
			{/if}
		</td>
	{:else if c === 'score'}
		<td data-label={columnName(c)}><ScoreBadge evaluation={e} /></td>
	{:else if isCriterion(c)}
		<td
			class={['number', 'criterion', isCriterion(c) && ignored.has(c) && 'ignored']}
			data-label={columnName(c)}
		>
			<CriterionValue criterion={c} result={e.criteria[c]} />
			{#if c === 'dividend_yield' && warning(e)}
				<span class="flag" title={warning(e)} aria-label={warning(e)}>!</span>
			{/if}
		</td>
	{:else if c === 'trailing_yield' || c === 'payout'}
		<td class="number" data-label={columnName(c)}>{percentOr(e[c])}</td>
	{:else if c === 'price_to_book'}
		<td class="number" data-label={columnName(c)}>
			{e.price_to_book === undefined ? '—' : t('screener.times', { n: formatDecimal(e.price_to_book) })}
		</td>
	{:else if c === 'liquidity'}
		<td class="number" data-label={columnName(c)}>{formatCompactMoney(row.liquidity)}</td>
	{:else if c === 'market_cap'}
		<td class="number" data-label={columnName(c)}>
			{e.market_cap === undefined ? '—' : formatCompactMoney(e.market_cap)}
		</td>
	{:else}
		<td class="number" data-label={columnName(c)}>{t('screener.rank_sum', { rank: row.rank })}</td>
	{/if}
{/snippet}

<header class="head">
	<h1>{t('screener.title')}</h1>
	<p class="intro">{t('screener.intro')}</p>
</header>

<form class="bar" onsubmit={screen} aria-label={t('screener.filters')}>
	<nav class="presets" aria-label={t('screener.presets')}>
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
	<label class="compact">
		<span>{t('screener.sector')}</span>
		<select bind:value={filters.sector} onchange={(e) => e.currentTarget.form?.requestSubmit()}>
			<option value="">{t('screener.all_sectors')}</option>
			{#each data.page.sectors as s (s)}<option value={s}>{s}</option>{/each}
			{#if filters.sector && !data.page.sectors.includes(filters.sector)}
				<option value={filters.sector}>{filters.sector}</option>
			{/if}
		</select>
	</label>
	<div class="compact">
		<label for="min-liquidity">{t('screener.min_liquidity')}</label>
		<span class="field">
			<input id="min-liquidity" inputmode="decimal" bind:value={filters.minLiquidity} />
			<span class="unit">{t('screener.unit_million')}</span>
		</span>
	</div>
	<button type="button" class="open" onclick={openDrawer} aria-haspopup="dialog">
		{inDrawer ? t('screener.filters_n', { n: inDrawer }) : t('screener.criteria')}
	</button>
	<button type="submit" class="apply">{t('screener.apply')}</button>

	<dialog bind:this={drawer} aria-labelledby="drawer-title" class="drawer">
		<div class="drawer-head">
			<h2 id="drawer-title">{t('screener.criteria')}</h2>
			<button type="button" class="ghost" onclick={closeDrawer}>{t('screener.close_filters')}</button>
		</div>
		<p class="hint">{t('screener.thresholds', { sessions: th.liquidity_sessions })}</p>
		<ul class="criteria">
			{#each criteria as c (c)}
				<li class={filters.modes[c]}>
					<div class="criterion-name">
						<strong>{t(`screener.criterion_${c}`)}</strong>
						{#if limitsOf[c].every(isDefault)}<span class="default">{t('screener.default')}</span>{/if}
					</div>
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
					</span>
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
				</li>
			{/each}
		</ul>
		<div class="row">
			<label class="compact">
				<span>{t('screener.min_score')}</span>
				<select bind:value={filters.minScore}>
					<option value="">{t('screener.min_score_any')}</option>
					<option value="fair">{t('screener.min_score_fair')}</option>
					<option value="good">{t('screener.min_score_good')}</option>
				</select>
			</label>
			<label class="compact">
				<span>{t('screener.sort')}</span>
				<select bind:value={filters.sort}>
					{#each sorts as s (s)}<option value={s === 'rank' ? '' : s}>
							{t(`screener.sort_${s}`)}
						</option>{/each}
				</select>
			</label>
		</div>
		<div class="drawer-foot">
			<button type="submit">{t('screener.apply')}</button>
			{#if page.url.search}<a href={page.url.pathname} onclick={closeDrawer}>{t('screener.reset')}</a>{/if}
		</div>
	</dialog>
</form>

{#if active.length}
	<ul class="chips" aria-label={t('screener.active')}>
		{#each active as c, i (i)}
			<li class={c.kind === 'limit' && c.mode === 'required' ? 'required' : ''}>
				<span>{describe(c)}</span>
				<a
					href={link(without(page.url.searchParams, c, th))}
					aria-label={t('screener.remove', { choice: describe(c) })}
					data-sveltekit-reset="false"
				>
					×
				</a>
			</li>
		{/each}
		<li class="clear"><a href={page.url.pathname}>{t('screener.reset')}</a></li>
	</ul>
{/if}

{#if data.page.items.length}
	<div class="tools">
		<p class="hint count">
			{t('screener.count', { n: data.page.total })}
			{#if closeDay}· {t('screener.closes_delayed', { day: formatDay(closeDay) })}{/if}
			{#if data.page.unknown_left_out}{t('screener.unknown_left_out', { n: data.page.unknown_left_out })}{/if}
		</p>
		<details class="columns-menu">
			<summary>{t('screener.columns')}</summary>
			<fieldset>
				<legend class="reader">{t('screener.columns')}</legend>
				{#each columns as c (c)}
					<label>
						<input type="checkbox" checked={shownColumns.includes(c)} onchange={() => toggleColumn(c)} />
						{columnName(c)}
					</label>
				{/each}
			</fieldset>
		</details>
	</div>
	<div class="scroll">
		<table class="results">
			<thead>
				<tr>
					<th scope="col" class="share-col">{t('screener.share')}</th>
					<th scope="col" class="number">{t('screener.close')}</th>
					{#each shownColumns as c (c)}
						{@render head(c, sortOf(c))}
					{/each}
				</tr>
			</thead>
			<tbody>
				{#each data.page.items as row (row.ticker)}
					<tr>
						<th scope="row" class="share-col">
							<a href="/assets/{row.ticker}">{row.ticker}</a>
							<small class="name" title={row.company.sector}>{row.company.name}</small>
							<small class="card-only">{row.company.sector}</small>
						</th>
						<td class="number" data-label={t('screener.close')}>
							{formatPrice(row.close)}
							{#if row.close_day !== closeDay}
								<small>{t('screener.delayed_short', { day: formatDay(row.close_day) })}</small>
							{/if}
						</td>
						{#each shownColumns as c (c)}
							{@render cell(c, row, row.evaluation)}
						{/each}
					</tr>
				{/each}
			</tbody>
		</table>
	</div>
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
	.head {
		margin-bottom: 1rem;
	}
	h1 {
		margin-bottom: 0.25rem;
	}
	.intro {
		max-width: 70ch;
		margin: 0;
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
	/* The bar: presets, sector, traded value and the drawer, on one line when it fits. */
	.bar {
		display: flex;
		flex-wrap: wrap;
		gap: 0.75rem 1rem;
		align-items: end;
		padding: 0.75rem 0;
		border-top: 1px solid var(--line);
		border-bottom: 1px solid var(--line);
	}
	.presets {
		display: inline-flex;
		border: 1px solid var(--line);
		border-radius: 6px;
		overflow: hidden;
		align-self: end;
	}
	.presets a {
		padding: 0.45rem 0.8rem;
		text-decoration: none;
		color: var(--ink);
		border-left: 1px solid var(--line);
		font-size: 0.9rem;
	}
	.presets a:first-child {
		border-left: 0;
	}
	.presets a[aria-current] {
		background: var(--ink);
		color: var(--surface);
	}
	.compact {
		display: grid;
		gap: 0.2rem;
		font-size: 0.8rem;
		color: var(--muted);
	}
	.compact select,
	.compact input {
		color: var(--ink);
		font-size: 0.95rem;
	}
	.field {
		display: inline-flex;
		gap: 0.35rem;
		align-items: center;
	}
	.field input {
		width: 5rem;
		text-align: right;
		font-variant-numeric: tabular-nums;
	}
	.prefix,
	.unit {
		color: var(--muted);
		font-size: 0.85rem;
	}
	.open {
		margin-left: auto;
	}
	.chips {
		display: flex;
		flex-wrap: wrap;
		gap: 0.4rem;
		margin: 0.75rem 0 0;
		padding: 0;
		list-style: none;
		font-size: 0.85rem;
	}
	.chips li {
		display: inline-flex;
		align-items: center;
		gap: 0.3rem;
		padding: 0.1rem 0.25rem 0.1rem 0.6rem;
		border: 1px solid var(--line);
		border-radius: 999px;
	}
	.chips li.required {
		border-color: var(--ink);
		font-weight: 600;
	}
	.chips li a {
		display: inline-grid;
		place-items: center;
		width: 1.5rem;
		height: 1.5rem;
		border-radius: 999px;
		text-decoration: none;
		color: var(--muted);
	}
	.chips li a:hover {
		color: var(--ink);
		background: var(--line);
	}
	.chips li.clear {
		border: 0;
		padding-left: 0.25rem;
	}
	.chips li.clear a {
		width: auto;
		height: auto;
		text-decoration: underline;
	}
	/* The drawer of the criteria: a side panel, the whole screen on a phone. */
	.drawer {
		margin: 0 0 0 auto;
		height: 100dvh;
		max-height: none;
		width: min(36rem, 100vw);
		max-width: 100vw;
		padding: 1.25rem;
		border: 0;
		border-left: 1px solid var(--line);
		background: var(--surface);
		color: var(--ink);
		overflow-y: auto;
	}
	.drawer::backdrop {
		background: rgb(0 0 0 / 0.35);
	}
	.drawer-head,
	.drawer-foot {
		display: flex;
		justify-content: space-between;
		align-items: center;
		gap: 1rem;
	}
	.drawer-head h2 {
		margin: 0;
	}
	.drawer-foot {
		position: sticky;
		bottom: -1.25rem;
		justify-content: flex-start;
		padding: 0.75rem 0;
		background: var(--surface);
		border-top: 1px solid var(--line);
	}
	.ghost {
		background: none;
		color: var(--ink);
		border: 1px solid var(--line);
	}
	.criteria {
		list-style: none;
		margin: 1rem 0;
		padding: 0;
	}
	.criteria li {
		display: grid;
		gap: 0.5rem;
		padding: 0.75rem 0;
		border-bottom: 1px solid var(--line);
	}
	.criterion-name {
		display: flex;
		gap: 0.5rem;
		align-items: baseline;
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
		font-weight: normal;
	}
	.modes {
		display: inline-flex;
		justify-self: start;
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
	.criteria li.ignored strong,
	.criteria li.ignored .limits,
	.results .ignored {
		opacity: 0.45;
	}
	.row {
		display: flex;
		flex-wrap: wrap;
		gap: 0.75rem 1.5rem;
	}
	.count {
		margin: 1rem 0 0.5rem;
	}
	/* The results: sticky head and first column, scrolled sideways when narrow. */
	.scroll {
		/* Positioned, so that the hidden words of the cells are clipped with them. */
		position: relative;
		overflow-x: auto;
		min-width: 0;
		max-width: 100%;
		border: 1px solid var(--line);
		border-radius: 6px;
	}
	table {
		width: 100%;
		border-collapse: separate;
		border-spacing: 0;
	}
	th,
	td {
		padding: 0.3rem 0.6rem;
		text-align: left;
		font-weight: normal;
		vertical-align: middle;
		border-bottom: 1px solid var(--line);
		white-space: nowrap;
		background: var(--surface);
	}
	tbody tr:last-child > * {
		border-bottom: 0;
	}
	thead th {
		position: sticky;
		top: 0;
		z-index: 2;
		color: var(--muted);
		font-size: 0.8rem;
		vertical-align: bottom;
		white-space: normal;
		min-width: 5.5rem;
	}
	thead th a {
		color: inherit;
		text-decoration: none;
	}
	thead th a:hover {
		color: var(--ink);
		text-decoration: underline;
	}
	thead th[aria-sort] a {
		color: var(--ink);
		font-weight: 600;
	}
	thead th[aria-sort='descending'] a::after {
		content: ' ↓';
	}
	thead th[aria-sort='ascending'] a::after {
		content: ' ↑';
	}
	.share-col {
		position: sticky;
		left: 0;
		z-index: 1;
		border-right: 1px solid var(--line);
		max-width: 14rem;
	}
	thead .share-col {
		z-index: 3;
	}
	th[scope='row'] a {
		font-weight: 600;
	}
	th[scope='row'] small {
		overflow: hidden;
		text-overflow: ellipsis;
	}
	.card-only {
		display: none;
	}
	.number {
		text-align: right;
		font-variant-numeric: tabular-nums;
	}
	.rise {
		color: var(--rise-text);
	}
	.fall {
		color: var(--fall-text);
	}
	.trend polyline {
		fill: none;
		stroke: var(--muted);
		stroke-width: 1.5;
	}
	.trend polyline.rise {
		stroke: var(--rise);
	}
	.trend polyline.fall {
		stroke: var(--fall);
	}
	.flag {
		display: inline-grid;
		place-items: center;
		width: 1.1rem;
		height: 1.1rem;
		margin-left: 0.3rem;
		border-radius: 50%;
		background: var(--warn-tint);
		color: var(--warn);
		font-size: 0.75rem;
		font-weight: 700;
		cursor: help;
	}
	.tools {
		display: flex;
		flex-wrap: wrap;
		align-items: center;
		justify-content: space-between;
		gap: 0.5rem 1rem;
		margin: 1rem 0 0.5rem;
	}
	.tools .count {
		margin: 0;
	}
	/* The name follows the ticker on its line, cut when long. */
	th[scope='row'] .name {
		display: inline-block;
		max-width: 9rem;
		margin-left: 0.4rem;
		vertical-align: bottom;
		white-space: nowrap;
	}
	.columns-menu {
		position: relative;
	}
	.columns-menu summary {
		cursor: pointer;
		padding: 0.3rem 0.7rem;
		border: 1px solid var(--line);
		border-radius: var(--radius);
		font-size: 0.9rem;
	}
	.columns-menu fieldset {
		position: absolute;
		right: 0;
		z-index: 5;
		display: grid;
		gap: 0.25rem;
		min-width: 14rem;
		margin: 0.3rem 0 0;
		padding: 0.75rem;
		border: 1px solid var(--line);
		border-radius: var(--radius);
		background: var(--surface);
		box-shadow: 0 6px 20px rgb(0 0 0 / 0.15);
	}
	.columns-menu label {
		display: flex;
		gap: 0.5rem;
		align-items: center;
		font-size: 0.9rem;
	}
	/* A phone shows each share as a card. */
	@media (max-width: 40rem) {
		.open {
			margin-left: 0;
		}
		.drawer {
			width: 100vw;
			border-left: 0;
		}
		.scroll {
			border: 0;
			overflow: visible;
		}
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
			position: static;
			white-space: normal;
		}
		.results th[scope='row'] {
			grid-column: 1 / -1;
			max-width: none;
		}
		.card-only {
			display: block;
		}
		.results td[data-label]::before {
			content: attr(data-label);
			display: block;
			color: var(--muted);
			font-size: 0.8rem;
		}
	}
</style>
