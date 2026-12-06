package nodeconfig

import "testing"

func TestTrafficCapabilityAndPorts(t *testing.T) {
	satellite, station := New(), New()
	satellite.Node["container_name"] = "Satellite-1"
	station.Node["container_name"] = "GroundStation-1"
	if err := ConfigureTrafficService(satellite, 9000, 1); err != nil {
		t.Fatal(err)
	}
	// Eleven satellites precede ground station 1 in the constellation graph.
	if err := ConfigureTrafficService(station, 9000, 12); err != nil {
		t.Fatal(err)
	}
	for cfg, want := range map[*Config]int{satellite: 9001, station: 9012, New(): 0, nil: 0} {
		got, err := TrafficControlPort(cfg)
		if err != nil || got != want {
			t.Fatalf("got %d, %v; want %d", got, err, want)
		}
	}
	// A legacy listen_port alone does not advertise an unavailable service.
	ordinary := New()
	ordinary.Node["listen_port"] = "9001"
	if port, err := TrafficControlPort(ordinary); err != nil || port != 0 {
		t.Fatalf("ordinary satellite advertised a service: %d, %v", port, err)
	}
}

func TestTrafficPortRejectsInvalidConfiguration(t *testing.T) {
	for _, pair := range [][2]int{{0, 1}, {9000, 0}, {65535, 1}, {9000, 65536}} {
		if ConfigureTrafficService(New(), pair[0], pair[1]) == nil {
			t.Fatalf("accepted invalid allocation %v", pair)
		}
	}
	cfg := New()
	cfg.Node["traffic_service_enabled"] = "true"
	for _, port := range []string{"", "invalid", "0", "65536"} {
		cfg.Node["listen_port"] = port
		if _, err := TrafficControlPort(cfg); err == nil {
			t.Fatalf("accepted invalid port %q", port)
		}
	}
}
