package service

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/emre-tiryaki/YAP/backend/internal/auth"
	"github.com/emre-tiryaki/YAP/backend/internal/database"
	"github.com/emre-tiryaki/YAP/backend/internal/model"
)

// ErrInvitationInvalid means an invitation token is unknown, expired, accepted or revoked.
var ErrInvitationInvalid = errors.New("invitation invalid")

const invitationTTL = 7 * 24 * time.Hour

// InvitationRow is an invitation joined with the names shown to people.
type InvitationRow struct {
	ID, WorkspaceID, WorkspaceName, InvitedByName string
	Email, RoleID, RoleName                       string
	ExpiresAt, CreatedAt                          string
	Closed                                        bool // accepted or revoked
}

type InvitationRepository interface {
	// EmailIsMember reports whether a live member of the workspace has the account email.
	EmailIsMember(ctx context.Context, q database.DBTX, workspaceID, email string) (bool, error)
	RevokeOpen(ctx context.Context, q database.DBTX, workspaceID, email, now string) error
	Insert(ctx context.Context, q database.DBTX, id, workspaceID, invitedBy, email, roleID, tokenHash, expiresAt, now string) error
	ListOpen(ctx context.Context, q database.DBTX, workspaceID, now string) ([]InvitationRow, error)
	// Revoke closes an open invitation of the workspace and reports whether one existed.
	Revoke(ctx context.Context, q database.DBTX, workspaceID, id, now string) (bool, error)
	// ByHash returns sql.ErrNoRows for an unknown token; lock adds FOR UPDATE.
	ByHash(ctx context.Context, q database.DBTX, tokenHash string, lock bool) (InvitationRow, error)
	MarkAccepted(ctx context.Context, q database.DBTX, id, now string) error
	AccountEmail(ctx context.Context, q database.DBTX, userID string) (string, error)
	// MembershipOf returns sql.ErrNoRows when the user never joined the workspace.
	MembershipOf(ctx context.Context, q database.DBTX, workspaceID, userID string) (id string, left bool, err error)
	Reactivate(ctx context.Context, q database.DBTX, id, roleID, now string) error
}

type InvitationService struct {
	auth *AuthService
	repo InvitationRepository
}

func NewInvitationService(a *AuthService, repo InvitationRepository) *InvitationService {
	return &InvitationService{auth: a, repo: repo}
}

type CreatedInvitation struct {
	ID, Email, RoleID, ExpiresAt, Link string
}

// Create invites an email to the session's workspace and mails the link,
// replacing any open invitation for the same email.
func (s *InvitationService) Create(ctx context.Context, session model.Session, email, roleID string) (CreatedInvitation, error) {
	if err := require(session, model.PermMemberInvite); err != nil {
		return CreatedInvitation{}, err
	}
	if session.WorkspaceKind == model.KindPersonal {
		return CreatedInvitation{}, fmt.Errorf("%w: personal workspace", ErrInvalidInput)
	}
	email, err := normalizeEmail(email)
	if err != nil {
		return CreatedInvitation{}, err
	}
	a := s.auth
	role, err := a.roles.Get(ctx, a.db, session.WorkspaceID, roleID)
	if errors.Is(err, sql.ErrNoRows) {
		return CreatedInvitation{}, fmt.Errorf("%w: role", ErrInvalidInput)
	}
	if err != nil {
		return CreatedInvitation{}, err
	}
	if role.SystemKey == model.RoleOwner && session.RoleKey != model.RoleOwner {
		return CreatedInvitation{}, ErrForbidden
	}
	plain, hash := auth.NewToken()
	out := CreatedInvitation{ID: model.NewID(), Email: email, RoleID: roleID,
		ExpiresAt: a.stamp(a.now().Add(invitationTTL)), Link: a.publicURL + "/invite/" + plain}
	err = database.WithTx(ctx, a.db, func(tx *sql.Tx) error {
		if member, err := s.repo.EmailIsMember(ctx, tx, session.WorkspaceID, email); err != nil {
			return err
		} else if member {
			return fmt.Errorf("%w: already a member", ErrConflict)
		}
		now := a.stamp(a.now())
		if err := s.repo.RevokeOpen(ctx, tx, session.WorkspaceID, email, now); err != nil {
			return err
		}
		return s.repo.Insert(ctx, tx, out.ID, session.WorkspaceID, session.MembershipID, email, roleID, hash, out.ExpiresAt, now)
	})
	if err != nil {
		return CreatedInvitation{}, err
	}
	body := fmt.Sprintf("%s invited you to join %q on YAP as %s. Open this link within 7 days:\n\n%s\n",
		session.DisplayName, session.WorkspaceName, role.Name, out.Link)
	if err := a.mail.Send(ctx, email, "You are invited to "+session.WorkspaceName+" on YAP", body); err != nil {
		slog.Error("invitation mail", "error", err)
	}
	return out, nil
}

func (s *InvitationService) List(ctx context.Context, session model.Session) ([]InvitationRow, error) {
	if err := require(session, model.PermMemberInvite); err != nil {
		return nil, err
	}
	return s.repo.ListOpen(ctx, s.auth.db, session.WorkspaceID, s.auth.stamp(s.auth.now()))
}

