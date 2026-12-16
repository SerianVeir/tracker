package repository

import (
	"testing"
	"time"
)

func TestParseDate(t *testing.T) {
	cases := []struct {
		name  string
		value any
		want  string
	}{
		{
			name:  "date string",
			value: "2026-10-20",
			want:  "2026-10-20",
		},
		{
			name:  "legacy date string",
			value: "2026-10-20 00:00:00 +0000 UTC",
			want:  "2026-10-20",
		},
		{
			name:  "time value",
			value: time.Date(2026, 10, 20, 0, 0, 0, 0, time.UTC),
			want:  "2026-10-20",
		},
	}

	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			got, err := parseDate(testCase.value)
			if err != nil {
				t.Fatal(err)
			}
			if got.Format("2006-01-02") != testCase.want {
				t.Fatalf("получена дата %s, ожидалась %s", got.Format("2006-01-02"), testCase.want)
			}
		})
	}
}
