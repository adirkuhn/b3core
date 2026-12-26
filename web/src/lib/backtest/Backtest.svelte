<script lang="ts">
	import RunLegs from './RunLegs.svelte';
	import { Action } from '#lib/api/action.svelte.ts';
	import { api, call, type Schemas } from '#lib/api/client.ts';
	import Notice from '#lib/components/Notice.svelte';
	import { formatChange, formatDay, formatPrice } from '#lib/i18n/format.ts';
	import { t } from '#lib/i18n/i18n.svelte.ts';
	import { today } from '#lib/journal/legs.ts';
	import { structureName } from '#lib/market/format.ts';
	import { engineStructures } from '#lib/market/ideas.ts';
	import HistoryBacktest from './HistoryBacktest.svelte';
	import { plotHistory } from '#lib/market/history.ts';

	let { ticker }: { ticker: string } = $props();
	const action = new Action();
	let date = $state('');
	let result = $state<Schemas['Backtest']>();
	let structure = $state<Schemas['EngineStructure']>('bull_put_spread');
	const choices = engineStructures.toSorted((a, b) => structureName(a).localeCompare(structureName(b)));

	const reasons = {
		stop: 'backtest.reason.stop',
		target: 'backtest.reason.target',
		take_profit: 'backtest.reason.take_profit',
		exit_by: 'backtest.reason.exit_by',
		expiry: 'backtest.reason.expiry',
		open: 'backtest.reason.open'
	} as const satisfies Record<Schemas['BacktestExit']['reason'], string>;

	// Another asset starts without results.
	$effect(() => {
		void ticker;
		result = undefined;
	});

	function run(event: SubmitEvent) {
		event.preventDefault();
		return action.run(async () => {
			result = await call(
				api.GET('/api/v1/assets/{ticker}/backtest', { params: { path: { ticker }, query: { date } } })
			);
		});
	}

	/** A profit per unit with its sign, so that a loss is not told by colour alone. */
	const signed = (n: number) => (n < 0 ? `−${formatPrice(-n)}` : `+${formatPrice(n)}`);
	const share = (n: number | undefined) => (n === undefined ? '—' : formatChange(n));
	/** The profit per unit along the way, so that a share in the position does not flatten it. */
	const line = (idea: Schemas['BacktestIdea']) =>
		plotHistory(
			idea.series.map((p) => ({ ...p, value: p.value - idea.cost })),
			120,
			28
		);
</script>

