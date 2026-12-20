<script lang="ts">
	import { goto } from '$app/navigation';
	import { page } from '$app/state';
	import { Action } from '#lib/api/action.svelte.ts';
	import { api, call } from '#lib/api/client.ts';
	import Notice from '#lib/components/Notice.svelte';
	import type { LayoutProps } from './$types';

	let { data, children }: LayoutProps = $props();
	const action = new Action();

	const links = $derived([
		{ href: '/assets', label: 'Market' },
		{ href: '/suggestions', label: 'Suggestions' },
		{ href: '/journal', label: 'Journal' },
		...(data.user.platform_admin
			? [
					{ href: '/admin', label: 'Overview' },
					{ href: '/admin/events', label: 'Events' },
					{ href: '/admin/dead-letters', label: 'Failures' },
					{ href: '/admin/jobs', label: 'Jobs' },
					{ href: '/admin/event-types', label: 'Routing' },
					{ href: '/admin/tenants', label: 'Tenants' },
					{ href: '/admin/settings', label: 'Settings' }
				]
			: []),
		{ href: '/account', label: 'Account' }
	]);

	function isCurrent(href: string): boolean {
		const path = page.url.pathname;
		return path === href || (href !== '/admin' && path.startsWith(`${href}/`));
	}

	const logOut = () =>
		action.run(async () => {
			await call(api.DELETE('/api/v1/session'));
			await goto('/login', { invalidateAll: true });
		});
</script>

<header>
	<a class="name" href="/">b3core</a>
	<nav aria-label="Main">
		{#each links as { href, label } (href)}
			<a {href} aria-current={isCurrent(href) ? 'page' : undefined}>{label}</a>
		{/each}
	</nav>
	<button type="button" onclick={logOut} disabled={action.busy}>Log out</button>
</header>
<main class="stack">
	<Notice error={action.error} />
	{@render children()}
</main>

<style>
	header {
		display: flex;
		flex-wrap: wrap;
		align-items: center;
		gap: 0.25rem 2rem;
		padding: 0.5rem clamp(1rem, 4vw, 3rem);
		background: var(--surface);
		border-bottom: 1px solid var(--line);
	}
	.name {
		font-size: 1.25rem;
		font-weight: 700;
		font-stretch: 115%;
		text-decoration: none;
	}
	nav {
		display: flex;
		flex: 1;
		gap: 1.25rem;
		overflow-x: auto;
	}
	nav a {
		padding: 0.6rem 0;
		border-bottom: 3px solid transparent;
		color: var(--ink);
		text-decoration: none;
	}
	nav a:hover {
		border-color: var(--line);
	}
	nav a[aria-current] {
		border-color: var(--accent);
		font-weight: 600;
	}
	main {
		padding: 2rem clamp(1rem, 4vw, 3rem) 4rem;
		max-width: 90rem;
	}
	@media (max-width: 45rem) {
		nav {
			order: 1;
			flex-basis: 100%;
		}
		header {
			justify-content: space-between;
		}
	}
</style>
