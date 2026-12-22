package config

import "testing"

func TestLoadServer(t *testing.T) {
	keys := []string{"DATABASE_URL", "SERVER_ADDR", "PUBLIC_URL", "MAIL_MODE", "SMTP_HOST", "SMTP_PORT",
		"SMTP_USER", "SMTP_PASSWORD", "SMTP_FROM", "TRUST_PROXY"}
	tests := []struct {
		name    string
		env     map[string]string
		wantErr bool
		check   func(t *testing.T, c ServerConfig)
	}{
		{"defaults", map[string]string{"DATABASE_URL": "postgres://x", "PUBLIC_URL": "https://a.test/"}, false,
			func(t *testing.T, c ServerConfig) {
				if c.Addr != ":8081" || c.MailMode != "log" || c.PublicURL != "https://a.test" || c.TrustProxy {
					t.Errorf("got %+v", c)
				}
			}},
		{"no database", map[string]string{"PUBLIC_URL": "https://a.test"}, true, nil},
		{"no public url", map[string]string{"DATABASE_URL": "postgres://x"}, true, nil},
		{"bad mode", map[string]string{"DATABASE_URL": "x", "PUBLIC_URL": "y", "MAIL_MODE": "pigeon"}, true, nil},
		{"smtp without host", map[string]string{"DATABASE_URL": "x", "PUBLIC_URL": "y", "MAIL_MODE": "smtp"}, true, nil},
		{"smtp ok", map[string]string{"DATABASE_URL": "x", "PUBLIC_URL": "y", "MAIL_MODE": "smtp",
			"SMTP_HOST": "h", "SMTP_FROM": "f@x", "TRUST_PROXY": "1"}, false,
			func(t *testing.T, c ServerConfig) {
				if c.SMTPPort != "587" || !c.TrustProxy {
					t.Errorf("got %+v", c)
				}
			}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Chdir(realDir(t))
			for _, k := range keys {
				t.Setenv(k, "")
			}
			for k, v := range tt.env {
				t.Setenv(k, v)
			}
			c, err := LoadServer()
			if (err != nil) != tt.wantErr {
				t.Fatalf("err = %v, wantErr %v", err, tt.wantErr)
			}
			if tt.check != nil {
				tt.check(t, c)
			}
		})
	}
}
