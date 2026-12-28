package db

import "fmt"

type Source struct {
	Kind     string `json:"kind"`
	ID       string `json:"id"`
	Title    string `json:"title"`
	Subtitle string `json:"subtitle"`
	CoverURL string `json:"coverURL"`
}

const sourcesKept = 50

func (d *DB) RecordSource(s Source) error {
	if s.Kind == "" || s.ID == "" {
		return fmt.Errorf("record source: no kind or id")
	}
	_, err := d.Exec(`INSERT INTO recent_sources (kind, id, title, subtitle, cover_url, played_at)
		VALUES (?, ?, ?, ?, ?, strftime('%Y-%m-%dT%H:%M:%fZ', 'now'))
		ON CONFLICT (kind, id) DO UPDATE SET title = excluded.title, subtitle = excluded.subtitle,
			cover_url = excluded.cover_url, played_at = excluded.played_at`,
		s.Kind, s.ID, s.Title, s.Subtitle, s.CoverURL)
	if err != nil {
		return fmt.Errorf("record source: %w", err)
	}
	_, err = d.Exec(`DELETE FROM recent_sources WHERE rowid NOT IN
		(SELECT rowid FROM recent_sources ORDER BY played_at DESC LIMIT ?)`, sourcesKept)
	if err != nil {
		return fmt.Errorf("record source: trim: %w", err)
	}
	return nil
}

func (d *DB) LoadSources(limit int) ([]Source, error) {
	rows, err := d.Query(`SELECT kind, id, title, subtitle, cover_url FROM recent_sources
		ORDER BY played_at DESC LIMIT ?`, limit)
	if err != nil {
		return nil, fmt.Errorf("load sources: %w", err)
	}
	defer rows.Close()
	out := []Source{}
	for rows.Next() {
		var s Source
		if err := rows.Scan(&s.Kind, &s.ID, &s.Title, &s.Subtitle, &s.CoverURL); err != nil {
			return nil, fmt.Errorf("load sources: scan: %w", err)
		}
		out = append(out, s)
	}
	return out, rows.Err()
}
