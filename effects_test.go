package main

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"
)

func quartzNamed(t *testing.T, f *tableFile, key string) quartz {
	t.Helper()
	for _, q := range listQuartz(f) {
		if q.Key == key {
			return q
		}
	}
	t.Fatal("no quartz", key)
	return quartz{}
}

func TestQuartzEffects(t *testing.T) {
	dir, bk := setup(t)
	ts := open(t, dir, bk)
	base := ts[0].base
	if q := quartzNamed(t, ts[0], "quartz-4111"); q.Orig.Slots != (quartzSlots{{1021, 50}}) || q.Orig.Flats[4] != 20 {
		t.Fatalf("%+v", q)
	}
	added := quartzSlots{{1021, 40}, {}, {1035, 5}, {1059, 100, 4, 2}}
	edits := map[string]edit{
		"quartz-4111": {Slots: &added, Flats: map[string]int{"ATS": 0, "MOV": 3}, Elements: map[string]int{"5": 4}},
		"2001-0-2":    {Power: ip(999)},
	}
	if err := writeAll(ts, build(t, ts, edits)); err != nil {
		t.Fatal(err)
	}
	ts = open(t, dir, bk)
	if ts[0].base != base {
		t.Error("the fingerprint changed after an edit")
	}
	for i, f := range ts {
		q := quartzNamed(t, f, "quartz-4111")
		// Stats at critical health have to come first, or the game's descriptions crash.
		if q.Game.Slots != (quartzSlots{{1059, 100, 4, 2}, {1021, 40}, {1035, 5}}) || q.Game.Flats[4] != 0 || q.Game.Flats[7] != 3 || q.Game.Elements[4] != 4 {
			t.Errorf("%s: %+v", f.lang, q.Game)
		}
		if q.Orig.Slots != (quartzSlots{{1021, 50}}) || q.Orig.Flats[4] != 20 {
			t.Errorf("%s: originals lost: %+v", f.lang, q.Orig)
		}
		if find(t, f, "2001-0-2").Game.Power != 999 {
			t.Error("the skill edit was lost")
		}
		// Nothing but this quartz changed in the item table.
		got, _ := os.ReadFile(filepath.Join(dir, "table"+languages[i]+".pac"))
		at := f.parts[2]
		was, now := fakeItems(), got[at.off:at.off+at.size]
		copy(was[88+itemRow:88+2*itemRow], now[88+itemRow:88+2*itemRow])
		if !bytes.Equal(was, now) {
			t.Error("another item changed")
		}
	}
	if err := writeAll(ts, build(t, ts, nil)); err != nil {
		t.Fatal(err)
	}
	for _, l := range languages {
		if got, _ := os.ReadFile(filepath.Join(dir, "table"+l+".pac")); !bytes.Equal(got, fakePac(l)) {
			t.Errorf("table%s.pac is not identical after restore", l)
		}
	}
}

func TestFixedText(t *testing.T) {
	marks := func(key string, e edit) string {
		b, err := buildQuartzItems(fakeItems(), map[string]edit{key: e})
		if err != nil {
			t.Fatal(err)
		}
		for _, r := range itemRows(b) {
			if keyOfQuartz(r) == key {
				return cstr(b, le.Uint64(r[itemMarks:]))
			}
		}
		return "?"
	}
	for name, x := range map[string]struct {
		key, want string
		e         edit
	}{
		"elements only":             {"quartz-4040", "H", edit{Elements: map[string]int{"1": 5}}},
		"same effects":              {"quartz-4302", "H", edit{Slots: &quartzSlots{{47, 90}, {45, 90, 10}}}},
		"other number, not in text": {"quartz-4040", "H", edit{Slots: &quartzSlots{{1079, 300}, {1077, 70}}}},
		"other number, in the text": {"quartz-4302", "", edit{Slots: &quartzSlots{{47, 50}, {45, 90, 10}}}},
		"added":                     {"quartz-4040", "", edit{Slots: &quartzSlots{{1079, 200}, {1077, 70}, {1035, 5}}}},
		"removed":                   {"quartz-4040", "", edit{Slots: &quartzSlots{{1079, 200}}}},
		"a stat":                    {"quartz-4040", "", edit{Flats: map[string]int{"STR": 5}}},
	} {
		if got := marks(x.key, x.e); got != x.want {
			t.Errorf("%s: marks %q", name, got)
		}
	}
}

