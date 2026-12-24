import { expect, test } from 'bun:test';
import { ENDPOINTS, endpointsFor, withoutHr, OPTIONAL_QUERY, REQUIRED, TYPES, bodyFields, bodyOwner, bodySample, fieldText, isRequired, keyOf, responseSample, typeName, uriSample } from './apidocs.ts';
import { DESC, EVENT_GROUPS, FIELDS, GROUPS, PATH_PARAMS } from './apidocs.text.ts';

const keys = ENDPOINTS.map(keyOf);
const byKey = (k: string) => ENDPOINTS.find((e) => keyOf(e) === k)!;

test('setiap endpoint punya penjelasan dan kelompok; tidak ada penjelasan basi', () => {
	expect(keys.filter((k) => !DESC[k]?.[0] || !DESC[k]?.[1])).toEqual([]);
	expect(Object.keys(DESC).filter((k) => !keys.includes(k))).toEqual([]);
	expect(ENDPOINTS.filter((e) => !GROUPS.some((g) => g.match.test(e.path))).map(keyOf)).toEqual([]);
	expect(ENDPOINTS.flatMap((e) => [...e.path.matchAll(/\{(\w+)\}/g)].map((m) => m[1])).filter((p) => !PATH_PARAMS[p])).toEqual([]);
});

test('peristiwa webhook di web sama dengan yang dipicu backend', async () => {
	const go = await Bun.file(new URL('../../../backend/internal/activity/activity.go', import.meta.url)).text();
	const map = go.slice(go.indexOf('var webhookEvents'), go.indexOf('\n}', go.indexOf('var webhookEvents')));
	const backend = [...new Set([...map.matchAll(/": +"([a-z_.]+)"/g)].map((m) => m[1])), 'ping'].sort();
	expect(EVENT_GROUPS.flatMap((g) => g.events.map((e) => e.key)).sort()).toEqual(backend);
});

test('daftar wajib/opsional merujuk ke isian yang ada', () => {
	for (const [owner, names] of Object.entries(REQUIRED)) {
		const f = (TYPES[owner] ?? byKey(owner)?.fields ?? []).map((x) => x.name);
		expect(names.split(' ').filter((n) => !f.includes(n)).map((n) => `${owner}.${n}`)).toEqual([]);
	}
	for (const [k, names] of Object.entries(OPTIONAL_QUERY)) {
		const f = (byKey(k)?.query ?? []).map((x) => x.name);
		expect(names.split(' ').filter((n) => !f.includes(n)).map((n) => `${k}#${n}`)).toEqual([]);
	}
	expect(Object.keys(FIELDS).filter((k) => k.includes('#') && !keys.includes(k.split('#')[0]))).toEqual([]);
});

test('setiap isian badan (termasuk yang bersarang) dan query punya keterangan', () => {
	const missing = new Set<string>(), seen = new Set<string>();
	const walk = (owner: string, fields: typeof TYPES[string], ep: string) => {
		for (const f of fields) {
			if (!fieldText(owner, f, 1, ep)) missing.add(`${owner || ep}.${f.name}`);
			const t = typeName(f.type);
			if (t && !seen.has(t)) { seen.add(t); walk(t, TYPES[t], ep); }
		}
	};
	for (const e of ENDPOINTS) { walk(bodyOwner(e), bodyFields(e) ?? [], keyOf(e)); walk('', e.query ?? [], keyOf(e)); }
	expect([...missing]).toEqual([]);
});

test('contoh permintaan memuat semua isian wajib', () => {
	for (const e of ENDPOINTS) {
		const b = bodySample(e);
		if (b) {
			const o = JSON.parse(b);
			expect(bodyFields(e)!.filter((f) => isRequired(bodyOwner(e), f, keyOf(e)) && !(f.name in o)).map((f) => `${keyOf(e)} ${f.name}`)).toEqual([]);
		}
		for (const r of e.responses) responseSample(r);
		expect(uriSample(e)).not.toContain('{');
	}
	expect(JSON.parse(bodySample(byKey('POST /api/v1/invoices')))).toEqual({ customer_id: '<uuid>', date: '2026-01-31', lines: [{ description: 'Jasa konsultasi', qty: 1, price: '1500000.00' }] });
});

test('tanpa Eraya HR: endpoint dan kalimat khusus HR hilang, penjelasan lain tetap ada', () => {
	const left = endpointsFor(false);
	expect(left.length).toBeLessThan(ENDPOINTS.length);
	for (const e of left) for (const s of DESC[keyOf(e)]) expect([keyOf(e), withoutHr(s) !== '', withoutHr(s).includes('by_hr')]).toEqual([keyOf(e), true, false]);
});
