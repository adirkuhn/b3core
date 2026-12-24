<script lang="ts">
	import { afterNavigate } from '$app/navigation';
	import { api } from '#lib/api/client.ts';
	import { t } from '#lib/i18n/i18n.svelte.ts';

	let { current = false }: { current?: boolean } = $props();
	let unread = $state(0);
	let checked = 0;

	// The count follows the navigation, at most once a minute, and on the page of
	// the alerts every time, where they are read.
	async function check(force: boolean) {
		if (!force && Date.now() - checked < 60_000) return;
		checked = Date.now();
		const { data } = await api.GET('/api/v1/notifications', { params: { query: { limit: 1 } } });
		if (data) unread = data.unread;
	}
	afterNavigate(({ to }) => void check(to?.url.pathname === '/alerts'));
</script>

<a
	href="/alerts"
	aria-current={current ? 'page' : undefined}
	aria-label={unread ? t('common.alerts_unread', { count: unread }) : undefined}
>
	{t('common.alerts')}{#if unread}<span class="count" aria-hidden="true">
			{unread > 99 ? '99+' : unread}
		</span>{/if}
</a>

<style>
	a {
		padding: 0.5rem 0;
		border-bottom: 3px solid transparent;
		color: var(--ink);
		text-decoration: none;
	}
	a:hover {
		border-color: var(--line);
	}
	a[aria-current] {
		border-color: var(--accent);
		font-weight: 600;
	}
	.count {
		display: inline-block;
		min-width: 1.25rem;
		margin-left: 0.3rem;
		padding: 0 0.35rem;
		border-radius: 0.65rem;
		background: var(--accent);
		color: var(--on-accent);
		font-size: 0.75rem;
		font-weight: 700;
		line-height: 1.25rem;
		text-align: center;
	}
</style>
