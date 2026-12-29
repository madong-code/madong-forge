package support

import (
	"fmt"
	"strconv"
	"strings"
	"time"
)

// Cron parses standard 5-field cron expressions (minute hour dom month dow)
// in Asia/Shanghai, matching PHP app/support/Cron.php.
type Cron struct{}

var cronAliases = map[int]map[string]int{
	3: {"JAN": 1, "FEB": 2, "MAR": 3, "APR": 4, "MAY": 5, "JUN": 6, "JUL": 7, "AUG": 8, "SEP": 9, "OCT": 10, "NOV": 11, "DEC": 12},
	4: {"SUN": 0, "MON": 1, "TUE": 2, "WED": 3, "THU": 4, "FRI": 5, "SAT": 6},
}

var cronLoc = func() *time.Location {
	loc, err := time.LoadLocation("Asia/Shanghai")
	if err != nil {
		loc = time.FixedZone("CST", 8*3600)
	}
	return loc
}()

func (Cron) Valid(expr string) bool {
	parts := strings.Fields(strings.TrimSpace(expr))
	if len(parts) != 5 {
		return false
	}
	ranges := [][2]int{{0, 59}, {0, 23}, {1, 31}, {1, 12}, {0, 7}}
	for i, part := range parts {
		if !cronValidField(part, ranges[i][0], ranges[i][1], cronAliases[i]) {
			return false
		}
	}
	return true
}

// Next returns the next matching timestamp strictly after afterTimestamp.
func (Cron) Next(expr string, afterTimestamp int64) (int64, error) {
	if !(Cron{}).Valid(expr) {
		return 0, fmt.Errorf("invalid cron")
	}
	parts := strings.Fields(strings.TrimSpace(expr))
	min := cronExpand(parts[0], 0, 59, nil)
	hour := cronExpand(parts[1], 0, 23, nil)
	dom := cronExpand(parts[2], 1, 31, nil)
	mon := cronExpand(parts[3], 1, 12, cronAliases[3])
	dowRaw := cronExpand(parts[4], 0, 7, cronAliases[4])
	dowSet := map[int]bool{}
	for _, v := range dowRaw {
		if v == 7 {
			v = 0
		}
		dowSet[v] = true
	}
	domRestricted := strings.TrimSpace(parts[2]) != "*"
	dowRestricted := strings.TrimSpace(parts[4]) != "*"

	dt := time.Unix(afterTimestamp, 0).In(cronLoc)
	dt = time.Date(dt.Year(), dt.Month(), dt.Day(), dt.Hour(), dt.Minute(), 0, 0, cronLoc).Add(time.Minute)
	for i := 0; i < 366*24*60; i++ {
		domMatch := containsInt(dom, dt.Day())
		dowMatch := dowSet[int(dt.Weekday())]
		dayMatch := true
		if domRestricted && dowRestricted {
			dayMatch = domMatch || dowMatch
		} else if domRestricted {
			dayMatch = domMatch
		} else if dowRestricted {
			dayMatch = dowMatch
		}
		if containsInt(min, dt.Minute()) && containsInt(hour, dt.Hour()) &&
			containsInt(mon, int(dt.Month())) && dayMatch {
			return dt.Unix(), nil
		}
		dt = dt.Add(time.Minute)
	}
	return 0, fmt.Errorf("cron next overflow")
}

func containsInt(list []int, v int) bool {
	for _, item := range list {
		if item == v {
			return true
		}
	}
	return false
}

func cronValidField(part string, min, max int, aliases map[string]int) bool {
	if strings.TrimSpace(part) == "" {
		return false
	}
	for _, item := range strings.Split(part, ",") {
		item = strings.TrimSpace(item)
		if item == "" {
			return false
		}
		if strings.Contains(item, "/") {
			pieces := strings.SplitN(item, "/", 2)
			item = pieces[0]
			step, err := strconv.Atoi(pieces[1])
			if err != nil || step <= 0 {
				return false
			}
		}
		item = cronReplaceAliases(item, aliases)
		if item == "*" {
			continue
		}
		if strings.Contains(item, "-") {
			pieces := strings.SplitN(item, "-", 2)
			s, e1 := strconv.Atoi(pieces[0])
			e, e2 := strconv.Atoi(pieces[1])
			if e1 != nil || e2 != nil || s > e || s < min || e > max {
				return false
			}
			continue
		}
		v, err := strconv.Atoi(item)
		if err != nil || v < min || v > max {
			return false
		}
	}
	return true
}

func cronReplaceAliases(item string, aliases map[string]int) string {
	if len(aliases) == 0 {
		return item
	}
	var sb strings.Builder
	for i := 0; i < len(item); {
		if i+3 <= len(item) && isLetters(item[i:i+3]) {
			key := strings.ToUpper(item[i : i+3])
			if v, ok := aliases[key]; ok {
				sb.WriteString(strconv.Itoa(v))
			} else {
				sb.WriteString(item[i : i+3])
			}
			i += 3
			continue
		}
		sb.WriteByte(item[i])
		i++
	}
	return sb.String()
}

func isLetters(s string) bool {
	for i := 0; i < len(s); i++ {
		c := s[i]
		if !((c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z')) {
			return false
		}
	}
	return true
}

func cronExpand(part string, min, max int, aliases map[string]int) []int {
	seen := map[int]bool{}
	var out []int
	for _, item := range strings.Split(part, ",") {
		item = strings.TrimSpace(item)
		if item == "" {
			continue
		}
		step := 1
		if strings.Contains(item, "/") {
			pieces := strings.SplitN(item, "/", 2)
			item = pieces[0]
			if n, err := strconv.Atoi(pieces[1]); err == nil && n > 0 {
				step = n
			}
		}
		item = cronReplaceAliases(item, aliases)
		start, end := min, max
		if item != "*" {
			if strings.Contains(item, "-") {
				pieces := strings.SplitN(item, "-", 2)
				start, _ = strconv.Atoi(pieces[0])
				end, _ = strconv.Atoi(pieces[1])
			} else {
				start, _ = strconv.Atoi(item)
				end = start
			}
		}
		for v := start; v <= end; v += step {
			if v >= min && v <= max && !seen[v] {
				seen[v] = true
				out = append(out, v)
			}
		}
	}
	return out
}
