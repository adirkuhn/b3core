<script lang="ts">
	import { t } from '#lib/i18n/i18n.svelte.ts';
	import CustomEditor from '../CustomEditor.svelte';
</script>

<svelte:head><title>{t('custom.title_new')} | {t('admin.strategies')} | b3core</title></svelte:head>

<p><a href="/admin/strategies">{t('strategies.back')}</a></p>
<h1 id="custom-title">{t('custom.title_new')}</h1>
<p class="intro">{t('custom.intro')}</p>
<CustomEditor />

<style>
	.intro {
		max-width: 66ch;
		line-height: 1.5;
	}
</style>
