package workflow

import (
	"fmt"
	"strconv"
	"strings"
	"time"
)

// CronMatches reports whether a standard 5-field cron expression matches t.
// Supported atoms: *, */n, single values, comma lists, and inclusive ranges.
func CronMatches(expr string, t time.Time) (bool, error) {
	fields := strings.Fields(strings.TrimSpace(expr))
	if len(fields) != 5 {
		return false, fmt.Errorf("cron expression must have 5 fields")
	}
	checks := []struct {
		field string
		value int
		min   int
		max   int
	}{
		{fields[0], t.Minute(), 0, 59},
		{fields[1], t.Hour(), 0, 23},
		{fields[2], t.Day(), 1, 31},
		{fields[3], int(t.Month()), 1, 12},
		{fields[4], int(t.Weekday()), 0, 6},
	}
	for _, check := range checks {
		matched, err := cronFieldMatches(check.field, check.value, check.min, check.max)
		if err != nil || !matched {
			return matched, err
		}
	}
	return true, nil
}

func cronFieldMatches(field string, value, minValue, maxValue int) (bool, error) {
	for _, part := range strings.Split(field, ",") {
		part = strings.TrimSpace(part)
		if part == "" {
			continue
		}
		matched, err := cronAtomMatches(part, value, minValue, maxValue)
		if err != nil {
			return false, err
		}
		if matched {
			return true, nil
		}
	}
	return false, nil
}

func cronAtomMatches(atom string, value, minValue, maxValue int) (bool, error) {
	if atom == "*" {
		return true, nil
	}
	if strings.HasPrefix(atom, "*/") {
		step, err := strconv.Atoi(strings.TrimPrefix(atom, "*/"))
		if err != nil || step <= 0 {
			return false, fmt.Errorf("invalid cron step %q", atom)
		}
		return (value-minValue)%step == 0, nil
	}
	if strings.Contains(atom, "-") {
		parts := strings.SplitN(atom, "-", 2)
		start, err := strconv.Atoi(parts[0])
		if err != nil {
			return false, fmt.Errorf("invalid cron range %q", atom)
		}
		end, err := strconv.Atoi(parts[1])
		if err != nil {
			return false, fmt.Errorf("invalid cron range %q", atom)
		}
		if start < minValue || end > maxValue || start > end {
			return false, fmt.Errorf("cron range %q out of bounds", atom)
		}
		return value >= start && value <= end, nil
	}
	n, err := strconv.Atoi(atom)
	if err != nil {
		return false, fmt.Errorf("invalid cron value %q", atom)
	}
	if n < minValue || n > maxValue {
		return false, fmt.Errorf("cron value %q out of bounds", atom)
	}
	return value == n, nil
}
