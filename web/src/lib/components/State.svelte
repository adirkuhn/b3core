<script lang="ts">
	const labels = {
		pending: 'Waiting',
		published: 'Delivered',
		dead: 'Failed',
		open: 'Needs attention',
		retried: 'Retried',
		archived: 'Archived',
		waiting: 'Waiting',
		running: 'Running',
		succeeded: 'Succeeded',
		failed: 'Failed'
	};
	let { state }: { state: keyof typeof labels } = $props();
	const attention = $derived(['dead', 'open', 'failed'].includes(state));
	const active = $derived(['pending', 'waiting', 'running'].includes(state));
</script>

<span class={{ attention: attention, quiet: !attention && !active }}>
	{labels[state]}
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
