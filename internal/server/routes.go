package server

import "github.com/go-chi/chi/v5"

// extraRoutes: stats, receipts, import/export (added in later phases).
func (s *Server) extraRoutes(r chi.Router) {}

func (s *Server) receiptExists(id string) bool {
	var one int
	return s.db.QueryRow(`SELECT 1 FROM receipts WHERE id=? AND deleted_at IS NULL`, id).Scan(&one) == nil
}
