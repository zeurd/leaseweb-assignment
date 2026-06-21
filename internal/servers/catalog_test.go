package servers

import (
	"context"
	"reflect"
	"strings"
	"testing"
)

const sampleCSV = `Model,RAM,HDD,Location,Price
Dell R210,16GBDDR3,2x2TBSATA2,AmsterdamAMS-01,€49.99
HP DL180,32GBDDR3,8x2TBSATA2,DallasDAL-10,$119.00
RH2288,128GBDDR4,4x480GBSSD,SingaporeSIN-11,S$227.99
IBM X3630,64GBDDR3,1x120GBSSD,DallasDAL-10,$80.00`

func TestCatalogImportReplaceAndAppend(t *testing.T) {
	ctx := context.Background()
	catalog := NewCatalog()

	result, err := catalog.Import(ctx, strings.NewReader(sampleCSV), ModeReplace)
	if err != nil {
		t.Fatal(err)
	}
	if result.Imported != 4 || result.Skipped != 0 {
		t.Fatalf("import result = %+v", result)
	}
	page, err := catalog.List(ctx, Filter{})
	if err != nil {
		t.Fatal(err)
	}
	if page.Pagination.Total != 4 || page.Data[0].ID != 1 {
		t.Fatalf("page = %+v", page)
	}

	if _, err := catalog.Import(ctx, strings.NewReader(sampleCSV), ModeAppend); err != nil {
		t.Fatal(err)
	}
	page, _ = catalog.List(ctx, Filter{})
	if page.Pagination.Total != 8 {
		t.Fatalf("append total = %d, want 8", page.Pagination.Total)
	}

	if _, err := catalog.Import(ctx, strings.NewReader(sampleCSV), ModeReplace); err != nil {
		t.Fatal(err)
	}
	page, _ = catalog.List(ctx, Filter{})
	if page.Pagination.Total != 4 || page.Data[0].ID != 1 {
		t.Fatalf("replace should reset data and IDs, got %+v", page)
	}
}

func TestCatalogFilters(t *testing.T) {
	ctx := context.Background()
	catalog := NewCatalog()
	if _, err := catalog.Import(ctx, strings.NewReader(sampleCSV), ModeReplace); err != nil {
		t.Fatal(err)
	}

	min := 1000
	max := 5000
	tests := []struct {
		name   string
		filter Filter
		total  int
	}{
		{"storage range", Filter{StorageMinGB: &min, StorageMaxGB: &max}, 2},
		{"ram", Filter{RAMGB: []int{16, 128}}, 2},
		{"disk type", Filter{HDDType: "ssd"}, 2},
		{"location code", Filter{Locations: []string{"DAL-10"}}, 2},
		{"location city", Filter{Locations: []string{"Amsterdam"}}, 1},
		{"combined", Filter{HDDType: "SSD", Locations: []string{"DAL-10"}}, 1},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			page, err := catalog.List(ctx, tc.filter)
			if err != nil {
				t.Fatal(err)
			}
			if page.Pagination.Total != tc.total {
				t.Fatalf("total = %d, want %d", page.Pagination.Total, tc.total)
			}
		})
	}
}

func TestCatalogOptionsFollowAssignmentValues(t *testing.T) {
	ctx := context.Background()
	catalog := NewCatalog()
	if _, err := catalog.Import(ctx, strings.NewReader(sampleCSV), ModeReplace); err != nil {
		t.Fatal(err)
	}

	options, err := catalog.Options(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if want := []int{0, 250, 500, 1000, 2000, 3000, 4000, 8000, 12000, 24000, 48000, 72000}; !reflect.DeepEqual(options.StorageGB, want) {
		t.Fatalf("storage options = %v, want %v", options.StorageGB, want)
	}
	if want := []int{2, 4, 8, 12, 16, 24, 32, 48, 64, 96, 128}; !reflect.DeepEqual(options.RAMGB, want) {
		t.Fatalf("RAM options = %v, want %v", options.RAMGB, want)
	}
	if len(options.Locations) != 3 {
		t.Fatalf("locations = %+v, want 3 distinct location codes", options.Locations)
	}
}

func TestCatalogSortsByPriceAndStorage(t *testing.T) {
	ctx := context.Background()
	catalog := NewCatalog()
	if _, err := catalog.Import(ctx, strings.NewReader(sampleCSV), ModeReplace); err != nil {
		t.Fatal(err)
	}

	price, err := catalog.List(ctx, Filter{Sort: SortPrice, Order: OrderAsc})
	if err != nil {
		t.Fatal(err)
	}
	if got, want := serverIDs(price.Data), []int{1, 4, 2, 3}; !reflect.DeepEqual(got, want) {
		t.Fatalf("price ascending IDs = %v, want %v", got, want)
	}

	storage, err := catalog.List(ctx, Filter{Sort: SortStorage, Order: OrderDesc})
	if err != nil {
		t.Fatal(err)
	}
	if got, want := serverIDs(storage.Data), []int{2, 1, 3, 4}; !reflect.DeepEqual(got, want) {
		t.Fatalf("storage descending IDs = %v, want %v", got, want)
	}
}

func serverIDs(servers []Server) []int {
	ids := make([]int, len(servers))
	for i, server := range servers {
		ids[i] = server.ID
	}
	return ids
}

func TestCatalogValidation(t *testing.T) {
	ctx := context.Background()
	catalog := NewCatalog()
	if _, err := catalog.Import(ctx, strings.NewReader(sampleCSV), ModeReplace); err != nil {
		t.Fatal(err)
	}
	if _, err := catalog.List(ctx, Filter{HDDType: "NVME"}); err == nil {
		t.Fatal("expected bad hdd_type error")
	}
	if _, err := catalog.List(ctx, Filter{RAMGB: []int{-1}}); err == nil {
		t.Fatal("expected bad RAM error")
	}
}

func TestCatalogCanUseAnotherStore(t *testing.T) {
	store := &recordingStore{}
	catalog := NewCatalogWithStore(store)

	if _, err := catalog.Import(context.Background(), strings.NewReader(sampleCSV), ModeReplace); err != nil {
		t.Fatal(err)
	}
	if store.replaceCalls != 1 || len(store.saved) != 4 {
		t.Fatalf("store was not used for replace: %+v", store)
	}
	if _, err := catalog.List(context.Background(), Filter{}); err != nil {
		t.Fatal(err)
	}
	if store.listCalls != 1 {
		t.Fatal("store was not used for list")
	}
	if _, err := catalog.Options(context.Background()); err != nil {
		t.Fatal(err)
	}
	if store.optionsCalls != 1 {
		t.Fatal("store was not used for options")
	}
}

type recordingStore struct {
	replaceCalls int
	listCalls    int
	optionsCalls int
	saved        []Server
}

func (s *recordingStore) Replace(_ context.Context, servers []Server) (int, error) {
	s.replaceCalls++
	s.saved = append([]Server(nil), servers...)
	return len(servers), nil
}

func (s *recordingStore) Append(_ context.Context, servers []Server) (int, error) {
	s.saved = append(s.saved, servers...)
	return len(servers), nil
}

func (s *recordingStore) List(_ context.Context, _ Filter) (ListResult, error) {
	s.listCalls++
	return ListResult{Data: []Server{}, Pagination: Pagination{Page: 1, PageSize: 50}}, nil
}

func (s *recordingStore) Options(_ context.Context) (FilterOptions, error) {
	s.optionsCalls++
	return FilterOptions{}, nil
}

var _ Store = (*recordingStore)(nil)
