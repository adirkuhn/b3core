<script lang="ts">
	import { invalidate } from '$app/navigation';
	import { netPrice } from '#lib/alerts/describe.ts';
	import { Action } from '#lib/api/action.svelte.ts';
	import { api, call, type Schemas } from '#lib/api/client.ts';
	import Confirm from '#lib/components/Confirm.svelte';
	import Notice from '#lib/components/Notice.svelte';
	import { formatChange, formatDay, formatPercent, formatPrice, formatTime } from '#lib/i18n/format.ts';
	import { t } from '#lib/i18n/i18n.svelte.ts';
	import { structureName } from '#lib/market/strategies.svelte.ts';
	import {
		distance,
		fromTarget,
		parsePrice,
		reached,
		toTarget,
		type Live,
		type Side
	} from '#lib/watch/watch.ts';

	// live is the price of the session that the MetaTrader 5 or the Profit of
	// the user sent today.
	let { item, live }: { item: Schemas['WatchItem']; live?: Live } = $props();
	const action = new Action();
	const path = $derived({ ticker: item.ticker });

	// The levels are edited locally from what is stored.
	let buy = $state('');
	let sell = $state('');
	$effect.pre(() => {
		buy = item.buy_below === undefined ? '' : String(item.buy_below);
		sell = item.sell_above === undefined ? '' : String(item.sell_above);
	});
	const levels = $derived({ buy: parsePrice(buy), sell: parsePrice(sell) });
	const invalid = $derived(
		Number.isNaN(levels.buy) ||
			Number.isNaN(levels.sell) ||
			(levels.buy !== undefined && levels.sell !== undefined && levels.buy >= levels.sell)
	);
	const close = $derived(item.last?.close);

	// The entry being set, from an idea of the session.
	let following = $state<Schemas['Structure'] | undefined>();
	let value = $state('');
	let side = $state<Side>('credit');
	const target = $derived(parsePrice(value));
	const followed = $derived(new Set(item.entries.map((e) => e.structure)));

	function follow(idea: Schemas['WatchIdea']) {
		following = idea.structure;
		({ side } = fromTarget(idea.cost));
		value = String(Math.abs(idea.cost));
	}

	const reload = () => invalidate('app:watch');
	const saveLevels = (e: SubmitEvent) => {
		e.preventDefault();
		return action.run(async () => {
			await call(
				api.PUT('/api/v1/watchlist/{ticker}', {
					params: { path },
					body: { buy_below: levels.buy, sell_above: levels.sell }
				})
			);
			await reload();
		}, t('watch.saved'));
	};
	const remove = () =>
		action.run(async () => {
			await call(api.DELETE('/api/v1/watchlist/{ticker}', { params: { path } }));
			await reload();
		});
	const saveEntry = (e: SubmitEvent) => {
		e.preventDefault();
		const structure = following;
		if (!structure || target === undefined || Number.isNaN(target)) return;
		return action.run(async () => {
			await call(
				api.PUT('/api/v1/watchlist/{ticker}/entries/{structure}', {
					params: { path: { ...path, structure } },
					body: { target: toTarget(target, side) }
				})
			);
			following = undefined;
			await reload();
		}, t('watch.entry_saved'));
	};
	const removeEntry = (structure: Schemas['Structure']) =>
		action.run(async () => {
			await call(
				api.DELETE('/api/v1/watchlist/{ticker}/entries/{structure}', {
					params: { path: { ...path, structure } }
				})
			);
			await reload();
		});
</script>

