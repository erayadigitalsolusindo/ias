// Package billing: paket langganan, uji coba 30 hari, faktur langganan, dan penyedia pembayaran.
// Paket & langganan adalah tabel tingkat organisasi (tanpa RLS); akses dijaga peran organisasi
// (owner/admin) dan izin settings pada perusahaan aktif. Penyedia pembayaran di balik antarmuka
// Provider; mode "sandbox" tidak pernah menghubungi penyedia nyata.
package billing

import (
	"context"
	"errors"
	"fmt"
	"hash/crc32"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"siak/internal/auth"
	"siak/internal/rbac"
	"siak/internal/db"
	"siak/internal/ledger"
)

var (
	ErrInvalid     = errors.New("invalid_input")
	ErrForbidden   = errors.New("forbidden")
	ErrNotFound    = errors.New("not_found")
	ErrNoCompany   = errors.New("no_company")
	ErrSandboxOnly = errors.New("SANDBOX_ONLY")
)

type Provider interface {
	Name() string
	Sandbox() bool
	Charge(ctx context.Context, in ChargeInput) (Charge, error)
}

type ChargeInput struct {
	InvoiceID uuid.UUID
	Number    string
	Amount    ledger.Money
}

type Charge struct {
	Code      string
	Ref       string
	ExpiresAt time.Time
}

// Sandbox is the only provider available until a real gateway is chosen (P7). It never calls out.
type Sandbox struct{}

func (Sandbox) Name() string  { return "sandbox" }
func (Sandbox) Sandbox() bool { return true }

// Charge returns a fake VA number derived from the invoice number and a QRIS-like string.
func (Sandbox) Charge(_ context.Context, in ChargeInput) (Charge, error) {
	n := crc32.ChecksumIEEE([]byte(in.Number))
	return Charge{
		Code:      fmt.Sprintf("8808%012d", n),
		Ref:       "SBX-" + in.Number,
		ExpiresAt: time.Now().Add(24 * time.Hour),
	}, nil
}

func NewProvider(name string) Provider { return Sandbox{} }

type Service struct {
	pool     *pgxpool.Pool
	provider Provider
}

func New(pool *pgxpool.Pool, p Provider) *Service {
	if p == nil {
		p = Sandbox{}
	}
	return &Service{pool: pool, provider: p}
}

type Plan struct {
	ID           uuid.UUID    `json:"id"`
	Key          string       `json:"key"`
	Name         string       `json:"name"`
	Price        ledger.Money `json:"price"`
	PeriodMonths int          `json:"period_months"`
	MaxCompanies int          `json:"max_companies"`
	MaxUsers     int          `json:"max_users"`
	Features     []string     `json:"features"`
	Active       bool         `json:"active"`
}

type Invoice struct {
	ID               uuid.UUID    `json:"id"`
	Number           string       `json:"number"`
	IssuedAt         string       `json:"issued_at"`
	DueAt            string       `json:"due_at"`
	Amount           ledger.Money `json:"amount"`
	Status           string       `json:"status"`
	PlanName         string       `json:"plan_name"`
	Months           int          `json:"months"`
	PaidAt           *time.Time   `json:"paid_at"`
	Provider         string       `json:"provider"`
	PaymentCode      string       `json:"payment_code"`
	PaymentExpiresAt *time.Time   `json:"payment_expires_at"`
}

type Overview struct {
	Organization  string     `json:"organization"`
	Plan          Plan       `json:"plan"`
	Status        string     `json:"status"` // trial|active|past_due|canceled
	TrialEndsAt   *time.Time `json:"trial_ends_at"`
	TrialDaysLeft int        `json:"trial_days_left"`
	PeriodStart   *string    `json:"period_start"`
	PeriodEnd     *string    `json:"period_end"`
	Companies     int        `json:"companies"`
	Users         int        `json:"users"`
	Plans         []Plan     `json:"plans"`
	Invoices      []Invoice  `json:"invoices"`
	Provider      string     `json:"provider"`
	Sandbox       bool       `json:"sandbox"`
}

func scanPlan(row pgx.Row, extra ...any) (Plan, error) {
	var p Plan
	dest := append([]any{&p.ID, &p.Key, &p.Name, &p.Price, &p.PeriodMonths, &p.MaxCompanies, &p.MaxUsers, &p.Features, &p.Active}, extra...)
	if err := row.Scan(dest...); err != nil {
		return p, err
	}
	if p.Features == nil {
		p.Features = []string{}
	}
	return p, nil
}

