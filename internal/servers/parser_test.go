package servers

import (
	"os"
	"strings"
	"testing"
)

func TestParseRealAssignmentCSV(t *testing.T) {
	file, err := os.Open("../../servers_filters_assignment.csv")
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()

	result, err := parseCSV(file)
	if err != nil {
		t.Fatal(err)
	}
	if len(result.Errors) != 0 {
		t.Fatalf("expected no row errors, got %d: %+v", len(result.Errors), result.Errors[0])
	}
	if len(result.Servers) != 486 {
		t.Fatalf("servers = %d, want 486", len(result.Servers))
	}
}

func TestParsePackedFields(t *testing.T) {
	result, err := parseCSV(strings.NewReader(strings.Join([]string{
		"Model,RAM,HDD,Location,Price",
		"Dell R730XD,128GBDDR4,4x480GBSSD,San FranciscoSFO-12,S$565.99",
	}, "\n")))
	if err != nil {
		t.Fatal(err)
	}
	if len(result.Servers) != 1 || len(result.Errors) != 0 {
		t.Fatalf("unexpected parse result: %+v", result)
	}
	server := result.Servers[0]
	if server.RAM.SizeGB != 128 || server.RAM.Type != "DDR4" {
		t.Errorf("RAM = %+v", server.RAM)
	}
	if server.Storage.TotalGB != 1920 || server.Storage.Type != "SSD" {
		t.Errorf("Storage = %+v", server.Storage)
	}
	if server.Location.City != "San Francisco" || server.Location.Code != "SFO-12" {
		t.Errorf("Location = %+v", server.Location)
	}
	if server.Price.Amount != "565.99" || server.Price.Currency != "SGD" {
		t.Errorf("Price = %+v", server.Price)
	}
}

func TestParseReportsBadRows(t *testing.T) {
	result, err := parseCSV(strings.NewReader(strings.Join([]string{
		"Model,RAM,HDD,Location,Price",
		"Good,16GBDDR3,2x1TBSATA2,DallasDAL-10,$10.00",
		"Bad,notram,2x1TBSATA2,DallasDAL-10,$10.00",
	}, "\n")))
	if err != nil {
		t.Fatal(err)
	}
	if len(result.Servers) != 1 {
		t.Fatalf("servers = %d, want 1", len(result.Servers))
	}
	if len(result.Errors) != 1 || result.Errors[0].Line != 3 {
		t.Fatalf("errors = %+v, want one error on line 3", result.Errors)
	}
}
