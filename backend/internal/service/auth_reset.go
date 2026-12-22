package service

import (
	"context"
	"database/sql"
	"errors"
	"log/slog"
	"strings"

	"github.com/emre-tiryaki/YAP/backend/internal/auth"
	"github.com/emre-tiryaki/YAP/backend/internal/database"
)

// RequestPasswordReset mails a reset link when the account exists. It returns
// nil either way (and swallows mail errors) so callers cannot probe for emails.
func (s *AuthService) RequestPasswordReset(ctx context.Context, email string) error {
	email = strings.ToLower(strings.TrimSpace(email))
	acc, err := s.repo.AccountByEmail(ctx, s.db, email)
	if errors.Is(err, sql.ErrNoRows) {
		return nil
	}
	if err != nil {
		slog.Error("password reset lookup", "error", err)
		return nil
	}
	plain, hash := auth.NewToken()
	if err := s.repo.InsertPasswordReset(ctx, s.db, hash, acc.UserID, s.stamp(s.now().Add(resetTTL))); err != nil {
		slog.Error("password reset insert", "error", err)
		return nil
	}
	body := "Someone asked to reset your YAP password. Open this link within one hour to choose a new one:\n\n" +
		s.publicURL + "/reset/" + plain + "\n\nIf this was not you, ignore this email."
	if err := s.mail.Send(ctx, email, "Reset your YAP password", body); err != nil {
		slog.Error("password reset mail", "error", err)
	}
	return nil
}

// ConfirmPasswordReset sets a new password, burns the token and signs the user
// out everywhere. ErrResetInvalid for an unknown, used or expired token.
func (s *AuthService) ConfirmPasswordReset(ctx context.Context, token, newPassword string) error {
	if err := validPassword(newPassword); err != nil {
		return err
	}
	tokenHash := auth.HashToken(token)
	return database.WithTx(ctx, s.db, func(tx *sql.Tx) error {
		now := s.now()
		r, err := s.repo.PasswordResetByHash(ctx, tx, tokenHash)
		if errors.Is(err, sql.ErrNoRows) {
			return ErrResetInvalid
		}
		if err != nil {
			return err
		}
		if r.Used || !now.Before(parseStamp(r.ExpiresAt)) {
			return ErrResetInvalid
		}
		// Hash only for a valid token: each hash costs ~19 MiB, so garbage tokens must not reach it.
		hash, err := auth.HashPassword(newPassword)
		if err != nil {
			return err
		}
		if err := s.repo.SetPasswordHash(ctx, tx, r.UserID, hash); err != nil {
			return err
		}
		if err := s.repo.MarkResetUsed(ctx, tx, tokenHash, s.stamp(now)); err != nil {
			return err
		}
		return s.repo.RevokeAllDeviceTokens(ctx, tx, r.UserID, s.stamp(now))
	})
}
