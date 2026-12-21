import { api } from '#lib/api/client.ts';
import { loaded } from '#lib/api/load.ts';
import { kinds, orders, type Kind, type Order } from '#lib/market/workspace.ts';
import type { LayoutLoad } from './$types';

export const load: LayoutLoad = async ({ fetch, url }) => {
	const askedOrder = url.searchParams.get('order');
	const askedKind = url.searchParams.get('kind');
	const order: Order = orders.find((o) => o.value === askedOrder)?.value ?? 'turnover';
	const kind: Kind = kinds.find((k) => k.value === askedKind)?.value ?? 'all';
	const query = { sort: order, limit: 60, ...(kind !== 'all' && { kind }) };
	const list = await loaded(api.GET('/api/v1/assets', { fetch, params: { query } }));
	return { order, kind, assets: list.items };
};
