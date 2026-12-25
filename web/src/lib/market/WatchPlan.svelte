<script lang="ts">
	import type { Schemas } from '#lib/api/client.ts';
	import { formatDecimal, formatPrice } from '#lib/i18n/format.ts';
	import { t } from '#lib/i18n/i18n.svelte.ts';

	let {
		watch,
		direction,
		close
	}: { watch: Schemas['Watch']; direction: 'bullish' | 'bearish'; close: number } = $props();

	const up = $derived(direction === 'bullish');
	const history = $derived(watch.history);
	const neither = $derived(history ? history.episodes - history.target - history.stop : 0);
	const checks = $derived([
		{
			ok: (watch.volume_ratio ?? 0) >= 1,
			text: t('watch_plan.volume', { ratio: formatDecimal(watch.volume_ratio ?? 0) })
		},
		{
			ok: up ? watch.rsi > 50 : watch.rsi < 50,
			text: t(up ? 'watch_plan.rsi_up' : 'watch_plan.rsi_down', { rsi: formatDecimal(watch.rsi) })
		},
		{
			ok: watch.stop === undefined || (up ? close > watch.stop : close < watch.stop),
			text: t(up ? 'watch_plan.above_stop' : 'watch_plan.below_stop')
		}
	]);
</script>

<section class="plan" aria-label={t('watch_plan.title')}>
	<h3>{t('watch_plan.title')}</h3>
	<p>
		{t(up ? 'watch_plan.confirm_above' : 'watch_plan.confirm_below', {
			price: formatPrice(watch.confirm)
		})}
	</p>
	<p>
		{#if watch.stop !== undefined && watch.reward_risk !== undefined}
			{t('watch_plan.target_stop', {
				target: formatPrice(watch.target),
				stop: formatPrice(watch.stop),
				ratio: formatDecimal(watch.reward_risk)
			})}
		{:else}
			{t('watch_plan.target', { target: formatPrice(watch.target) })}
		{/if}
		{#if watch.projected}{t('watch_plan.projected')}{/if}
		{t('watch_plan.pace', { sessions: watch.pace })}
	</p>
	{#if history}
		<p>
			{#if history.episodes === 0}
				{t('watch_plan.never')}
			{:else}
				{t('watch_plan.history', {
					episodes: history.episodes,
					target: history.target,
					to_target: history.to_target ?? '—',
					stop: history.stop,
					to_stop: history.to_stop ?? '—',
					neither
				})}
			{/if}
		</p>
	{/if}
	{#if watch.turns.length}
		<ul class="turns">
			{#each watch.turns as turn (turn.horizon)}
				<li>
					{t(
						turn.horizon === 'long'
							? up
								? 'watch_plan.turn_weekly_above'
								: 'watch_plan.turn_weekly_below'
							: up
								? 'watch_plan.turn_above'
								: 'watch_plan.turn_below',
						{ horizon: t(`horizon.${turn.horizon}`), price: formatPrice(turn.price) }
					)}
				</li>
			{/each}
		</ul>
	{/if}
	<ul class="checks">
		{#each checks as check (check.text)}
			<li data-ok={String(check.ok)}>
				<span aria-hidden="true">{check.ok ? '✓' : '✗'}</span>
				<span class="visually-hidden">{t(check.ok ? 'watch_plan.yes' : 'watch_plan.no')}</span>
				{check.text}
			</li>
		{/each}
	</ul>
</section>

<style>
	.plan {
		display: grid;
		gap: 0.35rem;
		margin-top: 0.4rem;
		padding-top: 0.6rem;
		border-top: 1px solid var(--line);
	}
	h3 {
		font-size: 1rem;
	}
	p {
		max-width: 70ch;
	}
	ul {
		margin: 0;
		padding-left: 1.1rem;
	}
	.checks {
		list-style: none;
		padding-left: 0;
	}
	.checks li[data-ok='false'] {
		color: var(--muted);
	}
	.visually-hidden {
		position: absolute;
		width: 1px;
		height: 1px;
		overflow: hidden;
		clip-path: inset(50%);
	}
</style>