func (s *InvitationService) Revoke(ctx context.Context, session model.Session, id string) error {
	if err := require(session, model.PermMemberInvite); err != nil {
		return err
	}
	ok, err := s.repo.Revoke(ctx, s.auth.db, session.WorkspaceID, id, s.auth.stamp(s.auth.now()))
	if err != nil {
		return err
	}
	if !ok {
		return ErrNotFound
	}
	return nil
}

// open loads an invitation and returns ErrInvitationInvalid unless it is still usable.
func (s *InvitationService) open(ctx context.Context, q database.DBTX, token string, lock bool) (InvitationRow, error) {
	inv, err := s.repo.ByHash(ctx, q, auth.HashToken(token), lock)
	if errors.Is(err, sql.ErrNoRows) {
		return InvitationRow{}, ErrInvitationInvalid
	}
	if err != nil {
		return InvitationRow{}, err
	}
	if inv.Closed || !s.auth.now().Before(parseStamp(inv.ExpiresAt)) {
		return InvitationRow{}, ErrInvitationInvalid
	}
	return inv, nil
}

type InvitationInfo struct {
	WorkspaceName, InvitedByName, Email, RoleName string
	AccountExists                                 bool
}

// Info describes an open invitation for the page that asks to accept it.
func (s *InvitationService) Info(ctx context.Context, token string) (InvitationInfo, error) {
	inv, err := s.open(ctx, s.auth.db, token, false)
	if err != nil {
		return InvitationInfo{}, err
	}
	_, err = s.auth.repo.AccountByEmail(ctx, s.auth.db, inv.Email)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return InvitationInfo{}, err
	}
	return InvitationInfo{WorkspaceName: inv.WorkspaceName, InvitedByName: inv.InvitedByName,
		Email: inv.Email, RoleName: inv.RoleName, AccountExists: err == nil}, nil
}

type Accepted struct{ WorkspaceID, WorkspaceName, Email string }

// Accept joins the invitation's workspace. With userID (a bearer-authenticated
// caller) the account email must match; otherwise password proves the existing
// account or, when none exists, creates it with displayName.
func (s *InvitationService) Accept(ctx context.Context, token, userID, password, displayName string) (Accepted, error) {
	a := s.auth
	inv, err := s.open(ctx, a.db, token, false)
	if err != nil {
		return Accepted{}, err
	}
	var hash string // set only when a new account is created
	if userID != "" {
		email, err := s.repo.AccountEmail(ctx, a.db, userID)
		if err != nil {
			return Accepted{}, err
		}
		if email != inv.Email {
			return Accepted{}, ErrForbidden
		}
	} else {
		acc, err := a.repo.AccountByEmail(ctx, a.db, inv.Email)
		switch {
		case err == nil:
			if !auth.VerifyPassword(acc.PasswordHash, password) {
				return Accepted{}, ErrInvalidCredentials
			}
			userID = acc.UserID
		case errors.Is(err, sql.ErrNoRows):
			if displayName, err = validDisplayName(displayName); err != nil {
				return Accepted{}, err
			}
			if err = validPassword(password); err != nil {
				return Accepted{}, err
			}
			if hash, err = auth.HashPassword(password); err != nil {
				return Accepted{}, err
			}
		default:
			return Accepted{}, err
		}
	}

	err = database.WithTx(ctx, a.db, func(tx *sql.Tx) error {
		// Re-read under lock so two accepts cannot both succeed.
		inv, err = s.open(ctx, tx, token, true)
		if err != nil {
			return err
		}
		if _, err := a.roles.Get(ctx, tx, inv.WorkspaceID, inv.RoleID); errors.Is(err, sql.ErrNoRows) {
			return ErrInvitationInvalid
		} else if err != nil {
			return err
		}
		now := a.stamp(a.now())
		if hash != "" {
			reg, err := a.createAccount(ctx, tx, inv.Email, hash, displayName)
			if err != nil {
				return err
			}
			userID = reg.UserID
		}
		mid, left, err := s.repo.MembershipOf(ctx, tx, inv.WorkspaceID, userID)
		switch {
		case errors.Is(err, sql.ErrNoRows):
			err = a.sessions.InsertMembership(ctx, tx, model.NewID(), inv.WorkspaceID, userID, inv.RoleID, now)
		case err != nil:
		case !left:
			err = fmt.Errorf("%w: already a member", ErrConflict)
		default:
			err = s.repo.Reactivate(ctx, tx, mid, inv.RoleID, now)
		}
		if err != nil {
			return err
		}
		return s.repo.MarkAccepted(ctx, tx, inv.ID, now)
	})
	if database.IsUniqueViolation(err) { // account created concurrently
		return Accepted{}, ErrEmailTaken
	}
	if err != nil {
		return Accepted{}, err
	}
	return Accepted{WorkspaceID: inv.WorkspaceID, WorkspaceName: inv.WorkspaceName, Email: inv.Email}, nil
}
