package server

import (
	"context"
	"log"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

const keepBackups = 14

// StartBackground runs housekeeping 1 minute after start and then every 6 hours:
// a daily VACUUM INTO backup, purging unattached receipts (7 days) and Trash (30 days),
// and reminder notifications. All cheap; nothing runs in between.
func (s *Server) StartBackground(ctx context.Context) {
	go func() {
		t := time.NewTimer(time.Minute)
		defer t.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-t.C:
			}
			s.housekeeping(ctx)
			t.Reset(6 * time.Hour)
		}
	}()
}

func (s *Server) housekeeping(ctx context.Context) {
	if err := s.dailyBackup(); err != nil {
		log.Printf("backup: %v", err)
	}
	if n, err := s.purgeTrash(); err != nil {
		log.Printf("trash purge: %v", err)
	} else if n > 0 {
		log.Printf("trash purge: %d rows", n)
	}
	if n, err := s.purgeReceipts(); err != nil {
		log.Printf("receipt purge: %v", err)
	} else if n > 0 {
		log.Printf("receipt purge: %d unattached", n)
	}
	s.notifyReminders(ctx)
}

// dailyBackup writes /data/backups/refuel-YYYY-MM-DD.db once per IST day (VACUUM INTO is a
// consistent snapshot while the app runs) and keeps the newest 14.
func (s *Server) dailyBackup() error {
	dir := filepath.Join(s.cfg.DataDir, "backups")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	name := filepath.Join(dir, "refuel-"+time.Now().In(ist).Format("2006-01-02")+".db")
	if _, err := os.Stat(name); err == nil {
		return nil
	}
	if _, err := s.db.Exec(`VACUUM INTO ?`, name); err != nil {
		return err
	}
	entries, _ := os.ReadDir(dir)
	var files []string
	for _, e := range entries {
		if strings.HasPrefix(e.Name(), "refuel-") && strings.HasSuffix(e.Name(), ".db") {
			files = append(files, e.Name())
		}
	}
	sort.Strings(files)
	for len(files) > keepBackups {
		os.Remove(filepath.Join(dir, files[0]))
		files = files[1:]
	}
	return nil
}

// purgeTrash hard-deletes rows soft-deleted more than 30 days ago. Children first, so
// foreign keys hold: fill-ups/expenses of purged vehicles go with them; fill-ups that
// pointed at a purged bunk just lose the bunk.
func (s *Server) purgeTrash() (int64, error) {
	cutoff := time.Now().UTC().AddDate(0, 0, -trashDays).Format(time.RFC3339)
	tx, err := s.db.Begin()
	if err != nil {
		return 0, err
	}
	defer tx.Rollback()
	var total int64
	steps := []struct {
		q    string
		args []any
	}{
		{`DELETE FROM fillups WHERE (deleted_at IS NOT NULL AND deleted_at < ?) OR vehicle_id IN (SELECT id FROM vehicles WHERE deleted_at IS NOT NULL AND deleted_at < ?)`, []any{cutoff, cutoff}},
		{`DELETE FROM expenses WHERE (deleted_at IS NOT NULL AND deleted_at < ?) OR vehicle_id IN (SELECT id FROM vehicles WHERE deleted_at IS NOT NULL AND deleted_at < ?)`, []any{cutoff, cutoff}},
		{`DELETE FROM vehicles WHERE deleted_at IS NOT NULL AND deleted_at < ?`, []any{cutoff}},
		{`UPDATE fillups SET station_id=NULL WHERE station_id IN (SELECT id FROM stations WHERE deleted_at IS NOT NULL AND deleted_at < ?)`, []any{cutoff}},
		{`DELETE FROM stations WHERE deleted_at IS NOT NULL AND deleted_at < ?`, []any{cutoff}},
	}
	for i, st := range steps {
		res, err := tx.Exec(st.q, st.args...)
		if err != nil {
			return 0, err
		}
		if i != 3 {
			n, _ := res.RowsAffected()
			total += n
		}
	}
	// Receipts of purged rows are now unattached and old: purgeReceipts removes them.
	return total, tx.Commit()
}

// notifyReminders is filled in Phase 6.
func (s *Server) notifyReminders(ctx context.Context) {}
