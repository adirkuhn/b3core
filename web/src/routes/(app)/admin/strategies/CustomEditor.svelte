<script lang="ts">
	import { goto, invalidateAll } from '$app/navigation';
	import { Action } from '#lib/api/action.svelte.ts';
	import { api, ApiError, call, type Schemas } from '#lib/api/client.ts';
	import Confirm from '#lib/components/Confirm.svelte';
	import { t } from '#lib/i18n/i18n.svelte.ts';
	import { formatDay, formatNet, formatPercent, formatPrice } from '#lib/market/format.ts';
	import {
		addLeg,
		bodyOf,
		draftOf,
		emptyDraft,
		inPercent,
		maxLegs,
		needsLater,
		removeLeg
	} from './custom.ts';

	type Props = { strategy?: Schemas['CatalogStrategy'] };
	let { strategy }: Props = $props();
	const custom = $derived(strategy?.custom);

	let draft = $state(emptyDraft());
	$effect.pre(() => {
		if (custom && strategy) draft = draftOf(custom, strategy.enabled);
	});

	const regimes: Schemas['Regime'][] = [
		'uptrend',
		'bullish_reversal',
		'range',
		'bearish_reversal',
		'downtrend'
	];
	const brackets = ['low', 'middle', 'high'] as const;
	const action = new Action();
	let refused = $state('');

	async function save(event: SubmitEvent) {
		event.preventDefault();
		refused = '';
		const built = bodyOf(draft);
		if (!built.ok) {
			refused = built.field;
			return;
		}
		await action.run(
			async () => {
				try {
					if (strategy && custom) {
						await call(
							api.PUT('/api/v1/admin/strategies/{strategy}', {
								params: { path: { strategy: strategy.structure } },
								body: built.body
							})
						);
						await invalidateAll();
					} else {
						const made = await call(api.POST('/api/v1/admin/strategies', { body: built.body }));
						await goto(`/admin/strategies/${encodeURIComponent(made.structure)}`);
					}
				} catch (e) {
					if (e instanceof ApiError) refused = e.fields[0] ?? '';
					throw e;
				}
			},
			t(custom ? 'admin.saved' : 'custom.created')
		);
	}

	const remove = () =>
		action.run(async () => {
			if (!strategy) return;
			await call(
				api.DELETE('/api/v1/admin/strategies/{strategy}', {
					params: { path: { strategy: strategy.structure } }
				})
			);
			await goto('/admin/strategies');
		}, t('custom.deleted'));

	// The preview runs the engine on one asset with the legs as typed.
	const trying = new Action();
	let ticker = $state('PETR4');
	let preview = $state<Schemas['StrategyPreview']>();

	function tryIt(event: SubmitEvent) {
		event.preventDefault();
		const built = bodyOf(draft);
		if (!built.ok) {
			refused = built.field;
			return;
		}
		refused = '';
		return trying.run(async () => {
			preview = await call(
				api.POST('/api/v1/strategies/preview', {
					body: { ticker: ticker.trim().toUpperCase(), template: built.body.template }
				})
			);
		});
	}

	const idea = $derived(preview?.ideas[0]);
	const toggle = <T,>(list: T[], value: T) =>
		list.includes(value) ? list.filter((v) => v !== value) : [...list, value];
</script>

