// Package auth implements registration, sessions, password reset and email verification.
package auth

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"hawkeye/internal/attribution"
	"hawkeye/internal/audit"
	"hawkeye/internal/email"
	"hawkeye/internal/twofactor"
	"hawkeye/internal/validation"
)

var (
	ErrWrongPassword      = errors.New("current password is incorrect")
	ErrInvalidCredentials = errors.New("invalid email or password")
	ErrEmailTaken         = errors.New("email already registered")
	ErrInvalidToken       = errors.New("invalid or expired token")
	ErrUnauthenticated    = errors.New("not authenticated")
	// ErrChallengeInvalid: the step between password and code expired, was used up by wrong codes, or never existed. Sign in again.
	ErrChallengeInvalid = errors.New("sign-in timed out")
	// ErrNoPassword: the account signs in with Google or GitHub only, so a password can't confirm it's them; ConfirmIdentity is used instead.
	ErrNoPassword = errors.New("this account has no password")
)

// SecondFactorRequired is returned by Login for an account with two-factor sign-in: the password was right, and Challenge must be sent back with a
// code to CompleteSignIn. No session exists yet.
type SecondFactorRequired struct{ Challenge string }

func (e *SecondFactorRequired) Error() string { return "two-factor code required" }

const (
	challengeTTL         = 10 * time.Minute
	maxChallengeAttempts = 5
)

type User struct {
	ID              uuid.UUID  `json:"id"`
	Email           string     `json:"email"`
	EmailVerifiedAt *time.Time `json:"email_verified_at"`
	CreatedAt       time.Time  `json:"created_at"`
}

func (u User) EmailVerified() bool { return u.EmailVerifiedAt != nil }

type Config struct {
	SessionTTL     time.Duration
	ResetTokenTTL  time.Duration
	VerifyTokenTTL time.Duration
	AppBaseURL     string
	Hasher         Hasher
	TwoFactor      *twofactor.Service // checks codes for accounts that use two-factor sign-in
	Audit          *audit.Recorder    // the security log (sign-ins, password changes...); nil records nothing
	// AlertsActivated runs when verifying an address turns on alert destinations (their ids), in the same transaction:
	// notifications.AnnounceOpenOutages, which this package can't import. nil does nothing.
	AlertsActivated func(ctx context.Context, tx pgx.Tx, settingIDs []uuid.UUID) error
	lastSeenRefresh time.Duration
}

func (c Config) withDefaults() Config {
	if c.SessionTTL == 0 {
		c.SessionTTL = 14 * 24 * time.Hour
	}
	if c.ResetTokenTTL == 0 {
		c.ResetTokenTTL = time.Hour
	}
	if c.VerifyTokenTTL == 0 {
		c.VerifyTokenTTL = 48 * time.Hour
	}
	if c.Hasher == (Hasher{}) {
		c.Hasher = DefaultHasher()
	}
	c.lastSeenRefresh = time.Minute
	return c
}

type Service struct {
	pool      *pgxpool.Pool
	mail      email.Sender
	log       *slog.Logger
	cfg       Config
	dummyHash string // verified when the account is unknown, to equalize login timing
}

func NewService(pool *pgxpool.Pool, mail email.Sender, log *slog.Logger, cfg Config) (*Service, error) {
	cfg = cfg.withDefaults()
	dummy, err := cfg.Hasher.Hash("dummy-password-for-timing")
	if err != nil {
		return nil, err
	}
	return &Service{pool: pool, mail: mail, log: log, cfg: cfg, dummyHash: dummy}, nil
}

func (s *Service) SessionTTL() time.Duration { return s.cfg.SessionTTL }

// record writes an event to the person's own security log.
func (s *Service) record(ctx context.Context, action string, actor audit.Actor, account uuid.UUID, details map[string]any) {
	s.cfg.Audit.Record(ctx, audit.Event{Action: action, AccountID: account, Actor: actor, Details: details})
}

const userCols = `id, email, email_verified_at, created_at`

func scanUser(row pgx.Row) (User, error) {
	var u User
	err := row.Scan(&u.ID, &u.Email, &u.EmailVerifiedAt, &u.CreatedAt)
	return u, err
}

