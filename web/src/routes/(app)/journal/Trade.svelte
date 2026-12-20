<script lang="ts">
	import { invalidateAll } from '$app/navigation';
	import { Action } from '#lib/api/action.svelte.ts';
	import { api, call, type Schemas } from '#lib/api/client.ts';
	import Notice from '#lib/components/Notice.svelte';
	import { formatDay, formatMoney, formatNet, formatWhole, structures } from '#lib/market/format.ts';

	let { trade }: { trade: Schemas['Trade'] } = $props();
	const action = new Action();
	const reasons: Record<Schemas['ExitReason'], string> = {
		target: 'Target reached',
		stop: 'Stop reached',
		expiry: 'Expired',
		manual: 'My decision'
	};
	let closing = $state(false);
	let price = $state(0);
	let flow = $state<'received' | 'paid'>('received');
	let day = $state(new Date().toLocaleDateString('en-CA', { timeZone: 'America/Sao_Paulo' }));
	let reason = $state<Schemas['ExitReason']>('target');

	function close(event: SubmitEvent) {
		event.preventDefault();
		return action.run(async () => {
			// Selling a position that has value brings money in. Buying back costs money.
			const body = { price: flow === 'received' ? price : -price, day, reason };
			await call(api.POST('/api/v1/trades/{id}/close', { params: { path: { id: trade.id } }, body }));
			closing = false;
			await invalidateAll();
		});
	}
</script>

<article>
	<div class="summary">
		<h3><a href="/assets/{trade.underlying}">{trade.underlying}</a> {structures[trade.structure]}</h3>
		<p>
			{formatWhole(trade.quantity)} units, {formatNet(trade.entry_price)} per unit on {formatDay(
				trade.opened_on
			)}, expires
			{formatDay(trade.expiry)}
		</p>
		{#if trade.profit !== undefined && trade.exit_price !== undefined && trade.closed_on && trade.exit_reason}
			<p>
				{reasons[trade.exit_reason]} on {formatDay(trade.closed_on)}:
				<strong>{formatMoney(Math.abs(trade.profit))} {trade.profit < 0 ? 'lost' : 'won'}</strong>
			</p>
		{/if}
		{#if trade.notes}<p class="notes">{trade.notes}</p>{/if}
	</div>
	{#if trade.profit === undefined}
		{#if closing}
			<form class="stack" onsubmit={close}>
				<div class="row">
					<div class="field">
						<label for="p-{trade.id}">Net price per unit</label>
						<input
							id="p-{trade.id}"
							type="number"
							min="0"
							max="1000000"
							step="0.01"
							required
							bind:value={price}
						/>
					</div>
					<div class="field">
						<label for="f-{trade.id}">Money</label>
						<select id="f-{trade.id}" bind:value={flow}>
							<option value="received">Received</option>
							<option value="paid">Paid</option>
						</select>
					</div>
					<div class="field">
						<label for="d-{trade.id}">Day</label>
						<input id="d-{trade.id}" type="date" min={trade.opened_on} required bind:value={day} />
					</div>
					<div class="field">
						<label for="r-{trade.id}">Reason</label>
						<select id="r-{trade.id}" bind:value={reason}>
							{#each Object.entries(reasons) as [value, label] (value)}<option {value}>{label}</option>{/each}
						</select>
					</div>
				</div>
				<div class="row">
					<button type="submit" disabled={action.busy}>Record the end</button>
					<button type="button" onclick={() => (closing = false)}>Cancel</button>
				</div>
			</form>
		{:else}
			<div>
				<button
					type="button"
					onclick={() => {
						flow = trade.entry_price < 0 ? 'paid' : 'received';
						closing = true;
					}}
				>
					Close trade
				</button>
			</div>
		{/if}
	{/if}
	<Notice error={action.error} />
</article>

<style>
	article {
		display: grid;
		gap: 0.75rem;
		padding-block: 1rem;
		border-top: 1px solid var(--line);
	}
	.summary {
		display: grid;
		gap: 0.25rem;
	}
	.notes {
		white-space: pre-line;
		color: var(--muted);
		overflow-wrap: anywhere;
	}
</style>
