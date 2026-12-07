package save

import (
	"errors"
	"math"
	"strconv"
)

// None of the 67 current card configurations uses a retired Stay Ahead modifier.
// Unknown active cards/items could do so; leave their meter behavior untouched.
func meterSafe(d *Document) error {
	cards, e := cardState(d)
	if e != nil {
		return e
	}
	known := map[string]bool{}
	for _, c := range cardsCatalog {
		known[c.ID] = true
	}
	for id, v := range cards {
		n, _ := strconv.Atoi(v.Value)
		if n > 0 && !known[id] {
			return errors.New("early-payment ring changes require a recognized card hand")
		}
	}
	equipped, e := readList(d, "/prestigeShopData/equippedItems", false)
	if e != nil {
		return e
	}
	known = map[string]bool{}
	for _, i := range prestigeItems {
		known[i.ID] = true
	}
	for id := range equipped.Present {
		if id != "" && !known[id] {
			return errors.New("early-payment ring changes require recognized equipped items")
		}
	}
	started := d.Get("/earlyPaymentData/meterStarted")
	days, e := strconv.ParseFloat(d.Get("/earlyPaymentData/daysEarlyCollected"), 32)
	if e != nil || math.IsNaN(days) || math.IsInf(days, 0) || days < 0 || (started != "true" && started != "false") {
		return errors.New("early-payment meter is missing or out of range; load and save in the game first")
	}
	if _, e := strconv.ParseInt(d.Get("/billData/lastDaysPaidEarly"), 10, 32); e != nil {
		return errors.New("last early-payment day count is missing or malformed")
	}
	return nil
}
func activeMeterRing(d *Document) bool {
	list, e := readList(d, "/prestigeShopData/equippedItems", false)
	if e != nil {
		return false
	}
	for id := range list.Present {
		if meterItem(id) {
			return true
		}
	}
	return false
}
func applyMeter(before, after *Document) ([]byte, []Change, error) {
	if e := meterSafe(before); e != nil {
		return nil, nil, e
	}
	if e := meterSafe(after); e != nil {
		return nil, nil, e
	}
	edits := map[string]string{}
	days, _ := strconv.ParseFloat(before.Get("/earlyPaymentData/daysEarlyCollected"), 32)
	started := before.Get("/earlyPaymentData/meterStarted") == "true" || days > 0 || activeMeterRing(before)
	if activeMeterRing(after) {
		if !started {
			n, _ := strconv.ParseInt(before.Get("/billData/lastDaysPaidEarly"), 10, 32)
			if n < 0 {
				n = 0
			}
			edits["/earlyPaymentData/daysEarlyCollected"] = strconv.FormatFloat(float64(float32(n)), 'f', -1, 32)
			edits["/earlyPaymentData/meterStarted"] = "true"
		}
	} else if started {
		edits["/earlyPaymentData/daysEarlyCollected"] = "0"
		edits["/earlyPaymentData/meterStarted"] = "false"
	}
	return (Schema{Fields: []Field{{ID: "/earlyPaymentData/daysEarlyCollected", Name: "Early-payment days", Kind: "number", Min: "0"}, {ID: "/earlyPaymentData/meterStarted", Name: "Early-payment meter running", Kind: "switch"}}}).Apply(after, edits)
}
