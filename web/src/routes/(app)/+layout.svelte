<script lang="ts">
	import { afterNavigate, goto } from '$app/navigation';
	import { page } from '$app/state';
	import { Action } from '#lib/api/action.svelte.ts';
	import { api, call } from '#lib/api/client.ts';
	import Notice from '#lib/components/Notice.svelte';
	import { i18n, locales, t, type Locale } from '#lib/i18n/i18n.svelte.ts';
	import AlertsLink from '#lib/alerts/AlertsLink.svelte';
	import AssetSearch from '#lib/market/AssetSearch.svelte';
	import { theme, themes, type Theme } from '#lib/theme.svelte.ts';
	import type { LayoutProps } from './$types';

	let { data, children }: LayoutProps = $props();
	const action = new Action();
	// Small screens keep the links behind a button.
	let open = $state(false);
	afterNavigate(() => (open = false));

	const places = $derived([
		{ href: '/assets', label: t('common.market') },
		{ href: '/suggestions', label: t('common.ideas') },
		{ href: '/screener', label: t('common.screener') },
		{ href: '/signals', label: t('common.signals') },
		{ href: '/watch', label: t('common.watch') },
		{ href: '/journal', label: t('common.journal') },
		{ href: '/portfolio', label: t('common.portfolio') }
	]);
	// Hiding the link is no authorisation: the API checks every request.
	const tools = $derived([
		...(data.user.platform_admin ? [{ href: '/admin', label: t('common.admin') }] : []),
		{ href: '/account', label: t('common.account') }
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
	<nav class={{ open }} id="places" aria-label={t('common.nav_main')}>
		{#each places as { href, label } (href)}
			<a {href} aria-current={isCurrent(href) ? 'page' : undefined}>{label}</a>
		{/each}
	</nav>
	<AssetSearch />
	<button
		type="button"
		class="quiet menu"
		aria-expanded={open}
		aria-controls="places tools"
		onclick={() => (open = !open)}
	>
		{t('common.menu')}
	</button>
	<nav class={['tools', { open }]} id="tools" aria-label={t('common.nav_account')}>
		<AlertsLink current={isCurrent('/alerts')} />
		{#each tools as { href, label } (href)}
			<a {href} aria-current={isCurrent(href) ? 'page' : undefined}>{label}</a>
		{/each}
		<label class="reader" for="language">{t('common.language')}</label>
		<select id="language" value={i18n.locale} onchange={(e) => i18n.set(e.currentTarget.value as Locale)}>
			{#each locales as l (l.value)}<option value={l.value} lang={l.value}>{l.label}</option>{/each}
		</select>
		<label class="reader" for="theme">{t('common.theme')}</label>
		<select id="theme" value={theme.choice} onchange={(e) => theme.set(e.currentTarget.value as Theme)}>
			{#each themes as value (value)}<option {value}>{t(`common.theme.${value}`)}</option>{/each}
		</select>
		<button type="button" class="quiet" onclick={logOut} disabled={action.busy}>{t('common.log_out')}</button>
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
		padding: 0.35rem max(1.5rem, calc((100% - 96rem) / 2 + 1.5rem));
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
		max-width: 96rem;
		margin-inline: auto;
		padding: 1.5rem 1.5rem 4rem;
	}
	/* The market fills the screen like a work tool. */
	main.workspace {
		display: block;
		padding: 0;
		max-width: none;
	}
	.menu {
		display: none;
	}
	#language,
	#theme {
		width: auto;
	}
	@media (max-width: 60rem) {
		header {
			gap: 0.5rem 0.75rem;
			padding-inline: 1rem;
		}
		header > :global([role='search']) {
			flex: 1;
			min-width: 0;
		}
		.menu {
			display: inline-flex;
		}
		nav {
			display: none;
			order: 1;
			flex: 1 1 100%;
			flex-wrap: wrap;
		}
		nav.open {
			display: flex;
		}
		main {
			padding: 1rem 1rem 3rem;
		}
	}
</style>
