<script lang="ts">
	import { t } from '#lib/i18n/i18n.svelte.ts';
	type Props = { label: string; question: string; confirm: string; busy?: boolean; onconfirm: () => void };
	let { label, question, confirm, busy = false, onconfirm }: Props = $props();
	let asking = $state(false);

	function accept() {
		asking = false;
		onconfirm();
	}
</script>

{#if asking}
	<div role="group" aria-label={question}>
		<span>{question}</span>
		<button type="button" onclick={accept}>{confirm}</button>
		<button type="button" onclick={() => (asking = false)}>{t('components.cancel')}</button>
	</div>
{:else}
	<button type="button" disabled={busy} onclick={() => (asking = true)}>{label}</button>
{/if}

<style>
	div {
		display: flex;
		flex-wrap: wrap;
		align-items: center;
		gap: 0.5rem;
	}
</style>
