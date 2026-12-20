<script lang="ts">
	import { Action } from '#lib/api/action.svelte.ts';
	import { api, call, type Schemas } from '#lib/api/client.ts';
	import Notice from '#lib/components/Notice.svelte';
	import { formatDay, formatNet, formatPrice, formatShare, scopes, structures } from './format.ts';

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
		<h3>{structures[suggestion.structure]}</h3>
		{#if onchoose}
			<button type="button" aria-pressed={chosen} onclick={onchoose}>Show levels</button>
		{/if}
	</header>
	<ul>
		{#each suggestion.legs as leg (leg.ticker)}
			<li>
				{leg.side === 'buy' ? 'Buy' : 'Sell'}
				{leg.ticker}
				{#if leg.strike !== undefined}({leg.instrument}, strike {formatPrice(leg.strike)}){/if}
				at {formatPrice(leg.price)}
			</li>
		{/each}
	</ul>
	<dl>
		<dt>Net price</dt>
		<dd>{formatNet(suggestion.cost)}</dd>
		<dt>Largest profit</dt>
		<dd>{suggestion.max_profit === undefined ? 'No limit' : formatPrice(suggestion.max_profit)}</dd>
		<dt>Largest loss</dt>
		<dd>{formatPrice(suggestion.max_loss)}</dd>
		<dt>Break-even</dt>
		<dd>{suggestion.breakevens.map(formatPrice).join(' and ')}</dd>
		<dt>Expiry</dt>
		<dd>{formatDay(suggestion.expiry)}</dd>
	</dl>
	<div class="odds" role="group" aria-label="Three independent measures">
		<div>
			<strong>{formatShare(suggestion.prob_chart)}</strong>
			<span>of chart checks agree</span>
		</div>
		<div>
			<strong>{formatShare(suggestion.prob_theoretical)}</strong>
			<span>chance of profit in the pricing model</span>
		</div>
		<div>
			{#if history}
				<strong>{formatShare(history.rate)}</strong>
				<span>won in {history.cases} past cases, {scopes[history.scope]}</span>
			{:else}
				<strong>Unknown</strong>
				<span>fewer than 20 past cases</span>
			{/if}
		</div>
	</div>
	{#if status === 'open'}
		{#if executing}
			<form class="stack" onsubmit={execute}>
				<div class="row">
					<div class="field">
						<label for="q-{suggestion.id}">Units</label>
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
						<label for="p-{suggestion.id}">Net price {received ? 'received' : 'paid'} per unit</label>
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
						<label for="d-{suggestion.id}">Day</label>
						<input id="d-{suggestion.id}" type="date" min={suggestion.date} required bind:value={day} />
					</div>
				</div>
				<div class="field">
					<label for="n-{suggestion.id}">Notes</label>
					<textarea id="n-{suggestion.id}" rows="2" maxlength="1000" bind:value={notes}></textarea>
				</div>
				<div class="row">
					<button type="submit" disabled={action.busy}>Record trade</button>
					<button type="button" onclick={() => (executing = false)}>Cancel</button>
				</div>
			</form>
		{:else}
			<div class="row">
				<button type="button" onclick={() => (executing = true)}>I executed this</button>
				<button type="button" onclick={ignore} disabled={action.busy}>Ignore</button>
			</div>
		{/if}
	{:else if status === 'executed'}
		<p>Executed. <a href="/journal">Open the journal</a></p>
	{:else}
		<p class="hint">Ignored</p>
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
