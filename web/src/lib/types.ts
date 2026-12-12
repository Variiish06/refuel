export type FillType = 'full' | 'partial';
export type Mode = 'city' | 'highway' | 'mixed';
export type Brand = 'IOCL' | 'BPCL' | 'HPCL' | 'SHELL' | 'JIO_BP' | 'NAYARA' | 'OTHER';

export interface Vehicle {
  id: string;
  name: string;
  type: 'car' | 'bike' | 'scooter';
  make: string;
  model: string;
  year: number | null;
  fuel_type: 'petrol' | 'diesel' | 'cng';
  tank_capacity_l: number | null;
  baseline_kmpl_city: number | null;
  baseline_kmpl_highway: number | null;
  baseline_kmpl_mixed: number | null;
  is_primary: boolean;
}

export interface Station {
  id: string;
  name: string;
  brand: Brand;
  area: string;
  notes: string;
  last_used?: string | null;
  uses: number;
}

export interface Fillup {
  id: string;
  vehicle_id: string;
  filled_at: string;
  odometer_km: number;
  volume_l: number;
  price_per_l: number;
  total_cost: number;
  fill_type: FillType;
  missed_previous: boolean;
  fuel_grade: string;
  station_id: string | null;
  driving_mode: Mode;
  density: number | null;
  receipt_id: string | null;
  notes: string;
  // derived
  distance_km: number | null;
  kmpl: number | null;
  cost_per_km: number | null;
  tank_litres: number | null;
  tank_cost: number | null;
  credit_station_id?: string;
  credit_station_name?: string;
  credited: boolean;
  baseline_kmpl: number | null;
  baseline_delta_pct: number | null;
  drop_alert: boolean;
  density_alert?: string;
  chain_start: boolean;
  station_name?: string;
  station_brand?: Brand;
}

export interface FillupList {
  vehicle: Vehicle | null;
  fillups: Fillup[];
  last_odometer_km: number | null;
}

export type ExpenseCategory = 'service' | 'tyres' | 'insurance' | 'puc' | 'fastag' | 'repairs' | 'other';

export interface Expense {
  id: string;
  vehicle_id: string;
  category: ExpenseCategory;
  cost: number;
  spent_on: string;
  odometer_km: number | null;
  next_due_date: string | null;
  next_due_km: number | null;
  receipt_id: string | null;
  notes: string;
}

export type Confidence = 'high' | 'medium' | 'low';

export interface ParsedField<T = number> {
  value: T | null;
  confidence: Confidence;
  note?: string;
}

export interface ParsedReceipt {
  volume_l: ParsedField;
  price_per_l: ParsedField;
  total_cost: ParsedField;
  density: ParsedField;
  filled_at: ParsedField<string>;
  brand: ParsedField<Brand>;
  station_name: ParsedField<string>;
  fuel_grade: ParsedField<string>;
  confidence: 'high' | 'needs_confirmation' | 'medium' | 'low';
  derived_field?: string;
  corrected_field?: string;
  suggested_value?: number | null;
  delta_inr?: number | null;
  rows: string[];
}

export interface ReceiptUpload {
  id: string;
  width: number;
  height: number;
  ocr_ms: number;
  parsed: ParsedReceipt;
}

export const BRANDS: { value: Brand; label: string }[] = [
  { value: 'IOCL', label: 'Indian Oil' },
  { value: 'BPCL', label: 'Bharat Petroleum' },
  { value: 'HPCL', label: 'HP' },
  { value: 'SHELL', label: 'Shell' },
  { value: 'JIO_BP', label: 'Jio-bp' },
  { value: 'NAYARA', label: 'Nayara' },
  { value: 'OTHER', label: 'Other' },
];

export const brandShort = (b?: string) =>
  ({ IOCL: 'IOCL', BPCL: 'BPCL', HPCL: 'HPCL', SHELL: 'Shell', JIO_BP: 'Jio-bp', NAYARA: 'Nayara', OTHER: '' })[b ?? 'OTHER'] ?? '';

export interface Reminder {
  expense_id: string;
  vehicle_id: string;
  category: ExpenseCategory;
  title: string;
  due_date: string | null;
  due_km: number | null;
  days_left: number | null;
  km_left: number | null;
  overdue: boolean;
}

export interface TrashItem {
  type: 'vehicles' | 'fillups' | 'expenses' | 'stations';
  id: string;
  title: string;
  detail: string;
  deleted_at: string;
  amount?: number;
}

export const expenseCats: { value: ExpenseCategory; label: string }[] = [
  { value: 'service', label: 'Service' },
  { value: 'tyres', label: 'Tyres' },
  { value: 'insurance', label: 'Insurance' },
  { value: 'puc', label: 'PUC' },
  { value: 'fastag', label: 'FASTag' },
  { value: 'repairs', label: 'Repairs' },
  { value: 'other', label: 'Other' },
];
