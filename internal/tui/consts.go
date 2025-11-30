package tui

import "time"

const quitConfirmDuration = time.Second
const clearInputConfirmDuration = time.Second

const (
	statusIDQuit       StatusID = "guard:quit"
	statusIDClearInput StatusID = "guard:clear-input"
)
