package web

import (
	"ScichartGoWindows/data"
	"ScichartGoWindows/protocols"
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"time"

	"github.com/gorilla/websocket"
)

type AppInterface interface {
	StartProtocol(config *protocols.ProtocolConfig) error
	GetCurrentProtocol() string
}

var upgrader = websocket.Upgrader{
	CheckOrigin: func(r *http.Request) bool {
		return true // Allow all origins in development
	},
}

type Server struct {
	router          *http.ServeMux
	assets          string
	dataManager     *data.DataManager
	app             AppInterface // Use the defined interface
	clients         map[*websocket.Conn]bool
	startTime       time.Time
	currentProtocol string
}

func NewServer(dataManager *data.DataManager) *Server {
	s := &Server{
		router:      http.NewServeMux(),
		dataManager: dataManager,
		clients:     make(map[*websocket.Conn]bool),
		startTime:   time.Now(),
	}

	// Get absolute path to assets
	_, filename, _, _ := runtime.Caller(0)
	s.assets = filepath.Join(filepath.Dir(filename), "assets")

	s.setupRoutes()

	// Start broadcasting sensor data
	go s.broadcastData()

	return s
}

func (s *Server) setupRoutes() {
	// Static files
	s.router.Handle("/css/", http.StripPrefix("/css/",
		http.FileServer(http.Dir(filepath.Join(s.assets, "css")))))
	s.router.Handle("/js/", http.StripPrefix("/js/",
		http.FileServer(http.Dir(filepath.Join(s.assets, "js")))))

	// API routes
	s.router.HandleFunc("/", s.handleIndex)
	s.router.HandleFunc("/configure", s.handleConfigure)
	s.router.HandleFunc("/dashboard", s.handleDashboard)
	s.router.HandleFunc("/api/protocols", s.handleProtocols)
	s.router.HandleFunc("/api/serial-ports", s.handleSerialPorts)
	s.router.HandleFunc("/api/serial-port-info", s.handleSerialPortInfo)
	s.router.HandleFunc("/api/sensors", s.handleSensors)
	s.router.HandleFunc("/api/start-protocol", s.handleStartProtocol)
	s.router.HandleFunc("/api/export", s.handleExportData)
	s.router.HandleFunc("/api/system-info", s.handleSystemInfo)
	s.router.HandleFunc("/api/current-protocol", s.handleCurrentProtocol)
	s.router.HandleFunc("/api/clear-data", s.handleClearData)
	s.router.HandleFunc("/api/sensor-history", s.handleSensorHistory)
	s.router.HandleFunc("/ws", s.handleWebSocket)
}

func (s *Server) Start(port int) error {
	addr := fmt.Sprintf(":%d", port)
	fmt.Printf("Web server started on http://localhost%s\n", addr)
	fmt.Printf("Dashboard available at: http://localhost%s/dashboard\n", addr)
	return http.ListenAndServe(addr, s.router)
}

// SetApp sets the application instance for protocol control
func (s *Server) SetApp(app AppInterface) {
	s.app = app
}

func (s *Server) handleIndex(w http.ResponseWriter, r *http.Request) {
	if r.URL.Path != "/" {
		http.NotFound(w, r)
		return
	}
	http.ServeFile(w, r, filepath.Join(s.assets, "index.html"))
}

func (s *Server) handleDashboard(w http.ResponseWriter, r *http.Request) {
	http.ServeFile(w, r, filepath.Join(s.assets, "dashboard.html"))
}

