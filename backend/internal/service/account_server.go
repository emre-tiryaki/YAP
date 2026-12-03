package service

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"time"

	"github.com/emre-tiryaki/YAP/backend/internal/database"
	"github.com/emre-tiryaki/YAP/backend/internal/model"
	"github.com/emre-tiryaki/YAP/backend/internal/syncclient"
)

const (
	ResolveMerge   = "merge"
	ResolveReplace = "replace"
)

type LocalAccountRepository interface {
	Get(ctx context.Context, q database.DBTX) (model.LocalAccount, error)
	Adopt(ctx context.Context, q database.DBTX, oldWorkspaceID string, a model.LocalAccount, now string) error
}

// ServerStatus is what the account settings show.
type ServerStatus struct {
	Configured   bool
	ServerURL    string
	LoggedIn     bool
	Email        string
	UserID       string
	NeedsResolve bool
}

// ServerLoginResult says how a login ended: it waits for merge or replace, or it is
// done (BackupPath is set when a replace saved the old data first).
type ServerLoginResult struct {
	NeedsResolve bool
	BackupPath   string
}

type pendingLogin struct {
	res   syncclient.LoginResult
	email string
}

// ServerAccountService registers and logs in to the sync server and makes the
// server account the device's identity.
type ServerAccountService struct {
	db        *sql.DB
	repo      LocalAccountRepository
	accounts  *AccountService
	sessions  *SesionService
	identity  *Identity
	engine    *syncclient.Engine
	tokens    syncclient.TokenStore
	serverURL string
	backupDir string
	now       func() time.Time

	mu      sync.Mutex // one login, resolve or logout at a time
	pending *pendingLogin
}

func NewServerAccountService(db *sql.DB, repo LocalAccountRepository, accounts *AccountService, sessions *SesionService,
	identity *Identity, engine *syncclient.Engine, tokens syncclient.TokenStore, serverURL, backupDir string) *ServerAccountService {
	return &ServerAccountService{db: db, repo: repo, accounts: accounts, sessions: sessions, identity: identity,
		engine: engine, tokens: tokens, serverURL: serverURL, backupDir: backupDir, now: time.Now}
}

func (s *ServerAccountService) Configured() bool { return s.engine.Configured() }

// serverErr turns an unreachable server into ErrServerUnavailable; server
// answers (syncclient.APIError) pass through for the handler.
func serverErr(err error) error {
	if errors.Is(err, syncclient.ErrOffline) {
		return fmt.Errorf("%w: %v", ErrServerUnavailable, err)
	}
	return err
}

func (s *ServerAccountService) Status(ctx context.Context) (ServerStatus, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	st := ServerStatus{Configured: s.Configured(), ServerURL: s.serverURL, NeedsResolve: s.pending != nil}
	a, err := s.repo.Get(ctx, s.db)
	if errors.Is(err, sql.ErrNoRows) {
		return st, nil
	}
	if err != nil {
		return st, err
	}
	st.Email, st.UserID, st.LoggedIn = a.Email, a.UserID, s.engine.Token() != ""
	return st, nil
}

// Register creates the account and logs in; the new account is empty, so the
// device's data is merged into it.
func (s *ServerAccountService) Register(ctx context.Context, email, password, displayName string) (ServerLoginResult, error) {
	if err := s.engine.Client().Register(ctx, email, password, displayName); err != nil {
		return ServerLoginResult{}, serverErr(err)
	}
	return s.login(ctx, email, password, ResolveMerge)
}

// Login logs in. A device with data of its own waits for Resolve unless the
// account is the one the device already belongs to.
func (s *ServerAccountService) Login(ctx context.Context, email, password string) (ServerLoginResult, error) {
	return s.login(ctx, email, password, "")
}

func (s *ServerAccountService) login(ctx context.Context, email, password, auto string) (ServerLoginResult, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.engine.Token() != "" {
		return ServerLoginResult{}, fmt.Errorf("%w: already logged in", ErrConflict)
	}
	device, err := os.Hostname()
	if err != nil || device == "" {
		device = "Device"
	}
	res, err := s.engine.Client().Login(ctx, email, password, device)
	if err != nil {
		return ServerLoginResult{}, serverErr(err)
	}
	p := &pendingLogin{res: res, email: email}
	if a, err := s.repo.Get(ctx, s.db); err == nil && a.UserID == res.UserID {
		// The device's own account again: its data and cursors are in place.
		if err := s.tokens.Set(res.UserID, res.Token); err != nil {
			return ServerLoginResult{}, err
		}
		s.engine.SetToken(res.Token)
		s.engine.Start()
		return ServerLoginResult{}, nil
	} else if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return ServerLoginResult{}, err
	}
	has, err := s.accounts.HasContent(ctx, s.identity.Current())
	if err != nil {
		return ServerLoginResult{}, err
	}
	switch {
	case !has:
		return s.adopt(ctx, p, ResolveReplace)
	case auto != "":
		return s.adopt(ctx, p, auto)
	}
	s.pending = p
	return ServerLoginResult{NeedsResolve: true}, nil
}

