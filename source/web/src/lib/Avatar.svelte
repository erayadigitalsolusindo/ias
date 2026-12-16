<script lang="ts">
	// Foto profil akun yang sedang masuk; tanpa foto = inisial nama. Ukuran dan huruf diatur lewat class.
	import { auth } from '#lib/auth.svelte.ts';

	let { class: cls = '' } = $props();
	const initials = $derived((auth.account?.name ?? '').split(/\s+/).filter(Boolean).slice(0, 2).map((x) => x[0].toUpperCase()).join(''));
</script>

{#if auth.account?.avatar}
	<img src="data:image/jpeg;base64,{auth.account.avatar}" alt="" class="shrink-0 rounded-full object-cover {cls}" />
{:else}
	<span class="flex shrink-0 items-center justify-center rounded-full bg-primary-800 font-bold text-[#fff] {cls}" aria-hidden="true">{initials}</span>
{/if}
