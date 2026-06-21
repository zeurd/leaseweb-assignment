package servers

import (
	"bytes"
	"encoding/json"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"
)

func TestHTTPImportListAndFilter(t *testing.T) {
	handler := NewHandler(NewCatalog())

	rec := request(t, handler, http.MethodPost, "/api/v1/servers/import", strings.NewReader(sampleCSV), "text/csv")
	if rec.Code != http.StatusOK {
		t.Fatalf("import status = %d body=%s", rec.Code, rec.Body.String())
	}

	rec = request(t, handler, http.MethodGet, "/api/v1/servers?ram=16GB,128GB&hdd_type=SSD&page_size=1", nil, "")
	if rec.Code != http.StatusOK {
		t.Fatalf("list status = %d body=%s", rec.Code, rec.Body.String())
	}
	var page ListResult
	decode(t, rec.Body.Bytes(), &page)
	if page.Pagination.Total != 1 || len(page.Data) != 1 {
		t.Fatalf("page = %+v", page)
	}
	if page.Data[0].Storage.Type != "SSD" || page.Data[0].RAM.SizeGB != 128 {
		t.Fatalf("unexpected server = %+v", page.Data[0])
	}
}

func TestHTTPMultipartImport(t *testing.T) {
	handler := NewHandler(NewCatalog())
	var body bytes.Buffer
	writer := multipart.NewWriter(&body)
	part, err := writer.CreateFormFile("file", "servers.csv")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := io.WriteString(part, sampleCSV); err != nil {
		t.Fatal(err)
	}
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}

	rec := request(t, handler, http.MethodPost, "/api/v1/servers/import", &body, writer.FormDataContentType())
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d body=%s", rec.Code, rec.Body.String())
	}
}

func TestHTTPAllInvalidImportIncludesDetails(t *testing.T) {
	handler := NewHandler(NewCatalog())
	body := "Model,RAM,HDD,Location,Price\nBad,notram,2x1TBSATA2,DallasDAL-10,$10.00"
	rec := request(t, handler, http.MethodPost, "/api/v1/servers/import", strings.NewReader(body), "text/csv")
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status = %d body=%s", rec.Code, rec.Body.String())
	}
	var response struct {
		Error struct {
			Details ImportResult `json:"details"`
		} `json:"error"`
	}
	decode(t, rec.Body.Bytes(), &response)
	if response.Error.Details.Skipped != 1 || len(response.Error.Details.Errors) != 1 {
		t.Fatalf("details = %+v", response.Error.Details)
	}
}

func TestHTTPFilterOptions(t *testing.T) {
	handler := NewHandler(NewCatalog())
	request(t, handler, http.MethodPost, "/api/v1/servers/import", strings.NewReader(sampleCSV), "text/csv")

	rec := request(t, handler, http.MethodGet, "/api/v1/servers/filters", nil, "")
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d body=%s", rec.Code, rec.Body.String())
	}
	var response struct {
		Data FilterOptions `json:"data"`
	}
	decode(t, rec.Body.Bytes(), &response)
	if want := []int{2, 4, 8, 12, 16, 24, 32, 48, 64, 96, 128}; !reflect.DeepEqual(response.Data.RAMGB, want) {
		t.Fatalf("RAM options = %+v, want %+v", response.Data.RAMGB, want)
	}
	if want := []int{0, 250, 500, 1000, 2000, 3000, 4000, 8000, 12000, 24000, 48000, 72000}; !reflect.DeepEqual(response.Data.StorageGB, want) {
		t.Fatalf("storage options = %+v, want %+v", response.Data.StorageGB, want)
	}
	if len(response.Data.Locations) == 0 {
		t.Fatal("expected locations from imported data")
	}
}

func TestHTTPValidationErrors(t *testing.T) {
	handler := NewHandler(NewCatalog())
	request(t, handler, http.MethodPost, "/api/v1/servers/import", strings.NewReader(sampleCSV), "text/csv")

	for _, target := range []string{
		"/api/v1/servers?hdd_type=NVME",
		"/api/v1/servers?page=0",
		"/api/v1/servers?storage_min=4TB&storage_max=1TB",
		"/api/v1/servers?ram=bad",
		"/api/v1/servers?sort=model",
		"/api/v1/servers?order=sideways",
	} {
		rec := request(t, handler, http.MethodGet, target, nil, "")
		if rec.Code != http.StatusBadRequest {
			t.Fatalf("%s status = %d body=%s", target, rec.Code, rec.Body.String())
		}
	}
}

func TestUnknownAPIRouteUsesJSONErrorEnvelope(t *testing.T) {
	rec := request(t, NewHandler(NewCatalog()), http.MethodGet, "/api/v1/unknown", nil, "")
	if rec.Code != http.StatusNotFound {
		t.Fatalf("status = %d body=%s", rec.Code, rec.Body.String())
	}
	if got := rec.Header().Get("Content-Type"); !strings.HasPrefix(got, "application/json") {
		t.Fatalf("Content-Type = %q, want application/json", got)
	}
}

func TestUIAssetsAreServedFromTheAPIBinary(t *testing.T) {
	handler := NewHandler(NewCatalog())

	rec := request(t, handler, http.MethodGet, "/", nil, "")
	if rec.Code != http.StatusOK {
		t.Fatalf("index status = %d body=%s", rec.Code, rec.Body.String())
	}
	if !strings.Contains(rec.Body.String(), "Server Catalogue") {
		t.Fatal("index did not contain the catalogue UI")
	}
	if got := rec.Header().Get("Cache-Control"); got != "no-cache" {
		t.Fatalf("index Cache-Control = %q, want no-cache", got)
	}
	if got := rec.Header().Get("Content-Type"); !strings.HasPrefix(got, "text/html") {
		t.Fatalf("index Content-Type = %q, want text/html", got)
	}

	rec = request(t, handler, http.MethodGet, "/app.js", nil, "")
	if rec.Code != http.StatusOK {
		t.Fatalf("app.js status = %d body=%s", rec.Code, rec.Body.String())
	}
	if got := rec.Header().Get("Cache-Control"); got != "public, max-age=3600" {
		t.Fatalf("asset Cache-Control = %q", got)
	}

	rec = request(t, handler, http.MethodGet, "/styles.css", nil, "")
	if rec.Code != http.StatusOK {
		t.Fatalf("styles.css status = %d body=%s", rec.Code, rec.Body.String())
	}
	if got := rec.Header().Get("Content-Type"); !strings.HasPrefix(got, "text/css") {
		t.Fatalf("styles.css Content-Type = %q, want text/css", got)
	}
	if got := rec.Header().Get("Cache-Control"); got != "public, max-age=3600" {
		t.Fatalf("styles.css Cache-Control = %q", got)
	}
}

func TestUnknownStaticAssetReturns404(t *testing.T) {
	// A path that is not an API route falls through to the embedded file server,
	// which must 404 on a missing asset rather than serve the SPA shell.
	rec := request(t, NewHandler(NewCatalog()), http.MethodGet, "/does-not-exist.js", nil, "")
	if rec.Code != http.StatusNotFound {
		t.Fatalf("status = %d body=%s", rec.Code, rec.Body.String())
	}
}

func request(t *testing.T, handler http.Handler, method, target string, body io.Reader, contentType string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(method, target, body)
	if contentType != "" {
		req.Header.Set("Content-Type", contentType)
	}
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	return rec
}

func decode(t *testing.T, body []byte, target any) {
	t.Helper()
	if err := json.Unmarshal(body, target); err != nil {
		t.Fatalf("decode: %v body=%s", err, string(body))
	}
}
