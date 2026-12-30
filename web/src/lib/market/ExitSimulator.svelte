<script lang="ts">
	import { onMount } from 'svelte';
	import { Action } from '#lib/api/action.svelte.ts';
	import { api, call, type Schemas } from '#lib/api/client.ts';
	import Notice from '#lib/components/Notice.svelte';
	import { formatDay, formatMoney, formatPrice, formatShortDay, formatWhole } from '#lib/i18n/format.ts';
	import { t } from '#lib/i18n/i18n.svelte.ts';
	import ExitChart from './ExitChart.svelte';
	import {
		exitDays,
		exitRequest,
		firstDay,
		moneyFlow,
		nearestPoint,
		pricedLike,
		signedMoney,
		tableOf,
		unwindOrder,
		type Priced
	} from './exit.ts';

	let { suggestion, units, priced }: { suggestion: Schemas['Suggestion']; units: number; priced: Priced } =
		$props();

	const id = $props.id();
	const today = new Date().toLocaleDateString('en-CA', { timeZone: 'America/Sao_Paulo' });
	const action = new Action();
	// A live idea is priced every few seconds: the simulation keeps the prices
	// it was asked with, until the reader takes the new ones.
	// svelte-ignore state_referenced_locally
	let idea = $state.raw({ suggestion, priced });
	// svelte-ignore state_referenced_locally
	let day = $state(firstDay(suggestion, priced.day, today));
	let shown = $state.raw<{ day: string; result: Schemas['ExitSimulation'] }>();
	let chosen = $state(0);
	let tab = $state<'legs' | 'prices'>('legs');

	const legs = $derived(idea.suggestion.legs);
	const points = $derived(shown?.result.points ?? []);
	const days = $derived(exitDays(shown?.result.days ?? [day], today));
	const point = $derived(points[chosen]);
	const outdated = $derived(!pricedLike(legs, suggestion.legs));
	const levels = $derived(idea.suggestion.levels);
	const unpriced = $derived((shown?.result.unpriced ?? []).flatMap((i) => legs[i]?.ticker ?? []));
	// About one percent of the share to each side of the price chosen.
	const columns = $derived.by(() => {
		if (!point) return [];
		const step = idea.priced.spot * 0.0125;
		return [
			...new Set([nearestPoint(points, point.price - step), chosen, nearestPoint(points, point.price + step)])
		];
	});
	const order = $derived(unwindOrder(legs));
	const flow = $derived(point ? moneyFlow(legs, point, units) : undefined);
	const rows = $derived(
		tableOf(
			points,
			legs,
			[idea.priced.spot, levels.target_lower, levels.target_upper].filter((n) => n !== undefined),
			chosen
		)
	);

	/** Where the idea aims at, or the price of the share without a side. */
	function aimed(): number {
		const aim = suggestion.outlook?.aim;
		const target = aim?.endsWith('down') ? levels.target_lower : levels.target_upper;
		return (aim?.endsWith('up') || aim?.endsWith('down') ? target : undefined) ?? idea.priced.spot;
	}

	const load = () =>
		action.run(async () => {
			const asked = day;
			const price = point?.price ?? aimed();
			const result = await call(
				api.POST('/api/v1/strategies/simulate', { body: exitRequest(idea.suggestion, idea.priced, asked) })
			);
			shown = { day: asked, result };
			chosen = nearestPoint(result.points, price);
		});
	onMount(load);

	function refresh() {
		idea = { suggestion, priced };
		return load();
	}
	const move = (by: number) => (chosen = Math.min(points.length - 1, Math.max(0, chosen + by)));

	const tabs = ['legs', 'prices'] as const;
	function keys(event: KeyboardEvent) {
		if (event.key !== 'ArrowLeft' && event.key !== 'ArrowRight') return;
		event.preventDefault();
		tab = tab === 'legs' ? 'prices' : 'legs';
		document.getElementById(`${id}-${tab}`)?.focus();
	}
</script>

