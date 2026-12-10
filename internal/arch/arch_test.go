package arch

import (
	"path/filepath"
	"testing"
)

func TestParseAndAliases(t *testing.T) {
	cases := []struct {
		in      string
		topo    Topology
		style   Style
		cqrs    bool
		ddd     bool
		eda     bool
		wantErr bool
	}{
		{"modular,cqrs,ddd", TopologyModular, StyleDDD, true, true, false, false},
		{"microservices", TopologyMicroservices, StyleDDD, false, false, false, false},
		{"cqrs", TopologyFlat, StyleDDD, true, false, false, false},
		{"ddd", TopologyFlat, StyleDDD, false, true, false, false},
		{"haxagonal", TopologyFlat, StyleHexagonal, false, false, false, false},
		{"union", TopologyFlat, StyleOnion, false, false, false, false},
		{"union,cqrs", TopologyFlat, StyleOnion, true, false, false, false},
		{"clean-architecture", TopologyFlat, StyleClean, false, false, false, false},
		{"vertical", TopologyFlat, StyleVertical, false, false, false, false},
		{"vsa,cqrs", TopologyFlat, StyleVertical, true, false, false, false},
		{"n-tier", TopologyFlat, StyleNTier, false, false, false, false},
		{"layered", TopologyFlat, StyleNTier, false, false, false, false},
		{"mvc", TopologyFlat, StyleMVC, false, false, false, false},
		{"event-driven", TopologyFlat, StyleDDD, false, false, true, false},
		{"eda,microservices", TopologyMicroservices, StyleDDD, false, false, true, false},
		{"microkernel", TopologyMicrokernel, StyleDDD, false, false, false, false},
		{"microkernel,hexagonal,event-driven", TopologyMicrokernel, StyleHexagonal, false, false, true, false},
		{"modular,microservices", "", "", false, false, false, true},
		{"modular,microkernel", "", "", false, false, false, true},
		{"hexagonal,clean", "", "", false, false, false, true},
		{"mvc,n-tier", "", "", false, false, false, true},
		{"vertical,mvc", "", "", false, false, false, true},
		{"unknownarch", "", "", false, false, false, true},
	}

	for _, tc := range cases {
		spec, err := Parse(tc.in)
		if tc.wantErr {
			if err == nil {
				t.Errorf("Parse(%q): expected error", tc.in)
			}
			continue
		}
		if err != nil {
			t.Errorf("Parse(%q): unexpected error: %v", tc.in, err)
			continue
		}
		if spec.Topology != tc.topo || spec.Style != tc.style || spec.CQRS != tc.cqrs || spec.DDD != tc.ddd || spec.EventDriven != tc.eda {
			t.Errorf("Parse(%q) = %+v, want topo=%s style=%s cqrs=%v ddd=%v eda=%v",
				tc.in, spec, tc.topo, tc.style, tc.cqrs, tc.ddd, tc.eda)
		}
	}
}

func TestModularCQRSDDDLayoutMatchesUnpakSiamida(t *testing.T) {
	spec, err := Parse("modular,cqrs,ddd")
	if err != nil {
		t.Fatal(err)
	}
	l := spec.Layout("UnpakSiamida", "jenisfile")
	if l.DomainRel != filepath.Join("modules", "jenisfile", "domain") {
		t.Fatalf("unexpected domain rel: %s", l.DomainRel)
	}
	if l.EventRel != filepath.Join("modules", "jenisfile", "event") {
		t.Fatalf("unexpected event rel: %s", l.EventRel)
	}
	if l.AppRel != filepath.Join("modules", "jenisfile", "application") {
		t.Fatalf("unexpected app rel: %s", l.AppRel)
	}
	if l.InfraRel != filepath.Join("modules", "jenisfile", "infrastructure") {
		t.Fatalf("unexpected infra rel: %s", l.InfraRel)
	}
	if l.HttpRel != filepath.Join("modules", "jenisfile", "presentation") {
		t.Fatalf("unexpected presentation rel: %s", l.HttpRel)
	}
}

func TestNewArchLayouts(t *testing.T) {
	vSpec, _ := Parse("vertical")
	vl := vSpec.Layout("myapp", "app")
	if vl.DomainRel != filepath.Join("features", "model") || vl.AppRel != filepath.Join("features", "slices") {
		t.Fatalf("unexpected vertical layout: %+v", vl)
	}

	nSpec, _ := Parse("n-tier")
	nl := nSpec.Layout("myapp", "app")
	if nl.AppRel != filepath.Join("internal", "bll") || nl.InfraRel != filepath.Join("internal", "dal") {
		t.Fatalf("unexpected n-tier layout: %+v", nl)
	}

	mSpec, _ := Parse("mvc")
	ml := mSpec.Layout("myapp", "app")
	if ml.DomainRel != filepath.Join("internal", "models") || ml.HttpRel != filepath.Join("internal", "controllers", "http") {
		t.Fatalf("unexpected mvc layout: %+v", ml)
	}

	kSpec, _ := Parse("microkernel")
	kl := kSpec.Layout("myapp", "billing")
	if kl.KernelRel != "kernel" || kl.BaseRel != filepath.Join("plugins", "billing") {
		t.Fatalf("unexpected microkernel layout: %+v", kl)
	}
}
