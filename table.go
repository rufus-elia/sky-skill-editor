package main

import (
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"math"
	"os"
	"path/filepath"
	"regexp"
)

const rowSize = 176

var le = binary.LittleEndian

var damageIDs = map[uint32]bool{12: true, 13: true, 14: true, 15: true, 16: true, 17: true}
var healIDs = map[uint32]bool{121: true, 122: true, 128: true}

// Every other effect this app can edit. Each skill has five slots, and each slot holds
// an effect ID and three values. Index is which of the three values a param is.
type param struct {
	Index int
	Kind  string // chance, turns, tier, delay, percent, cp or shield
}
type effectDef struct {
	Name   string
	Group  string // ailment, up, down or other
	Params []param
}

var effectDefs = func() map[uint32]effectDef {
	m := map[uint32]effectDef{
		22:  {"HP lost", "other", []param{{1, "percent"}}},
		40:  {"Foresight", "other", []param{{1, "chance"}, {2, "turns"}}},
		45:  {"Delay enemy", "other", []param{{1, "chance"}, {2, "delay"}}},
		46:  {"Quick", "other", []param{{1, "chance"}}},
		47:  {"Impede", "other", []param{{1, "chance"}}},
		94:  {"Remove buffs", "other", []param{{1, "chance"}}},
		95:  {"Cure ailments", "other", []param{{1, "chance"}}},
		96:  {"Cure stat debuffs", "other", []param{{1, "chance"}}},
		97:  {"Debuff immunity", "other", []param{{1, "chance"}, {2, "turns"}}},
		120: {"Revive", "other", []param{{1, "percent"}}},
		123: {"Heal", "other", []param{{1, "percent"}}},
		125: {"Restore EP", "other", []param{{1, "percent"}}},
		126: {"Gain CP", "other", []param{{1, "cp"}}},
		129: {"HP regen", "other", []param{{1, "percent"}, {2, "turns"}}},
		130: {"EP regen", "other", []param{{1, "percent"}, {2, "turns"}}},
		131: {"CP regen", "other", []param{{1, "percent"}, {2, "turns"}}},
		221: {"Steal bonus", "other", []param{{1, "chance"}}},
		225: {"Shield", "other", []param{{1, "shield"}}},
	}
	for id, n := range map[uint32]string{31: "Poison", 32: "Freeze", 33: "Petrify", 34: "Sleep", 35: "Burn",
		36: "Seal", 37: "Mute", 38: "Blind", 39: "Confuse"} {
		m[id] = effectDef{n, "ailment", []param{{1, "chance"}, {2, "turns"}}}
	}
	m[41] = effectDef{"Deathblow", "ailment", []param{{1, "chance"}}}
	stat := []param{{1, "chance"}, {2, "turns"}, {3, "tier"}}
	for i, n := range []string{"STR", "DEF", "ATS", "ADF", "SPD", "MOV"} {
		m[80+uint32(i)] = effectDef{n + " up", "up", stat}
		m[86+uint32(i)] = effectDef{n + " down", "down", stat}
	}
	m[92] = effectDef{"All stats up", "up", stat}
	m[93] = effectDef{"All stats down", "down", stat}
	return m
}()

var paramMax = map[string]float64{"chance": 999, "turns": 99, "tier": 3, "delay": 999, "percent": 999, "cp": 999, "shield": 99999}

// part is one table inside a .pac.
type part struct{ off, size int64 }

type tableFile struct {
	pac     string // full path of the .pac
	lang    string
	parts   []part // the skill table, then the quartz and item tables if this app knows their format
	cur     []byte // those tables, one after the other, as they are in the game now
	orig    []byte // the same before any edits
	items   []byte // item table, for names
	base    string // fingerprint of the .pac ignoring editable values
	version string // the game version it belongs to, if it says
}

// split separates joined tables into the skill table, the quartz table and the item table.
func (t *tableFile) split(b []byte) (skills, quartz, items []byte) {
	var out [3][]byte
	for i, p := range t.parts {
		out[i], b = b[:p.size:p.size], b[p.size:]
	}
	return out[0], out[1], out[2]
}

