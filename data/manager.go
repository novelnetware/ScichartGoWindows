package data

import (
	"sync"
	"time"
)

// DataManager manages all sensor data and real-time updates
type DataManager struct {
	sensors     []*Sensor
	average     *Sensor
	mu          sync.RWMutex
	bufferSize  int
	subscribers map[string]chan []*Sensor
	subMu       sync.RWMutex
	startTime   time.Time
}

// NewDataManager creates a new data manager with specified buffer size
func NewDataManager(bufferSize int) *DataManager {
	if bufferSize <= 0 {
		bufferSize = 500 // Default buffer size
	}

	dm := &DataManager{
		bufferSize:  bufferSize,
		subscribers: make(map[string]chan []*Sensor),
		startTime:   time.Now(),
	}

	// Initialize sensors
	dm.initializeSensors()

	return dm
}

// initializeSensors creates and configures all 16 sensors + average sensor
func (dm *DataManager) initializeSensors() {
	dm.mu.Lock()
	defer dm.mu.Unlock()

	// Sensor configurations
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

	// Create 16 sensors
	dm.sensors = make([]*Sensor, 16)
	for i := 0; i < 16; i++ {
		config := sensorConfigs[i%len(sensorConfigs)]
		dm.sensors[i] = &Sensor{
			ID:           i + 1,
			Name:         config.name,
			Unit:         config.unit,
			MinValue:     config.min,
			MaxValue:     config.max,
			Data:         make([]SensorData, 0, dm.bufferSize),
			CurrentValue: (config.min + config.max) / 2, // Start at middle of range
			Mu:           sync.RWMutex{},
		}
	}

	// Create average sensor
	dm.average = &Sensor{
		ID:           17,
		Name:         "Average",
		Unit:         "units",
		Data:         make([]SensorData, 0, dm.bufferSize),
		CurrentValue: 0,
		Mu:           sync.RWMutex{},
	}
}

// Update the UpdateSensorValue method to ensure notifications are triggered
func (dm *DataManager) UpdateSensorValue(sensorID int, value float64) {
	dm.mu.Lock()
	defer dm.mu.Unlock()

	if sensorID < 1 || sensorID > 16 {
		return
	}

	sensor := dm.sensors[sensorID-1]
	sensor.Mu.Lock()

	// Update current value
	sensor.CurrentValue = value

	// Add to data buffer with current timestamp
	newData := SensorData{
		Timestamp: time.Now(),
		Value:     value,
	}

	sensor.Data = append(sensor.Data, newData)

	// Maintain buffer size
	if len(sensor.Data) > dm.bufferSize {
		sensor.Data = sensor.Data[1:]
	}

	sensor.Mu.Unlock()

	// Update average and notify subscribers
	dm.updateAverage()
	dm.notifySubscribers() // This should trigger WebSocket updates
}

// updateAverage calculates and updates the average of all sensors
func (dm *DataManager) updateAverage() {
	var sum float64
	validSensors := 0

	for _, sensor := range dm.sensors {
		sensor.Mu.RLock()
		sum += sensor.CurrentValue
		sensor.Mu.RUnlock()
		validSensors++
	}

	if validSensors == 0 {
		return
	}

	average := sum / float64(validSensors)

	dm.average.Mu.Lock()
	dm.average.CurrentValue = average

	// Add to average data buffer
	newData := SensorData{
		Timestamp: time.Now(),
		Value:     average,
	}

	dm.average.Data = append(dm.average.Data, newData)

	// Maintain buffer size
	if len(dm.average.Data) > dm.bufferSize {
		dm.average.Data = dm.average.Data[1:]
	}

	dm.average.Mu.Unlock()
}

// GetSensorData returns a specific sensor by ID
func (dm *DataManager) GetSensorData(sensorID int) *Sensor {
	dm.mu.RLock()
	defer dm.mu.RUnlock()

	if sensorID == 17 {
		return dm.average
	}
	if sensorID < 1 || sensorID > 16 {
		return nil
	}
	return dm.sensors[sensorID-1]
}

// GetAllSensors returns all sensors including the average
func (dm *DataManager) GetAllSensors() []*Sensor {
	dm.mu.RLock()
	defer dm.mu.RUnlock()

	allSensors := make([]*Sensor, 17)
	for i, sensor := range dm.sensors {
		allSensors[i] = sensor
	}
	allSensors[16] = dm.average
	return allSensors
}

// GetSensorCount returns the number of sensors (16 + average)
func (dm *DataManager) GetSensorCount() int {
	return 17
}

// GetBufferSize returns the configured buffer size
func (dm *DataManager) GetBufferSize() int {
	return dm.bufferSize
}

// GetUptime returns the time since data manager was created
func (dm *DataManager) GetUptime() time.Duration {
	return time.Since(dm.startTime)
}

// Subscribe adds a new subscriber for real-time updates
func (dm *DataManager) Subscribe(clientID string) chan []*Sensor {
	dm.subMu.Lock()
	defer dm.subMu.Unlock()

	ch := make(chan []*Sensor, 10)
	dm.subscribers[clientID] = ch
	return ch
}

// Unsubscribe removes a subscriber
func (dm *DataManager) Unsubscribe(clientID string) {
	dm.subMu.Lock()
	defer dm.subMu.Unlock()

	if ch, exists := dm.subscribers[clientID]; exists {
		close(ch)
		delete(dm.subscribers, clientID)
	}
}

// Enhance notifySubscribers to ensure it works reliably
func (dm *DataManager) notifySubscribers() {
	dm.subMu.RLock()
	defer dm.subMu.RUnlock()

	if len(dm.subscribers) == 0 {
		return
	}

	sensors := dm.GetAllSensors()

	for clientID, ch := range dm.subscribers {
		select {
		case ch <- sensors:
			// Successfully sent update
		default:
			// Channel is full, remove the subscriber
			go func(id string) {
				dm.subMu.Lock()
				defer dm.subMu.Unlock()
				if ch, exists := dm.subscribers[id]; exists {
					close(ch)
					delete(dm.subscribers, id)
				}
			}(clientID)
		}
	}
}

// GetSubscriberCount returns the number of active subscribers
func (dm *DataManager) GetSubscriberCount() int {
	dm.subMu.RLock()
	defer dm.subMu.RUnlock()
	return len(dm.subscribers)
}
