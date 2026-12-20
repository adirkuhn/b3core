<script lang="ts">
	let { error = '', done = '' }: { error?: string; done?: string } = $props();
</script>

{#if error}<p class="notice error" role="alert">{error}</p>{/if}
{#if done}<p class="notice done" role="status">{done}</p>{/if}

<style>
	.notice {
		margin: 0;
		padding: 0.5rem 0.75rem;
		border-radius: var(--radius);
		max-width: 60ch;
	}
	.error {
		background: var(--bad-tint);
		color: var(--bad);
	}
	.done {
		background: var(--good-tint);
		color: var(--accent);
	}
</style>