// Register creates a user, a personal organization (owner membership) on the free plan and a
// verification token atomically, then starts a session. The verification email is sent after commit. attr is how the person found HawkEye, as
// their browser remembered it (nil when it remembered nothing or analytics is off); it is cleaned and stored with the account (internal/attribution).
func (s *Service) Register(ctx context.Context, emailAddr, password string, attr *attribution.Attribution) (User, string, error) {
	addr, err := NormalizeEmail(emailAddr)
	if err != nil {
		return User{}, "", err
	}
	if err := ValidatePassword(password); err != nil {
		return User{}, "", err
	}
	hash, err := s.cfg.Hasher.Hash(password)
	if err != nil {
		return User{}, "", err
	}
	verifyRaw, verifyHash, err := newToken()
	if err != nil {
		return User{}, "", err
	}

	var user User
	err = pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		if user, err = createAccount(ctx, tx, addr, &hash, false, attr); err != nil {
			return err
		}
		_, err := tx.Exec(ctx,
			`INSERT INTO email_verification_tokens (user_id, token_hash, expires_at) VALUES ($1, $2, now() + $3::interval)`,
			user.ID, verifyHash, s.cfg.VerifyTokenTTL)
		return err
	})
	if err != nil {
		if isEmailTaken(err) {
			return User{}, "", ErrEmailTaken
		}
		return User{}, "", fmt.Errorf("register: %w", err)
	}

	s.sendVerification(ctx, user.Email, verifyRaw)
	session, err := s.createSession(ctx, user.ID)
	if err != nil {
		return User{}, "", err
	}
	s.record(ctx, audit.SignedUp, audit.User(user.ID, user.Email), user.ID, nil)
	return user, session, nil
}

// createAccount inserts a user with a personal organization (owner membership) on the free plan, alert emails to their own address and how they
// found HawkEye. hash is nil for an account created with Google or GitHub, which has no password; verified marks the address as already proven.
func createAccount(ctx context.Context, tx pgx.Tx, addr string, hash *string, verified bool, attr *attribution.Attribution) (User, error) {
	user, err := scanUser(tx.QueryRow(ctx, `INSERT INTO users (email, password_hash, email_verified_at)
		VALUES ($1, $2, CASE WHEN $3 THEN now() END) RETURNING `+userCols, addr, hash, verified))
	if err != nil {
		return User{}, err
	}
	var orgID uuid.UUID
	name := strings.SplitN(addr, "@", 2)[0] + "'s organization"
	if err := tx.QueryRow(ctx, `INSERT INTO organizations (name) VALUES ($1) RETURNING id`, name).Scan(&orgID); err != nil {
		return User{}, err
	}
	if _, err := tx.Exec(ctx,
		`INSERT INTO organization_members (organization_id, user_id, role) VALUES ($1, $2, 'owner')`, orgID, user.ID); err != nil {
		return User{}, err
	}
	// The owner receives alerts at their own address; it becomes active once the address is verified (at once, when it already is).
	if _, err := tx.Exec(ctx, `INSERT INTO notification_settings (organization_id, user_id, channel, destination, verified_at)
		VALUES ($1, $2, 'email', $3, CASE WHEN $4 THEN now() END)`, orgID, user.ID, user.Email, verified); err != nil {
		return User{}, err
	}
	if _, err := tx.Exec(ctx, `INSERT INTO subscriptions (organization_id, plan_id, status)
		SELECT $1, id, 'active' FROM plans WHERE code = 'free'`, orgID); err != nil {
		return User{}, err
	}
	if err := attribution.Save(ctx, tx, user.ID, attr); err != nil {
		return User{}, err
	}
	return user, nil
}

func isEmailTaken(err error) bool { return isUniqueViolation(err, "users_email_key") }

