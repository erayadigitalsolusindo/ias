<script lang="ts">
	import { onMount, tick } from 'svelte';
	import { goto } from '$app/navigation';
	import { useQueryClient } from '@tanstack/svelte-query';
	import { t, te, i18n } from '#lib/i18n/index.svelte.ts';
	import { api, setToken } from '#lib/api.ts';
	import { errKey, hrCompanies, loadSso } from '#lib/auth.svelte.ts';
	import { co, loadCompanies } from '#lib/company.svelte.ts';
	import { fiscalYear, initials, npwpOk } from '#lib/companyForm.ts';

	const qc = useQueryClient();
	// Alamat langsung atau akun tanpa perusahaan: perusahaan ditambah di Eraya HR bila instalasi ini memakainya.
	onMount(async () => { await loadSso(); if (hrCompanies()) window.top!.location.href = hrCompanies(true); });
	let name = $state(''), code = $state(''), isGroup = $state(false), groupName = $state(''), npwp = $state(''), pkp = $state(false), month = $state(1), error = $state(''), busy = $state(false), tried = $state(false);
	const months = $derived(Array.from({ length: 12 }, (_, i) => new Intl.DateTimeFormat(i18n.locale, { month: 'long' }).format(new Date(2000, i, 1))));

	const hasNpwp = $derived(/\d/.test(npwp));
	const bad = $derived({ name: !name.trim(), group: isGroup && !groupName.trim(), npwp: !npwpOk(npwp), pkp: pkp && !hasNpwp });
	const shownCode = $derived(code.trim().toUpperCase() || initials(name) || '—');
	const fy = $derived(fiscalYear(month, new Date()).map((d) => new Intl.DateTimeFormat(i18n.locale, { month: 'short', year: 'numeric' }).format(d)).join(' – '));
	const ready = $derived([
		['calendar-range', `${t('company.new.periods')} (${fy})`],
		['crown', t('company.new.owner')],
		...(co.list.length ? [] : [['clock', t('company.new.trial')]])
	]);

	async function submit(e: Event) {
		e.preventDefault();
		error = '';
		tried = true;
		if (Object.values(bad).some(Boolean)) {
			await tick();
			document.querySelector<HTMLElement>('form [aria-invalid="true"]')?.focus(); // tombol bisa jauh dari isian yang salah
			return;
		}
		busy = true;
		try {
			const r = await api<{ access_token: string }>('/api/companies', { name, code, npwp: npwp.trim() || null, is_pkp: pkp, fiscal_year_start_month: month, company_type: isGroup ? 'group' : 'single', group_company_name: isGroup ? groupName.trim() : '' });
			const desk = window.parent as any;
			if (desk !== window) { await desk.__siakCreated(r.access_token); return; } // jendela: induk yang pindah perusahaan dan menutup tab ini
			setToken(r.access_token);
			qc.clear();
			await loadCompanies();
			goto('/');
		} catch (x) { error = errKey(x); } finally { busy = false; }
	}
	const field = 'h-11 w-full rounded border px-3 text-sm';
</script>

