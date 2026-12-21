<script lang="ts">
	import { t } from '#lib/i18n/i18n.svelte.ts';

	const labels = {
		pending: 'components.state_waiting',
		published: 'components.state_delivered',
		dead: 'components.state_failed',
		open: 'components.state_open',
		retried: 'components.state_retried',
		archived: 'components.state_archived',
		waiting: 'components.state_waiting',
		running: 'components.state_running',
		succeeded: 'components.state_succeeded',
		failed: 'components.state_failed'
	} as const;
	let { state }: { state: keyof typeof labels } = $props();
	const attention = $derived(['dead', 'open', 'failed'].includes(state));
	const active = $derived(['pending', 'waiting', 'running'].includes(state));
</script>

<span class={{ attention: attention, quiet: !attention && !active }}>
	{t(labels[state])}
</span>

<style>
	span {
		white-space: nowrap;
		font-weight: 600;
	}
	.quiet {
		font-weight: 400;
		color: var(--muted);
	}
	.attention {
		padding: 0.1rem 0.5rem;
		border-radius: 1rem;
		background: var(--warn-tint);
		color: var(--warn);
		font-weight: 600;
	}
</style>