// Login verifies credentials and starts a session. Unknown, disabled and wrong-password
// cases are indistinguishable to the caller.
func (s *Service) Login(ctx context.Context, emailAddr, password string) (User, string, error) {
	addr := strings.ToLower(strings.TrimSpace(emailAddr))
	var (
		u        User
		hash     *string // nil: the account signs in with Google or GitHub only
		disabled *time.Time
		totpOn   *time.Time
	)
	err := s.pool.QueryRow(ctx, `SELECT `+userCols+`, password_hash, disabled_at, totp_enabled_at FROM users WHERE email = $1`, addr).
		Scan(&u.ID, &u.Email, &u.EmailVerifiedAt, &u.CreatedAt, &hash, &disabled, &totpOn)
	if errors.Is(err, pgx.ErrNoRows) {
		_, _ = Verify(password, s.dummyHash)
		return User{}, "", ErrInvalidCredentials
	}
	if err != nil {
		return User{}, "", fmt.Errorf("login lookup: %w", err)
	}
	ok := false
	if hash == nil {
		// No password: answer exactly like a wrong one, so the reply doesn't say how the account signs in.
		_, _ = Verify(password, s.dummyHash)
	} else {
		var verr error
		if ok, verr = Verify(password, *hash); verr != nil {
			s.log.ErrorContext(ctx, "stored password hash unreadable", "user_id", u.ID)
		}
	}
	if !ok || disabled != nil {
		if !ok {
			// Only for accounts that exist: a typed address that matches nobody is not stored anywhere.
			s.record(ctx, audit.SignInFailed, audit.Anonymous(), u.ID, map[string]any{"reason": "password"})
		}
		return User{}, "", ErrInvalidCredentials
	}
	if totpOn != nil {
		return u, "", s.challenge(ctx, u.ID, "password")
	}
	session, err := s.createSession(ctx, u.ID)
	if err != nil {
		return User{}, "", err
	}
	s.record(ctx, audit.SignedIn, audit.User(u.ID, u.Email), u.ID, map[string]any{"method": "password"})
	return u, session, nil
}

// CompleteSignIn finishes a sign-in that needs a second factor: it checks the code (or a recovery code) against the challenge's account and
// starts a session. A few wrong codes use the challenge up; an expired or used-up challenge means starting again with the password. It reports
// how many tries are left after a wrong code, and whether a recovery code was used.
func (s *Service) CompleteSignIn(ctx context.Context, challenge, code string) (u User, session string, triesLeft int, usedRecovery bool, err error) {
	if s.cfg.TwoFactor == nil {
		return User{}, "", 0, false, errors.New("two-factor sign-in is not configured")
	}
	hash := HashToken(challenge)
	badCode := false
	firstFactor := "password"
	err = pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		var attempts int
		err := tx.QueryRow(ctx, `SELECT c.attempts, c.first_factor, `+prefixed("u", userCols)+` FROM login_challenges c JOIN users u ON u.id = c.user_id
			WHERE c.token_hash = $1 AND c.expires_at > now() AND u.disabled_at IS NULL FOR UPDATE OF c`, hash).
			Scan(&attempts, &firstFactor, &u.ID, &u.Email, &u.EmailVerifiedAt, &u.CreatedAt)
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrChallengeInvalid
		}
		if err != nil {
			return err
		}
		usedRecovery, err = s.cfg.TwoFactor.VerifyCode(ctx, tx, u.ID, u.Email, code)
		if errors.Is(err, twofactor.ErrBadCode) {
			// Record the wrong try and commit it (returning an error would roll it back): a challenge allows only a few.
			badCode = true
			attempts++
			triesLeft = maxChallengeAttempts - attempts
			if triesLeft <= 0 {
				_, err = tx.Exec(ctx, `DELETE FROM login_challenges WHERE token_hash = $1`, hash)
			} else {
				_, err = tx.Exec(ctx, `UPDATE login_challenges SET attempts = $2 WHERE token_hash = $1`, hash, attempts)
			}
			return err
		}
		if err != nil {
			return err
		}
		_, err = tx.Exec(ctx, `DELETE FROM login_challenges WHERE token_hash = $1 OR expires_at < now()`, hash)
		return err
	})
	if err != nil {
		return User{}, "", 0, false, err
	}
	if badCode {
		s.record(ctx, audit.SignInFailed, audit.Anonymous(), u.ID, map[string]any{"reason": "code"})
		if triesLeft <= 0 {
			return User{}, "", 0, false, ErrChallengeInvalid
		}
		return User{}, "", triesLeft, false, twofactor.ErrBadCode
	}
	session, err = s.createSession(ctx, u.ID)
	if err != nil {
		return User{}, "", 0, false, err
	}
	method := "authenticator"
	if usedRecovery {
		method = "recovery_code"
	}
	details := map[string]any{"method": method}
	if firstFactor != "password" {
		details["via"] = firstFactor // google or github, then the code
	}
	s.record(ctx, audit.SignedIn, audit.User(u.ID, u.Email), u.ID, details)
	return u, session, 0, usedRecovery, nil
}

