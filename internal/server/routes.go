package server

import "github.com/go-chi/chi/v5"

func (s *Server) extraRoutes(r chi.Router) {
	r.Get("/stats/summary", s.statsSummary)
	r.Get("/stats/series", s.statsSeries)
	r.Get("/stats/bunks", s.statsBunks)

	r.Post("/receipts", s.uploadReceipt)
	r.Post("/receipts/parse-text", s.parseText)
	r.Get("/receipts/{id}/image", s.receiptImage(false))
	r.Get("/receipts/{id}/thumb", s.receiptImage(true))

	r.Get("/reminders", s.listReminders)
	r.Post("/import/fuelio", s.importFuelio)
	r.Get("/export/fuelio", s.exportFuelio)
	r.Get("/export/json", s.exportJSON)
}

func (s *Server) receiptExists(id string) bool {
	var one int
	return s.db.QueryRow(`SELECT 1 FROM receipts WHERE id=? AND deleted_at IS NULL`, id).Scan(&one) == nil
}
