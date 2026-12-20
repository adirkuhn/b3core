<script lang="ts">
	const format = new Intl.DateTimeFormat(undefined, { dateStyle: 'short', timeStyle: 'medium' });
	let { at }: { at: string } = $props();
</script>

<time datetime={at}>{format.format(new Date(at))}</time>

<style>
	time {
		white-space: nowrap;
	}
</style>
