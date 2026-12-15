-- +goose Up
-- W37b: kunci API & webhook kini ber-RLS. Pencarian sebelum perusahaan diketahui (kunci API) dan worker lintas
-- perusahaan lewat fungsi SECURITY DEFINER sempit (dimiliki pemilik tabel, jadi melewati RLS hanya untuk operasi ini).
ALTER TABLE api_keys ENABLE ROW LEVEL SECURITY;
ALTER TABLE webhook_endpoints ENABLE ROW LEVEL SECURITY;
ALTER TABLE webhook_deliveries ENABLE ROW LEVEL SECURITY;
CREATE POLICY tenant ON api_keys USING (company_id = NULLIF(current_setting('app.company_id', true), '')::uuid)
  WITH CHECK (company_id = NULLIF(current_setting('app.company_id', true), '')::uuid);
CREATE POLICY tenant ON webhook_endpoints USING (company_id = NULLIF(current_setting('app.company_id', true), '')::uuid)
  WITH CHECK (company_id = NULLIF(current_setting('app.company_id', true), '')::uuid);
CREATE POLICY tenant ON webhook_deliveries USING (company_id = NULLIF(current_setting('app.company_id', true), '')::uuid)
  WITH CHECK (company_id = NULLIF(current_setting('app.company_id', true), '')::uuid);

-- +goose StatementBegin
CREATE FUNCTION api_key_lookup(p_key_id text) RETURNS TABLE (id uuid, company_id uuid, created_by uuid, secret_sealed bytea, scopes text[], allowed_ips text[], rate_per_min int)
LANGUAGE sql STABLE SECURITY DEFINER SET search_path = public AS $$
  SELECT k.id, k.company_id, k.created_by, k.secret_sealed, k.scopes, k.allowed_ips, k.rate_per_min
  FROM api_keys k WHERE k.key_id = p_key_id AND k.revoked_at IS NULL AND k.created_by IS NOT NULL
$$;

CREATE FUNCTION api_key_touch(p_id uuid) RETURNS void
LANGUAGE sql SECURITY DEFINER SET search_path = public AS $$
  UPDATE api_keys SET last_used_at = now() WHERE id = p_id AND (last_used_at IS NULL OR last_used_at < now() - interval '1 minute')
$$;

-- Klaim baris jatuh tempo (sewa 2 menit supaya instance lain tidak ikut mengirim).
CREATE FUNCTION webhook_claim_due(p_limit int) RETURNS TABLE (id uuid, event text, payload text, attempts int, url text, secret_sealed bytea, active boolean)
LANGUAGE sql SECURITY DEFINER SET search_path = public AS $$
  WITH due AS (
    SELECT d.id FROM webhook_deliveries d WHERE d.status = 'pending' AND d.next_attempt_at <= now()
    ORDER BY d.next_attempt_at LIMIT p_limit FOR UPDATE SKIP LOCKED)
  UPDATE webhook_deliveries d SET next_attempt_at = now() + interval '2 minutes' FROM due, webhook_endpoints e
  WHERE d.id = due.id AND e.id = d.endpoint_id
  RETURNING d.id, d.event, d.payload::text, d.attempts, e.url, e.secret_sealed, e.active
$$;

CREATE FUNCTION webhook_finish(p_id uuid, p_status text, p_http int, p_error text, p_wait_seconds int) RETURNS void
LANGUAGE sql SECURITY DEFINER SET search_path = public AS $$
  UPDATE webhook_deliveries SET status = p_status, attempts = attempts + 1, last_status = NULLIF(p_http, 0), last_error = p_error,
    next_attempt_at = now() + make_interval(secs => p_wait_seconds) WHERE id = p_id
$$;
-- +goose StatementEnd

-- +goose Down
DROP FUNCTION webhook_finish(uuid, text, int, text, int), webhook_claim_due(int), api_key_touch(uuid), api_key_lookup(text);
DROP POLICY tenant ON webhook_deliveries; DROP POLICY tenant ON webhook_endpoints; DROP POLICY tenant ON api_keys;
ALTER TABLE webhook_deliveries DISABLE ROW LEVEL SECURITY; ALTER TABLE webhook_endpoints DISABLE ROW LEVEL SECURITY; ALTER TABLE api_keys DISABLE ROW LEVEL SECURITY;
