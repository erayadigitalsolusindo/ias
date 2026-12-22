<script lang="ts">
	// Isian gambar: pratinjau, pilih, hapus. Pengubahan ukuran dilakukan pemanggil (toImage di brand.svelte.ts).
	import { t } from '#lib/i18n/index.svelte.ts';

	let { label, hint, src, outline = false, onpick, onremove }: { label: string; hint: string; src: string; outline?: boolean; onpick: (f: File) => void; onremove: () => void } = $props();
	let picker = $state<HTMLInputElement>();
	function change() {
		const f = picker!.files?.[0];
		if (f) onpick(f);
		picker!.value = ''; // memilih berkas yang sama lagi tetap memicu change
	}
	const btn = 'rounded border px-3 py-2 text-sm hover:bg-slate-100';
</script>

<div class="flex flex-wrap items-center gap-4">
	<span class="flex h-20 w-40 shrink-0 items-center justify-center rounded-lg border border-slate-200 bg-slate-50 p-2">
		{#if src}<img {src} alt={label} class="{outline ? 'logo ' : ''}max-h-full max-w-full" />{:else}<span class="text-xs text-slate-500">{t('wl.default')}</span>{/if}
	</span>
	<div class="min-w-48 flex-1 space-y-2">
		<p class="text-sm font-semibold">{label}</p>
		<p class="text-xs text-slate-500">{hint}</p>
		<div class="flex flex-wrap gap-2">
			<button type="button" class={btn} onclick={() => picker?.click()}><i class="icon-image-up mr-1.5"></i>{t('wl.upload')}</button>
			{#if src}<button type="button" class="{btn} text-red-600" onclick={onremove}><i class="icon-trash-2 mr-1.5"></i>{t('common.delete')}</button>{/if}
			<input bind:this={picker} type="file" accept="image/*" class="hidden" aria-label={label} onchange={change} />
		</div>
	</div>
</div>
