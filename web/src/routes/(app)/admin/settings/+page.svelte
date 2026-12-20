<script lang="ts">
	import SettingForm from './SettingForm.svelte';
	import type { PageProps } from './$types';

	let { data }: PageProps = $props();
</script>

<svelte:head><title>Settings | b3core</title></svelte:head>

<h1>Settings</h1>
<p>Changes apply at once. Secrets are stored encrypted and cannot be read again.</p>
{#each data.settings as setting (setting.key)}
	<SettingForm {setting} />
{/each}
