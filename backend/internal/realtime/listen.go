package realtime

import (
	"context"
	"log/slog"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
)

const channel = "yap_changes"

// Listen publishes every "workspace:seq" notification of the yap_changes
// channel to the hub until ctx is done. It owns one dedicated connection and
// reconnects after errors.
func Listen(ctx context.Context, dsn string, hub *Hub) {
	for ctx.Err() == nil {
		if err := listenOnce(ctx, dsn, hub); err != nil && ctx.Err() == nil {
			slog.Error("listen for changes", "error", err)
		}
		select {
		case <-ctx.Done():
		case <-time.After(2 * time.Second):
		}
	}
}

func listenOnce(ctx context.Context, dsn string, hub *Hub) error {
	conn, err := pgx.Connect(ctx, dsn)
	if err != nil {
		return err
	}
	defer conn.Close(context.Background())
	if _, err := conn.Exec(ctx, "LISTEN "+channel); err != nil {
		return err
	}
	for {
		n, err := conn.WaitForNotification(ctx)
		if err != nil {
			return err
		}
		i := strings.LastIndexByte(n.Payload, ':')
		if i < 0 {
			continue
		}
		seq, err := strconv.ParseInt(n.Payload[i+1:], 10, 64)
		if err != nil {
			continue
		}
		hub.Publish(Event{WorkspaceID: n.Payload[:i], Seq: seq})
	}
}
