package auth

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"image/png"
	"log/slog"
	"net"
	"net/http"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/pquerna/otp"
	"github.com/redis/go-redis/v9"
)

const refreshCookie = "siak_rt"

type ctxKey struct{}

// FromContext returns the identity set by RequireAuth. Account and company always come from the token, never the body.
func FromContext(ctx context.Context) Claims { c, _ := ctx.Value(ctxKey{}).(Claims); return c }

// WithClaims dipakai middleware kunci API agar handler yang sama melayani pengguna dan kunci API.
func WithClaims(ctx context.Context, cl Claims) context.Context { return context.WithValue(ctx, ctxKey{}, cl) }

func AccountID(ctx context.Context) uuid.UUID { return FromContext(ctx).Account }

type Handler struct {
	svc   *Service
	rdb   *redis.Client
	eraya *Eraya // nil = disabled
}

func NewHandler(svc *Service, rdb *redis.Client, eraya *Eraya) *Handler {
	return &Handler{svc: svc, rdb: rdb, eraya: eraya}
}

type ssoConfig struct {
	Eraya    bool   `json:"eraya"`
	Provider string `json:"provider,omitempty"` // "hr" = server SSO-nya Eraya HR
	Portal   string `json:"portal_url,omitempty"` // pemilih aplikasi di Eraya HR
}

func (h *Handler) Routes(r chi.Router) {
	r.Route("/api/auth", func(r chi.Router) {
		r.Get("/config", func(w http.ResponseWriter, _ *http.Request) {
			writeJSON(w, 200, ssoConfig{Eraya: h.eraya != nil, Provider: h.svc.cfg.SSOProvider, Portal: h.svc.portalURL()})
		})
		r.Post("/register", h.register)
		r.Post("/verify-email", h.verifyEmail)
		r.Post("/login", h.login)
		r.Post("/refresh", h.refresh)
		r.Post("/logout", h.logout)
		r.Post("/forgot-password", h.forgot)
		r.Post("/reset-password", h.reset)
	})
	r.Route("/api/me", func(r chi.Router) {
		r.Use(h.RequireAuth)
		r.Get("/", h.me)
		r.Patch("/", h.updateName)
		r.Put("/avatar", h.setAvatar)
		r.Delete("/avatar", h.removeAvatar)
		r.Post("/password", h.changePassword)
		r.Delete("/password", h.removePassword)
		r.Get("/permissions", h.permissions)
		r.Post("/eraya/link", h.erayaLink)
		r.Delete("/eraya", h.erayaUnlink)
		r.Post("/mfa/setup", h.mfaSetup)
		r.Post("/mfa/enable", h.mfaEnable)
		r.Post("/mfa/disable", h.mfaDisable)
		r.Put("/pin", h.setPIN)
		r.Post("/pin/verify", h.verifyPIN)
		r.Put("/idle", h.setIdle)
	})
	if h.eraya != nil {
		r.Get("/auth/eraya/start", func(w http.ResponseWriter, req *http.Request) { h.eraya.start(w, req, h) })
		r.Get("/auth/eraya/callback", func(w http.ResponseWriter, req *http.Request) { h.eraya.callback(w, req, h) })
	}
}

func (h *Handler) RequireAuth(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		tok, ok := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
		cl, err := h.svc.ParseAccess(tok)
		if !ok || err != nil {
			fail(w, http.StatusUnauthorized, "unauthorized")
			return
		}
		// Dicek di setiap permintaan agar logout dan pencabutan langsung berlaku, tidak menunggu token akses habis.
		if live, err := h.svc.SessionLive(r.Context(), cl); err != nil {
			h.mapErr(w, err) // bukan 401: gangguan database tidak boleh mengeluarkan pengguna
			return
		} else if !live {
			fail(w, http.StatusUnauthorized, "unauthorized")
			return
		}
		next.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), ctxKey{}, cl)))
	})
}

func writeJSON(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(v)
}

func fail(w http.ResponseWriter, code int, msg string) {
	writeJSON(w, code, map[string]string{"error": msg})
}

