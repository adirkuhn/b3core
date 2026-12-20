<script lang="ts">
	import { page } from '$app/state';
	import type { LayoutProps } from './$types';

	let { children }: LayoutProps = $props();
	const links = [
		{ href: '/admin', label: 'Overview' },
		{ href: '/admin/events', label: 'Events' },
		{ href: '/admin/dead-letters', label: 'Failures' },
		{ href: '/admin/jobs', label: 'Jobs' },
		{ href: '/admin/event-types', label: 'Routing' },
		{ href: '/admin/tenants', label: 'Tenants' },
		{ href: '/admin/settings', label: 'Settings' }
	];
	const isCurrent = (href: string) =>
		page.url.pathname === href || (href !== '/admin' && page.url.pathname.startsWith(`${href}/`));
</script>

<nav aria-label="Administration">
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
