package main

import (
	"errors"
	"fmt"
	"sort"
	"strconv"
	"strings"
)

// What a quartz does is in its row of t_item.tbl: five effects, and flat stats. The game goes
// through all five slots of everything someone wears, for each kind of effect, and adds them up
// (cast time and EP cost are multiplied). It also writes the description from these numbers.

// flatStats are at itemFlats in an item row.
var flatStats = [...]struct {
	name string
	at   int
	max  int
}{{"HP", 0, 99999}, {"EP", 4, 9999}, {"STR", 8, 9999}, {"DEF", 12, 9999}, {"ATS", 16, 9999}, {"ADF", 20, 9999},
	{"SPD", 48, 999}, {"MOV", 52, 99}, {"ACC", 32, 999}, {"EVA", 36, 999}, {"AEV", 40, 999}, {"CRT", 44, 999}}

// quartzEffect is an effect that at least one of the game's own quartz has.
type quartzEffect struct {
	ID     int           `json:"id"`
	Name   string        `json:"name"`
	Group  string        `json:"group"`
	Params []quartzParam `json:"params"`
}
type quartzParam struct {
	Index int    `json:"index"` // 1 to 3
	Kind  string `json:"kind"`
	Start int    `json:"start"` // when the effect is added, from the game's own quartz
}

// limits of each kind. normal is what is left of the usual time, less what is taken off a cost.
// bp is in hundredths of a per cent.
var quartzLimits = map[string][2]int{"percent": {0, 999}, "chance": {0, 999}, "turns": {0, 99}, "tier": {0, 3}, "delay": {0, 999},
	"normal": {0, 100}, "less": {0, 100}, "meters": {0, 99}, "bp": {0, 10000}, "seconds": {1, 999}}

var quartzEffects = func() []quartzEffect {
	one := func(kind string, start int) []quartzParam { return []quartzParam{{1, kind, start}} }
	out := []quartzEffect{
		{1001, "Max HP up", "Stats", one("percent", 10)}, {1002, "Max EP up", "Stats", one("percent", 20)},
		{1004, "STR up", "Stats", one("percent", 10)}, {1005, "DEF up", "Stats", one("percent", 10)},
		{1006, "ATS up", "Stats", one("percent", 10)}, {1007, "ADF up", "Stats", one("percent", 10)},
		{1008, "SPD up", "Stats", one("percent", 10)}, {1010, "DEF down", "Stats", one("percent", 5)},
		{1035, "Arts range", "Arts", one("meters", 5)}, {1021, "Cast time", "Arts", one("normal", 70)},
		{1024, "EP cost", "Arts", one("less", 30)}, {1032, "Healing arts", "Arts", one("percent", 30)},
		{1036, "Stun damage", "Attacks", one("percent", 15)},
		{47, "Inflict Impede", "Attacks", one("chance", 30)},
		{45, "Inflict Delay", "Attacks", []quartzParam{{1, "chance", 30}, {2, "delay", 10}}},
	}
	for i, n := range []string{"Poison", "Freeze", "Petrify", "Sleep", "Burn", "Seal", "Mute", "Blind", "Confuse"} {
		out = append(out, quartzEffect{1047 + i, "Inflict " + n, "Attacks", []quartzParam{{1, "chance", 15}, {2, "turns", 0}}})
	}
	out = append(out, quartzEffect{1056, "Inflict Deathblow", "Attacks", one("chance", 10)},
		quartzEffect{1068, "Physical damage as HP falls", "Attacks", one("percent", 200)},
		quartzEffect{1070, "Arts damage as HP falls", "Arts", one("percent", 200)})
	critical := func(id int, name, kind string, start, turns int) quartzEffect {
		return quartzEffect{id, name + " at critical health", "At critical health", []quartzParam{{1, kind, start}, {2, "turns", turns}}}
	}
	for i, n := range []string{"STR", "DEF", "ATS", "ADF", "SPD", "MOV"} {
		e := critical(criticalStats[i], n+" up", "chance", 100, 4)
		e.Params = append(e.Params, quartzParam{3, "tier", 0})
		out = append(out, e)
	}
	return append(out, critical(1064, "HP recovery", "percent", 10, 4), critical(1065, "CP recovery", "percent", 10, 4), critical(1066, "Foresight", "chance", 100, 2),
		quartzEffect{1081, "HP recovery in the field", "Other", []quartzParam{{1, "bp", 50}, {2, "seconds", 1}}},
		quartzEffect{1082, "EP recovery in the field", "Other", []quartzParam{{1, "bp", 50}, {2, "seconds", 1}}},
		quartzEffect{1041, "Sepith from enemies", "Other", one("percent", 30)}, quartzEffect{1042, "Item drops", "Other", one("percent", 50)},
		quartzEffect{1077, "Targeted more in Command Battles", "Other", one("percent", 70)}, quartzEffect{1078, "Targeted less in Command Battles", "Other", one("percent", 70)},
		quartzEffect{1079, "Targeted more in the field", "Other", one("percent", 200)}, quartzEffect{1080, "Targeted less in the field", "Other", one("percent", 200)})
}()

// criticalStats are the effects that raise a stat at critical health. In every language but Japanese,
// the game uses the description so far as a format string when it adds one of these. A "%" from an
// effect before it would make the game read a text that isn't there and crash. So they go first.
var criticalStats = [...]int{1059, 1060, 1061, 1062, 1063, 1088}