<section class="backtest" aria-labelledby="backtest-title">
	<h2 id="backtest-title">{t('backtest.title')}</h2>
	<p class="hint">{t('backtest.explain')}</p>
	<form class="row" onsubmit={run}>
		<div class="field">
			<label for="bt-date">{t('backtest.date')}</label>
			<input id="bt-date" type="date" min="1998-01-01" max={today()} required bind:value={date} />
		</div>
		<button type="submit" disabled={action.busy}>{t('backtest.run')}</button>
	</form>
	<div class="row">
		<div class="field">
			<label for="bt-structure">{t('history_backtest.structure')}</label>
			<select id="bt-structure" bind:value={structure}>
				{#each choices as s (s)}
					<option value={s}>{structureName(s)}</option>
				{/each}
			</select>
		</div>
		<HistoryBacktest {ticker} {structure} />
	</div>
	<Notice error={action.error} />

	{#if result}
		<p>
			{t('backtest.session', { day: formatDay(result.date), spot: formatPrice(result.spot) })}
			{#if result.until}{t('backtest.until', { day: formatDay(result.until) })}{/if}
		</p>
		{#if result.ideas.length}
			<!-- svelte-ignore a11y_no_noninteractive_tabindex -->
			<div class="scroll" role="region" aria-label={t('backtest.results')} tabindex="0">
				<table>
					<thead>
						<tr>
							<th scope="col">{t('backtest.idea')}</th>
							<th scope="col">{t('backtest.exit')}</th>
							<th scope="col" class="number">{t('backtest.per_unit')}</th>
							<th scope="col" class="number">{t('backtest.of_capital')}</th>
							<th scope="col" class="number">{t('backtest.held')}</th>
							<th scope="col"><span class="reader">{t('backtest.path')}</span></th>
						</tr>
					</thead>
					<tbody>
						{#each result.ideas as idea, i (i)}
							<tr>
								<th scope="row">
									{structureName(idea.structure)}
									<small>
										{t('backtest.expires', { day: formatDay(idea.expiry) })},
										{t(idea.cost < 0 ? 'backtest.received' : 'backtest.paid', {
											price: formatPrice(Math.abs(idea.cost))
										})}
									</small>
								</th>
								<td data-label={t('backtest.exit')}>
									{t(reasons[idea.exit.reason])}
									<small>{formatDay(idea.exit.date)}</small>
								</td>
								<td class="number" data-label={t('backtest.per_unit')}>{signed(idea.exit.profit)}</td>
								<td class="number" data-label={t('backtest.of_capital')}>
									{share(idea.exit.profit_share)}
								</td>
								<td class="number" data-label={t('backtest.held')}>
									{#if idea.hold}
										{signed(idea.hold.profit)}
										<small>{share(idea.hold.profit_share)}</small>
									{:else}
										—
									{/if}
								</td>
								<td>
									<svg width="120" height="28" viewBox="0 0 120 28" aria-hidden="true">
										<line x1="0" x2="120" y1={line(idea).zero} y2={line(idea).zero} class="zero" />
										<path d={line(idea).path} class={idea.exit.profit < 0 ? 'loss' : 'gain'} />
									</svg>
								</td>
							</tr>
							<tr class="legs">
								<td colspan="6">
									<details>
										<summary>{t('run_legs.details')}</summary>
										<RunLegs
											legs={idea.legs ?? []}
											spot={idea.spot}
											exit={idea.exit}
											hold={idea.hold}
											fates={idea.fates}
										/>
									</details>
								</td>
							</tr>
						{/each}
					</tbody>
				</table>
			</div>
			<p class="hint">{t('backtest.caveat')}</p>
		{:else}
			<p>{t('backtest.none')}</p>
		{/if}
	{/if}
</section>

<style>
	.legs summary {
		cursor: pointer;
		color: var(--muted);
		font-size: 0.875rem;
	}
	.backtest {
		display: grid;
		gap: 0.75rem;
	}
	h2 {
		margin: 0;
	}
	.hint {
		color: var(--muted);
	}
	table {
		width: 100%;
		border-collapse: collapse;
	}
	th,
	td {
		padding: 0.45rem 0.75rem 0.45rem 0;
		text-align: left;
		font-weight: normal;
		vertical-align: top;
		border-bottom: 1px solid var(--line);
	}
	thead th {
		color: var(--muted);
	}
	.number {
		text-align: right;
		font-variant-numeric: tabular-nums;
	}
	small {
		display: block;
		color: var(--muted);
	}
	svg {
		display: block;
		overflow: visible;
	}
	.zero {
		stroke: var(--line);
	}
	path {
		fill: none;
		stroke-width: 2;
	}
	.gain {
		stroke: var(--rise);
	}
	.loss {
		stroke: var(--fall);
	}
	/* On a phone each idea becomes a small card of labelled figures. */
	@media (max-width: 40rem) {
		thead {
			position: absolute;
			width: 1px;
			height: 1px;
			overflow: hidden;
			clip-path: inset(50%);
		}
		tr {
			display: grid;
			grid-template-columns: 1fr 1fr;
			gap: 0.35rem 1rem;
			padding: 0.75rem 0;
			border-bottom: 1px solid var(--line);
		}
		th,
		td {
			border: 0;
			padding: 0;
		}
		th[scope='row'] {
			grid-column: 1 / -1;
			font-weight: 600;
		}
		td[data-label]::before {
			content: attr(data-label);
			display: block;
			color: var(--muted);
			font-size: 0.85rem;
		}
		.number {
			text-align: left;
		}
	}
	.reader {
		position: absolute;
		width: 1px;
		height: 1px;
		overflow: hidden;
		clip-path: inset(50%);
	}
</style>