// challenge starts the second step of a sign-in for an account with two-factor on: firstFactor (password, google or github) has been passed.
// It returns *SecondFactorRequired, or an error if the step couldn't be stored.
func (s *Service) challenge(ctx context.Context, userID uuid.UUID, firstFactor string) error {
	raw, hash, err := newToken()
	if err != nil {
		return err
	}
	if _, err := s.pool.Exec(ctx, `INSERT INTO login_challenges (token_hash, user_id, expires_at, first_factor) VALUES ($1, $2, now() + $3::interval, $4)`,
		hash, userID, challengeTTL, firstFactor); err != nil {
		return fmt.Errorf("create login challenge: %w", err)
	}
	return &SecondFactorRequired{Challenge: raw}
}

func prefixed(alias, cols string) string {
	parts := strings.Split(cols, ", ")
	for i, p := range parts {
		parts[i] = alias + "." + p
	}
	return strings.Join(parts, ", ")
}

func (s *Service) createSession(ctx context.Context, userID uuid.UUID) (string, error) {
	raw, hash, err := newToken()
	if err != nil {
		return "", err
	}
	_, err = s.pool.Exec(ctx,
		`INSERT INTO sessions (user_id, token_hash, expires_at) VALUES ($1, $2, now() + $3::interval)`,
		userID, hash, s.cfg.SessionTTL)
	if err != nil {
		return "", fmt.Errorf("create session: %w", err)
	}
	return raw, nil
}

// Authenticate resolves a raw session token to its user.
// SignedInWithTwoFactor reports whether the session's account has two-factor sign-in on and the session was signed in after it was turned on, so
// the session itself went through the second factor (the staff page requires it).
func (s *Service) SignedInWithTwoFactor(ctx context.Context, token string) (bool, error) {
	var ok bool
	err := s.pool.QueryRow(ctx, `SELECT u.totp_enabled_at IS NOT NULL AND s.created_at >= u.totp_enabled_at
		FROM sessions s JOIN users u ON u.id = s.user_id WHERE s.token_hash = $1 AND s.expires_at > now()`, HashToken(token)).Scan(&ok)
	if errors.Is(err, pgx.ErrNoRows) {
		return false, nil
	}
	return ok, err
}

func (s *Service) Authenticate(ctx context.Context, token string) (User, error) {
	if token == "" {
		return User{}, ErrUnauthenticated
	}
	// One statement, as every signed-in request runs it: the session's person, and its activity timestamp, written at most once per refresh window
	// and only for a session that is still valid.
	u, err := scanUser(s.pool.QueryRow(ctx,
		`WITH valid AS (
			SELECT s.token_hash, s.last_seen_at, u.id, u.email, u.email_verified_at, u.created_at
			  FROM sessions s JOIN users u ON u.id = s.user_id
			 WHERE s.token_hash = $1 AND s.expires_at > now() AND u.disabled_at IS NULL
		), seen AS (
			UPDATE sessions s SET last_seen_at = now() FROM valid v
			 WHERE s.token_hash = v.token_hash AND v.last_seen_at < now() - $2::interval
		)
		SELECT id, email, email_verified_at, created_at FROM valid`, HashToken(token), s.cfg.lastSeenRefresh))
	if errors.Is(err, pgx.ErrNoRows) {
		return User{}, ErrUnauthenticated
	}
	if err != nil {
		return User{}, fmt.Errorf("authenticate: %w", err)
	}
	return u, nil
}

