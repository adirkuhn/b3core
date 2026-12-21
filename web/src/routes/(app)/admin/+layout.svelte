<script lang="ts">
	import { page } from '$app/state';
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
		{ href: '/admin/settings', label: t('admin.settings') }
	]);
	const isCurrent = (href: string) =>
		page.url.pathname === href || (href !== '/admin' && page.url.pathname.startsWith(`${href}/`));
</script>

<nav aria-label={t('admin.nav')}>
	{#each links as { href, label } (href)}
		<a {href} aria-current={isCurrent(href) ? 'page' : undefined}>{label}</a>
	{/each}
</nav>
{@render children()}

<style>
	nav {
		display: flex;
		flex-wrap: wrap;
		gap: 0.25rem 1.25rem;
		padding-bottom: 0.5rem;
		border-bottom: 1px solid var(--line);
	}
	a {
		color: var(--muted);
		text-decoration: none;
	}
	a:hover {
		color: var(--ink);
	}
	a[aria-current] {
		color: var(--ink);
		font-weight: 600;
	}
</style>
