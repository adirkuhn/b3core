<script lang="ts">
	import { goto } from '$app/navigation';
	import { page } from '$app/state';
	import { Action } from '#lib/api/action.svelte.ts';
	import { api, call } from '#lib/api/client.ts';
	import Notice from '#lib/components/Notice.svelte';
	import AssetSearch from '#lib/market/AssetSearch.svelte';
	import type { LayoutProps } from './$types';

	let { data, children }: LayoutProps = $props();
	const action = new Action();

	const places = [
		{ href: '/assets', label: 'Market' },
		{ href: '/suggestions', label: 'Ideas' },
		{ href: '/journal', label: 'Journal' }
	];
	// Hiding the link is no authorisation: the API checks every request.
	const tools = $derived([
		...(data.user.platform_admin ? [{ href: '/admin', label: 'Admin' }] : []),
		{ href: '/account', label: 'Account' }
	]);

	function isCurrent(href: string): boolean {
		const path = page.url.pathname;
		return path === href || path.startsWith(`${href}/`);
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
		{#each places as { href, label } (href)}
			<a {href} aria-current={isCurrent(href) ? 'page' : undefined}>{label}</a>
		{/each}
	</nav>
	<AssetSearch />
	<nav class="tools" aria-label="Account">
		{#each tools as { href, label } (href)}
			<a {href} aria-current={isCurrent(href) ? 'page' : undefined}>{label}</a>
		{/each}
		<button type="button" class="quiet" onclick={logOut} disabled={action.busy}>Log out</button>
	</nav>
</header>
<main class={['stack', { workspace: page.url.pathname.startsWith('/assets') }]}>
	<Notice error={action.error} />
	{@render children()}
</main>

<style>
	header {
		display: flex;
		flex-wrap: wrap;
		align-items: center;
		gap: 0.25rem 2rem;
		padding: 0.35rem clamp(1rem, 2vw, 1.5rem);
		background: var(--surface);
		border-bottom: 1px solid var(--line);
	}
	.name {
		font-size: 1.2rem;
		font-weight: 700;
		font-stretch: 115%;
		text-decoration: none;
	}
	nav {
		display: flex;
		align-items: center;
		gap: 1.25rem;
	}
	.tools {
		margin-left: auto;
	}
	nav a {
		padding: 0.5rem 0;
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
	.quiet {
		border: 1px solid var(--line);
		background: none;
		color: var(--ink);
	}
	main {
		padding: 2rem clamp(1rem, 4vw, 3rem) 4rem;
		max-width: 90rem;
	}
	/* The market fills the screen like a work tool. */
	main.workspace {
		display: block;
		padding: 0;
		max-width: none;
	}
	@media (max-width: 45rem) {
		header {
			gap: 0.5rem 1rem;
		}
		.tools {
			margin-left: 0;
		}
	}
</style>
