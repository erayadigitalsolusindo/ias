// Contoh kode portal developer (pengaturan API). Skema tanda tangan: lihat backend/internal/integration/hmac.go & webhook.go.
export const LANGS = ['cURL', 'Node.js', 'Python', 'PHP', 'Go'] as const;
export type Lang = (typeof LANGS)[number];

export type Endpoint = { method: 'GET' | 'POST'; path: string; scope: string; desc: string; body?: string };
export const ENDPOINTS: Endpoint[] = [
	{ method: 'GET', path: '/api/v1/accounts', scope: 'master:read', desc: 'api.ep.accounts' },
	{ method: 'GET', path: '/api/v1/items', scope: 'master:read', desc: 'api.ep.items' },
	{ method: 'GET', path: '/api/v1/partners', scope: 'sales:read', desc: 'api.ep.partners' },
	{ method: 'POST', path: '/api/v1/partners', scope: 'sales:write', desc: 'api.ep.partnerNew', body: '{"kind":"customer","name":"PT Contoh","email":"ap@contoh.id"}' },
	{ method: 'GET', path: '/api/v1/invoices', scope: 'sales:read', desc: 'api.ep.invoices' },
	{ method: 'GET', path: '/api/v1/invoices/{id}', scope: 'sales:read', desc: 'api.ep.invoice' },
	{ method: 'POST', path: '/api/v1/invoices', scope: 'sales:write', desc: 'api.ep.invoiceNew', body: '{"customer_id":"<uuid>","date":"2026-01-31","with_tax":true,"lines":[{"description":"Jasa konsultasi","qty":1,"price":"1500000"}]}' },
	{ method: 'GET', path: '/api/v1/receipts', scope: 'sales:read', desc: 'api.ep.receipts' },
	{ method: 'POST', path: '/api/v1/receipts', scope: 'sales:write', desc: 'api.ep.receiptNew', body: '{"kind":"payment","date":"2026-02-03","customer_id":"<uuid>","cash_account_id":"<uuid>","amount":"1665000","allocations":[{"invoice_id":"<uuid>","amount":"1665000"}]}' },
	{ method: 'POST', path: '/api/v1/journals', scope: 'journal:write', desc: 'api.ep.journalNew', body: '{"source":"pos","ref":"INV-001","date":"2026-01-31","memo":"Penjualan harian","lines":[{"account_code":"1-1100","debit":"100000"},{"account_code":"4-1000","credit":"100000"}]}' },
	{ method: 'GET', path: '/api/v1/journals/{source}/{ref}', scope: 'journal:read', desc: 'api.ep.journal' },
	{ method: 'GET', path: '/api/v1/journals', scope: 'journal:read', desc: 'api.ep.journals' },
	{ method: 'GET', path: '/api/v1/quotes', scope: 'sales:read', desc: 'api.ep.quotes' },
	{ method: 'GET', path: '/api/v1/purchase/orders', scope: 'purchase:read', desc: 'api.ep.poOrders' },
	{ method: 'GET', path: '/api/v1/purchase/bills', scope: 'purchase:read', desc: 'api.ep.bills' },
	{ method: 'GET', path: '/api/v1/banking/accounts', scope: 'banking:read', desc: 'api.ep.cashAccounts' },
	{ method: 'GET', path: '/api/v1/reports/trial-balance?from=2026-01-01&to=2026-01-31', scope: 'reports:read', desc: 'api.ep.trialBalance' },
	{ method: 'GET', path: '/api/v1/reports/income?from=2026-01-01&to=2026-01-31', scope: 'reports:read', desc: 'api.ep.income' },
	{ method: 'GET', path: '/api/v1/reports/balance-sheet?as_of=2026-01-31', scope: 'reports:read', desc: 'api.ep.balanceSheet' },
	{ method: 'GET', path: '/api/v1/reports/cash-flow?from=2026-01-01&to=2026-01-31', scope: 'reports:read', desc: 'api.ep.cashFlow' }
];