// build returns the original tables with the edits applied.
func (t *tableFile) build(edits map[string]edit) ([]byte, error) {
	se, qe := splitEdits(edits)
	so, qo, io := t.split(t.orig)
	s, err := buildTable(so, se)
	if err != nil {
		return nil, err
	}
	q, err := buildQuartz(qo, qe)
	if err != nil {
		return nil, err
	}
	i, err := buildQuartzItems(io, qe)
	if err != nil {
		return nil, err
	}
	return append(append(s, q...), i...), nil
}

type effectParam struct {
	Key  string `json:"key"` // slot and value index, such as "1.2"
	Kind string `json:"kind"`
}
type effect struct {
	Name   string        `json:"name"`
	Group  string        `json:"group"`
	Params []effectParam `json:"params"`
}
type values struct {
	Power   int            `json:"power"`
	Cost    int            `json:"cost"`
	Cast    int            `json:"cast"`
	Delay   int            `json:"delay"`
	Stun    float64        `json:"stun"`
	Effects map[string]int `json:"effects"` // by effectParam.Key
}
type skill struct {
	Key     string   `json:"key"`
	Name    string   `json:"name"`
	Desc    string   `json:"desc"`
	Char    int      `json:"char"`
	Cat     int      `json:"cat"`
	Element int      `json:"element"`
	Kind    string   `json:"kind"` // damage, heal or none
	Effects []effect `json:"effects"`
	Orig    values   `json:"orig"`
	Game    values   `json:"game"`
}
type grade struct {
	Power int    `json:"power"`
	Text  string `json:"text"`
}

// edit holds only the fields that differ from the original.
type edit struct {
	Power   *int           `json:"power,omitempty"`
	Cost    *int           `json:"cost,omitempty"`
	Cast    *int           `json:"cast,omitempty"`
	Delay   *int           `json:"delay,omitempty"`
	Stun    *float64       `json:"stun,omitempty"`
	Effects map[string]int `json:"effects,omitempty"` // by effectParam.Key

	// These are for quartz only: values by element number, "1" to "7", all effects if any
	// of them differs, and stats by name.
	Elements map[string]int `json:"elements,omitempty"`
	Slots    *quartzSlots   `json:"slots,omitempty"`
	Flats    map[string]int `json:"flats,omitempty"`

	// Status is how the first version saved ailment chances, by slot. See migrate.
	Status map[string]int `json:"status,omitempty"`
}

// migrate turns edits saved by the first version into the current form.
func migrate(edits map[string]edit) {
	for k, e := range edits {
		if e.Status == nil {
			continue
		}
		if e.Effects == nil {
			e.Effects = map[string]int{}
		}
		for slot, v := range e.Status {
			e.Effects[slot+".1"] = v
		}
		e.Status = nil
		edits[k] = e
	}
}

func cstr(b []byte, o uint64) string {
	if o == 0 || o >= uint64(len(b)) {
		return ""
	}
	e := bytes.IndexByte(b[o:], 0)
	if e < 0 {
		return ""
	}
	return string(b[o : o+uint64(e)])
}

// section returns the start, row length and row count of a named block.
func section(t []byte, name string) (int, int, int, error) {
	if len(t) < 8 || string(t[:4]) != "#TBL" {
		return 0, 0, 0, errors.New("a game table is not in a format this app knows")
	}
	n := int(le.Uint32(t[4:]))
	for i := 0; i < n && 8+(i+1)*80 <= len(t); i++ {
		h := t[8+i*80:]
		if string(bytes.TrimRight(h[:64], "\x00")) == name {
			s, l, c := int(le.Uint32(h[68:])), int(le.Uint32(h[72:])), int(le.Uint32(h[76:]))
			if s < 0 || l <= 0 || c < 0 || s+l*c > len(t) {
				return 0, 0, 0, errors.New("a game table looks damaged")
			}
			return s, l, c, nil
		}
	}
	return 0, 0, 0, fmt.Errorf("the game has no %s section", name)
}

func rows(t []byte) ([][]byte, error) {
	s, l, c, err := section(t, "SkillParam")
	if err != nil {
		return nil, err
	}
	if l != rowSize {
		return nil, errors.New("this game version stores skills differently, so editing is switched off")
	}
	out := make([][]byte, c)
	for i := range out {
		out[i] = t[s+i*l : s+(i+1)*l]
	}
	return out, nil
}

func rowKey(r []byte) string {
	return fmt.Sprintf("%d-%d-%d", le.Uint16(r), int32(le.Uint32(r[2:])), r[16])
}