<div class="editor">
	<form onsubmit={save} aria-labelledby="custom-title">
		<label class="field">
			<span>{t('custom.name')}</span>
			<input
				bind:value={draft.name}
				minlength="3"
				maxlength="60"
				required
				aria-invalid={refused === 'name'}
			/>
		</label>
		<label class="field">
			<span>{t('custom.description')}</span>
			<textarea bind:value={draft.description} maxlength="500" rows="3" aria-describedby="description-help"
			></textarea>
			<small id="description-help">{t('custom.description_help')}</small>
		</label>
		<label class="switch">
			<input type="checkbox" bind:checked={draft.enabled} />
			<span>{t('custom.enabled')}</span>
		</label>

		<fieldset>
			<legend>{t('custom.legs')}</legend>
			{#each draft.legs as leg, i (i)}
				<div class="leg" role="group" aria-label={t('custom.leg', { n: i + 1 })}>
					<span class="number" aria-hidden="true">{i + 1}</span>
					<label>
						<span>{t('custom.side')}</span>
						<select bind:value={leg.side}>
							<option value="buy">{t('custom.side.buy')}</option>
							<option value="sell">{t('custom.side.sell')}</option>
						</select>
					</label>
					<label>
						<span>{t('custom.ratio')}</span>
						<input
							class="short"
							type="number"
							min="1"
							max="10"
							step="1"
							bind:value={leg.ratio}
							aria-invalid={refused === `template.legs.${i}.ratio`}
						/>
					</label>
					<label>
						<span>{t('custom.instrument')}</span>
						<select bind:value={leg.instrument}>
							<option value="call">{t('custom.instrument.call')}</option>
							<option value="put">{t('custom.instrument.put')}</option>
							<option value="stock">{t('custom.instrument.stock')}</option>
						</select>
					</label>
					{#if leg.instrument !== 'stock'}
						<label>
							<span>{t('custom.strike')}</span>
							<select bind:value={leg.strike}>
								<option value="atm">{t('custom.strike.atm')}</option>
								<option value="delta">{t('custom.strike.delta')}</option>
								<option value="distance">{t('custom.strike.distance')}</option>
								{#if i > 0}<option value="from_leg">{t('custom.strike.from_leg')}</option>{/if}
							</select>
						</label>
						{#if leg.strike === 'from_leg'}
							<label>
								<span>{t('custom.from')}</span>
								<select bind:value={leg.from} aria-invalid={refused === `template.legs.${i}.from`}>
									{#each draft.legs.slice(0, i) as other, j (j)}
										{#if other.instrument !== 'stock'}<option value={String(j)}>{j + 1}</option>{/if}
									{/each}
								</select>
							</label>
						{/if}
						{#if leg.strike !== 'atm'}
							<label>
								<span>{inPercent(leg.strike) ? t('custom.value_percent') : t('custom.value_delta')}</span>
								<input
									class="short"
									type="number"
									step="any"
									min={inPercent(leg.strike) ? -50 : 0.01}
									max={inPercent(leg.strike) ? 50 : 0.99}
									bind:value={leg.value}
									aria-invalid={refused === `template.legs.${i}.value`}
								/>
							</label>
						{/if}
						<label class="inline">
							<input type="checkbox" bind:checked={leg.later} />
							<span>{t('custom.later')}</span>
						</label>
					{/if}
					<button
						type="button"
						class="quiet"
						disabled={draft.legs.length <= 1}
						aria-label={t('custom.remove_leg', { n: i + 1 })}
						onclick={() => removeLeg(draft, i)}
					>
						×
					</button>
				</div>
			{/each}
			<button
				type="button"
				class="quiet"
				disabled={draft.legs.length >= maxLegs}
				onclick={() => addLeg(draft)}
			>
				{t('custom.add_leg')}
			</button>
		</fieldset>

		<fieldset>
			<legend>{t('custom.when')}</legend>
			<p class="help">{t('custom.when_help')}</p>
			<div class="choices" role="group" aria-label={t('custom.regimes')}>
				<span class="label">{t('custom.regimes')}</span>
				{#each regimes as r (r)}
					<label class="inline">
						<input
							type="checkbox"
							checked={draft.regimes.includes(r)}
							onchange={() => (draft.regimes = toggle(draft.regimes, r))}
						/>
						<span>{t(`regime.${r}`)}</span>
					</label>
				{/each}
			</div>
			<div class="choices" role="group" aria-label={t('custom.brackets')}>
				<span class="label">{t('custom.brackets')}</span>
				{#each brackets as b (b)}
					<label class="inline">
						<input
							type="checkbox"
							checked={draft.brackets.includes(b)}
							onchange={() => (draft.brackets = toggle(draft.brackets, b))}
						/>
						<span>{t(`idea.iv.${b}`)}</span>
					</label>
				{/each}
			</div>
			<label class="field">
				<span>{t('custom.direction')}</span>
				<select bind:value={draft.direction}>
					<option value="">{t('custom.direction.any')}</option>
					<option value="bullish">{t('custom.direction.bullish')}</option>
					<option value="bearish">{t('custom.direction.bearish')}</option>
				</select>
			</label>
			<label class="inline">
				<input type="checkbox" bind:checked={draft.beforeResults} />
				<span>{t('custom.before_results')}</span>
			</label>
		</fieldset>

		<fieldset>
			<legend>{t('custom.expiry')}</legend>
			<div class="window" aria-invalid={refused === 'template.expiry'}>
				<label>
					<span>{t('custom.nearest')}</span><input
						class="short"
						type="number"
						min="1"
						max="250"
						bind:value={draft.expiryNearest}
					/>
				</label>
				<label>
					<span>{t('custom.typical')}</span><input
						class="short"
						type="number"
						min="1"
						max="250"
						bind:value={draft.expiryTypical}
					/>
				</label>
				<label>
					<span>{t('custom.farthest')}</span><input
						class="short"
						type="number"
						min="1"
						max="250"
						bind:value={draft.expiryFarthest}
					/>
				</label>
			</div>
			{#if needsLater(draft)}
				<p class="label">{t('custom.later_expiry')}</p>
				<div class="window" aria-invalid={refused === 'template.later_expiry'}>
					<label>
						<span>{t('custom.nearest')}</span><input
							class="short"
							type="number"
							min="1"
							max="250"
							bind:value={draft.laterNearest}
						/>
					</label>
					<label>
						<span>{t('custom.typical')}</span><input
							class="short"
							type="number"
							min="1"
							max="250"
							bind:value={draft.laterTypical}
						/>
					</label>
					<label>
						<span>{t('custom.farthest')}</span><input
							class="short"
							type="number"
							min="1"
							max="250"
							bind:value={draft.laterFarthest}
						/>
					</label>
				</div>
			{/if}
		</fieldset>

		<fieldset>
			<legend>{t('custom.exits')}</legend>
			<label class="field">
				<span>{t('custom.take_profit')}</span>
				<input
					class="short"
					type="number"
					min="0"
					max="100"
					step="any"
					placeholder={t('custom.none')}
					bind:value={draft.takeProfit}
				/>
			</label>
			<label class="field">
				<span>{t('custom.stop_loss')}</span>
				<input
					class="short"
					type="number"
					min="0"
					max="100"
					step="any"
					placeholder={t('custom.none')}
					bind:value={draft.stopLoss}
				/>
			</label>
			<label class="field">
				<span>{t('custom.exit_sessions')}</span>
				<input
					class="short"
					type="number"
					min="0"
					max="60"
					step="1"
					placeholder="1"
					bind:value={draft.exitSessions}
				/>
			</label>
		</fieldset>

		<div class="actions">
			<button type="submit" disabled={action.busy}>{t('custom.save')}</button>
			{#if strategy && custom}
				<Confirm
					label={t('custom.delete')}
					question={t('custom.delete_question')}
					confirm={t('custom.delete')}
					busy={action.busy}
					onconfirm={remove}
				/>
			{/if}
		</div>
		{#if refused}<p class="error" role="alert">{t('custom.refused', { field: refused })}</p>{/if}
		{#if action.error}<p class="error" role="alert">{action.error}</p>{/if}
		{#if action.done}<p role="status">{action.done}</p>{/if}
	</form>

	<aside aria-labelledby="preview-title">
		<h2 id="preview-title">{t('custom.preview')}</h2>
		<p class="help">{t('custom.preview_intro')}</p>
		<form class="try" onsubmit={tryIt}>
			<label>
				<span>{t('custom.preview_ticker')}</span>
				<input class="short" bind:value={ticker} maxlength="12" required />
			</label>
			<button type="submit" disabled={trying.busy}>{t('custom.preview_run')}</button>
		</form>
		{#if trying.error}<p class="error" role="alert">{trying.error}</p>{/if}
		<div aria-live="polite">
			{#if preview}
				{#if idea}
					<p>
						{t('custom.preview_idea', {
							ticker: preview.underlying,
							date: formatDay(preview.date),
							expiry: formatDay(idea.expiry)
						})}
					</p>
					<ul class="legs">
						{#each idea.legs as l, i (i)}
							<li>
								{t(`custom.side.${l.side}`)}
								{l.quantity}
								{l.ticker}
								{#if l.strike}· {formatPrice(l.strike)}{/if}
								· {formatPrice(l.price)}
							</li>
						{/each}
					</ul>
					<dl>
						<dt>{t('custom.cost')}</dt>
						<dd>{formatNet(idea.cost)}</dd>
						<dt>{t('custom.max_profit')}</dt>
						<dd>{idea.max_profit === undefined ? t('custom.unlimited') : formatPrice(idea.max_profit)}</dd>
						<dt>{t('custom.max_loss')}</dt>
						<dd>{idea.max_loss === undefined ? t('custom.unlimited') : formatPrice(idea.max_loss)}</dd>
						<dt>{t('custom.chance')}</dt>
						<dd>{formatPercent(idea.prob_theoretical)}</dd>
						<dt>{t('custom.chart')}</dt>
						<dd>{formatPercent(idea.prob_chart)}</dd>
					</dl>
					{#if idea.max_loss === undefined}<p class="warning">{t('custom.preview_unlimited')}</p>{/if}
				{:else if !preview.called && preview.reasons.length === 0}
					<p>
						{t('custom.preview_not_called', {
							ticker: preview.underlying,
							regime: preview.regime ? t(`regime.${preview.regime}`) : '—',
							iv: preview.iv_bracket ? t(`idea.iv.${preview.iv_bracket}`) : '—'
						})}
					</p>
				{:else}
					<p>
						{t('custom.preview_none', {
							ticker: preview.underlying,
							reasons: [...new Set(preview.reasons)].map((r) => t(`custom.reason.${r}`)).join('; ')
						})}
					</p>
				{/if}
			{/if}
		</div>
	</aside>
</div>

<style>
	.editor {
		display: grid;
		grid-template-columns: minmax(0, 44rem) minmax(16rem, 22rem);
		gap: 2rem;
		align-items: start;
	}
	@media (max-width: 60rem) {
		.editor {
			grid-template-columns: 1fr;
		}
	}
	form {
		display: flex;
		flex-direction: column;
		gap: 1rem;
	}
	fieldset {
		display: flex;
		flex-direction: column;
		gap: 0.7rem;
		border: 1px solid var(--line, #ccc);
		border-radius: 6px;
		padding: 0.8rem 1rem 1rem;
	}
	legend,
	.label {
		font-weight: 600;
	}
	.field,
	label {
		display: flex;
		flex-direction: column;
		gap: 0.25rem;
	}
	.inline,
	.switch {
		flex-direction: row;
		align-items: center;
		gap: 0.4rem;
	}
	.switch {
		font-weight: 600;
	}
	.leg {
		display: flex;
		flex-wrap: wrap;
		align-items: end;
		gap: 0.6rem;
		padding-bottom: 0.7rem;
		border-bottom: 1px dashed var(--line, #ccc);
	}
	.number {
		align-self: center;
		font-weight: 700;
		color: var(--muted);
		min-width: 1.2rem;
	}
	.short {
		width: 6.5rem;
	}
	.choices,
	.window {
		display: flex;
		flex-wrap: wrap;
		gap: 0.5rem 1rem;
		align-items: end;
	}
	.choices .label {
		width: 100%;
	}
	.help,
	small {
		margin: 0;
		color: var(--muted);
		font-size: 0.9rem;
	}
	[aria-invalid='true'],
	.window[aria-invalid='true'] input {
		border-color: var(--down, #c0392b);
	}
	.actions {
		display: flex;
		gap: 0.75rem;
		align-items: center;
	}
	.error {
		color: var(--down, #c0392b);
	}
	.warning {
		font-weight: 600;
	}
	aside {
		position: sticky;
		top: 1rem;
		border-left: 3px solid var(--line, #ccc);
		padding-left: 1rem;
	}
	aside h2 {
		font-size: 1.2rem;
		margin: 0;
	}
	.try {
		flex-direction: row;
		align-items: end;
		gap: 0.5rem;
		margin: 0.6rem 0;
	}
	.legs {
		margin: 0.4rem 0;
		padding-left: 1.1rem;
	}
	dl {
		display: grid;
		grid-template-columns: auto auto;
		gap: 0.2rem 1rem;
		margin: 0;
	}
	dd {
		margin: 0;
		text-align: right;
		font-variant-numeric: tabular-nums;
	}
</style>
