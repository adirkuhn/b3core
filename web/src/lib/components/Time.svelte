<script lang="ts">
	import { formatMoment } from '#lib/i18n/format.ts';

	let { at }: { at: string } = $props();
</script>

<time datetime={at}>{formatMoment(at)}</time>

<style>
	time {
		white-space: nowrap;
	}
</style>
