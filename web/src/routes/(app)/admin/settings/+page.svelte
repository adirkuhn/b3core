<script lang="ts">
	import { t } from '#lib/i18n/i18n.svelte.ts';
	import { groupSettings } from './groups.ts';
	import SettingForm from './SettingForm.svelte';
	import type { PageProps } from './$types';

	let { data }: PageProps = $props();
	const groups = $derived(groupSettings(data.settings));
</script>

<svelte:head><title>{t('admin.settings')} | b3core</title></svelte:head>

<h1>{t('admin.settings')}</h1>
<p class="intro">{t('admin.settings_intro')}</p>

<nav aria-label={t('setting.index')}>
	<ul>
		{#each groups as g (g.group)}
			<li><a href="#group-{g.group}">{t(`setting.group.${g.group}`)}</a></li>
		{/each}
	</ul>
</nav>

{#each groups as g (g.group)}
	<section id="group-{g.group}" aria-labelledby="title-{g.group}">
		<h2 id="title-{g.group}">{t(`setting.group.${g.group}`)}</h2>
		<p class="intro">{t(`setting.group.${g.group}.intro`)}</p>
		{#each g.settings as setting (setting.key)}
			<SettingForm {setting} />
		{/each}
	</section>
{/each}

<style>
	.intro {
		max-width: 66ch;
		line-height: 1.5;
	}
	nav ul {
		display: flex;
		flex-wrap: wrap;
		gap: 0.5rem;
		margin: 1rem 0 0;
		padding: 0;
		list-style: none;
	}
	nav a {
		display: inline-block;
		padding: 0.35rem 0.8rem;
		border: 1px solid var(--line);
		border-radius: 999px;
		text-decoration: none;
	}
	nav a:hover,
	nav a:focus-visible {
		border-color: var(--accent);
	}
	section {
		max-width: 52rem;
		margin-top: 2.5rem;
		scroll-margin-top: 1rem;
	}
	h2 {
		font-size: 1.35rem;
	}
	section > .intro {
		margin: 0.4rem 0 0.75rem;
		color: var(--muted);
	}
</style>
