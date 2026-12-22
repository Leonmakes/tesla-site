// Build-time data from cmd/demo-data. All pages share this one immutable input.
interface DemoTrackPoint { at: string; received_at: string; x: number; y: number; speed_kph: number; soc_pct: number; elevation_m: number }
interface DemoTrip {
  id: string; start: string; end: string; from: string; to: string; distance_m: number; drive_wh: number;
  segments: DemoTrackPoint[][]; outside_c: number; cabin_climate_wh: number | null; pack_heating_wh: number | null; road_ids: string[];
}
interface DemoCharge {
  id: string; start: string; end: string; place: string; kind: 'home' | 'public'; measurement: 'ac_input' | 'battery_input';
  energy_wh: number; start_soc_pct: number; end_soc_pct: number; rate_fen_per_kwh: number | null; paid_fen: number | null;
  rated_range_km: number; samples: {at: string; power_kw: number; soc_pct: number}[];
}
interface DemoPlace { name: string; x: number; y: number; role: 'home' | 'work' | 'other' }
interface DemoRoad { id: string; name: string; length_m: number; points: {x: number; y: number}[] }
interface DemoStay { id: string; start: string; end: string; place: string; start_soc_pct: number; end_soc_pct: number; soc_readings: {at: string; soc_pct: number}[] }
interface DemoAlert { id: string; at: string; kind: string; recipient: string; subject: string; body: string }
interface DemoRule { kind: string; title: string; description: string; enabled: boolean; urgent: boolean }
type DemoState = 'driving' | 'charging' | 'sentry' | 'awake' | 'sleep' | 'unknown';
interface DemoRecords {
  vehicle: { id: string; name: string; model: string; software_version: string; soc_pct: number; range_km: number; odometer_m: number; as_of: string;
    last_place: string; locked: boolean; doors_closed: boolean; windows_closed: boolean; tire_bar: number[] };
  trips: DemoTrip[]; charges: DemoCharge[]; parking: DemoStay[]; alerts: DemoAlert[];
  map: {meters_per_unit: number; places: DemoPlace[]; roads: DemoRoad[]};
  pricing: {home_fen_per_kwh: number; public_fen_per_kwh: number};
  timeline: {start: string; end: string; state: DemoState}[];
  alert_settings: {sender: string; recipient: string; quiet_start: string; quiet_end: string; rules: DemoRule[]};
}
interface MonthSummary {
  DistanceM: number; DriveWh: number; ChargedWh: number; TripCount: number; ChargeCount: number; WhPerKm: number | null;
  PaidFen: number; EstimatedFen: number; KnownCostFen: number; UnpricedCharges: number; ClimateSharePct: number | null;
  Capacity: {Samples: number; KWh: number | null; IncludesACInput: boolean};
  Gaps: {TripID: string; Start: string; End: string}[];
}
interface DemoData {
  parkingLossByDay: Record<string, number | null>;
  records: DemoRecords; defaultMonth: string; months: Record<string, MonthSummary>;
  chargeCosts: Record<string, {kind: 'paid' | 'estimated' | 'unknown'; fen: number | null}>;
  rangeTrend: {at: string; full_km: number; average_30d_km: number}[];
}
declare const DATA: DemoData;
declare const BUILD: string;
// The packed cars in web/models/. Empty when vehicle.model is not among them.
declare const CAR_MODELS: Record<string, {name: string; title: string; author: string; source: string; license: string}>;