{#snippet head(icon: string, title: string, hint: string)}
	<div class="mb-4 flex items-start gap-3">
		<span class="flex h-9 w-9 shrink-0 items-center justify-center rounded-lg bg-primary-100 text-lg text-primary-900"><i class="icon-{icon}" aria-hidden="true"></i></span>
		<div><h2 class="text-sm font-bold">{title}</h2><p class="text-xs text-slate-500">{hint}</p></div>
	</div>
{/snippet}
{#snippet warn(text: string)}<p class="mt-1.5 flex items-center gap-1.5 text-xs text-red-600" role="alert"><i class="icon-circle-alert"></i>{text}</p>{/snippet}
{#snippet kind(group: boolean, icon: string, title: string, hint: string)}
	<label class="flex cursor-pointer gap-3 rounded-xl border border-slate-200 p-3.5 hover:border-primary-400 has-[:checked]:border-primary-600 has-[:checked]:bg-primary-50 has-[:focus-visible]:ring-2 has-[:focus-visible]:ring-primary-500">
		<input type="radio" name="kind" value={group} bind:group={isGroup} class="sr-only" />
		<i class="icon-{icon} mt-0.5 text-2xl! text-primary-900" aria-hidden="true"></i>
		<span class="min-w-0 flex-1"><span class="block text-sm font-semibold text-slate-800">{title}</span><span class="mt-0.5 block text-xs font-normal normal-case text-slate-500">{hint}</span></span>
		<i class="{isGroup === group ? 'icon-circle-check text-primary-600' : 'icon-circle text-slate-300'} text-lg!" aria-hidden="true"></i>
	</label>
{/snippet}

<div class="flex justify-center px-4 py-6 sm:px-8">
	<div class="w-full max-w-6xl">
		<div class="relative overflow-hidden rounded-2xl bg-gradient-to-br from-primary-700 to-primary-500 p-6 text-[#fff] sm:p-8">
			<i class="icon-building-2 pointer-events-none absolute -bottom-10 right-4 text-[11rem]! leading-none! opacity-10" aria-hidden="true"></i>
			<h1 class="text-2xl font-bold text-[#fff]!">{t('company.new.title')}</h1>
			<p class="mt-1.5 max-w-xl text-sm opacity-90">{co.list.length ? '' : `${t('company.none')} `}{t('company.new.lead')}</p>
		</div>

		<form class="mt-5 grid items-start gap-5 grid-cols-1 lg:grid-cols-[minmax(0,1fr)_21rem]" onsubmit={submit} novalidate>
			<div class="space-y-5">
				<section class="rounded border bg-white p-5">
					{@render head('building-2', t('company.new.identity'), t('company.new.identityHint'))}
					<div class="grid gap-x-4 gap-y-4 sm:grid-cols-[minmax(0,1fr)_11rem]">
						<div>
							<label class="block text-sm">{t('company.name')}<input bind:value={name} maxlength="150" required aria-invalid={tried && bad.name} autocomplete="organization" class={field} /></label>
							{#if tried && bad.name}{@render warn(t('company.new.nameNeed'))}{/if}
						</div>
						<label class="block text-sm">{t('company.codeLabel')}<input value={code} oninput={(e) => (code = e.currentTarget.value = e.currentTarget.value.replace(/[^A-Za-z0-9-]/g, '').toUpperCase())} maxlength="10" aria-describedby="code-hint" class="{field} uppercase" /></label>
					</div>
					<p id="code-hint" class="mt-2 text-xs text-slate-500">{t('company.codeHint')}</p>
				</section>

				<section class="rounded border bg-white p-5">
					{@render head('network', t('company.new.kind'), t('company.new.kindHint'))}
					<div class="grid gap-3 sm:grid-cols-2" role="radiogroup" aria-label={t('company.new.kind')}>
						{@render kind(false, 'store', t('company.new.single'), t('company.new.singleHint'))}
						{@render kind(true, 'network', t('company.isGroup'), t('company.groupHint'))}
					</div>
					{#if isGroup}
						<div class="mt-4">
							<label class="block text-sm">{t('company.groupName')}<input bind:value={groupName} maxlength="150" required aria-invalid={tried && bad.group} class={field} /></label>
							{#if tried && bad.group}{@render warn(t('company.new.groupNeed'))}{/if}
						</div>
					{/if}
				</section>

				<section class="rounded border bg-white p-5">
					{@render head('receipt-text', t('company.new.tax'), t('company.new.taxHint'))}
					<label class="block text-sm">{t('company.npwp')}<input bind:value={npwp} inputmode="numeric" maxlength="30" aria-invalid={bad.npwp || bad.pkp} class={field} /></label>
					{#if bad.npwp}{@render warn(t('company.new.npwpBad'))}{/if}
					<label class="mt-4 flex cursor-pointer items-start gap-3 rounded-xl border border-slate-200 p-3.5 text-sm has-[:checked]:border-primary-600 has-[:checked]:bg-primary-50">
						<input type="checkbox" bind:checked={pkp} class="mt-0.5 h-4 w-4 accent-primary-600" />
						<span><span class="block font-semibold text-slate-800">{t('company.pkp')}</span><span class="block text-xs font-normal normal-case text-slate-500">{t('company.new.pkpHint')}</span></span>
					</label>
					{#if bad.pkp}{@render warn(t('company.new.pkpNeed'))}{/if}
				</section>

				<section class="rounded border bg-white p-5">
					{@render head('calendar-range', t('company.new.fy'), t('company.new.fyHint'))}
					<label class="block text-sm">{t('company.fy')}
						<select bind:value={month} class={field}>
							{#each months as m, i}<option value={i + 1}>{m}</option>{/each}
						</select>
					</label>
				</section>
			</div>

			<aside class="space-y-4 lg:sticky lg:top-4">
				<div class="overflow-hidden rounded-2xl border border-slate-200 bg-white shadow-sm">
					<p class="border-b border-slate-100 px-5 py-3 text-xs font-semibold text-slate-500">{t('company.new.preview')}</p>
					<div class="p-5">
						<div class="flex items-center gap-3">
							<span class="flex h-14 min-w-14 items-center justify-center rounded-xl bg-primary-700 px-2 text-base font-bold text-[#fff]">{shownCode}</span>
							<div class="min-w-0">
								<p class="break-words font-bold leading-snug {name.trim() ? '' : 'text-slate-400'}">{name.trim() || t('company.name')}</p>
								<p class="break-words text-xs text-slate-500">{isGroup ? groupName.trim() || t('company.isGroup') : t('company.new.single')}</p>
							</div>
						</div>
						<dl class="mt-4 space-y-2.5 border-t border-slate-100 pt-4 text-sm">
							<div class="flex justify-between gap-3"><dt class="text-slate-500">NPWP</dt><dd class="break-all text-right font-medium">{npwp.trim() || t('company.new.npwpNone')}</dd></div>
							<div class="flex justify-between gap-3"><dt class="text-slate-500">PKP</dt><dd class="font-medium">{t(pkp ? 'company.new.yes' : 'company.new.no')}</dd></div>
							<div class="flex justify-between gap-3"><dt class="text-slate-500">{t('company.new.fy')}</dt><dd class="text-right font-medium">{fy}</dd></div>
							<div class="flex justify-between gap-3"><dt class="text-slate-500">{t('company.new.currency')}</dt><dd class="font-medium">IDR</dd></div>
						</dl>
						{#if error}<p class="mt-4 text-sm text-red-600" role="alert">{te(error)}</p>{/if}
						<button disabled={busy} class="mt-5 flex h-11 w-full items-center justify-center rounded bg-orange-600 px-4 text-sm text-white hover:bg-orange-700 disabled:opacity-50"><i class="icon-{busy ? 'loader-circle animate-spin' : 'plus'} mr-1.5"></i>{t('company.create')}</button>
					</div>
				</div>
				<div class="rounded-2xl border border-slate-200 bg-white p-5 text-sm shadow-sm">
					<p class="font-semibold">{t('company.new.ready')}</p>
					<ul class="mt-3 space-y-2.5 text-slate-600">
						{#each ready as [icon, text]}<li class="flex gap-2.5"><i class="icon-{icon} mt-0.5 text-base! text-primary-900" aria-hidden="true"></i><span>{text}</span></li>{/each}
					</ul>
					<p class="mt-4 border-t border-slate-100 pt-4 font-semibold">{t('company.new.next')}</p>
					<ol class="mt-3 space-y-2.5 text-slate-600">
						{#each [t('company.new.nextCoa'), t('company.new.nextBank')] as s, i}<li class="flex gap-2.5"><span class="flex h-5 w-5 shrink-0 items-center justify-center rounded-full bg-primary-100 text-[11px] font-bold text-primary-900">{i + 1}</span><span>{s}</span></li>{/each}
					</ol>
				</div>
			</aside>
		</form>
	</div>
</div>
