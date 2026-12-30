<script lang="ts">
	import { Action } from '#lib/api/action.svelte.ts';
	import { api, call, type Schemas } from '#lib/api/client.ts';
	import HistoryBacktest from '#lib/backtest/HistoryBacktest.svelte';
	import Info from '#lib/components/Info.svelte';
	import Notice from '#lib/components/Notice.svelte';
	import { i18n, t } from '#lib/i18n/i18n.svelte.ts';
	import { formatMoney, formatPercent, formatShortMarketMoment, formatWhole } from '#lib/i18n/format.ts';
	import { formatDay, formatPrice, formatShare, scopeName, structureHelp, structureName } from './format.ts';
	import EntryReason from './EntryReason.svelte';
	import ExitSimulator from './ExitSimulator.svelte';
	import { reasonLine } from './evidence.ts';
	import Distances from './Distances.svelte';
	import Payoff from './Payoff.svelte';
	import { isEngineStructure } from './ideas.ts';
	import { fitUnits, lot } from './sizing.ts';
	import { outlookLines } from './outlook.ts';
	import { illiquid } from '#lib/realtime/live.ts';

	type Props = {
		suggestion: Schemas['Suggestion'];
		chosen?: boolean;
		onchoose?: () => void;
		size?: number;
		/** Names the asset, for a list with ideas of several. */
		named?: boolean;
		/** The delayed quote, only while it is newer than the last close. */
		quote?: Schemas['DelayedQuote'] | undefined;
		/** An idea at the prices of Profit: where each leg was priced. It is not saved, so it is not executed or ignored. */
		live?: {
			priced: Schemas['LiveLegPrice'][];
			spreads?: Map<string, Schemas['SpreadStat']> | undefined;
			/** The price of the share the legs were priced with, and when. */
			spot: number;
			quotedAt: string;
		};
	};
	let { suggestion, chosen = false, onchoose, size = 100, named = false, quote, live }: Props = $props();

	const action = new Action();
	let decided = $state<Schemas['SuggestionStatus']>();
	const status = $derived(decided ?? suggestion.status);
	let executing = $state(false);
	// svelte-ignore state_referenced_locally
	let quantity = $state(size);
	let typedPrice = $state<number>();
	let day = $state(new Date().toLocaleDateString('en-CA', { timeZone: 'America/Sao_Paulo' }));
	let notes = $state('');
	/** Each leg at its traded quantity and price, filled from the idea. */
	let legs = $state<{ ticker: string; side: 'buy' | 'sell'; quantity: number; price: number }[]>([]);
	let netOnly = $state(false);
	const received = $derived(suggestion.cost < 0);
	const price = $derived(typedPrice ?? Number(Math.abs(suggestion.cost).toFixed(2)));
	const path = $derived({ id: suggestion.id });
	const history = $derived(suggestion.prob_historical);
	const units = $derived(quantity >= 1 ? quantity : 1);
	const sized = $derived(suggestion.legs.map((l) => ({ ...l, quantity: units * (l.quantity ?? 1) })));
	const curve = $derived(suggestion.payoff?.map((p) => ({ price: p.price, profit: p.profit * units })));
	const levels = $derived(suggestion.levels);
	const targets = $derived([levels.target_lower, levels.target_upper].filter((n) => n !== undefined));
	const stops = $derived([levels.stop_lower, levels.stop_upper].filter((n) => n !== undefined));
	const marks = $derived([
		...targets.map((price) => ({
			price,
			kind: 'target' as const,
			label: t('idea.target_at', { price: formatPrice(price) })
		})),
		...stops.map((price) => ({
			price,
			kind: 'stop' as const,
			label: t('idea.stop_at', { price: formatPrice(price) })
		})),
		...(suggestion.plan?.danger === undefined
			? []
			: [
					{
						price: suggestion.plan.danger,
						kind: 'danger' as const,
						label: t('idea.danger_at', { price: formatPrice(suggestion.plan.danger) })
					}
				])
	]);

	const plan = $derived(suggestion.plan);
	// Legs of a live idea that kept the close: its cost mixes two books.
	const closed = $derived(live?.priced.filter((p) => p.priced !== 'profit').length ?? 0);
	const outlook = $derived(suggestion.outlook && outlookLines(suggestion.outlook));
	const reason = $derived(suggestion.outlook && reasonLine(suggestion.outlook));
	let explained = $state(false);
	let simulated = $state(false);
	const today = new Date().toLocaleDateString('en-CA', { timeZone: 'America/Sao_Paulo' });
	const priced = $derived(
		live
			? {
					spot: live.spot,
					day: new Date(live.quotedAt).toLocaleDateString('en-CA', { timeZone: 'America/Sao_Paulo' })
				}
			: { spot: suggestion.levels.entry, day: suggestion.date }
	);
	const returns = $derived(suggestion.returns);
	let risk = $state<number>();
	// A position that loses nothing at the expiry is sized by the capital it ties up.
	const atRisk = $derived(suggestion.max_loss === 0 ? suggestion.returns?.capital : suggestion.max_loss);
	const fits = $derived(risk === undefined ? undefined : fitUnits(risk, atRisk));

	const limit = (n: number | undefined) => (n === undefined ? t('idea.no_limit') : formatMoney(n * units));

	const ignore = () =>
		action.run(async () => {
			await call(api.POST('/api/v1/suggestions/{id}/ignore', { params: { path } }));
			decided = 'ignored';
		});

	function startExecuting() {
		legs = sized.map((l) => ({
			ticker: l.ticker,
			side: l.side,
			quantity: l.quantity,
			price: Number(l.price.toFixed(4))
		}));
		executing = true;
	}

	function execute(event: SubmitEvent) {
		event.preventDefault();
		return action.run(async () => {
			const body = netOnly
				? { quantity, price: received ? -price : price, day, ...(notes && { notes }) }
				: { quantity, day, ...(notes && { notes }), legs: legs.map((l) => ({ ...l })) };
			await call(api.POST('/api/v1/suggestions/{id}/trade', { params: { path }, body }));
			decided = 'executed';
			executing = false;
		});
	}
