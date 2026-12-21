<script lang="ts">
	import { invalidateAll } from '$app/navigation';
	import { Action } from '#lib/api/action.svelte.ts';
	import { api, call } from '#lib/api/client.ts';
	import { t } from '#lib/i18n/i18n.svelte.ts';
	import Notice from '#lib/components/Notice.svelte';
	import Pager from '#lib/components/Pager.svelte';
	import Time from '#lib/components/Time.svelte';
	import type { PageProps } from './$types';

	let { data }: PageProps = $props();
	const action = new Action();
	let name = $state('');
	let email = $state('');
	let password = $state('');

	function create(event: SubmitEvent) {
		event.preventDefault();
		return action.run(async () => {
			await call(api.POST('/api/v1/admin/tenants', { body: { tenant_name: name, email, password } }));
			name = email = password = '';
			await invalidateAll();
		}, t('admin.tenant_created'));
	}
</script>

<svelte:head><title>{t('admin.tenants')} | b3core</title></svelte:head>

<h1>{t('admin.tenants')}</h1>
<form class="row" onsubmit={create}>
	<div class="field">
		<label for="name">{t('admin.name')}</label>
		<input id="name" required maxlength="200" bind:value={name} />
	</div>
	<div class="field">
		<label for="email">{t('admin.owner_email')}</label>
		<input id="email" type="email" autocomplete="off" required maxlength="254" bind:value={email} />
	</div>
	<div class="field">
		<label for="password">{t('admin.first_password')}</label>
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
	<button type="submit" disabled={action.busy}>{t('admin.create_tenant')}</button>
</form>
<Notice error={action.error} done={action.done} />
<!-- svelte-ignore a11y_no_noninteractive_tabindex -->
<div class="scroll" role="region" aria-label={t('admin.tenants')} tabindex="0">
	<table>
		<thead><tr><th>{t('admin.name')}</th><th>{t('admin.since')}</th><th>{t('admin.uri')}</th></tr></thead>
		<tbody>
			{#each data.page.items as tenant (tenant.id)}
				<tr>
					<td>{tenant.name}</td><td><Time at={tenant.created_at} /></td><td class="uri">{tenant.uri}</td>
				</tr>
			{/each}
		</tbody>
	</table>
</div>
<Pager next={data.page.next_cursor} />
