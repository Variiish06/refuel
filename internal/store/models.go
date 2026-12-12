package store

import (
	"crypto/rand"
	"database/sql"
	"encoding/base32"
	"errors"
	"strings"
)

var ErrNotFound = errors.New("not found")

// NewID returns a 20-char random id (100 bits), URL- and filename-safe.
func NewID() string {
	b := make([]byte, 13)
	rand.Read(b)
	return strings.ToLower(base32.StdEncoding.WithPadding(base32.NoPadding).EncodeToString(b))[:20]
}

type Vehicle struct {
	ID                  string   `json:"id"`
	Name                string   `json:"name"`
	Type                string   `json:"type"`
	Make                string   `json:"make"`
	Model               string   `json:"model"`
	Year                *int     `json:"year"`
	FuelType            string   `json:"fuel_type"`
	TankCapacityL       *float64 `json:"tank_capacity_l"`
	BaselineKmplCity    *float64 `json:"baseline_kmpl_city"`
	BaselineKmplHighway *float64 `json:"baseline_kmpl_highway"`
	BaselineKmplMixed   *float64 `json:"baseline_kmpl_mixed"`
	IsPrimary           bool     `json:"is_primary"`
	Owner               string   `json:"owner"`
	CreatedAt           string   `json:"created_at"`
	UpdatedAt           string   `json:"updated_at"`
	DeletedAt           *string  `json:"deleted_at,omitempty"`
}

const vehicleCols = `id,name,type,make,model,year,fuel_type,tank_capacity_l,baseline_kmpl_city,baseline_kmpl_highway,baseline_kmpl_mixed,is_primary,owner,created_at,updated_at,deleted_at`

func scanVehicle(sc interface{ Scan(...any) error }) (Vehicle, error) {
	var v Vehicle
	err := sc.Scan(&v.ID, &v.Name, &v.Type, &v.Make, &v.Model, &v.Year, &v.FuelType, &v.TankCapacityL,
		&v.BaselineKmplCity, &v.BaselineKmplHighway, &v.BaselineKmplMixed, &v.IsPrimary, &v.Owner,
		&v.CreatedAt, &v.UpdatedAt, &v.DeletedAt)
	return v, err
}

func (s *DB) Vehicles(owner string, includeDeleted bool) ([]Vehicle, error) {
	q := `SELECT ` + vehicleCols + ` FROM vehicles WHERE owner=?`
	if !includeDeleted {
		q += ` AND deleted_at IS NULL`
	}
	q += ` ORDER BY is_primary DESC, created_at`
	rows, err := s.Query(q, owner)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Vehicle{}
	for rows.Next() {
		v, err := scanVehicle(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, v)
	}
	return out, rows.Err()
}

// Vehicle returns a live vehicle of this owner.
func (s *DB) Vehicle(owner, id string) (Vehicle, error) {
	v, err := scanVehicle(s.QueryRow(`SELECT `+vehicleCols+` FROM vehicles WHERE id=? AND owner=? AND deleted_at IS NULL`, id, owner))
	if errors.Is(err, sql.ErrNoRows) {
		return v, ErrNotFound
	}
	return v, err
}

// PrimaryVehicle returns the primary vehicle, else the oldest one.
func (s *DB) PrimaryVehicle(owner string) (Vehicle, error) {
	vs, err := s.Vehicles(owner, false)
	if err != nil {
		return Vehicle{}, err
	}
	if len(vs) == 0 {
		return Vehicle{}, ErrNotFound
	}
	return vs[0], nil
}

