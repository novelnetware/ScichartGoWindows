package protocols

import (
	"ScichartGoWindows/data"
	"bufio"
	"fmt"
	"os/exec"
	"runtime"
	"strconv"
	"strings"
	"time"

	"go.bug.st/serial"
)

type SerialProtocol struct {
	BaseProtocol
	portName string
	baudRate int
	port     serial.Port
	scanner  *bufio.Scanner
}

func NewSerialProtocol(portName string, baudRate int, dm *data.DataManager) *SerialProtocol {
	return &SerialProtocol{
		BaseProtocol: BaseProtocol{
			Name:        "Serial",
			DataManager: dm,
			Running:     false,
		},
		portName: portName,
		baudRate: baudRate,
	}
}

// GetSerialPorts returns list of available serial ports with better error handling
// Enhanced GetSerialPorts with multiple detection methods
func GetSerialPorts() (map[string]interface{}, error) {
	var ports []string
	var err error

	// Try different methods based on OS
	if runtime.GOOS == "windows" {
		ports, err = getWindowsSerialPorts()
	} else {
		ports, err = serial.GetPortsList()
	}

	if err != nil {
		return map[string]interface{}{
			"ports": []string{},
			"error": err.Error(),
		}, fmt.Errorf("failed to get serial ports: %v", err)
	}

	if len(ports) == 0 {
		// Try alternative methods
		altPorts, altErr := getAlternativeSerialPorts()
		if altErr == nil && len(altPorts) > 0 {
			ports = altPorts
		}
	}

	// Remove duplicates and sort
	ports = removeDuplicates(ports)

	if len(ports) == 0 {
		return map[string]interface{}{
			"ports": []string{},
			"info":  "No serial ports found. Try installing virtual serial port drivers.",
		}, nil
	}

	return map[string]interface{}{
		"ports": ports,
		"count": len(ports),
	}, nil
}

// Windows-specific serial port detection
func getWindowsSerialPorts() ([]string, error) {
	ports := []string{}

	// Method 1: Use go.bug.st/serial (registry-based)
	registryPorts, err := serial.GetPortsList()
	if err == nil {
		ports = append(ports, registryPorts...)
	}

	// Method 2: Use WMI to query serial ports
	wmiPorts, err := getWMISerialPorts()
	if err == nil {
		ports = append(ports, wmiPorts...)
	}

	// Method 3: Check device manager via PowerShell
	psPorts, err := getPowerShellSerialPorts()
	if err == nil {
		ports = append(ports, psPorts...)
	}

	return ports, nil
}

// Get serial ports using WMI
func getWMISerialPorts() ([]string, error) {
	if runtime.GOOS != "windows" {
		return []string{}, nil
	}

	cmd := exec.Command("wmic", "path", "Win32_SerialPort", "get", "DeviceID")
	output, err := cmd.CombinedOutput()
	if err != nil {
		return []string{}, err
	}

	ports := []string{}
	lines := strings.Split(string(output), "\n")
	for _, line := range lines {
		line = strings.TrimSpace(line)
		if strings.HasPrefix(line, "COM") {
			ports = append(ports, line)
		}
	}

	return ports, nil
}

// Get serial ports using PowerShell
func getPowerShellSerialPorts() ([]string, error) {
	if runtime.GOOS != "windows" {
		return []string{}, nil
	}

	psCommand := `Get-WmiObject -Query "SELECT DeviceID FROM Win32_SerialPort" | Select-Object -ExpandProperty DeviceID`
	cmd := exec.Command("powershell", "-Command", psCommand)
	output, err := cmd.CombinedOutput()
	if err != nil {
		return []string{}, err
	}

	ports := []string{}
	lines := strings.Split(string(output), "\n")
	for _, line := range lines {
		line = strings.TrimSpace(line)
		if strings.HasPrefix(line, "COM") {
			ports = append(ports, line)
		}
	}

	return ports, nil
}

// Alternative serial port detection methods
func getAlternativeSerialPorts() ([]string, error) {
	ports := []string{}

	// Check common COM ports on Windows
	if runtime.GOOS == "windows" {
		commonPorts := []string{"COM1", "COM2", "COM3", "COM4", "COM5", "COM6", "COM7", "COM8", "COM9"}
		for _, port := range commonPorts {
			if isSerialPortAvailable(port) {
				ports = append(ports, port)
			}
		}
	}

	return ports, nil
}

// Check if a serial port is available by trying to open it
func isSerialPortAvailable(portName string) bool {
	mode := &serial.Mode{
		BaudRate: 9600,
	}

	port, err := serial.Open(portName, mode)
	if err != nil {
		return false
	}
	port.Close()
	return true
}

