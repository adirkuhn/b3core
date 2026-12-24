<script lang="ts">
	const accessLabels = {
		read: 'account.read',
		write: 'account.read_write',
		realtime: 'account.realtime'
	} as const;
	import { invalidateAll } from '$app/navigation';
	import { Action } from '#lib/api/action.svelte.ts';
	import { api, call } from '#lib/api/client.ts';
	import { t } from '#lib/i18n/i18n.svelte.ts';
	import Confirm from '#lib/components/Confirm.svelte';
	import Notice from '#lib/components/Notice.svelte';
	import Pager from '#lib/components/Pager.svelte';
	import Time from '#lib/components/Time.svelte';
	import AccountTabs from '../AccountTabs.svelte';
	import KeyForm from './KeyForm.svelte';
	import type { PageProps } from './$types';

	let { data }: PageProps = $props();
	const action = new Action();

	const revoke = (id: string) =>
		action.run(async () => {
			await call(api.DELETE('/api/v1/api-keys/{id}', { params: { path: { id } } }));
			await invalidateAll();
		}, t('account.key_revoked'));
</script>

<svelte:head><title>{t('account.tab_keys')} | b3core</title></svelte:head>

<h1>{t('account.title')}</h1>
<AccountTabs user={data.user} />
<p>
	{t('account.keys_intro')} <a href="/docs">{t('account.api_reference')}</a>.
</p>
<KeyForm />
<h2>{data.user.role === 'owner' ? t('account.tenant_keys') : t('account.your_keys')}</h2>
<Notice error={action.error} done={action.done} />
{#if data.page.items.length}
	<!-- svelte-ignore a11y_no_noninteractive_tabindex -->
	<div class="scroll" role="region" aria-label={t('account.tab_keys')} tabindex="0">
		<table>
			<thead>
				<tr>
					<th>{t('account.key_name')}</th><th>{t('account.key')}</th><th>{t('account.user')}</th><th>
						{t('account.access')}
					</th><th>{t('account.expires')}</th><th>{t('account.last_used')}</th><th></th>
				</tr>
			</thead>
			<tbody>
				{#each data.page.items as key (key.id)}
					<tr>
						<td>{key.name}</td>
						<td>{key.hint}…</td>
						<td>{key.email}</td>
						<td>{t(accessLabels[key.access])}</td>
						<td>
							{#if new Date(key.expires_at) < new Date()}{t('account.expired')}{:else}<Time
									at={key.expires_at}
								/>{/if}
						</td>
						<td>
							{#if key.last_used_at}<Time at={key.last_used_at} />{:else}{t('account.never')}{/if}
						</td>
						<td>
							<Confirm
								label={t('account.revoke')}
								question={t('account.revoke_question')}
								confirm={t('account.revoke_key')}
								busy={action.busy}
								onconfirm={() => revoke(key.id)}
							/>
						</td>
					</tr>
				{/each}
			</tbody>
		</table>
	</div>
{:else}
	<p>{t('account.no_keys')}</p>
{/if}
<Pager next={data.page.next_cursor} />
