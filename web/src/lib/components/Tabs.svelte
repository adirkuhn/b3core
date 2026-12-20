<script lang="ts">
	type Tab = { href: string; label: string; value: string | undefined };
	let { label, tabs, current }: { label: string; tabs: Tab[]; current: string | undefined } = $props();
</script>

<nav aria-label={label}>
	{#each tabs as tab (tab.href)}
		<a href={tab.href} aria-current={tab.value === current ? 'page' : undefined}>{tab.label}</a>
	{/each}
</nav>

<style>
	nav {
		display: flex;
		gap: 1.25rem;
	}
	a[aria-current] {
		color: var(--ink);
		font-weight: 600;
		text-decoration: none;
	}
</style>
