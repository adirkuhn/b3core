<script lang="ts">
	import { page } from '$app/state';
	import Tabs from '#lib/components/Tabs.svelte';
	import { t } from '#lib/i18n/i18n.svelte.ts';
	import type { LayoutProps } from './$types';

	let { children }: LayoutProps = $props();
	const links = $derived([
		{ href: '/admin', label: t('admin.overview') },
		{ href: '/admin/events', label: t('admin.events') },
		{ href: '/admin/dead-letters', label: t('admin.failures') },
		{ href: '/admin/jobs', label: t('admin.jobs') },
		{ href: '/admin/event-types', label: t('admin.routing') },
		{ href: '/admin/tenants', label: t('admin.tenants') },
		{ href: '/admin/strategies', label: t('admin.strategies') },
		{ href: '/admin/settings', label: t('admin.settings') }
	]);
	// A page under a section, such as one event, belongs to its tab.
	const current = $derived(
		links.findLast(({ href }) => page.url.pathname === href || page.url.pathname.startsWith(`${href}/`))?.href
	);
</script>

<Tabs label={t('admin.nav')} tabs={links.map((l) => ({ ...l, value: l.href }))} {current} />
{@render children()}