func (s *DB) SaveVehicle(v *Vehicle) error {
	now := Now()
	tx, err := s.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var n int
	tx.QueryRow(`SELECT COUNT(*) FROM vehicles WHERE owner=? AND deleted_at IS NULL AND id<>?`, v.Owner, v.ID).Scan(&n)
	if n == 0 {
		v.IsPrimary = true // the only vehicle is always primary
	}
	if v.IsPrimary {
		if _, err := tx.Exec(`UPDATE vehicles SET is_primary=0, updated_at=? WHERE owner=? AND is_primary=1 AND id<>?`, now, v.Owner, v.ID); err != nil {
			return err
		}
	}
	if v.ID == "" {
		v.ID, v.CreatedAt = NewID(), now
		v.UpdatedAt = now
		_, err = tx.Exec(`INSERT INTO vehicles(`+vehicleCols+`) VALUES (?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,NULL)`,
			v.ID, v.Name, v.Type, v.Make, v.Model, v.Year, v.FuelType, v.TankCapacityL, v.BaselineKmplCity,
			v.BaselineKmplHighway, v.BaselineKmplMixed, v.IsPrimary, v.Owner, v.CreatedAt, v.UpdatedAt)
	} else {
		v.UpdatedAt = now
		var res sql.Result
		res, err = tx.Exec(`UPDATE vehicles SET name=?,type=?,make=?,model=?,year=?,fuel_type=?,tank_capacity_l=?,
			baseline_kmpl_city=?,baseline_kmpl_highway=?,baseline_kmpl_mixed=?,is_primary=?,updated_at=?
			WHERE id=? AND owner=? AND deleted_at IS NULL`,
			v.Name, v.Type, v.Make, v.Model, v.Year, v.FuelType, v.TankCapacityL, v.BaselineKmplCity,
			v.BaselineKmplHighway, v.BaselineKmplMixed, v.IsPrimary, v.UpdatedAt, v.ID, v.Owner)
		if err == nil {
			if n, _ := res.RowsAffected(); n == 0 {
				return ErrNotFound
			}
		}
	}
	if err != nil {
		return err
	}
	return tx.Commit()
}

// ---- stations ----

type Station struct {
	ID        string  `json:"id"`
	Name      string  `json:"name"`
	Brand     string  `json:"brand"`
	Area      string  `json:"area"`
	Notes     string  `json:"notes"`
	CreatedAt string  `json:"created_at"`
	UpdatedAt string  `json:"updated_at"`
	DeletedAt *string `json:"deleted_at,omitempty"`
	LastUsed  *string `json:"last_used,omitempty"`
	Uses      int     `json:"uses"`
}

