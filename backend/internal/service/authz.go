package service

import (
	"slices"

	"github.com/emre-tiryaki/YAP/backend/internal/model"
)

// require returns ErrForbidden unless the session's role is owner or holds perm.
func require(s model.Session, perm string) error {
	if s.RoleKey == model.RoleOwner || slices.Contains(s.Permissions, perm) {
		return nil
	}
	return ErrForbidden
}
