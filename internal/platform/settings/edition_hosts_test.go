package settings

import "veritmo/internal/platform/edition"

// The tests talk to fake servers, whose addresses have to be accepted first.
func init() {
	edition.AllowProviderHostsForTest("127.0.0.1", "localhost", "api.example.com", "ollama.example.com", "other.example.com", "moved.example.com", "example.com", "h", "192.168.1.50", "192.168.1.60", "10.1.1.1")
}
