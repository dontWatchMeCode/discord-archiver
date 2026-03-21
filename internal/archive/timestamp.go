package archive

import "time"

const sortableTimestampLayout = "2006-01-02T15:04:05.000000000Z07:00"

func FormatTimestamp(value time.Time) string {
	return value.UTC().Format(sortableTimestampLayout)
}

func NormalizeTimestamp(value string) (string, error) {
	parsed, err := time.Parse(time.RFC3339Nano, value)
	if err != nil {
		return "", err
	}
	return FormatTimestamp(parsed), nil
}