func isCriticalStat(id int) bool {
	for _, c := range criticalStats {
		if c == id {
			return true
		}
	}
	return false
}

func itemRows(t []byte) [][]byte {
	s, l, c, err := section(t, "ItemTableData")
	if err != nil || l != itemRow {
		return nil
	}
	out := make([][]byte, c)
	for i := range out {
		out[i] = t[s+i*l : s+(i+1)*l]
	}
	return out
}

func byID(items []byte) map[int][]byte {
	out := map[int][]byte{}
	for _, r := range itemRows(items) {
		out[int(le.Uint32(r))] = r
	}
	return out
}

func readSlots(item []byte) (v quartzSlots) {
	for i := range v {
		for k := range v[i] {
			v[i][k] = int(int32(le.Uint32(item[itemSlots+i*slotSize+k*4:])))
		}
	}
	return v
}

func blankEffects(item []byte) {
	copy(item[itemMarks:], make([]byte, 8))
	copy(item[itemSlots:], make([]byte, slotCount*slotSize))
	for _, f := range flatStats {
		le.PutUint32(item[itemFlats+f.at:], 0)
	}
}

// checkSlots returns the effects as they go into the game: without gaps, and in an order that is
// safe for the game's descriptions.
func checkSlots(want, orig quartzSlots) (quartzSlots, error) {
	if want == orig {
		return orig, nil
	}
	own := map[int][4]int{}
	for _, e := range orig {
		own[e[0]] = e
	}
	var list [][4]int
	seen := map[int]bool{}
	for _, e := range want {
		id := e[0]
		if id == 0 {
			continue
		}
		if seen[id] {
			return want, errors.New("a quartz can't have the same effect twice")
		}
		seen[id] = true
		o, had := own[id]
		var def *quartzEffect
		for i := range quartzEffects {
			if quartzEffects[i].ID == id {
				def = &quartzEffects[i]
			}
		}
		if def == nil && !had {
			return want, errors.New("unknown quartz effect")
		}
		// Values this app has no slider for stay as the game has them.
		keep := [4]int{id, o[1], o[2], o[3]}
		if def != nil {
			for _, p := range def.Params {
				l := quartzLimits[p.Kind]
				if own := had && e[p.Index] == o[p.Index]; !own && (e[p.Index] < l[0] || e[p.Index] > l[1]) {
					return want, fmt.Errorf("%s must be between %d and %d", def.Name, l[0], l[1])
				}
				keep[p.Index] = e[p.Index]
			}
		}
		list = append(list, keep)
	}
	sort.SliceStable(list, func(i, j int) bool { return isCriticalStat(list[i][0]) && !isCriticalStat(list[j][0]) })
	var out quartzSlots
	copy(out[:], list)
	return out, nil
}

// fixedText is the letter in an item's marks that makes the game show the item's own text and not
// one made from its effects. Impede, Scent and Haze have it.
const fixedText = "H"

// buildQuartzItems returns the original item table with the edited effects of quartz.
func buildQuartzItems(orig []byte, edits map[string]edit) ([]byte, error) {
	t := append([]byte(nil), orig...)
	rows := byID(t)
	for k, e := range edits {
		if e.Slots == nil && len(e.Flats) == 0 {
			continue
		}
		id, _ := strconv.Atoi(strings.TrimPrefix(k, quartzKey))
		r := rows[id]
		if r == nil || r[itemKind] != quartzKind {
			return nil, errors.New("this version of the game stores the effects of quartz differently")
		}
		newText := false
		if e.Slots != nil {
			before := readSlots(r)
			after, err := checkSlots(*e.Slots, before)
			if err != nil {
				return nil, err
			}
			for i := range after {
				newText = newText || after[i][0] != before[i][0]
				for k, v := range after[i] {
					le.PutUint32(r[itemSlots+i*slotSize+k*4:], uint32(int32(v)))
				}
			}
			newText = newText || after != before && strings.Contains(cstr(t, le.Uint64(r[itemDesc:])), "%")
		}
	stats:
		for name, v := range e.Flats {
			for _, f := range flatStats {
				if f.name == name {
					if err := inRange(name, float64(v), float64(f.max)); err != nil {
						return nil, err
					}
					le.PutUint32(r[itemFlats+f.at:], uint32(int32(v)))
					newText = true
					continue stats
				}
			}
			return nil, errors.New("unknown stat")
		}
		// The end of the text with the marks is an empty text, so the game writes a new one.
		if o := le.Uint64(r[itemMarks:]); newText && cstr(t, o) == fixedText {
			le.PutUint64(r[itemMarks:], o+uint64(len(fixedText)))
		}
	}
	return t, nil
}

// quartzChoices is what the window needs to know to edit effects. It is empty if this version of
// the game stores them in a way this app doesn't know.
func quartzChoices(t *tableFile) map[string]any {
	if len(t.parts) < 3 {
		return nil
	}
	stats := []map[string]any{}
	for _, f := range flatStats {
		stats = append(stats, map[string]any{"name": f.name, "max": f.max})
	}
	return map[string]any{"effects": quartzEffects, "limits": quartzLimits, "stats": stats, "slots": slotCount}
}
