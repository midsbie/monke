package tui

type MemoryHistory struct {
	history []string
}

func NewMemoryHistory() *MemoryHistory {
	return &MemoryHistory{history: []string{}}
}

func (m *MemoryHistory) Add(command string) {
	m.history = append(m.history, command)
}

func (m *MemoryHistory) Get(pos int) (string, bool) {
	if pos < 0 || pos >= len(m.history) {
		return "", false
	}
	return m.history[pos], true
}

func (m *MemoryHistory) Len() int {
	return len(m.history)
}

func (m *MemoryHistory) Clear() {
	m.history = []string{}
}

type HistoryStore interface {
	Add(command string)
	Get(pos int) (string, bool)
	Len() int
	Clear()
}

type HistoryNavigator interface {
	Prev() (string, bool)
	Next() (string, bool)
	At() int
	Reset() string
	Len() int
	SaveCurrent(input string)
}

type HistoryCursor struct {
	store HistoryStore
	pos   int
	draft string
}

func NewHistoryCursor(store HistoryStore) *HistoryCursor {
	return &HistoryCursor{
		store: store,
		pos:   store.Len(),
	}
}

func (c *HistoryCursor) SaveCurrent(input string) {
	if c.draft == "" && c.pos >= c.store.Len() {
		c.draft = input
	}
}

func (c *HistoryCursor) Prev() (string, bool) {
	if c.store.Len() == 0 {
		return "", false
	}

	if c.pos >= c.store.Len() {
		c.pos = c.store.Len() - 1
	} else if c.pos > 0 {
		c.pos--
	}

	return c.store.Get(c.pos)
}

func (c *HistoryCursor) Next() (string, bool) {
	if c.pos >= c.store.Len() {
		return "", false
	}

	c.pos++

	if c.pos >= c.store.Len() {
		return c.Reset(), true
	}

	return c.store.Get(c.pos)
}

func (c *HistoryCursor) At() int {
	return c.pos
}

func (c *HistoryCursor) Reset() string {
	c.pos = c.store.Len()
	saved := c.draft
	c.draft = ""
	return saved
}

func (c *HistoryCursor) Len() int {
	return c.store.Len()
}
