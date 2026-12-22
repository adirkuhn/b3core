<script lang="ts">
	import { invalidateAll } from '$app/navigation';
	import { Action } from '#lib/api/action.svelte.ts';
	import { api, call, type Schemas } from '#lib/api/client.ts';
	import { isKey, t } from '#lib/i18n/i18n.svelte.ts';
	import Notice from '#lib/components/Notice.svelte';
	import { fromInput, inputBound, toInput } from './groups.ts';

	let { setting }: { setting: Schemas['Setting'] } = $props();
	const action = new Action();
	const params = $derived({ path: { key: setting.key } });
	const id = $derived(`setting-${setting.key}`);

	// A setting this screen does not describe yet still shows, by its key and description.
	const text = (part: 'label' | 'help' | 'unit') => {
		const key = `setting.${setting.key}.${part}`;
		return isKey(key) ? t(key) : undefined;
	};
	const label = $derived(text('label') ?? setting.key);
	const help = $derived(text('help') ?? `${setting.description}.`);
	const unit = $derived(text('unit'));

	// Browsers ignore autocomplete off on a password field and would fill in the
	// login of the admin, so a secret asks for a new password instead.
	const kind = $derived(setting.kind);
	const numeric = $derived(kind === 'whole' || kind === 'number' || kind === 'share');
	const min = $derived(inputBound(kind, setting.min));
	const max = $derived(inputBound(kind, setting.max));
	const shown = (value: string | undefined) => (value === undefined ? '' : toInput(kind, value));
	const range = $derived(
		min === undefined || max === undefined
			? undefined
			: t(setting.zero_turns_off ? 'setting.range_off' : 'setting.range', { min, max })
	);
	const state = $derived(
		setting.secret && setting.is_set
			? t('setting.stored')
			: setting.is_set
				? undefined
				: setting.default
					? t('setting.not_set')
					: t('setting.not_set_none')
	);

	// Follows the stored value until the admin types something else.
	let value = $derived(shown(setting.value));
	const changed = $derived(value !== shown(setting.value));

	function save(event: SubmitEvent) {
		event.preventDefault();
		return action.run(async () => {
			await call(
				api.PUT('/api/v1/admin/settings/{key}', { params, body: { value: fromInput(kind, value) } })
			);
			if (setting.secret) value = '';
			await invalidateAll();
		}, t('admin.saved'));
	}

	const remove = () =>
		action.run(async () => {
			await call(api.DELETE('/api/v1/admin/settings/{key}', { params }));
			value = '';
			await invalidateAll();
		}, t('admin.removed'));
</script>

<form onsubmit={save}>
	<div class="field">
		<label for={id}>{label}</label>
		<p class="help" id="{id}-help">{help}</p>
		<div class="row">
			{#if kind === 'switch'}
				<select {id} required aria-describedby="{id}-help {id}-meta" bind:value>
					{#if !setting.is_set}<option value="" disabled>—</option>{/if}
					<option value="on">{t('setting.on')}</option>
					<option value="off">{t('setting.off')}</option>
				</select>
			{:else if numeric}
				<input
					{id}
					type="number"
					inputmode="decimal"
					required
					min={setting.zero_turns_off ? 0 : min}
					{max}
					step={kind === 'whole' ? 1 : 'any'}
					placeholder={shown(setting.default)}
					aria-describedby="{id}-help {id}-meta"
					bind:value={
						() => value,
						(v) => {
							// A cleared or invalid field gives undefined or NaN, not text.
							value = typeof v === 'number' && Number.isFinite(v) ? String(v) : '';
						}
					}
				/>
			{:else}
				<input
					{id}
					type={kind === 'secret'
						? 'password'
						: kind === 'time'
							? 'time'
							: kind === 'origin'
								? 'url'
								: 'text'}
					autocomplete={kind === 'secret' ? 'new-password' : 'off'}
					spellcheck="false"
					required
					maxlength="2000"
					pattern={kind === 'tickers'
						? '[A-Z0-9]{5,12}(,[A-Z0-9]{5,12}){0,49}'
						: kind === 'origin'
							? 'https://[^/?#@]+'
							: undefined}
					aria-describedby="{id}-help {id}-meta"
					bind:value
				/>
			{/if}
			{#if unit}<span class="unit">{unit}</span>{/if}
			<button type="submit" disabled={action.busy || !changed}>{t('admin.save')}</button>
			{#if setting.is_set}<button type="button" disabled={action.busy} onclick={remove}>
					{t('admin.remove')}
				</button>{/if}
		</div>
		<p class="meta" id="{id}-meta">
			{#if range}<span>{range}</span>{/if}
			{#if setting.default}<span>{t('setting.default', { value: shown(setting.default) })}</span>{/if}
			{#if state}<span>{state}</span>{/if}
			<span class="key">{t('setting.key', { key: setting.key })}</span>
		</p>
	</div>
	<Notice error={action.error} done={action.done} />
</form>

<style>
	/* Only the value that waits to be saved stands out. */
	button[type='submit']:disabled {
		border-color: var(--line);
		background: none;
		color: var(--muted);
		opacity: 1;
		cursor: default;
	}
	form {
		display: grid;
		gap: 0.5rem;
		padding: 1.25rem 0;
		border-top: 1px solid var(--line);
	}
	label {
		font-weight: 650;
		font-size: 1.05rem;
	}
	.help {
		max-width: 62ch;
		margin: 0.15rem 0 0.6rem;
		color: var(--muted);
		line-height: 1.5;
	}
	.row {
		align-items: center;
	}
	input,
	select {
		flex: 0 1 16rem;
		width: auto;
	}
	input[type='password'],
	input[type='url'],
	input[pattern] {
		flex-basis: 26rem;
	}
	.unit {
		color: var(--muted);
	}
	.meta {
		display: flex;
		flex-wrap: wrap;
		gap: 0.25rem 1.25rem;
		margin: 0.5rem 0 0;
		font-size: 0.875rem;
		color: var(--muted);
	}
	.key {
		font-family: var(--mono, monospace);
	}
</style>
