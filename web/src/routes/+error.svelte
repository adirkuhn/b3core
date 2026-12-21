<script lang="ts">
	import { page } from '$app/state';
	import { t } from '#lib/i18n/i18n.svelte.ts';
</script>

<svelte:head><title>{t('auth.error_title')} | b3core</title></svelte:head>

<main class="stack">
	<h1>{page.status === 404 ? t('auth.not_found') : t('auth.cannot_show')}</h1>
	<p>
		{page.status === 404 ? t('auth.not_found_hint') : page.error?.message}
	</p>
	<p><a href="/">{t('auth.go_home')}</a></p>
</main>

<style>
	main {
		padding: 2rem clamp(1rem, 4vw, 3rem);
	}
</style>
