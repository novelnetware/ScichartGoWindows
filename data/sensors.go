package data

import (
	"math"
	"math/rand"
	"sync"
	"time"
)

type SensorData struct {
	Timestamp time.Time `json:"timestamp"`
	Value     float64   `json:"value"`
}

type Sensor struct {
	ID           int          `json:"id"`
	Name         string       `json:"name"`
	Unit         string       `json:"unit"`
	MinValue     float64      `json:"min_value"`
	MaxValue     float64      `json:"max_value"`
	Data         []SensorData `json:"data"`
	CurrentValue float64      `json:"current_value"`
	Mu           sync.RWMutex `json:"-"` // Changed to exported field
}

// GenerateRandomData generates realistic random data for all sensors
func (dm *DataManager) GenerateRandomData() {
	dm.mu.Lock()
	defer dm.mu.Unlock()

	for i := range dm.sensors {
		sensor := dm.sensors[i]
		sensor.Mu.Lock()

		// Generate realistic random data based on sensor type
		var value float64
		switch sensor.Name {
		case "Temperature":
			value = 25 + 5*math.Sin(float64(time.Now().UnixNano())/1e9)
		case "Pressure":
			value = 100 + 2*math.Sin(float64(time.Now().UnixNano())/2e9)
		case "Humidity":
			value = 50 + 15*math.Sin(float64(time.Now().UnixNano())/3e9)
		case "Voltage":
			value = 4.0 + 0.5*math.Sin(float64(time.Now().UnixNano())/1.5e9)
		case "Current":
			value = 50 + 25*math.Sin(float64(time.Now().UnixNano())/2e9)
		case "Light":
			value = 500 + 300*math.Sin(float64(time.Now().UnixNano())/2.5e9)
		case "Accel X", "Accel Y", "Accel Z":
			value = rand.NormFloat64() * 0.5
		case "Gyro X", "Gyro Y", "Gyro Z":
			value = rand.NormFloat64() * 50
		case "Magnet X", "Magnet Y", "Magnet Z":
			value = rand.NormFloat64() * 20
		case "Proximity":
			value = 25 + 10*math.Sin(float64(time.Now().UnixNano())/2e9)
		default:
			noise := rand.NormFloat64() * (sensor.MaxValue - sensor.MinValue) * 0.05
			value = sensor.CurrentValue + noise
		}

		// Keep value within bounds
		if value < sensor.MinValue {
			value = sensor.MinValue
		}
		if value > sensor.MaxValue {
			value = sensor.MaxValue
		}

		sensor.CurrentValue = value

		// Add to data buffer
		sensor.Data = append(sensor.Data, SensorData{
			Timestamp: time.Now(),
			Value:     value,
		})

		// Keep buffer size limited
		if len(sensor.Data) > dm.bufferSize {
			sensor.Data = sensor.Data[1:]
		}

		sensor.Mu.Unlock()
	}

	// Update average
	dm.updateAverage()
	dm.notifySubscribers()
}
