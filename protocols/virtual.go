package protocols

import (
	"ScichartGoWindows/data"
	"time"
)

type VirtualProtocol struct {
	BaseProtocol
	ticker *time.Ticker
}

func NewVirtualProtocol(dm *data.DataManager) *VirtualProtocol {
	return &VirtualProtocol{
		BaseProtocol: BaseProtocol{
			Name:        "Virtual",
			DataManager: dm,
			Running:     false,
		},
	}
}

func (v *VirtualProtocol) Start() error {
	v.Running = true
	v.ticker = time.NewTicker(50 * time.Millisecond) // 20 updates per second

	v.LogInfo("Starting virtual data generator")

	go v.generateData()
	return nil
}

func (v *VirtualProtocol) Stop() error {
	v.Running = false
	if v.ticker != nil {
		v.ticker.Stop()
	}
	v.LogInfo("Virtual data generator stopped")
	return nil
}

func (v *VirtualProtocol) generateData() {
	for range v.ticker.C {
		if !v.Running {
			break
		}
		v.DataManager.GenerateRandomData()
	}
}
