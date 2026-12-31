package main

import (
	"errors"
	"fmt"
	"strconv"
	"strings"
)

// Quartz live in the QuartzParam section of t_orbment.tbl. Each row starts with the item ID,
// and has one byte per element at quartzOff: earth, water, fire, wind, time, space, mirage.
// The game adds these up along an orbment line and compares the totals with what an art needs.
const (
	quartzRow   = 40
	quartzOff   = 30
	elements    = 7
	elementMax  = 99
	quartzKey   = "quartz-"
	itemRow     = 232
	itemMarks   = 8   // offset of a text with letters, see fixedText
	itemKind    = 24  // quartzKind for quartz
	itemElement = 30  // main element, 1 to 7
	itemSlots   = 44  // five effects of four numbers: ID and three values
	itemFlats   = 128 // flat stats, see flatStats
	itemName    = 200 // offset of the name's text
	itemDesc    = 208
	quartzKind  = 18
	slotCount   = 5
	slotSize    = 16
)

// quartzSlots holds the effects of a quartz: ID and three values each. An ID of 0 is a free slot.
type quartzSlots [slotCount][4]int

type quartzValues struct {
	Elements [elements]int       `json:"elements"`
	Slots    quartzSlots         `json:"slots"`
	Flats    [len(flatStats)]int `json:"flats"`
}
type quartz struct {
	Key     string       `json:"key"`
	Name    string       `json:"name"`
	Desc    string       `json:"desc"`
	Element int          `json:"element"`
	Orig    quartzValues `json:"orig"`
	Game    quartzValues `json:"game"`
}

func quartzRows(t []byte) ([][]byte, error) {
	s, l, c, err := section(t, "QuartzParam")
	if err != nil {
		return nil, err
	}
	if l != quartzRow {
		return nil, errors.New("this game version stores quartz differently")
	}
	out := make([][]byte, c)
	for i := range out {
		out[i] = t[s+i*l : s+(i+1)*l]
	}
	return out, nil
}

func keyOfQuartz(r []byte) string { return fmt.Sprintf("%s%d", quartzKey, le.Uint16(r)) }

// readQuartz takes a quartz's row in the quartz table and its row in the item table, which may be nil.
func readQuartz(r, item []byte) (v quartzValues) {
	for i := range v.Elements {
		v.Elements[i] = int(r[quartzOff+i])
	}
	if item != nil {
		v.Slots = readSlots(item)
		for i, f := range flatStats {
			v.Flats[i] = int(int32(le.Uint32(item[itemFlats+f.at:])))
		}
	}
	return v
}

// buildQuartz returns the original quartz table with the edits applied.
func buildQuartz(orig []byte, edits map[string]edit) ([]byte, error) {
	t := append([]byte(nil), orig...)
	if len(edits) == 0 {
		return t, nil
	}
	rs, err := quartzRows(t)
	if err != nil {
		return nil, err
	}
	done := 0
	for _, r := range rs {
		e, ok := edits[keyOfQuartz(r)]
		if !ok {
			continue
		}
		done++
		for k, v := range e.Elements {
			n, err := strconv.Atoi(k)
			if err != nil || n < 1 || n > elements {
				return nil, errors.New("unknown element")
			}
			if err := inRange("Element value", float64(v), elementMax); err != nil {
				return nil, err
			}
			r[quartzOff+n-1] = byte(v)
		}
	}
	if done != len(edits) {
		return nil, errors.New("some of these quartz are not in your version of the game")
	}
	return t, nil
}

func splitEdits(edits map[string]edit) (skills, quartz map[string]edit) {
	skills, quartz = map[string]edit{}, map[string]edit{}
	for k, e := range edits {
		if strings.HasPrefix(k, quartzKey) {
			quartz[k] = e
		} else {
			skills[k] = e
		}
	}
	return skills, quartz
}

// listQuartz returns nothing when the game version stores quartz in a way this app doesn't know.
func listQuartz(t *tableFile) []quartz {
	out := []quartz{}
	if len(t.parts) < 2 {
		return out
	}
	_, cq, ci := t.split(t.cur)
	_, oq, oi := t.split(t.orig)
	cur, err := quartzRows(cq)
	if err != nil {
		return out
	}
	orig, err := quartzRows(oq)
	if err != nil || len(orig) != len(cur) {
		return out
	}
	items, now, before := byID(t.items), byID(ci), byID(oi)
	for i, r := range cur {
		id := int(le.Uint16(r))
		q := quartz{Key: keyOfQuartz(r), Name: fmt.Sprintf("Quartz %d", id), Orig: readQuartz(orig[i], before[id]), Game: readQuartz(r, now[id])}
		if it := items[id]; it != nil {
			if n := cstr(t.items, le.Uint64(it[itemName:])); n != "" {
				q.Name = n
			}
			q.Desc = strings.ReplaceAll(cstr(t.items, le.Uint64(it[itemDesc:])), "%%", "%")
			q.Element = int(it[itemElement])
		}
		out = append(out, q)
	}
	return out
}
