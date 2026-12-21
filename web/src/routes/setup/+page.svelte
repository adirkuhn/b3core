<script lang="ts">
	import { goto } from '$app/navigation';
	import { Action } from '#lib/api/action.svelte.ts';
	import { api, call } from '#lib/api/client.ts';
	import { t } from '#lib/i18n/i18n.svelte.ts';
	import Gate from '#lib/components/Gate.svelte';
	import Notice from '#lib/components/Notice.svelte';

	let body = $state({ token: '', tenant_name: '', email: '', password: '' });
	const action = new Action();

	function setUp(event: SubmitEvent) {
		event.preventDefault();
		return action.run(async () => {
			await call(api.POST('/api/v1/setup', { body }));
			await goto('/login');
		});
	}
</script>

<Gate title={t('auth.setup_title')}>
	<p>{t('auth.setup_intro')}</p>
	<Notice error={action.error} />
	<form class="stack" onsubmit={setUp}>
		<div class="field">
			<label for="token">{t('auth.setup_token')}</label>
			<input
				id="token"
				type="password"
				autocomplete="off"
				required
				aria-describedby="token-hint"
				bind:value={body.token}
			/>
			<small id="token-hint">{t('auth.setup_token_hint')}</small>
		</div>
		<div class="field">
			<label for="tenant">{t('auth.organisation')}</label>
			<input id="tenant" autocomplete="organization" required maxlength="200" bind:value={body.tenant_name} />
		</div>
		<div class="field">
			<label for="email">{t('auth.email')}</label>
			<input
				id="email"
				type="email"
				autocomplete="username"
				required
				maxlength="254"
				bind:value={body.email}
			/>
		</div>
		<div class="field">
			<label for="password">{t('auth.password')}</label>
			<input
				id="password"
				type="password"
				autocomplete="new-password"
				required
				minlength="12"
				maxlength="128"
				aria-describedby="password-hint"
				bind:value={body.password}
			/>
			<small id="password-hint">{t('auth.password_hint')}</small>
		</div>
		<button type="submit" disabled={action.busy}>{t('auth.create_organisation')}</button>
	</form>
</Gate>
