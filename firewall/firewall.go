package firewall

import (
	"fmt"
	"log"
	"os/exec"
	"runtime"
)

// FirewallRule represents a Windows Firewall rule
type FirewallRule struct {
	Name     string
	Protocol string
	Port     int
	Action   string
}

// AddFirewallRule adds a Windows Firewall rule for the specified protocol and port
func AddFirewallRule(protocol string, port int) error {
	if runtime.GOOS != "windows" {
		return fmt.Errorf("firewall rules only supported on Windows")
	}

	ruleName := fmt.Sprintf("ScichartGoWindows_%s_Port_%d", protocol, port)

	var cmd *exec.Cmd

	switch protocol {
	case "tcp":
		cmd = exec.Command("netsh", "advfirewall", "firewall", "add", "rule",
			fmt.Sprintf("name=%s", ruleName),
			"dir=in",
			"action=allow",
			"protocol=TCP",
			fmt.Sprintf("localport=%d", port),
			"enable=yes")
	case "http":
		// HTTP typically uses TCP
		cmd = exec.Command("netsh", "advfirewall", "firewall", "add", "rule",
			fmt.Sprintf("name=%s", ruleName),
			"dir=in",
			"action=allow",
			"protocol=TCP",
			fmt.Sprintf("localport=%d", port),
			"enable=yes")
	case "websocket":
		// WebSocket typically uses TCP
		cmd = exec.Command("netsh", "advfirewall", "firewall", "add", "rule",
			fmt.Sprintf("name=%s", ruleName),
			"dir=in",
			"action=allow",
			"protocol=TCP",
			fmt.Sprintf("localport=%d", port),
			"enable=yes")
	default:
		return fmt.Errorf("unsupported protocol for firewall rule: %s", protocol)
	}

	output, err := cmd.CombinedOutput()
	if err != nil {
		return fmt.Errorf("failed to add firewall rule: %v\nOutput: %s", err, string(output))
	}

	log.Printf("✅ Firewall rule added: %s (Port %d %s)", ruleName, port, protocol)
	return nil
}

// RemoveFirewallRule removes a Windows Firewall rule
func RemoveFirewallRule(protocol string, port int) error {
	if runtime.GOOS != "windows" {
		return nil
	}

	ruleName := fmt.Sprintf("ScichartGoWindows_%s_Port_%d", protocol, port)
	cmd := exec.Command("netsh", "advfirewall", "firewall", "delete", "rule",
		fmt.Sprintf("name=%s", ruleName))

	_, err := cmd.CombinedOutput()
	if err != nil {
		// It's okay if the rule doesn't exist
		log.Printf("⚠️ Could not remove firewall rule (might not exist): %v", err)
		return nil
	}

	log.Printf("✅ Firewall rule removed: %s", ruleName)
	return nil
}

// CheckFirewallRule checks if a firewall rule exists
func CheckFirewallRule(protocol string, port int) (bool, error) {
	if runtime.GOOS != "windows" {
		return true, nil // Assume it's okay on non-Windows
	}

	ruleName := fmt.Sprintf("ScichartGoWindows_%s_Port_%d", protocol, port)
	cmd := exec.Command("netsh", "advfirewall", "firewall", "show", "rule",
		fmt.Sprintf("name=%s", ruleName))

	output, err := cmd.CombinedOutput()
	if err != nil {
		return false, nil
	}

	return string(output) != "", nil
}

// RequestFirewallPermission asks user for firewall permission and adds the rule
func RequestFirewallPermission(protocol string, port int) bool {
	fmt.Printf("\n🔥 FIREWALL PERMISSION REQUEST\n")
	fmt.Printf("===============================\n")
	fmt.Printf("Protocol: %s\n", protocol)
	fmt.Printf("Port: %d\n", port)
	fmt.Printf("Application: ScichartGoWindows\n")
	fmt.Printf("\nThis application needs to open port %d for %s communication.\n", port, protocol)
	fmt.Printf("Windows Firewall will be configured to allow this.\n")
	fmt.Printf("\nDo you want to allow this? (yes/no): ")

	var response string
	fmt.Scanln(&response)

	if response == "yes" || response == "y" || response == "Y" {
		err := AddFirewallRule(protocol, port)
		if err != nil {
			fmt.Printf("❌ Failed to add firewall rule: %v\n", err)
			fmt.Printf("Please manually allow the application in Windows Firewall.\n")
			return false
		}
		fmt.Printf("✅ Firewall rule added successfully!\n")
		return true
	} else {
		fmt.Printf("❌ Firewall permission denied. The application may not function properly.\n")
		return false
	}
}
