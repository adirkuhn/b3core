<script lang="ts">
	import { invalidateAll } from '$app/navigation';
	import { Action } from '#lib/api/action.svelte.ts';
	import { api, call, type Schemas } from '#lib/api/client.ts';
	import Notice from '#lib/components/Notice.svelte';
	import { formatDay, formatMoney, formatPrice, formatWhole } from '#lib/i18n/format.ts';
	import { t } from '#lib/i18n/i18n.svelte.ts';
	import { structureName } from '#lib/market/format.ts';

	let { trade }: { trade: Schemas['Trade'] } = $props();
	const action = new Action();
	const reasons = {
		target: 'journal.reason_target',
		stop: 'journal.reason_stop',
		expiry: 'journal.reason_expiry',
		manual: 'journal.reason_manual'
	} as const satisfies Record<Schemas['ExitReason'], string>;
	/** A net price is positive when paid and negative when received. */
	const net = (n: number) =>
		t(n < 0 ? 'common.received' : 'common.paid', { amount: formatPrice(Math.abs(n)) });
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
		<h3><a href="/assets/{trade.underlying}">{trade.underlying}</a> {structureName(trade.structure)}</h3>
		<p>
			{t('journal.position', {
				quantity: formatWhole(trade.quantity),
				price: net(trade.entry_price),
				day: formatDay(trade.opened_on),
				expiry: formatDay(trade.expiry)
			})}
		</p>
		{#if trade.profit !== undefined && trade.exit_price !== undefined && trade.closed_on && trade.exit_reason}
			<p>
				{t('journal.closed_on', { reason: t(reasons[trade.exit_reason]), day: formatDay(trade.closed_on) })}
				<strong>
					{t(trade.profit < 0 ? 'journal.lost' : 'journal.won_amount', {
						amount: formatMoney(Math.abs(trade.profit))
					})}
				</strong>
			</p>
		{/if}
		{#if trade.notes}<p class="notes">{trade.notes}</p>{/if}
	</div>
	{#if trade.profit === undefined}
		{#if closing}
			<form class="stack" onsubmit={close}>
				<div class="row">
					<div class="field">
						<label for="p-{trade.id}">{t('journal.net_price')}</label>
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
						<label for="f-{trade.id}">{t('journal.money')}</label>
						<select id="f-{trade.id}" bind:value={flow}>
							<option value="received">{t('journal.received')}</option>
							<option value="paid">{t('journal.paid')}</option>
						</select>
					</div>
					<div class="field">
						<label for="d-{trade.id}">{t('journal.day')}</label>
						<input id="d-{trade.id}" type="date" min={trade.opened_on} required bind:value={day} />
					</div>
					<div class="field">
						<label for="r-{trade.id}">{t('journal.reason')}</label>
						<select id="r-{trade.id}" bind:value={reason}>
							{#each Object.entries(reasons) as [value, label] (value)}<option {value}>
									{t(label)}
								</option>{/each}
						</select>
					</div>
				</div>
				<div class="row">
					<button type="submit" disabled={action.busy}>{t('journal.record_end')}</button>
					<button type="button" onclick={() => (closing = false)}>{t('journal.cancel')}</button>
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
					{t('journal.close_trade')}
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
		padding: 1.25rem;
		background: var(--surface);
		border: 1px solid var(--line);
		border-radius: 6px;
	}
	h3 {
		font-size: 1.15rem;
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
