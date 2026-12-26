<script lang="ts">
	import RunLegs from './RunLegs.svelte';
	import { Action } from '#lib/api/action.svelte.ts';
	import { api, call, type Schemas } from '#lib/api/client.ts';
	import Notice from '#lib/components/Notice.svelte';
	import { formatChange, formatDay, formatPrice, formatShare } from '#lib/i18n/format.ts';
	import { t } from '#lib/i18n/i18n.svelte.ts';
	import { structureName } from '#lib/market/format.ts';

	let { ticker, structure }: { ticker: string; structure: Schemas['EngineStructure'] } = $props();
	const action = new Action();
	let result = $state<Schemas['BacktestHistory']>();
	let dialog = $state<HTMLDialogElement>();

	const reasons = {
		stop: 'backtest.reason.stop',
		target: 'backtest.reason.target',
		take_profit: 'backtest.reason.take_profit',
		exit_by: 'backtest.reason.exit_by',
		expiry: 'backtest.reason.expiry',
		open: 'backtest.reason.open'
	} as const satisfies Record<Schemas['BacktestExit']['reason'], string>;

	function open() {
		dialog?.showModal();
		if (result?.underlying === ticker && result.structure === structure) return;
		result = undefined;
		return action.run(async () => {
			result = await call(
				api.GET('/api/v1/assets/{ticker}/backtest/history', {
					params: { path: { ticker }, query: { structure } }
				})
			);
		});
	}

	/** A profit per unit with its sign, so that a loss is not told by colour alone. */
	const signed = (n: number) => (n < 0 ? `−${formatPrice(-n)}` : `+${formatPrice(n)}`);
	const share = (n: number | undefined) => (n === undefined ? '—' : formatChange(n));
	const rate = (wins: number, runs: number) => (runs ? formatShare(wins / runs) : '—');
</script>

<button type="button" class="ghost" onclick={open}>{t('history_backtest.run')}</button>

<dialog bind:this={dialog} aria-labelledby="history-{ticker}-{structure}">
	<header>
		<h2 id="history-{ticker}-{structure}">
			{t('history_backtest.title', { structure: structureName(structure), ticker })}
		</h2>
		<button
			type="button"
			class="close"
			aria-label={t('history_backtest.close')}
			onclick={() => dialog?.close()}
		>
			×
		</button>
	</header>
	{#if action.busy}
		<p aria-live="polite">{t('history_backtest.running')}</p>
	{/if}
	<Notice error={action.error} />
	{#if result}
		{#if result.from && result.to}
			<p class="hint">
				{t('history_backtest.span', {
					sessions: result.sessions,
					from: formatDay(result.from),
					to: formatDay(result.to),
					step: result.step
				})}
			</p>
		{/if}
		{#if result.tally.runs + result.tally.open}
			<dl class="tally">
				<div>
					<dt>{t('history_backtest.wins')}</dt>
					<dd>
						{result.tally.wins} / {result.tally.runs}
						<small>{rate(result.tally.wins, result.tally.runs)}</small>
					</dd>
				</div>
				<div>
					<dt>{t('history_backtest.average')}</dt>
					<dd>{share(result.tally.average_return)}</dd>
				</div>
				<div>
					<dt>{t('history_backtest.worst')}</dt>
					<dd>{share(result.tally.worst_return)}</dd>
				</div>
				<div>
					<dt>{t('history_backtest.best')}</dt>
					<dd>{share(result.tally.best_return)}</dd>
				</div>
				<div>
					<dt>{t('history_backtest.held')}</dt>
					<dd>
						{result.tally.hold.wins} / {result.tally.hold.runs}
						<small>{share(result.tally.hold.average_return)}</small>
					</dd>
				</div>
			</dl>
			{#if result.tally.open}<p class="hint">{t('history_backtest.open', { n: result.tally.open })}</p>{/if}
			<!-- svelte-ignore a11y_no_noninteractive_tabindex -->
			<div class="scroll" role="region" aria-label={t('history_backtest.runs')} tabindex="0">
				<table>
					<thead>
						<tr>
							<th scope="col">{t('history_backtest.entry')}</th>
							<th scope="col">{t('backtest.exit')}</th>
							<th scope="col" class="number">{t('backtest.per_unit')}</th>
							<th scope="col" class="number">{t('backtest.of_capital')}</th>
							<th scope="col" class="number">{t('history_backtest.at_expiry')}</th>
						</tr>
					</thead>
					<tbody>
						{#each result.runs as run, i (i)}
							<tr>
								<th scope="row">
									{formatDay(run.date)}
									<small>{t('backtest.expires', { day: formatDay(run.expiry) })}</small>
								</th>
								<td>{t(reasons[run.exit.reason])} <small>{formatDay(run.exit.date)}</small></td>
								<td class="number">{signed(run.exit.profit)}</td>
								<td class="number">{share(run.exit.profit_share)}</td>
								<td class="number">{run.hold ? share(run.hold.profit_share) : '—'}</td>
							</tr>
							<tr class="legs">
								<td colspan="5">
									<details>
										<summary>{t('run_legs.details')}</summary>
										<RunLegs
											legs={run.legs ?? []}
											spot={run.spot}
											exit={run.exit}
											hold={run.hold}
											fates={run.fates}
										/>
									</details>
								</td>
							</tr>
						{/each}
					</tbody>
				</table>
			</div>
		{:else}
			<p>{t('history_backtest.none')}</p>
		{/if}
		<p class="hint">{t('history_backtest.caveat')}</p>
	{/if}
</dialog>

<style>
	.legs summary {
		cursor: pointer;
		color: var(--muted);
		font-size: 0.875rem;
	}
	.ghost {
		background: none;
		color: var(--ink);
		border: 1px solid var(--line);
	}
	dialog {
		width: min(52rem, calc(100vw - 2rem));
		max-height: calc(100vh - 2rem);
		border: 1px solid var(--line);
		border-radius: 0.5rem;
		background: var(--surface, Canvas);
		color: inherit;
		padding: 1rem 1.25rem;
	}
	dialog::backdrop {
		background: rgb(0 0 0 / 0.4);
	}
	header {
		display: flex;
		justify-content: space-between;
		gap: 1rem;
		align-items: start;
	}
	h2 {
		margin: 0;
		font-size: 1.15rem;
		white-space: normal;
	}
	.close {
		font-size: 1.25rem;
		line-height: 1;
	}
	.hint {
		color: var(--muted);
		white-space: normal;
	}
	.tally {
		display: flex;
		flex-wrap: wrap;
		gap: 0.5rem 1.5rem;
		margin: 0.75rem 0;
	}
	.tally dt {
		color: var(--muted);
		font-size: 0.85rem;
	}
	.tally dd {
		margin: 0;
		font-variant-numeric: tabular-nums;
		font-size: 1.1rem;
	}
	.scroll {
		overflow: auto;
		max-height: 50vh;
	}
	table {
		border-collapse: collapse;
		width: 100%;
	}
	th,
	td {
		padding: 0.35rem 0.75rem 0.35rem 0;
		border-bottom: 1px solid var(--line);
		text-align: left;
		white-space: nowrap;
	}
	thead th {
		white-space: normal;
		vertical-align: bottom;
	}
	.number {
		text-align: right;
		font-variant-numeric: tabular-nums;
	}
	small {
		color: var(--muted);
		display: block;
	}
	.tally small {
		display: inline;
	}
</style>
