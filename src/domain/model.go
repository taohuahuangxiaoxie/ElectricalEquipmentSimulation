// Package domain models a site, its daily schedule and the simulated measurements.
package domain

import "time"

var China = time.FixedZone("CST", 8*3600)

type Station struct {
	SiteID       string   `json:"siteId"`
	Name         string   `json:"name"`
	GatewayID    string   `json:"gatewayId"`
	Units        []Unit   `json:"units"`
	Meters       []Device `json:"meters"` // incoming lines
	GridDisabled bool     `json:"gridDisabled,omitempty"`
	Broker       Broker   `json:"broker"`
}

type Broker struct {
	Enabled     bool   `json:"enabled"`
	URL         string `json:"url"`
	Username    string `json:"username"`
	Password    string `json:"password,omitempty"`
	HasPassword bool   `json:"hasPassword,omitempty"`
	Interval    int    `json:"interval"` // real seconds
}

type Unit struct {
	ID      string   `json:"id"`
	Name    string   `json:"name"`
	Kind    string   `json:"kind"` // storage, load, pv, charger
	Devices []Device `json:"devices"`
	Feeder  *Device  `json:"feeder"` // storageMeter or loadMeter
	MinSOC  float64  `json:"minSoc"`
	MaxSOC  float64  `json:"maxSoc"`
	Plan    []Period `json:"plan"`
}

type Device struct {
	Share       float64 `json:"share,omitempty"`
	ID          string  `json:"id"`
	Name        string  `json:"name"`
	Kind        string  `json:"kind"` // ems / ac, light, loadMeter / inverter / charger
	RatedKW     float64 `json:"ratedKw"`
	CapacityKWh float64 `json:"capacityKwh"`
	InitialSOC  float64 `json:"initialSoc"`
}

type Period struct {
	Start string  `json:"start"`
	End   string  `json:"end"`
	Power float64 `json:"power"` // kW: storage + discharge, - charge. Other units nonnegative.
}

type State struct {
	Time           time.Time           `json:"time"`
	Devices        map[string]*Reading `json:"devices"`
	Units          map[string]*Reading `json:"units"`
	Storage        Reading             `json:"storage"`
	Load           Reading             `json:"load"`
	PV             Reading             `json:"pv"`
	Charger        Reading             `json:"charger"`
	Grid           Reading             `json:"grid"` // positive import: Usage. Negative export: Discharge.
	MonthMaxDemand float64             `json:"monthMaxDemand"`
}

type Reading struct {
	Power           float64 `json:"power"`
	Target          float64 `json:"target"`
	SOC             float64 `json:"soc"`
	Charge          float64 `json:"charge"`
	Discharge       float64 `json:"discharge"`
	Usage           float64 `json:"usage"`
	Generation      float64 `json:"generation"`
	DayCharge       float64 `json:"dayCharge"`
	DayDischarge    float64 `json:"dayDischarge"`
	DayUsage        float64 `json:"dayUsage"`
	DayGeneration   float64 `json:"dayGeneration"`
	HourGeneration  float64 `json:"hourGeneration"`
	GenerationHours float64 `json:"generationHours"`
	MonthHours      float64 `json:"monthHours"`
	// Current charger device session. Idle devices have no active session.
	ChargingSince int64   `json:"chargingSince,omitempty"`
	SessionHours  float64 `json:"sessionHours,omitempty"`
	SessionUsage  float64 `json:"sessionUsage,omitempty"`
	// Positive instantaneous demand in kW, first observed time in Unix ms.
	MonthMaxDemand     float64 `json:"monthMaxDemand"`
	MonthMinDemand     float64 `json:"monthMinDemand"`
	MonthMaxDemandTime int64   `json:"monthMaxDemandTime"`
	MonthMinDemandTime int64   `json:"monthMinDemandTime"`
	// Cumulative kWh ordered as 尖、峰、平、谷、深谷. ChargeBands sums to
	// Charge for storage and Usage for consumers and grid imports.
	ChargeBands    [5]float64 `json:"chargeBands"`
	DischargeBands [5]float64 `json:"dischargeBands"`
}