func (s *Service) Logout(ctx context.Context, token string) error {
	var u User
	err := s.pool.QueryRow(ctx, `WITH gone AS (DELETE FROM sessions WHERE token_hash = $1 RETURNING user_id)
		SELECT u.id, u.email FROM gone JOIN users u ON u.id = gone.user_id`, HashToken(token)).Scan(&u.ID, &u.Email)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil // already signed out, or never signed in
	}
	if err != nil {
		return err
	}
	s.record(ctx, audit.SignedOut, audit.User(u.ID, u.Email), u.ID, nil)
	return nil
}

// ForgotPassword always succeeds from the caller's point of view so that account existence is not revealed.
func (s *Service) ForgotPassword(ctx context.Context, emailAddr string) error {
	addr := strings.ToLower(strings.TrimSpace(emailAddr))
	var id uuid.UUID
	err := s.pool.QueryRow(ctx, `SELECT id FROM users WHERE email = $1 AND disabled_at IS NULL`, addr).Scan(&id)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("forgot password lookup: %w", err)
	}
	raw, hash, err := newToken()
	if err != nil {
		return err
	}
	err = pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		// Only the newest reset link is valid.
		if _, err := tx.Exec(ctx, `UPDATE password_reset_tokens SET used_at = now() WHERE user_id = $1 AND used_at IS NULL`, id); err != nil {
			return err
		}
		_, err := tx.Exec(ctx, `INSERT INTO password_reset_tokens (user_id, token_hash, expires_at)
			VALUES ($1, $2, now() + $3::interval)`, id, hash, s.cfg.ResetTokenTTL)
		return err
	})
	if err != nil {
		return fmt.Errorf("create reset token: %w", err)
	}
	link := fmt.Sprintf("%s/reset-password?token=%s", s.cfg.AppBaseURL, raw)
	c := email.Content{
		Preheader: "Choose a new password for your HawkEye account.", Heading: "Reset your password",
		Paragraphs:  []string{"We received a request to reset the password for your HawkEye account. The link below is valid for 1 hour."},
		ButtonLabel: "Choose a new password", ButtonURL: link,
		Note: "If you did not request this, you can ignore this email. Your password will not change.", AppBaseURL: s.cfg.AppBaseURL,
	}
	if err := s.mail.Send(ctx, c.Message("", addr, "Reset your HawkEye password")); err != nil {
		s.log.ErrorContext(ctx, "send password reset email failed", "user_id", id, "error", err)
	}
	return nil
}

// ResetPassword consumes a reset token, sets the new password, ends every session and, unless keepAPIAccess, revokes API keys and connected apps.
func (s *Service) ResetPassword(ctx context.Context, token, newPassword string, keepAPIAccess bool) error {
	if err := ValidatePassword(newPassword); err != nil {
		return err
	}
	hash, err := s.cfg.Hasher.Hash(newPassword)
	if err != nil {
		return err
	}
	var (
		u          User
		keys, apps int64
	)
	err = pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		userID, err := consumeToken(ctx, tx, "password_reset_tokens", token)
		if err != nil {
			return err
		}
		// Receiving the reset email also proves ownership of the address.
		if err := tx.QueryRow(ctx, `UPDATE users SET password_hash = $2,
			email_verified_at = COALESCE(email_verified_at, now()) WHERE id = $1 RETURNING id, email`, userID, hash).Scan(&u.ID, &u.Email); err != nil {
			return err
		}
		if err := s.activateOwnAlertAddress(ctx, tx, userID); err != nil {
			return err
		}
		// A reset is how people get back into an account they may have lost control of, so unless they say to keep them it also revokes their
		// API keys and connected apps (someone else may have made them). Changing the password while signed in leaves both alone: the person
		// can see and revoke them on the API keys page. Sessions always end.
		if !keepAPIAccess {
			if keys, apps, err = revokeAPIAccess(ctx, tx, userID); err != nil {
				return err
			}
		}
		_, err = tx.Exec(ctx, `DELETE FROM sessions WHERE user_id = $1`, userID)
		return err
	})
	if err != nil {
		return err
	}
	// The person proved they hold the address by following the emailed link, so the reset is theirs.
	details := map[string]any{"api_keys_revoked": keys, "connected_apps_revoked": apps}
	if keepAPIAccess {
		details["api_access_kept"] = true
	}
	s.record(ctx, audit.PasswordReset, audit.User(u.ID, u.Email), u.ID, details)
	return nil
}