func editable(r []byte) bool {
	id, ch, cat := le.Uint16(r), int32(le.Uint32(r[2:])), r[16]
	switch cat {
	case 1, 2, 3:
		return ch >= 0 && ch <= 7 && (cat != 1 || id == 62)
	case 4:
		return ch == 65535
	}
	return false
}

func effID(r []byte, s int) uint32  { return le.Uint32(r[48+s*16:]) }
func effVal(r []byte, s int) []byte { return r[52+s*16:] }

func powerSlot(r []byte) (int, string) {
	for s := 0; s < 5; s++ {
		if damageIDs[effID(r, s)] {
			return s, "damage"
		}
	}
	for s := 0; s < 5; s++ {
		if healIDs[effID(r, s)] {
			return s, "heal"
		}
	}
	return -1, "none"
}

// effectVal returns the bytes of value i (1 to 3) in a slot.
func effectVal(r []byte, slot, i int) []byte { return r[48+slot*16+i*4:] }

// eachParam calls fn for every editable effect value of a skill, power excluded.
func eachParam(r []byte, fn func(slot int, d effectDef, p param)) {
	ps, _ := powerSlot(r)
	for s := 0; s < 5; s++ {
		if s == ps {
			continue
		}
		d := effectDefs[effID(r, s)]
		for _, p := range d.Params {
			fn(s, d, p)
		}
	}
}

func paramKey(slot int, p param) string { return fmt.Sprintf("%d.%d", slot, p.Index) }

func readValues(r []byte) values {
	v := values{Cost: int(le.Uint16(r[136:])), Cast: int(le.Uint16(r[132:])), Delay: int(le.Uint16(r[134:])),
		Stun: float64(math.Float32frombits(le.Uint32(r[128:]))), Effects: map[string]int{}}
	if s, _ := powerSlot(r); s >= 0 {
		v.Power = int(le.Uint32(effVal(r, s)))
	}
	eachParam(r, func(slot int, _ effectDef, p param) {
		v.Effects[paramKey(slot, p)] = int(le.Uint32(effectVal(r, slot, p.Index)))
	})
	return v
}

func listEffects(r []byte) []effect {
	out, last := []effect{}, -1
	eachParam(r, func(slot int, d effectDef, p param) {
		if slot != last {
			out, last = append(out, effect{Name: d.Name, Group: d.Group}), slot
		}
		e := &out[len(out)-1]
		e.Params = append(e.Params, effectParam{paramKey(slot, p), p.Kind})
	})
	return out
}

func inRange(name string, v, max float64) error {
	if math.IsNaN(v) || v < 0 || v > max {
		return fmt.Errorf("%s must be between 0 and %.0f", name, max)
	}
	return nil
}

func applyEdit(r []byte, e edit) error {
	if len(e.Elements) > 0 || e.Slots != nil || len(e.Flats) > 0 {
		return errors.New("only quartz have these values")
	}
	if e.Power != nil {
		s, _ := powerSlot(r)
		if s < 0 {
			return errors.New("this skill has no power value")
		}
		if err := inRange("Power", float64(*e.Power), 99999); err != nil {
			return err
		}
		le.PutUint32(effVal(r, s), uint32(*e.Power))
	}
	for _, f := range []struct {
		n string
		p *int
		o int
	}{{"Cost", e.Cost, 136}, {"Cast time", e.Cast, 132}, {"Delay", e.Delay, 134}} {
		if f.p == nil {
			continue
		}
		if err := inRange(f.n, float64(*f.p), 9999); err != nil {
			return err
		}
		le.PutUint16(r[f.o:], uint16(*f.p))
	}
	if e.Stun != nil {
		if err := inRange("Stun", *e.Stun, 99999); err != nil {
			return err
		}
		le.PutUint32(r[128:], math.Float32bits(float32(*e.Stun)))
	}
	left := len(e.Effects)
	var err error
	eachParam(r, func(slot int, d effectDef, p param) {
		v, ok := e.Effects[paramKey(slot, p)]
		if !ok || err != nil {
			return
		}
		left--
		if err = inRange(d.Name+" "+p.Kind, float64(v), paramMax[p.Kind]); err == nil {
			le.PutUint32(effectVal(r, slot, p.Index), uint32(v))
		}
	})
	if err == nil && left > 0 {
		err = errors.New("this skill has no such effect")
	}
	return err
}

