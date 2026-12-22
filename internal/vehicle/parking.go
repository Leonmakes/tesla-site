package vehicle

import "time"

// ParkingLossByDay sums recorded stays by local calendar day. If any stay
// lacks a reading at a day boundary, its share is unknown for that day.
func (r Records) ParkingLossByDay() map[string]*int {
	days := make(map[string]*int)
	for _, stay := range r.Parking {
		readings := map[int64]int{stay.Start.Unix(): stay.StartSOCPct, stay.End.Unix(): stay.EndSOCPct}
		for _, reading := range stay.SOCReadings {
			readings[reading.At.Unix()] = reading.SOCPct
		}
		for start := stay.Start.In(reportingZone); start.Before(stay.End); {
			year, month, day := start.Date()
			end := time.Date(year, month, day+1, 0, 0, 0, 0, reportingZone)
			if stay.End.Before(end) {
				end = stay.End
			}
			key := start.Format("2006-01-02")
			open, hasOpen := readings[start.Unix()]
			close, hasClose := readings[end.Unix()]
			prior, exists := days[key]
			if !hasOpen || !hasClose || (exists && prior == nil) {
				days[key] = nil
			} else {
				loss := open - close
				if prior != nil {
					loss += *prior
				}
				days[key] = &loss
			}
			start = end
		}
	}
	return days
}
