package tui

type MemoryHistory struct {
	history []string
}

func NewMemoryHistory() *MemoryHistory {
	return &MemoryHistory{history: []string{}}
}

func (mh *MemoryHistory) Add(command string) {
	mh.history = append(mh.history, command)
}

func (mh *MemoryHistory) Get(pos int) (string, bool) {
	if pos < 0 || pos >= len(mh.history) {
		return "", false
	}
	return mh.history[pos], true
}

func (mh *MemoryHistory) Len() int {
	return len(mh.history)
}

func (mh *MemoryHistory) Clear() {
	mh.history = []string{}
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

func (hc *HistoryCursor) SaveCurrent(input string) {
	if hc.draft == "" && hc.pos >= hc.store.Len() {
		hc.draft = input
	}
}

func (hc *HistoryCursor) Prev() (string, bool) {
	if hc.store.Len() == 0 {
		return "", false
	}

	if hc.pos < 1 {
		return "", false
	} else if hc.pos >= hc.store.Len() {
		hc.pos = hc.store.Len() - 1
	} else {
		hc.pos--
	}

	return hc.store.Get(hc.pos)
}

func (hc *HistoryCursor) Next() (string, bool) {
	if hc.pos >= hc.store.Len() {
		return "", false
	}

	hc.pos++

	if hc.pos >= hc.store.Len() {
		return hc.Reset(), true
	}

	return hc.store.Get(hc.pos)
}

func (hc *HistoryCursor) At() int {
	return hc.pos
}

func (hc *HistoryCursor) Reset() string {
	hc.pos = hc.store.Len()
	saved := hc.draft
	hc.draft = ""
	return saved
}

func (hc *HistoryCursor) Len() int {
	return hc.store.Len()
}