// revokeAPIAccess revokes a person's API keys and connected apps, and returns how many of each. The order matters: codes, then grants, then
// tokens, so each statement waits for a code exchange or refresh already under way and the next one catches what it issued.
func revokeAPIAccess(ctx context.Context, tx pgx.Tx, userID uuid.UUID) (keys, apps int64, err error) {
	// A connection approved but not finished would otherwise make a new grant after this.
	if _, err := tx.Exec(ctx, `DELETE FROM oauth_codes WHERE user_id = $1 AND used_at IS NULL`, userID); err != nil {
		return 0, 0, err
	}
	tag, err := tx.Exec(ctx, `UPDATE oauth_grants SET revoked_at = now() WHERE user_id = $1 AND revoked_at IS NULL`, userID)
	if err != nil {
		return 0, 0, err
	}
	// This revokes the apps' access tokens too, but only keys are counted as keys.
	err = tx.QueryRow(ctx, `WITH revoked AS (UPDATE api_tokens SET revoked_at = now() WHERE user_id = $1 AND revoked_at IS NULL RETURNING kind)
		SELECT count(*) FILTER (WHERE kind = 'key') FROM revoked`, userID).Scan(&keys)
	return keys, tag.RowsAffected(), err
}

// VerifyEmail consumes a verification token and marks the address verified.
func (s *Service) VerifyEmail(ctx context.Context, token string) error {
	var u User
	err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		userID, err := consumeToken(ctx, tx, "email_verification_tokens", token)
		if err != nil {
			return err
		}
		if err := tx.QueryRow(ctx, `UPDATE users SET email_verified_at = COALESCE(email_verified_at, now()) WHERE id = $1 RETURNING id, email`, userID).
			Scan(&u.ID, &u.Email); err != nil {
			return err
		}
		return s.activateOwnAlertAddress(ctx, tx, userID)
	})
	if err != nil {
		return err
	}
	s.record(ctx, audit.EmailVerified, audit.User(u.ID, u.Email), u.ID, nil)
	return nil
}

// activateOwnAlertAddress verifies the alert destinations that are the user's own email address, and has any outage already going on announced to
// them (Config.AlertsActivated).
func (s *Service) activateOwnAlertAddress(ctx context.Context, tx pgx.Tx, userID uuid.UUID) error {
	rows, err := tx.Query(ctx, `UPDATE notification_settings s SET verified_at = now()
		FROM users u WHERE u.id = $1 AND s.user_id = u.id AND s.destination = u.email AND s.verified_at IS NULL RETURNING s.id`, userID)
	if err != nil {
		return err
	}
	ids, err := pgx.CollectRows(rows, pgx.RowTo[uuid.UUID])
	if err != nil || len(ids) == 0 || s.cfg.AlertsActivated == nil {
		return err
	}
	return s.cfg.AlertsActivated(ctx, tx, ids)
}

// ResendVerification issues a fresh verification email (older links are invalidated).
func (s *Service) ResendVerification(ctx context.Context, u User) error {
	if u.EmailVerified() {
		return nil
	}
	raw, hash, err := newToken()
	if err != nil {
		return err
	}
	err = pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `UPDATE email_verification_tokens SET used_at = now() WHERE user_id = $1 AND used_at IS NULL`, u.ID); err != nil {
			return err
		}
		_, err := tx.Exec(ctx, `INSERT INTO email_verification_tokens (user_id, token_hash, expires_at)
			VALUES ($1, $2, now() + $3::interval)`, u.ID, hash, s.cfg.VerifyTokenTTL)
		return err
	})
	if err != nil {
		return fmt.Errorf("create verification token: %w", err)
	}
	s.sendVerification(ctx, u.Email, raw)
	return nil
}

