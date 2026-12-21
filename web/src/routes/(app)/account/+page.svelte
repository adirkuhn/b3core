<script lang="ts">
	import { messageFor } from '#lib/api/messages.ts';
	import { t } from '#lib/i18n/i18n.svelte.ts';
	import Notice from '#lib/components/Notice.svelte';
	import AccountTabs from './AccountTabs.svelte';
	import PasswordForm from './PasswordForm.svelte';
	import type { PageProps } from './$types';

	let { data }: PageProps = $props();
</script>

<svelte:head><title>{t('account.title')} | b3core</title></svelte:head>

<h1>{t('account.title')}</h1>
<AccountTabs user={data.user} />
<Notice
	error={data.errorCode ? messageFor(data.errorCode) : ''}
	done={data.linked ? t('account.google_linked') : ''}
/>
<dl>
	<dt>{t('account.email')}</dt>
	<dd>{data.user.email}</dd>
	<dt>{t('account.role')}</dt>
	<dd>
		{data.user.role === 'owner' ? t('account.owner') : t('account.member')}{data.user.platform_admin
			? t('account.platform_admin')
			: ''}
	</dd>
</dl>
<h2>{t('account.password')}</h2>
<PasswordForm />
<h2>{t('account.google_login')}</h2>
<p>{t('account.google_intro')}</p>
<div>
	<a class="button" href="/api/v1/google/start?purpose=link" data-sveltekit-reload>
		{t('account.link_google')}
	</a>
</div>
