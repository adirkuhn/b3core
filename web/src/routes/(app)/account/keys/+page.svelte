<script lang="ts">
	import { invalidateAll } from '$app/navigation';
	import { Action } from '#lib/api/action.svelte.ts';
	import { api, call } from '#lib/api/client.ts';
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
		}, 'Key revoked. It stopped working at once.');
</script>

<svelte:head><title>API keys | b3core</title></svelte:head>

<h1>Account</h1>
<AccountTabs user={data.user} />
<p>
	A program with your key can do what you can do, except manage access. See the <a href="/docs">
		API reference
	</a>.
</p>
<KeyForm />
<h2>{data.user.role === 'owner' ? 'Keys of your tenant' : 'Your keys'}</h2>
<Notice error={action.error} done={action.done} />
{#if data.page.items.length}
	<!-- svelte-ignore a11y_no_noninteractive_tabindex -->
	<div class="scroll" role="region" aria-label="API keys" tabindex="0">
		<table>
			<thead>
				<tr>
					<th>Name</th><th>Key</th><th>User</th><th>Access</th><th>Expires</th><th>Last used</th><th></th>
				</tr>
			</thead>
			<tbody>
				{#each data.page.items as key (key.id)}
					<tr>
						<td>{key.name}</td>
						<td>{key.hint}…</td>
						<td>{key.email}</td>
						<td>{key.access === 'write' ? 'Read and write' : 'Read'}</td>
						<td>
							{#if new Date(key.expires_at) < new Date()}Expired{:else}<Time at={key.expires_at} />{/if}
						</td>
						<td>
							{#if key.last_used_at}<Time at={key.last_used_at} />{:else}Never{/if}
						</td>
						<td>
							<Confirm
								label="Revoke"
								question="Programs with this key stop working."
								confirm="Revoke key"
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
	<p>No keys yet.</p>
{/if}
<Pager next={data.page.next_cursor} />
