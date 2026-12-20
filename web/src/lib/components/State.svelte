<script lang="ts">
	import type { Schemas } from '#lib/api/client.ts';

	const labels = {
		pending: 'Waiting',
		published: 'Delivered',
		dead: 'Failed',
		open: 'Needs attention',
		retried: 'Retried',
		archived: 'Archived'
	};
	let { state }: { state: Schemas['OutboxStatus'] | Schemas['DeadLetterStatus'] } = $props();
</script>

<span class={{ attention: state === 'dead' || state === 'open', quiet: state !== 'pending' }}>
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
