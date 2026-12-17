package space

import "time"

// Group is a burst of items whose adjacent additions are within BurstGap.
// Items are newest-first; Start is the oldest addition and End the newest.
type Group struct {
	Items []Item
	Start time.Time
	End   time.Time
}

// GroupBursts partitions items into adjacent-gap groups, newest group first.
func GroupBursts(items []Item, gap time.Duration) []Group {
	if len(items) == 0 {
		return nil
	}
	if gap <= 0 {
		gap = BurstGap
	}
	sorted := append([]Item(nil), items...)
	sortItems(sorted)
	var groups []Group
	for _, it := range sorted {
		if len(groups) == 0 {
			groups = append(groups, Group{Items: []Item{it}, Start: it.AddedAt, End: it.AddedAt})
			continue
		}
		cur := &groups[len(groups)-1]
		prev := cur.Items[len(cur.Items)-1]
		if prev.AddedAt.Sub(it.AddedAt) <= gap {
			cur.Items = append(cur.Items, it)
			cur.Start = it.AddedAt
			continue
		}
		groups = append(groups, Group{Items: []Item{it}, Start: it.AddedAt, End: it.AddedAt})
	}
	return groups
}

// ActiveBurst returns the newest group when its latest addition is within active
// window of now. Future timestamps are treated as now.
func ActiveBurst(items []Item, now time.Time, gap, window time.Duration) (Group, bool) {
	if gap <= 0 {
		gap = BurstGap
	}
	if window <= 0 {
		window = ActiveWindow
	}
	groups := GroupBursts(items, gap)
	if len(groups) == 0 {
		return Group{}, false
	}
	newest := groups[0]
	last := newest.Items[0].AddedAt
	if last.After(now) {
		return newest, true
	}
	if now.Sub(last) < window {
		return newest, true
	}
	return Group{}, false
}
