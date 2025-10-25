package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"log"
	"math"
	"math/rand"
	"net"
	"net/http"
	"strings"
	"time"

	"github.com/gorilla/websocket"
)

// SensorData represents a single sensor data point
type SensorData struct {
	SensorID int     `json:"sensor_id"`
	Value    float64 `json:"value"`
	Time     int64   `json:"timestamp"`
}

// Enhanced VirtualSender with better data patterns
type VirtualSender struct {
	Protocol    string
	Address     string
	Port        int
	Interval    time.Duration
	Sensors     []*VirtualSensor
	Running     bool
	DataPattern string // "sine", "random", "step", "sawtooth"
}

type VirtualSensor struct {
	ID          int
	Name        string
	Unit        string
	MinValue    float64
	MaxValue    float64
	Current     float64
	Phase       float64 // For wave patterns
	StepCounter int     // For step patterns
}

var upgrader = websocket.Upgrader{
	CheckOrigin: func(r *http.Request) bool {
		return true
	},
}

func NewVirtualSender(protocol, address string, port int, interval time.Duration, pattern string) *VirtualSender {
	vs := &VirtualSender{
		Protocol:    protocol,
		Address:     address,
		Port:        port,
		Interval:    interval,
		DataPattern: pattern,
		Running:     false,
	}

	// Initialize 16 virtual sensors with proper configurations
	vs.Sensors = make([]*VirtualSensor, 16)
	sensorConfigs := []struct {
		name     string
		unit     string
		min, max float64
	}{
		{"Temperature", "°C", 20, 35},
		{"Pressure", "kPa", 95, 105},
		{"Humidity", "%", 30, 80},
		{"Voltage", "V", 3.0, 5.0},
		{"Current", "mA", 0, 100},
		{"Light", "lux", 0, 1000},
		{"Accel X", "g", -2, 2},
		{"Accel Y", "g", -2, 2},
		{"Accel Z", "g", -2, 2},
		{"Gyro X", "°/s", -250, 250},
		{"Gyro Y", "°/s", -250, 250},
		{"Gyro Z", "°/s", -250, 250},
		{"Magnet X", "μT", -100, 100},
		{"Magnet Y", "μT", -100, 100},
		{"Magnet Z", "μT", -100, 100},
		{"Proximity", "cm", 0, 50},
	}

	for i := 0; i < 16; i++ {
		config := sensorConfigs[i%len(sensorConfigs)]
		vs.Sensors[i] = &VirtualSensor{
			ID:       i + 1,
			Name:     config.name,
			Unit:     config.unit,
			MinValue: config.min,
			MaxValue: config.max,
			Current:  (config.min + config.max) / 2,
			Phase:    float64(i) * math.Pi / 8, // Stagger phases
		}
	}

	return vs
}

func (vs *VirtualSender) Start() error {
	vs.Running = true

	fmt.Printf("🚀 Starting Virtual Data Sender\n")
	fmt.Printf("   Protocol: %s\n", vs.Protocol)
	fmt.Printf("   Address: %s:%d\n", vs.Address, vs.Port)
	fmt.Printf("   Interval: %v\n", vs.Interval)
	fmt.Printf("   Sensors: 16 virtual sensors\n")
	fmt.Printf("   Press Ctrl+C to stop\n\n")

	switch vs.Protocol {
	case "tcp":
		return vs.startTCP()
	case "http":
		return vs.startHTTP()
	case "websocket":
		return vs.startWebSocket()
	case "serial":
		return vs.startSerial()
	default:
		return fmt.Errorf("unsupported protocol: %s", vs.Protocol)
	}
}

func (vs *VirtualSender) Stop() {
	vs.Running = false
	fmt.Printf("\n🛑 Virtual Data Sender stopped\n")
}

func (vs *VirtualSender) generateData() {
	now := float64(time.Now().UnixNano()) / 1e9

	for _, sensor := range vs.Sensors {
		var newValue float64
		rangeSize := sensor.MaxValue - sensor.MinValue
		midValue := (sensor.MinValue + sensor.MaxValue) / 2
		amplitude := rangeSize / 2

		switch vs.DataPattern {
		case "sine":
			// Smooth sine wave pattern
			frequency := 0.5 + float64(sensor.ID)*0.1 // Different frequency per sensor
			newValue = midValue + amplitude*math.Sin(now*frequency+sensor.Phase)

		case "random":
			// Random walk with momentum
			step := (rand.Float64() - 0.5) * rangeSize * 0.05
			newValue = sensor.Current + step

		case "step":
			// Step pattern that changes every 5 seconds
			if int(now)%5 == 0 && int(now) != sensor.StepCounter {
				sensor.StepCounter = int(now)
				newValue = sensor.MinValue + rand.Float64()*rangeSize
			} else {
				newValue = sensor.Current
			}

		case "sawtooth":
			// Sawtooth pattern
			period := 8.0 // seconds
			phase := math.Mod(now+sensor.Phase, period) / period
			newValue = sensor.MinValue + phase*rangeSize

		case "triangle":
			// Triangle wave pattern
			period := 6.0
			phase := math.Mod(now+sensor.Phase, period) / period
			if phase < 0.5 {
				newValue = sensor.MinValue + 2*phase*rangeSize
			} else {
				newValue = sensor.MaxValue - 2*(phase-0.5)*rangeSize
			}

		default: // sine
			newValue = midValue + amplitude*math.Sin(now+sensor.Phase)
		}

		// Add some noise for realism
		noise := (rand.Float64() - 0.5) * rangeSize * 0.02
		newValue += noise

		// Keep value within bounds
		if newValue < sensor.MinValue {
			newValue = sensor.MinValue
		}
		if newValue > sensor.MaxValue {
			newValue = sensor.MaxValue
		}

		sensor.Current = newValue
	}
}

