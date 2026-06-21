package servers

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"mime/multipart"
	"net/http"
	"strconv"
	"strings"
)

const maxImportBytes = 10 << 20

func NewHandler(catalog *Catalog) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("/healthz", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			methodNotAllowed(w, http.MethodGet)
			return
		}
		writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
	})
	mux.HandleFunc("/api/v1/servers/import", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			methodNotAllowed(w, http.MethodPost)
			return
		}
		handleImport(catalog, w, r)
	})
	mux.HandleFunc("/api/v1/servers/filters", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			methodNotAllowed(w, http.MethodGet)
			return
		}
		options, err := catalog.Options(r.Context())
		if err != nil {
			writeError(w, http.StatusInternalServerError, "internal_error", "could not load filters")
			return
		}
		writeJSON(w, http.StatusOK, dataEnvelope{Data: options})
	})
	mux.HandleFunc("/api/v1/servers", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			methodNotAllowed(w, http.MethodGet)
			return
		}
		handleList(catalog, w, r)
	})
	mux.HandleFunc("/api/", func(w http.ResponseWriter, _ *http.Request) {
		writeError(w, http.StatusNotFound, "not_found", "API endpoint not found")
	})
	mux.Handle("/", newUIHandler())
	return mux
}

func handleImport(catalog *Catalog, w http.ResponseWriter, r *http.Request) {
	reader, cleanup, err := importReader(w, r)
	if err != nil {
		if isTooLarge(err) {
			writeError(w, http.StatusRequestEntityTooLarge, "payload_too_large", "CSV upload is too large")
			return
		}
		writeError(w, http.StatusBadRequest, "invalid_input", err.Error())
		return
	}
	defer cleanup()

	result, err := catalog.Import(r.Context(), reader, r.URL.Query().Get("mode"))
	if err != nil {
		if errors.Is(err, ErrInvalidInput) {
			detail := errorDetail{Code: "invalid_input", Message: err.Error()}
			if result.Skipped > 0 || len(result.Errors) > 0 {
				detail.Details = result
			}
			writeJSON(w, http.StatusBadRequest, errorEnvelope{Error: detail})
			return
		}
		if isTooLarge(err) {
			writeError(w, http.StatusRequestEntityTooLarge, "payload_too_large", "CSV upload is too large")
			return
		}
		writeError(w, http.StatusInternalServerError, "internal_error", "could not import CSV")
		return
	}
	writeJSON(w, http.StatusOK, dataEnvelope{Data: result})
}

func importReader(w http.ResponseWriter, r *http.Request) (io.Reader, func(), error) {
	r.Body = http.MaxBytesReader(w, r.Body, maxImportBytes)
	if strings.HasPrefix(r.Header.Get("Content-Type"), "multipart/form-data") {
		if err := r.ParseMultipartForm(maxImportBytes); err != nil {
			return nil, func() {}, err
		}
		cleanup := func() {
			if r.MultipartForm != nil {
				_ = r.MultipartForm.RemoveAll()
			}
		}
		file, _, err := r.FormFile("file")
		if err != nil {
			cleanup()
			return nil, func() {}, errors.New(`multipart upload must include a "file" field`)
		}
		return file, func() {
			_ = file.Close()
			cleanup()
		}, nil
	}
	return r.Body, func() {}, nil
}

func handleList(catalog *Catalog, w http.ResponseWriter, r *http.Request) {
	filter, err := parseFilter(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid_input", err.Error())
		return
	}
	result, err := catalog.List(r.Context(), filter)
	if err != nil {
		if errors.Is(err, ErrInvalidInput) {
			writeError(w, http.StatusBadRequest, "invalid_input", err.Error())
			return
		}
		writeError(w, http.StatusInternalServerError, "internal_error", "could not list servers")
		return
	}
	writeJSON(w, http.StatusOK, result)
}

func parseFilter(r *http.Request) (Filter, error) {
	values := r.URL.Query()
	var filter Filter

	if raw := values.Get("storage_min"); raw != "" {
		gb, err := parseSizeGB(raw)
		if err != nil {
			return filter, fmt.Errorf("invalid storage_min %q", raw)
		}
		filter.StorageMinGB = &gb
	}
	if raw := values.Get("storage_max"); raw != "" {
		gb, err := parseSizeGB(raw)
		if err != nil {
			return filter, fmt.Errorf("invalid storage_max %q", raw)
		}
		filter.StorageMaxGB = &gb
	}
	for _, raw := range multiValues(values["ram"]) {
		gb, err := parseSizeGB(raw)
		if err != nil {
			return filter, fmt.Errorf("invalid ram %q", raw)
		}
		filter.RAMGB = append(filter.RAMGB, gb)
	}
	if raw := strings.TrimSpace(values.Get("hdd_type")); raw != "" {
		filter.HDDType = raw
	}
	filter.Locations = multiValues(values["location"])

	if raw := values.Get("page"); raw != "" {
		page, err := strconv.Atoi(raw)
		if err != nil {
			return filter, fmt.Errorf("invalid page %q", raw)
		}
		if page < 1 {
			return filter, fmt.Errorf("invalid page %q", raw)
		}
		filter.Page = page
	}
	if raw := values.Get("page_size"); raw != "" {
		pageSize, err := strconv.Atoi(raw)
		if err != nil {
			return filter, fmt.Errorf("invalid page_size %q", raw)
		}
		if pageSize < 1 {
			return filter, fmt.Errorf("invalid page_size %q", raw)
		}
		filter.PageSize = pageSize
	}
	filter.Sort = values.Get("sort")
	filter.Order = values.Get("order")
	return filter, nil
}

func parseSizeGB(raw string) (int, error) {
	value := strings.ToUpper(strings.TrimSpace(raw))
	multiplier := 1.0
	switch {
	case strings.HasSuffix(value, "TB"):
		multiplier = 1000
		value = strings.TrimSuffix(value, "TB")
	case strings.HasSuffix(value, "GB"):
		value = strings.TrimSuffix(value, "GB")
	}
	number, err := strconv.ParseFloat(strings.TrimSpace(value), 64)
	if err != nil {
		return 0, err
	}
	return int(math.Round(number * multiplier)), nil
}

func multiValues(values []string) []string {
	var out []string
	for _, value := range values {
		for _, part := range strings.Split(value, ",") {
			if trimmed := strings.TrimSpace(part); trimmed != "" {
				out = append(out, trimmed)
			}
		}
	}
	return out
}

type dataEnvelope struct {
	Data any `json:"data"`
}

type errorEnvelope struct {
	Error errorDetail `json:"error"`
}

type errorDetail struct {
	Code    string `json:"code"`
	Message string `json:"message"`
	Details any    `json:"details,omitempty"`
}

func writeJSON(w http.ResponseWriter, status int, payload any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(payload)
}

func writeError(w http.ResponseWriter, status int, code, message string) {
	writeJSON(w, status, errorEnvelope{Error: errorDetail{Code: code, Message: message}})
}

func methodNotAllowed(w http.ResponseWriter, allow string) {
	w.Header().Set("Allow", allow)
	writeError(w, http.StatusMethodNotAllowed, "method_not_allowed", "method not allowed")
}

func isTooLarge(err error) bool {
	var maxBytes *http.MaxBytesError
	return errors.As(err, &maxBytes) || errors.Is(err, multipart.ErrMessageTooLarge)
}
