package biz

import (
	"context"
	"errors"
	"sort"
	"strings"
	"time"
)

// SessionService is the unified session lifecycle service for both legacy
// tracked sessions and Hydra SSO sessions.
type SessionService struct {
	repo  SessionRepository
	hydra HydraClient
	cache *introspectionCache
}

func newSessionService(repo SessionRepository, hydra HydraClient, cache *introspectionCache) *SessionService {
	return &SessionService{repo: repo, hydra: hydra, cache: cache}
}

func normalizeSessionSource(source string) string {
	switch strings.ToLower(strings.TrimSpace(source)) {
	case SessionSourceHydra:
		return SessionSourceHydra
	default:
		return SessionSourceLegacy
	}
}

// List returns active sessions for a user from both sources, marks the current
// session, and sorts newest first.
func (s *SessionService) List(ctx context.Context, userID, currentSessionID string, now time.Time) ([]Session, error) {
	if s == nil || s.repo == nil {
		return []Session{}, nil
	}
	sessions, err := s.repo.ListSessions(ctx, userID)
	if err != nil {
		return nil, err
	}
	out := make([]Session, 0, len(sessions))
	for _, session := range sessions {
		if !session.Active(now) {
			continue
		}
		session.Source = normalizeSessionSource(session.Source)
		session.Current = session.ID == currentSessionID
		out = append(out, session)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].CreatedAt.After(out[j].CreatedAt) })
	return out, nil
}

// RevokeOne revokes a single session owned by userID, removes its Hydra login
// session when mapped, and invalidates introspection cache entries for it.
func (s *SessionService) RevokeOne(ctx context.Context, userID, sessionID string, now time.Time) (bool, error) {
	if s == nil || s.repo == nil {
		return false, ErrSessionNotFound
	}
	existing, err := s.repo.GetSession(ctx, sessionID)
	if err != nil {
		if errors.Is(err, ErrSessionNotFound) {
			return false, ErrSessionNotFound
		}
		return false, err
	}
	if existing == nil || existing.UserID != userID {
		return false, ErrSessionNotFound
	}
	revoked, err := s.repo.RevokeSession(ctx, userID, sessionID, now)
	if err != nil {
		return false, err
	}
	if !revoked {
		return false, nil
	}
	if s.cache != nil {
		s.cache.purgeSession(sessionID)
	}
	if s.hydra != nil && strings.TrimSpace(existing.HydraSessionID) != "" {
		if err := s.hydra.DeleteLoginSessionByID(ctx, existing.HydraSessionID); err != nil {
			return true, err
		}
	}
	return true, nil
}

// RevokeAll revokes all sessions for userID except keepSessionID. Legacy rows
// are revoked locally; Hydra login sessions are revoked by sid individually
// when keeping the current session, or by subject (plus all consent sessions)
// when revoking everything.
func (s *SessionService) RevokeAll(ctx context.Context, userID, keepSessionID string, now time.Time) (int, error) {
	if s == nil {
		return 0, nil
	}
	var hydraSIDs []string
	if s.repo != nil {
		if sessions, err := s.repo.ListSessions(ctx, userID); err == nil {
			for _, session := range sessions {
				if session.RevokedAt != nil {
					continue
				}
				if keepSessionID != "" && session.ID == keepSessionID {
					continue
				}
				if strings.TrimSpace(session.HydraSessionID) != "" {
					hydraSIDs = append(hydraSIDs, strings.TrimSpace(session.HydraSessionID))
				}
			}
		}
	}
	count := 0
	if s.repo != nil {
		n, err := s.repo.RevokeAllSessions(ctx, userID, keepSessionID, now)
		if err != nil {
			return 0, err
		}
		count = n
	}
	if s.cache != nil {
		s.cache.purgeUser(userID, keepSessionID)
	}
	if s.hydra == nil {
		return count, nil
	}
	if keepSessionID == "" {
		if err := s.hydra.DeleteLoginSessions(ctx, userID); err != nil {
			return count, err
		}
		if deleter, ok := s.hydra.(ConsentSessionDeleter); ok {
			if err := deleter.DeleteConsentSessions(ctx, userID); err != nil {
				return count, err
			}
		}
		return count, nil
	}
	for _, sid := range hydraSIDs {
		if err := s.hydra.DeleteLoginSessionByID(ctx, sid); err != nil {
			return count, err
		}
	}
	return count, nil
}
