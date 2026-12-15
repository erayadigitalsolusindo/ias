// Contoh kode portal developer (pengaturan API). Skema tanda tangan: lihat backend/internal/integration/hmac.go & webhook.go.
export const LANGS = ['cURL', 'Node.js', 'Python', 'PHP', 'Go'] as const;
export type Lang = (typeof LANGS)[number];

// Contoh badan webhook: draf jurnal kiriman API yang dihapus.
export const HOOK_SAMPLE = JSON.stringify({
	event: 'journal.deleted', company_id: '<uuid>', entity: 'journal', entity_id: '<uuid>',
	detail: { id: '<uuid>', source: 'erp', ref: 'INV-1' }, at: '2026-01-31T08:15:00Z'
}, null, 2);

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

// Contoh untuk endpoint selain /api/v1: token login (bearer) atau tanpa login.
export function plainSample(lang: Lang, base: string, bearer: boolean, method: string, uri: string, body = ''): string {
	const sq = (s: string) => s.replace(/\\/g, '\\\\').replace(/'/g, "\\'");
	switch (lang) {
		case 'cURL':
			return `curl -sS -X ${method} "${base}${uri}"${bearer ? ` \\\n  -H "Authorization: Bearer $ACCESS_TOKEN"` : ''}${body ? ` \\\n  -H "Content-Type: application/json" \\\n  -d '${q(body)}'` : ''}`;
		case 'Node.js':
			return `const res = await fetch('${base}${uri}', {
  method: '${method}',
  headers: { ${[bearer && 'Authorization: `Bearer ${process.env.ACCESS_TOKEN}`', body && "'Content-Type': 'application/json'"].filter(Boolean).join(', ')} },${body ? `\n  body: JSON.stringify(${body}),` : ''}
});
console.log(res.status, await res.text());`;
		case 'Python':
			return `import os, requests

r = requests.request("${method}", "${base}${uri}",
    headers={${[bearer && '"Authorization": f"Bearer {os.environ[\'ACCESS_TOKEN\']}"', body && '"Content-Type": "application/json"'].filter(Boolean).join(', ')}},${body ? `\n    data='${sq(body)}'.encode(),` : ''}
)
print(r.status_code, r.text)`;
		case 'PHP':
			return `<?php
$ch = curl_init('${base}${uri}');
curl_setopt_array($ch, [
  CURLOPT_CUSTOMREQUEST => '${method}', CURLOPT_RETURNTRANSFER => true,
  CURLOPT_HTTPHEADER => [${[bearer && "'Authorization: Bearer ' . getenv('ACCESS_TOKEN')", body && "'Content-Type: application/json'"].filter(Boolean).join(', ')}],${body ? `\n  CURLOPT_POSTFIELDS => '${sq(body)}',` : ''}
]);
echo curl_exec($ch);`;
		case 'Go':
			return `package main

import (
	"fmt"
	"io"
	"net/http"
${bearer ? '\t"os"\n' : ''}	"strings"
)

func main() {
	req, _ := http.NewRequest("${method}", "${base}${uri}", strings.NewReader(\`${body}\`))
${bearer ? '\treq.Header.Set("Authorization", "Bearer "+os.Getenv("ACCESS_TOKEN"))\n' : ''}${body ? '\treq.Header.Set("Content-Type", "application/json")\n' : ''}	res, err := http.DefaultClient.Do(req)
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