func TestRejectsBadQuartzEffects(t *testing.T) {
	for name, e := range map[string]map[string]edit{
		"unknown effect":   {"quartz-3700": {Slots: &quartzSlots{{4711, 1}}}},
		"twice":            {"quartz-3700": {Slots: &quartzSlots{{1008, 1}, {1008, 2}}}},
		"too high":         {"quartz-3700": {Slots: &quartzSlots{{1008, 1000}}}},
		"negative":         {"quartz-3700": {Slots: &quartzSlots{{1008, -1}}}},
		"no seconds":       {"quartz-3700": {Slots: &quartzSlots{{1081, 50, 0}}}},
		"unknown stat":     {"quartz-3700": {Flats: map[string]int{"LUCK": 1}}},
		"stat too high":    {"quartz-3700": {Flats: map[string]int{"MOV": 100}}},
		"unknown quartz":   {"quartz-1": {Slots: &quartzSlots{{1008, 1}}}},
		"effects on skill": {"2001-0-2": {Slots: &quartzSlots{{1008, 1}}}},
	} {
		dir, bk := setup(t)
		if _, err := open(t, dir, bk)[0].build(e); err == nil {
			t.Errorf("%s was accepted", name)
		}
	}
}

// Every effect starts within its limits and only once in the list, and values without a slider stay.
func TestEffectList(t *testing.T) {
	seen := map[int]bool{}
	for _, e := range quartzEffects {
		if seen[e.ID] {
			t.Error("twice:", e.Name)
		}
		seen[e.ID] = true
		s := quartzSlots{{e.ID}}
		for _, p := range e.Params {
			s[0][p.Index] = p.Start
		}
		if got, err := checkSlots(s, quartzSlots{}); err != nil || got != s {
			t.Error(e.Name, got, err)
		}
	}
	if got, err := checkSlots(quartzSlots{{1008, 7, 9, 9}, {9999, 1, 1, 1}}, quartzSlots{{1008, 5, 3, 2}, {9999, 4, 5, 6}}); err != nil || got != (quartzSlots{{1008, 7, 3, 2}, {9999, 4, 5, 6}}) {
		t.Error(got, err)
	}
}

// The item table is only used if it has the layout this app knows.
func TestQuartzWorkWithoutItems(t *testing.T) {
	other := fakeItems()
	le.PutUint32(other[80:], itemRow/2)
	dir, bk := t.TempDir(), t.TempDir()
	os.WriteFile(filepath.Join(dir, "table_en.pac"), packFiles("_en", []testFile{{"t_item.tbl", other}, {"t_orbment.tbl", fakeQuartz()}, {"t_skill.tbl", fakeTable()}}), 0o644)
	ts := open(t, dir, bk)
	if quartzChoices(ts[0]) != nil {
		t.Error("effects are offered")
	}
	if _, err := ts[0].build(map[string]edit{"quartz-3700": {Slots: &quartzSlots{{1008, 1}}}}); err == nil {
		t.Error("an effect was accepted")
	}
	if err := writeAll(ts, build(t, ts, map[string]edit{"quartz-3700": {Elements: map[string]int{"1": 4}}})); err != nil {
		t.Fatal(err)
	}
	if q := quartzNamed(t, open(t, dir, bk)[0], "quartz-3700"); q.Game.Elements[0] != 4 || q.Orig.Elements[0] != 1 {
		t.Errorf("%+v", q)
	}
}
