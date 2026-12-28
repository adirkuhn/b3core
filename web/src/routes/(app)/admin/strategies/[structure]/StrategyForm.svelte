<script lang="ts">
	import { invalidateAll } from '$app/navigation';
	import { Action } from '#lib/api/action.svelte.ts';
	import { api, ApiError, call, type Schemas } from '#lib/api/client.ts';
	import { t } from '#lib/i18n/i18n.svelte.ts';
	import { fromField, labelOf, toField, unitOf } from '../catalog.ts';

	let { strategy }: { strategy: Schemas['CatalogStrategy'] } = $props();
	const action = new Action();
	const params = $derived({ path: { strategy: strategy.structure } });

	// Each field follows the stored value until the admin types something else;
	// an empty field is the default.
	const stored = () =>
		Object.fromEntries(
			strategy.parameters.map((p) => [p.key, p.value === undefined ? '' : toField(p, p.value)])
		);
	let fields = $derived<Record<string, string | number | null>>(stored());
	let enabled = $derived(strategy.enabled);
	let refused = $state<string[]>([]);

	const label = (key: string) => {
		const p = strategy.parameters.find((q) => q.key === key);
		return p ? labelOf(p) : key;
	};

	function save(event: SubmitEvent) {
		event.preventDefault();
		refused = [];
		const parameters = Object.fromEntries(
			strategy.parameters.flatMap((p) => {
				const text = String(fields[p.key] ?? '').trim();
				return text === '' ? [] : [[p.key, fromField(p, text)]];
			})
		);
		return action.run(async () => {
			try {
				await call(
					api.PUT('/api/v1/admin/strategies/{strategy}/config', { params, body: { enabled, parameters } })
				);
			} catch (e) {
				if (e instanceof ApiError) {
					refused = e.fields
						.filter((f) => f.startsWith('parameters.'))
						.map((f) => f.slice('parameters.'.length));
				}
				throw e;
			}
			await invalidateAll();
		}, t('admin.saved'));
	}

	const reset = () =>
		action.run(async () => {
			await call(api.DELETE('/api/v1/admin/strategies/{strategy}/config', { params }));
			await invalidateAll();
		}, t('strategies.restored'));
</script>

<form onsubmit={save}>
	<label class="switch">
		<input type="checkbox" bind:checked={enabled} />
		<span>{t('strategies.enabled')}</span>
	</label>

	{#each strategy.parameters as p (p.key)}
		<div class="field">
			<label for="param-{p.key}">{labelOf(p)}</label>
			<p class="help" id="param-{p.key}-help">
				{t('strategies.default', { value: toField(p, p.default), unit: unitOf(p) })}
				· {t('strategies.limits', { min: toField(p, p.min), max: toField(p, p.max), unit: unitOf(p) })}
			</p>
			<div class="row">
				{#if p.kind === 'switch'}
					<select id="param-{p.key}" aria-describedby="param-{p.key}-help" bind:value={fields[p.key]}>
						<option value="">{t('strategies.default_option')}</option>
						<option value="1">{t('setting.on')}</option>
						<option value="0">{t('setting.off')}</option>
					</select>
				{:else}
					<input
						id="param-{p.key}"
						type="number"
						inputmode="decimal"
						step="any"
						min={toField(p, p.min)}
						max={toField(p, p.max)}
						placeholder={toField(p, p.default)}
						aria-describedby="param-{p.key}-help"
						aria-invalid={refused.includes(p.key)}
						bind:value={fields[p.key]}
					/>
					{#if unitOf(p)}<span class="unit">{unitOf(p)}</span>{/if}
				{/if}
				<button
					type="button"
					class="quiet"
					aria-label={t('strategies.use_default', { name: labelOf(p) })}
					disabled={String(fields[p.key] ?? '') === ''}
					onclick={() => (fields[p.key] = '')}
				>
					{t('strategies.default_option')}
				</button>
			</div>
		</div>
	{/each}

	<div class="actions">
		<button type="submit" disabled={action.busy}>{t('admin.save')}</button>
		<button type="button" class="quiet" disabled={action.busy || !strategy.configured} onclick={reset}>
			{t('strategies.restore')}
		</button>
	</div>
	{#if action.error}
		<p class="error" role="alert">
			{refused.length > 0 ? t('strategies.refused', { names: refused.map(label).join(', ') }) : action.error}
		</p>
	{/if}
	{#if action.done}<p role="status">{action.done}</p>{/if}
</form>

<style>
	form {
		display: flex;
		flex-direction: column;
		gap: 1.1rem;
		max-width: 40rem;
	}
	.switch {
		display: flex;
		align-items: center;
		gap: 0.5rem;
		font-weight: 600;
	}
	.field label {
		font-weight: 600;
	}
	.help {
		margin: 0.2rem 0 0.4rem;
		color: var(--muted);
		font-size: 0.9rem;
	}
	.row {
		display: flex;
		align-items: center;
		gap: 0.5rem;
	}
	.row input {
		width: 9rem;
	}
	input[aria-invalid='true'] {
		border-color: var(--down, #c0392b);
	}
	.unit {
		color: var(--muted);
	}
	.actions {
		display: flex;
		gap: 0.75rem;
	}
	.error {
		color: var(--down, #c0392b);
	}
</style>
