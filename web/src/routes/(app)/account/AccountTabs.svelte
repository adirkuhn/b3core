<script lang="ts">
	import { page } from '$app/state';
	import type { User } from '#lib/api/client.ts';
	import { t } from '#lib/i18n/i18n.svelte.ts';
	import Tabs from '#lib/components/Tabs.svelte';

	let { user }: { user: User } = $props();
	const tabs = $derived(
		[
			{ href: '/account', label: t('account.tab_login') },
			{ href: '/account/keys', label: t('account.tab_keys') },
			...(user.role === 'owner' ? [{ href: '/account/members', label: t('account.tab_members') }] : [])
		].map((tab) => ({ ...tab, value: tab.href }))
	);
</script>

<Tabs label={t('common.account')} {tabs} current={page.url.pathname} />
