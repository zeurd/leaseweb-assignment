package servers

import (
	"context"
	"errors"
	"fmt"
	"io"
	"sort"
	"strings"
)

const (
	ModeReplace = "replace"
	ModeAppend  = "append"

	SortID      = "id"
	SortPrice   = "price"
	SortStorage = "storage"
	OrderAsc    = "asc"
	OrderDesc   = "desc"

	defaultPageSize = 50
	maxPageSize     = 200
)

var ErrInvalidInput = errors.New("invalid input")

// Store owns persisted server rows. The small interface is intentional: HTTP
// handlers and CSV parsing depend on Catalog, never on the storage choice.
//
// To move to PostgreSQL, add a PostgresStore that implements these methods:
// Replace and Append would write normalized rows in a transaction, List would
// turn Filter into a parameterized WHERE clause, and Options would use DISTINCT
// and GROUP BY queries. The rest of the application would only change at the
// NewCatalogWithStore call in main.
type Store interface {
	Replace(ctx context.Context, servers []Server) (int, error)
	Append(ctx context.Context, servers []Server) (int, error)
	List(ctx context.Context, filter Filter) (ListResult, error)
	Options(ctx context.Context) (FilterOptions, error)
}

// Catalog coordinates parsing, validation, and storage. Keeping this layer
// storage-agnostic lets the assignment use MemoryStore today without making a
// later persistent implementation a rewrite.
type Catalog struct {
	store Store
}

func NewCatalog() *Catalog {
	return NewCatalogWithStore(NewMemoryStore())
}

// NewCatalogWithStore is used by main and tests to choose the backing store.
// A future production wiring would pass NewPostgresStore(...) here instead.
func NewCatalogWithStore(store Store) *Catalog {
	return &Catalog{store: store}
}

func (c *Catalog) Import(ctx context.Context, r io.Reader, mode string) (ImportResult, error) {
	switch mode {
	case "", ModeReplace:
		mode = ModeReplace
	case ModeAppend:
	default:
		return ImportResult{}, fmt.Errorf("%w: mode must be replace or append", ErrInvalidInput)
	}

	parsed, err := parseCSV(r)
	if err != nil {
		return ImportResult{}, err
	}
	result := ImportResult{
		Mode:    mode,
		Skipped: len(parsed.Errors),
		Errors:  parsed.Errors,
	}
	if len(parsed.Servers) == 0 {
		return result, fmt.Errorf("%w: no valid rows found", ErrInvalidInput)
	}

	if mode == ModeReplace {
		result.Imported, err = c.store.Replace(ctx, parsed.Servers)
	} else {
		result.Imported, err = c.store.Append(ctx, parsed.Servers)
	}
	if err != nil {
		return ImportResult{}, fmt.Errorf("persist servers: %w", err)
	}
	return result, nil
}

func (c *Catalog) List(ctx context.Context, filter Filter) (ListResult, error) {
	filter.normalize()
	if err := filter.validate(); err != nil {
		return ListResult{}, fmt.Errorf("%w: %s", ErrInvalidInput, err)
	}
	return c.store.List(ctx, filter)
}

func (c *Catalog) Options(ctx context.Context) (FilterOptions, error) {
	return c.store.Options(ctx)
}

type Filter struct {
	StorageMinGB *int
	StorageMaxGB *int
	RAMGB        []int
	HDDType      string
	Locations    []string
	Page         int
	PageSize     int
	Sort         string
	Order        string
}

func (f *Filter) normalize() {
	if f.Page == 0 {
		f.Page = 1
	}
	if f.PageSize == 0 {
		f.PageSize = defaultPageSize
	}
	if f.PageSize > maxPageSize {
		f.PageSize = maxPageSize
	}
	f.HDDType = normalizeDiskType(f.HDDType)
	f.Sort = strings.ToLower(strings.TrimSpace(f.Sort))
	f.Order = strings.ToLower(strings.TrimSpace(f.Order))
	if f.Sort == "" {
		f.Sort = SortID
	}
	if f.Order == "" {
		f.Order = OrderAsc
	}
	sort.Ints(f.RAMGB)
	sort.Strings(f.Locations)
}

func (f Filter) validate() error {
	if f.Page < 1 {
		return errors.New("page must be >= 1")
	}
	if f.PageSize < 1 {
		return errors.New("page_size must be >= 1")
	}
	if f.StorageMinGB != nil && *f.StorageMinGB < 0 {
		return errors.New("storage_min must be >= 0")
	}
	if f.StorageMaxGB != nil && *f.StorageMaxGB < 0 {
		return errors.New("storage_max must be >= 0")
	}
	if f.StorageMinGB != nil && f.StorageMaxGB != nil && *f.StorageMinGB > *f.StorageMaxGB {
		return errors.New("storage_min must be <= storage_max")
	}
	for _, value := range f.RAMGB {
		if value <= 0 {
			return errors.New("ram values must be > 0")
		}
	}
	if f.HDDType != "" && !validDiskType(f.HDDType) {
		return errors.New("hdd_type must be one of SAS, SATA, SSD")
	}
	switch f.Sort {
	case SortID, SortPrice, SortStorage:
	default:
		return errors.New("sort must be one of id, price, storage")
	}
	if f.Order != OrderAsc && f.Order != OrderDesc {
		return errors.New("order must be asc or desc")
	}
	return nil
}

func (f Filter) matches(server Server) bool {
	if f.StorageMinGB != nil && server.Storage.TotalGB < *f.StorageMinGB {
		return false
	}
	if f.StorageMaxGB != nil && server.Storage.TotalGB > *f.StorageMaxGB {
		return false
	}
	if len(f.RAMGB) > 0 && !containsInt(f.RAMGB, server.RAM.SizeGB) {
		return false
	}
	if f.HDDType != "" && server.Storage.Type != f.HDDType {
		return false
	}
	if len(f.Locations) > 0 && !matchesLocation(f.Locations, server.Location) {
		return false
	}
	return true
}

func matchesLocation(wanted []string, location Location) bool {
	for _, value := range wanted {
		if strings.EqualFold(value, location.Code) || strings.EqualFold(value, location.City) {
			return true
		}
	}
	return false
}

func containsInt(values []int, want int) bool {
	for _, value := range values {
		if value == want {
			return true
		}
	}
	return false
}

func cloneInts(values []int) []int {
	out := make([]int, len(values))
	copy(out, values)
	return out
}

func cloneStrings(values []string) []string {
	out := make([]string, len(values))
	copy(out, values)
	return out
}

func totalPages(total, pageSize int) int {
	if total == 0 {
		return 0
	}
	return (total + pageSize - 1) / pageSize
}
