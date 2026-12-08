package access

import "errors"

// ErrInactive is returned by Load for a deactivated user.
var ErrInactive = errors.New("user is deactivated")
