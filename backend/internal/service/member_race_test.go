package service

import (
	"context"
	"errors"
	"testing"

	"github.com/emre-tiryaki/YAP/backend/internal/model"
)

// Two owners demote each other at the same time: READ COMMITTED must not let
// both pass the "another owner is left" check.
func TestLastOwnerRacePostgres(t *testing.T) {
	rp := pgRepos(t)
	ctx := context.Background()
	for round := 0; round < 5; round++ {
		e := newAccessEnv(t, rp)
		a := e.member(t, e.roles[model.RoleOwner])
		b := e.member(t, e.roles[model.RoleOwner])
		admin := e.roles[model.RoleAdmin]
		errs := make(chan error, 2)
		start := make(chan struct{})
		for _, s := range []model.Session{a, b} {
			go func() {
				<-start
				_, err := e.members.UpdateRole(ctx, s, s.MembershipID, admin)
				errs <- err
			}()
		}
		close(start)
		var ok, last int
		for i := 0; i < 2; i++ {
			switch err := <-errs; {
			case err == nil:
				ok++
			case errors.Is(err, ErrLastOwner):
				last++
			default:
				t.Fatalf("unexpected error: %v", err)
			}
		}
		if ok != 1 || last != 1 {
			t.Fatalf("round %d: %d succeeded, %d got ErrLastOwner; want exactly one of each", round, ok, last)
		}
	}
}
