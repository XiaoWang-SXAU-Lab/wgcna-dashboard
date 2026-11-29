package regutrace

import "sort"

type siteInterval struct{ start, end uint64 }

func interval(start, end *uint64) []siteInterval {
	if start == nil || end == nil || *start == 0 || *end < *start {
		return nil
	}
	return []siteInterval{{*start, *end}}
}

// Maximum non-overlapping inclusive intervals, irrespective of strand. This
// matches ReguTrace background's independent earliest-finish scheduler.
func independentSiteCount(sites []siteInterval) int {
	sort.Slice(sites, func(i, j int) bool {
		if sites[i].end != sites[j].end {
			return sites[i].end < sites[j].end
		}
		return sites[i].start < sites[j].start
	})
	count := 0
	var last uint64
	for _, site := range sites {
		if count == 0 || site.start > last {
			count++
			last = site.end
		}
	}
	return count
}
