package servers

// Server is one row from the assignment CSV after parsing the packed columns.
type Server struct {
	ID       int      `json:"id"`
	Model    string   `json:"model"`
	RAM      RAM      `json:"ram"`
	Storage  Storage  `json:"storage"`
	Location Location `json:"location"`
	Price    Price    `json:"price"`
}

type RAM struct {
	SizeGB int    `json:"size_gb"`
	Type   string `json:"type"`
	Raw    string `json:"raw"`
}

type Storage struct {
	DiskCount  int    `json:"disk_count"`
	DiskSizeGB int    `json:"disk_size_gb"`
	TotalGB    int    `json:"total_gb"`
	Type       string `json:"type"`
	Raw        string `json:"raw"`
}

type Location struct {
	City string `json:"city"`
	Code string `json:"code"`
	Raw  string `json:"raw"`
}

type Price struct {
	Amount   string `json:"amount"`
	Cents    int64  `json:"cents"`
	Currency string `json:"currency"`
	Raw      string `json:"raw"`
}

type RowError struct {
	Line  int    `json:"line"`
	Raw   string `json:"raw"`
	Error string `json:"error"`
}

type ImportResult struct {
	Mode     string     `json:"mode"`
	Imported int        `json:"imported"`
	Skipped  int        `json:"skipped"`
	Errors   []RowError `json:"errors,omitempty"`
}

type Pagination struct {
	Page       int `json:"page"`
	PageSize   int `json:"page_size"`
	Total      int `json:"total"`
	TotalPages int `json:"total_pages"`
}

type ListResult struct {
	Data       []Server   `json:"data"`
	Pagination Pagination `json:"pagination"`
}

type LocationOption struct {
	Code  string `json:"code"`
	City  string `json:"city"`
	Count int    `json:"count"`
}

type FilterOptions struct {
	StorageGB []int            `json:"storage_gb"`
	RAMGB     []int            `json:"ram_gb"`
	HDDTypes  []string         `json:"hdd_types"`
	Locations []LocationOption `json:"locations"`
}

var (
	// StorageFilterValuesGB follows the slider stops specified in the assignment.
	StorageFilterValuesGB = []int{0, 250, 500, 1000, 2000, 3000, 4000, 8000, 12000, 24000, 48000, 72000}
	// RAMFilterValuesGB follows the assignment checkboxes and adds 128GB because
	// the supplied dataset contains 128GB servers that must remain filterable.
	RAMFilterValuesGB = []int{2, 4, 8, 12, 16, 24, 32, 48, 64, 96, 128}
	HDDTypeValues     = []string{"SAS", "SATA", "SSD"}
)
