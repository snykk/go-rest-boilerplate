package domain

import "errors"

// ErrInvalidPeriod is a period a report cannot be made for. Its message is written for API clients and is safe to
// return to them.
var ErrInvalidPeriod = errors.New("a period ends on or after the day it starts and has at most 366 days")
