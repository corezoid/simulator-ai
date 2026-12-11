package mcpserver

import (
	"encoding/json"
	"fmt"
	"math"
	"strconv"
	"strings"
)

// maxUnixSeconds is the largest date read as Unix seconds: as milliseconds it would be a moment in
// January 1970, and as seconds it reaches 2038. sim-api reads every from, to and originalDate in ms
// and answers a date sent in seconds without an error, with the balance or the rows of 1970.
const maxUnixSeconds = math.MaxInt32

// secondsToMs returns a date in Unix ms: a positive value up to maxUnixSeconds is taken as seconds;
// 0 (the start of all history) and values already in ms stay as they are.
func secondsToMs(v int64) int64 {
	if v > 0 && v <= maxUnixSeconds {
		return v * 1000
	}
	return v
}

// datesToMs rewrites the named integer arguments given in Unix seconds to ms. An absent name, null,
// a string or a fraction is left as sent for the backend to judge.
func datesToMs(args map[string]json.RawMessage, names []string) {
	for _, k := range names {
		v, err := strconv.ParseInt(strings.TrimSpace(string(args[k])), 10, 64)
		if ms := secondsToMs(v); err == nil && ms != v {
			args[k] = json.RawMessage(strconv.FormatInt(ms, 10))
		}
	}
}

// msDate is secondsToMs for an optional typed date.
func msDate(v *int64) *int64 {
	if v == nil {
		return nil
	}
	ms := secondsToMs(*v)
	return &ms
}

// secondsNote is the description sentence of the converted date params.
func secondsNote(names []string) string {
	if len(names) == 0 {
		return ""
	}
	return " Seconds in " + strings.Join(names, "/") + " are converted to ms."
}

// integerParams checks that every converted date is an integer param of the schema.
func integerParams(schema json.RawMessage, names []string) error {
	var doc struct {
		Properties map[string]struct {
			Type any `json:"type"`
		} `json:"properties"`
	}
	if err := json.Unmarshal(schema, &doc); err != nil {
		return err
	}
	for _, k := range names {
		if p, ok := doc.Properties[k]; !ok || p.Type != "integer" {
			return fmt.Errorf("ms date %s is not an integer param", k)
		}
	}
	return nil
}