export const EVENTS = [
	{ key: 'journal.created', desc: 'api.ev.journalCreated' },
	{ key: 'journal.posted', desc: 'api.ev.journalPosted' },
	{ key: 'invoice.created', desc: 'api.ev.invoiceCreated' },
	{ key: 'payment.received', desc: 'api.ev.paymentReceived' },
	{ key: 'period.closed', desc: 'api.ev.periodClosed' },
	{ key: 'ping', desc: 'api.ev.ping' }
];

const q = (s: string) => s.replace(/'/g, `'\\''`);

export function requestSample(lang: Lang, base: string, keyId: string, method: string, uri: string, body = ''): string {
	const hdr = body ? `Content-Type: application/json` : '';
	switch (lang) {
		case 'cURL':
			return `#!/usr/bin/env bash
# Butuh: curl, openssl
KEY_ID="${keyId}"; SECRET="YOUR_SECRET"
METHOD="${method}"; URI="${uri}"; BODY='${q(body)}'

TS=$(date +%s)
BODY_HASH=$(printf '%s' "$BODY" | openssl dgst -sha256 -hex | sed 's/^.* //')
SIG=$(printf '%s\\n%s\\n%s\\n%s' "$TS" "$METHOD" "$URI" "$BODY_HASH" | openssl dgst -sha256 -hmac "$SECRET" -hex | sed 's/^.* //')

curl -sS -X "$METHOD" "${base}$URI" \\
  -H "X-Siak-Key: $KEY_ID" -H "X-Siak-Timestamp: $TS" -H "X-Siak-Signature: $SIG" \\${hdr ? `\n  -H "${hdr}" -d "$BODY" \\` : ''}
  -H "Accept: application/json"`;
		case 'Node.js':
			return `import { createHash, createHmac } from 'node:crypto';

const KEY_ID = '${keyId}', SECRET = process.env.SIAK_SECRET;
const method = '${method}', uri = '${uri}', body = ${body ? `'${q(body).replace(/\\'/g, "\\'")}'` : "''"};

const ts = Math.floor(Date.now() / 1000).toString();
const bodyHash = createHash('sha256').update(body).digest('hex');
const sig = createHmac('sha256', SECRET).update([ts, method, uri, bodyHash].join('\\n')).digest('hex');

const res = await fetch('${base}' + uri, {
  method,
  headers: { 'X-Siak-Key': KEY_ID, 'X-Siak-Timestamp': ts, 'X-Siak-Signature': sig${body ? ", 'Content-Type': 'application/json'" : ''} },${body ? '\n  body,' : ''}
});
console.log(res.status, await res.json());`;
		case 'Python':
			return `import hashlib, hmac, os, time, requests

KEY_ID, SECRET = "${keyId}", os.environ["SIAK_SECRET"].encode()
method, uri, body = "${method}", "${uri}", b'${body.replace(/'/g, "\\'")}'

ts = str(int(time.time()))
body_hash = hashlib.sha256(body).hexdigest()
sig = hmac.new(SECRET, "\\n".join([ts, method, uri, body_hash]).encode(), hashlib.sha256).hexdigest()

r = requests.request(method, "${base}" + uri, data=body or None, headers={
    "X-Siak-Key": KEY_ID, "X-Siak-Timestamp": ts, "X-Siak-Signature": sig${body ? ',\n    "Content-Type": "application/json"' : ''},
})
print(r.status_code, r.json())`;
		case 'PHP':
			return `<?php
$keyId = '${keyId}'; $secret = getenv('SIAK_SECRET');
$method = '${method}'; $uri = '${uri}'; $body = '${body.replace(/'/g, "\\'")}';

$ts = (string) time();
$sig = hash_hmac('sha256', implode("\\n", [$ts, $method, $uri, hash('sha256', $body)]), $secret);

$ch = curl_init('${base}' . $uri);
curl_setopt_array($ch, [
  CURLOPT_CUSTOMREQUEST => $method, CURLOPT_RETURNTRANSFER => true,${body ? '\n  CURLOPT_POSTFIELDS => $body,' : ''}
  CURLOPT_HTTPHEADER => ["X-Siak-Key: $keyId", "X-Siak-Timestamp: $ts", "X-Siak-Signature: $sig"${body ? ', "Content-Type: application/json"' : ''}],
]);
echo curl_exec($ch);`;
		case 'Go':
			return `package main

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"
	"time"
)

