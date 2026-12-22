<script lang="ts">
	import { api, ApiError, call, type Schemas } from '#lib/api/client.ts';
	import { describeError } from '#lib/api/messages.ts';
	import { t } from '#lib/i18n/i18n.svelte.ts';
	import {
		formatDay,
		formatDecimal,
		formatMoney,
		formatPercent,
		formatPrice,
		formatShare
	} from '#lib/i18n/format.ts';
	import { Action } from '#lib/api/action.svelte.ts';
	import Info from '#lib/components/Info.svelte';
	import Notice from '#lib/components/Notice.svelte';
	import Payoff from '#lib/market/Payoff.svelte';
	import StructureHistory from '#lib/market/StructureHistory.svelte';
	import SuggestionCard from '#lib/market/SuggestionCard.svelte';

	type Row = { side: 'buy' | 'sell'; ticker: string; quantity: number };
	type Props = { ticker: string; spot: number; options: Schemas['OptionQuote'][] };
	let { ticker, spot, options }: Props = $props();

	const maxLegs = 4;
	let rows = $state<Row[]>([]);
	let result = $state<Schemas['StrategyEvaluation']>();
	let error = $state('');
	let busy = $state(false);
	let saved = $state<Schemas['SavedStrategy']>();
	const saving = new Action();

	const save = () =>
		saving.run(async () => {
			const path = { ticker };
			const legs = rows.map((r) => ({ ...r }));
			saved = await call(
				api.POST('/api/v1/assets/{ticker}/strategies', { params: { path }, body: { legs } })
			);
		});
	const choices = $derived([
		{ ticker, label: t('builder.share', { ticker, price: formatPrice(spot) }) },
		...options
			.toSorted((a, b) => a.kind.localeCompare(b.kind) || a.strike - b.strike)
			.map((o) => ({
				ticker: o.ticker,
				label: t('builder.option', {
					ticker: o.ticker,
					kind: t(o.kind === 'call' ? 'chain.call' : 'chain.put'),
					strike: formatPrice(o.strike),
					price: formatPrice(o.close)
				})
			}))
	]);
	const free = (taken: string) =>
		choices.filter((c) => c.ticker === taken || !rows.some((r) => r.ticker === c.ticker));

	// Starts a new asset empty.
	$effect(() => {
		void ticker;
		rows = [];
	});

	// A change after saving needs another save.
	$effect(() => {
		void rows.map((r) => `${r.side}${r.ticker}${r.quantity}`).join();
		saved = undefined;
	});

	function add() {
		const next = free('').find((c) => c.ticker !== ticker) ?? free('')[0];
		if (next && rows.length < maxLegs) rows.push({ side: 'buy', ticker: next.ticker, quantity: 100 });
	}

	// Measures again a moment after the last change.
	$effect(() => {
		const legs = rows.map((r) => ({ ...r }));
		if (!legs.length || legs.some((l) => !(l.quantity >= 1 && l.quantity <= 100_000_000))) {
			result = undefined;
			error = '';
			return;
		}
		const timer = setTimeout(async () => {
			busy = true;
			try {
				const path = { ticker };
				result = await call(
					api.POST('/api/v1/assets/{ticker}/strategies/evaluate', { params: { path }, body: { legs } })
				);
				error = '';
			} catch (e) {
				result = undefined;
				error = e instanceof ApiError && e.fields.includes('legs') ? t('builder.invalid') : describeError(e);
			} finally {
				busy = false;
			}
		}, 300);
		return () => clearTimeout(timer);
	});

	const signed = (n: number) => (n < 0 ? `−${formatMoney(-n)}` : formatMoney(n));
</script>

