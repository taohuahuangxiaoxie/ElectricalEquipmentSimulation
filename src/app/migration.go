package app

import (
	"maps"

	"mcgrid/domain"
)

// Version zero predates PV and charger support. A versioned station may
// intentionally contain only the original four units.
const recordVersion = 1

// extendLegacyNingjia runs only after validating the old configuration and
// its readings. New counters start at the saved instant, with no backfill.
func (r *Record) extendLegacyNingjia() bool {
	if r.Config.Broker.Enabled || len(r.Config.Units) != 4 {
		return false
	}
	template := domain.Ningjia()
	if r.Config.SiteID != template.SiteID || len(template.Units) != 6 ||
		template.Units[4].Kind != "pv" || template.Units[5].Kind != "charger" {
		return false
	}
	additions := template.Units[4:]
	template.Units = template.Units[:4]
	if !maps.Equal(topology(r.Config), topology(template)) {
		return false
	}
	r.Config.Units = append(r.Config.Units, additions...)
	for _, u := range additions {
		r.State.Units[u.ID] = &domain.Reading{}
		for _, d := range u.Devices {
			r.State.Devices[d.ID] = &domain.Reading{}
		}
	}
	return true
}

type node struct {
	kind, parent string
	feeder       bool
}

// Validated station IDs are unique across units, devices, feeders and lines.
// Compare membership by ID, independent of order, labels, ratings and plans.
func topology(s domain.Station) map[string]node {
	nodes := make(map[string]node)
	for _, u := range s.Units {
		nodes[u.ID] = node{kind: u.Kind}
		for _, d := range u.Devices {
			nodes[d.ID] = node{kind: d.Kind, parent: u.ID}
		}
		if f := u.Feeder; f != nil {
			nodes[f.ID] = node{kind: f.Kind, parent: u.ID, feeder: true}
		}
	}
	for _, m := range s.Meters {
		nodes[m.ID] = node{kind: m.Kind}
	}
	return nodes
}
