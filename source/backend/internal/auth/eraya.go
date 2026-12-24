package auth

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"net/url"
	"sync"
	"time"

	"github.com/coreos/go-oidc/v3/oidc"
	"github.com/google/uuid"
	"golang.org/x/oauth2"

	"siak/internal/config"
)

const stateCookie = "siak_oidc"

// Eraya is the OIDC relying party (Authorization Code + PKCE S256, id_token RS256 verified via JWKS).
type Eraya struct {
	cfg config.Config
	mu  sync.Mutex
	p   *oidc.Provider // discovered lazily so the API can start while SSO is down
}

func NewEraya(cfg config.Config) *Eraya {
	if cfg.SSOIssuer == "" || cfg.SSOClientID == "" {
		return nil
	}
	return &Eraya{cfg: cfg}
}

func (e *Eraya) provider(ctx context.Context) (*oidc.Provider, error) {
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.p == nil {
		p, err := oidc.NewProvider(ctx, e.cfg.SSOIssuer)
		if err != nil {
			return nil, err
		}
		e.p = p
	}
	return e.p, nil
}

func (e *Eraya) oauth(p *oidc.Provider) *oauth2.Config {
	ep := p.Endpoint()
	ep.AuthStyle = oauth2.AuthStyleInParams
	return &oauth2.Config{ClientID: e.cfg.SSOClientID, ClientSecret: e.cfg.SSOClientSecret, Endpoint: ep,
		RedirectURL: e.cfg.SSORedirectURI, Scopes: []string{oidc.ScopeOpenID, "profile", "email"}}
}

// flow state lives in one encrypted, short-lived cookie (no server storage).
type flow struct {
	State, Nonce, Verifier string
	Link                   string // account id when linking from the profile page
	Exp                    int64
}

func (e *Eraya) start(w http.ResponseWriter, r *http.Request, h *Handler) {
	p, err := e.provider(r.Context())
	if err != nil {
		slog.Error("sso discovery", "err", err)
		http.Redirect(w, r, e.cfg.WebBaseURL+"/login?error=sso_unavailable", http.StatusFound)
		return
	}
	var link string
	if tok := r.URL.Query().Get("link"); tok != "" {
		acct, err := h.svc.parseLinkToken(tok)
		if err != nil {
			http.Redirect(w, r, e.cfg.WebBaseURL+"/account/profile?error=invalid_token", http.StatusFound)
			return
		}
		link = acct.String()
	}
	f := flow{Link: link, State: randToken(), Nonce: randToken(), Verifier: oauth2.GenerateVerifier(), Exp: time.Now().Add(10 * time.Minute).Unix()}
	raw, _ := json.Marshal(f)
	sealed, _ := seal(e.cfg.SecretKey, raw)
	http.SetCookie(w, &http.Cookie{Name: stateCookie, Value: b64(sealed), Path: "/auth/eraya", MaxAge: 600,
		HttpOnly: true, SameSite: http.SameSiteLaxMode, Secure: isHTTPS(e.cfg.WebBaseURL)})
	opts := []oauth2.AuthCodeOption{oauth2.S256ChallengeOption(f.Verifier), oidc.Nonce(f.Nonce)}
	// Masuk dengan Google tetap lewat SSO Eraya: halaman loginnya langsung menawarkan tombol Google.
	if r.URL.Query().Get("metode") == "google" {
		opts = append(opts, oauth2.SetAuthURLParam("metode", "google"))
	}
	http.Redirect(w, r, e.oauth(p).AuthCodeURL(f.State, opts...), http.StatusFound)
}

func (e *Eraya) callback(w http.ResponseWriter, r *http.Request, h *Handler) {
	bad := func(code string) {
		http.Redirect(w, r, e.cfg.WebBaseURL+"/login?error="+url.QueryEscape(code), http.StatusFound)
	}
	http.SetCookie(w, &http.Cookie{Name: stateCookie, Value: "", Path: "/auth/eraya", MaxAge: -1})
	c, err := r.Cookie(stateCookie)
	var f flow
	if err != nil {
		bad("sso_state")
		return
	}
	sealed, err := unb64(c.Value)
	if err == nil {
		var raw []byte
		if raw, err = open(e.cfg.SecretKey, sealed); err == nil {
			err = json.Unmarshal(raw, &f)
		}
	}
	q := r.URL.Query()
	if err != nil || f.Exp < time.Now().Unix() || q.Get("state") != f.State {
		bad("sso_state")
		return
	}
	if q.Get("error") != "" || q.Get("code") == "" {
		bad("sso_denied")
		return
	}
	p, err := e.provider(r.Context())
	if err != nil {
		bad("sso_unavailable")
		return
	}
	tok, err := e.oauth(p).Exchange(r.Context(), q.Get("code"), oauth2.VerifierOption(f.Verifier))
	if err != nil {
		slog.Warn("sso exchange", "err", err)
		bad("sso_failed")
		return
	}
	raw, _ := tok.Extra("id_token").(string)
	idt, err := p.Verifier(&oidc.Config{ClientID: e.cfg.SSOClientID}).Verify(r.Context(), raw)
	if err != nil || idt.Nonce != f.Nonce {
		slog.Warn("sso id_token", "err", err)
		bad("sso_failed")
		return
	}
	var cl struct {
		Email         string `json:"email"`
		EmailVerified bool   `json:"email_verified"`
		Name          string `json:"name"`
		SID           string `json:"sid"`
		HRCompany     string `json:"hr_company"` // perusahaan yang sedang aktif di Eraya HR
	}
	if err := idt.Claims(&cl); err != nil {
		bad("sso_failed")
		return
	}
	if f.Link != "" {
		acct, _ := uuid.Parse(f.Link)
		to := "/account/profile?linked=1"
		if err := h.svc.LinkEraya(r.Context(), acct, idt.Issuer, idt.Subject); err != nil {
			to = "/account/profile?error=" + url.QueryEscape(err.Error())
			if !errors.Is(err, ErrIdentityTaken) {
				slog.Error("sso link", "err", err)
				to = "/account/profile?error=server_error"
			}
		}
		http.Redirect(w, r, e.cfg.WebBaseURL+to, http.StatusFound)
		return
	}
	t, err := h.svc.LoginSSO(r.Context(), idt.Issuer, idt.Subject, cl.SID, cl.Email, cl.Name, cl.EmailVerified)
	if err != nil {
		if err == ErrNotVerified {
			bad("sso_email_unverified")
		} else if err == ErrPlatform {
			bad(err.Error())
		} else if err == ErrIdentityTaken {
			bad("sso_email_linked")
		} else {
			slog.Error("sso login", "err", err)
			bad("sso_failed")
		}
		return
	}
	if err := h.svc.openHRCompany(r.Context(), t.Refresh, cl.HRCompany); err != nil {
		slog.Error("sso company", "err", err) // tetap masuk, di perusahaan bawaan
	}
	h.setSession(w, t)
	http.Redirect(w, r, e.cfg.WebBaseURL+"/", http.StatusFound)
}

func (e *Eraya) logoutURL() string {
	return e.cfg.SSOIssuer + "/oauth/logout?post_logout_redirect_uri=" + url.QueryEscape(e.cfg.WebBaseURL+"/login")
}
