package servers

import (
	"context"
	"sort"
	"sync"
)

// MemoryStore is the assignment-sized backing store. It is safe for concurrent
// requests and keeps imports fast for the small supplied dataset.
//
// It implements Store, so replacing it with PostgreSQL does not alter parser,
// API, or UI code. A PostgresStore would use the same normalized Server fields
// and Filter contract, with indexes on storage_gb, ram_size_gb, hdd_type, and
// location_code once the expected data volume justified them.
type MemoryStore struct {
	mu      sync.RWMutex
	nextID  int
	servers []Server
}

var _ Store = (*MemoryStore)(nil)

func NewMemoryStore() *MemoryStore {
	return &MemoryStore{nextID: 1}
}

func (m *MemoryStore) Replace(_ context.Context, servers []Server) (int, error) {
	m.mu.Lock()
	defer m.mu.Unlock()

	m.servers = m.servers[:0]
	m.nextID = 1
	return m.appendLocked(servers), nil
}

func (m *MemoryStore) Append(_ context.Context, servers []Server) (int, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.appendLocked(servers), nil
}

func (m *MemoryStore) appendLocked(servers []Server) int {
	for _, server := range servers {
		server.ID = m.nextID
		m.nextID++
		m.servers = append(m.servers, server)
	}
	return len(servers)
}

func (m *MemoryStore) List(_ context.Context, filter Filter) (ListResult, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()

	matches := make([]Server, 0, len(m.servers))
	for _, server := range m.servers {
		if filter.matches(server) {
			matches = append(matches, server)
		}
	}
	sortServers(matches, filter)

	total := len(matches)
	start := (filter.Page - 1) * filter.PageSize
	if start >= total {
		matches = []Server{}
	} else {
		end := start + filter.PageSize
		if end > total {
			end = total
		}
		page := make([]Server, end-start)
		copy(page, matches[start:end])
		matches = page
	}

	return ListResult{
		Data: matches,
		Pagination: Pagination{
			Page:       filter.Page,
			PageSize:   filter.PageSize,
			Total:      total,
			TotalPages: totalPages(total, filter.PageSize),
		},
	}, nil
}

func (m *MemoryStore) Options(_ context.Context) (FilterOptions, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()

	byCode := map[string]*LocationOption{}
	for _, server := range m.servers {
		option, ok := byCode[server.Location.Code]
		if !ok {
			byCode[server.Location.Code] = &LocationOption{
				Code:  server.Location.Code,
				City:  server.Location.City,
				Count: 1,
			}
			continue
		}
		option.Count++
	}

	locations := make([]LocationOption, 0, len(byCode))
	for _, option := range byCode {
		locations = append(locations, *option)
	}
	sort.Slice(locations, func(i, j int) bool {
		return locations[i].Code < locations[j].Code
	})

	return FilterOptions{
		StorageGB: cloneInts(StorageFilterValuesGB),
		RAMGB:     cloneInts(RAMFilterValuesGB),
		HDDTypes:  cloneStrings(HDDTypeValues),
		Locations: locations,
	}, nil
}

func sortServers(servers []Server, filter Filter) {
	sort.SliceStable(servers, func(i, j int) bool {
		left, right := servers[i], servers[j]
		switch filter.Sort {
		case SortPrice:
			if left.Price.Cents != right.Price.Cents {
				if filter.Order == OrderDesc {
					return left.Price.Cents > right.Price.Cents
				}
				return left.Price.Cents < right.Price.Cents
			}
			return left.ID < right.ID
		case SortStorage:
			if left.Storage.TotalGB != right.Storage.TotalGB {
				if filter.Order == OrderDesc {
					return left.Storage.TotalGB > right.Storage.TotalGB
				}
				return left.Storage.TotalGB < right.Storage.TotalGB
			}
			return left.ID < right.ID
		default:
			if filter.Order == OrderDesc {
				return left.ID > right.ID
			}
			return left.ID < right.ID
		}
	})
}
