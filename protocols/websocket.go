package protocols

import (
	"ScichartGoWindows/data"
	"ScichartGoWindows/firewall"
	"fmt"
	"net/http"
	"time"

	"github.com/gorilla/websocket"
)

type WebSocketProtocol struct {
	BaseProtocol
	upgrader websocket.Upgrader
	clients  map[*websocket.Conn]bool
	server   *http.Server // Added missing server field
}

type WSMessage struct {
	Type     string      `json:"type"`
	SensorID int         `json:"sensor_id,omitempty"`
	Value    float64     `json:"value,omitempty"`
	Data     interface{} `json:"data,omitempty"`
}

func NewWebSocketProtocol(port int, dm *data.DataManager) *WebSocketProtocol {
	return &WebSocketProtocol{
		BaseProtocol: BaseProtocol{
			Name:        "WebSocket",
			Port:        port,
			DataManager: dm,
			Running:     false,
		},
		upgrader: websocket.Upgrader{
			CheckOrigin: func(r *http.Request) bool {
				return true // Allow all origins in development
			},
		},
		clients: make(map[*websocket.Conn]bool),
	}
}

func (ws *WebSocketProtocol) Start() error {
	// Request firewall permission
	if !firewall.RequestFirewallPermission("websocket", ws.Port) {
		return fmt.Errorf("firewall permission denied for WebSocket port %d", ws.Port)
	}

	mux := http.NewServeMux()
	mux.HandleFunc("/ws", ws.handleWebSocket)
	mux.HandleFunc("/", ws.handleRoot)

	ws.server = &http.Server{
		Addr:    fmt.Sprintf(":%d", ws.Port),
		Handler: mux,
	}

	ws.Running = true

	// Start broadcasting sensor data
	go ws.broadcastData()

	go func() {
		ws.LogInfo(fmt.Sprintf("WebSocket server starting on port %d", ws.Port))
		if err := ws.server.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			ws.LogError("WebSocket server failed", err)
			// Clean up firewall rule if server failed
			firewall.RemoveFirewallRule("websocket", ws.Port)
		}
	}()

	return nil
}

func (ws *WebSocketProtocol) Stop() error {
	ws.Running = false

	// Close all client connections
	for client := range ws.clients {
		client.Close()
		delete(ws.clients, client)
	}

	if ws.server != nil {
		err := ws.server.Close()
		// Remove firewall rule when stopping
		firewall.RemoveFirewallRule("websocket", ws.Port)
		return err
	}
	return nil
}

func (ws *WebSocketProtocol) handleRoot(w http.ResponseWriter, r *http.Request) {
	fmt.Fprintf(w, `
		<!DOCTYPE html>
		<html>
		<head>
			<title>WebSocket Test</title>
		</head>
		<body>
			<h1>WebSocket Data Sender</h1>
			<p>Connect to ws://localhost:%d/ws to send sensor data</p>
			<p>Message format: {"type": "sensor_update", "sensor_id": 1, "value": 25.5}</p>
			<script>
				const ws = new WebSocket('ws://localhost:%d/ws');
				ws.onopen = () => console.log('Connected to WebSocket');
				ws.onmessage = (event) => console.log('Received:', event.data);
				
				// Example: Send sensor data every 2 seconds
				setInterval(() => {
					const sensorId = Math.floor(Math.random() * 16) + 1;
					const value = 20 + Math.random() * 15;
					const message = {
						type: "sensor_update",
						sensor_id: sensorId,
						value: value
					};
					ws.send(JSON.stringify(message));
					console.log('Sent:', message);
				}, 2000);
			</script>
		</body>
		</html>
	`, ws.Port, ws.Port)
}

func (ws *WebSocketProtocol) handleWebSocket(w http.ResponseWriter, r *http.Request) {
	conn, err := ws.upgrader.Upgrade(w, r, nil)
	if err != nil {
		ws.LogError("WebSocket upgrade failed", err)
		return
	}
	defer conn.Close()

	ws.clients[conn] = true
	ws.LogInfo(fmt.Sprintf("WebSocket client connected: %s", r.RemoteAddr))

	// Send current sensor data to new client
	ws.sendInitialData(conn)

	for {
		var message WSMessage
		err := conn.ReadJSON(&message)
		if err != nil {
			ws.LogError("WebSocket read error", err)
			delete(ws.clients, conn)
			break
		}

		ws.handleMessage(conn, message)
	}

	ws.LogInfo(fmt.Sprintf("WebSocket client disconnected: %s", r.RemoteAddr))
}

func (ws *WebSocketProtocol) handleMessage(conn *websocket.Conn, message WSMessage) {
	switch message.Type {
	case "sensor_update":
		if message.SensorID >= 1 && message.SensorID <= 16 {
			ws.DataManager.UpdateSensorValue(message.SensorID, message.Value)
			ws.LogInfo(fmt.Sprintf("WebSocket update - Sensor %d: %.2f", message.SensorID, message.Value))

			// Send acknowledgment
			conn.WriteJSON(WSMessage{
				Type: "sensor_update_ack",
				Data: fmt.Sprintf("Sensor %d updated to %.2f", message.SensorID, message.Value),
			})
		}
	case "ping":
		conn.WriteJSON(WSMessage{Type: "pong"})
	case "get_sensors":
		sensors := ws.DataManager.GetAllSensors()
		conn.WriteJSON(WSMessage{
			Type: "sensors_data",
			Data: sensors,
		})
	}
}

func (ws *WebSocketProtocol) sendInitialData(conn *websocket.Conn) {
	sensors := ws.DataManager.GetAllSensors()
	conn.WriteJSON(WSMessage{
		Type: "initial_data",
		Data: sensors,
	})
}

func (ws *WebSocketProtocol) broadcastData() {
	ticker := time.NewTicker(100 * time.Millisecond) // 10 updates per second
	defer ticker.Stop()

	for range ticker.C {
		if !ws.Running {
			break
		}

		sensors := ws.DataManager.GetAllSensors()
		message := WSMessage{
			Type: "sensor_data",
			Data: sensors,
		}

		for client := range ws.clients {
			err := client.WriteJSON(message)
			if err != nil {
				client.Close()
				delete(ws.clients, client)
				ws.LogInfo("WebSocket client disconnected due to error")
			}
		}
	}
}

// GetClientCount returns the number of connected WebSocket clients
func (ws *WebSocketProtocol) GetClientCount() int {
	return len(ws.clients)
}