func (s *Service) Plans(ctx context.Context) (out []Plan, err error) {
	rows, err := s.pool.Query(ctx, `SELECT id, key, name, (price*100)::bigint, period_months, max_companies, max_users, features, active
		FROM plans WHERE active ORDER BY sort, name`)
	if err != nil {
		return nil, err
	}
	out, err = pgx.CollectRows(rows, func(r pgx.CollectableRow) (Plan, error) { return scanPlan(r) })
	if out == nil {
		out = []Plan{}
	}
	return out, err
}

// allowed checks a settings permission on the active company (RLS transaction).
func (s *Service) allowed(ctx context.Context, cl auth.Claims, action string) error {
	if cl.Company == uuid.Nil {
		return ErrNoCompany
	}
	var ok bool
	err := db.WithCompany(ctx, s.pool, cl.Company, func(tx pgx.Tx) error {
		return tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM company_members m JOIN role_permissions p ON p.role_id = m.role_id
			WHERE m.company_id = $1 AND m.account_id = $2 AND p.module = ANY($3) AND p.action = $4
			AND ($5::text = '' OR $5 = ANY(m.platforms)))`, cl.Company, cl.Account, rbac.CandidatesCtx(ctx, "settings"), action, rbac.PlatformCtx(ctx)).Scan(&ok)
	})
	if err != nil {
		return err
	}
	if !ok {
		return ErrForbidden
	}
	return nil
}

// orgOf returns the organization of the active company and the caller's organization role ("" if none).
func (s *Service) orgOf(ctx context.Context, cl auth.Claims) (uuid.UUID, string, error) {
	if cl.Company == uuid.Nil {
		return uuid.Nil, "", ErrNoCompany
	}
	var org uuid.UUID
	var role string
	err := s.pool.QueryRow(ctx, `SELECT c.organization_id, COALESCE(m.role, '') FROM companies c
		LEFT JOIN memberships m ON m.organization_id = c.organization_id AND m.account_id = $2 WHERE c.id = $1`,
		cl.Company, cl.Account).Scan(&org, &role)
	if errors.Is(err, pgx.ErrNoRows) {
		return uuid.Nil, "", ErrNoCompany
	}
	return org, role, err
}

func (s *Service) requireOrgAdmin(ctx context.Context, cl auth.Claims) (uuid.UUID, error) {
	org, role, err := s.orgOf(ctx, cl)
	if err != nil {
		return uuid.Nil, err
	}
	if role != "owner" && role != "admin" {
		return uuid.Nil, ErrForbidden
	}
	return org, nil
}

// ensureTrial gives an organization without any subscription a 30-day trial on the "trial" plan.
func (s *Service) ensureTrial(ctx context.Context, org uuid.UUID) error {
	_, err := s.pool.Exec(ctx, `INSERT INTO subscriptions (organization_id, plan_id, status, trial_ends_at)
		SELECT $1, id, 'trial', now() + interval '30 days' FROM plans WHERE key = 'trial'
		ON CONFLICT (organization_id) DO NOTHING`, org)
	return err
}

func (s *Service) Overview(ctx context.Context, cl auth.Claims) (o Overview, err error) {
	if err = s.allowed(ctx, cl, "view"); err != nil {
		return o, err
	}
	org, _, err := s.orgOf(ctx, cl)
	if err != nil {
		return o, err
	}
	if err = s.ensureTrial(ctx, org); err != nil {
		return o, err
	}
	var trialEnds *time.Time
	err = s.pool.QueryRow(ctx, `SELECT o.name, p.id, p.key, p.name, (p.price*100)::bigint, p.period_months, p.max_companies, p.max_users, p.features, p.active,
		s.status, s.trial_ends_at, to_char(s.period_start,'YYYY-MM-DD'), to_char(s.period_end,'YYYY-MM-DD')
		FROM subscriptions s JOIN plans p ON p.id = s.plan_id JOIN organizations o ON o.id = s.organization_id
		WHERE s.organization_id = $1`, org).
		Scan(&o.Organization, &o.Plan.ID, &o.Plan.Key, &o.Plan.Name, &o.Plan.Price, &o.Plan.PeriodMonths, &o.Plan.MaxCompanies,
			&o.Plan.MaxUsers, &o.Plan.Features, &o.Plan.Active, &o.Status, &trialEnds, &o.PeriodStart, &o.PeriodEnd)
	if err != nil {
		return o, err
	}
	if o.Plan.Features == nil {
		o.Plan.Features = []string{}
	}
	o.TrialEndsAt = trialEnds
	o.Status = effective(o.Status, trialEnds, o.PeriodEnd)
	if trialEnds != nil {
		if d := int(time.Until(*trialEnds).Hours() / 24); d > 0 {
			o.TrialDaysLeft = d
		}
	}
	err = s.pool.QueryRow(ctx, `SELECT (SELECT count(*) FROM companies WHERE organization_id = $1),
		(SELECT count(*) FROM memberships WHERE organization_id = $1)`, org).Scan(&o.Companies, &o.Users)
	if err != nil {
		return o, err
	}
	if o.Plans, err = s.Plans(ctx); err != nil {
		return o, err
	}
	if o.Invoices, err = s.invoices(ctx, org); err != nil {
		return o, err
	}
	o.Provider = s.provider.Name()
	o.Sandbox = s.provider.Sandbox()
	return o, nil
}

// effective reports past_due once a trial or a paid period has ended (the row is not rewritten).
func effective(status string, trialEnds *time.Time, periodEnd *string) string {
	now := time.Now()
	switch status {
	case "trial":
		if trialEnds != nil && trialEnds.Before(now) {
			return "past_due"
		}
	case "active":
		if periodEnd != nil {
			if end, err := time.Parse("2006-01-02", *periodEnd); err == nil && end.Add(24*time.Hour).Before(now) {
				return "past_due"
			}
		}
	}
	return status
}

func (s *Service) invoices(ctx context.Context, org uuid.UUID) (out []Invoice, err error) {
	rows, err := s.pool.Query(ctx, `SELECT i.id, i.number, to_char(i.issued_at,'YYYY-MM-DD'), to_char(i.due_at,'YYYY-MM-DD'),
		(i.amount*100)::bigint, i.status, COALESCE(p.name,''), i.months, i.paid_at, i.provider, i.payment_code, i.payment_expires_at
		FROM subscription_invoices i LEFT JOIN plans p ON p.id = i.plan_id
		WHERE i.organization_id = $1 ORDER BY i.issued_at DESC, i.number DESC LIMIT 50`, org)
	if err != nil {
		return nil, err
	}
	out, err = pgx.CollectRows(rows, pgx.RowToStructByPos[Invoice])
	if out == nil {
		out = []Invoice{}
	}
	return out, err
}

func (s *Service) invoice(ctx context.Context, org, id uuid.UUID) (inv Invoice, err error) {
	err = s.pool.QueryRow(ctx, `SELECT i.id, i.number, to_char(i.issued_at,'YYYY-MM-DD'), to_char(i.due_at,'YYYY-MM-DD'),
		(i.amount*100)::bigint, i.status, COALESCE(p.name,''), i.months, i.paid_at, i.provider, i.payment_code, i.payment_expires_at
		FROM subscription_invoices i LEFT JOIN plans p ON p.id = i.plan_id WHERE i.organization_id = $1 AND i.id = $2`, org, id).
		Scan(&inv.ID, &inv.Number, &inv.IssuedAt, &inv.DueAt, &inv.Amount, &inv.Status, &inv.PlanName, &inv.Months, &inv.PaidAt,
			&inv.Provider, &inv.PaymentCode, &inv.PaymentExpiresAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return inv, ErrNotFound
	}
	return inv, err
}

type SubscribeInput struct {
	PlanID uuid.UUID `json:"plan_id"`
	Months int       `json:"months"`
}

// Subscribe issues an invoice for a plan; the subscription changes only after the invoice is paid.
func (s *Service) Subscribe(ctx context.Context, cl auth.Claims, in SubscribeInput) (inv Invoice, err error) {
	org, err := s.requireOrgAdmin(ctx, cl)
	if err != nil {
		return inv, err
	}
	if in.Months == 0 {
		in.Months = 1
	}
	if in.PlanID == uuid.Nil || in.Months < 1 || in.Months > 12 {
		return inv, ErrInvalid
	}
	var price ledger.Money
	err = s.pool.QueryRow(ctx, `SELECT (price*100)::bigint FROM plans WHERE id = $1 AND active`, in.PlanID).Scan(&price)
	if errors.Is(err, pgx.ErrNoRows) {
		return inv, ErrInvalid
	}
	if err != nil {
		return inv, err
	}
	amount := price * ledger.Money(in.Months)
	var id uuid.UUID
	err = s.pool.QueryRow(ctx, `INSERT INTO subscription_invoices (organization_id, number, due_at, amount, plan_id, months)
		VALUES ($1, 'INV/' || to_char(current_date,'YYYY') || '/' || lpad(nextval('subscription_invoice_no')::text, 4, '0'),
			current_date + 7, $2::numeric, $3, $4) RETURNING id`,
		org, amount.String(), in.PlanID, in.Months).Scan(&id)
	if err != nil {
		return inv, err
	}
	return s.invoice(ctx, org, id)
}

// Pay creates a payment code at the configured provider (sandbox in dev) and stores it on the invoice.
func (s *Service) Pay(ctx context.Context, cl auth.Claims, id uuid.UUID) (inv Invoice, err error) {
	org, err := s.requireOrgAdmin(ctx, cl)
	if err != nil {
		return inv, err
	}
	inv, err = s.invoice(ctx, org, id)
	if err != nil {
		return inv, err
	}
	if inv.Status != "issued" {
		return inv, ErrInvalid
	}
	ch, err := s.provider.Charge(ctx, ChargeInput{InvoiceID: inv.ID, Number: inv.Number, Amount: inv.Amount})
	if err != nil {
		return inv, err
	}
	if _, err = s.pool.Exec(ctx, `UPDATE subscription_invoices SET provider=$2, provider_ref=$3, payment_code=$4, payment_expires_at=$5
		WHERE id=$1 AND organization_id=$6`, id, s.provider.Name(), ch.Ref, ch.Code, ch.ExpiresAt, org); err != nil {
		return inv, err
	}
	return s.invoice(ctx, org, id)
}

// SimulatePaid marks a sandbox invoice paid and activates the plan. It refuses non-sandbox providers,
// so it can never fake a real payment.
func (s *Service) SimulatePaid(ctx context.Context, cl auth.Claims, id uuid.UUID) (inv Invoice, err error) {
	if !s.provider.Sandbox() {
		return inv, ErrSandboxOnly
	}
	org, err := s.requireOrgAdmin(ctx, cl)
	if err != nil {
		return inv, err
	}
	inv, err = s.invoice(ctx, org, id)
	if err != nil {
		return inv, err
	}
	if inv.Status != "issued" {
		return inv, ErrInvalid
	}
	var planID uuid.UUID
	var months int
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return inv, err
	}
	defer tx.Rollback(ctx) //nolint:errcheck
	if err = tx.QueryRow(ctx, `SELECT plan_id, months FROM subscription_invoices WHERE id = $1 AND organization_id = $2 AND status = 'issued'`,
		id, org).Scan(&planID, &months); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return inv, ErrInvalid
		}
		return inv, err
	}
	if _, err = tx.Exec(ctx, `UPDATE subscription_invoices SET status='paid', paid_at=now() WHERE id=$1`, id); err != nil {
		return inv, err
	}
	if _, err = tx.Exec(ctx, `UPDATE subscriptions SET plan_id=$2, status='active', trial_ends_at=NULL,
		period_start=current_date, period_end=(current_date + make_interval(months => $3))::date, updated_at=now()
		WHERE organization_id=$1`, org, planID, months); err != nil {
		return inv, err
	}
	if err = tx.Commit(ctx); err != nil {
		return inv, err
	}
	return s.invoice(ctx, org, id)
}

// Invoices exposes the organization's invoices (used by the operator? no: tenant view only).
func (s *Service) Invoices(ctx context.Context, cl auth.Claims) ([]Invoice, error) {
	if err := s.allowed(ctx, cl, "view"); err != nil {
		return nil, err
	}
	org, _, err := s.orgOf(ctx, cl)
	if err != nil {
		return nil, err
	}
	return s.invoices(ctx, org)
}