func main() {
	keyID, secret := "${keyId}", os.Getenv("SIAK_SECRET")
	method, uri, body := "${method}", "${uri}", \`${body}\`

	ts := fmt.Sprint(time.Now().Unix())
	h := sha256.Sum256([]byte(body))
	m := hmac.New(sha256.New, []byte(secret))
	m.Write([]byte(strings.Join([]string{ts, method, uri, hex.EncodeToString(h[:])}, "\\n")))

	req, _ := http.NewRequest(method, "${base}"+uri, strings.NewReader(body))
	req.Header.Set("X-Siak-Key", keyID)
	req.Header.Set("X-Siak-Timestamp", ts)
	req.Header.Set("X-Siak-Signature", hex.EncodeToString(m.Sum(nil)))${body ? '\n\treq.Header.Set("Content-Type", "application/json")' : ''}
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		panic(err)
	}
	b, _ := io.ReadAll(res.Body)
	fmt.Println(res.StatusCode, string(b))
}`;
	}
}

// Verifikasi webhook masuk: X-Siak-Signature: t=<ts>,v1=hex(HMAC-SHA256(rahasia, ts + "." + body)).
export function verifySample(lang: Lang): string {
	switch (lang) {
		case 'cURL':
			return `# Verifikasi manual (bash): $BODY = badan mentah, $HDR = nilai header X-Siak-Signature
TS=$(echo "$HDR" | sed -E 's/.*t=([0-9]+).*/\\1/'); V1=$(echo "$HDR" | sed -E 's/.*v1=([0-9a-f]+).*/\\1/')
EXP=$(printf '%s.%s' "$TS" "$BODY" | openssl dgst -sha256 -hmac "$WEBHOOK_SECRET" -hex | sed 's/^.* //')
[ "$EXP" = "$V1" ] && echo valid || echo invalid`;
		case 'Node.js':
			return `import { createHmac, timingSafeEqual } from 'node:crypto';

export function verify(rawBody, header, secret, toleranceSec = 300) {
  const p = Object.fromEntries(header.split(',').map((kv) => kv.split('=')));
  if (Math.abs(Date.now() / 1000 - Number(p.t)) > toleranceSec) return false; // cegah replay
  const exp = createHmac('sha256', secret).update(p.t + '.' + rawBody).digest('hex');
  return exp.length === p.v1.length && timingSafeEqual(Buffer.from(exp), Buffer.from(p.v1));
}`;
		case 'Python':
			return `import hashlib, hmac, time

def verify(raw_body: bytes, header: str, secret: str, tolerance=300) -> bool:
    p = dict(kv.split("=", 1) for kv in header.split(","))
    if abs(time.time() - int(p["t"])) > tolerance:  # cegah replay
        return False
    exp = hmac.new(secret.encode(), p["t"].encode() + b"." + raw_body, hashlib.sha256).hexdigest()
    return hmac.compare_digest(exp, p["v1"])`;
		case 'PHP':
			return `<?php
function verify(string $raw, string $header, string $secret, int $tol = 300): bool {
  parse_str(str_replace(',', '&', $header), $p);
  if (abs(time() - (int) $p['t']) > $tol) return false; // cegah replay
  return hash_equals(hash_hmac('sha256', $p['t'] . '.' . $raw, $secret), $p['v1']);
}`;
		case 'Go':
			return `func verify(raw []byte, header, secret string, tol time.Duration) bool {
	p := map[string]string{}
	for _, kv := range strings.Split(header, ",") {
		if k, v, ok := strings.Cut(kv, "="); ok {
			p[k] = v
		}
	}
	ts, _ := strconv.ParseInt(p["t"], 10, 64)
	if d := time.Since(time.Unix(ts, 0)); d > tol || d < -tol { // cegah replay
		return false
	}
	m := hmac.New(sha256.New, []byte(secret))
	m.Write([]byte(p["t"] + "."))
	m.Write(raw)
	return hmac.Equal([]byte(hex.EncodeToString(m.Sum(nil))), []byte(p["v1"]))
}`;
	}
}