// Stations lists live stations, most recently used first, then by name.
func (s *DB) Stations() ([]Station, error) {
	rows, err := s.Query(`SELECT s.id,s.name,s.brand,s.area,s.notes,s.created_at,s.updated_at,
		MAX(f.filled_at), COUNT(f.id)
		FROM stations s LEFT JOIN fillups f ON f.station_id=s.id AND f.deleted_at IS NULL
		WHERE s.deleted_at IS NULL GROUP BY s.id
		ORDER BY MAX(f.filled_at) IS NULL, MAX(f.filled_at) DESC, s.created_at DESC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Station{}
	for rows.Next() {
		var st Station
		if err := rows.Scan(&st.ID, &st.Name, &st.Brand, &st.Area, &st.Notes, &st.CreatedAt, &st.UpdatedAt, &st.LastUsed, &st.Uses); err != nil {
			return nil, err
		}
		out = append(out, st)
	}
	return out, rows.Err()
}

func (s *DB) Station(id string) (Station, error) {
	var st Station
	err := s.QueryRow(`SELECT id,name,brand,area,notes,created_at,updated_at FROM stations WHERE id=? AND deleted_at IS NULL`, id).
		Scan(&st.ID, &st.Name, &st.Brand, &st.Area, &st.Notes, &st.CreatedAt, &st.UpdatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return st, ErrNotFound
	}
	return st, err
}

func (s *DB) SaveStation(st *Station) error {
	now := Now()
	if st.ID == "" {
		st.ID, st.CreatedAt, st.UpdatedAt = NewID(), now, now
		_, err := s.Exec(`INSERT INTO stations(id,name,brand,area,notes,created_at,updated_at) VALUES (?,?,?,?,?,?,?)`,
			st.ID, st.Name, st.Brand, st.Area, st.Notes, st.CreatedAt, st.UpdatedAt)
		return err
	}
	st.UpdatedAt = now
	res, err := s.Exec(`UPDATE stations SET name=?,brand=?,area=?,notes=?,updated_at=? WHERE id=? AND deleted_at IS NULL`,
		st.Name, st.Brand, st.Area, st.Notes, now, st.ID)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	return nil
}

// ---- fill-ups ----

type Fillup struct {
	ID             string   `json:"id"`
	VehicleID      string   `json:"vehicle_id"`
	FilledAt       string   `json:"filled_at"`
	OdometerKm     float64  `json:"odometer_km"`
	VolumeL        float64  `json:"volume_l"`
	PricePerL      float64  `json:"price_per_l"`
	TotalCost      float64  `json:"total_cost"`
	FillType       string   `json:"fill_type"`
	MissedPrevious bool     `json:"missed_previous"`
	FuelGrade      string   `json:"fuel_grade"`
	StationID      *string  `json:"station_id"`
	DrivingMode    string   `json:"driving_mode"`
	Density        *float64 `json:"density"`
	ReceiptID      *string  `json:"receipt_id"`
	Notes          string   `json:"notes"`
	CreatedAt      string   `json:"created_at"`
	UpdatedAt      string   `json:"updated_at"`
	DeletedAt      *string  `json:"deleted_at,omitempty"`
}

const fillupCols = `id,vehicle_id,filled_at,odometer_km,volume_l,price_per_l,total_cost,fill_type,missed_previous,fuel_grade,station_id,driving_mode,density,receipt_id,notes,created_at,updated_at,deleted_at`

func scanFillup(sc interface{ Scan(...any) error }) (Fillup, error) {
	var f Fillup
	err := sc.Scan(&f.ID, &f.VehicleID, &f.FilledAt, &f.OdometerKm, &f.VolumeL, &f.PricePerL, &f.TotalCost,
		&f.FillType, &f.MissedPrevious, &f.FuelGrade, &f.StationID, &f.DrivingMode, &f.Density, &f.ReceiptID,
		&f.Notes, &f.CreatedAt, &f.UpdatedAt, &f.DeletedAt)
	return f, err
}

// Fillups returns every live fill-up of a vehicle (the engine needs the whole history).
func (s *DB) Fillups(vehicleID string) ([]Fillup, error) {
	rows, err := s.Query(`SELECT `+fillupCols+` FROM fillups WHERE vehicle_id=? AND deleted_at IS NULL ORDER BY odometer_km, filled_at`, vehicleID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Fillup{}
	for rows.Next() {
		f, err := scanFillup(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, f)
	}
	return out, rows.Err()
}

// Fillup returns a live fill-up that belongs to one of owner's vehicles.
func (s *DB) Fillup(owner, id string) (Fillup, error) {
	f, err := scanFillup(s.QueryRow(`SELECT `+prefixed("f.", fillupCols)+` FROM fillups f JOIN vehicles v ON v.id=f.vehicle_id
		WHERE f.id=? AND v.owner=? AND f.deleted_at IS NULL`, id, owner))
	if errors.Is(err, sql.ErrNoRows) {
		return f, ErrNotFound
	}
	return f, err
}

func (s *DB) SaveFillup(f *Fillup) error {
	now := Now()
	if f.ID == "" {
		f.ID, f.CreatedAt, f.UpdatedAt = NewID(), now, now
		_, err := s.Exec(`INSERT INTO fillups(`+fillupCols+`) VALUES (?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,NULL)`,
			f.ID, f.VehicleID, f.FilledAt, f.OdometerKm, f.VolumeL, f.PricePerL, f.TotalCost, f.FillType,
			f.MissedPrevious, f.FuelGrade, f.StationID, f.DrivingMode, f.Density, f.ReceiptID, f.Notes, f.CreatedAt, f.UpdatedAt)
		return err
	}
	f.UpdatedAt = now
	res, err := s.Exec(`UPDATE fillups SET vehicle_id=?,filled_at=?,odometer_km=?,volume_l=?,price_per_l=?,total_cost=?,
		fill_type=?,missed_previous=?,fuel_grade=?,station_id=?,driving_mode=?,density=?,receipt_id=?,notes=?,updated_at=?
		WHERE id=? AND deleted_at IS NULL`,
		f.VehicleID, f.FilledAt, f.OdometerKm, f.VolumeL, f.PricePerL, f.TotalCost, f.FillType, f.MissedPrevious,
		f.FuelGrade, f.StationID, f.DrivingMode, f.Density, f.ReceiptID, f.Notes, now, f.ID)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	return nil
}

// ---- expenses ----

type Expense struct {
	ID          string   `json:"id"`
	VehicleID   string   `json:"vehicle_id"`
	Category    string   `json:"category"`
	Cost        float64  `json:"cost"`
	SpentOn     string   `json:"spent_on"`
	OdometerKm  *float64 `json:"odometer_km"`
	NextDueDate *string  `json:"next_due_date"`
	NextDueKm   *float64 `json:"next_due_km"`
	ReceiptID   *string  `json:"receipt_id"`
	Notes       string   `json:"notes"`
	CreatedAt   string   `json:"created_at"`
	UpdatedAt   string   `json:"updated_at"`
	DeletedAt   *string  `json:"deleted_at,omitempty"`
}

const expenseCols = `id,vehicle_id,category,cost,spent_on,odometer_km,next_due_date,next_due_km,receipt_id,notes,created_at,updated_at,deleted_at`

func scanExpense(sc interface{ Scan(...any) error }) (Expense, error) {
	var e Expense
	err := sc.Scan(&e.ID, &e.VehicleID, &e.Category, &e.Cost, &e.SpentOn, &e.OdometerKm, &e.NextDueDate,
		&e.NextDueKm, &e.ReceiptID, &e.Notes, &e.CreatedAt, &e.UpdatedAt, &e.DeletedAt)
	return e, err
}

// Expenses lists live expenses of owner's vehicles (one vehicle if vehicleID != "").
func (s *DB) Expenses(owner, vehicleID string) ([]Expense, error) {
	q := `SELECT ` + prefixed("e.", expenseCols) + ` FROM expenses e JOIN vehicles v ON v.id=e.vehicle_id
		WHERE v.owner=? AND v.deleted_at IS NULL AND e.deleted_at IS NULL`
	args := []any{owner}
	if vehicleID != "" {
		q += ` AND e.vehicle_id=?`
		args = append(args, vehicleID)
	}
	rows, err := s.Query(q+` ORDER BY e.spent_on DESC, e.created_at DESC`, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Expense{}
	for rows.Next() {
		e, err := scanExpense(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, e)
	}
	return out, rows.Err()
}

func (s *DB) Expense(owner, id string) (Expense, error) {
	e, err := scanExpense(s.QueryRow(`SELECT `+prefixed("e.", expenseCols)+` FROM expenses e JOIN vehicles v ON v.id=e.vehicle_id
		WHERE e.id=? AND v.owner=? AND e.deleted_at IS NULL`, id, owner))
	if errors.Is(err, sql.ErrNoRows) {
		return e, ErrNotFound
	}
	return e, err
}

func (s *DB) SaveExpense(e *Expense) error {
	now := Now()
	if e.ID == "" {
		e.ID, e.CreatedAt, e.UpdatedAt = NewID(), now, now
		_, err := s.Exec(`INSERT INTO expenses(`+expenseCols+`) VALUES (?,?,?,?,?,?,?,?,?,?,?,?,NULL)`,
			e.ID, e.VehicleID, e.Category, e.Cost, e.SpentOn, e.OdometerKm, e.NextDueDate, e.NextDueKm, e.ReceiptID,
			e.Notes, e.CreatedAt, e.UpdatedAt)
		return err
	}
	e.UpdatedAt = now
	res, err := s.Exec(`UPDATE expenses SET vehicle_id=?,category=?,cost=?,spent_on=?,odometer_km=?,next_due_date=?,
		next_due_km=?,receipt_id=?,notes=?,updated_at=? WHERE id=? AND deleted_at IS NULL`,
		e.VehicleID, e.Category, e.Cost, e.SpentOn, e.OdometerKm, e.NextDueDate, e.NextDueKm, e.ReceiptID, e.Notes, now, e.ID)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	return nil
}

// ---- soft delete / trash ----

// Trashable tables and how ownership is checked for each.
var trashTables = map[string]string{
	"vehicles": `SELECT 1 FROM vehicles WHERE id=? AND owner=?`,
	"fillups":  `SELECT 1 FROM fillups f JOIN vehicles v ON v.id=f.vehicle_id WHERE f.id=? AND v.owner=?`,
	"expenses": `SELECT 1 FROM expenses e JOIN vehicles v ON v.id=e.vehicle_id WHERE e.id=? AND v.owner=?`,
	"stations": `SELECT 1 FROM stations WHERE id=? AND ?<>''`,
}

func (s *DB) owns(table, owner, id string) bool {
	q, ok := trashTables[table]
	if !ok {
		return false
	}
	var one int
	return s.QueryRow(q, id, owner).Scan(&one) == nil
}

// SoftDelete marks a row deleted. Deleting a vehicle also hides its fill-ups and expenses
// (they keep their own deleted_at = NULL and come back with the vehicle).
func (s *DB) SoftDelete(table, owner, id string) error {
	if !s.owns(table, owner, id) {
		return ErrNotFound
	}
	now := Now()
	res, err := s.Exec(`UPDATE `+table+` SET deleted_at=?, updated_at=? WHERE id=? AND deleted_at IS NULL`, now, now, id)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	if table == "vehicles" {
		// Keep a primary vehicle if any remain.
		var cnt int
		s.QueryRow(`SELECT COUNT(*) FROM vehicles WHERE owner=? AND deleted_at IS NULL AND is_primary=1`, owner).Scan(&cnt)
		if cnt == 0 {
			s.Exec(`UPDATE vehicles SET is_primary=1 WHERE id=(SELECT id FROM vehicles WHERE owner=? AND deleted_at IS NULL ORDER BY created_at LIMIT 1)`, owner)
		}
	}
	return nil
}

func (s *DB) Restore(table, owner, id string) error {
	if !s.owns(table, owner, id) {
		return ErrNotFound
	}
	res, err := s.Exec(`UPDATE `+table+` SET deleted_at=NULL, updated_at=? WHERE id=? AND deleted_at IS NOT NULL`, Now(), id)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	return nil
}

type TrashItem struct {
	Type      string  `json:"type"`
	ID        string  `json:"id"`
	Title     string  `json:"title"`
	Detail    string  `json:"detail"`
	DeletedAt string  `json:"deleted_at"`
	Amount    float64 `json:"amount,omitempty"`
}

func (s *DB) Trash(owner string) ([]TrashItem, error) {
	q := `
SELECT 'vehicles', id, name, make||' '||model, deleted_at, 0 FROM vehicles WHERE owner=? AND deleted_at IS NOT NULL
UNION ALL
SELECT 'fillups', f.id, 'Fill-up · '||v.name, printf('%.2f L · %s km', f.volume_l, printf('%.0f', f.odometer_km))||' · '||substr(f.filled_at,1,10), f.deleted_at, f.total_cost
  FROM fillups f JOIN vehicles v ON v.id=f.vehicle_id WHERE v.owner=? AND f.deleted_at IS NOT NULL
UNION ALL
SELECT 'expenses', e.id, upper(substr(e.category,1,1))||substr(e.category,2)||' · '||v.name, e.spent_on, e.deleted_at, e.cost
  FROM expenses e JOIN vehicles v ON v.id=e.vehicle_id WHERE v.owner=? AND e.deleted_at IS NOT NULL
UNION ALL
SELECT 'stations', id, name, area, deleted_at, 0 FROM stations WHERE deleted_at IS NOT NULL
ORDER BY 5 DESC`
	rows, err := s.Query(q, owner, owner, owner)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []TrashItem{}
	for rows.Next() {
		var t TrashItem
		if err := rows.Scan(&t.Type, &t.ID, &t.Title, &t.Detail, &t.DeletedAt, &t.Amount); err != nil {
			return nil, err
		}
		out = append(out, t)
	}
	return out, rows.Err()
}

// ---- settings ----

func (s *DB) Settings() (map[string]string, error) {
	rows, err := s.Query(`SELECT key, value FROM settings WHERE deleted_at IS NULL`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	m := map[string]string{}
	for rows.Next() {
		var k, v string
		if err := rows.Scan(&k, &v); err != nil {
			return nil, err
		}
		m[k] = v
	}
	return m, rows.Err()
}

func (s *DB) SetSetting(k, v string) error {
	now := Now()
	_, err := s.Exec(`INSERT INTO settings(key,value,id,created_at,updated_at) VALUES (?,?,?,?,?)
		ON CONFLICT(key) DO UPDATE SET value=excluded.value, updated_at=excluded.updated_at, deleted_at=NULL`, k, v, k, now, now)
	return err
}

func prefixed(p, cols string) string {
	parts := strings.Split(cols, ",")
	for i := range parts {
		parts[i] = p + parts[i]
	}
	return strings.Join(parts, ",")
}
