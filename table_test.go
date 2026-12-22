package main

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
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
		le.PutUint16(r[142:], 282)
		le.PutUint64(r[152:], name)
	}
	for i, g := range []grade{{80, "E"}, {350, "SS"}} {
		o := str(g.Text)
		le.PutUint32(t[icons+i*16:], uint32(g.Power))
		le.PutUint32(t[icons+i*16+4:], uint32(285-i*12))
		le.PutUint64(t[icons+i*16+8:], o)
	}
	return t
}

const trailing = "TXT_TITLE_PATCH_VER\x00Ver. 1.06.3\x00trailing data"

func fakePac(lang string) []byte {
	tbl, name := fakeTable(), "table"+lang+"/t_skill.tbl"
	b := make([]byte, 48)
	copy(b, "FPAC")
	le.PutUint32(b[4:], 1)
	le.PutUint64(b[24:], 48)
	b = append(append(b, name...), 0)
	le.PutUint64(b[32:], uint64(len(tbl)))
	le.PutUint64(b[40:], uint64(len(b)))
	return append(append(b, tbl...), trailing...)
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
	if ts[0].version != "1.06.3" {
		t.Errorf("game version %q", ts[0].version)
	}
	base, stun := ts[0].base, 77.0
	if err := writeAll(ts, build(t, ts, map[string]edit{
		"2001-0-2":    {Power: ip(999), Cost: ip(5), Cast: ip(1), Delay: ip(2), Stun: &stun, Effects: map[string]int{"1.1": 70, "1.2": 4, "1.3": 3}},
		"130-65535-4": {Effects: map[string]int{"1.1": 88}},
		"118-65535-4": {Power: ip(900)},
		"105-65535-4": {Effects: map[string]int{"0.1": 2500}},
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
		if e := s.Game.Effects; len(e) != 3 || e["1.1"] != 70 || e["1.2"] != 4 || e["1.3"] != 3 || s.Orig.Effects["1.1"] != 100 {
			t.Errorf("%s: wrong debuff: %+v", f.lang, s)
		}
		if s := find(t, f, "130-65535-4"); s.Effects[0].Name != "Burn" || s.Game.Effects["1.1"] != 88 {
			t.Errorf("%s: wrong ailment: %+v", f.lang, s)
		}
		if s := find(t, f, "105-65535-4"); s.Game.Effects["0.1"] != 2500 {
			t.Errorf("%s: wrong shield: %+v", f.lang, s)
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
		"negative power":  {"2001-0-2": {Power: ip(-1)}},
		"field attack":    {"1-0-0": {Power: ip(1)}},
		"unknown skill":   {"9999-0-2": {Power: ip(1)}},
		"no power value":  {"105-65535-4": {Power: ip(1)}},
		"power as effect": {"2001-0-2": {Effects: map[string]int{"0.1": 5}}},
		"empty slot":      {"2001-0-2": {Effects: map[string]int{"3.1": 5}}},
		"tier too high":   {"2001-0-2": {Effects: map[string]int{"1.3": 4}}},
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

func rankOf(t *testing.T, tbl []byte, key string) int {
	t.Helper()
	rs, err := rows(tbl)
	if err != nil {
		t.Fatal(err)
	}
	for _, r := range rs {
		if rowKey(r) == key {
			return int(le.Uint16(r[142:]))
		}
	}
	t.Fatal("no row", key)
	return 0
}

func TestRankFollowsPower(t *testing.T) {
	for power, want := range map[int]int{0: 285, 80: 285, 349: 285, 350: 273, 9999: 273} {
		b, err := buildTable(fakeTable(), map[string]edit{"2001-0-2": {Power: ip(power)}, "118-65535-4": {Power: ip(power)}, "62-0-1": {Cost: ip(1)}})
		if err != nil {
			t.Fatal(err)
		}
		if got := rankOf(t, b, "2001-0-2"); got != want {
			t.Errorf("power %d: rank icon %d, want %d", power, got, want)
		}
		if rankOf(t, b, "118-65535-4") != 282 || rankOf(t, b, "62-0-1") != 282 {
			t.Error("a rank changed on a heal or on a skill whose power was not edited")
		}
	}
}

// Someone who edited the game with an older version must keep their true originals.
func TestKeepsOlderBackups(t *testing.T) {
	for _, gen := range []int{gen1, gen2} {
		dir, bk := setup(t)
		for _, l := range languages {
			pac := filepath.Join(dir, "table"+l+".pac")
			b, _ := os.ReadFile(pac)
			i := bytes.Index(b, []byte("#TBL"))
			tbl := b[i : len(b)-len(trailing)]
			orig := append([]byte(nil), tbl...)
			n, err := normalise(tbl, gen)
			if err != nil {
				t.Fatal(err)
			}
			h := sha256.Sum256(append(append(append([]byte(nil), b[:i]...), n...), trailing...))
			os.WriteFile(filepath.Join(bk, "table"+l+"-"+hex.EncodeToString(h[:])[:20]+".tbl"), orig, 0o644)

			old := map[string]edit{"2001-0-2": {Power: ip(999)}, "130-65535-4": {Status: map[string]int{"1": 60}}}
			migrate(old)
			edited, err := buildTable(orig, old)
			if err != nil {
				t.Fatal(err)
			}
			rs, _ := rows(edited)
			for _, r := range rs {
				le.PutUint16(r[142:], 282) // older versions left the rank alone
			}
			copy(tbl, edited)
			os.WriteFile(pac, b, 0o644)
		}
		for range 2 { // the second time it must use the copied backup
			ts := open(t, dir, bk)
			for _, f := range ts {
				s, a := find(t, f, "2001-0-2"), find(t, f, "130-65535-4")
				if s.Orig.Power != 125 || s.Game.Power != 999 || a.Orig.Effects["1.1"] != 20 || a.Game.Effects["1.1"] != 60 {
					t.Errorf("gen %d %s: %+v %+v", gen, f.lang, s, a)
				}
				if !staleRanks(f) {
					t.Errorf("gen %d %s: old rank not noticed", gen, f.lang)
				}
			}
		}
		ts := open(t, dir, bk)
		if err := writeAll(ts, build(t, ts, map[string]edit{"2001-0-2": {Power: ip(999)}})); err != nil {
			t.Fatal(err)
		}
		if ts = open(t, dir, bk); staleRanks(ts[0]) || rankOf(t, ts[0].cur, "2001-0-2") != 273 {
			t.Error("rank still wrong after applying again")
		}
		if err := writeAll(ts, build(t, ts, nil)); err != nil {
			t.Fatal(err)
		}
		if got, _ := os.ReadFile(ts[0].pac); !bytes.Equal(got, fakePac("_en")) {
			t.Error("restore is not identical")
		}
	}
}
