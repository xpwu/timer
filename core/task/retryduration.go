package task

import (
	"time"
)

var ReTryDuration = []time.Duration{
	0, // placeholder
	5 * time.Second, 5 * time.Second, 5 * time.Second, 10 * time.Second, 10 * time.Second,
	10 * time.Second, 30 * time.Second, 30 * time.Second, 30 * time.Second, // 2min 15s

	1 * time.Minute, 1 * time.Minute, 1 * time.Minute, // ~5min
	5 * time.Minute, 5 * time.Minute, 5 * time.Minute, 5 * time.Minute, 5 * time.Minute,
	5 * time.Minute, 5 * time.Minute, 5 * time.Minute, 5 * time.Minute, // ~50min

	10 * time.Minute, 10 * time.Minute, 10 * time.Minute, 10 * time.Minute, 10 * time.Minute,
	10 * time.Minute, 10 * time.Minute, // ~2h
	30 * time.Minute, 30 * time.Minute, 30 * time.Minute, 30 * time.Minute, 30 * time.Minute,
	30 * time.Minute, 30 * time.Minute, 30 * time.Minute, // ~6h

	1 * time.Hour, // ~7h
}

// MaxReTryTimes  MaxDays = 20, after 7 days, retry once an hour
var MaxReTryTimes = 20*24 - 7 + len(ReTryDuration)
