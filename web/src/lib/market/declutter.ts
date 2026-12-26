import type { Schemas } from '#lib/api/client.ts';
import { t } from '#lib/i18n/i18n.svelte.ts';
import { biasOf } from './chart.ts';
import { candleName } from './explain.ts';

export type Signal = {
	date: string;
	name: string;
	bias: 'bullish' | 'bearish' | undefined;
	meaning: string;
};

/** The last signals among the dates shown, newest first: patterns and setups, each with what it means. */
export function recentSignals(
	patterns: Schemas['Pattern'][],
	setups: Schemas['Setup'][],
	dates: Set<string>,
	most: number
): Signal[] {
	const all: Signal[] = [
		...patterns.map((p) => {
			const bias = biasOf(p.candle);
			return {
				date: p.date,
				name: candleName(p.candle),
				bias,
				meaning: t(
					bias === 'bullish'
						? 'signal.candle_up'
						: bias === 'bearish'
							? 'signal.candle_down'
							: 'signal.candle_doubt'
				)
			};
		}),
		...setups.map((s) => ({
			date: s.date,
			name: `${t(`setup.${s.name}`)}${s.status === 'confirmed' ? ' ✓' : ''}`,
			bias: s.direction,
			meaning: t(`setup.${s.name}.help`)
		}))
	];
	return all
		.filter((s) => dates.has(s.date))
		.toSorted((a, b) => b.date.localeCompare(a.date))
		.slice(0, most);
}

type Labelled = { value: number; text: string; note?: string; pinned?: boolean | undefined };

/**
 * Joins the levels less than gap apart into one name, then keeps the most
 * nearest the close, from the lowest up. Pinned levels, those of the idea
 * chosen, are never joined nor dropped.
 */
export function mergeLevels<T extends Labelled>(levels: T[], gap: number, most: number, close: number): T[] {
	const pinned = levels.filter((l) => l.pinned);
	const joined: T[] = [];
	for (const l of levels.filter((l) => !l.pinned).toSorted((a, b) => a.value - b.value)) {
		const last = joined.at(-1);
		if (last && l.value - last.value < gap) {
			joined[joined.length - 1] = {
				...last,
				text: `${last.text} + ${l.text}`,
				note: [last.note, l.note].filter(Boolean).join(' · ') || undefined
			};
		} else {
			joined.push(l);
		}
	}
	return joined
		.toSorted((a, b) => Math.abs(a.value - close) - Math.abs(b.value - close))
		.slice(0, most)
		.concat(pinned)
		.toSorted((a, b) => a.value - b.value);
}

export type LogicalRange = { from: number; to: number };

/** Zooms a range of bars by a factor around an anchor, keeping at least ten bars. */
export function zoomRange(range: LogicalRange, anchor: number, factor: number): LogicalRange {
	const width = range.to - range.from;
	const next = Math.max(10, width * factor);
	const share = width > 0 ? (anchor - range.from) / width : 0.5;
	const from = anchor - share * next;
	return { from, to: from + next };
}
