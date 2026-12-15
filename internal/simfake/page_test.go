package simfake

import "testing"

// A cursor is keyed on the last laId read and bound to its list and layer, as sim-api's; offset
// beside it is refused.
func TestLayerPageCursor(t *testing.T) {
	keys := []int64{9, 7, 5, 3, 1}
	from, to, next, err := page{ActorID: "L", Limit: 2}.cut("a", keys)
	if err != nil || from != 0 || to != 2 || next != "a:7:L" {
		t.Fatal(from, to, next, err)
	}
	// 7 is gone and 8 is new: the next page still starts after 7.
	from, to, next, err = page{ActorID: "L", Limit: 2, Cursor: next}.cut("a", []int64{9, 8, 5, 3, 1})
	if err != nil || from != 2 || to != 4 || next != "a:3:L" {
		t.Fatal(from, to, next, err)
	}
	if _, _, next, err = (page{ActorID: "L", Limit: 2, Cursor: next}).cut("a", keys); err != nil || next != "" {
		t.Fatal("the last page answers a cursor:", next, err)
	}
	for _, bad := range []page{
		{ActorID: "L", Limit: 2, Cursor: "a:7:L", Offset: 2},
		{ActorID: "L", Limit: 2, Cursor: "e:7:L"},
		{ActorID: "M", Limit: 2, Cursor: "a:7:L"},
		{ActorID: "L", Limit: 2, Cursor: "junk"},
	} {
		if _, _, _, err := bad.cut("a", keys); err == nil {
			t.Errorf("%+v accepted", bad)
		}
	}
}
