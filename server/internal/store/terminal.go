package store

import (
	"context"
	"time"
)

// TerminalSession, canlı terminal oturumunun kaydıdır.
type TerminalSession struct {
	ID        string     `json:"id"`
	MachineID string     `json:"machine_id"`
	Hostname  string     `json:"hostname"`
	UserID    string     `json:"-"`
	Username  string     `json:"username"`
	Shell     string     `json:"shell"`
	StartedAt time.Time  `json:"started_at"`
	EndedAt   *time.Time `json:"ended_at"`
	ExitCode  *int32     `json:"exit_code"`
	Error     string     `json:"error"`
	Truncated bool       `json:"truncated"`
	Size      int        `json:"size"`
	OU        string     `json:"-"`
}

// CreateTerminalSession, oturum başlarken kaydı açar.
func (s *Store) CreateTerminalSession(ctx context.Context, t TerminalSession) error {
	_, err := s.pool.Exec(ctx, `INSERT INTO terminal_sessions (id, machine_id, hostname, user_id, username, shell, started_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7)`, t.ID, t.MachineID, t.Hostname, nullableUUID(t.UserID), t.Username, t.Shell, t.StartedAt)
	return err
}

// SaveTerminalTranscript, oturumun çıktısını ve (bittiyse) sonucunu yazar.
func (s *Store) SaveTerminalTranscript(ctx context.Context, t TerminalSession, transcript []byte) error {
	if transcript == nil {
		transcript = []byte{}
	}
	_, err := s.pool.Exec(ctx, `UPDATE terminal_sessions SET transcript = $2, truncated = $3, ended_at = $4, exit_code = $5, error = $6
		WHERE id = $1`, t.ID, transcript, t.Truncated, t.EndedAt, t.ExitCode, t.Error)
	return err
}

// ListTerminalSessions, oturumları yeniden eskiye döner (kullanıcı kapsamına göre).
func (s *Store) ListTerminalSessions(ctx context.Context, machineID string, scope []string, limit int) ([]TerminalSession, error) {
	args := []any{machineID, limit}
	cond := ""
	if c := scopeCond("m.ad_ou", scope, func(v any) string { args = append(args, v); return "$3" }); c != "" {
		cond = " AND " + c
	}
	rows, err := s.pool.Query(ctx, `
		SELECT t.id, t.machine_id, t.hostname, t.username, t.shell, t.started_at, t.ended_at, t.exit_code, t.error, t.truncated,
		       length(t.transcript)
		FROM terminal_sessions t JOIN machines m ON m.id = t.machine_id
		WHERE ($1 = '' OR t.machine_id::text = $1)`+cond+` ORDER BY t.started_at DESC LIMIT $2`, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []TerminalSession{}
	for rows.Next() {
		var t TerminalSession
		if err := rows.Scan(&t.ID, &t.MachineID, &t.Hostname, &t.Username, &t.Shell, &t.StartedAt, &t.EndedAt, &t.ExitCode,
			&t.Error, &t.Truncated, &t.Size); err != nil {
			return nil, err
		}
		out = append(out, t)
	}
	return out, rows.Err()
}

// TerminalTranscript, oturumun çıktısını ve makinenin OU'sunu (kapsam denetimi için) döner.
func (s *Store) TerminalTranscript(ctx context.Context, id string) (*TerminalSession, []byte, error) {
	var t TerminalSession
	var b []byte
	err := s.pool.QueryRow(ctx, `SELECT t.id, t.machine_id, t.hostname, t.username, t.shell, t.started_at, m.ad_ou, t.transcript
		FROM terminal_sessions t JOIN machines m ON m.id = t.machine_id WHERE t.id = $1`, id).
		Scan(&t.ID, &t.MachineID, &t.Hostname, &t.Username, &t.Shell, &t.StartedAt, &t.OU, &b)
	if err != nil {
		return nil, nil, notFound(err)
	}
	return &t, b, nil
}

// PruneTerminalSessions, eski kayıtları siler ve sunucu kapanırken yarıda kalan oturumları kapatır.
func (s *Store) PruneTerminalSessions(ctx context.Context, before, stale time.Time) error {
	if _, err := s.pool.Exec(ctx, `DELETE FROM terminal_sessions WHERE started_at < $1`, before); err != nil {
		return err
	}
	_, err := s.pool.Exec(ctx, `UPDATE terminal_sessions SET ended_at = $1, error = 'sunucu oturum sürerken yeniden başladı'
		WHERE ended_at IS NULL AND started_at < $1`, stale)
	return err
}
