<script lang="ts">
	import { invalidateAll } from '$app/navigation';
	import { Action } from '#lib/api/action.svelte.ts';
	import { api, call, type Schemas } from '#lib/api/client.ts';
	import { t } from '#lib/i18n/i18n.svelte.ts';
	import Notice from '#lib/components/Notice.svelte';

	let { setting }: { setting: Schemas['Setting'] } = $props();
	const action = new Action();
	const unset = $derived(
		setting.default ? t('admin.not_set_default', { value: setting.default }) : t('admin.not_set')
	);
	const params = $derived({ path: { key: setting.key } });
	// Follows the stored value until the admin types something else.
	let value = $derived(setting.value ?? '');
	const changed = $derived(value !== (setting.value ?? ''));

	function save(event: SubmitEvent) {
		event.preventDefault();
		return action.run(async () => {
			await call(api.PUT('/api/v1/admin/settings/{key}', { params, body: { value } }));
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
		<label for={setting.key}>{setting.key}</label>
		<small id="{setting.key}-hint">
			{setting.description}. {setting.is_set ? (setting.secret ? t('admin.value_stored') : '') : unset}
		</small>
		<div class="row">
			<input
				id={setting.key}
				type={setting.secret ? 'password' : 'text'}
				autocomplete="off"
				required
				maxlength="2000"
				aria-describedby="{setting.key}-hint"
				bind:value
			/>
			<button type="submit" disabled={action.busy || !changed}>{t('admin.save')}</button>
			{#if setting.is_set}<button type="button" disabled={action.busy} onclick={remove}>
					{t('admin.remove')}
				</button>{/if}
		</div>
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
		gap: 0.75rem;
		max-width: 44rem;
	}
	input {
		flex: 1 1 10rem;
		width: auto;
	}
</style>
