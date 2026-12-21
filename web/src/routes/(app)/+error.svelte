<script lang="ts">
	import Problem from '#lib/components/Problem.svelte';
</script>

<div class="problem"><Problem /></div>

<style>
	/* The market pages leave the space around them to their content. */
	:global(main.workspace) > .problem {
		max-width: 96rem;
		margin-inline: auto;
		padding: 1.5rem;
	}
</style>
