package main

import (
	"bytes"
	"math"
	"os"
	"path/filepath"
	"testing"
)

func ip(i int) *int { return &i }

type testRow struct {
	id, char, cat int
	name          string
	effects       [][2]uint32 // effect ID, value 1
}

var testRows = []testRow{
	{1, 0, 0, "", [][2]uint32{{3, 100}}},                          // field attack, must stay untouched
	{62, 0, 1, "Test Attack", [][2]uint32{{12, 100}}},             // normal attack
	{2001, 0, 2, "Test Craft", [][2]uint32{{13, 125}, {86, 100}}}, // craft
	{130, 65535, 4, "Test Fire", [][2]uint32{{15, 175}, {35, 20}}},
	{118, 65535, 4, "Test Heal", [][2]uint32{{128, 500}}},
	{105, 65535, 4, "Test Guard", [][2]uint32{{225, 1000}}}, // no power value
}

// fakeTable builds a small skill table in the game's format, with made-up skills.
func fakeTable() []byte {
	const start = 8 + 2*80
	icons := start + len(testRows)*rowSize
	strs := icons + 2*16
	t := make([]byte, strs+1)
	copy(t, "#TBL")
	le.PutUint32(t[4:], 2)
	head := func(i int, name string, start, size, count int) {
		h := t[8+i*80:]
		copy(h, name)
		le.PutUint32(h[68:], uint32(start))
		le.PutUint32(h[72:], uint32(size))
		le.PutUint32(h[76:], uint32(count))
	}
	head(0, "SkillParam", start, rowSize, len(testRows))
	head(1, "SkillPowerIcon", icons, 16, 2)
	str := func(s string) uint64 {
		o := len(t)
		t = append(append(t, s...), 0)
		return uint64(o)
	}
	for i, x := range testRows {
		name := str(x.name)
		r := t[start+i*rowSize:]
		le.PutUint16(r, uint16(x.id))
		le.PutUint32(r[2:], uint32(x.char))
		r[16] = byte(x.cat)
		for j, e := range x.effects {
			le.PutUint32(r[48+j*16:], e[0])
			le.PutUint32(r[52+j*16:], e[1])
		}
		le.PutUint32(r[128:], math.Float32bits(120))
		le.PutUint16(r[134:], 120)
		le.PutUint16(r[136:], 40)
		le.PutUint64(r[152:], name)
	}
	for i, g := range []grade{{80, "E"}, {350, "SS"}} {
		o := str(g.Text)
		le.PutUint32(t[icons+i*16:], uint32(g.Power))
		le.PutUint64(t[icons+i*16+8:], o)
	}
	return t
}

func fakePac(lang string) []byte {
	tbl, name := fakeTable(), "table"+lang+"/t_skill.tbl"
	b := make([]byte, 48)
	copy(b, "FPAC")
	le.PutUint32(b[4:], 1)
	le.PutUint64(b[24:], 48)
	b = append(append(b, name...), 0)
	le.PutUint64(b[32:], uint64(len(tbl)))
	le.PutUint64(b[40:], uint64(len(b)))
	return append(append(b, tbl...), "trailing data"...)
}

