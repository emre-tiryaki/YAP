package auth

import (
	"strings"
	"sync"
	"testing"
)

func TestPassword(t *testing.T) {
	h, err := HashPassword("correct horse")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(h, "$argon2id$v=19$m=19456,t=2,p=1$") {
		t.Fatalf("hash = %q", h)
	}
	h2, _ := HashPassword("correct horse")
	if h == h2 {
		t.Error("salt not random")
	}
	tests := []struct {
		name, hash, pw string
		want           bool
	}{
		{"match", h, "correct horse", true},
		{"wrong", h, "wrong", false},
		{"empty hash", "", "x", false},
		{"garbage", "$argon2id$v=19$m=1$x", "x", false},
		{"other algo", strings.Replace(h, "argon2id", "argon2i", 1), "correct horse", false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := VerifyPassword(tt.hash, tt.pw); got != tt.want {
				t.Errorf("VerifyPassword = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestPasswordParallel(t *testing.T) {
	var wg sync.WaitGroup
	for i := 0; i < 12; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			h, err := HashPassword("parallel password")
			if err != nil || !VerifyPassword(h, "parallel password") {
				t.Error("hash/verify failed under parallel load")
			}
		}()
	}
	wg.Wait()
}

func TestToken(t *testing.T) {
	p1, h1 := NewToken()
	p2, _ := NewToken()
	if p1 == p2 || len(p1) != 43 {
		t.Errorf("tokens %q %q", p1, p2)
	}
	if HashToken(p1) != h1 || len(h1) != 64 {
		t.Errorf("hash = %q", h1)
	}
}
