import type { PageLoad } from './$types';

export const load: PageLoad = ({ url }) => ({
	errorCode: url.searchParams.get('error'),
	linked: url.searchParams.get('google') === 'linked'
});