func decode(w http.ResponseWriter, r *http.Request, v any) bool {
	r.Body = http.MaxBytesReader(w, r.Body, 1<<20)
	if err := json.NewDecoder(r.Body).Decode(v); err != nil {
		fail(w, http.StatusBadRequest, "invalid_input")
		return false
	}
	return true
}

// limit allows n hits per window per key. Fails open if Redis is down (logged).
// shortcut: fail-open keeps login available when Redis is down; switch to fail-closed in production if preferred.
func (h *Handler) limit(w http.ResponseWriter, r *http.Request, scope, key string, n int64, window time.Duration) bool {
	host, _, _ := net.SplitHostPort(r.RemoteAddr)
	k := "rl:" + scope + ":" + host + ":" + strings.ToLower(key)
	c, err := h.rdb.Incr(r.Context(), k).Result()
	if err != nil {
		slog.Warn("rate limit unavailable", "err", err)
		return true
	}
	if c == 1 {
		h.rdb.Expire(r.Context(), k, window)
	}
	if c > n {
		fail(w, http.StatusTooManyRequests, "rate_limited")
		return false
	}
	return true
}

func (h *Handler) setSession(w http.ResponseWriter, t Tokens) {
	http.SetCookie(w, &http.Cookie{Name: refreshCookie, Value: t.Refresh, Path: "/api/auth", MaxAge: int(refreshTTL.Seconds()),
		HttpOnly: true, SameSite: http.SameSiteLaxMode, Secure: strings.HasPrefix(h.svc.cfg.WebBaseURL, "https://")})
}

func (h *Handler) clearSession(w http.ResponseWriter) {
	http.SetCookie(w, &http.Cookie{Name: refreshCookie, Value: "", Path: "/api/auth", MaxAge: -1, HttpOnly: true, SameSite: http.SameSiteLaxMode})
}

func (h *Handler) mapErr(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, ErrInvalidInput):
		fail(w, http.StatusBadRequest, "invalid_input")
	case errors.Is(err, ErrCredentials), errors.Is(err, ErrMFAInvalid):
		fail(w, http.StatusUnauthorized, err.Error())
	case errors.Is(err, ErrNotVerified):
		fail(w, http.StatusForbidden, "email_not_verified")
	case errors.Is(err, ErrPlatform), errors.Is(err, ErrHRManaged):
		fail(w, http.StatusForbidden, err.Error())
	case errors.Is(err, ErrNeedSecondLogin), errors.Is(err, ErrIdentityTaken):
		fail(w, http.StatusConflict, err.Error())
	case errors.Is(err, ErrPINInvalid):
		fail(w, http.StatusBadRequest, err.Error())
	case errors.Is(err, ErrPINNotSet):
		fail(w, http.StatusConflict, err.Error())
	case errors.Is(err, ErrInvalidToken):
		fail(w, http.StatusBadRequest, "invalid_token")
	default:
		slog.Error("auth", "err", err)
		fail(w, http.StatusInternalServerError, "server_error")
	}
}

func (h *Handler) register(w http.ResponseWriter, r *http.Request) {
	var in struct{ Email, Name, Password string }
	if !decode(w, r, &in) || !h.limit(w, r, "register", "", 10, time.Hour) {
		return
	}
	if err := h.svc.Register(r.Context(), in.Email, in.Name, in.Password); err != nil {
		h.mapErr(w, err)
		return
	}
	w.WriteHeader(http.StatusAccepted)
}

