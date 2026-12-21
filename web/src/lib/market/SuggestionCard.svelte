<script lang="ts">
	import { Action } from '#lib/api/action.svelte.ts';
	import { api, call, type Schemas } from '#lib/api/client.ts';
	import Notice from '#lib/components/Notice.svelte';
	import { i18n, t } from '#lib/i18n/i18n.svelte.ts';
	import { formatDay, formatNet, formatPrice, formatShare, scopeName, structureName } from './format.ts';

	type Props = { suggestion: Schemas['Suggestion']; chosen?: boolean; onchoose?: () => void };
	let { suggestion, chosen = false, onchoose }: Props = $props();

	const action = new Action();
	let decided = $state<Schemas['SuggestionStatus']>();
	const status = $derived(decided ?? suggestion.status);
	let executing = $state(false);
	let quantity = $state(100);
	let typedPrice = $state<number>();
	let day = $state(new Date().toLocaleDateString('en-CA', { timeZone: 'America/Sao_Paulo' }));
	let notes = $state('');
	const received = $derived(suggestion.cost < 0);
	const price = $derived(typedPrice ?? Number(Math.abs(suggestion.cost).toFixed(2)));
	const path = $derived({ id: suggestion.id });
	const history = $derived(suggestion.prob_historical);

	const ignore = () =>
		action.run(async () => {
			await call(api.POST('/api/v1/suggestions/{id}/ignore', { params: { path } }));
			decided = 'ignored';
		});

	function execute(event: SubmitEvent) {
		event.preventDefault();
		return action.run(async () => {
			const body = { quantity, price: received ? -price : price, day, ...(notes && { notes }) };
			await call(api.POST('/api/v1/suggestions/{id}/trade', { params: { path }, body }));
			decided = 'executed';
			executing = false;
		});
	}
</script>

<article class={{ chosen }}>
	<header>
		<h3>{structureName(suggestion.structure)}</h3>
		{#if onchoose}
			<button type="button" aria-pressed={chosen} onclick={onchoose}>{t('idea.show_levels')}</button>
		{/if}
	</header>
	<ul>
		{#each suggestion.legs as leg (leg.ticker)}
			<li>
				{t(leg.side === 'buy' ? 'idea.buy' : 'idea.sell')}
				{leg.ticker}
				{#if leg.strike !== undefined}{t('idea.leg_strike', {
						instrument: leg.instrument,
						strike: formatPrice(leg.strike)
					})}{/if}
				{t('idea.at', { price: formatPrice(leg.price) })}
			</li>
		{/each}
	</ul>
	<dl>
		<dt>{t('idea.net')}</dt>
		<dd>{formatNet(suggestion.cost)}</dd>
		<dt>{t('idea.max_profit')}</dt>
		<dd>{suggestion.max_profit === undefined ? t('idea.no_limit') : formatPrice(suggestion.max_profit)}</dd>
		<dt>{t('idea.max_loss')}</dt>
		<dd>{formatPrice(suggestion.max_loss)}</dd>
		<dt>{t('idea.breakeven')}</dt>
		<dd>
			{new Intl.ListFormat(i18n.locale, { type: 'conjunction' }).format(
				suggestion.breakevens.map(formatPrice)
			)}
		</dd>
		<dt>{t('idea.expiry')}</dt>
		<dd>{formatDay(suggestion.expiry)}</dd>
	</dl>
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
				<strong>{t('idea.unknown')}</strong>
				<span>{t('idea.few_cases')}</span>
			{/if}
		</div>
	</div>
	{#if status === 'open'}
		{#if executing}
			<form class="stack" onsubmit={execute}>
				<div class="row">
					<div class="field">
						<label for="q-{suggestion.id}">{t('idea.units')}</label>
						<input
							id="q-{suggestion.id}"
							type="number"
							min="1"
							max="100000000"
							step="1"
							required
							bind:value={quantity}
						/>
					</div>
					<div class="field">
						<label for="p-{suggestion.id}">{t(received ? 'idea.price_received' : 'idea.price_paid')}</label>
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
				<button type="button" onclick={() => (executing = true)}>{t('idea.executed_it')}</button>
				<button type="button" onclick={ignore} disabled={action.busy}>{t('idea.ignore')}</button>
			</div>
		{/if}
	{:else if status === 'executed'}
		<p>{t('idea.executed')} <a href="/journal">{t('idea.open_journal')}</a></p>
	{:else}
		<p class="hint">{t('idea.ignored')}</p>
	{/if}
	<Notice error={action.error} />
</article>

<style>
	article {
		display: grid;
		gap: 0.9rem;
		align-content: start;
		padding: 1rem;
		background: var(--surface);
		border: 1px solid var(--line);
		border-radius: var(--radius);
	}
	.chosen {
		border-color: var(--accent);
	}
	header {
		display: flex;
		justify-content: space-between;
		align-items: center;
		gap: 1rem;
	}
	button[aria-pressed='true'] {
		background: var(--good-tint);
	}
	ul {
		margin: 0;
		padding: 0;
		list-style: none;
	}
	dl {
		grid-template-columns: max-content 1fr;
		gap: 0.15rem 1.5rem;
	}
	dd {
		margin-bottom: 0;
	}
	.odds {
		display: grid;
		grid-template-columns: repeat(3, 1fr);
		gap: 1rem;
		padding-top: 0.75rem;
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
</style>
