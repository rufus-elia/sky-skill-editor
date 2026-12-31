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
	effects       [][]uint32 // effect ID and its first values
}

var testRows = []testRow{
	{1, 0, 0, "", [][]uint32{{3, 100}}},                          // field attack, must stay untouched
	{62, 0, 1, "Test Attack", [][]uint32{{12, 100}}},             // normal attack
	{2001, 0, 2, "Test Craft", [][]uint32{{13, 125}, {86, 100}}}, // craft
	{130, 65535, 4, "Test Fire", [][]uint32{{15, 175}, {35, 20, 3}}},
	{118, 65535, 4, "Test Heal", [][]uint32{{128, 500}}},
	{105, 65535, 4, "Test Guard", [][]uint32{{225, 1000}}}, // no power value
	{2105, 1, 3, "Test Fang", [][]uint32{{12, 325}, {41, 20}}},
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
			for k, v := range e {
				le.PutUint32(r[48+j*16+k*4:], v)
			}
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

type testQuartz struct {
	id, element int
	name        string
	values      [elements]byte
	slots       quartzSlots
	flats       map[int]int // by offset from itemFlats
	marks, desc string
}

var testQuartzes = []testQuartz{
	{id: 3700, element: 1, name: "Test Guard 1", values: [elements]byte{1}, slots: quartzSlots{{1059, 100, 4}}},
	{id: 4111, element: 5, name: "Test Haste 2", values: [elements]byte{0, 0, 0, 0, 2, 1, 2}, slots: quartzSlots{{1021, 50}}, flats: map[int]int{16: 20}},
	{id: 4302, element: 7, name: "Test Impede 3", values: [elements]byte{0, 0, 0, 0, 0, 0, 3}, slots: quartzSlots{{47, 90}, {45, 90, 10}}, marks: "H", desc: "Impedes (90%% chance)"},
	{id: 4040, element: 4, name: "Test Scent", values: [elements]byte{3, 3, 3, 3}, slots: quartzSlots{{1079, 200}, {1077, 70}}, marks: "H", desc: "Smells"},
}

// oneSection builds a table file with a single section followed by its text.
func oneSection(name string, size int, rows [][]byte, text []byte) []byte {
	t := make([]byte, 88)
	copy(t, "#TBL")
	le.PutUint32(t[4:], 1)
	copy(t[8:], name)
	le.PutUint32(t[76:], 88)
	le.PutUint32(t[80:], uint32(size))
	le.PutUint32(t[84:], uint32(len(rows)))
	for _, r := range rows {
		t = append(t, r...)
	}
	return append(t, text...)
}

func fakeQuartz() []byte {
	var rs [][]byte
	for _, q := range testQuartzes {
		r := bytes.Repeat([]byte{0xAA}, quartzRow) // anything but zero, to catch stray writes
		le.PutUint16(r, uint16(q.id))
		copy(r[quartzOff:], q.values[:])
		rs = append(rs, r)
	}
	return oneSection("QuartzParam", quartzRow, rs, nil)
}

func fakeItems() []byte {
	var rs [][]byte
	text := []byte{0}
	for _, q := range testQuartzes {
		r := make([]byte, itemRow)
		le.PutUint32(r, uint32(q.id))
		r[itemElement] = byte(q.element)
		r[itemKind] = quartzKind
		for i, e := range q.slots {
			for k, v := range e {
				le.PutUint32(r[itemSlots+i*slotSize+k*4:], uint32(v))
			}
		}
		for at, v := range q.flats {
			le.PutUint32(r[itemFlats+at:], uint32(v))
		}
		for _, x := range []struct {
			at   int
			text string
		}{{itemMarks, q.marks}, {itemName, q.name}, {itemDesc, q.desc}} {
			le.PutUint64(r[x.at:], uint64(88+len(testQuartzes)*itemRow+len(text)))
			text = append(append(text, x.text...), 0)
		}
		rs = append(rs, r)
	}
	return oneSection("ItemTableData", itemRow, rs, text)
}

type testFile struct {
	name string
	data []byte
}

func fakePac(lang string) []byte {
	return packFiles(lang, []testFile{{"t_item.tbl", fakeItems()}, {"t_orbment.tbl", fakeQuartz()}, {"t_skill.tbl", fakeTable()}})
}

func packFiles(lang string, files []testFile) []byte {
	b := make([]byte, 16+32*len(files))
	copy(b, "FPAC")
	le.PutUint32(b[4:], uint32(len(files)))
	for i, f := range files {
		le.PutUint64(b[16+32*i+8:], uint64(len(b)))
		b = append(append(b, "table"+lang+"/"+f.name...), 0)
	}
	for i, f := range files {
		le.PutUint64(b[16+32*i+16:], uint64(len(f.data)))
		le.PutUint64(b[16+32*i+24:], uint64(len(b)))
		b = append(b, f.data...)
	}
	return append(b, trailing...)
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
		b, err := f.build(e)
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
		"130-65535-4": {Effects: map[string]int{"1.1": 88, "1.2": 5}},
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
		if s := find(t, f, "130-65535-4"); s.Effects[0].Name != "Burn" || s.Game.Effects["1.1"] != 88 || s.Game.Effects["1.2"] != 5 || s.Orig.Effects["1.2"] != 3 {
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
		"too many turns":  {"130-65535-4": {Effects: map[string]int{"1.2": 100}}},
		"no turns":        {"2105-1-3": {Effects: map[string]int{"1.2": 3}}},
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
	f.WriteAt([]byte{9}, ts[1].parts[0].off+300)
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
	for _, gen := range []int{gen1, gen2, gen3, gen4, gen5} {
		dir, bk := setup(t)
		for _, l := range languages {
			pac := filepath.Join(dir, "table"+l+".pac")
			b, _ := os.ReadFile(pac)
			i := bytes.LastIndex(b, []byte("#TBL"))
			tbl := b[i : len(b)-len(trailing)]
			orig := append([]byte(nil), tbl...)
			var quartz []byte
			at := bytes.Index(b, fakeQuartz())
			if gen >= gen4 {
				quartz = fakeQuartz()
			}
			n, err := normalise(tbl, quartz, nil, gen)
			if err != nil {
				t.Fatal(err)
			}
			blank := append([]byte(nil), b...)
			copy(blank[i:], n[:len(tbl)])
			copy(blank[at:], n[len(tbl):])
			h := sha256.Sum256(blank)
			os.WriteFile(filepath.Join(bk, "table"+l+"-"+hex.EncodeToString(h[:])[:20]+".tbl"), append(orig[:len(orig):len(orig)], quartz...), 0o644)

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
				if q := listQuartz(f); len(q) != len(testQuartzes) || q[1].Orig != q[1].Game || q[1].Orig.Elements != [elements]int{0, 0, 0, 0, 2, 1, 2} {
					t.Errorf("gen %d %s: %+v", gen, f.lang, q)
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
		if ts = open(t, dir, bk); staleRanks(ts[0]) || rankOf(t, ts[0].cur[:ts[0].parts[0].size], "2001-0-2") != 273 {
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

// Versions before 1.2.0 left the turns of ailments in the fingerprint, so finding their backups needs that too.
func TestTurnsInFingerprint(t *testing.T) {
	for gen, want := range map[int]uint32{gen1: 3, gen2: 3, gen3: 3, gen4: 3, gen5: 0, gen6: 0} {
		b, err := normalise(fakeTable(), nil, nil, gen)
		if err != nil {
			t.Fatal(err)
		}
		rs, _ := rows(b)
		for _, r := range rs {
			if rowKey(r) != "130-65535-4" {
				continue
			}
			if chance, turns := le.Uint32(effectVal(r, 1, 1)), le.Uint32(effectVal(r, 1, 2)); chance != 0 || turns != want {
				t.Errorf("gen %d: chance %d, turns %d", gen, chance, turns)
			}
		}
	}
}

func TestQuartz(t *testing.T) {
	dir, bk := setup(t)
	ts := open(t, dir, bk)
	base := ts[0].base
	if q := listQuartz(ts[0]); len(q) != len(testQuartzes) || q[1].Name != "Test Haste 2" || q[1].Element != 5 || q[1].Key != "quartz-4111" {
		t.Fatalf("%+v", q)
	}
	edits := map[string]edit{
		"quartz-3700": {Elements: map[string]int{"1": 0, "5": 9, "7": 99}},
		"2001-0-2":    {Power: ip(999)},
	}
	if err := writeAll(ts, build(t, ts, edits)); err != nil {
		t.Fatal(err)
	}
	for i, l := range languages {
		got, _ := os.ReadFile(filepath.Join(dir, "table"+l+".pac"))
		want := fakePac(l)
		q := ts[i].parts[1]
		copy(want[q.off+88+quartzOff:], []byte{0, 0, 0, 0, 9, 0, 99})
		copy(want[ts[i].parts[0].off:], got[ts[i].parts[0].off:][:ts[i].parts[0].size])
		if !bytes.Equal(got, want) {
			t.Errorf("table%s.pac: something other than the element values changed", l)
		}
	}
	ts = open(t, dir, bk)
	if ts[0].base != base {
		t.Error("the fingerprint changed after a quartz edit")
	}
	for _, f := range ts {
		q := listQuartz(f)
		if q[0].Game.Elements != [elements]int{0, 0, 0, 0, 9, 0, 99} || q[0].Orig.Elements != [elements]int{1} || q[1].Game != q[1].Orig {
			t.Errorf("%s: %+v", f.lang, q)
		}
		if find(t, f, "2001-0-2").Game.Power != 999 {
			t.Error("the skill edit was lost")
		}
	}
	// Taking the quartz edit away again must keep the skill edit.
	if err := writeAll(ts, build(t, ts, map[string]edit{"2001-0-2": {Power: ip(999)}})); err != nil {
		t.Fatal(err)
	}
	ts = open(t, dir, bk)
	if q := listQuartz(ts[0]); q[0].Game != q[0].Orig || find(t, ts[0], "2001-0-2").Game.Power != 999 {
		t.Error("edits are not independent")
	}
	if err := writeAll(ts, build(t, ts, nil)); err != nil {
		t.Fatal(err)
	}
	for _, l := range languages {
		if got, _ := os.ReadFile(filepath.Join(dir, "table"+l+".pac")); !bytes.Equal(got, fakePac(l)) {
			t.Errorf("table%s.pac is not identical after restore", l)
		}
	}
	for name, e := range map[string]map[string]edit{
		"too high":          {"quartz-3700": {Elements: map[string]int{"1": 100}}},
		"negative":          {"quartz-3700": {Elements: map[string]int{"1": -1}}},
		"no such element":   {"quartz-3700": {Elements: map[string]int{"8": 1}}},
		"element zero":      {"quartz-3700": {Elements: map[string]int{"0": 1}}},
		"unknown quartz":    {"quartz-1": {Elements: map[string]int{"1": 1}}},
		"elements on skill": {"2001-0-2": {Elements: map[string]int{"1": 1}}},
	} {
		if _, err := ts[0].build(e); err == nil {
			t.Errorf("%s was accepted", name)
		}
	}
}

// If a game version stores quartz differently, skills must still be editable.
func TestSkillsWorkWithoutQuartz(t *testing.T) {
	changed := fakeQuartz()
	le.PutUint32(changed[80:], quartzRow/2)
	for name, files := range map[string][]testFile{
		"missing":        {{"t_skill.tbl", fakeTable()}},
		"unknown layout": {{"t_orbment.tbl", changed}, {"t_skill.tbl", fakeTable()}},
	} {
		dir, bk := t.TempDir(), t.TempDir()
		pac := packFiles("_en", files)
		os.WriteFile(filepath.Join(dir, "table_en.pac"), pac, 0o644)
		ts := open(t, dir, bk)
		if len(listQuartz(ts[0])) != 0 {
			t.Errorf("%s: quartz listed", name)
		}
		if err := writeAll(ts, build(t, ts, map[string]edit{"2001-0-2": {Power: ip(5)}})); err != nil {
			t.Fatal(err)
		}
		ts = open(t, dir, bk)
		if find(t, ts[0], "2001-0-2").Game.Power != 5 {
			t.Errorf("%s: skill edit lost", name)
		}
		if err := writeAll(ts, build(t, ts, nil)); err != nil {
			t.Fatal(err)
		}
		if got, _ := os.ReadFile(ts[0].pac); !bytes.Equal(got, pac) {
			t.Errorf("%s: restore is not identical", name)
		}
	}
}