</script>

<article class={{ chosen }}>
	<header>
		<div>
			<h3>
				{#if named}<a href="/assets/{suggestion.underlying}">{suggestion.underlying}</a>{/if}
				{structureName(suggestion.structure)}
				<Info label={structureName(suggestion.structure)}>{structureHelp(suggestion.structure)}</Info>
			</h3>
			<p class="when">
				{#if named}{t('ideas.after', { day: formatDay(suggestion.date) })},{/if}
				{t('idea.expires', { day: formatDay(suggestion.expiry) })}
			</p>
			{#if suggestion.structure !== 'custom'}
				<p class="when">
					{t(`idea.iv.${suggestion.iv_bracket}`)}
					<Info label={t(`idea.iv.${suggestion.iv_bracket}`)}>{t('idea.iv.help')}</Info>
				</p>
			{/if}
		</div>
		{#if onchoose}
			<button type="button" aria-pressed={chosen} onclick={onchoose}>{t('idea.show_levels')}</button>
		{/if}
	</header>
	{#if closed}
		<p class="mixed" role="note">
			{closed === 1 ? t('live.mixed_one') : t('live.mixed_many', { count: closed })}
		</p>
	{/if}
	{#if outlook && suggestion.outlook}
		<div class={['outlook', suggestion.outlook.fit]} role="group" aria-label={t('outlook.label')}>
			<strong>{outlook.aim}</strong>
			<span>{outlook.fit}</span>
			<span>
				{outlook.timing}{#if reason}{' '}{reason}{/if}
			</span>
			{#if suggestion.outlook.evidence}
				<div>
					<button type="button" aria-expanded={explained} onclick={() => (explained = !explained)}>
						{t(explained ? 'reason.hide' : 'reason.show')}
					</button>
				</div>
				{#if explained}
					<EntryReason outlook={suggestion.outlook} breakevens={suggestion.breakevens} />
				{/if}
			{/if}
		</div>
	{/if}
	<dl class="figures">
		<div>
			<dt>{t(received ? 'idea.receive' : 'idea.pay')}</dt>
			<dd>{formatMoney(Math.abs(suggestion.cost) * units)}</dd>
		</div>
		<div class="gain">
			<dt>{t('idea.max_profit')}</dt>
			<dd>{limit(suggestion.max_profit)}</dd>
		</div>
		<div class="loss">
			<dt>{t('idea.max_loss')}</dt>
			<dd>{suggestion.max_loss === 0 ? t('idea.no_loss') : limit(suggestion.max_loss)}</dd>
		</div>
	</dl>
	{#if returns}
		<div class="returns" role="group" aria-label={t('idea.returns')}>
			<p class="caption">
				{t('idea.returns')}
				<Info label={t('idea.returns')}>{t('idea.returns.help')}</Info>
				<span>{t('idea.capital', { amount: formatMoney(returns.capital * units) })}</span>
			</p>
			<div>
				<strong>{formatPercent(returns.max)}</strong>
				<span>{t('idea.return_capital')}</span>
			</div>
			{#if suggestion.structure === 'rate_trade' && returns.per_year !== undefined}
				<div>
					<strong>{formatPercent(returns.per_year)}</strong>
					<span>{t('idea.return_year')}</span>
				</div>
			{/if}
			<div>
				<strong>{formatPercent(returns.cdi_share)}</strong>
				<span>{t('idea.return_cdi')}</span>
			</div>
			{#if returns.min_profit !== undefined}
				<p class="caption">{t('idea.min_profit', { amount: formatMoney(returns.min_profit * units) })}</p>
			{/if}
			{#if returns.fees !== undefined}
				<p class="caption">{t('idea.fees', { amount: formatMoney(returns.fees * units) })}</p>
			{/if}
		</div>
	{/if}
	<div class="sizing">
		<label class="size">
			<span>{t('idea.size')}</span>
			<input type="number" min="1" max="100000000" step={lot} bind:value={quantity} />
		</label>
		{#if atRisk !== undefined}
			<label class="size">
				<span>
					{t('idea.risk')}
					<Info label={t('idea.risk')}>{t('idea.risk.help')}</Info>
				</span>
				<input type="number" min="0" max="100000000" step="10" bind:value={risk} />
			</label>
			{#if fits !== undefined}
				<p class="fits" aria-live="polite">
					{#if fits > 0}
						{t('idea.fits', { units: formatWhole(fits) })}
						<button type="button" onclick={() => (quantity = fits ?? quantity)}>{t('idea.use_size')}</button>
					{:else}
						{t('idea.fits_none')}
					{/if}
				</p>
			{/if}
		{/if}
	</div>
	<table class="position">
		<caption class="reader">{t('idea.legs')}</caption>
		<thead>
			<tr>
				<th scope="col">{t('idea.leg')}</th>
				<th scope="col" class="number">{t('idea.leg_strike')}</th>
				<th scope="col" class="number">{t('idea.leg_expiry')}</th>
				<th scope="col" class="number">{t('idea.leg_price')}</th>
			</tr>
		</thead>
		<tbody>
			{#each suggestion.legs as leg, j (leg.ticker)}
				<tr>
					<th scope="row">
						{t(leg.side === 'buy' ? 'idea.buy' : 'idea.sell')}
						{formatWhole(units * (leg.quantity ?? 1))}
						<small>{leg.ticker} · {t(`idea.instrument_${leg.instrument}`)}</small>
					</th>
					<td class="number">{leg.strike === undefined ? '—' : formatPrice(leg.strike)}</td>
					<td class="expiry">
						{leg.instrument === 'stock' ? '—' : formatDay(leg.expiry ?? suggestion.expiry)}
					</td>
					<td class="price">
						{formatPrice(leg.price)}
						{#if live}
							{@render source(live.priced[j], live.spreads?.get(leg.ticker))}
						{:else}
							<small>{t('idea.priced_close', { day: formatDay(suggestion.date) })}</small>
						{/if}
					</td>
				</tr>
			{/each}
		</tbody>
	</table>
	<Payoff legs={sized} spot={suggestion.levels.entry} {marks} height={200} {curve} />
	{#if curve}<p class="hint">{t('idea.curve')}</p>{/if}
	{#if suggestion.expiry >= today}
		<div>
			<button type="button" aria-expanded={simulated} onclick={() => (simulated = !simulated)}>
				{t(simulated ? 'exit.close' : 'exit.open')}
			</button>
		</div>
		{#if simulated}<ExitSimulator {suggestion} {units} {priced} />{/if}
	{/if}
	<dl>
		<dt>{t('idea.breakeven')}</dt>
		<dd>
			{new Intl.ListFormat(i18n.locale, { type: 'conjunction' }).format(
				suggestion.breakevens.map(formatPrice)
			)}
		</dd>
		<dt>{t('idea.entry')}</dt>
		<dd>{formatPrice(suggestion.levels.entry)}</dd>
		{#if targets.length}
			<dt>{t('idea.target')}</dt>
			<dd>{targets.map(formatPrice).join(' · ')}</dd>
		{/if}
		{#if stops.length}
			<dt>{t('idea.stop')}</dt>
			<dd>{stops.map(formatPrice).join(' · ')}</dd>
		{/if}
	</dl>
	{#if plan}
		<section class="plan" aria-label={t('idea.plan')}>
			{#if plan.trigger}
				<p class="trigger">
					{t('idea.trigger', { setup: t(`setup.${plan.trigger}`) })}
					<Info label={t(`setup.${plan.trigger}`)}>{t(`setup.${plan.trigger}.help`)}</Info>
				</p>
			{/if}
			{#if plan.typical_move !== undefined && plan.priced_move !== undefined}
				<p class="trigger">
					{t('idea.results_move', {
						typical: formatPercent(plan.typical_move),
						priced: formatPercent(plan.priced_move)
					})}
				</p>
			{/if}
			{#if plan.roll && suggestion.levels.target_lower !== undefined && suggestion.levels.target_upper !== undefined}
				<p class="trigger">
					{t('idea.roll', {
						low: formatPrice(suggestion.levels.target_lower),
						high: formatPrice(suggestion.levels.target_upper)
					})}
				</p>
			{/if}
			<dl>
				<dt>{t('idea.exit_by')} <Info label={t('idea.exit_by')}>{t('idea.exit_by.help')}</Info></dt>
				<dd>{formatDay(plan.exit_by)}</dd>
				{#if plan.buy_back !== undefined}
					<dt>{t('idea.buy_back')} <Info label={t('idea.buy_back')}>{t('idea.buy_back.help')}</Info></dt>
					<dd>{formatPrice(plan.buy_back)}</dd>
				{/if}
				{#if plan.max_cost !== undefined}
					<dt>{t('idea.max_cost')} <Info label={t('idea.max_cost')}>{t('idea.max_cost.help')}</Info></dt>
					<dd>{formatPrice(plan.max_cost)}</dd>
				{/if}
				{#if plan.take_profit !== undefined}
					<dt>
						{t('idea.take_profit')}
						<Info label={t('idea.take_profit')}>{t('idea.take_profit.help')}</Info>
					</dt>
					<dd>{formatPrice(plan.take_profit)}</dd>
				{/if}
				{#if plan.partial_at !== undefined}
					<dt>
						{t('idea.partial_at')}
						<Info label={t('idea.partial_at')}>{t('idea.partial_at.help')}</Info>
					</dt>
					<dd>{formatPrice(plan.partial_at)}</dd>
				{/if}
				{#if plan.danger !== undefined}
					<dt>
						{t('idea.danger')}
						<Info label={t('idea.danger')}>{t('idea.danger.help')}</Info>
					</dt>
					<dd>{formatPrice(plan.danger)}</dd>
				{/if}
				{#if plan.profit_at_target !== undefined}
					<dt>
						{t('idea.profit_at_target')}
						<Info label={t('idea.profit_at_target')}>{t('idea.profit_at_target.help')}</Info>
					</dt>
					<dd>{formatMoney(plan.profit_at_target * units)}</dd>
				{/if}
				{#if plan.annual_rate !== undefined}
					<dt>
						{t('idea.annual_rate')}
						<Info label={t('idea.annual_rate')}>{t('idea.annual_rate.help')}</Info>
					</dt>
					<dd>{formatPercent(plan.annual_rate)}</dd>
				{/if}
				{#if plan.margin !== undefined}
					<dt>{t('idea.margin')} <Info label={t('idea.margin')}>{t('idea.margin.help')}</Info></dt>
					<dd>{formatMoney(plan.margin * units)}</dd>
				{/if}
				{#if plan.protection !== undefined}
					<dt>
						{t('idea.protection')}
						<Info label={t('idea.protection')}>{t('idea.protection.help')}</Info>
					</dt>
					<dd>{formatPercent(plan.protection)}</dd>
				{/if}
			</dl>
		</section>
	{/if}
	{#if quote}
		<Distances
			{quote}
			levels={[
				{ name: t('idea.entry'), price: levels.entry },
				...targets.map((price) => ({ name: t('idea.target'), price })),
				...stops.map((price) => ({ name: t('idea.stop'), price }))
			]}
		/>
	{/if}
	<div class="odds" role="group" aria-label={t('idea.measures')}>
		<div>
			<strong>{formatShare(suggestion.prob_chart)}</strong>
			<span>{t('idea.chart')}</span>
		</div>
		<div>
			<strong>{formatShare(suggestion.prob_theoretical)}</strong>
			<span>{t('idea.theoretical')}</span>
		</div>
		<div>
			{#if history}
				<strong>{formatShare(history.rate)}</strong>
				<span>{t('idea.historical', { cases: history.cases, scope: scopeName(history.scope) })}</span>
			{:else}
				<strong>—</strong>
				<span>{t('idea.few_cases')}</span>
			{/if}
		</div>
	</div>
	<div class="end">
		{#if live}
			<!-- Not saved: it is executed or ignored from the idea of the list. -->
		{:else if status === 'open'}
			{#if executing}
				<form class="stack" onsubmit={execute}>
					<label class="check">
						<input type="checkbox" bind:checked={netOnly} />
						{t('idea.net_only')}
					</label>
					{#if !netOnly}
						<table class="legs">
							<caption>{t('idea.legs_traded')}</caption>
							<thead>
								<tr>
									<th scope="col">{t('idea.leg')}</th>
									<th scope="col">{t('idea.leg_quantity')}</th>
									<th scope="col">{t('idea.leg_price')}</th>
								</tr>
							</thead>
							<tbody>
								{#each legs as leg, i (i)}
									<tr>
										<th scope="row">{t(`idea.side_${leg.side}`)} {leg.ticker}</th>
										<td>
											<input
												type="number"
												min="1"
												max="100000000"
												step="1"
												required
												aria-label={t('idea.quantity_of', { ticker: leg.ticker })}
												bind:value={leg.quantity}
											/>
										</td>
										<td>
											<input
												type="number"
												min="0"
												max="1000000"
												step="0.0001"
												required
												aria-label={t('idea.price_of', { ticker: leg.ticker })}
												bind:value={leg.price}
											/>
										</td>
									</tr>
								{/each}
							</tbody>
						</table>
					{/if}
					<div class="row">
						{#if netOnly}
							<div class="field">
								<label for="p-{suggestion.id}">
									{t(received ? 'idea.price_received' : 'idea.price_paid')}
								</label>
								<input
									id="p-{suggestion.id}"
									type="number"
									min="0"
									max="1000000"
									step="0.01"
									required
									value={price}
									oninput={(e) => (typedPrice = e.currentTarget.valueAsNumber)}
								/>
							</div>
						{/if}
						<div class="field">
							<label for="d-{suggestion.id}">{t('idea.day')}</label>
							<input id="d-{suggestion.id}" type="date" min={suggestion.date} required bind:value={day} />
						</div>
					</div>
					<div class="field">
						<label for="n-{suggestion.id}">{t('idea.notes')}</label>
						<textarea id="n-{suggestion.id}" rows="2" maxlength="1000" bind:value={notes}></textarea>
					</div>
					<div class="row">
						<button type="submit" disabled={action.busy}>{t('idea.record')}</button>
						<button type="button" onclick={() => (executing = false)}>{t('idea.cancel')}</button>
					</div>
				</form>
			{:else}
				<div class="row">
					<button type="button" class="main" onclick={startExecuting}>
						{t('idea.executed_it')}
					</button>
					<button type="button" onclick={ignore} disabled={action.busy}>{t('idea.ignore')}</button>
				</div>
			{/if}
		{:else if status === 'executed'}
			<p>{t('idea.executed')} <a href="/journal">{t('idea.open_journal')}</a></p>
		{:else}
			<p class="hint">{t('idea.ignored')}</p>
		{/if}
	</div>
	{#if isEngineStructure(suggestion.structure)}
		<div class="row">
			<HistoryBacktest ticker={suggestion.underlying} structure={suggestion.structure} />
		</div>
	{/if}
	<Notice error={action.error} />
</article>

{#snippet source(priced: Schemas['LiveLegPrice'] | undefined, spread: Schemas['SpreadStat'] | undefined)}
	<span class={['source', { profit: priced?.priced === 'profit' }]}>
		{priced?.priced === 'profit' && priced.quoted_at
			? t('live.priced_profit', { time: formatShortMarketMoment(priced.quoted_at) })
			: priced?.kept
				? t(`live.kept.${priced.kept}`)
				: t('live.priced_close')}
	</span>
	{#if illiquid(spread)}
		<span class="thin">{t('live.illiquid', { value: formatPercent(spread?.median ?? 0) })}</span>
	{/if}
{/snippet}

<style>
	.mixed {
		margin: 0;
		padding: 0.4rem 0.75rem;
		border-left: 4px solid var(--warn);
		border-radius: var(--radius);
		background: var(--warn-tint);
	}
	.source {
		display: block;
		color: var(--muted);
		font-size: 0.85em;
	}
	.source.profit {
		color: var(--ink);
		font-weight: 600;
	}
	.thin {
		display: block;
		color: var(--fall-text);
		font-size: 0.85em;
	}
	.outlook {
		display: grid;
		gap: 0.15rem;
		padding: 0.5rem 0.75rem;
		border-left: 4px solid var(--warn);
		border-radius: var(--radius);
		background: var(--warn-tint);
	}
	.outlook.for {
		border-color: var(--rise);
		background: var(--good-tint);
	}
	.outlook.against {
		border-color: var(--fall);
		background: var(--bad-tint);
	}
	.legs {
		width: 100%;
		border-collapse: collapse;
	}
	.legs caption {
		text-align: left;
		color: var(--muted);
		padding-bottom: 0.25rem;
	}
	.legs th,
	.legs td {
		padding: 0.25rem 0.5rem 0.25rem 0;
		text-align: left;
		font-weight: normal;
	}
	.legs input {
		width: 100%;
		min-width: 6rem;
	}
	.check {
		display: flex;
		gap: 0.5rem;
		align-items: center;
	}
	article {
		display: flex;
		flex-direction: column;
		gap: 1.1rem;
		height: 100%;
		padding: 1.25rem;
		background: var(--surface);
		border: 1px solid var(--line);
		border-radius: 6px;
	}
	.chosen {
		border-color: var(--accent);
	}
	header {
		display: flex;
		justify-content: space-between;
		align-items: start;
		gap: 1rem;
	}
	h3 {
		font-size: 1.25rem;
		line-height: 1.3;
	}
	.when {
		color: var(--muted);
	}
	button[aria-pressed='true'] {
		background: var(--good-tint);
	}
	.figures {
		display: grid;
		grid-template-columns: repeat(auto-fit, minmax(6.25rem, 1fr));
		gap: 0.75rem 0.5rem;
		padding: 0.85rem;
		border-radius: var(--radius);
		background: var(--paper);
	}
	.figures dd {
		margin: 0;
		font-size: 1.15rem;
		font-weight: 650;
		white-space: nowrap;
		line-height: 1.3;
	}
	.gain dd {
		color: var(--rise-text);
	}
	.loss dd {
		color: var(--fall-text);
	}
	.position :is(th, td) {
		padding: 0.5rem 0.4rem;
	}
	.position th[scope='row'] {
		color: inherit;
		white-space: normal;
	}
	.position :is(.price, .expiry) {
		text-align: right;
	}
	.position small {
		display: block;
		color: var(--muted);
		font-weight: 400;
		font-size: 0.85em;
	}
	.size {
		display: flex;
		align-items: center;
		gap: 0.75rem;
		color: var(--muted);
	}
	.size input {
		width: 8rem;
	}
	dl {
		grid-template-columns: max-content 1fr;
		gap: 0.25rem 1.5rem;
	}
	dd {
		margin-bottom: 0;
	}
	.returns {
		display: grid;
		grid-template-columns: repeat(3, 1fr);
		gap: 0.5rem 1rem;
	}
	.returns .caption {
		grid-column: 1 / -1;
		display: flex;
		flex-wrap: wrap;
		align-items: center;
		gap: 0.4rem;
		margin: 0;
		font-weight: 600;
	}
	.returns .caption span {
		margin-left: auto;
		font-weight: 400;
		color: var(--muted);
	}
	.returns strong {
		display: block;
		font-size: 1.15rem;
		line-height: 1.25;
		color: var(--rise-text);
	}
	.returns div span {
		font-size: 0.875rem;
		color: var(--muted);
	}
	.sizing {
		display: flex;
		flex-wrap: wrap;
		align-items: center;
		gap: 0.75rem 1.5rem;
	}
	.fits {
		display: flex;
		align-items: center;
		gap: 0.5rem;
		margin: 0;
	}
	.plan {
		padding-top: 1rem;
		border-top: 1px solid var(--line);
	}
	.trigger {
		margin: 0 0 0.5rem;
		font-weight: 600;
	}
	.odds {
		display: grid;
		grid-template-columns: repeat(3, 1fr);
		gap: 1rem;
		padding-top: 1rem;
		border-top: 1px solid var(--line);
	}
	.odds strong {
		display: block;
		font-size: 1.35rem;
		line-height: 1.2;
	}
	.odds span {
		display: block;
		font-size: 0.875rem;
		line-height: 1.35;
		color: var(--muted);
	}
	/* Cards in a row end with their buttons on one line. */
	.end {
		margin-top: auto;
	}
	.main {
		background: var(--accent);
		color: var(--on-accent);
	}
	.main:hover {
		filter: brightness(1.12);
	}
</style>
