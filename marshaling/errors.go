package marshaling

import "errors"

// ErrUnregistered reports a name that no registration introduced.
var ErrUnregistered = errors.New("marshaling: name is not registered")