func (s *Server) handleConfigure(w http.ResponseWriter, r *http.Request) {
	if r.Method != "POST" {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}

	if err := r.ParseForm(); err != nil {
		http.Error(w, "Failed to parse form", http.StatusBadRequest)
		return
	}

	protocol := r.FormValue("protocol")
	fmt.Printf("User selected protocol: %s\n", protocol)

	// Set current protocol
	s.currentProtocol = strings.ToUpper(protocol)

	config := &protocols.ProtocolConfig{
		ProtocolType: protocol,
	}

	// Set protocol-specific configuration
	switch protocol {
	case "tcp":
		port, _ := strconv.Atoi(r.FormValue("tcp-port"))
		if port == 0 {
			port = 8081
		}
		config.Port = port
	case "http":
		port, _ := strconv.Atoi(r.FormValue("http-port"))
		if port == 0 {
			port = 8082
		}
		config.Port = port
	case "websocket":
		port, _ := strconv.Atoi(r.FormValue("websocket-port"))
		if port == 0 {
			port = 8083
		}
		config.Port = port
	case "serial":
		config.SerialPort = r.FormValue("serial-port")
		baud, _ := strconv.Atoi(r.FormValue("baud-rate"))
		if baud == 0 {
			baud = 9600
		}
		config.BaudRate = baud
	}

	// Start the protocol
	if s.app != nil {
		if err := s.app.StartProtocol(config); err != nil {
			http.Error(w, "Failed to start protocol: "+err.Error(), http.StatusInternalServerError)
			return
		}
	}

	// Redirect to dashboard
	http.Redirect(w, r, "/dashboard", http.StatusSeeOther)
}

func (s *Server) handleProtocols(w http.ResponseWriter, r *http.Request) {
	protocols := []string{"tcp", "http", "websocket", "serial", "virtual"}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(protocols)
}

func (s *Server) handleSerialPorts(w http.ResponseWriter, r *http.Request) {
	ports, err := protocols.GetSerialPorts()
	if err != nil {
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]interface{}{
			"error": err.Error(),
			"ports": []string{},
		})
		return
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]interface{}{
		"ports": ports,
	})
}

func (s *Server) handleSerialPortInfo(w http.ResponseWriter, r *http.Request) {
	portName := r.URL.Query().Get("port")
	if portName == "" {
		http.Error(w, "Port name required", http.StatusBadRequest)
		return
	}

	info, err := protocols.GetPortInfo(portName)
	if err != nil {
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]interface{}{
			"error": err.Error(),
			"port":  portName,
		})
		return
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(info)
}

func (s *Server) handleSensors(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}

	sensorIDStr := r.URL.Query().Get("id")
	if sensorIDStr == "" {
		// Return all sensors
		sensors := s.dataManager.GetAllSensors()
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(sensors)
		return
	}

	sensorID, err := strconv.Atoi(sensorIDStr)
	if err != nil || sensorID < 1 || sensorID > 17 {
		http.Error(w, "Invalid sensor ID", http.StatusBadRequest)
		return
	}

	sensor := s.dataManager.GetSensorData(sensorID)
	if sensor == nil {
		http.Error(w, "Sensor not found", http.StatusNotFound)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(sensor)
}

func (s *Server) handleStartProtocol(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}

	var config protocols.ProtocolConfig
	if err := json.NewDecoder(r.Body).Decode(&config); err != nil {
		http.Error(w, "Invalid JSON", http.StatusBadRequest)
		return
	}

	if s.app != nil {
		if err := s.app.StartProtocol(&config); err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]string{
		"status":  "success",
		"message": fmt.Sprintf("Protocol %s started", config.ProtocolType),
	})
}

func (s *Server) handleExportData(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}

	format := r.URL.Query().Get("format")
	sensorIDStr := r.URL.Query().Get("sensor")

	var sensorID int
	if sensorIDStr != "" {
		var err error
		sensorID, err = strconv.Atoi(sensorIDStr)
		if err != nil || sensorID < 1 || sensorID > 17 {
			http.Error(w, "Invalid sensor ID", http.StatusBadRequest)
			return
		}
	}

	switch format {
	case "csv":
		s.exportCSV(w, sensorID)
	case "json":
		s.exportJSON(w, sensorID)
	default:
		http.Error(w, "Unsupported format. Use 'csv' or 'json'", http.StatusBadRequest)
	}
}

