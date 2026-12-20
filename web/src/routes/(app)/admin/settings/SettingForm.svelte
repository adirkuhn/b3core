<script lang="ts">
	import { invalidateAll } from '$app/navigation';
	import { Action } from '#lib/api/action.svelte.ts';
	import { api, call, type Schemas } from '#lib/api/client.ts';
	import Notice from '#lib/components/Notice.svelte';

	let { setting }: { setting: Schemas['Setting'] } = $props();
	const action = new Action();
	const unset = $derived(setting.default ? `Not set, so ${setting.default} applies.` : 'Not set.');
	const params = $derived({ path: { key: setting.key } });
	// Follows the stored value until the admin types something else.
	let value = $derived(setting.value ?? '');

	function save(event: SubmitEvent) {
		event.preventDefault();
		return action.run(async () => {
			await call(api.PUT('/api/v1/admin/settings/{key}', { params, body: { value } }));
			if (setting.secret) value = '';
			await invalidateAll();
		}, 'Saved');
	}

	const remove = () =>
		action.run(async () => {
			await call(api.DELETE('/api/v1/admin/settings/{key}', { params }));
			value = '';
			await invalidateAll();
		}, 'Removed');
</script>

<form onsubmit={save}>
	<div class="field">
		<label for={setting.key}>{setting.key}</label>
		<small id="{setting.key}-hint">
			{setting.description}. {setting.is_set ? (setting.secret ? 'A value is stored.' : '') : unset}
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
			<button type="submit" disabled={action.busy}>Save</button>
			{#if setting.is_set}<button type="button" disabled={action.busy} onclick={remove}>Remove</button>{/if}
		</div>
	</div>
	<Notice error={action.error} done={action.done} />
</form>

<style>
	form {
		display: grid;
		gap: 0.75rem;
		max-width: 44rem;
	}
	input {
		flex: 1 1 18rem;
		width: auto;
	}
</style>