func setup(t *testing.T) (dir, backups string) {
	t.Helper()
	dir, backups = t.TempDir(), t.TempDir()
	for _, l := range languages {
		if err := os.WriteFile(filepath.Join(dir, "table"+l+".pac"), fakePac(l), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return
}

func open(t *testing.T, dir, backups string) []*tableFile {
	t.Helper()
	ts, err := openAll(dir, backups)
	if err != nil {
		t.Fatal(err)
	}
	return ts
}

func find(t *testing.T, f *tableFile, key string) skill {
	t.Helper()
	sk, _, err := listSkills(f)
	if err != nil {
		t.Fatal(err)
	}
	for _, s := range sk {
		if s.Key == key {
			return s
		}
	}
	t.Fatalf("skill %s not listed", key)
	return skill{}
}

func build(t *testing.T, ts []*tableFile, e map[string]edit) [][]byte {
	t.Helper()
	out := make([][]byte, len(ts))
	for i, f := range ts {
		b, err := buildTable(f.orig, e)
		if err != nil {
			t.Fatal(err)
		}
		out[i] = b
	}
	return out
}

func TestEditAndRestore(t *testing.T) {
	dir, bk := setup(t)
	ts := open(t, dir, bk)
	if len(ts) != len(languages) {
		t.Fatalf("opened %d files", len(ts))
	}
	base, stun := ts[0].base, 77.0
	if err := writeAll(ts, build(t, ts, map[string]edit{
		"2001-0-2":    {Power: ip(999), Cost: ip(5), Cast: ip(1), Delay: ip(2), Stun: &stun},
		"130-65535-4": {Status: map[string]int{"1": 88}},
		"118-65535-4": {Power: ip(900)},
	})); err != nil {
		t.Fatal(err)
	}

	ts = open(t, dir, bk)
	if ts[0].base != base {
		t.Error("the fingerprint changed after an edit")
	}
	for _, f := range ts {
		s := find(t, f, "2001-0-2")
		if g := s.Game; g.Power != 999 || g.Cost != 5 || g.Cast != 1 || g.Delay != 2 || g.Stun != 77 {
			t.Errorf("%s: wrong values after edit: %+v", f.lang, g)
		}
		if s.Orig.Power != 125 || s.Orig.Cost != 40 {
			t.Errorf("%s: original values lost: %+v", f.lang, s.Orig)
		}
		if v := find(t, f, "130-65535-4").Game.Status[0]; v.Name != "Burn" || v.Value != 88 {
			t.Errorf("%s: wrong status: %+v", f.lang, v)
		}
		if s := find(t, f, "118-65535-4"); s.Kind != "heal" || s.Game.Power != 900 {
			t.Errorf("%s: wrong heal: %+v", f.lang, s)
		}
	}

	if err := writeAll(ts, build(t, ts, nil)); err != nil {
		t.Fatal(err)
	}
	for _, l := range languages {
		got, _ := os.ReadFile(filepath.Join(dir, "table"+l+".pac"))
		if !bytes.Equal(got, fakePac(l)) {
			t.Errorf("table%s.pac is not identical after restore", l)
		}
	}
}

func TestRejectsBadEdits(t *testing.T) {
	for name, e := range map[string]map[string]edit{
		"negative power":     {"2001-0-2": {Power: ip(-1)}},
		"field attack":       {"1-0-0": {Power: ip(1)}},
		"unknown skill":      {"9999-0-2": {Power: ip(1)}},
		"no power value":     {"105-65535-4": {Power: ip(1)}},
		"slot is no ailment": {"2001-0-2": {Status: map[string]int{"1": 5}}},
	} {
		if _, err := buildTable(fakeTable(), e); err == nil {
			t.Errorf("%s was accepted", name)
		}
	}
}

func TestDetectsOutsideChange(t *testing.T) {
	dir, bk := setup(t)
	ts := open(t, dir, bk)
	next := build(t, ts, map[string]edit{"2001-0-2": {Power: ip(999)}})
	f, err := os.OpenFile(ts[1].pac, os.O_RDWR, 0)
	if err != nil {
		t.Fatal(err)
	}
	f.WriteAt([]byte{9}, ts[1].off+300)
	f.Close()
	if err := writeAll(ts, next); err != errStale {
		t.Fatalf("got %v", err)
	}
	if got, _ := os.ReadFile(ts[0].pac); !bytes.Equal(got, fakePac(ts[0].lang)) {
		t.Error("a file was written even though another had changed")
	}
}

func TestRefusesUnknownLayout(t *testing.T) {
	b := fakeTable()
	le.PutUint32(b[8+72:], rowSize+8)
	if _, err := rows(b); err == nil {
		t.Error("a different row size was accepted")
	}
}
