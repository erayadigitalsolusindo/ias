<script lang="ts">
	// Kunci layar (Ctrl+Alt+L atau sesi habis karena tidak ada aktivitas): menutupi meja kerja sampai PIN benar. Sesi tetap hidup; ini penghalang di layar, bukan logout.
	import { api } from '#lib/api.ts';
	import { auth, errKey } from '#lib/auth.svelte.ts';
	import { i18n, t, te } from '#lib/i18n/index.svelte.ts';
	import Avatar from '#lib/Avatar.svelte';

	let { idle, onunlock, onlogout }: { idle: boolean; onunlock: () => void; onlogout: () => void } = $props();
	let resumed = $state(false); // sesi habis: pilih lanjut kerja dulu, baru PIN
	const choosing = $derived(idle && !resumed);
	let pin = $state(''), error = $state(''), busy = $state(false), now = $state(new Date());
	let input = $state<HTMLInputElement>();

	$effect(() => {
		(document.activeElement as HTMLElement | null)?.blur(); // fokus jangan tertinggal di jendela (iframe) di belakang
		input?.focus();
		const c = setInterval(() => (now = new Date()), 15000);
		return () => clearInterval(c);
	});

	async function submit(e?: Event) {
		e?.preventDefault();
		if (busy || !/^\d{6}$/.test(pin)) return;
		busy = true; error = '';
		try {
			await api('/api/me/pin/verify', { pin });
			onunlock();
		} catch (x) {
			if ((x as { code?: string }).code === 'pin_not_set') return onunlock(); // PIN dihapus di tempat lain: tidak ada yang bisa dicocokkan
			error = errKey(x); pin = '';
			input?.focus();
		} finally { busy = false; }
	}
	const hhmm = $derived(now.toLocaleTimeString('id-ID', { hour: '2-digit', minute: '2-digit' }).replace('.', ':'));
	const day = $derived(now.toLocaleDateString(i18n.locale === 'en' ? 'en-GB' : i18n.locale, { weekday: 'long', day: 'numeric', month: 'long', year: 'numeric' }));
</script>

<div role="dialog" aria-modal="true" aria-labelledby="lock-title" class="lock fixed inset-0 z-[100] flex flex-col items-center justify-center gap-8 p-6 text-[#fff]">
	<div class="text-center">
		<p class="text-7xl font-extralight tabular-nums tracking-tight">{hhmm}</p>
		<p class="mt-1 text-sm text-[#fff]/70">{day}</p>
	</div>
	<form class="flex w-full max-w-xs flex-col items-center gap-4 rounded-2xl border border-[#fff]/15 bg-[#fff]/10 p-6 shadow-2xl backdrop-blur-md" onsubmit={submit}>
		<Avatar class="h-20 w-20 border-4 border-[#fff]/30 text-2xl" />
		<div class="text-center">
			<h2 id="lock-title" class="text-lg font-semibold">{auth.account?.name}</h2>
			<p class="flex items-center justify-center gap-1.5 text-xs text-[#fff]/70"><i class="icon-lock"></i>{t(idle ? 'idle.title' : 'lock.title')}</p>
		</div>
		{#if choosing}
			<button type="button" class="flex w-full items-center justify-center gap-2 rounded-xl bg-[#fff] py-2.5 text-sm font-semibold text-primary-950 hover:opacity-90" onclick={() => (resumed = true)}><i class="icon-play"></i>{t('idle.continue')}</button>
			<button type="button" class="flex w-full items-center justify-center gap-2 rounded-xl border border-[#fff]/30 py-2.5 text-sm font-semibold hover:bg-[#fff]/10" onclick={onlogout}><i class="icon-log-out"></i>{t('nav.logout')}</button>
		{:else}
		<label class="sr-only" for="lock-pin">{t('lock.pin')}</label>
		<input id="lock-pin" bind:this={input} bind:value={pin} oninput={() => { pin = pin.replace(/\D/g, '').slice(0, 6); if (pin.length === 6) submit(); }}
			type="password" inputmode="numeric" maxlength="6" autocomplete="off" placeholder={t('lock.hint')} data-nofl
			class="w-full rounded-xl border border-[#fff]/25 bg-[#000]/25 px-4 py-3 text-center text-2xl tracking-[0.6em] text-[#fff] outline-none placeholder:text-xs placeholder:tracking-normal placeholder:text-[#fff]/50 focus:border-[#fff]/60" />
		<div class="flex gap-2" aria-hidden="true">{#each Array(6) as _, i}<span class="h-2.5 w-2.5 rounded-full transition {i < pin.length ? 'bg-[#fff]' : 'bg-[#fff]/25'}"></span>{/each}</div>
		{#if error}<p class="text-center text-sm text-[#fecaca]" role="alert">{te(error)}</p>{/if}
		<button disabled={busy || pin.length !== 6} class="flex w-full items-center justify-center gap-2 rounded-xl bg-[#fff] py-2.5 text-sm font-semibold text-primary-950 hover:opacity-90 disabled:opacity-50">
			<i class={busy ? 'icon-loader-circle animate-spin' : 'icon-lock-open'}></i>{t('lock.unlock')}
		</button>
		<button type="button" class="text-xs text-[#fff]/70 hover:text-[#fff] hover:underline" onclick={onlogout}><i class="icon-log-out mr-1"></i>{t('nav.logout')}</button>
		{/if}
	</form>
</div>

<style>
	/* Selalu gelap di kedua tema: primary-400/500 tidak dibalik mode gelap (app.css). */
	.lock { background: radial-gradient(70% 60% at 20% 10%, color-mix(in srgb, var(--color-primary-500) 55%, transparent), transparent 70%), radial-gradient(60% 60% at 90% 100%, color-mix(in srgb, var(--color-primary-400) 35%, transparent), transparent 70%), rgb(10 20 36 / 0.82); backdrop-filter: blur(18px); }
</style>
