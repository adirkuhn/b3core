<script lang="ts">
	import { invalidateAll } from '$app/navigation';
	import { Action } from '#lib/api/action.svelte.ts';
	import { api, call, type Schemas } from '#lib/api/client.ts';
	import { t } from '#lib/i18n/i18n.svelte.ts';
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
		<label for="name">{t('account.key_name')}</label>
		<input id="name" required maxlength="100" placeholder={t('account.key_placeholder')} bind:value={name} />
	</div>
	<div class="field">
		<label for="access">{t('account.access')}</label>
		<select id="access" bind:value={access}>
			<option value="read">{t('account.read')}</option>
			<option value="write">{t('account.read_write')}</option>
			<option value="realtime">{t('account.realtime')}</option>
		</select>
	</div>
	<div class="field">
		<label for="days">{t('account.valid_days')}</label>
		<input id="days" type="number" min="1" max="365" required bind:value={days} />
	</div>
	<button type="submit" disabled={action.busy}>{t('account.create_key')}</button>
</form>
{#if access === 'realtime'}<p class="help">{t('account.realtime_help')}</p>{/if}
<Notice error={action.error} />
{#if token}
	<div class="token" role="status">
		<p>{t('account.copy_key')}</p>
		<code>{token}</code>
		<button type="button" onclick={() => (token = '')}>{t('account.key_saved')}</button>
	</div>
{/if}

<style>
	.help {
		color: var(--muted);
		max-width: 70ch;
	}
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
