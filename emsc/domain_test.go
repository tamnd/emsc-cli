package emsc

import (
	"strings"
	"testing"
)

func TestDomainInfo(t *testing.T) {
	info := Domain{}.Info()
	if info.Scheme != "emsc" {
		t.Errorf("Scheme = %q, want emsc", info.Scheme)
	}
	if len(info.Hosts) == 0 || info.Hosts[0] != Host {
		t.Errorf("Hosts = %v, want [%s]", info.Hosts, Host)
	}
	if info.Identity.Binary != "emsc" {
		t.Errorf("Identity.Binary = %q, want emsc", info.Identity.Binary)
	}
}

func TestClassify(t *testing.T) {
	id := "20230131_0000095"
	typ, got, err := Domain{}.Classify(id)
	if err != nil {
		t.Fatalf("Classify: %v", err)
	}
	if typ != "event" {
		t.Errorf("type = %q, want event", typ)
	}
	if got != id {
		t.Errorf("id = %q, want %q", got, id)
	}
}

func TestClassifyEmpty(t *testing.T) {
	_, _, err := Domain{}.Classify("")
	if err == nil {
		t.Error("expected error for empty input, got nil")
	}
}

func TestLocate(t *testing.T) {
	id := "20230131_0000095"
	got, err := Domain{}.Locate("event", id)
	if err != nil {
		t.Fatalf("Locate: %v", err)
	}
	if !strings.Contains(got, "unid=") {
		t.Errorf("Locate = %q, want URL containing unid=", got)
	}
	if !strings.Contains(got, id) {
		t.Errorf("Locate = %q, want URL containing %s", got, id)
	}
}

func TestLocateUnknown(t *testing.T) {
	_, err := Domain{}.Locate("unknown", "foo")
	if err == nil {
		t.Error("expected error for unknown type, got nil")
	}
}