// rankIcon returns the icon the game uses for a power value, such as S or SS.
func rankIcon(t []byte, power int) (uint16, bool) {
	s, l, c, err := section(t, "SkillPowerIcon")
	if err != nil || l != 16 || c == 0 {
		return 0, false
	}
	best, icon := -1, uint16(0)
	low, lowIcon := -1, uint16(0)
	for i := 0; i < c; i++ {
		p, ic := int(le.Uint32(t[s+i*l:])), uint16(le.Uint32(t[s+i*l+4:]))
		if p <= power && p > best {
			best, icon = p, ic
		}
		if low < 0 || p < low {
			low, lowIcon = p, ic
		}
	}
	if best < 0 {
		icon = lowIcon
	}
	return icon, true
}

// The rank shown in the game is stored per skill, apart from its power.
func rankBytes(r []byte) []byte { return r[142:144] }

func setRank(t, r []byte) {
	s, kind := powerSlot(r)
	if kind != "damage" {
		return
	}
	if ic, ok := rankIcon(t, int(le.Uint32(effVal(r, s)))); ok {
		le.PutUint16(rankBytes(r), ic)
	}
}

// staleRanks reports whether a skill's power was changed without updating its rank,
// which versions up to 1.0.1 did.
func staleRanks(t *tableFile) bool {
	cs, _, _ := t.split(t.cur)
	ors, _, _ := t.split(t.orig)
	cur, err := rows(cs)
	if err != nil {
		return false
	}
	orig, err := rows(ors)
	if err != nil {
		return false
	}
	for i, r := range cur {
		s, kind := powerSlot(r)
		if !editable(r) || kind != "damage" || bytes.Equal(effVal(r, s)[:4], effVal(orig[i], s)[:4]) {
			continue
		}
		if ic, ok := rankIcon(cs, int(le.Uint32(effVal(r, s)))); ok && ic != le.Uint16(rankBytes(r)) {
			return true
		}
	}
	return false
}

// buildTable returns the original table with the edits applied.
func buildTable(orig []byte, edits map[string]edit) ([]byte, error) {
	t := append([]byte(nil), orig...)
	rs, err := rows(t)
	if err != nil {
		return nil, err
	}
	done := 0
	for _, r := range rs {
		if e, ok := edits[rowKey(r)]; ok && editable(r) {
			if err := applyEdit(r, e); err != nil {
				return nil, err
			}
			if e.Power != nil {
				setRank(t, r)
			}
			done++
		}
	}
	if done != len(edits) {
		return nil, errors.New("some of these skills are not in your version of the game")
	}
	return t, nil
}

// The set of values the app edits has grown. Each generation gives the same game a
// different fingerprint, so older ones are kept to find the backups they made.
const (
	gen1   = 1 // 1.0.0: power, cost, timing, stun and ailments
	gen2   = 2 // 1.0.1: every effect
	gen3   = 3 // 1.0.2: the rank icon as well
	gen4   = 4 // 1.1.0: quartz as well
	gen5   = 5 // 1.2.0: the turns of ailments as well
	gen6   = 6 // 1.3.0: the effects of quartz as well
	genNow = gen6
)

// normalise blanks every value that the given generation of this app can edit, and
// returns the tables joined. The quartz table and the item table may be empty.
func normalise(skills, quartz, items []byte, gen int) ([]byte, error) {
	c := append(append(append([]byte(nil), skills...), quartz...), items...)
	if gen >= gen4 && len(quartz) > 0 {
		qs, err := quartzRows(c[len(skills) : len(skills)+len(quartz)])
		if err != nil {
			return nil, err
		}
		for _, r := range qs {
			copy(r[quartzOff:quartzOff+elements], make([]byte, elements))
		}
	}
	if gen >= gen6 && len(items) > 0 {
		for _, r := range itemRows(c[len(skills)+len(quartz):]) {
			if r[itemKind] == quartzKind {
				blankEffects(r)
			}
		}
	}
	rs, err := rows(c[:len(skills)])
	if err != nil {
		return nil, err
	}
	for _, r := range rs {
		if !editable(r) {
			continue
		}
		if s, kind := powerSlot(r); s >= 0 {
			le.PutUint32(effVal(r, s), 0)
			if gen >= gen3 && kind == "damage" {
				copy(rankBytes(r), []byte{0, 0})
			}
		}
		eachParam(r, func(slot int, d effectDef, p param) {
			ailment := d.Group == "ailment"
			if ailment && p.Kind == "chance" || !ailment && gen >= gen2 || gen >= gen5 {
				le.PutUint32(effectVal(r, slot, p.Index), 0)
			}
		})
		copy(r[128:138], make([]byte, 10))
	}
	return c, nil
}

