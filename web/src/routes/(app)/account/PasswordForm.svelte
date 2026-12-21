<script lang="ts">
	import { Action } from '#lib/api/action.svelte.ts';
	import { api, call } from '#lib/api/client.ts';
	import { t } from '#lib/i18n/i18n.svelte.ts';
	import Notice from '#lib/components/Notice.svelte';

	const action = new Action();
	let current = $state('');
	let next = $state('');

	function change(event: SubmitEvent) {
		event.preventDefault();
		return action.run(async () => {
			await call(api.PUT('/api/v1/password', { body: { current_password: current, new_password: next } }));
			current = next = '';
		}, t('account.password_changed'));
	}
</script>

<form class="row" onsubmit={change}>
	<div class="field">
		<label for="current">{t('account.current_password')}</label>
		<input
			id="current"
			type="password"
			autocomplete="current-password"
			required
			maxlength="512"
			bind:value={current}
		/>
	</div>
	<div class="field">
		<label for="next">{t('account.new_password')}</label>
		<input
			id="next"
			type="password"
			autocomplete="new-password"
			required
			minlength="12"
			maxlength="128"
			bind:value={next}
		/>
	</div>
	<button type="submit" disabled={action.busy}>{t('account.change_password')}</button>
</form>
<Notice error={action.error} done={action.done} />
