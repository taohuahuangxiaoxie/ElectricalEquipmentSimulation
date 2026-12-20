package domain

import (
	"errors"
	"fmt"
	"math"
	"regexp"
	"strings"
)

var validID = regexp.MustCompile("^[A-Za-z0-9_-]{1,64}$")

func (s Station) Validate() error {
	if strings.TrimSpace(s.Name) == "" || !validID.MatchString(s.SiteID) {
		return errors.New("请填写站名和有效站点 ID")
	}
	if (s.Broker.Enabled || s.GatewayID != "") && !validID.MatchString(s.GatewayID) {
		return errors.New("上报需填写有效的网关 ID")
	}
	if s.Broker.Interval < 1 || s.Broker.Interval > 3600 {
		return errors.New("上报间隔应为 1 至 3600 秒")
	}
	if s.Broker.Password != "" && strings.TrimSpace(s.Broker.Username) == "" {
		return errors.New("设置密码时需要填写用户名")
	}
	if len(s.Units) < 1 || len(s.Units) > 100 {
		return errors.New("每站应配置 1 至 100 个单元")
	}
	ids := map[string]bool{}
	register := func(id, name string) error {
		if !validID.MatchString(id) || strings.TrimSpace(name) == "" {
			return fmt.Errorf("名称或 ID 不合法，ID 仅允许 1 至 64 位字母、数字、下划线和短横线（%s）", name)
		}
		if ids[id] {
			return fmt.Errorf("站内 ID 重复（%s）", id)
		}
		ids[id] = true
		return nil
	}
	valid := func(v float64) bool { return v >= 1e-6 && v <= 1e9 }
	for _, u := range s.Units {
		if err := register(u.ID, u.Name); err != nil {
			return err
		}
		storage := u.Kind == "storage"
		if !storage && u.Kind != "load" && u.Kind != "pv" && u.Kind != "charger" {
			return errors.New("仅支持储能、负荷、光伏和充电桩单元")
		}
		if storage && !(0 <= u.MinSOC && u.MinSOC < u.MaxSOC && u.MaxSOC <= 100) {
			return fmt.Errorf("%s 的 SOC 上下限不合法", u.Name)
		}
		if len(u.Devices) < 1 || len(u.Devices) > 200 {
			return fmt.Errorf("%s 需要 1 至 200 台设备", u.Name)
		}
		var rated float64
		for _, d := range u.Devices {
			if err := register(d.ID, d.Name); err != nil {
				return err
			}
			if !valid(d.RatedKW) {
				return fmt.Errorf("%s 额定功率无效", d.Name)
			}
			rated += d.RatedKW
			switch u.Kind {
			case "storage":
				if d.Kind != "ems" || !valid(d.CapacityKWh) || !(u.MinSOC <= d.InitialSOC && d.InitialSOC <= u.MaxSOC) {
					return fmt.Errorf("%s 的类型、额定容量或初始 SOC 不合法", d.Name)
				}
			case "load":
				if d.Kind != "light" && d.Kind != "ac" && d.Kind != "loadMeter" {
					return fmt.Errorf("%s 的负荷设备类型错误", d.Name)
				}
			case "pv":
				if d.Kind != "inverter" {
					return fmt.Errorf("%s 应为光伏逆变器", d.Name)
				}
			case "charger":
				if d.Kind != "charger" || (d.CapacityKWh != 0 && !valid(d.CapacityKWh)) {
					return fmt.Errorf("%s 的充电桩类型或车辆电池容量不合法", d.Name)
				}
			}
		}
		if f := u.Feeder; f != nil {
			if !storage && u.Kind != "load" {
				return fmt.Errorf("%s 不支持配置馈线", u.Name)
			}
			if err := register(f.ID, f.Name); err != nil {
				return err
			}
			if f.Kind != u.Kind+"Meter" {
				return fmt.Errorf("%s 的馈线类型不匹配", u.Name)
			}
		}
		if len(u.Plan) > 96 {
			return errors.New("每天最多可设置 96 个时段")
		}
		var occupied [1440]bool
		for i, p := range u.Plan {
			from, to := Minute(p.Start), Minute(p.End)
			if from < 0 || from >= 1440 || to < 0 || from == to || math.Abs(p.Power) > rated+1e-9 || (!storage && p.Power < 0) || math.IsNaN(p.Power) {
				return fmt.Errorf("%s 第 %d 段时间或功率不合法", u.Name, i+1)
			}
			if to < from {
				to += 1440
			}
			for j := from; j < to; j++ {
				if occupied[j%1440] {
					return fmt.Errorf("%s 时段重叠", u.Name)
				}
				occupied[j%1440] = true
			}
		}
	}
	for _, d := range s.Meters {
		if d.Kind != "line" || (d.Share != 0 && !valid(d.Share)) {
			return errors.New("进线类型或分摊权重无效")
		}
		if err := register(d.ID, d.Name); err != nil {
			return err
		}
	}
	if len(ids)-len(s.Units) > 1000 {
		return errors.New("每个场站最多 1000 台设备")
	}
	return nil
}
