package service

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/emre-tiryaki/YAP/backend/internal/auth"
	"github.com/emre-tiryaki/YAP/backend/internal/database"
	"github.com/emre-tiryaki/YAP/backend/internal/model"
)

var (
	// ErrEmailTaken means an account with the email exists.
	ErrEmailTaken = fmt.Errorf("%w: email taken", ErrConflict)
	// ErrInvalidCredentials means the email or password is wrong.
	ErrInvalidCredentials = errors.New("invalid credentials")
	// ErrUnauthenticated means the bearer token is missing, unknown or revoked.
	ErrUnauthenticated = errors.New("unauthenticated")
	// ErrResetInvalid means a password reset token is unknown, used or expired.
	ErrResetInvalid = errors.New("reset invalid")
)

const (
	touchAfter        = 5 * time.Minute
	resetTTL          = time.Hour
	defaultDeviceName = "Device"
)

type AccountRow struct {
	UserID       string
	DisplayName  string
	PasswordHash string
}

type DeviceTokenRow struct {
	ID, UserID, DeviceName, CreatedAt string
	// LastUsedAt is "" until the token is first used.
	LastUsedAt string
}

type ResetRow struct {
	UserID    string
	ExpiresAt string
	Used      bool
}

type AuthRepository interface {
	InsertAccount(ctx context.Context, q database.DBTX, userID, email, hash, now string) error
	InsertWorkspaceSync(ctx context.Context, q database.DBTX, workspaceID string) error
	AccountByEmail(ctx context.Context, q database.DBTX, email string) (AccountRow, error)
	SetPasswordHash(ctx context.Context, q database.DBTX, userID, hash string) error
	InsertDeviceToken(ctx context.Context, q database.DBTX, id, userID, tokenHash, name, now string) error
	DeviceTokenByHash(ctx context.Context, q database.DBTX, tokenHash string) (DeviceTokenRow, error)
	TouchDeviceToken(ctx context.Context, q database.DBTX, id, now string) error
	RevokeDeviceToken(ctx context.Context, q database.DBTX, userID, id, now string) (bool, error)
	RevokeAllDeviceTokens(ctx context.Context, q database.DBTX, userID, now string) error
	ListDeviceTokens(ctx context.Context, q database.DBTX, userID string) ([]DeviceTokenRow, error)
	InsertPasswordReset(ctx context.Context, q database.DBTX, tokenHash, userID, expiresAt string) error
	// PasswordResetByHash locks the row; sql.ErrNoRows when the token is unknown.
	PasswordResetByHash(ctx context.Context, q database.DBTX, tokenHash string) (ResetRow, error)
	MarkResetUsed(ctx context.Context, q database.DBTX, tokenHash, now string) error
}

// Mailer sends one plain-text email.
type Mailer interface {
	Send(ctx context.Context, to, subject, body string) error
}

type AuthService struct {
	db        *sql.DB
	repo      AuthRepository
	sessions  SessionRepository
	roles     RoleRepository
	mail      Mailer
	publicURL string
	now       func() time.Time
}

func NewAuthService(db *sql.DB, repo AuthRepository, sessions SessionRepository, roles RoleRepository, mail Mailer, publicURL string) *AuthService {
	return &AuthService{db: db, repo: repo, sessions: sessions, roles: roles, mail: mail,
		publicURL: strings.TrimRight(publicURL, "/"), now: time.Now}
}

// WithClock replaces the time source; tests use it to expire tokens.
func (s *AuthService) WithClock(now func() time.Time) *AuthService {
	s.now = now
	return s
}

func (s *AuthService) stamp(t time.Time) string { return t.UTC().Format(time.RFC3339) }

type Registered struct{ UserID, PersonalWorkspaceID string }

func normalizeEmail(email string) (string, error) {
	email = strings.ToLower(strings.TrimSpace(email))
	local, domain, ok := strings.Cut(email, "@")
	if !ok || local == "" || domain == "" || strings.Contains(domain, "@") || len(email) > 254 {
		return "", fmt.Errorf("%w: email", ErrInvalidInput)
	}
	return email, nil
}

func validPassword(pw string) error {
	if n := utf8.RuneCountInString(pw); n < 10 || n > 256 {
		return fmt.Errorf("%w: password length", ErrInvalidInput)
	}
	return nil
}

func validDisplayName(name string) (string, error) {
	name = strings.TrimSpace(name)
	if n := utf8.RuneCountInString(name); n < 1 || n > 50 {
		return "", fmt.Errorf("%w: display name", ErrInvalidInput)
	}
	return name, nil
}

// createAccount inserts the user, account, personal workspace and owner
// membership in tx; ErrEmailTaken when the email has an account.
func (s *AuthService) createAccount(ctx context.Context, tx *sql.Tx, email, hash, displayName string) (Registered, error) {
	res := Registered{UserID: model.NewID(), PersonalWorkspaceID: model.NewID()}
	now := s.stamp(s.now())
	if _, err := s.repo.AccountByEmail(ctx, tx, email); err == nil {
		return Registered{}, ErrEmailTaken
	} else if !errors.Is(err, sql.ErrNoRows) {
		return Registered{}, err
	}
	if err := s.sessions.InserUser(ctx, tx, model.User{ID: res.UserID, DisplayName: displayName}, now); err != nil {
		return Registered{}, err
	}
	if err := s.repo.InsertAccount(ctx, tx, res.UserID, email, hash, now); err != nil {
		return Registered{}, err
	}
	if err := s.sessions.InsertWorkspace(ctx, tx, res.PersonalWorkspaceID, model.KindPersonal, personalWorkspaceName, now); err != nil {
		return Registered{}, err
	}
	if err := s.repo.InsertWorkspaceSync(ctx, tx, res.PersonalWorkspaceID); err != nil {
		return Registered{}, err
	}
	ownerRoleID, err := seedRoles(ctx, tx, s.roles, res.PersonalWorkspaceID, now)
	if err != nil {
		return Registered{}, err
	}
	return res, s.sessions.InsertMembership(ctx, tx, model.NewID(), res.PersonalWorkspaceID, res.UserID, ownerRoleID, now)
}

