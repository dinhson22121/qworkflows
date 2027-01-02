package domain

import "slices"

type State struct {
	Host    string   `json:"host"`
	Blocked bool     `json:"blocked"`
	Devices []Device `json:"devices"`
}

func (s State) Find(id string) (Device, bool) {
	for _, d := range s.Devices {
		if d.ID == id {
			return d, true
		}
	}
	return Device{}, false
}

func (s State) Replace(updated Device) State {
	devices := slices.Clone(s.Devices)
	for i, d := range devices {
		if d.ID == updated.ID {
			devices[i] = updated
		}
	}
	return State{Host: s.Host, Blocked: s.Blocked, Devices: devices}
}

func (s State) Without(id string) State {
	var devices []Device
	for _, d := range s.Devices {
		if d.ID != id {
			devices = append(devices, d)
		}
	}
	return State{Host: s.Host, Blocked: s.Blocked, Devices: devices}
}

func (s State) With(device Device) State {
	return State{Host: s.Host, Blocked: s.Blocked, Devices: append(slices.Clone(s.Devices), device)}
}
