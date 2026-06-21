package servers

import (
	"encoding/csv"
	"errors"
	"fmt"
	"io"
	"regexp"
	"strconv"
	"strings"
)

var (
	ramRE      = regexp.MustCompile(`^(\d+)GB([A-Za-z0-9]+)$`)
	storageRE  = regexp.MustCompile(`^(\d+)x(\d+)(GB|TB)([A-Za-z0-9]+)$`)
	locationRE = regexp.MustCompile(`^(.*?)\s*([A-Z]{2,4}-\d{1,3})$`)
	priceRE    = regexp.MustCompile(`^([^\d.,-]+)\s*(-?[\d.,]+)$`)
)

type parseResult struct {
	Servers []Server
	Errors  []RowError
}

func parseCSV(r io.Reader) (parseResult, error) {
	reader := csv.NewReader(r)
	reader.FieldsPerRecord = -1
	reader.TrimLeadingSpace = true

	var result parseResult
	for line := 1; ; line++ {
		record, err := reader.Read()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return result, fmt.Errorf("read csv line %d: %w", line, err)
		}
		if line == 1 && isHeader(record) {
			continue
		}
		if isBlank(record) {
			continue
		}

		server, err := parseRecord(record)
		if err != nil {
			result.Errors = append(result.Errors, RowError{
				Line:  line,
				Raw:   strings.Join(record, ","),
				Error: err.Error(),
			})
			continue
		}
		result.Servers = append(result.Servers, server)
	}
	return result, nil
}

func parseRecord(record []string) (Server, error) {
	if len(record) != 5 {
		return Server{}, fmt.Errorf("expected 5 columns, got %d", len(record))
	}
	model := strings.TrimSpace(record[0])
	if model == "" {
		return Server{}, errors.New("model is empty")
	}

	ram, err := parseRAM(record[1])
	if err != nil {
		return Server{}, err
	}
	storage, err := parseStorage(record[2])
	if err != nil {
		return Server{}, err
	}
	location, err := parseLocation(record[3])
	if err != nil {
		return Server{}, err
	}
	price, err := parsePrice(record[4])
	if err != nil {
		return Server{}, err
	}

	return Server{
		Model:    model,
		RAM:      ram,
		Storage:  storage,
		Location: location,
		Price:    price,
	}, nil
}

func parseRAM(raw string) (RAM, error) {
	value := strings.TrimSpace(raw)
	match := ramRE.FindStringSubmatch(value)
	if match == nil {
		return RAM{}, fmt.Errorf("invalid RAM %q", raw)
	}
	size, err := strconv.Atoi(match[1])
	if err != nil || size <= 0 {
		return RAM{}, fmt.Errorf("invalid RAM size %q", raw)
	}
	return RAM{SizeGB: size, Type: strings.ToUpper(match[2]), Raw: value}, nil
}

func parseStorage(raw string) (Storage, error) {
	value := strings.TrimSpace(raw)
	match := storageRE.FindStringSubmatch(value)
	if match == nil {
		return Storage{}, fmt.Errorf("invalid storage %q", raw)
	}
	count, err := strconv.Atoi(match[1])
	if err != nil || count <= 0 {
		return Storage{}, fmt.Errorf("invalid disk count %q", raw)
	}
	size, err := strconv.Atoi(match[2])
	if err != nil || size <= 0 {
		return Storage{}, fmt.Errorf("invalid disk size %q", raw)
	}
	if match[3] == "TB" {
		size *= 1000
	}

	diskType := normalizeDiskType(match[4])
	if !validDiskType(diskType) {
		return Storage{}, fmt.Errorf("unknown disk type %q", match[4])
	}
	return Storage{
		DiskCount:  count,
		DiskSizeGB: size,
		TotalGB:    count * size,
		Type:       diskType,
		Raw:        value,
	}, nil
}

func parseLocation(raw string) (Location, error) {
	value := strings.TrimSpace(raw)
	match := locationRE.FindStringSubmatch(value)
	if match == nil {
		return Location{}, fmt.Errorf("invalid location %q", raw)
	}
	city := strings.TrimSpace(match[1])
	if city == "" {
		return Location{}, fmt.Errorf("missing city in location %q", raw)
	}
	return Location{City: city, Code: match[2], Raw: value}, nil
}

func parsePrice(raw string) (Price, error) {
	value := strings.TrimSpace(raw)
	match := priceRE.FindStringSubmatch(value)
	if match == nil {
		return Price{}, fmt.Errorf("invalid price %q", raw)
	}
	currency, err := currencyCode(match[1])
	if err != nil {
		return Price{}, err
	}
	cents, err := amountToCents(match[2])
	if err != nil {
		return Price{}, fmt.Errorf("invalid price amount %q", raw)
	}
	return Price{
		Amount:   centsToAmount(cents),
		Cents:    cents,
		Currency: currency,
		Raw:      value,
	}, nil
}

func normalizeDiskType(raw string) string {
	value := strings.ToUpper(strings.TrimSpace(raw))
	switch {
	case strings.HasPrefix(value, "SATA"):
		return "SATA"
	case strings.HasPrefix(value, "SSD"):
		return "SSD"
	case strings.HasPrefix(value, "SAS"):
		return "SAS"
	default:
		return value
	}
}

func validDiskType(value string) bool {
	for _, allowed := range HDDTypeValues {
		if value == allowed {
			return true
		}
	}
	return false
}

func currencyCode(symbol string) (string, error) {
	switch strings.TrimSpace(symbol) {
	case "€":
		return "EUR", nil
	case "$":
		return "USD", nil
	case "S$":
		return "SGD", nil
	default:
		return "", fmt.Errorf("unknown currency %q", symbol)
	}
}

func amountToCents(raw string) (int64, error) {
	value := strings.ReplaceAll(strings.TrimSpace(raw), ",", "")
	negative := strings.HasPrefix(value, "-")
	value = strings.TrimPrefix(value, "-")

	whole, fraction, hasFraction := strings.Cut(value, ".")
	if whole == "" {
		whole = "0"
	}
	wholeCents, err := strconv.ParseInt(whole, 10, 64)
	if err != nil {
		return 0, err
	}
	var fractionCents int64
	if hasFraction {
		if len(fraction) > 2 {
			return 0, errors.New("too many decimal places")
		}
		for len(fraction) < 2 {
			fraction += "0"
		}
		if fraction != "" {
			fractionCents, err = strconv.ParseInt(fraction, 10, 64)
			if err != nil {
				return 0, err
			}
		}
	}
	total := wholeCents*100 + fractionCents
	if negative {
		total = -total
	}
	return total, nil
}

func centsToAmount(cents int64) string {
	sign := ""
	if cents < 0 {
		sign = "-"
		cents = -cents
	}
	return fmt.Sprintf("%s%d.%02d", sign, cents/100, cents%100)
}

func isHeader(record []string) bool {
	return len(record) > 0 && strings.EqualFold(strings.TrimSpace(record[0]), "model")
}

func isBlank(record []string) bool {
	for _, field := range record {
		if strings.TrimSpace(field) != "" {
			return false
		}
	}
	return true
}