func (h *Handler) verifyEmail(w http.ResponseWriter, r *http.Request) {
	var in struct{ Token string }
	if !decode(w, r, &in) {
		return
	}
	if err := h.svc.VerifyEmail(r.Context(), in.Token); err != nil {
		h.mapErr(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *Handler) login(w http.ResponseWriter, r *http.Request) {
	var in struct{ Email, Password, Code string }
	if !decode(w, r, &in) || !h.limit(w, r, "login", in.Email, 10, 15*time.Minute) {
		return
	}
	t, err := h.svc.Login(r.Context(), in.Email, in.Password, in.Code)
	if errors.Is(err, ErrMFARequired) {
		writeJSON(w, http.StatusOK, map[string]bool{"mfa_required": true})
		return
	} else if err != nil {
		h.mapErr(w, err)
		return
	}
	h.setSession(w, t)
	writeJSON(w, http.StatusOK, map[string]string{"access_token": t.Access})
}

func (h *Handler) refresh(w http.ResponseWriter, r *http.Request) {
	c, err := r.Cookie(refreshCookie)
	if err != nil {
		fail(w, http.StatusUnauthorized, "unauthorized")
		return
	}
	t, err := h.svc.Refresh(r.Context(), c.Value)
	if err != nil && !errors.Is(err, ErrInvalidToken) && !errors.Is(err, ErrPlatform) {
		h.mapErr(w, err) // gangguan sesaat (mis. database) tidak boleh menghapus sesi yang masih sah
		return
	}
	if err != nil {
		h.clearSession(w)
		fail(w, http.StatusUnauthorized, "unauthorized")
		return
	}
	if t.Refresh != "" {
		h.setSession(w, t)
	}
	writeJSON(w, http.StatusOK, map[string]string{"access_token": t.Access})
}

// logout returns redirect = the SSO end-session URL when the session came from Eraya.
func (h *Handler) logout(w http.ResponseWriter, r *http.Request) {
	out := map[string]string{}
	if c, err := r.Cookie(refreshCookie); err == nil {
		if h.svc.Logout(r.Context(), c.Value) == "eraya" && h.eraya != nil {
			out["redirect"] = h.eraya.logoutURL()
		}
	}
	h.clearSession(w)
	writeJSON(w, http.StatusOK, out)
}

func (h *Handler) forgot(w http.ResponseWriter, r *http.Request) {
	var in struct{ Email string }
	if !decode(w, r, &in) || !h.limit(w, r, "forgot", in.Email, 5, time.Hour) {
		return
	}
	_ = h.svc.ForgotPassword(r.Context(), in.Email)
	w.WriteHeader(http.StatusAccepted)
}

func (h *Handler) reset(w http.ResponseWriter, r *http.Request) {
	var in struct{ Token, Password string }
	if !decode(w, r, &in) {
		return
	}
	if err := h.svc.ResetPassword(r.Context(), in.Token, in.Password); err != nil {
		h.mapErr(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *Handler) me(w http.ResponseWriter, r *http.Request) {
	a, err := h.svc.Me(r.Context(), AccountID(r.Context()))
	if err != nil {
		fail(w, http.StatusUnauthorized, "unauthorized")
		return
	}
	writeJSON(w, http.StatusOK, a)
}

func (h *Handler) updateName(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Name string `json:"name"`
	}
	if !decode(w, r, &in) {
		return
	}
	if err := h.svc.UpdateName(r.Context(), AccountID(r.Context()), in.Name); err != nil {
		h.mapErr(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *Handler) setAvatar(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Image []byte `json:"image"`
	}
	if !decode(w, r, &in) {
		return
	}
	if err := h.svc.SetAvatar(r.Context(), AccountID(r.Context()), in.Image); err != nil {
		h.mapErr(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *Handler) removeAvatar(w http.ResponseWriter, r *http.Request) {
	if err := h.svc.RemoveAvatar(r.Context(), AccountID(r.Context())); err != nil {
		h.mapErr(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *Handler) changePassword(w http.ResponseWriter, r *http.Request) {
	var in struct{ Old, New string }
	if !decode(w, r, &in) {
		return
	}
	if err := h.svc.ChangePassword(r.Context(), AccountID(r.Context()), in.Old, in.New); err != nil {
		h.mapErr(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *Handler) mfaSetup(w http.ResponseWriter, r *http.Request) {
	secret, url, err := h.svc.MFASetup(r.Context(), AccountID(r.Context()))
	if err != nil {
		h.mapErr(w, err)
		return
	}
	qr, err := qrDataURI(url)
	if err != nil {
		h.mapErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"secret": secret, "otpauth_url": url, "qr": qr})
}

// qrDataURI renders the otpauth URL server-side so the secret never goes to a third-party QR service.
func qrDataURI(url string) (string, error) {
	k, err := otp.NewKeyFromURL(url)
	if err != nil {
		return "", err
	}
	img, err := k.Image(264, 264)
	if err != nil {
		return "", err
	}
	var b bytes.Buffer
	if err := png.Encode(&b, img); err != nil {
		return "", err
	}
	return "data:image/png;base64," + base64.StdEncoding.EncodeToString(b.Bytes()), nil
}

func (h *Handler) mfaEnable(w http.ResponseWriter, r *http.Request) {
	var in struct{ Code string }
	if !decode(w, r, &in) || !h.limit(w, r, "mfa", AccountID(r.Context()).String(), 10, 15*time.Minute) {
		return
	}
	codes, err := h.svc.MFAEnable(r.Context(), AccountID(r.Context()), in.Code)
	if err != nil {
		h.mapErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string][]string{"recovery_codes": codes})
}

func (h *Handler) mfaDisable(w http.ResponseWriter, r *http.Request) {
	var in struct{ Password, Code string }
	if !decode(w, r, &in) || !h.limit(w, r, "mfa", AccountID(r.Context()).String(), 10, 15*time.Minute) {
		return
	}
	if err := h.svc.MFADisable(r.Context(), AccountID(r.Context()), in.Password, in.Code); err != nil {
		h.mapErr(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *Handler) permissions(w http.ResponseWriter, r *http.Request) {
	role, perms, err := h.svc.Permissions(r.Context(), FromContext(r.Context()))
	if err != nil {
		h.mapErr(w, err)
		return
	}
	level, _, _ := OperatorAccess(r.Context(), h.svc.pool, FromContext(r.Context()).Account) // penanda untuk UI saja; endpoint operator memeriksa sendiri
	writeJSON(w, http.StatusOK, map[string]any{"role": role, "permissions": perms, "operator": level == "super" || level == "platform", "operator_level": level})
}

func (h *Handler) erayaLink(w http.ResponseWriter, r *http.Request) {
	if h.eraya == nil {
		fail(w, http.StatusNotFound, "not_found")
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"url": "/auth/eraya/start?link=" + h.svc.LinkToken(AccountID(r.Context()))})
}

func (h *Handler) erayaUnlink(w http.ResponseWriter, r *http.Request) {
	if err := h.svc.UnlinkEraya(r.Context(), AccountID(r.Context())); err != nil {
		h.mapErr(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *Handler) removePassword(w http.ResponseWriter, r *http.Request) {
	var in struct{ Password string }
	if !decode(w, r, &in) || !h.limit(w, r, "rmpw", AccountID(r.Context()).String(), 10, 15*time.Minute) {
		return
	}
	if err := h.svc.RemovePassword(r.Context(), AccountID(r.Context()), in.Password); err != nil {
		h.mapErr(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *Handler) setPIN(w http.ResponseWriter, r *http.Request) {
	var in struct{ Old, New string }
	if !decode(w, r, &in) || !h.limit(w, r, "pin", AccountID(r.Context()).String(), 10, 15*time.Minute) {
		return
	}
	if err := h.svc.SetPIN(r.Context(), AccountID(r.Context()), in.Old, in.New); err != nil {
		h.mapErr(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// verifyPIN: batas percobaan dihitung per akun, jadi PIN 6 digit tidak bisa ditebak beruntun.
func (h *Handler) verifyPIN(w http.ResponseWriter, r *http.Request) {
	var in struct{ PIN string }
	if !decode(w, r, &in) || !h.limit(w, r, "pin", AccountID(r.Context()).String(), 10, 15*time.Minute) {
		return
	}
	if err := h.svc.VerifyPIN(r.Context(), AccountID(r.Context()), in.PIN); err != nil {
		h.mapErr(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *Handler) setIdle(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Action  string `json:"action"`
		Minutes int    `json:"minutes"`
	}
	if !decode(w, r, &in) {
		return
	}
	if err := h.svc.SetIdle(r.Context(), AccountID(r.Context()), in.Action, in.Minutes); err != nil {
		h.mapErr(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
