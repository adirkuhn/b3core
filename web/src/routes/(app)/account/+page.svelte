<script lang="ts">
	import { messageFor } from '#lib/api/messages.ts';
	import Notice from '#lib/components/Notice.svelte';
	import AccountTabs from './AccountTabs.svelte';
	import PasswordForm from './PasswordForm.svelte';
	import type { PageProps } from './$types';

	let { data }: PageProps = $props();
</script>

<svelte:head><title>Account | b3core</title></svelte:head>

<h1>Account</h1>
<AccountTabs user={data.user} />
<Notice
	error={data.errorCode ? messageFor(data.errorCode) : ''}
	done={data.linked ? 'Google account linked. You can use it the next time you log in.' : ''}
/>
<dl>
	<dt>Email</dt>
	<dd>{data.user.email}</dd>
	<dt>Role</dt>
	<dd>
		{data.user.role === 'owner' ? 'Owner' : 'Member'}{data.user.platform_admin ? ', platform admin' : ''}
	</dd>
</dl>
<h2>Password</h2>
<PasswordForm />
<h2>Google login</h2>
<p>Link a Google account to log in without your password. Linking another one replaces it.</p>
<div>
	<a class="button" href="/api/v1/google/start?purpose=link" data-sveltekit-reload>Link Google account</a>
</div>
