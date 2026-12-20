<script lang="ts">
	import { invalidateAll } from '$app/navigation';
	import { Action } from '#lib/api/action.svelte.ts';
	import { api, call, type Schemas } from '#lib/api/client.ts';
	import Notice from '#lib/components/Notice.svelte';

	const action = new Action();
	let name = $state('');
	let access = $state<Schemas['APIKeyAccess']>('read');
	let days = $state(90);
	let token = $state('');

	function create(event: SubmitEvent) {
		event.preventDefault();
		token = '';
		return action.run(async () => {
			const body = { name, access, expires_in_days: days };
			token = (await call(api.POST('/api/v1/api-keys', { body }))).token;
			name = '';
			await invalidateAll();
		});
	}
</script>

<form class="row" onsubmit={create}>
	<div class="field">
		<label for="name">Name</label>
		<input id="name" required maxlength="100" placeholder="Spreadsheet" bind:value={name} />
	</div>
	<div class="field">
		<label for="access">Access</label>
		<select id="access" bind:value={access}>
			<option value="read">Read</option>
			<option value="write">Read and write</option>
		</select>
	</div>
	<div class="field">
		<label for="days">Valid for days</label>
		<input id="days" type="number" min="1" max="365" required bind:value={days} />
	</div>
	<button type="submit" disabled={action.busy}>Create key</button>
</form>
<Notice error={action.error} />
{#if token}
	<div class="token" role="status">
		<p>Copy this key now. It is not shown again, and whoever has it can act as you.</p>
		<code>{token}</code>
		<button type="button" onclick={() => (token = '')}>I have saved it</button>
	</div>
{/if}

<style>
	.token {
		display: grid;
		gap: 0.75rem;
		justify-items: start;
		padding: 1rem;
		background: var(--warn-tint);
		border-radius: var(--radius);
	}
	code {
		font-size: 1rem;
		overflow-wrap: anywhere;
		user-select: all;
	}
</style>
