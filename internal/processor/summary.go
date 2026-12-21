package processor

// Item 是单张票据的处理结果（供 CLI --json 与审计使用）。
type Item struct {
	Source       string `json:"source"`
	Output       string `json:"output,omitempty"`
	Kind         string `json:"kind,omitempty"`
	Date         string `json:"date,omitempty"`
	Amount       string `json:"amount,omitempty"`
	Counterparty string `json:"counterparty,omitempty"`
	Status       string `json:"status"` // ok / err / skip
	Error        string `json:"error,omitempty"`
}

type Summary struct {
	Found     int            `json:"found"`
	Succeeded int            `json:"succeeded"`
	Skipped   int            `json:"skipped"`
	Failed    int            `json:"failed"`
	ByKind    map[string]int `json:"byKind,omitempty"`
	Items     []Item         `json:"items,omitempty"`
}
