<script lang="ts">
	import { invalidateAll } from '$app/navigation';
	import { Action } from '#lib/api/action.svelte.ts';
	import { api, call, type Schemas } from '#lib/api/client.ts';
	import Notice from '#lib/components/Notice.svelte';
	import { formatDay, formatMoney, formatPrice, formatWhole } from '#lib/i18n/format.ts';
	import { t } from '#lib/i18n/i18n.svelte.ts';
	import { canDust, today } from '#lib/journal/legs.ts';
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
	const open = $derived(trade.profit === undefined);
	const legs = $derived(trade.legs ?? []);
	const path = $derived({ id: trade.id });

	// Closing the whole trade, for trades entered by their net price.
	let closing = $state(false);
	let price = $state(0);
	let flow = $state<'received' | 'paid'>('received');
	let day = $state(today());
	let reason = $state<Schemas['ExitReason']>('target');

	function close(event: SubmitEvent) {
		event.preventDefault();
		return action.run(async () => {
			// Selling a position that has value brings money in. Buying back costs money.
			const body = { price: flow === 'received' ? price : -price, day, reason };
			await call(api.POST('/api/v1/trades/{id}/close', { params: { path }, body }));
			closing = false;
			await invalidateAll();
		});
	}

	// Closing one leg.
	let closingLeg = $state<number>();
	let legPrice = $state(0);

	function startClosing(leg: Schemas['TradeLeg']) {
		legPrice = leg.last_price ?? 0;
		day = today();
		reason = 'target';
		closingLeg = leg.position;
	}

	function closeLeg(event: SubmitEvent) {
		event.preventDefault();
		const position = closingLeg;
		if (position === undefined) return;
		return action.run(async () => {
			await call(
				api.POST('/api/v1/trades/{id}/legs/{position}/exit', {
					params: { path: { id: trade.id, position } },
					body: { price: legPrice, day, reason }
				})
			);
			closingLeg = undefined;
			await invalidateAll();
		});
	}

	const dust = (position: number) =>
		action.run(async () => {
			await call(
				api.POST('/api/v1/trades/{id}/legs/{position}/exit', {
					params: { path: { id: trade.id, position } },
					body: { dust: true }
				})
			);
			await invalidateAll();
		});

	const reopen = (position: number) =>
		action.run(async () => {
			await call(
				api.DELETE('/api/v1/trades/{id}/legs/{position}/exit', {
					params: { path: { id: trade.id, position } }
				})
			);
			await invalidateAll();
		});

	// Correcting the entry.
	let editing = $state(false);
	let units = $state(1);
	let openedOn = $state('');
	let notes = $state('');
	let entries = $state<{ ticker: string; quantity: number; price: number }[]>([]);

	function startEditing() {
		units = trade.quantity;
		openedOn = trade.opened_on;
		notes = trade.notes;
		price = Math.abs(trade.entry_price);
		flow = trade.entry_price < 0 ? 'received' : 'paid';
		entries = legs.map((l) => ({ ticker: l.ticker, quantity: l.quantity, price: l.entry_price }));
		editing = true;
	}

	function save(event: SubmitEvent) {
		event.preventDefault();
		return action.run(async () => {
			const common = { quantity: units, day: openedOn, ...(notes && { notes }) };
			const body = legs.length
				? { ...common, legs: entries.map((e) => ({ quantity: e.quantity, price: e.price })) }
				: { ...common, price: flow === 'received' ? -price : price };
			await call(api.PUT('/api/v1/trades/{id}', { params: { path }, body }));
			editing = false;
			await invalidateAll();
		});
	}

	const result = (amount: number, gain: string, loss: string) =>
		t((amount < 0 ? loss : gain) as Parameters<typeof t>[0], { amount: formatMoney(Math.abs(amount)) });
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
		{#if legs.length}
			<p class="results">
				{#if trade.realised_profit !== undefined}
					<span>{result(trade.realised_profit, 'journal.realised_gain', 'journal.realised_loss')}</span>
				{/if}
				{#if open}
					<span>
						{trade.open_profit === undefined
							? t('journal.open_unknown')
							: result(trade.open_profit, 'journal.open_gain', 'journal.open_loss')}
					</span>
				{/if}
			</p>
		{/if}
		{#if trade.notes}<p class="notes">{trade.notes}</p>{/if}
	</div>

	{#if legs.length}
		<!-- svelte-ignore a11y_no_noninteractive_tabindex -->
		<div class="scroll" role="region" aria-label={t('journal.legs')} tabindex="0">
			<table>
				<thead>
					<tr>
						<th scope="col">{t('journal.leg')}</th>
						<th scope="col" class="number">{t('journal.leg_quantity')}</th>
						<th scope="col" class="number">{t('journal.leg_entry')}</th>
						<th scope="col" class="number">{t('journal.leg_now')}</th>
						<th scope="col"><span class="sr-only">{t('journal.leg_actions')}</span></th>
					</tr>
				</thead>
				<tbody>
					{#each legs as leg (leg.position)}
						<tr>
							<th scope="row">
								{t(`idea.side_${leg.side}`)}
								{leg.ticker}
								{#if leg.strike !== undefined}
									<small>
										{t('journal.leg_detail', {
											strike: formatPrice(leg.strike),
											expiry: formatDay(leg.expiry)
										})}
									</small>
								{/if}
							</th>
							<td class="number">{formatWhole(leg.quantity)}</td>
							<td class="number">{formatPrice(leg.entry_price)}</td>
							<td class="number">
								{#if leg.exit_day !== undefined && leg.exit_price !== undefined}
									{leg.dust
										? t('journal.dust_on', { day: formatDay(leg.exit_day) })
										: t('journal.exited', {
												price: formatPrice(leg.exit_price),
												day: formatDay(leg.exit_day)
											})}
								{:else if leg.last_price !== undefined && leg.last_day}
									{t('journal.last_close', {
										price: formatPrice(leg.last_price),
										day: formatDay(leg.last_day)
									})}
								{:else}
									—
								{/if}
							</td>
							<td class="actions">
								{#if leg.exit_day === undefined}
									<button
										type="button"
										aria-label={t('journal.close_leg', { ticker: leg.ticker })}
										onclick={() => startClosing(leg)}
									>
										{t('journal.close')}
									</button>
									{#if canDust(leg, today())}
										<button
											type="button"
											aria-label={t('journal.dust_leg', { ticker: leg.ticker })}
											disabled={action.busy}
											onclick={() => dust(leg.position)}
										>
											{t('journal.dust')}
										</button>
									{/if}
								{:else}
									<button
										type="button"
										aria-label={t('journal.undo_leg', { ticker: leg.ticker })}
										disabled={action.busy}
										onclick={() => reopen(leg.position)}
									>
										{t('journal.undo')}
									</button>
								{/if}
							</td>
						</tr>
					{/each}
				</tbody>
			</table>
		</div>
		{#if closingLeg !== undefined}
			<form class="stack" onsubmit={closeLeg}>
				<div class="row">
					<div class="field">
						<label for="lp-{trade.id}">{t('journal.exit_price')}</label>
						<input
							id="lp-{trade.id}"
							type="number"
							min="0"
							max="1000000"
							step="0.0001"
							required
							bind:value={legPrice}
						/>
					</div>
					<div class="field">
						<label for="ld-{trade.id}">{t('journal.day')}</label>
						<input id="ld-{trade.id}" type="date" min={trade.opened_on} required bind:value={day} />
					</div>
					<div class="field">
						<label for="lr-{trade.id}">{t('journal.reason')}</label>
						<select id="lr-{trade.id}" bind:value={reason}>
							{#each Object.entries(reasons) as [value, label] (value)}<option {value}>
									{t(label)}
								</option>{/each}
						</select>
					</div>
				</div>
				<div class="row">
					<button type="submit" disabled={action.busy}>{t('journal.record_exit')}</button>
					<button type="button" onclick={() => (closingLeg = undefined)}>{t('journal.cancel')}</button>
				</div>
			</form>
		{/if}
	{/if}

	{#if open}
		{#if editing}
			<form class="stack" onsubmit={save}>
				<div class="row">
					<div class="field">
						<label for="u-{trade.id}">{t('journal.units')}</label>
						<input
							id="u-{trade.id}"
							type="number"
							min="1"
							max="100000000"
							step="1"
							required
							bind:value={units}
						/>
					</div>
					<div class="field">
						<label for="o-{trade.id}">{t('journal.entry_day')}</label>
						<input id="o-{trade.id}" type="date" max={trade.expiry} required bind:value={openedOn} />
					</div>
					{#if !legs.length}
						<div class="field">
							<label for="ep-{trade.id}">{t('journal.net_price')}</label>
							<input
								id="ep-{trade.id}"
								type="number"
								min="0"
								max="1000000"
								step="0.01"
								required
								bind:value={price}
							/>
						</div>
						<div class="field">
							<label for="ef-{trade.id}">{t('journal.money')}</label>
							<select id="ef-{trade.id}" bind:value={flow}>
								<option value="received">{t('journal.received')}</option>
								<option value="paid">{t('journal.paid')}</option>
							</select>
						</div>
					{/if}
				</div>
				{#each entries as entry, i (i)}
					<div class="row">
						<div class="field">
							<label for="eq-{trade.id}-{i}">{t('idea.quantity_of', { ticker: entry.ticker })}</label>
							<input
								id="eq-{trade.id}-{i}"
								type="number"
								min="1"
								max="100000000"
								step="1"
								required
								bind:value={entry.quantity}
							/>
						</div>
						<div class="field">
							<label for="er-{trade.id}-{i}">{t('journal.entry_price_of', { ticker: entry.ticker })}</label>
							<input
								id="er-{trade.id}-{i}"
								type="number"
								min="0"
								max="1000000"
								step="0.0001"
								required
								bind:value={entry.price}
							/>
						</div>
					</div>
				{/each}
				<div class="field">
					<label for="en-{trade.id}">{t('idea.notes')}</label>
					<textarea id="en-{trade.id}" rows="2" maxlength="1000" bind:value={notes}></textarea>
				</div>
				<div class="row">
					<button type="submit" disabled={action.busy}>{t('journal.save')}</button>
					<button type="button" onclick={() => (editing = false)}>{t('journal.cancel')}</button>
				</div>
			</form>
		{:else if closing}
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
			<div class="row">
				{#if !legs.length}
					<button
						type="button"
						onclick={() => {
							price = 0;
							day = today();
							flow = trade.entry_price < 0 ? 'paid' : 'received';
							closing = true;
						}}
					>
						{t('journal.close_trade')}
					</button>
				{/if}
				<button type="button" onclick={startEditing}>{t('journal.edit_entry')}</button>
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
	.results {
		display: flex;
		flex-wrap: wrap;
		gap: 1rem;
		font-weight: 600;
	}
	.notes {
		white-space: pre-line;
		color: var(--muted);
		overflow-wrap: anywhere;
	}
	table {
		width: 100%;
		border-collapse: collapse;
	}
	th,
	td {
		padding: 0.35rem 0.5rem 0.35rem 0;
		text-align: left;
		font-weight: normal;
		vertical-align: top;
	}
	.number {
		text-align: right;
		font-variant-numeric: tabular-nums;
	}
	small {
		display: block;
		color: var(--muted);
	}
	.actions {
		display: flex;
		flex-wrap: wrap;
		gap: 0.35rem;
		justify-content: flex-end;
	}
	.sr-only {
		position: absolute;
		width: 1px;
		height: 1px;
		overflow: hidden;
		clip-path: inset(50%);
	}
</style>
