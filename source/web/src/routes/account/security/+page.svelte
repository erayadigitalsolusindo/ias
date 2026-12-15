<script lang="ts">
	import { t, te } from '#lib/i18n/index.svelte.ts';
	import { api } from '#lib/api.ts';
	import { auth, errKey, loadMe } from '#lib/auth.svelte.ts';

	let setup = $state<{ secret: string; otpauth_url: string } | null>(null);
	let code = $state(''), codes = $state<string[]>([]), error = $state('');
	let disPw = $state(''), disCode = $state('');
	let oldPw = $state(''), newPw = $state(''), pwMsg = $state('');

	const run = async (fn: () => Promise<void>) => { error = ''; try { await fn(); } catch (x) { error = errKey(x); } };
	const start = () => run(async () => { setup = await api('/api/me/mfa/setup', {}); });
	const enable = () => run(async () => {
		codes = (await api<{ recovery_codes: string[] }>('/api/me/mfa/enable', { code })).recovery_codes;
		setup = null; code = ''; await loadMe();
	});
	const disable = () => run(async () => { await api('/api/me/mfa/disable', { password: disPw, code: disCode }); disPw = disCode = ''; await loadMe(); });
	const changePw = () => run(async () => { await api('/api/me/password', { old: oldPw, new: newPw }); oldPw = newPw = ''; pwMsg = 'sec.pw.saved'; });
</script>

<div class="mx-auto max-w-xl space-y-8 p-8">
	<h1 class="text-2xl font-semibold">{t('sec.title')}</h1>
	{#if error}<p class="text-sm text-red-600">{te(error)}</p>{/if}

	<section class="space-y-3">
		<h2 class="font-medium">{t('sec.mfa')}: {auth.account?.mfa_enabled ? t('sec.mfa.on') : t('sec.mfa.off')}</h2>
		{#if !auth.account?.has_password}
			<p class="text-sm text-slate-600">{t('sec.mfa.sso')}</p>
		{:else if !auth.account.mfa_enabled && !setup}
			<button class="rounded border px-3 py-2" onclick={start}>{t('sec.mfa.start')}</button>
		{:else if setup}
			<p class="text-sm">{t('sec.mfa.scan')}</p>
			<code class="block break-all rounded bg-slate-100 p-2 text-xs">{setup.otpauth_url}</code>
			<input bind:value={code} placeholder="123456" class="w-full rounded border px-3 py-2" />
			<button class="rounded border px-3 py-2" onclick={enable}>{t('sec.mfa.confirm')}</button>
		{:else}
			<input bind:value={disPw} type="password" placeholder={t('login.password')} class="w-full rounded border px-3 py-2" />
			<input bind:value={disCode} placeholder={t('login.code')} class="w-full rounded border px-3 py-2" />
			<button class="rounded border px-3 py-2" onclick={disable}>{t('sec.mfa.disable')}</button>
		{/if}
		{#if codes.length}
			<p class="text-sm">{t('sec.mfa.codes')}</p>
			<pre class="rounded bg-slate-100 p-2 text-sm">{codes.join('\n')}</pre>
		{/if}
	</section>

	<section class="space-y-3">
		<h2 class="font-medium">{t('sec.pw')}</h2>
		{#if auth.account?.has_password}<input bind:value={oldPw} type="password" placeholder={t('sec.pw.old')} class="w-full rounded border px-3 py-2" />{/if}
		<input bind:value={newPw} type="password" placeholder={t('reset.new')} class="w-full rounded border px-3 py-2" />
		<button class="rounded border px-3 py-2" onclick={changePw}>{t('sec.pw.save')}</button>
		{#if pwMsg}<p class="text-sm text-green-700">{te(pwMsg)}</p>{/if}
	</section>
</div>
