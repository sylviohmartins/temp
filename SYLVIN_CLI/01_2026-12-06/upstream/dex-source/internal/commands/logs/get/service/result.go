package service

// Result contém dados adequados à apresentação em JSON, Markdown e CSV.
import "dex/internal/commands/logs/shared/contract"

type Server struct {
	ID       string `json:"id"`
	Address  string `json:"address"`
	Protocol string `json:"protocol"`
}
type FileResult struct {
	Server        string `json:"server"`
	Source        string `json:"source"`
	Destination   string `json:"destination"`
	OriginalBytes int64  `json:"original_bytes"`
	WrittenBytes  int64  `json:"written_bytes"`
	ArchiveEntry  string `json:"archive_entry,omitempty"`
	Events        int64  `json:"events,omitempty"`
	SHA256        string `json:"sha256,omitempty"`
}

type Result struct {
	Status        string          `json:"status"`
	Error         string          `json:"error,omitempty"`
	DryRun        bool            `json:"dry_run"`
	Context       string          `json:"context"`
	Organization  string          `json:"org"`
	Project       string          `json:"project"`
	Environment   string          `json:"env"`
	Servers       []Server        `json:"servers"`
	Period        contract.Period `json:"period"`
	Search        string          `json:"search,omitempty"`
	Output        string          `json:"output,omitempty"`
	Temporary     bool            `json:"temporary,omitempty"`
	Warnings      []string        `json:"warnings"`
	Mode          string          `json:"mode,omitempty"`
	Archive       string          `json:"archive,omitempty"`
	ArchivePath   string          `json:"archive_path,omitempty"`
	ArchiveSHA256 string          `json:"archive_sha256,omitempty"`
	CleanupPath   string          `json:"cleanup_path,omitempty"`
	SelectedBytes int64           `json:"selected_bytes,omitempty"`
	Candidates    int             `json:"candidates,omitempty"`
	SourceBytes   int64           `json:"source_bytes,omitempty"`
	WrittenBytes  int64           `json:"written_bytes,omitempty"`
	Events        int64           `json:"events,omitempty"`
	UnknownDates  int64           `json:"unknown_dates,omitempty"`
	Completed     int             `json:"completed,omitempty"`
	Skipped       int             `json:"skipped,omitempty"`
	Files         []FileResult    `json:"files,omitempty"`
}
