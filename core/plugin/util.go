package plugin

import "time"

// Time helpers shared by the market/installed codecs; they localize to the
// server zone like PHP's date()/strtotime pair.
func timeFromUnix(unix int64) time.Time {
	return time.Unix(unix, 0)
}

func timeParseLocal(stamp string) (time.Time, error) {
	return time.ParseInLocation("2006-01-02 15:04:05", stamp, time.Local)
}
