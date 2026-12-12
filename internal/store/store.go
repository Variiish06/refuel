// Package store owns the SQLite database: opening it, migrations, and plain row access.
// Derived numbers (distance, km/L, cost/km, baseline) are never stored: see package mileage.
package store

import (
	"database/sql"
	"fmt"
	"os"
	"path/filepath"
	"time"

	_ "modernc.org/sqlite"
)

type DB struct {
	*sql.DB
	Dir string
}

// Open opens (and creates) dir/refuel.db in WAL mode with one connection.
func Open(dir string) (*DB, error) {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, err
	}
	dsn := "file:" + filepath.Join(dir, "refuel.db") +
		"?_pragma=journal_mode(WAL)&_pragma=busy_timeout(5000)&_pragma=foreign_keys(ON)" +
		"&_pragma=synchronous(NORMAL)&_pragma=cache_size(-2000)&_txlock=immediate"
	db, err := sql.Open("sqlite", dsn)
	if err != nil {
		return nil, err
	}
	// Single user: one connection keeps RAM flat and writes serialised.
	db.SetMaxOpenConns(1)
	db.SetConnMaxIdleTime(0)
	if err := db.Ping(); err != nil {
		return nil, err
	}
	s := &DB{DB: db, Dir: dir}
	if err := s.migrate(); err != nil {
		return nil, fmt.Errorf("migrate: %w", err)
	}
	return s, nil
}

var migrations = []string{
	// 1: initial schema
	`
CREATE TABLE vehicles (
  id TEXT PRIMARY KEY,
  name TEXT NOT NULL,
  type TEXT NOT NULL DEFAULT 'car' CHECK (type IN ('car','bike','scooter')),
  make TEXT NOT NULL DEFAULT '',
  model TEXT NOT NULL DEFAULT '',
  year INTEGER,
  fuel_type TEXT NOT NULL DEFAULT 'petrol',
  tank_capacity_l REAL,
  baseline_kmpl_city REAL,
  baseline_kmpl_highway REAL,
  baseline_kmpl_mixed REAL,
  is_primary INTEGER NOT NULL DEFAULT 0,
  owner TEXT NOT NULL,
  created_at TEXT NOT NULL,
  updated_at TEXT NOT NULL,
  deleted_at TEXT
);
CREATE TABLE stations (
  id TEXT PRIMARY KEY,
  name TEXT NOT NULL,
  brand TEXT NOT NULL DEFAULT 'OTHER' CHECK (brand IN ('IOCL','BPCL','HPCL','SHELL','JIO_BP','NAYARA','OTHER')),
  area TEXT NOT NULL DEFAULT '',
  notes TEXT NOT NULL DEFAULT '',
  created_at TEXT NOT NULL,
  updated_at TEXT NOT NULL,
  deleted_at TEXT
);
CREATE TABLE receipts (
  id TEXT PRIMARY KEY,
  path TEXT NOT NULL,
  thumb_path TEXT NOT NULL,
  width INTEGER NOT NULL DEFAULT 0,
  height INTEGER NOT NULL DEFAULT 0,
  bytes INTEGER NOT NULL DEFAULT 0,
  ocr_text TEXT NOT NULL DEFAULT '',
  ocr_fields TEXT NOT NULL DEFAULT '{}',
  ocr_confidence TEXT NOT NULL DEFAULT '',
  created_at TEXT NOT NULL,
  updated_at TEXT NOT NULL,
  deleted_at TEXT
);
CREATE TABLE fillups (
  id TEXT PRIMARY KEY,
  vehicle_id TEXT NOT NULL REFERENCES vehicles(id),
  filled_at TEXT NOT NULL,
  odometer_km REAL NOT NULL,
  volume_l REAL NOT NULL,
  price_per_l REAL NOT NULL,
  total_cost REAL NOT NULL,
  fill_type TEXT NOT NULL DEFAULT 'full' CHECK (fill_type IN ('full','partial')),
  missed_previous INTEGER NOT NULL DEFAULT 0,
  fuel_grade TEXT NOT NULL DEFAULT '',
  station_id TEXT REFERENCES stations(id),
  driving_mode TEXT NOT NULL DEFAULT 'mixed' CHECK (driving_mode IN ('city','highway','mixed')),
  density REAL,
  receipt_id TEXT REFERENCES receipts(id),
  notes TEXT NOT NULL DEFAULT '',
  created_at TEXT NOT NULL,
  updated_at TEXT NOT NULL,
  deleted_at TEXT
);
CREATE INDEX fillups_vehicle_odo ON fillups(vehicle_id, odometer_km);
CREATE TABLE expenses (
  id TEXT PRIMARY KEY,
  vehicle_id TEXT NOT NULL REFERENCES vehicles(id),
  category TEXT NOT NULL CHECK (category IN ('service','tyres','insurance','puc','fastag','repairs','other')),
  cost REAL NOT NULL DEFAULT 0,
  spent_on TEXT NOT NULL,
  odometer_km REAL,
  next_due_date TEXT,
  next_due_km REAL,
  receipt_id TEXT REFERENCES receipts(id),
  notes TEXT NOT NULL DEFAULT '',
  created_at TEXT NOT NULL,
  updated_at TEXT NOT NULL,
  deleted_at TEXT
);
CREATE INDEX expenses_vehicle ON expenses(vehicle_id, spent_on);
CREATE TABLE settings (
  key TEXT PRIMARY KEY,
  value TEXT NOT NULL,
  id TEXT,
  created_at TEXT NOT NULL,
  updated_at TEXT NOT NULL,
  deleted_at TEXT
);
`,
}

func (s *DB) migrate() error {
	if _, err := s.Exec(`CREATE TABLE IF NOT EXISTS schema_version (v INTEGER NOT NULL)`); err != nil {
		return err
	}
	var v int
	if err := s.QueryRow(`SELECT COALESCE(MAX(v),0) FROM schema_version`).Scan(&v); err != nil {
		return err
	}
	for i := v; i < len(migrations); i++ {
		tx, err := s.Begin()
		if err != nil {
			return err
		}
		if _, err := tx.Exec(migrations[i]); err != nil {
			tx.Rollback()
			return fmt.Errorf("migration %d: %w", i+1, err)
		}
		if _, err := tx.Exec(`INSERT INTO schema_version(v) VALUES (?)`, i+1); err != nil {
			tx.Rollback()
			return err
		}
		if err := tx.Commit(); err != nil {
			return err
		}
	}
	return nil
}

// Now is the timestamp format used everywhere: RFC 3339 in UTC, second precision.
func Now() string { return time.Now().UTC().Format(time.RFC3339) }
