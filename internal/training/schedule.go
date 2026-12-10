package training

import "time"

const DateLayout = "2006-01-02"

var intervals = [...]int{1, 3, 7, 14}

// Date converts an instant to the user's practice calendar.
func Date(now time.Time, zone *time.Location) string {
	return now.In(zone).Format(DateLayout)
}

func Tomorrow(now time.Time, zone *time.Location) string {
	return now.In(zone).AddDate(0, 0, 1).Format(DateLayout)
}

// Advance returns the stored step and due date after a completed occurrence.
// The step points to the interval earned by the next successful occurrence.
func Advance(now time.Time, zone *time.Location, step int, solved bool) (int, string) {
	if !solved {
		return 0, Tomorrow(now, zone)
	}

	step = min(max(step, 0), len(intervals)-1)
	due := now.In(zone).AddDate(0, 0, intervals[step]).Format(DateLayout)
	return min(step+1, len(intervals)-1), due
}
