package main

import (
	"ScichartGoWindows/data"
	"ScichartGoWindows/protocols"
	"ScichartGoWindows/web"
	"fmt"
	"log"
	"os/exec"
	"runtime"
	"strings"
)

// App struct must implement both methods to satisfy the AppInterface
type App struct {
	DataManager     *data.DataManager
	Protocol        protocols.Protocol
	WebServer       *web.Server
	CurrentConfig   *protocols.ProtocolConfig
	currentProtocol string
}

func main() {
	fmt.Println("=== SciChart Go Windows Application ===")
	fmt.Println("Initializing application...")

	// Check if we're on Windows for firewall features
	if runtime.GOOS != "windows" {
		fmt.Println("⚠️  Warning: This application is optimized for Windows")
		fmt.Println("   Firewall automation may not work on other platforms")
	}

	// Initialize data manager with 500 data points buffer
	dataManager := data.NewDataManager(500)

	// Initialize web server with data manager
	webServer := web.NewServer(dataManager)

	app := &App{
		DataManager: dataManager,
		WebServer:   webServer,
	}

	// Set app reference in web server for protocol control
	// This will work because App implements both required methods
	webServer.SetApp(app)

	// Start configuration server
	fmt.Println("Starting configuration server on http://localhost:8080")
	fmt.Println("Please open your browser and navigate to: http://localhost:8080")

	// Open browser automatically (Windows)
	if runtime.GOOS == "windows" {
		openBrowser("http://localhost:8080")
	}

	// Start the web server
	if err := webServer.Start(8080); err != nil {
		log.Fatalf("Failed to start web server: %v", err)
	}
}

func (app *App) StartProtocol(config *protocols.ProtocolConfig) error {
	// Stop current protocol if running
	if app.Protocol != nil && app.Protocol.IsRunning() {
		app.Protocol.Stop()
	}

	app.CurrentConfig = config
	app.currentProtocol = config.ProtocolType

	var protocol protocols.Protocol
	var err error

	switch config.ProtocolType {
	case "tcp":
		port := config.Port
		if port == 0 {
			port = 8081
		}
		protocol = protocols.NewTCPProtocol(port, app.DataManager)
		fmt.Printf("🔌 TCP Server started on port %d\n", port)
		fmt.Printf("📡 Clients can connect and send data in format: SENSOR_ID,VALUE\n")

	case "http":
		port := config.Port
		if port == 0 {
			port = 8082
		}
		protocol = protocols.NewHTTPProtocol(port, app.DataManager)
		fmt.Printf("🌐 HTTP Server started on port %d\n", port)
		fmt.Printf("📡 Send POST requests to http://localhost:%d/api/sensor\n", port)

	case "websocket":
		port := config.Port
		if port == 0 {
			port = 8083
		}
		protocol = protocols.NewWebSocketProtocol(port, app.DataManager)
		fmt.Printf("🔗 WebSocket Server started on port %d\n", port)
		fmt.Printf("📡 Connect to ws://localhost:%d/ws for real-time communication\n", port)

	case "virtual":
		protocol = protocols.NewVirtualProtocol(app.DataManager)
		fmt.Printf("🎲 Virtual data generation started\n")
		fmt.Printf("📊 Generating realistic random data for 16 sensors\n")

	case "serial":
		if config.SerialPort == "" {
			return fmt.Errorf("serial port not specified")
		}
		if config.BaudRate == 0 {
			config.BaudRate = 115200
		}
		protocol = protocols.NewSerialProtocol(config.SerialPort, config.BaudRate, app.DataManager)
		fmt.Printf("🔌 Serial port opened: %s at %d baud\n", config.SerialPort, config.BaudRate)
		fmt.Printf("📡 Expected data format: SENSOR_ID,VALUE (e.g., '1,25.5')\n")

	default:
		return fmt.Errorf("unknown protocol: %s", config.ProtocolType)
	}

	app.Protocol = protocol
	err = protocol.Start()

	if err != nil {
		return fmt.Errorf("failed to start %s protocol: %v", config.ProtocolType, err)
	}

	fmt.Printf("✅ %s protocol started successfully\n", config.ProtocolType)
	return nil
}

// GetCurrentProtocol returns the current active protocol - REQUIRED for the interface
func (app *App) GetCurrentProtocol() string {
	if app.currentProtocol != "" {
		return strings.ToUpper(app.currentProtocol)
	}
	return "Not configured"
}

func openBrowser(url string) {
	var cmd string
	var args []string

	switch runtime.GOOS {
	case "windows":
		cmd = "cmd"
		args = []string{"/c", "start"}
	case "darwin":
		cmd = "open"
	default:
		cmd = "xdg-open"
	}
	args = append(args, url)

	if err := exec.Command(cmd, args...).Start(); err != nil {
		fmt.Printf("Failed to open browser automatically: %v\n", err)
		fmt.Printf("Please manually open: %s\n", url)
	}
}
