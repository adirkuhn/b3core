<script lang="ts">
	import { t } from '#lib/i18n/i18n.svelte.ts';
	import SettingForm from './SettingForm.svelte';
	import type { PageProps } from './$types';

	let { data }: PageProps = $props();
</script>

<svelte:head><title>{t('admin.settings')} | b3core</title></svelte:head>

<h1>{t('admin.settings')}</h1>
<p>{t('admin.settings_intro')}</p>
{#each data.settings as setting (setting.key)}
	<SettingForm {setting} />
{/each}
