//go:build dev

// Command bookings cannot start until the application has a real availability source.
package main

import "log"

func main() {
	log.Fatal("Bookings is unavailable. The scheduling tests do not provide a booking service.")
}
