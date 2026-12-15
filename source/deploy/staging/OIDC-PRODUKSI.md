# Klien OIDC produksi — nilai untuk didaftarkan di SSO produksi

> Pemilik produk (atau admin SSO) yang mendaftarkan klien di SSO produksi. Repo `sso_eraya` hanya dibaca dari sisi SIAK.
> Setelah klien ada, isi `SSO_*` di `source/deploy/staging/.env.staging` dengan nilai yang diberikan admin SSO.

## Nilai yang harus diberikan ke admin SSO

| Isian di SSO produksi | Nilai |
|---|---|
| Nama klien | `SIAK Accounting` |
| Jenis klien | Confidential (punya client secret) |
| Alur | Authorization Code + PKCE tidak dipakai; token endpoint memakai `client_secret_post` |
| Redirect URI (callback) | `https://accounting.erayadigital.co.id/auth/eraya/callback` |
| Post-logout redirect | `https://accounting.erayadigital.co.id/login` |
| Scope | `openid profile email` |
| Domain | `accounting.erayadigital.co.id` |

Catatan:
- Redirect URI harus **persis** sama (skema, host, path, tanpa garis miring di akhir).
- SIAK memakai `client_secret_post`, bukan `client_secret_basic`: endpoint token SSO harus menerima `client_id`/`client_secret` di body.
- Untuk uji staging sebelum domain produksi aktif, minta redirect tambahan `https://<host-staging>/auth/eraya/callback` dan isi `SSO_REDIRECT_URI` dengan nilai yang sama.

## Nilai yang harus diterima kembali dari admin SSO

Isi di `source/deploy/staging/.env.staging`:

```
SSO_ISSUER=https://<host SSO produksi>        # cek: <issuer>/.well-known/openid-configuration harus membuka
SSO_CLIENT_ID=<client_id dari admin SSO>
SSO_CLIENT_SECRET=<client secret dari admin SSO>   # jangan dicetak ke chat/log/commit
SSO_REDIRECT_URI=https://accounting.erayadigital.co.id/auth/eraya/callback
```

Setelah `SSO_ISSUER`/`SSO_CLIENT_ID` terisi, API mengaktifkan tombol "Masuk dengan Eraya" (kosong = login Eraya mati, login email/sandi SIAK tetap jalan).

## Uji setelah klien terdaftar (end-to-end)

1. Nyalakan stack staging; buka `https://accounting.erayadigital.co.id/login`.
2. Pilih "Masuk dengan Eraya", masuk dengan akun Eraya sungguhan.
3. Harapan: kembali ke SIAK dalam keadaan masuk (cookie `siak_rt` Path `/api/auth`, HttpOnly), email Eraya tertaut ke akun SIAK.
4. Keluar: SIAK mengarahkan ke `<issuer>/oauth/logout?post_logout_redirect_uri=.../login`, lalu sesi Eraya berakhir.

## Belum bisa dilakukan sekarang

- Klien produksi belum didaftarkan, jadi login Eraya di staging **belum diuji end-to-end**. Login email/sandi SIAK tidak terpengaruh.
