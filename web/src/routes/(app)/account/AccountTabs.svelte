<script lang="ts">
	import { page } from '$app/state';
	import type { User } from '#lib/api/client.ts';
	import Tabs from '#lib/components/Tabs.svelte';

	let { user }: { user: User } = $props();
	const tabs = $derived(
		[
			{ href: '/account', label: 'Login' },
			{ href: '/account/keys', label: 'API keys' },
			...(user.role === 'owner' ? [{ href: '/account/members', label: 'Members' }] : [])
		].map((tab) => ({ ...tab, value: tab.href }))
	);
</script>

<Tabs label="Account" {tabs} current={page.url.pathname} />