var gameVersion = regexp.MustCompile(`\x00Ver\. ?(\d+(?:\.\d+)+\w*)\x00`)

var languages = []string{"_en", "", "_de", "_es", "_fr"}

func openTable(pac, lang, backups string) (*tableFile, error) {
	b, err := os.ReadFile(pac)
	if err != nil {
		return nil, err
	}
	if len(b) < 16 || string(b[:4]) != "FPAC" {
		return nil, errors.New(filepath.Base(pac) + " is not a game archive this app knows")
	}
	n := int(le.Uint32(b[4:]))
	find := func(name string) part {
		for i := 0; i < n && 16+(i+1)*32 <= len(b); i++ {
			e := b[16+i*32:]
			if cstr(b, le.Uint64(e[8:])) != "table"+lang+"/"+name {
				continue
			}
			p := part{int64(le.Uint64(e[24:])), int64(le.Uint64(e[16:]))}
			if p.size <= 0 || p.off <= 0 || p.off > int64(len(b)) || p.size > int64(len(b))-p.off {
				break
			}
			return p
		}
		return part{}
	}
	data := func(p part) []byte { return b[p.off : p.off+p.size] }

	t := &tableFile{pac: pac, lang: lang, parts: []part{find("t_skill.tbl")}}
	if t.parts[0].size == 0 {
		return nil, errors.New(filepath.Base(pac) + " has no skill table")
	}
	if q := find("t_orbment.tbl"); q.size > 0 {
		if _, err := quartzRows(data(q)); err == nil {
			t.parts = append(t.parts, q)
			if i := find("t_item.tbl"); i.size > 0 && len(itemRows(data(i))) > 0 {
				t.parts = append(t.parts, i)
			}
		}
	}
	for _, p := range t.parts {
		t.cur = append(t.cur, data(p)...)
	}
	if p := find("t_item.tbl"); p.size > 0 {
		t.items = append([]byte(nil), data(p)...)
	}
	if m := gameVersion.FindSubmatch(b); m != nil {
		t.version = string(m[1])
	}

	skills, quartz, items := t.split(t.cur)
	blank := func(joined []byte, gen int) ([]byte, error) {
		s, q, i := t.split(joined)
		return normalise(s, q, i, gen)
	}
	norm, err := blank(t.cur, genNow)
	if err != nil {
		return nil, err
	}
	// fingerprint identifies the whole archive with the given tables in place of its own.
	fingerprint := func(tables []byte) string {
		c := append([]byte(nil), b...)
		for _, p := range t.parts {
			copy(c[p.off:], tables[:p.size])
			tables = tables[p.size:]
		}
		h := sha256.Sum256(c)
		return hex.EncodeToString(h[:])[:20]
	}
	t.base = fingerprint(norm)

	// The first time a game version is seen, its tables are kept as the original.
	path := func(base string) string { return filepath.Join(backups, "table"+lang+"-"+base+".tbl") }
	bp := path(t.base)
	for gen := genNow; gen >= gen1 && t.orig == nil; gen-- {
		n, err := blank(t.cur, gen)
		if err != nil {
			return nil, err
		}
		p := path(fingerprint(n))
		o, err := os.ReadFile(p)
		if os.IsNotExist(err) {
			continue
		} else if err != nil {
			return nil, err
		}
		if gen < gen4 && len(o) == len(skills) {
			o = append(o, quartz...) // older versions never changed quartz
		}
		if gen < gen6 && len(o) == len(skills)+len(quartz) {
			o = append(o, items...) // or items
		}
		bad := errors.New("the saved backup does not match the game: " + p)
		if len(o) != len(t.cur) {
			return nil, bad
		}
		if on, err := blank(o, genNow); err != nil || !bytes.Equal(on, norm) {
			return nil, bad
		}
		t.orig = o
		if gen == genNow {
			return t, nil
		}
	}
	if t.orig == nil {
		t.orig = append([]byte(nil), t.cur...)
	}
	if err := os.MkdirAll(backups, 0o755); err != nil {
		return nil, err
	}
	if err := os.WriteFile(bp+".tmp", t.orig, 0o644); err != nil {
		return nil, err
	}
	return t, os.Rename(bp+".tmp", bp)
}

