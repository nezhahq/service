package service

import (
	"bytes"
	"strings"
	"testing"
)

func splitSystemdSections(t *testing.T, unit string) (unitSection, serviceSection string) {
	t.Helper()
	unitIdx := strings.Index(unit, "[Unit]")
	serviceIdx := strings.Index(unit, "[Service]")
	installIdx := strings.Index(unit, "[Install]")
	if unitIdx < 0 || serviceIdx <= unitIdx || installIdx <= serviceIdx {
		t.Fatalf("unexpected systemd section layout:\n%s", unit)
	}
	return unit[unitIdx:serviceIdx], unit[serviceIdx:installIdx]
}

func TestSystemdRenderUnitDefaultsAndDependencies(t *testing.T) {
	s := &systemd{
		Config: &Config{
			Name:        "example-agent",
			Description: "Example Agent",
			Arguments:   []string{"-c", "/etc/example/config.yml"},
			Dependencies: []string{
				"After=network-online.target time-sync.target",
				"Wants=network-online.target",
			},
		},
	}

	var buf bytes.Buffer
	if err := s.renderUnit(&buf, "/opt/example/agent"); err != nil {
		t.Fatalf("renderUnit failed: %v", err)
	}

	rendered := buf.String()
	unitSec, serviceSec := splitSystemdSections(t, rendered)

	for _, want := range []string{
		"StartLimitIntervalSec=60\n",
		"StartLimitBurst=10\n",
		"After=network-online.target time-sync.target\n",
		"Wants=network-online.target\n",
	} {
		if !strings.Contains(unitSec, want) {
			t.Errorf("[Unit] missing %q:\n%s", want, unitSec)
		}
	}
	for _, line := range strings.Split(unitSec, "\n") {
		if strings.HasSuffix(line, " ") {
			t.Errorf("[Unit] contains trailing whitespace on line %q:\n%s", line, unitSec)
		}
	}

	if strings.Contains(serviceSec, "StartLimitInterval") || strings.Contains(serviceSec, "StartLimitBurst") {
		t.Errorf("[Service] must not contain StartLimit directives:\n%s", serviceSec)
	}
	if !strings.Contains(serviceSec, "RestartSec=5\n") {
		t.Errorf("[Service] missing RestartSec=5:\n%s", serviceSec)
	}
}

func TestSystemdRenderUnitCustomAndNegativeOptions(t *testing.T) {
	t.Run("custom values", func(t *testing.T) {
		s := &systemd{
			Config: &Config{
				Name:        "example-agent",
				Description: "Example Agent",
				Option: KeyValue{
					"RestartSec":            15,
					"StartLimitIntervalSec": 120,
					"StartLimitBurst":       5,
				},
			},
		}
		var buf bytes.Buffer
		if err := s.renderUnit(&buf, "/opt/example/agent"); err != nil {
			t.Fatalf("renderUnit failed: %v", err)
		}
		unitSec, serviceSec := splitSystemdSections(t, buf.String())
		if !strings.Contains(unitSec, "StartLimitIntervalSec=120\n") || !strings.Contains(unitSec, "StartLimitBurst=5\n") {
			t.Fatalf("unexpected [Unit] section:\n%s", unitSec)
		}
		if !strings.Contains(serviceSec, "RestartSec=15\n") {
			t.Fatalf("unexpected [Service] section:\n%s", serviceSec)
		}
	})

	t.Run("negative values fall back to defaults", func(t *testing.T) {
		s := &systemd{
			Config: &Config{
				Name:        "example-agent",
				Description: "Example Agent",
				Option: KeyValue{
					"RestartSec":            -1,
					"StartLimitIntervalSec": -5,
					"StartLimitBurst":       -2,
				},
			},
		}
		var buf bytes.Buffer
		if err := s.renderUnit(&buf, "/opt/example/agent"); err != nil {
			t.Fatalf("renderUnit failed: %v", err)
		}
		unitSec, serviceSec := splitSystemdSections(t, buf.String())
		if !strings.Contains(unitSec, "StartLimitIntervalSec=60\n") || !strings.Contains(unitSec, "StartLimitBurst=10\n") {
			t.Fatalf("unexpected [Unit] section:\n%s", unitSec)
		}
		if !strings.Contains(serviceSec, "RestartSec=5\n") {
			t.Fatalf("unexpected [Service] section:\n%s", serviceSec)
		}
	})

	t.Run("custom SystemdScript overrides default", func(t *testing.T) {
		const custom = "[Unit]\nDescription={{.Description}}\n[Service]\nExecStart={{.Path}}\nRestartSec={{.RestartSec}}\n"
		s := &systemd{
			Config: &Config{
				Name:        "example-agent",
				Description: "Custom Agent",
				Option: KeyValue{
					"SystemdScript": custom,
					"RestartSec":    9,
				},
			},
		}
		var buf bytes.Buffer
		if err := s.renderUnit(&buf, "/opt/example/agent"); err != nil {
			t.Fatalf("renderUnit failed: %v", err)
		}
		want := "[Unit]\nDescription=Custom Agent\n[Service]\nExecStart=/opt/example/agent\nRestartSec=9\n"
		if buf.String() != want {
			t.Fatalf("got %q, want %q", buf.String(), want)
		}
	})
}
