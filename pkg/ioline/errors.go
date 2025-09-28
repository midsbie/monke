package ioline

import "errors"

var (
	ErrInvalidReader  = errors.New("ioline: Reader not backed by *os.File; unsupported")
	ErrPollInputError = errors.New("ioline: fd poll input error")
)
