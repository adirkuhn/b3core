import { api } from '#lib/api/client.ts';
import { loaded } from '#lib/api/load.ts';
import { orders, type Order } from '#lib/market/workspace.ts';
import type { LayoutLoad } from './$types';

export const load: LayoutLoad = async ({ fetch, url }) => {
	const asked = url.searchParams.get('order');
	const order: Order = orders.find((o) => o.value === asked)?.value ?? 'turnover';
	const list = await loaded(
		api.GET('/api/v1/assets', { fetch, params: { query: { sort: order, limit: 60 } } })
	);
	return { order, assets: list.items };
};
