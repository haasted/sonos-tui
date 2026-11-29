package store

import (
	"context"
	"database/sql"
	"fmt"
)

// MusicService is one of the household's linked music services, with the
// household's account on it.
type MusicService struct {
	Service       int // the service type, such as 52231 for Apple Music
	Account       int
	Name          string
	IntegrationID string
}

// MusicServices is the handle on the music_service table.
type MusicServices struct {
	db *sql.DB
}

// MusicServices returns the handle on the household's music services.
func (s *Store) MusicServices() *MusicServices {
	return &MusicServices{db: s.db}
}

// List reads the services in the order they were stored.
func (m *MusicServices) List(ctx context.Context) ([]MusicService, error) {
	rows, err := m.db.QueryContext(ctx,
		`SELECT service, account, name, integration_id FROM music_service ORDER BY position`)
	if err != nil {
		return nil, fmt.Errorf("reading the music services: %w", err)
	}
	defer rows.Close()
	var out []MusicService
	for rows.Next() {
		var s MusicService
		if err := rows.Scan(&s.Service, &s.Account, &s.Name, &s.IntegrationID); err != nil {
			return nil, fmt.Errorf("reading a music service: %w", err)
		}
		out = append(out, s)
	}
	return out, rows.Err()
}

// Replace stores services in place of all stored before, in one transaction,
// keeping their order.
func (m *MusicServices) Replace(ctx context.Context, services []MusicService) error {
	tx, err := m.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err := tx.ExecContext(ctx, `DELETE FROM music_service`); err != nil {
		return fmt.Errorf("replacing the music services: %w", err)
	}
	for i, s := range services {
		if _, err := tx.ExecContext(ctx,
			`INSERT INTO music_service (service, account, name, integration_id, position) VALUES (?, ?, ?, ?, ?)`,
			s.Service, s.Account, s.Name, s.IntegrationID, i); err != nil {
			return fmt.Errorf("storing music service %d: %w", s.Service, err)
		}
	}
	return tx.Commit()
}
