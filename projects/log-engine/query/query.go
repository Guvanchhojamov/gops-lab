package query

import (
	"fmt"
	"regexp"
	"strings"
)

type LineOperator string

const (
	LineContains    LineOperator = "|="
	LineNotContains LineOperator = "!="
	LineRegex       LineOperator = "|~"
	LineNotRegex    LineOperator = "!~"
)

type LineFilter struct {
	Operator LineOperator
	Value    string
	re       *regexp.Regexp
}

func (f *LineFilter) compile() error {
	if f.Operator == LineRegex || f.Operator == LineNotRegex {
		re, err := regexp.Compile(f.Value)
		if err != nil {
			return fmt.Errorf("invalid regex expression '%s': %w", f.Value, err)
		}
		f.re = re
	}
	return nil
}

func (f *LineFilter) Match(line string) bool {
	switch f.Operator {
	case LineContains:
		return strings.Contains(line, f.Value)
	case LineNotContains:
		return !strings.Contains(line, f.Value)
	case LineRegex:
		return f.re != nil && f.re.MatchString(line)
	case LineNotRegex:
		return f.re != nil && !f.re.MatchString(line)
	default:
		return true
	}
}

type LogQuery struct {
	Tenant        string
	StreamKey     string
	Prefix        string
	Labels        map[string]string
	StartUnixNano int64
	EndUnixNano   int64
	LineFilters   []LineFilter
	Limit         int
}

type LogRecord struct {
	TimestampUnixNano int64             `json:"timestamp_unix_nano"`
	Line              string            `json:"line"`
	Labels            map[string]string `json:"labels"`
	ChunkKey          string            `json:"chunk_key"`
}
