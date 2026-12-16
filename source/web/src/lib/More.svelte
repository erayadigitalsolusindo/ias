<script lang="ts">
	import { t } from '#lib/i18n/index.svelte.ts';
	let { q }: { q: { hasMore: boolean; busy: boolean; more: () => unknown } } = $props();
</script>

{#if q.hasMore}<div class="mt-2 text-center print:hidden"><button type="button" class="rounded-lg border border-slate-200 bg-white px-4 py-2 text-sm font-medium capitalize hover:bg-slate-100" disabled={q.busy} onclick={() => q.more()}>{t('jr.more')}</button></div>{/if}
