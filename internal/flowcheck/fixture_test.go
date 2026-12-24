package flowcheck

import (
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"testing"
)

// drawn is a layer in short: blocks by name, in order; links "a>b" or "a>b:label". The actor of a is
// A-a, its laId its place from 1.
type drawn struct {
	names []string
	layer Layer
}

func draw(blocks []Block, links ...string) drawn {
	var d drawn
	for i, b := range blocks {
		name := b.ActorID
		b.ID, b.ActorID = int64(i+1), "A-"+name
		d.names = append(d.names, name)
		d.layer.Blocks = append(d.layer.Blocks, b)
	}
	for i, text := range links {
		ends, label, _ := strings.Cut(text, ":")
		from, to, _ := strings.Cut(ends, ">")
		d.layer.Links = append(d.layer.Links, Link{ID: int64(1000 + i), Source: d.id(from), Target: d.id(to), Label: label})
	}
	return d
}

func (d drawn) id(name string) int64 {
	at := slices.Index(d.names, name)
	if at < 0 {
		panic("no block " + name)
	}
	return int64(at + 1)
}

func (d drawn) name(id int64) string { return d.names[id-1] }

func block(name, title, blockID string) Block {
	return Block{ActorID: name, Title: title, BlockID: blockID}
}
func start(name string) Block         { return block(name, "Start", "startStop") }
func end(name string) Block           { return block(name, "End", "startStop") }
func step(name, title string) Block   { return block(name, title, "process") }
func choice(name, title string) Block { return block(name, title, "decision") }
func plain(name, title string) Block  { return block(name, title, "") }
func closed(name string) Block {
	return Block{ActorID: name, Aside: Unseen, Closed: true}
}
func picture(name string) Block {
	return Block{ActorID: name, Title: "Scheme.png", Aside: Foreign}
}

// checked is the whole answer for the layer, its suggestions given as JSON objects without their words.
func (d drawn) checked(t *testing.T, suggestions ...string) (Result, []Dropped) {
	t.Helper()
	scope, err := d.layer.Scope(nil)
	if err != nil {
		t.Fatal(err)
	}
	raw := make([]json.RawMessage, len(suggestions))
	for i, s := range suggestions {
		raw[i] = json.RawMessage(`{"headline":"Better","why":"Clearer",` + strings.TrimPrefix(s, "{"))
	}
	return Check(scope, raw)
}

// told is each item as "rule block,block".
func (d drawn) told(t *testing.T, suggestions ...string) []string {
	t.Helper()
	r, _ := d.checked(t, suggestions...)
	lines := []string{}
	for _, item := range r.Items {
		names := make([]string, len(item.Blocks))
		for i, b := range item.Blocks {
			names[i] = d.name(b.LaID)
		}
		lines = append(lines, strings.TrimSpace(item.RuleID+" "+strings.Join(names, ",")))
	}
	return lines
}

func same[T any](t *testing.T, got, want T) {
	t.Helper()
	if fmt.Sprintf("%+v", got) != fmt.Sprintf("%+v", want) {
		t.Errorf("got  %+v\nwant %+v", got, want)
	}
}

// dice gives numbers that look random and are the same in every run.
func dice(seed int) func(sides int) int {
	state := seed
	return func(sides int) int {
		state = state * 48_271 % 2_147_483_647
		return state % sides
	}
}