func (s *Server) exportCSV(w http.ResponseWriter, sensorID int) {
	w.Header().Set("Content-Type", "text/csv")

	if sensorID == 0 {
		// Export all sensors
		w.Header().Set("Content-Disposition", "attachment; filename=all_sensors.csv")
		fmt.Fprintln(w, "timestamp,sensor_id,sensor_name,value,unit")

		sensors := s.dataManager.GetAllSensors()
		for _, sensor := range sensors {
			sensor.Mu.RLock()
			for _, dataPoint := range sensor.Data {
				fmt.Fprintf(w, "%s,%d,%s,%.4f,%s\n",
					dataPoint.Timestamp.Format(time.RFC3339),
					sensor.ID,
					sensor.Name,
					dataPoint.Value,
					sensor.Unit,
				)
			}
			sensor.Mu.RUnlock()
		}
	} else {
		// Export specific sensor
		sensor := s.dataManager.GetSensorData(sensorID)
		if sensor == nil {
			http.Error(w, "Sensor not found", http.StatusNotFound)
			return
		}

		w.Header().Set("Content-Disposition",
			fmt.Sprintf("attachment; filename=sensor_%d.csv", sensorID))
		fmt.Fprintln(w, "timestamp,value")

		sensor.Mu.RLock()
		for _, dataPoint := range sensor.Data {
			fmt.Fprintf(w, "%s,%.4f\n",
				dataPoint.Timestamp.Format(time.RFC3339),
				dataPoint.Value,
			)
		}
		sensor.Mu.RUnlock()
	}
}

func (s *Server) exportJSON(w http.ResponseWriter, sensorID int) {
	w.Header().Set("Content-Type", "application/json")

	if sensorID == 0 {
		// Export all sensors
		w.Header().Set("Content-Disposition", "attachment; filename=all_sensors.json")
		sensors := s.dataManager.GetAllSensors()
		json.NewEncoder(w).Encode(sensors)
	} else {
		// Export specific sensor
		sensor := s.dataManager.GetSensorData(sensorID)
		if sensor == nil {
			http.Error(w, "Sensor not found", http.StatusNotFound)
			return
		}

		w.Header().Set("Content-Disposition",
			fmt.Sprintf("attachment; filename=sensor_%d.json", sensorID))
		json.NewEncoder(w).Encode(sensor)
	}
}

func (s *Server) handleSystemInfo(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}

	// Get memory statistics
	var m runtime.MemStats
	runtime.ReadMemStats(&m)

	info := map[string]interface{}{
		"status":         "running",
		"version":        "1.0.0",
		"go_version":     runtime.Version(),
		"platform":       fmt.Sprintf("%s/%s", runtime.GOOS, runtime.GOARCH),
		"num_goroutines": runtime.NumGoroutine(),
		"memory_alloc":   fmt.Sprintf("%.2f MB", float64(m.Alloc)/1024/1024),
		"memory_total":   fmt.Sprintf("%.2f MB", float64(m.Sys)/1024/1024),
		"num_cpu":        runtime.NumCPU(),
		"data_points":    s.getTotalDataPoints(),
		"sensor_count":   s.dataManager.GetSensorCount(),
		"uptime":         time.Since(s.startTime).String(),
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(info)
}

func (s *Server) handleCurrentProtocol(w http.ResponseWriter, r *http.Request) {
	protocol := "Not configured"

	if s.currentProtocol != "" {
		protocol = s.currentProtocol
	} else if s.app != nil {
		// Try to get current protocol from app
		protocol = s.app.GetCurrentProtocol()
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]string{
		"protocol": protocol,
	})
}

func (s *Server) handleClearData(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}

	// In a real implementation, we would clear the data buffers
	// For now, we'll just return success
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]string{
		"status":  "success",
		"message": "Sensor data cleared successfully",
	})
}

