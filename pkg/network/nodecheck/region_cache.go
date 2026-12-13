package nodecheck

import (
	"context"
	"time"
)

const maxConcurrentRegionLookups = 6

type exitRegionEntry struct {
	done    chan struct{}
	code    string
	country string
	limited bool
	ok      bool
}

func (r *run) acquireTermsSlot(ctx context.Context) bool {
	r.termsMu.Lock()
	if r.termsSem == nil {
		r.termsSem = make(chan struct{}, maxConcurrentRegionLookups)
	}
	sem := r.termsSem
	r.termsMu.Unlock()
	select {
	case sem <- struct{}{}:
		return true
	case <-ctx.Done():
		return false
	}
}

func (r *run) releaseTermsSlot() {
	r.termsMu.Lock()
	sem := r.termsSem
	r.termsMu.Unlock()
	if sem != nil {
		<-sem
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
		if r.regionAttempts >= 3 || ctx.Err() != nil {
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

// checkRegion 按出口 IP 并发查询并去重复用地区结果：
// 同一出口只查一次 Google Terms；不同出口最多 6 路并发；遇到 429 立即熔断未开始的查询。
func (r *run) checkRegion(ctx context.Context, p *Probe, c *candidate) {
	countries := r.ensureCountries(ctx, p)
	if len(countries) == 0 {
		c.result.Status = "region_unknown"
		return
	}

	var entry *exitRegionEntry
	var owner bool
	if c.exit != "" {
		r.termsMu.Lock()
		if r.exitRegions == nil {
			r.exitRegions = make(map[string]*exitRegionEntry)
		}
		if existing, exists := r.exitRegions[c.exit]; exists {
			entry = existing
		} else if r.limited {
			r.termsMu.Unlock()
			c.result.Status = "deferred"
			return
		} else {
			entry = &exitRegionEntry{done: make(chan struct{})}
			r.exitRegions[c.exit] = entry
			owner = true
		}
		r.termsMu.Unlock()

		if !owner {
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

	r.termsMu.Lock()
	if r.limited {
		if owner && entry != nil {
			entry.limited = true
			close(entry.done)
		}
		r.termsMu.Unlock()
		c.result.Status = "deferred"
		return
	}
	wait := time.Until(r.nextTerms)
	r.termsMu.Unlock()

	if wait > 0 {
		select {
		case <-ctx.Done():
			if owner && entry != nil {
				close(entry.done)
			}
			return
		case <-time.After(wait):
		}
	}

	if !r.acquireTermsSlot(ctx) {
		if owner && entry != nil {
			close(entry.done)
		}
		return
	}
	defer r.releaseTermsSlot()

	r.termsMu.Lock()
	if r.limited {
		if owner && entry != nil {
			entry.limited = true
			close(entry.done)
		}
		r.termsMu.Unlock()
		c.result.Status = "deferred"
		return
	}
	r.termsMu.Unlock()

	code, country, limited := p.Region(ctx)

	r.termsMu.Lock()
	if limited {
		r.limited = true
	}
	if owner && entry != nil {
		entry.code = code
		entry.country = country
		entry.limited = limited
		entry.ok = !limited && (code != "" || country != "")
		if !entry.ok && !limited {
			delete(r.exitRegions, c.exit)
		}
		close(entry.done)
	}
	r.termsMu.Unlock()

	if limited {
		c.result.Status = "region_limited"
		return
	}
	applyRegionOutcome(c, code, country, countries)
}

func applyRegionOutcome(c *candidate, code, country string, countries []string) {
	c.result.Region = code
	c.result.Status = regionStatus(code, country, countries)
	if code == "" && c.result.Status == "candidate" {
		c.result.Region = SafeLabel(country)
	}
}