// Resolve finishes a login that waits for the user's choice.
func (s *ServerAccountService) Resolve(ctx context.Context, mode string) (ServerLoginResult, error) {
	if mode != ResolveMerge && mode != ResolveReplace {
		return ServerLoginResult{}, fmt.Errorf("%w: mode", ErrInvalidInput)
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.pending == nil {
		return ServerLoginResult{}, fmt.Errorf("%w: no login waits", ErrNotFound)
	}
	res, err := s.adopt(ctx, s.pending, mode)
	if err == nil {
		s.pending = nil
	}
	return res, err
}

// adopt makes the server account this device's identity: keep the current
// data (a backup file for replace, a temporary archive for merge), pull the
// server's personal workspace, switch the identity, and for merge import the
// kept data into the new workspace, which queues it for the first push.
func (s *ServerAccountService) adopt(ctx context.Context, p *pendingLogin, mode string) (_ ServerLoginResult, err error) {
	cur := s.identity.Current()
	has, err := s.accounts.HasContent(ctx, cur)
	if err != nil {
		return ServerLoginResult{}, err
	}
	var result ServerLoginResult
	var archive string // path of the kept data
	if has {
		if mode == ResolveReplace {
			result.BackupPath = filepath.Join(s.backupDir, "yap-backup-"+s.now().UTC().Format("20060102-150405")+".zip")
			archive = result.BackupPath
		} else {
			archive = filepath.Join(s.backupDir, "merge-"+model.NewID()+".zip")
			defer os.Remove(archive)
		}
		if err := s.exportTo(ctx, cur, archive); err != nil {
			return ServerLoginResult{}, err
		}
	}

	s.engine.SetToken(p.res.Token)
	defer func() {
		if err != nil {
			s.engine.SetToken("")
		}
	}()
	if err := s.engine.PullFresh(ctx, p.res.PersonalWorkspaceID); err != nil {
		return ServerLoginResult{}, serverErr(err)
	}
	if err := s.tokens.Set(p.res.UserID, p.res.Token); err != nil {
		return ServerLoginResult{}, err
	}
	account := model.LocalAccount{UserID: p.res.UserID, Email: p.email, ServerURL: s.serverURL}
	err = database.WithTx(ctx, s.db, func(tx *sql.Tx) error {
		return s.repo.Adopt(ctx, tx, cur.WorkspaceID, account, s.now().UTC().Format(time.RFC3339))
	})
	if err != nil {
		return ServerLoginResult{}, err
	}
	session, err := s.sessions.Bootstrap(ctx, p.res.DisplayName)
	if err != nil {
		return ServerLoginResult{}, err
	}
	s.identity.Set(session)

	if has && mode == ResolveMerge {
		f, err := os.Open(archive)
		if err != nil {
			return ServerLoginResult{}, err
		}
		defer f.Close()
		if _, err := s.accounts.Import(ctx, session, f); err != nil {
			return ServerLoginResult{}, err
		}
	}
	s.engine.Start()
	return result, nil
}

func (s *ServerAccountService) exportTo(ctx context.Context, session model.Session, path string) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	f, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
	if err != nil {
		return err
	}
	if err := s.accounts.Export(ctx, session, f); err != nil {
		f.Close()
		os.Remove(path)
		return err
	}
	return f.Close()
}

// Logout ends the session on the server (best effort) and stops syncing.
// The account's data and the device's identity stay.
func (s *ServerAccountService) Logout(ctx context.Context) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.pending = nil
	if s.engine.Token() == "" {
		return nil
	}
	_ = s.engine.Client().Logout(ctx) // the token is dropped locally anyway
	s.engine.Stop()
	s.engine.SetToken("")
	return s.tokens.Delete(s.identity.Current().UserID)
}

// Devices returns the server's device list as JSON.
func (s *ServerAccountService) Devices(ctx context.Context) (json.RawMessage, error) {
	raw, err := s.engine.Client().Devices(ctx)
	return raw, serverErr(err)
}

func (s *ServerAccountService) RevokeDevice(ctx context.Context, id string) error {
	return serverErr(s.engine.Client().RevokeDevice(ctx, id))
}