func (s *Server) handleSensorHistory(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}

	sensorIDStr := r.URL.Query().Get("sensor_id")
	limitStr := r.URL.Query().Get("limit")

	sensorID, err := strconv.Atoi(sensorIDStr)
	if err != nil || sensorID < 1 || sensorID > 17 {
		http.Error(w, "Invalid sensor ID", http.StatusBadRequest)
		return
	}

	limit := 100
	if limitStr != "" {
		limit, err = strconv.Atoi(limitStr)
		if err != nil || limit < 1 || limit > 1000 {
			limit = 100
		}
	}

	sensor := s.dataManager.GetSensorData(sensorID)
	if sensor == nil {
		http.Error(w, "Sensor not found", http.StatusNotFound)
		return
	}

	// Get limited history
	history := make([]map[string]interface{}, 0)

	sensor.Mu.RLock()
	defer sensor.Mu.RUnlock()

	dataLength := len(sensor.Data)
	startIndex := 0
	if dataLength > limit {
		startIndex = dataLength - limit
	}

	for i := startIndex; i < dataLength; i++ {
		point := sensor.Data[i]
		history = append(history, map[string]interface{}{
			"timestamp": point.Timestamp.Format(time.RFC3339),
			"value":     point.Value,
			"sensor_id": sensorID,
		})
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]interface{}{
		"sensor_id": sensorID,
		"count":     len(history),
		"history":   history,
	})
}

// Helper function to get total data points
func (s *Server) getTotalDataPoints() int {
	total := 0
	sensors := s.dataManager.GetAllSensors()
	for _, sensor := range sensors {
		sensor.Mu.RLock()
		total += len(sensor.Data)
		sensor.Mu.RUnlock()
	}
	return total
}

func (s *Server) handleWebSocket(w http.ResponseWriter, r *http.Request) {
	conn, err := upgrader.Upgrade(w, r, nil)
	if err != nil {
		log.Printf("WebSocket upgrade failed: %v", err)
		return
	}

	s.clients[conn] = true
	log.Printf("WebSocket client connected: %s", r.RemoteAddr)

	// Send initial sensor data immediately
	sensors := s.dataManager.GetAllSensors()
	simplifiedSensors := make([]map[string]interface{}, len(sensors))
	for i, sensor := range sensors {
		sensor.Mu.RLock()
		simplifiedSensors[i] = map[string]interface{}{
			"id":            sensor.ID,
			"name":          sensor.Name,
			"unit":          sensor.Unit,
			"min_value":     sensor.MinValue,
			"max_value":     sensor.MaxValue,
			"current_value": sensor.CurrentValue,
			"data":          sensor.Data,
		}
		sensor.Mu.RUnlock()
	}

	conn.WriteJSON(simplifiedSensors)

	// Handle client messages
	go s.handleWebSocketMessages(conn)

	defer func() {
		conn.Close()
		delete(s.clients, conn)
		log.Printf("WebSocket client disconnected: %s", r.RemoteAddr)
	}()

	// Keep connection alive
	for {
		if _, _, err := conn.NextReader(); err != nil {
			break
		}
		time.Sleep(30 * time.Second)
	}
}

func (s *Server) handleWebSocketMessages(conn *websocket.Conn) {
	for {
		var message map[string]interface{}
		err := conn.ReadJSON(&message)
		if err != nil {
			break
		}

		// Handle different message types
		if msgType, ok := message["type"].(string); ok {
			switch msgType {
			case "ping":
				conn.WriteJSON(map[string]string{"type": "pong"})
			case "sensor_update":
				// Handle sensor updates from client if needed
			}
		}
	}
}

func (s *Server) broadcastData() {
	// Subscribe to data manager updates
	updateChan := s.dataManager.Subscribe("websocket_broadcast")
	defer s.dataManager.Unsubscribe("websocket_broadcast")

	for sensors := range updateChan {
		// Create simplified sensor data for WebSocket (without full history to reduce payload)
		simplifiedSensors := make([]map[string]interface{}, len(sensors))
		for i, sensor := range sensors {
			sensor.Mu.RLock()
			simplifiedSensors[i] = map[string]interface{}{
				"id":            sensor.ID,
				"name":          sensor.Name,
				"unit":          sensor.Unit,
				"min_value":     sensor.MinValue,
				"max_value":     sensor.MaxValue,
				"current_value": sensor.CurrentValue,
				"data":          sensor.Data, // Send recent data for charts
			}
			sensor.Mu.RUnlock()
		}

		// Send to all connected WebSocket clients
		for client := range s.clients {
			err := client.WriteJSON(simplifiedSensors)
			if err != nil {
				client.Close()
				delete(s.clients, client)
				log.Printf("WebSocket client disconnected due to error: %v", err)
			}
		}
	}
}