<section class="exit" aria-labelledby="{id}-title" aria-busy={action.busy}>
	<div>
		<h4 id="{id}-title">{t('exit.title')}</h4>
		<p class="hint">{t('exit.hint')}</p>
	</div>
	{#if outdated}
		<div class="row">
			<p class="hint">{t('exit.moved')}</p>
			<button type="button" onclick={refresh} disabled={action.busy}>{t('exit.refresh')}</button>
		</div>
	{/if}
	<label class="field">
		<span>{t('exit.leaving')}</span>
		<select bind:value={day} onchange={load} disabled={action.busy}>
			{#each days as d (d)}
				<option value={d}>
					{d === suggestion.expiry
						? t('exit.day_expiry', { day: formatDay(d) })
						: d === suggestion.plan?.exit_by
							? t('exit.day_plan', { day: formatDay(d) })
							: formatDay(d)}
				</option>
			{/each}
		</select>
	</label>
	{#if shown && point && flow}
		<div class="field">
			<label for="{id}-price">
				{t('exit.price', { ticker: suggestion.underlying, price: formatPrice(point.price) })}
			</label>
			<div class="slider">
				<button type="button" aria-label={t('exit.lower')} onclick={() => move(-1)}>−</button>
				<input
					id="{id}-price"
					type="range"
					min="0"
					max={points.length - 1}
					step="1"
					aria-valuetext={formatPrice(point.price)}
					bind:value={chosen}
				/>
				<button type="button" aria-label={t('exit.higher')} onclick={() => move(1)}>+</button>
			</div>
		</div>
		<div class="result" role="status">
			<span>{t('exit.result')}</span>
			<strong class={{ loss: point.profit < 0 }}>{signedMoney(point.profit * units)}</strong>
			<span class="hint">
				{t(shown.day === suggestion.expiry ? 'exit.fees_expiry' : 'exit.fees', {
					amount: formatMoney(point.fees * units)
				})}
			</span>
		</div>
		<ExitChart {points} {chosen} {units} day={shown.day} />
		<div class="tabs" role="tablist" aria-labelledby="{id}-title">
			{#each tabs as value (value)}
				<button
					type="button"
					role="tab"
					id="{id}-{value}"
					aria-selected={tab === value}
					aria-controls="{id}-panel"
					tabindex={tab === value ? 0 : -1}
					onclick={() => (tab = value)}
					onkeydown={keys}
				>
					{t(`exit.tab_${value}`)}
				</button>
			{/each}
		</div>
		<div id="{id}-panel" role="tabpanel" aria-labelledby="{id}-{tab}" class="panel">
			{#if tab === 'legs'}
				<table>
					<thead>
						<tr>
							<th scope="col">{t('exit.order')}</th>
							{#each columns as c (c)}
								<th scope="col" class={['number', { chosen: c === chosen }]}>
									{t('exit.at_price', { price: formatPrice(points[c]?.price ?? 0) })}
								</th>
							{/each}
						</tr>
					</thead>
					<tbody>
						{#each order as i, n (i)}
							<tr>
								<th scope="row">
									{n + 1}. {t(legs[i]?.side === 'sell' ? 'exit.buy_back' : 'exit.sell', {
										units: formatWhole(units * (legs[i]?.quantity ?? 1))
									})}
									<small>{legs[i]?.ticker}</small>
								</th>
								{#each columns as c (c)}
									<td class={['number', { chosen: c === chosen }]}>{formatPrice(points[c]?.legs[i] ?? 0)}</td>
								{/each}
							</tr>
						{/each}
					</tbody>
					<tfoot>
						<tr>
							<th scope="row">{t('exit.result')}</th>
							{#each columns as c (c)}
								<td class={['number', { chosen: c === chosen }]}>
									{signedMoney((points[c]?.profit ?? 0) * units)}
								</td>
							{/each}
						</tr>
					</tfoot>
				</table>
				<p class="hint">
					{t('exit.flow', {
						price: formatPrice(point.price),
						pay: formatMoney(flow.pay),
						receive: formatMoney(flow.receive)
					})}
				</p>
			{:else}
				<table>
					<thead>
						<tr>
							<th scope="col">{suggestion.underlying}</th>
							<th scope="col" class="number">{t('exit.on', { day: formatShortDay(shown.day) })}</th>
							<th scope="col" class="number">{t('exit.at_expiry')}</th>
						</tr>
					</thead>
					<tbody>
						{#each rows as r (r)}
							<tr class={{ chosen: r === chosen }}>
								<th scope="row">
									{formatPrice(points[r]?.price ?? 0)}{#if r === chosen}<small>{t('exit.chosen')}</small>{/if}
								</th>
								<td class="number">{signedMoney((points[r]?.profit ?? 0) * units)}</td>
								<td class="number">{signedMoney((points[r]?.profit_at_expiry ?? 0) * units)}</td>
							</tr>
						{/each}
					</tbody>
				</table>
			{/if}
		</div>
	{:else if unpriced.length}
		<p role="note">{t('exit.unpriced', { tickers: unpriced.join(', ') })}</p>
	{:else if action.busy}
		<p class="hint">{t('exit.loading')}</p>
	{/if}
	<Notice error={action.error} />
</section>

<style>
	.exit {
		display: grid;
		gap: 1rem;
		min-width: 0;
	}
	h4 {
		margin: 0;
		font-size: 1.1rem;
	}
	.field {
		font-weight: 600;
	}
	.slider {
		display: flex;
		align-items: center;
		gap: 0.6rem;
	}
	.slider input {
		flex: 1;
		min-width: 0;
		padding: 0;
		border: 0;
		background: none;
		accent-color: var(--accent);
	}
	.slider button {
		min-width: 2.75rem;
		min-height: 2.75rem;
	}
	.result {
		display: flex;
		flex-wrap: wrap;
		align-items: baseline;
		gap: 0.25rem 0.85rem;
		padding: 0.85rem;
		border-radius: var(--radius);
		background: var(--paper);
	}
	.result strong {
		font-size: 1.6rem;
		line-height: 1.2;
		color: var(--rise-text);
	}
	.result .loss {
		color: var(--fall-text);
	}
	.tabs button {
		flex: 1;
	}
	.panel {
		display: grid;
		gap: 0.75rem;
		overflow-x: auto;
	}
	th,
	td {
		padding: 0.5rem 0.4rem;
	}
	th[scope='row'] {
		color: inherit;
		font-weight: 400;
		white-space: normal;
	}
	tfoot tr {
		border-top: 1px solid var(--line);
	}
	tfoot > tr > * {
		font-weight: 650;
	}
	small {
		display: block;
		color: var(--muted);
		font-size: 0.8125rem;
	}
	.chosen {
		background: var(--good-tint);
		font-weight: 650;
	}
</style>