// Remove duplicate ports from the list
func removeDuplicates(ports []string) []string {
	keys := make(map[string]bool)
	uniquePorts := []string{}
	for _, port := range ports {
		if _, value := keys[port]; !value {
			keys[port] = true
			uniquePorts = append(uniquePorts, port)
		}
	}
	return uniquePorts
}

// GetPortInfo returns detailed information about a serial port
func GetPortInfo(portName string) (map[string]string, error) {
	info := make(map[string]string)

	// Try to open the port to get information
	mode := &serial.Mode{
		BaudRate: 9600,
	}

	port, err := serial.Open(portName, mode)
	if err != nil {
		info["name"] = portName
		info["status"] = "unavailable"
		info["error"] = err.Error()
		return info, nil
	}
	defer port.Close()

	info["name"] = portName
	info["status"] = "available"
	info["baud_supported"] = "9600,115200,230400,460800,921600"
	info["data_bits"] = "8"
	info["stop_bits"] = "1"
	info["parity"] = "None"

	return info, nil
}

func (sp *SerialProtocol) Start() error {
	// Validate port name
	if sp.portName == "" {
		return fmt.Errorf("serial port name cannot be empty")
	}

	// Configure serial port
	mode := &serial.Mode{
		BaudRate: sp.baudRate,
		DataBits: 8,
		Parity:   serial.NoParity,
		StopBits: serial.OneStopBit,
	}

	// Open serial port
	port, err := serial.Open(sp.portName, mode)
	if err != nil {
		sp.LogError("Failed to open serial port", err)
		return fmt.Errorf("failed to open serial port %s: %v", sp.portName, err)
	}

	sp.port = port
	sp.scanner = bufio.NewScanner(port)
	sp.Running = true

	sp.LogInfo(fmt.Sprintf("Serial port opened: %s at %d baud", sp.portName, sp.baudRate))
	sp.LogInfo("Expected data format: SENSOR_ID,VALUE (e.g., '1,25.5' or '1:25.5')")

	go sp.readData()
	return nil
}

func (sp *SerialProtocol) Stop() error {
	sp.Running = false
	if sp.port != nil {
		return sp.port.Close()
	}
	return nil
}

func (sp *SerialProtocol) readData() {
	buffer := make([]byte, 1024)

	for sp.Running {
		n, err := sp.port.Read(buffer)
		if err != nil {
			if sp.Running { // Only log if we're supposed to be running
				sp.LogError("Failed to read from serial port", err)
			}
			time.Sleep(100 * time.Millisecond)
			continue
		}

		if n > 0 {
			data := string(buffer[:n])
			sp.processData(data)
		}

		// Small delay to prevent CPU spinning
		time.Sleep(10 * time.Millisecond)
	}

	sp.LogInfo("Serial data reading stopped")
}

func (sp *SerialProtocol) processData(data string) {
	// Split by lines and process each line
	lines := strings.Split(strings.ReplaceAll(data, "\r\n", "\n"), "\n")

	for _, line := range lines {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}

		sp.LogInfo(fmt.Sprintf("Serial data received: %s", line))

		// Parse data format: "SENSOR_ID,VALUE" or "SENSOR_ID:VALUE" or "SENSOR_ID VALUE"
		parts := strings.FieldsFunc(line, func(r rune) bool {
			return r == ',' || r == ':' || r == ';' || r == ' ' || r == '\t'
		})

		if len(parts) < 2 {
			sp.LogError("Invalid data format", fmt.Errorf("expected at least 2 parts, got %d: %s", len(parts), line))
			continue
		}

		sensorID, err := strconv.Atoi(strings.TrimSpace(parts[0]))
		if err != nil || sensorID < 1 || sensorID > 16 {
			sp.LogError("Invalid sensor ID", fmt.Errorf("sensor ID must be 1-16, got: %s", parts[0]))
			continue
		}

		value, err := strconv.ParseFloat(strings.TrimSpace(parts[1]), 64)
		if err != nil {
			sp.LogError("Invalid value format", fmt.Errorf("value must be numeric, got: %s", parts[1]))
			continue
		}

		// Update sensor data
		sp.DataManager.UpdateSensorValue(sensorID, value)
		sp.LogInfo(fmt.Sprintf("Serial update - Sensor %d: %.2f", sensorID, value))
	}
}

// WriteData sends data to the serial port (for bidirectional communication)
func (sp *SerialProtocol) WriteData(data string) error {
	if sp.port == nil {
		return fmt.Errorf("serial port not open")
	}

	_, err := sp.port.Write([]byte(data))
	return err
}
