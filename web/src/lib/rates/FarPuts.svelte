<script lang="ts">
	import { Action } from '#lib/api/action.svelte.ts';
	import { api, call, type Schemas } from '#lib/api/client.ts';
	import Notice from '#lib/components/Notice.svelte';
	import { formatCompactMoney, formatDay, formatPercent, formatPrice } from '#lib/i18n/format.ts';
	import { t } from '#lib/i18n/i18n.svelte.ts';

	type Sort = 'chance' | 'per_year' | 'return' | 'distance' | 'liquidity' | 'expiry';
	let { ticker }: { ticker: string } = $props();
	const action = new Action();
	let sort = $state<Sort>('chance');
	let least = $state('');
	let list = $state<Schemas['FarPuts']>();
	let more = $state<string>();

	const columns: { sort?: Sort; label: () => string }[] = [
		{ label: () => t('far_puts.put') },
		{ sort: 'expiry', label: () => t('rates.expiry') },
		{ label: () => t('rates.strike') },
		{ sort: 'distance', label: () => t('far_puts.distance') },
		{ label: () => t('rates.premium') },
		{ label: () => t('far_puts.delta') },
		{ sort: 'chance', label: () => t('far_puts.exercise') },
		{ sort: 'return', label: () => t('rates.return') },
		{ sort: 'per_year', label: () => t('rates.per_year') },
		{ label: () => t('rates.cdi') },
		{ label: () => t('far_puts.fall', { fall: formatPercent(0.1) }) },
		{ label: () => t('far_puts.fall', { fall: formatPercent(0.2) }) },
		{ label: () => t('far_puts.fall', { fall: formatPercent(0.3) }) },
		{ sort: 'liquidity', label: () => t('rates.liquidity') }
	];

	/** A result with its sign, so that a loss is not told by colour alone. */
	const signed = (n: number) => (n < 0 ? `−${formatPrice(-n)}` : `+${formatPrice(n)}`);

	function query(cursor?: string) {
		const percent = Number(least.replace(',', '.'));
		return {
			sort,
			limit: 100,
			...(least.trim() && Number.isFinite(percent) ? { min_return: percent / 100 } : {}),
			...(cursor ? { cursor } : {})
		};
	}

	function load(cursor?: string) {
		return action.run(async () => {
			const page = await call(
				api.GET('/api/v1/assets/{ticker}/far-puts', { params: { path: { ticker }, query: query(cursor) } })
			);
			list = cursor && list ? { ...page, items: [...list.items, ...page.items] } : page;
			more = page.next_cursor;
		});
	}

	$effect(() => {
		void ticker;
		void sort;
		load();
	});

	function filter(event: SubmitEvent) {
		event.preventDefault();
		return load();
	}
</script>

<section class="far" aria-labelledby="far-title">
	<h2 id="far-title">{t('far_puts.title')}</h2>
	<p class="hint">{t('far_puts.explain')}</p>
	<p class="warn" role="note">{t('far_puts.risk')}</p>
	<form class="row" onsubmit={filter}>
		<div class="field">
			<label for="far-least">{t('rates.least')}</label>
			<input id="far-least" inputmode="decimal" placeholder="0" bind:value={least} />
		</div>
		<button type="submit" disabled={action.busy}>{t('rates.filter')}</button>
	</form>
	<Notice error={action.error} />
	{#if list}
		<p class="hint">
			{t('far_puts.source', { day: formatDay(list.date), spot: formatPrice(list.spot), total: list.total })}
		</p>
		{#if list.items.length === 0}
			<p>{t('far_puts.none')}</p>
		{:else}
			<div class="scroll">
				<table>
					<thead>
						<tr>
							{#each columns as column (column.label())}
								<th
									scope="col"
									aria-sort={column.sort === sort
										? sort === 'chance' || sort === 'expiry'
											? 'ascending'
											: 'descending'
										: undefined}
								>
									{#if column.sort}
										<button
											type="button"
											class={{ chosen: column.sort === sort }}
											onclick={() => (sort = column.sort ?? sort)}
										>
											{column.label()}
										</button>
									{:else}
										{column.label()}
									{/if}
								</th>
							{/each}
						</tr>
					</thead>
					<tbody>
						{#each list.items as p (p.ticker)}
							<tr class={{ below: p.below_cdi }}>
								<th scope="row">{p.ticker}</th>
								<td>{formatDay(p.expiry)} <small>{t('rates.sessions', { n: p.sessions })}</small></td>
								<td>{formatPrice(p.strike)}</td>
								<td>{formatPercent(p.distance)}</td>
								<td>
									{formatPrice(p.premium)}
									{#if p.bid !== undefined || p.ask !== undefined}
										<small>
											{t('rates.book', {
												bid: p.bid === undefined ? '—' : formatPrice(p.bid),
												ask: p.ask === undefined ? '—' : formatPrice(p.ask)
											})}
										</small>
									{/if}
								</td>
								<td>{formatPrice(p.delta)}</td>
								<td>{formatPercent(p.exercise)}</td>
								<td>{formatPercent(p.return)}</td>
								<td>{p.per_year === undefined ? '—' : formatPercent(p.per_year)}</td>
								<td>
									{#if p.below_cdi}<span class="tag">{t('rates.below_cdi')}</span>{:else}{t(
											'rates.cdi_share',
											{ share: formatPercent(p.cdi_share) }
										)}{/if}
								</td>
								{#each p.stress as s (s.fall)}
									<td class={{ loss: s.profit < 0 }}>{signed(s.profit)}</td>
								{/each}
								<td>{formatCompactMoney(p.volume)} <small>{t('rates.trades', { n: p.trades })}</small></td>
							</tr>
						{/each}
					</tbody>
				</table>
			</div>
			{#if more}
				<button type="button" disabled={action.busy} onclick={() => load(more)}>{t('rates.more')}</button>
			{/if}
		{/if}
	{/if}
</section>

<style>
	.far {
		display: grid;
		gap: 0.75rem;
	}
	.hint {
		color: var(--muted);
		max-width: 75ch;
	}
	.warn {
		max-width: 75ch;
		padding: 0.5rem 0.75rem;
		border-left: 4px solid var(--fall);
		background: var(--bad-tint);
	}
	.scroll {
		overflow-x: auto;
	}
	table {
		border-collapse: collapse;
		font-variant-numeric: tabular-nums;
	}
	th,
	td {
		padding: 0.4rem 0.6rem;
		text-align: right;
		white-space: nowrap;
		border-bottom: 1px solid var(--line);
	}
	th[scope='row'],
	thead th:first-child {
		text-align: left;
	}
	thead button {
		border: 0;
		background: none;
		padding: 0;
		font: inherit;
		font-weight: 600;
		text-decoration: underline dotted;
		cursor: pointer;
	}
	thead button.chosen {
		text-decoration: underline;
	}
	small {
		display: block;
		color: var(--muted);
	}
	tr.below {
		color: var(--muted);
	}
	.loss {
		color: var(--fall-text);
	}
	.tag {
		padding: 0 0.4rem;
		border: 1px solid var(--muted);
		border-radius: 4px;
	}
</style>
