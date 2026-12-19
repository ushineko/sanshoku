package hidraw

import "errors"

// ErrLocked is a node another handle held locked for the whole wait (Lock).
var ErrLocked = errors.New("another program holds the node")