<article aria-labelledby="item-{item.ticker}">
	<header>
		<h2 id="item-{item.ticker}"><a href="/assets/{encodeURIComponent(item.ticker)}">{item.ticker}</a></h2>
		{#if item.last}
			<span class="price">{formatPrice(item.last.close)}</span>
			{#if item.last.change !== undefined}
				<span class={{ gain: item.last.change > 0, loss: item.last.change < 0 }}>
					{formatChange(item.last.change)}
				</span>
			{/if}
			<span class="small">{t('watch.delayed', { day: formatDay(item.last.date) })}</span>
		{:else}
			<span class="small">{t('watch.no_price')}</span>
		{/if}
		{#if live}
			<span class="price live">{formatPrice(live.price)}</span>
			<span class="small">
				{t(live.source === 'profit' ? 'watch.live_profit' : 'watch.live', {
					time: formatTime(live.at)
				})}
			</span>
		{/if}
		<Confirm
			label={t('watch.remove')}
			question={t('watch.remove_question', { ticker: item.ticker })}
			confirm={t('watch.remove')}
			busy={action.busy}
			onconfirm={remove}
		/>
	</header>

	<form class="levels" onsubmit={saveLevels}>
		<label>
			{t('watch.buy_below')}
			<input bind:value={buy} inputmode="decimal" autocomplete="off" />
		</label>
		{#if close !== undefined && levels.buy}
			<span class="small">{t('watch.away', { share: formatChange(distance(close, levels.buy) ?? 0) })}</span>
		{/if}
		<label>
			{t('watch.sell_above')}
			<input bind:value={sell} inputmode="decimal" autocomplete="off" />
		</label>
		{#if close !== undefined && levels.sell}
			<span class="small">{t('watch.away', { share: formatChange(distance(close, levels.sell) ?? 0) })}</span>
		{/if}
		<button type="submit" disabled={invalid || action.busy}>{t('watch.save_levels')}</button>
	</form>
	{#if invalid}<p class="warn small" role="alert">{t('watch.levels_invalid')}</p>{/if}

	{#if item.signals.length}
		<h3>{t('watch.setups')}</h3>
		<ul class="setups">
			{#each item.signals as s (s.name + s.direction + s.date)}
				<li class={s.direction === 'bullish' ? 'gain' : 'loss'}>
					{s.direction === 'bullish' ? '▲' : '▼'}
					{t(`setup.${s.name}`)}, {formatDay(s.date)}{#if s.level !== undefined}, {t('signals.level')}
						{formatPrice(s.level)}{/if}{#if s.status === 'confirmed'}, {t('signals.confirmed')}{/if}
				</li>
			{/each}
		</ul>
	{/if}

	{#if item.entries.length}
		<h3>{t('watch.entries')}</h3>
		<ul class="entries">
			{#each item.entries as e (e.structure)}
				<li>
					<strong>{structureName(e.structure)}</strong>
					{t('watch.entry_at', { target: netPrice(e.target) })}
					{#if e.idea}
						· {t('watch.entry_now', { cost: netPrice(e.idea.cost) })}
						{#if reached(e)}<span class="badge">{t('watch.reached')}</span>{/if}
					{:else}
						· {t('watch.entry_no_idea')}
					{/if}
					<button type="button" onclick={() => removeEntry(e.structure)} disabled={action.busy}>
						{t('watch.unfollow')}
					</button>
				</li>
			{/each}
		</ul>
	{/if}

	<h3>{t('watch.ideas')}</h3>
	{#if item.ideas.length}
		<!-- svelte-ignore a11y_no_noninteractive_tabindex -->
		<div class="scroll" role="region" aria-label={t('watch.ideas_of', { ticker: item.ticker })} tabindex="0">
			<table>
				<thead>
					<tr>
						<th>{t('watch.structure')}</th>
						<th>{t('watch.expiry')}</th>
						<th class="number">{t('watch.net')}</th>
						<th class="number">{t('watch.prob_chart')}</th>
						<th class="number">{t('watch.prob_theoretical')}</th>
						<th></th>
					</tr>
				</thead>
				<tbody>
					{#each item.ideas as idea (idea.structure)}
						<tr>
							<th scope="row">{structureName(idea.structure)}</th>
							<td>{formatDay(idea.expiry)}</td>
							<td class="number">{netPrice(idea.cost)}</td>
							<td class="number">{formatPercent(idea.prob_chart)}</td>
							<td class="number">{formatPercent(idea.prob_theoretical)}</td>
							<td>
								{#if !followed.has(idea.structure)}
									<button type="button" onclick={() => follow(idea)}>{t('watch.follow')}</button>
								{/if}
							</td>
						</tr>
					{/each}
				</tbody>
			</table>
		</div>
	{:else}
		<p class="small">{t('watch.no_ideas')}</p>
	{/if}

	{#if following}
		<form class="entry" onsubmit={saveEntry}>
			<p>{t('watch.follow_intro', { structure: structureName(following) })}</p>
			<label>
				{t('watch.target')}
				<input bind:value inputmode="decimal" autocomplete="off" required />
			</label>
			<label>
				{t('watch.side')}
				<select bind:value={side}>
					<option value="credit">{t('watch.credit')}</option>
					<option value="debit">{t('watch.debit')}</option>
				</select>
			</label>
			<button type="submit" disabled={target === undefined || Number.isNaN(target) || action.busy}>
				{t('watch.save_entry')}
			</button>
			<button type="button" onclick={() => (following = undefined)}>{t('components.cancel')}</button>
		</form>
	{/if}
	<Notice error={action.error} done={action.done} />
</article>

<style>
	article {
		display: grid;
		gap: 0.6rem;
		padding: 1rem;
		border: 1px solid var(--line);
		border-radius: var(--radius);
		background: var(--surface);
	}
	header {
		display: flex;
		flex-wrap: wrap;
		align-items: baseline;
		gap: 0.4rem 1rem;
	}
	header :global(button),
	header :global([role='group']) {
		margin-left: auto;
	}
	h2 {
		margin: 0;
		font-size: 1.3rem;
	}
	h3 {
		margin: 0.4rem 0 0;
		font-size: 1rem;
	}
	.price {
		font-size: 1.2rem;
		font-weight: 600;
		font-variant-numeric: tabular-nums;
	}
	.levels,
	.entry {
		display: flex;
		flex-wrap: wrap;
		align-items: end;
		gap: 0.5rem 1rem;
	}
	.levels input,
	.entry input {
		width: 8rem;
	}
	.entry select {
		width: auto;
	}
	.entry p {
		flex-basis: 100%;
		margin: 0;
	}
	ul {
		margin: 0;
		padding-left: 1.1rem;
		display: grid;
		gap: 0.25rem;
	}
	.entries li {
		display: flex;
		flex-wrap: wrap;
		align-items: center;
		gap: 0.25rem 0.5rem;
	}
	.badge {
		font-weight: 700;
		color: var(--accent);
	}
	td,
	th {
		padding: 0.3rem 0.6rem;
	}
	@media (max-width: 40rem) {
		.levels label,
		.entry label {
			display: grid;
			gap: 0.25rem;
		}
	}
</style>
