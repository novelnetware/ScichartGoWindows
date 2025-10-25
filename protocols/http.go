package protocols

import (
	"ScichartGoWindows/data"
	"ScichartGoWindows/firewall"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strconv"
)

type HTTPProtocol struct {
	BaseProtocol
	server *http.Server
}

type SensorUpdate struct {
	SensorID int     `json:"sensor_id"`
	Value    float64 `json:"value"`
}

type BulkUpdate struct {
	Updates []SensorUpdate `json:"updates"`
}

func NewHTTPProtocol(port int, dm *data.DataManager) *HTTPProtocol {
	return &HTTPProtocol{
		BaseProtocol: BaseProtocol{
			Name:        "HTTP",
			Port:        port,
			DataManager: dm,
			Running:     false,
		},
	}
}

func (httpProto *HTTPProtocol) Start() error {
	// Request firewall permission
	if !firewall.RequestFirewallPermission("http", httpProto.Port) {
		return fmt.Errorf("firewall permission denied for HTTP port %d", httpProto.Port)
	}

	mux := http.NewServeMux()

	// API endpoints
	mux.HandleFunc("/api/sensor", httpProto.handleSensorUpdate)
	mux.HandleFunc("/api/sensors", httpProto.handleBulkUpdate)
	mux.HandleFunc("/api/health", httpProto.handleHealthCheck)

	httpProto.server = &http.Server{
		Addr:    fmt.Sprintf(":%d", httpProto.Port),
		Handler: mux,
	}

	httpProto.Running = true

	go func() {
		httpProto.LogInfo(fmt.Sprintf("HTTP server starting on port %d", httpProto.Port))
		if err := httpProto.server.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			httpProto.LogError("HTTP server failed", err)
			// Clean up firewall rule if server failed
			firewall.RemoveFirewallRule("http", httpProto.Port)
		}
	}()

	return nil
}

func (httpProto *HTTPProtocol) Stop() error {
	httpProto.Running = false
	if httpProto.server != nil {
		err := httpProto.server.Close()
		// Remove firewall rule when stopping
		firewall.RemoveFirewallRule("http", httpProto.Port)
		return err
	}
	return nil
}

func (httpProto *HTTPProtocol) handleSensorUpdate(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}

	body, err := io.ReadAll(r.Body)
	if err != nil {
		http.Error(w, "Failed to read request body", http.StatusBadRequest)
		return
	}

	var update SensorUpdate
	if err := json.Unmarshal(body, &update); err != nil {
		// Try form data
		if err := r.ParseForm(); err != nil {
			http.Error(w, "Invalid JSON data", http.StatusBadRequest)
			return
		}

		sensorIDStr := r.FormValue("sensor_id")
		valueStr := r.FormValue("value")

		sensorID, err := strconv.Atoi(sensorIDStr)
		if err != nil {
			http.Error(w, "Invalid sensor ID", http.StatusBadRequest)
			return
		}

		value, err := strconv.ParseFloat(valueStr, 64)
		if err != nil {
			http.Error(w, "Invalid value", http.StatusBadRequest)
			return
		}

		update.SensorID = sensorID
		update.Value = value
	}

	if update.SensorID < 1 || update.SensorID > 16 {
		http.Error(w, "Sensor ID must be between 1 and 16", http.StatusBadRequest)
		return
	}

	httpProto.DataManager.UpdateSensorValue(update.SensorID, update.Value)

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]string{
		"status":  "success",
		"message": fmt.Sprintf("Sensor %d updated to %.2f", update.SensorID, update.Value),
	})
}

func (httpProto *HTTPProtocol) handleBulkUpdate(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}

	var bulk BulkUpdate
	if err := json.NewDecoder(r.Body).Decode(&bulk); err != nil {
		http.Error(w, "Invalid JSON data", http.StatusBadRequest)
		return
	}

	for _, update := range bulk.Updates {
		if update.SensorID >= 1 && update.SensorID <= 16 {
			httpProto.DataManager.UpdateSensorValue(update.SensorID, update.Value)
		}
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]string{
		"status":  "success",
		"message": fmt.Sprintf("Updated %d sensors", len(bulk.Updates)),
	})
}

func (httpProto *HTTPProtocol) handleHealthCheck(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]interface{}{
		"status":    "running",
		"protocol":  "HTTP",
		"port":      httpProto.Port,
		"endpoints": []string{"/api/sensor", "/api/sensors", "/api/health"},
	})
}