// Register creates the user, account, personal workspace and owner membership.
func (s *AuthService) Register(ctx context.Context, email, password, displayName string) (Registered, error) {
	email, err := normalizeEmail(email)
	if err != nil {
		return Registered{}, err
	}
	if err := validPassword(password); err != nil {
		return Registered{}, err
	}
	displayName, err = validDisplayName(displayName)
	if err != nil {
		return Registered{}, err
	}
	hash, err := auth.HashPassword(password)
	if err != nil {
		return Registered{}, err
	}

	var res Registered
	err = database.WithTx(ctx, s.db, func(tx *sql.Tx) error {
		var err error
		res, err = s.createAccount(ctx, tx, email, hash, displayName)
		return err
	})
	if database.IsUniqueViolation(err) { // two registrations raced past the check
		return Registered{}, ErrEmailTaken
	}
	if err != nil {
		return Registered{}, err
	}
	return res, nil
}

type LoginResult struct {
	Token               string
	UserID              string
	DisplayName         string
	PersonalWorkspaceID string
}

var (
	dummyOnce sync.Once
	dummyHash string
)

// Login checks the password and issues a device token.
func (s *AuthService) Login(ctx context.Context, email, password, deviceName string) (LoginResult, error) {
	deviceName = strings.TrimSpace(deviceName)
	if deviceName == "" {
		deviceName = defaultDeviceName
	}
	if utf8.RuneCountInString(deviceName) > 100 {
		return LoginResult{}, fmt.Errorf("%w: device name", ErrInvalidInput)
	}
	email = strings.ToLower(strings.TrimSpace(email))
	acc, err := s.repo.AccountByEmail(ctx, s.db, email)
	if errors.Is(err, sql.ErrNoRows) {
		// Same work as a real check so timing does not reveal which emails exist.
		dummyOnce.Do(func() { dummyHash, _ = auth.HashPassword("dummy password") })
		auth.VerifyPassword(dummyHash, password)
		return LoginResult{}, ErrInvalidCredentials
	}
	if err != nil {
		return LoginResult{}, err
	}
	if !auth.VerifyPassword(acc.PasswordHash, password) {
		return LoginResult{}, ErrInvalidCredentials
	}
	ws, err := s.sessions.PersonalSession(ctx, s.db, model.User{ID: acc.UserID, DisplayName: acc.DisplayName})
	if err != nil {
		return LoginResult{}, err
	}
	plain, hash := auth.NewToken()
	if err := s.repo.InsertDeviceToken(ctx, s.db, model.NewID(), acc.UserID, hash, deviceName, s.stamp(s.now())); err != nil {
		return LoginResult{}, err
	}
	return LoginResult{Token: plain, UserID: acc.UserID, DisplayName: acc.DisplayName, PersonalWorkspaceID: ws.WorkspaceID}, nil
}

// Authenticate resolves a bearer token to its user and token id.
func (s *AuthService) Authenticate(ctx context.Context, plain string) (userID, tokenID string, err error) {
	if plain == "" {
		return "", "", ErrUnauthenticated
	}
	t, err := s.repo.DeviceTokenByHash(ctx, s.db, auth.HashToken(plain))
	if errors.Is(err, sql.ErrNoRows) {
		return "", "", ErrUnauthenticated
	}
	if err != nil {
		return "", "", err
	}
	now := s.now()
	if t.LastUsedAt == "" || now.Sub(parseStamp(t.LastUsedAt)) > touchAfter {
		if err := s.repo.TouchDeviceToken(ctx, s.db, t.ID, s.stamp(now)); err != nil {
			return "", "", err
		}
	}
	return t.UserID, t.ID, nil
}

// Logout revokes the token the request came with.
func (s *AuthService) Logout(ctx context.Context, userID, tokenID string) error {
	_, err := s.repo.RevokeDeviceToken(ctx, s.db, userID, tokenID, s.stamp(s.now()))
	return err
}

type Device struct {
	ID, DeviceName, CreatedAt, LastUsedAt string
	Current                               bool
}

func (s *AuthService) Devices(ctx context.Context, userID, currentTokenID string) ([]Device, error) {
	rows, err := s.repo.ListDeviceTokens(ctx, s.db, userID)
	if err != nil {
		return nil, err
	}
	out := make([]Device, len(rows))
	for i, r := range rows {
		out[i] = Device{ID: r.ID, DeviceName: r.DeviceName, CreatedAt: r.CreatedAt, LastUsedAt: r.LastUsedAt, Current: r.ID == currentTokenID}
	}
	return out, nil
}

// RevokeDevice revokes one of the user's own tokens; ErrNotFound for any other id.
func (s *AuthService) RevokeDevice(ctx context.Context, userID, id string) error {
	ok, err := s.repo.RevokeDeviceToken(ctx, s.db, userID, id, s.stamp(s.now()))
	if err != nil {
		return err
	}
	if !ok {
		return ErrNotFound
	}
	return nil
}