func (vs *VirtualSender) startTCP() error {
	address := fmt.Sprintf("%s:%d", vs.Address, vs.Port)

	ticker := time.NewTicker(vs.Interval)
	defer ticker.Stop()

	for vs.Running {
		select {
		case <-ticker.C:
			vs.generateData()

			// Try to connect and send data
			conn, err := net.Dial("tcp", address)
			if err != nil {
				fmt.Printf("❌ TCP connection failed: %v\n", err)
				time.Sleep(5 * time.Second)
				continue
			}

			// Send data for each sensor
			for _, sensor := range vs.Sensors {
				message := fmt.Sprintf("%d,%.4f\n", sensor.ID, sensor.Current)
				_, err := conn.Write([]byte(message))
				if err != nil {
					fmt.Printf("❌ TCP send error: %v\n", err)
					break
				}
				fmt.Printf("📤 TCP Sent - Sensor %2d: %8.2f %s\n", sensor.ID, sensor.Current, sensor.Unit)
			}

			conn.Close()
		}
	}

	return nil
}

func (vs *VirtualSender) startHTTP() error {
	baseURL := fmt.Sprintf("http://%s:%d", vs.Address, vs.Port)
	client := &http.Client{Timeout: 5 * time.Second}

	ticker := time.NewTicker(vs.Interval)
	defer ticker.Stop()

	for vs.Running {
		select {
		case <-ticker.C:
			vs.generateData()

			// Send data for each sensor
			for _, sensor := range vs.Sensors {
				data := SensorData{
					SensorID: sensor.ID,
					Value:    sensor.Current,
					Time:     time.Now().UnixMilli(),
				}

				jsonData, err := json.Marshal(data)
				if err != nil {
					fmt.Printf("❌ JSON marshal error: %v\n", err)
					continue
				}

				resp, err := client.Post(baseURL+"/api/sensor", "application/json", strings.NewReader(string(jsonData)))
				if err != nil {
					fmt.Printf("❌ HTTP send error: %v\n", err)
					continue
				}
				resp.Body.Close()

				fmt.Printf("📤 HTTP Sent - Sensor %d: %.2f (Status: %d)\n", sensor.ID, sensor.Current, resp.StatusCode)
			}
		}
	}

	return nil
}

func (vs *VirtualSender) startWebSocket() error {
	url := fmt.Sprintf("ws://%s:%d/ws", vs.Address, vs.Port)

	conn, _, err := websocket.DefaultDialer.Dial(url, nil)
	if err != nil {
		return fmt.Errorf("failed to connect to WebSocket: %v", err)
	}
	defer conn.Close()

	fmt.Printf("✅ Connected to WebSocket: %s\n", url)

	ticker := time.NewTicker(vs.Interval)
	defer ticker.Stop()

	for vs.Running {
		select {
		case <-ticker.C:
			vs.generateData()

			// Send data for each sensor
			for _, sensor := range vs.Sensors {
				message := map[string]interface{}{
					"type":      "sensor_update",
					"sensor_id": sensor.ID,
					"value":     sensor.Current,
					"timestamp": time.Now().UnixMilli(),
				}

				err := conn.WriteJSON(message)
				if err != nil {
					fmt.Printf("❌ WebSocket send error: %v\n", err)
					return err
				}

				fmt.Printf("📤 WebSocket Sent - Sensor %d: %.2f\n", sensor.ID, sensor.Current)
			}
		}
	}

	return nil
}

func (vs *VirtualSender) startSerial() error {
	fmt.Printf("⚠️  Serial virtual sender is not implemented in this version\n")
	fmt.Printf("   Please use TCP, HTTP, or WebSocket protocols instead\n")
	return fmt.Errorf("serial virtual sender not implemented")
}

func main() {
	// Command line flags
	protocol := flag.String("protocol", "tcp", "Protocol to use: tcp, http, websocket")
	address := flag.String("address", "localhost", "Target address")
	port := flag.Int("port", 8081, "Target port")
	interval := flag.Int("interval", 1000, "Data send interval in milliseconds")
	pattern := flag.String("pattern", "sine", "Data pattern: sine, random, step, sawtooth")

	flag.Parse()

	// Validate protocol
	validProtocols := map[string]bool{
		"tcp": true, "http": true, "websocket": true,
	}
	if !validProtocols[*protocol] {
		log.Fatalf("❌ Invalid protocol: %s. Use: tcp, http, websocket", *protocol)
	}

	// Validate pattern
	validPatterns := map[string]bool{
		"sine": true, "random": true, "step": true, "sawtooth": true,
	}
	if !validPatterns[*pattern] {
		log.Fatalf("❌ Invalid pattern: %s. Use: sine, random, step, sawtooth", *pattern)
	}

	fmt.Printf("🚀 Starting Virtual Data Sender\n")
	fmt.Printf("   Protocol: %s\n", *protocol)
	fmt.Printf("   Address: %s:%d\n", *address, *port)
	fmt.Printf("   Interval: %d ms\n", *interval)
	fmt.Printf("   Pattern: %s\n", *pattern)
	fmt.Printf("   Sensors: 16 virtual sensors\n\n")

	// Create virtual sender
	sender := NewVirtualSender(
		*protocol,
		*address,
		*port,
		time.Duration(*interval)*time.Millisecond,
		*pattern,
	)

	// Handle interrupt signal
	interrupt := make(chan bool, 1)
	go func() {
		fmt.Printf("Press Ctrl+C to stop...\n")
		// In a real implementation, we'd capture SIGINT
		// For now, we'll just run until stopped
		<-interrupt
		sender.Stop()
	}()

	// Start sending data
	err := sender.Start()
	if err != nil {
		log.Fatalf("❌ Failed to start virtual sender: %v", err)
	}
}