func (s *Service) sendVerification(ctx context.Context, to, raw string) {
	link := fmt.Sprintf("%s/verify-email?token=%s", s.cfg.AppBaseURL, raw)
	c := email.Content{
		Preheader: "Confirm your email address to finish setting up HawkEye.", Heading: "Confirm your email address",
		Paragraphs:  []string{"Welcome to HawkEye. Please confirm your email address to enable billing and alert delivery."},
		ButtonLabel: "Confirm email address", ButtonURL: link,
		Note: "This link is valid for 48 hours. If you did not create a HawkEye account, you can ignore this email.", AppBaseURL: s.cfg.AppBaseURL,
		Picture: email.PictureWelcome,
	}
	if err := s.mail.Send(ctx, c.Message("", to, "Verify your HawkEye email address")); err != nil {
		s.log.ErrorContext(ctx, "send verification email failed", "error", err)
	}
}

// consumeToken atomically marks a valid, unused, unexpired token as used and returns its user.
// table is always a package constant, never user input.
func consumeToken(ctx context.Context, tx pgx.Tx, table, raw string) (uuid.UUID, error) {
	var id uuid.UUID
	err := tx.QueryRow(ctx, `UPDATE `+table+` SET used_at = now()
		WHERE token_hash = $1 AND used_at IS NULL AND expires_at > now() RETURNING user_id`, HashToken(raw)).Scan(&id)
	if errors.Is(err, pgx.ErrNoRows) {
		return uuid.Nil, ErrInvalidToken
	}
	return id, err
}

// VerifyPassword checks a user's current password (used to re-authenticate sensitive actions such as account deletion).
func (s *Service) VerifyPassword(ctx context.Context, userID uuid.UUID, password string) error {
	var hash *string
	err := s.pool.QueryRow(ctx, `SELECT password_hash FROM users WHERE id = $1 AND disabled_at IS NULL`, userID).Scan(&hash)
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrUnauthenticated
	}
	if err != nil {
		return err
	}
	if hash == nil {
		return ErrNoPassword
	}
	ok, verr := Verify(password, *hash)
	if verr != nil || !ok {
		return ErrWrongPassword
	}
	return nil
}

// ChangePassword sets a new password after re-checking the current one, signs out every OTHER session (the caller stays signed in)
// and emails the account owner so an unexpected change is noticed.
func (s *Service) ChangePassword(ctx context.Context, user User, currentSessionToken, current, newPassword string) error {
	if err := ValidatePassword(newPassword); err != nil {
		return validation.New("new_password", "must be between 10 and 128 characters") // name the field the client sent
	}
	if err := s.VerifyPassword(ctx, user.ID, current); err != nil {
		return err
	}
	if newPassword == current {
		return validation.New("new_password", "must be different from your current password")
	}
	hash, err := s.cfg.Hasher.Hash(newPassword)
	if err != nil {
		return err
	}
	var ended int64
	err = pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `UPDATE users SET password_hash = $2 WHERE id = $1`, user.ID, hash); err != nil {
			return err
		}
		tag, err := tx.Exec(ctx, `DELETE FROM sessions WHERE user_id = $1 AND token_hash <> $2`, user.ID, HashToken(currentSessionToken))
		ended = tag.RowsAffected()
		return err
	})
	if err != nil {
		return fmt.Errorf("change password: %w", err)
	}
	s.record(ctx, audit.PasswordChanged, audit.User(user.ID, user.Email), user.ID, map[string]any{"other_sessions_ended": ended})
	c := email.Content{
		Preheader: "Your HawkEye password was just changed.", Heading: "Your password was changed",
		Paragraphs:  []string{"The password for your HawkEye account was just changed, and all other devices were signed out."},
		ButtonLabel: "Reset your password", ButtonURL: s.cfg.AppBaseURL + "/forgot-password",
		Note: "If this was you, no action is needed. If it was not, reset your password immediately.", AppBaseURL: s.cfg.AppBaseURL,
	}
	if err := s.mail.Send(ctx, c.Message("", user.Email, "Your HawkEye password was changed")); err != nil {
		s.log.ErrorContext(ctx, "send password-changed email failed", "user_id", user.ID, "error", err)
	}
	return nil
}
