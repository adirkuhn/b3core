<script lang="ts">
	import { invalidateAll } from '$app/navigation';
	import { Action } from '#lib/api/action.svelte.ts';
	import { api, call } from '#lib/api/client.ts';
	import { t } from '#lib/i18n/i18n.svelte.ts';
	import Confirm from '#lib/components/Confirm.svelte';
	import Notice from '#lib/components/Notice.svelte';
	import Pager from '#lib/components/Pager.svelte';
	import Time from '#lib/components/Time.svelte';
	import AccountTabs from '../AccountTabs.svelte';
	import type { PageProps } from './$types';

	let { data }: PageProps = $props();
	const action = new Action();
	let email = $state('');
	let password = $state('');

	function add(event: SubmitEvent) {
		event.preventDefault();
		return action.run(async () => {
			await call(api.POST('/api/v1/users', { body: { email, password } }));
			email = password = '';
			await invalidateAll();
		}, t('account.member_added'));
	}

	const remove = (id: string) =>
		action.run(async () => {
			await call(api.DELETE('/api/v1/users/{id}', { params: { path: { id } } }));
			await invalidateAll();
		}, t('account.member_removed'));
</script>

<svelte:head><title>{t('account.members')} | b3core</title></svelte:head>

<h1>{t('account.title')}</h1>
<AccountTabs user={data.user} />
<p>{t('account.members_intro')}</p>
<form class="row" onsubmit={add}>
	<div class="field">
		<label for="email">{t('account.email')}</label>
		<input id="email" type="email" autocomplete="off" required maxlength="254" bind:value={email} />
	</div>
	<div class="field">
		<label for="password">{t('account.first_password')}</label>
		<input
			id="password"
			type="password"
			autocomplete="new-password"
			required
			minlength="12"
			maxlength="128"
			bind:value={password}
		/>
	</div>
	<button type="submit" disabled={action.busy}>{t('account.add_member')}</button>
</form>
<Notice error={action.error} done={action.done} />
<!-- svelte-ignore a11y_no_noninteractive_tabindex -->
<div class="scroll" role="region" aria-label={t('account.users')} tabindex="0">
	<table>
		<thead>
			<tr><th>{t('account.email')}</th><th>{t('account.role')}</th><th>{t('account.since')}</th><th></th></tr>
		</thead>
		<tbody>
			{#each data.page.items as user (user.id)}
				<tr>
					<td>{user.email}</td>
					<td>{user.role === 'owner' ? t('account.owner') : t('account.member')}</td>
					<td><Time at={user.created_at} /></td>
					<td>
						{#if user.role === 'member'}
							<Confirm
								label={t('account.remove')}
								question={t('account.remove_question')}
								confirm={t('account.remove_member')}
								busy={action.busy}
								onconfirm={() => remove(user.id)}
							/>
						{/if}
					</td>
				</tr>
			{/each}
		</tbody>
	</table>
</div>
<Pager next={data.page.next_cursor} />
