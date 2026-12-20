package domain

import (
	"fmt"
	"strings"
)

// Ningjia uses the instance IDs in 设备配置 and the hierarchy in 全数看板.
// The order of each ID list is the numeric suffix, not the table's sort order.
func Ningjia() Station {
	makeStorage := func(uid, name, id, ems, fid, feeder string, kw, kwh float64) Unit {
		return Unit{
			ID: uid, Name: name, Kind: "storage", MinSOC: 10, MaxSOC: 90,
			Devices: []Device{{ID: id, Name: ems, Kind: "ems", RatedKW: kw, CapacityKWh: kwh, InitialSOC: 50}},
			Feeder:  &Device{ID: fid, Name: feeder, Kind: "storageMeter"},
			Plan:    []Period{{"00:00", "05:00", -45}, {"08:00", "11:30", 55}, {"12:00", "15:00", -60}, {"17:30", "21:30", 40}},
		}
	}
	ac := Unit{ID: "57xjObOt", Name: "空调负荷单元", Kind: "load", Feeder: &Device{ID: "BHMbZqSW", Name: "空调配电箱AP3", Kind: "loadMeter"},
		Plan: []Period{{"00:00", "07:00", 12}, {"07:00", "09:00", 85}, {"09:00", "18:00", 150}, {"18:00", "22:00", 65}, {"22:00", "24:00", 12}}}
	light := Unit{ID: "qbLBcSfN", Name: "照明负荷单元", Kind: "load", Feeder: &Device{ID: "Up0GN08f", Name: "展厅配电箱AL2", Kind: "loadMeter"},
		Plan: []Period{{"00:00", "07:00", 4}, {"07:00", "18:00", 26}, {"18:00", "22:00", 33.56}, {"22:00", "24:00", 4}}}
	add := func(u *Unit, kind, name string, kw float64, ids string) {
		for i, id := range strings.Fields(ids) {
			u.Devices = append(u.Devices, Device{ID: id, Name: fmt.Sprintf("%s_%d", name, i+1), Kind: kind, RatedKW: kw})
		}
	}
	// Load device kW are simulation allocations, not individual equipment ratings.
	add(&ac, "ac", "空调（室内机）", 2, `
HTwjxYeg YHmcTRYM ovGH6O3k 4bjtcarw ODyTxGUI FnSXTIj5 UzDh8MWY TDHvhOcA h3hXWOku 7FcXgncp
kY2V6NgZ kXKEyNpp 1TydfM97 AfW0JOPu mIsja5B4 BNqref9W TZeGpB3b UCtD6Go4 OEEIIyQG 3WwqjJ3m
UctAfpcd OK7OQ2pZ NchAoNIO CnYGuIUv YOT59XrC tVmFNdq2 2KJrQYK3 bF5ML0dW mdrYMZYt jP1RmQ1P
rE4VE4mG PQXL5RIe X6EJzXZ9 xfraDGLI WxVgagkE OERsGXpw hbOs0jRB MR1YabVR Ip7NJRFU gJoFhC2w
TCpJMUcs UaaeeM2S wSpmbaO8 Wu5aTXoQ mgXEZJrE WVf9SR2J NcQ1OHbL n0fOCnxo 6D05yw4n JbvN0cXa
uRdrUeDY CtGuDX7L Z7AyUZQn Cz4PnZgd cSRLBe2M 8QvRIN69 ujUCXY2q M86U3WZL 8Tt1NwhU Oa3cu7WU
5upRZzOM dUNGsWRa AmEWFp8s a37X2SKG z9hkQfPX buUwP3A2 jkM05dcF wd3jNtWj 0wzDV1Oq 4wc9aX5e
4FCpsQ2N BTgavKqz PrOOj81Y YHUuOO6o mf9Qqazh 3CpwGdfM vfjfpXUA 60ceIenz KzqZdA41 6KEapQ71
kUFqKm3A vFwWccKb`)
	add(&ac, "ac", "空调（室外机）", 6.5, "aZxYjvED vjyRusvx KLrasfuB 9YyzmxMo SSXkVqF5 fpm4uDhK")
	add(&light, "light", "照明", 4.01, "1BktFj6G TNzRwrW9 IIu6yZSY meD6LaFm zeBbR6SW EqMfI6Cd qYwqCCpD Ym2Jemvv exU9zfE3 9NgTnkb4")
	// AC-side schedules are editable examples. The hybrid system's storage
	// already has its own EMS, so neither branch includes its power.
	pv := Unit{ID: "7wrPLHvz", Name: "光储充-光伏单元", Kind: "pv",
		Devices: []Device{{ID: "hgUyP0OA", Name: "光储充-光", Kind: "inverter", RatedKW: 400}}}
	for i, kw := range []float64{16, 64, 136, 216, 280, 332, 360, 312, 244, 164, 80, 24} {
		pv.Plan = append(pv.Plan, Period{fmt.Sprintf("%02d:00", 6+i), fmt.Sprintf("%02d:00", 7+i), kw})
	}
	charger := Unit{ID: "LZquwseh", Name: "光储充-充电单元", Kind: "charger",
		Devices: []Device{{ID: "jdPHRtEO", Name: "光储充-充", Kind: "charger", RatedKW: 120, CapacityKWh: 20}},
		Plan:    []Period{{"08:00", "09:30", 40}, {"11:00", "13:00", 60}, {"15:30", "16:30", 45}, {"18:00", "21:00", 30}}}
	s := Station{SiteID: "TT3nQawN", Name: "宁家服务苏州直营站微零碳项目", GatewayID: "EIBjNE93",
		Units: []Unit{
			makeStorage("n5IRLze6", "储能单元", "fYMuFAsN", "EMS", "dCmzGvv4", "储能馈线2", 115, 232.96),
			makeStorage("o90vXOPp", "光储充-储能单元", "bQWkMcVv", "光储充-储", "4EAUp9sP", "储能馈线1", 100, 206),
			ac, light, pv, charger,
		}, Broker: Broker{Interval: 5}}
	for i, id := range []string{"nmuIx7tN", "wyyfRXMI", "VXrLkkd1", "NKjLfKv8"} {
		s.Meters = append(s.Meters, Device{ID: id, Name: fmt.Sprintf("进线2000_%d", i+1), Kind: "line", Share: 1})
	}
	return s
}