<div class="builder">
	<section class="legs" aria-labelledby="legs">
		<h3 id="legs">{t('builder.legs')}</h3>
		<p class="hint">{t('builder.hint')}</p>
		{#each rows as row, i (i)}
			<fieldset class="row">
				<legend class="reader">{t('builder.leg', { n: i + 1 })}</legend>
				<div class="seg" role="group" aria-label={t('builder.side')}>
					<button type="button" aria-pressed={row.side === 'buy'} onclick={() => (row.side = 'buy')}>
						{t('idea.buy')}
					</button>
					<button type="button" aria-pressed={row.side === 'sell'} onclick={() => (row.side = 'sell')}>
						{t('idea.sell')}
					</button>
				</div>
				<label class="reader" for="leg-{i}">{t('builder.instrument')}</label>
				<select id="leg-{i}" bind:value={row.ticker}>
					{#each free(row.ticker) as c (c.ticker)}<option value={c.ticker}>{c.label}</option>{/each}
				</select>
				<label class="quantity">
					<span>{t('idea.units')}</span>
					<input type="number" min="1" max="100000000" step="100" bind:value={row.quantity} />
				</label>
				<button type="button" class="quiet" onclick={() => rows.splice(i, 1)}>{t('builder.remove')}</button>
			</fieldset>
		{/each}
		<div>
			<button type="button" onclick={add} disabled={rows.length >= maxLegs || !options.length}>
				{t('builder.add')}
			</button>
		</div>
		{#if !options.length}<p class="hint">{t('page.no_options')}</p>{/if}
		{#if error}<p class="error" role="alert">{error}</p>{/if}
	</section>

	{#if result}
		<section class="result" aria-labelledby="result" aria-busy={busy}>
			<h3 id="result">
				{result.cost < 0
					? t('builder.receive', { amount: formatMoney(-result.cost) })
					: t('builder.pay', { amount: formatMoney(result.cost) })}
			</h3>
			<p class="hint">
				{t('builder.prices', {
					day: formatDay(result.date),
					expiry: formatDay(result.expiry),
					sessions: result.sessions_to_expiry
				})}
			</p>
			<Payoff
				legs={result.legs}
				spot={result.spot}
				marks={result.breakevens.map((b) => ({
					price: b,
					label: t('builder.breakeven_at', { price: formatPrice(b) })
				}))}
			/>
			<dl>
				<dt>{t('idea.max_profit')}</dt>
				<dd>{result.max_profit === undefined ? t('idea.no_limit') : signed(result.max_profit)}</dd>
				<dt>{t('idea.max_loss')}</dt>
				<dd>{result.max_loss === undefined ? t('idea.no_limit') : formatMoney(result.max_loss)}</dd>
				<dt>{t('idea.breakeven')}</dt>
				<dd>{result.breakevens.length ? result.breakevens.map(formatPrice).join(' · ') : '—'}</dd>
				<dt>{t('idea.theoretical_label')}</dt>
				<dd>
					{result.prob_theoretical === undefined ? t('idea.unknown') : formatShare(result.prob_theoretical)}
				</dd>
				{#if result.returns}
					<dt>{t('idea.returns')} <Info label={t('idea.returns')}>{t('idea.returns.help')}</Info></dt>
					<dd>
						{formatPercent(result.returns.max)}
						{t('idea.return_capital')} · {formatPercent(result.returns.cdi_share)}
						{t('idea.return_cdi')}
						<br />{t('idea.capital', { amount: formatMoney(result.returns.capital) })}
					</dd>
				{/if}
				{#if result.greeks}
					<dt>{t('builder.greeks')}</dt>
					<dd>
						Δ {formatDecimal(result.greeks.delta)} · Γ {formatDecimal(result.greeks.gamma)} · Θ {signed(
							result.greeks.theta
						)} · ν {signed(result.greeks.vega)}
					</dd>
				{/if}
			</dl>
			{#if result.max_loss === undefined}<p class="warn">{t('builder.unlimited')}</p>{/if}
			<StructureHistory {ticker} legs={rows} />
			{#if saved}
				<p>{t('builder.saved')}</p>
				<SuggestionCard suggestion={saved.suggestion} size={saved.units} />
			{:else}
				<div>
					<button type="button" onclick={save} disabled={saving.busy || busy}>{t('builder.record')}</button>
				</div>
			{/if}
			<Notice error={saving.error} />
		</section>
	{/if}
</div>

<style>
	.builder {
		display: grid;
		grid-template-columns: repeat(auto-fit, minmax(min(100%, 32rem), 1fr));
		gap: 2rem 3rem;
		align-items: start;
	}
	section {
		display: grid;
		gap: 1rem;
		min-width: 0;
	}
	.row {
		display: flex;
		flex-wrap: wrap;
		align-items: end;
		gap: 0.6rem 0.9rem;
		margin: 0;
		padding: 0.9rem 1rem;
		border: 1px solid var(--line);
		border-radius: var(--radius);
		background: var(--surface);
	}
	.row select {
		flex: 1 1 16rem;
		width: auto;
	}
	.quantity {
		display: grid;
		gap: 0.2rem;
		color: var(--muted);
		font-size: 0.9rem;
	}
	.quantity input {
		width: 8rem;
	}
	.seg {
		display: inline-flex;
		border: 1px solid var(--line);
		border-radius: var(--radius);
		overflow: hidden;
	}
	.seg button {
		border: 0;
		border-radius: 0;
		background: none;
		color: var(--ink);
	}
	.seg button[aria-pressed='true'] {
		background: var(--accent);
		color: var(--on-accent);
	}
	.quiet {
		border: 1px solid var(--line);
		background: none;
		color: var(--ink);
	}
	.hint {
		color: var(--muted);
	}
	.error {
		color: var(--fall-text);
	}
	.warn {
		padding: 0.7rem 1rem;
		border-left: 4px solid var(--warn);
		background: var(--warn-tint);
	}
	.result h3 {
		font-size: 1.3rem;
	}
	dl {
		display: grid;
		grid-template-columns: max-content 1fr;
		gap: 0.5rem 1.5rem;
		margin: 0;
	}
	dt {
		color: var(--muted);
	}
	dd {
		margin: 0;
		font-weight: 600;
	}
	.reader {
		position: absolute;
		clip-path: inset(50%);
	}
</style>
