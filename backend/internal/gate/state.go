package gate

// State is all the window and `gate status` show.
type State struct {
	On          bool         `json:"on"`
	Connections []Connection `json:"connections"`
	Limits      Limits       `json:"limits"`
	Suggested   Limits       `json:"suggested"`
	Changes     Changes      `json:"changes"`
	Machine     Machine      `json:"machine"`
	Jobs        []Job        `json:"jobs"`
	Available   uint64       `json:"available"`
	DiskWait    float64      `json:"diskWait"`
}

// Connection is one file that makes an agent use the stand-ins.
type Connection struct {
	Agent     string `json:"agent"`
	Path      string `json:"path"`
	Adds      string `json:"adds"` // exactly what is written into it
	Connected bool   `json:"connected"`
	Problem   string `json:"problem,omitempty"`
	shell     bool
}