func openAll(pacDir, backups string) ([]*tableFile, error) {
	var out []*tableFile
	for _, l := range languages {
		p := filepath.Join(pacDir, "table"+l+".pac")
		if _, err := os.Stat(p); os.IsNotExist(err) {
			continue
		}
		t, err := openTable(p, l, backups)
		if err != nil {
			return nil, err
		}
		out = append(out, t)
	}
	if len(out) == 0 {
		return nil, errors.New("no table files found in " + pacDir)
	}
	return out, nil
}

// writeAll puts the new tables into the game. Every file is opened and checked
// before the first write, and all are put back if any write fails.
func writeAll(ts []*tableFile, next [][]byte) error {
	fs := make([]*os.File, len(ts))
	defer func() {
		for _, f := range fs {
			if f != nil {
				f.Close()
			}
		}
	}()
	buf := func(t *tableFile, f *os.File) ([]byte, error) {
		var all []byte
		for _, p := range t.parts {
			b := make([]byte, p.size)
			if _, err := io.ReadFull(io.NewSectionReader(f, p.off, p.size), b); err != nil {
				return nil, err
			}
			all = append(all, b...)
		}
		return all, nil
	}
	put := func(t *tableFile, f *os.File, b []byte) error {
		for _, p := range t.parts {
			if _, err := f.WriteAt(b[:p.size], p.off); err != nil {
				return err
			}
			b = b[p.size:]
		}
		return nil
	}
	for i, t := range ts {
		if len(next[i]) != len(t.cur) {
			return errors.New("internal check failed: table size changed")
		}
		f, err := os.OpenFile(t.pac, os.O_RDWR, 0)
		if err != nil {
			return err
		}
		fs[i] = f
		if b, err := buf(t, f); err != nil || !bytes.Equal(b, t.cur) {
			return errStale
		}
	}
	for i, t := range ts {
		err := put(t, fs[i], next[i])
		if err == nil {
			err = fs[i].Sync()
		}
		if err == nil {
			var b []byte
			if b, err = buf(t, fs[i]); err == nil && !bytes.Equal(b, next[i]) {
				err = errors.New("the file did not read back correctly")
			}
		}
		if err != nil {
			for j := 0; j <= i; j++ {
				put(ts[j], fs[j], ts[j].cur)
			}
			return fmt.Errorf("saving failed and the game files were put back: %w", err)
		}
	}
	for i, t := range ts {
		t.cur = append([]byte(nil), next[i]...)
	}
	return nil
}

var errStale = errors.New("the game files changed while this app was open. Reload and try again")

func listSkills(t *tableFile) ([]skill, []grade, error) {
	cs, _, _ := t.split(t.cur)
	ors, _, _ := t.split(t.orig)
	cr, err := rows(cs)
	if err != nil {
		return nil, nil, err
	}
	or, err := rows(ors)
	if err != nil {
		return nil, nil, err
	}
	var out []skill
	for i, r := range cr {
		if !editable(r) {
			continue
		}
		_, kind := powerSlot(r)
		ch := int(int32(le.Uint32(r[2:])))
		if ch == 65535 {
			ch = -1
		}
		out = append(out, skill{Key: rowKey(r), Name: cstr(cs, le.Uint64(r[152:])),
			Desc: cstr(cs, le.Uint64(r[168:])), Char: ch, Cat: int(r[16]), Element: int(r[17]),
			Kind: kind, Effects: listEffects(r), Orig: readValues(or[i]), Game: readValues(r)})
	}
	var gs []grade
	if s, l, c, err := section(cs, "SkillPowerIcon"); err == nil && l == 16 {
		for i := 0; i < c; i++ {
			g := cs[s+i*l:]
			gs = append(gs, grade{int(le.Uint32(g)), cstr(cs, le.Uint64(g[8:]))})
		}
	}
	return out, gs, nil
}
