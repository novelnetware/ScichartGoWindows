package protocols

import (
	"ScichartGoWindows/data"
	"ScichartGoWindows/firewall"
	"bufio"
	"fmt"
	"io"
	"net"
	"strconv"
	"strings"
	"time"
)

type TCPProtocol struct {
	BaseProtocol
	listener net.Listener
}

func NewTCPProtocol(port int, dm *data.DataManager) *TCPProtocol {
	return &TCPProtocol{
		BaseProtocol: BaseProtocol{
			Name:        "TCP",
			Port:        port,
			DataManager: dm,
			Running:     false,
		},
	}
}

func (tcp *TCPProtocol) Start() error {
	// Request firewall permission
	if !firewall.RequestFirewallPermission("tcp", tcp.Port) {
		return fmt.Errorf("firewall permission denied for TCP port %d", tcp.Port)
	}

	addr := fmt.Sprintf(":%d", tcp.Port)
	listener, err := net.Listen("tcp", addr)
	if err != nil {
		tcp.LogError("Failed to start TCP server", err)
		// Clean up firewall rule if creation failed
		firewall.RemoveFirewallRule("tcp", tcp.Port)
		return err
	}

	tcp.listener = listener
	tcp.Running = true

	tcp.LogInfo(fmt.Sprintf("TCP server started on port %d", tcp.Port))
	tcp.LogInfo("Clients can connect and send data in format: SENSOR_ID,VALUE")
	tcp.LogInfo("Example: '1,25.5' or '2:30.8'")

	go tcp.acceptConnections()
	return nil
}

func (tcp *TCPProtocol) Stop() error {
	tcp.Running = false
	if tcp.listener != nil {
		err := tcp.listener.Close()
		// Remove firewall rule when stopping
		firewall.RemoveFirewallRule("tcp", tcp.Port)
		return err
	}
	return nil
}

func (tcp *TCPProtocol) acceptConnections() {
	for tcp.Running {
		conn, err := tcp.listener.Accept()
		if err != nil {
			if tcp.Running {
				tcp.LogError("Failed to accept connection", err)
			}
			continue
		}

		tcp.LogInfo(fmt.Sprintf("Client connected: %s", conn.RemoteAddr()))
		go tcp.handleConnection(conn)
	}
}

// Update handleConnection to process data immediately
func (tcp *TCPProtocol) handleConnection(conn net.Conn) {
	defer conn.Close()

	reader := bufio.NewReader(conn)
	tcp.LogInfo(fmt.Sprintf("TCP client connected: %s", conn.RemoteAddr()))

	for tcp.Running {
		// Set read timeout to prevent blocking forever
		conn.SetReadDeadline(time.Now().Add(100 * time.Millisecond))

		line, err := reader.ReadString('\n')
		if err != nil {
			if netErr, ok := err.(net.Error); ok && netErr.Timeout() {
				// Timeout is expected, continue
				continue
			}
			if err != io.EOF {
				tcp.LogError("TCP read error", err)
			}
			break
		}

		// Process the line immediately
		tcp.processLine(line)
	}

	tcp.LogInfo(fmt.Sprintf("TCP client disconnected: %s", conn.RemoteAddr()))
}

// Enhance the TCP data processing to ensure updates are triggered
func (tcp *TCPProtocol) processLine(line string) {
	line = strings.TrimSpace(line)
	if line == "" {
		return
	}

	tcp.LogInfo(fmt.Sprintf("TCP data received: %s", line))

	// Support multiple data formats
	parts := strings.FieldsFunc(line, func(r rune) bool {
		return r == ',' || r == ':' || r == ';' || r == ' ' || r == '\t'
	})

	if len(parts) < 2 {
		tcp.LogError("Invalid data format", fmt.Errorf("expected at least 2 parts, got %d: %s", len(parts), line))
		return
	}

	sensorID, err := strconv.Atoi(strings.TrimSpace(parts[0]))
	if err != nil || sensorID < 1 || sensorID > 16 {
		tcp.LogError("Invalid sensor ID", fmt.Errorf("sensor ID must be 1-16, got: %s", parts[0]))
		return
	}

	value, err := strconv.ParseFloat(strings.TrimSpace(parts[1]), 64)
	if err != nil {
		tcp.LogError("Invalid value format", fmt.Errorf("value must be numeric, got: %s", parts[1]))
		return
	}

	// Update sensor data - this should trigger WebSocket updates
	tcp.DataManager.UpdateSensorValue(sensorID, value)
	tcp.LogInfo(fmt.Sprintf("TCP update - Sensor %d: %.2f", sensorID, value))
}
