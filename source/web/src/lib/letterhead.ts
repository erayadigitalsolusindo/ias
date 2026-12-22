import { createQuery } from '@tanstack/svelte-query';
import { api } from '#lib/api.ts';
import { co } from '#lib/company.svelte.ts';

export type LetterheadData = { address: string; contact: string; signer_name: string; signer_title: string; logo: string | null; signature: string | null };
export const letterheadQuery = () => createQuery(() => ({ queryKey: ['letterhead', co.active], queryFn: () => api<LetterheadData>('/api/company/letterhead'), enabled: !!co.active }));
export const png = (b64: string | null | undefined) => (b64 ? `data:image/png;base64,${b64}` : '');
