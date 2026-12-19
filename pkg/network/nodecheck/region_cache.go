package nodecheck

import "context"

const (
	maxConcurrentRegionLookups = 6
	maxCountryListAttempts     = 3
)

type exitRegionEntry struct {
	done    chan struct{}
	code    string
	country string
	limited bool
	ok      bool
}

func (r *run) acquireTermsSlot(ctx context.Context) chan struct{} {
	r.termsMu.Lock()
	if r.termsSem == nil {
		r.termsSem = make(chan struct{}, maxConcurrentRegionLookups)
	}
	sem := r.termsSem
	r.termsMu.Unlock()
	select {
	case sem <- struct{}{}:
		return sem
	case <-ctx.Done():
		return nil
	}
}

func (r *run) ensureCountries(ctx context.Context, p *Probe) []string {
	for {
		r.termsMu.Lock()
		if len(r.countries) > 0 {
			list := r.countries
			r.termsMu.Unlock()
			return list
		}
		if r.countriesWait != nil {
			wait := r.countriesWait
			r.termsMu.Unlock()
			select {
			case <-wait:
				continue
			case <-ctx.Done():
				return nil
			}
		}
		if r.regionAttempts >= maxCountryListAttempts || ctx.Err() != nil {
			r.termsMu.Unlock()
			return nil
		}
		r.regionAttempts++
		wait := make(chan struct{})
		r.countriesWait = wait
		r.termsMu.Unlock()

		fetched := r.Regions.CountriesForCheck(ctx, p.client)

		r.termsMu.Lock()
		if len(fetched) > 0 {
			r.countries = fetched
		}
		r.countriesWait = nil
		close(wait)
		list := r.countries
		r.termsMu.Unlock()
		return list
	}
}

// claimExit 对同一出口复用已完成和在途的查询。限流后允许读缓存，禁止发起新查询。
func (r *run) claimExit(exit string) (entry *exitRegionEntry, owner bool) {
	r.termsMu.Lock()
	defer r.termsMu.Unlock()
	if existing := r.exitRegions[exit]; existing != nil {
		return existing, false
	}
	if r.limited {
		return nil, false
	}
	if r.exitRegions == nil {
		r.exitRegions = make(map[string]*exitRegionEntry)
	}
	entry = &exitRegionEntry{done: make(chan struct{})}
	r.exitRegions[exit] = entry
	return entry, true
}

// checkRegion 按出口 IP 去重，遇到 429 时停止尚未发出的查询。
func (r *run) checkRegion(ctx context.Context, p *Probe, c *candidate) {
	countries := r.ensureCountries(ctx, p)
	if len(countries) == 0 {
		c.result.Status = "region_unknown"
		return
	}

	var owned *exitRegionEntry
	if c.exit != "" {
		entry, owner := r.claimExit(c.exit)
		switch {
		case entry == nil:
			c.result.Status = "deferred"
			return
		case owner:
			owned = entry
			defer close(entry.done)
		default:
			select {
			case <-entry.done:
			case <-ctx.Done():
				return
			}
			if entry.limited {
				c.result.Status = "deferred"
				return
			}
			if entry.ok {
				applyRegionOutcome(c, entry.code, entry.country, countries)
				return
			}
		}
	}

	// 等待并发槽位期间，其他查询也可能已收到限流信号。
	if r.deferIfLimited(c, owned) {
		return
	}
	slots := r.acquireTermsSlot(ctx)
	if slots == nil {
		return
	}
	defer func() { <-slots }()
	if r.deferIfLimited(c, owned) {
		return
	}

	code, country, limited := p.Region(ctx)
	r.termsMu.Lock()
	if limited {
		r.limited = true
	}
	if owned != nil {
		owned.code, owned.country, owned.limited = code, country, limited
		owned.ok = !limited && (code != "" || country != "")
		if !owned.ok && !limited {
			delete(r.exitRegions, c.exit)
		}
	}
	r.termsMu.Unlock()
	if limited {
		c.result.Status = "region_limited"
		return
	}
	applyRegionOutcome(c, code, country, countries)
}

func (r *run) deferIfLimited(c *candidate, owned *exitRegionEntry) bool {
	r.termsMu.Lock()
	limited := r.limited
	r.termsMu.Unlock()
	if limited {
		if owned != nil {
			owned.limited = true
		}
		c.result.Status = "deferred"
	}
	return limited
}

func applyRegionOutcome(c *candidate, code, country string, countries []string) {
	c.result.Region = code
	c.result.Status = regionStatus(code, country, countries)
	if code == "" && c.result.Status == "candidate" {
		c.result.Region = SafeLabel(country)
	}
}
