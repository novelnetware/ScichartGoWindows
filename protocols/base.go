package protocols

import (
	"ScichartGoWindows/data"
	"log"
)

type Protocol interface {
	Start() error
	Stop() error
	GetName() string
	IsRunning() bool
}

type BaseProtocol struct {
	Name        string
	Port        int
	DataManager *data.DataManager
	Running     bool
}

func (bp *BaseProtocol) GetName() string {
	return bp.Name
}

func (bp *BaseProtocol) IsRunning() bool {
	return bp.Running
}

func (bp *BaseProtocol) LogInfo(message string) {
	log.Printf("[%s] INFO: %s", bp.Name, message)
}

func (bp *BaseProtocol) LogError(message string, err error) {
	log.Printf("[%s] ERROR: %s - %v", bp.Name, message, err)
}

type ProtocolConfig struct {
	ProtocolType string
	Port         int
	BaudRate     int
	SerialPort   string
}
