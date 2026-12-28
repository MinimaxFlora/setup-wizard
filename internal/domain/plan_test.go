// SPDX-License-Identifier: MIT
package domain

import "testing"

func TestValidatePlan(t *testing.T) {
	cases := []struct {
		name string
		plan NetworkPlan
		ok   bool
	}{
		{"dhcp ok", NetworkPlan{Mode: ModeDHCP, WANPort: "eth1", LANIP: "10.0.0.1", Prefix: 24}, true},
		{"dhcp gateway rejected", NetworkPlan{Mode: ModeDHCP, WANPort: "eth1", LANIP: "10.0.0.1", Prefix: 24, Gateway: "10.0.0.254"}, false},
		{"pppoe ok", NetworkPlan{Mode: ModePPPoE, WANPort: "eth1", LANIP: "10.0.0.1", Prefix: 24, PPPoE: "user", Secret: "pw"}, true},
		{"pppoe no secret", NetworkPlan{Mode: ModePPPoE, WANPort: "eth1", LANIP: "10.0.0.1", Prefix: 24, PPPoE: "user"}, false},
		{"bypass ok", NetworkPlan{Mode: ModeBypass, LANIP: "192.168.1.2", Prefix: 24, Gateway: "192.168.1.1"}, true},
		{"bypass gateway other subnet", NetworkPlan{Mode: ModeBypass, LANIP: "192.168.1.2", Prefix: 24, Gateway: "192.168.2.1"}, false},
		{"bypass gateway equals lan", NetworkPlan{Mode: ModeBypass, LANIP: "192.168.1.1", Prefix: 24, Gateway: "192.168.1.1"}, false},
		{"prefix /32 rejected", NetworkPlan{Mode: ModeDHCP, WANPort: "eth1", LANIP: "10.0.0.1", Prefix: 32}, false},
		{"prefix /0 rejected", NetworkPlan{Mode: ModeDHCP, WANPort: "eth1", LANIP: "10.0.0.1", Prefix: 0}, false},
		{"network address rejected", NetworkPlan{Mode: ModeDHCP, WANPort: "eth1", LANIP: "10.0.0.0", Prefix: 24}, false},
		{"broadcast rejected", NetworkPlan{Mode: ModeDHCP, WANPort: "eth1", LANIP: "10.0.0.255", Prefix: 24}, false},
		{"bad dns", NetworkPlan{Mode: ModeBypass, LANIP: "192.168.1.2", Prefix: 24, Gateway: "192.168.1.1", DNS: []string{"999.1.1.1"}}, false},
		{"unknown mode", NetworkPlan{Mode: "static", LANIP: "10.0.0.1", Prefix: 24}, false},
	}
	for _, c := range cases {
		err := c.plan.Validate()
		if c.ok && err != nil {
			t.Errorf("%s: unexpected error %v", c.name, err)
		}
		if !c.ok && err == nil {
			t.Errorf("%s: expected error", c.name)
		}
	}
}

func TestValidatePorts(t *testing.T) {
	ports := []string{"eth0", "eth1"}
	if err := (NetworkPlan{Mode: ModeDHCP, WANPort: "eth9"}).ValidatePorts(ports); err == nil {
		t.Fatal("missing WAN port should fail")
	}
	if err := (NetworkPlan{Mode: ModeDHCP, WANPort: "eth0"}).ValidatePorts([]string{"eth0"}); err == nil {
		t.Fatal("single port main router should fail")
	}
	if err := (NetworkPlan{Mode: ModeBypass}).ValidatePorts([]string{"eth0"}); err != nil {
		t.Fatal(err)
	}
}

func TestMaskAndVersion(t *testing.T) {
	if p, err := MaskToPrefix("255.255.255.0"); err != nil || p != 24 {
		t.Fatalf("prefix = %d, %v", p, err)
	}
	if _, err := MaskToPrefix("255.0.255.0"); err == nil {
		t.Fatal("non-contiguous mask should fail")
	}
	if CompareVersion("v1.0.0", "0.9.0") <= 0 || CompareVersion("0.9.0", "1.0.0") >= 0 ||
		CompareVersion("v1.0.0", "1.0.0") != 0 {
		t.Fatal("version compare wrong")
	}
	// A pre-reset build must still update to the single v1.0.0 release.
	if !UpdateAvailable("v1.0.0", "9.9.9") || UpdateAvailable("v1.0.0", "1.0.0") ||
		UpdateAvailable("1.0.0", "v1.0.0") {
		t.Fatal("update availability wrong")
	}
	if got := ParseDNS("223.5.5.5, 119.29.29.29;1.1.1.1"); len(got) != 3 {
		t.Fatalf("ParseDNS = %v", got)
	}
}
