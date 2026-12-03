package server

import (
	"context"
	"fmt"
	"log/slog"
)

func (s *Server) SweepOpencodeSessions(ctx context.Context) (string, error) {
	return s.sweepOpencodeSessions(ctx, false)
}

func (s *Server) sweepOpencodeSessions(ctx context.Context, squiresOnly bool) (string, error) {
	rows, err := s.store.UnreachableOpencodeSessions(ctx)
	if err != nil {
		return "", err
	}
	if len(rows) == 0 {
		return "no unreachable sessions", nil
	}

	deleted := 0
	for _, row := range rows {
		if squiresOnly && row.Agent != "squire" {
			continue
		}
		if row.Agent == "squire" {
			s.squireMu.Lock()
			active := false
			for _, job := range s.squires {
				if job.session == row.SessionID {
					active = true
					break
				}
			}
			s.squireMu.Unlock()
			if active {
				continue
			}
			if err := s.oc.WithContext(ctx).Abort(row.SessionID); err != nil {
				slog.Warn("squire: interrupt abandoned session", "session", row.SessionID, "err", err)
			}
		}
		if err := s.oc.WithContext(ctx).DeleteSession(row.SessionID); err != nil {
			slog.Warn("sessions: delete failed", "session_id", row.SessionID, "err", err)
			continue
		}
		if err := s.store.ForgetOpencodeSession(ctx, row.SessionID); err != nil {
			slog.Error("sessions: forget failed", "session_id", row.SessionID, "err", err)
			continue
		}
		slog.Info("sessions: deleted unreachable session",
			"session_id", row.SessionID, "owner", row.Owner, "repo", row.Repo,
			"pr", row.PrNumber, "agent", row.Agent)
		deleted++
	}
	return fmt.Sprintf("deleted %d of %d unreachable sessions", deleted, len(rows)), nil
}
